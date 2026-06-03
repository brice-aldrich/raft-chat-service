package database

import (
	"context"
	"errors"
	"fmt"
	"raft-chat-service/ent"
	"raft-chat-service/ent/message"
	"raft-chat-service/ent/predicate"
	"raft-chat-service/ent/room"
	"raft-chat-service/gen/grpc/chat"
	"raft-chat-service/internal/errs"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var (
	errInvalidRoomUUID                = errors.New("invalid room UUID in request")
	errFailedToFindRoomForSentMessage = errors.New("failed to find room for sent message")
	errFailedToCreateMessage          = errors.New("failed to create message")
	errFailedToGetMessages            = errors.New("failed to get messages")
)

// CreateMessage creates a new chat message in the database
func (o *ops) CreateMessage(ctx context.Context, tx *ent.Tx, message *chat.Message, roomUUID uuid.UUID) (*chat.Message, error) {
	roomEnt, err := tx.Room.Query().Where(room.UUIDEQ(roomUUID)).Only(ctx)
	if err != nil {
		return nil, errs.New(codes.NotFound,
			errFailedToFindRoomForSentMessage,
			errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToFindRoomForSentMessage, err)),
		)
	}

	create := tx.Message.Create().
		SetName(message.Name).
		SetContent(message.Content).
		SetRoom(roomEnt)

	chatEnt, err := create.Save(ctx)
	if err != nil {
		return nil, errs.New(createErrCode(err), errFailedToCreateMessage, errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToCreateMessage, err)))
	}

	return &chat.Message{
		Uuid:      chatEnt.UUID.String(),
		Name:      chatEnt.Name,
		Content:   chatEnt.Content,
		CreatedAt: timestamppb.New(chatEnt.CreatedAt),
	}, nil
}

// GetMessages retrieves a list of chat messages in the database with pagination
func (o *ops) GetMessages(ctx context.Context, tx *ent.Tx, req *chat.GetMessagesRequest) (messages []*chat.Message, c *Cursor[*ent.Message, *chat.GetMessagesRequest], err error) {
	var (
		messagePredicate predicate.Message
		count            int
		limit            = getLimit(req.Limit)
		orderByOptions   = getMessagesOrderOption(req.OrderBy)
	)

	roomUUID, err := uuid.Parse(req.RoomUuid)
	if err != nil {
		return nil, nil, errs.New(codes.InvalidArgument,
			errInvalidRoomUUID,
			errs.WithInternalError(fmt.Errorf("%w: %w", errInvalidRoomUUID, err)),
		)
	}

	if req.Cursor != nil {
		c, err = cursorDecode[*ent.Message, *chat.GetMessagesRequest](*req.Cursor)
		if err != nil {
			return nil, nil, errs.New(codes.InvalidArgument,
				errFailedToDecodeCursor,
				errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToDecodeCursor, err)),
			)
		}

		limit = getLimit(c.OrigReq.Limit)
		orderByOptions = getMessagesOrderOption(c.OrigReq.OrderBy)

		messagePredicate, err = getMessagesPaginationPredicates(c)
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
				count, err = tx.Message.Query().Where(message.HasRoomWith(room.UUIDEQ(roomUUID))).Count(ctx)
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

	wherePredicate := message.HasRoomWith(room.UUIDEQ(roomUUID))
	if messagePredicate != nil {
		wherePredicate = messagePredicate
	}

	query := tx.Message.Query().
		Where(wherePredicate).
		Limit(limit).
		Order(orderByOptions...)

	messageEnts, err := query.All(ctx)
	if err != nil {
		return nil, nil, errs.New(codes.Internal,
			errors.New(errFailedToGetMessages.Error()),
			errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToGetMessages, err)),
		)
	}

	var lastRow *ent.Message
	if len(messageEnts) > 0 {
		lastRow = messageEnts[len(messageEnts)-1]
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

	var result []*chat.Message
	for _, m := range messageEnts {
		result = append(result, &chat.Message{
			Uuid:      m.UUID.String(),
			Name:      m.Name,
			Content:   m.Content,
			CreatedAt: timestamppb.New(m.CreatedAt),
		})
	}

	return result, c, nil
}

func getMessagesOrderOption(orderBy *chat.GetMessagesRequest_OrderBy) []message.OrderOption {
	if orderBy == nil {
		return []message.OrderOption{message.ByCreatedAt(sql.OrderDesc()), message.ByID(sql.OrderDesc())}
	}

	direction := sql.OrderDesc()
	if orderBy.GetDirection() == chat.OrderDirection_ASC {
		direction = sql.OrderAsc()
	}

	switch orderBy.GetField() {
	case chat.GetMessagesRequest_OrderBy_UUID:
		return []message.OrderOption{message.ByUUID(direction)}
	default:
		return []message.OrderOption{message.ByCreatedAt(direction), message.ByID(direction)}
	}
}

func getMessagesPaginationPredicates(c *Cursor[*ent.Message, *chat.GetMessagesRequest]) (predicate.Message, error) {
	index := map[string]predicate.Message{
		fmt.Sprintf("%s/%s", chat.OrderDirection_ASC.String(), chat.GetMessagesRequest_OrderBy_CREATED_AT.String()):  message.And(message.CreatedAtGTE(c.LastRow.CreatedAt), message.Or(message.CreatedAtGT(c.LastRow.CreatedAt), message.IDGT(c.LastRow.ID)), message.HasRoomWith(room.UUIDEQ(uuid.MustParse(c.OrigReq.RoomUuid)))),
		fmt.Sprintf("%s/%s", chat.OrderDirection_DESC.String(), chat.GetMessagesRequest_OrderBy_CREATED_AT.String()): message.And(message.CreatedAtLTE(c.LastRow.CreatedAt), message.Or(message.CreatedAtLT(c.LastRow.CreatedAt), message.IDLT(c.LastRow.ID)), message.HasRoomWith(room.UUIDEQ(uuid.MustParse(c.OrigReq.RoomUuid)))),
		fmt.Sprintf("%s/%s", chat.OrderDirection_ASC.String(), chat.GetMessagesRequest_OrderBy_UUID.String()):        message.And(message.UUIDGT(c.LastRow.UUID), message.HasRoomWith(room.UUIDEQ(uuid.MustParse(c.OrigReq.RoomUuid)))),
		fmt.Sprintf("%s/%s", chat.OrderDirection_DESC.String(), chat.GetMessagesRequest_OrderBy_UUID.String()):       message.And(message.UUIDLT(c.LastRow.UUID), message.HasRoomWith(room.UUIDEQ(uuid.MustParse(c.OrigReq.RoomUuid)))),
	}

	if c.OrigReq.OrderBy != nil {
		key := fmt.Sprintf("%s/%s", c.OrigReq.OrderBy.Direction.String(), c.OrigReq.OrderBy.Field.String())
		pred, ok := index[key]
		if !ok {
			return nil, errs.New(codes.InvalidArgument, errors.New("request orderBy contains invalid direction or field options"))
		}

		return pred, nil
	}

	return message.And(message.CreatedAtLTE(c.LastRow.CreatedAt), message.Or(message.CreatedAtLT(c.LastRow.CreatedAt), message.IDLT(c.LastRow.ID)), message.HasRoomWith(room.UUIDEQ(uuid.MustParse(c.OrigReq.RoomUuid)))), nil
}
