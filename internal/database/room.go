package database

import (
	"context"
	"errors"
	"fmt"
	"raft-chat-service/ent"
	"raft-chat-service/ent/predicate"
	"raft-chat-service/ent/room"
	"raft-chat-service/gen/grpc/chat"
	"raft-chat-service/internal/errs"

	"entgo.io/ent/dialect/sql"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var (
	errFailedToCreateRoom = errors.New("failed to create room")
	errFailedToGetRooms   = errors.New("failed to get rooms")
)

// CreateRoom creates a new chat room in the database
func (o *ops) CreateRoom(ctx context.Context, tx *ent.Tx, room *chat.Room) (*chat.Room, error) {
	create := tx.Room.Create().
		SetName(room.Name)

	if room.Description != nil {
		create.SetDescription(*room.Description)
	}

	chatEnt, err := create.Save(ctx)
	if err != nil {
		return nil, errs.New(createErrCode(err), errFailedToCreateRoom, errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToCreateRoom, err)))
	}

	return &chat.Room{
		Uuid:        chatEnt.UUID.String(),
		Name:        chatEnt.Name,
		Description: &chatEnt.Description,
		CreatedAt:   timestamppb.New(chatEnt.CreatedAt),
	}, nil
}

// GetRooms retrieves a list of chat rooms in the database with pagination
func (o *ops) GetRooms(ctx context.Context, tx *ent.Tx, req *chat.GetRoomsRequest) (rooms []*chat.Room, c *Cursor[*ent.Room, *chat.GetRoomsRequest], err error) {
	var (
		roomPredicate  predicate.Room
		count          int
		limit          = getLimit(req.Limit)
		orderByOptions = getRoomsOrderOption(req.OrderBy)
	)

	if req.Cursor != nil {
		c, err = cursorDecode[*ent.Room, *chat.GetRoomsRequest](*req.Cursor)
		if err != nil {
			return nil, nil, errs.New(codes.InvalidArgument,
				errors.New("failed to decode cursor for pagination"),
				errs.WithInternalError(fmt.Errorf("failed to decode cursor for pagination: %w", err)),
			)
		}

		limit = getLimit(c.OrigReq.Limit)
		orderByOptions = getRoomsOrderOption(c.OrigReq.OrderBy)

		roomPredicate, err = getRoomsPaginationPredicates(c)
		if err != nil {
			return nil, nil, err
		}
	}

	countEg := &errgroup.Group{}
	// If we have a cursor already, we don't need to put extra load on the db by requerying for count again,
	// the total count is embedded in the cursor from the original request.
	if c == nil {
		countEg.Go(func() error {
			return o.conn.WithTx(ctx, func(ctx context.Context, tx *ent.Tx) error {
				// Note: This is lazy and just for the assessment.
				// You wouldn't want to do this if you had 10s of thoasands of records on a table.
				count, err = tx.Room.Query().Count(ctx)
				if err != nil {
					return errs.New(codes.Internal,
						errors.New(errFailedToDecodeCursor.Error()),
						errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToDecodeCursor, err)),
					)
				}

				return nil
			})
		})
	}

	query := tx.Room.Query().
		Limit(limit).
		Order(orderByOptions...)

	if roomPredicate != nil {
		query.Where(roomPredicate)
	}

	roomEnts, err := query.All(ctx)
	if err != nil {
		return nil, nil, errs.New(codes.Internal,
			errors.New(errFailedToGetRooms.Error()),
			errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToGetRooms, err)),
		)
	}

	var lastRow *ent.Room
	if len(roomEnts) > 0 {
		lastRow = roomEnts[len(roomEnts)-1]
	}

	if c == nil {
		if err := countEg.Wait(); err != nil {
			return nil, nil, err
		}

		c = newCursor(lastRow, req, count, limit)
	} else if c.CurrentPage == c.TotalPages {
		c = nil
	} else {
		c.CurrentPage = c.CurrentPage + 1
		c.LastRow = lastRow
	}

	var result []*chat.Room
	for _, r := range roomEnts {
		result = append(result, &chat.Room{
			Uuid:        r.UUID.String(),
			Name:        r.Name,
			Description: &r.Description,
			CreatedAt:   timestamppb.New(r.CreatedAt),
		})
	}

	return result, c, nil
}

func getRoomsOrderOption(orderBy *chat.GetRoomsRequest_OrderBy) []room.OrderOption {
	if orderBy == nil {
		return []room.OrderOption{room.ByCreatedAt(sql.OrderDesc()), room.ByID(sql.OrderDesc())}
	}

	direction := sql.OrderDesc()
	if orderBy.GetDirection() == chat.OrderDirection_ASC {
		direction = sql.OrderAsc()
	}

	switch orderBy.GetField() {
	case chat.GetRoomsRequest_OrderBy_UUID:
		return []room.OrderOption{room.ByUUID(direction)}
	default:
		return []room.OrderOption{room.ByCreatedAt(direction)}
	}
}

func getRoomsPaginationPredicates(c *Cursor[*ent.Room, *chat.GetRoomsRequest]) (predicate.Room, error) {
	index := map[string]predicate.Room{
		fmt.Sprintf("%s/%s", chat.OrderDirection_ASC.String(), chat.GetRoomsRequest_OrderBy_CREATED_AT.String()):  room.And(room.CreatedAtGTE(c.LastRow.CreatedAt), room.Or(room.CreatedAtGT(c.LastRow.CreatedAt), room.IDGT(c.LastRow.ID))),
		fmt.Sprintf("%s/%s", chat.OrderDirection_DESC.String(), chat.GetRoomsRequest_OrderBy_CREATED_AT.String()): room.And(room.CreatedAtLTE(c.LastRow.CreatedAt), room.Or(room.CreatedAtLT(c.LastRow.CreatedAt), room.IDLT(c.LastRow.ID))),
		fmt.Sprintf("%s/%s", chat.OrderDirection_ASC.String(), chat.GetRoomsRequest_OrderBy_UUID.String()):        room.UUIDGT(c.LastRow.UUID),
		fmt.Sprintf("%s/%s", chat.OrderDirection_DESC.String(), chat.GetRoomsRequest_OrderBy_UUID.String()):       room.UUIDLT(c.LastRow.UUID),
	}

	if c.OrigReq.OrderBy != nil {
		key := fmt.Sprintf("%s/%s", c.OrigReq.OrderBy.Direction.String(), c.OrigReq.OrderBy.Field.String())
		pred, ok := index[key]
		if !ok {
			return nil, errs.New(codes.InvalidArgument, errors.New("request orderBy contains invalid direction or field options"))
		}

		return pred, nil
	}

	return room.And(room.CreatedAtLTE(c.LastRow.CreatedAt), room.Or(room.CreatedAtLT(c.LastRow.CreatedAt), room.IDLT(c.LastRow.ID))), nil
}
