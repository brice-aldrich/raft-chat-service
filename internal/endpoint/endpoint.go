package endpoint

import (
	"context"
	"errors"
	"fmt"
	"raft-chat-service/ent"
	"raft-chat-service/gen/grpc/chat"
	"raft-chat-service/internal/database"
	"raft-chat-service/internal/errs"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
)

var (
	errCreateRoomMissingName         = errors.New("missing room name")
	errCreateRoomNameTooLarge        = errors.New("room name must be less than 100 characters")
	errCreateRoomDescriptionTooLarge = errors.New("room description must be less than 500 characters")

	errFailedToEncodeCursor = errors.New("failed to encode cursor")

	errSendMessageInvalidRoomUUID = errors.New("invalid room uuid")
	errSendMessageMissingName     = errors.New("message must have an name")
	errSendMessageMissingContent  = errors.New("message is missing content")
)

type endpoint struct {
	chat.UnimplementedChatServer

	ops database.Ops
}

// New returns an implemntation of the gRPC ChatServer
func New(ops database.Ops) chat.ChatServer {
	return &endpoint{
		ops: ops,
	}
}

// CreateRoom creates a new chat room
func (e endpoint) CreateRoom(ctx context.Context, req *chat.CreateRoomRequest) (*chat.CreateRoomResponse, error) {
	if len(req.GetName()) == 0 {
		return nil, errs.New(codes.InvalidArgument, errCreateRoomMissingName)
	}

	if len(req.GetName()) > 100 {
		return nil, errs.New(codes.InvalidArgument, errCreateRoomNameTooLarge)
	}

	if req.Description != nil {
		if len(req.GetDescription()) > 500 {
			return nil, errs.New(codes.InvalidArgument, errCreateRoomDescriptionTooLarge)
		}
	}

	var createdRoom *chat.Room
	err := e.ops.GetConnection().WithTx(ctx, func(ctx context.Context, tx *ent.Tx) error {
		room, err := e.ops.CreateRoom(ctx, tx, &chat.Room{
			Name:        req.Name,
			Description: req.Description,
		})
		if err != nil {
			return err
		}
		createdRoom = room

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &chat.CreateRoomResponse{
		Room: createdRoom,
	}, nil
}

// GetRooms is an extra endpoint, not in the assignment, to list the rooms with pagination.
func (e endpoint) GetRooms(ctx context.Context, req *chat.GetRoomsRequest) (resp *chat.GetRoomsResponse, err error) {
	var (
		rooms  []*chat.Room
		cursor *database.Cursor[*ent.Room, *chat.GetRoomsRequest]
	)

	err = e.ops.GetConnection().WithTx(ctx, func(ctx context.Context, tx *ent.Tx) error {
		rooms, cursor, err = e.ops.GetRooms(ctx, tx, &chat.GetRoomsRequest{})
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	var cursorMetadata *chat.CursorMetadata
	if cursor != nil {
		next, err := database.CursorEncode(cursor)
		if err != nil {
			return nil, errs.New(codes.Internal, errFailedToEncodeCursor, errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToEncodeCursor, err)))
		}

		cursorMetadata = &chat.CursorMetadata{
			NextCursor:  next,
			CurrentPage: cursor.CurrentPage,
			TotalPages:  cursor.TotalPages,
			TotalItems:  cursor.TotalCount,
		}
	}

	return &chat.GetRoomsResponse{
		Rooms:          rooms,
		CursorMetadata: cursorMetadata,
	}, nil
}

// SendMessage sends a message to a room identified by uuid
func (e endpoint) SendMessage(ctx context.Context, req *chat.SendMessageRequest) (*chat.SendMessageResponse, error) {
	rUUID, err := uuid.Parse(req.RoomUuid)
	if err != nil {
		return nil, errs.New(codes.InvalidArgument, errSendMessageInvalidRoomUUID)
	}
	if len(req.Name) == 0 {
		return nil, errs.New(codes.InvalidArgument, errSendMessageMissingName)
	}

	if len(req.Content) == 0 {
		return nil, errs.New(codes.InvalidArgument, errSendMessageMissingContent)
	}

	var createdMessage *chat.Message
	err = e.ops.GetConnection().WithTx(ctx, func(ctx context.Context, tx *ent.Tx) error {
		message, err := e.ops.CreateMessage(ctx, tx, &chat.Message{
			Name:    req.Name,
			Content: req.Content,
		}, rUUID)
		if err != nil {
			return err
		}
		createdMessage = message

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &chat.SendMessageResponse{
		MessageUuid: createdMessage.Uuid,
		CreatedAt:   createdMessage.CreatedAt,
	}, nil
}

// GetMessages gets messages from a room identified by uuid with pagination
func (e endpoint) GetMessages(ctx context.Context, req *chat.GetMessagesRequest) (resp *chat.GetMessagesResponse, err error) {
	var (
		messages []*chat.Message
		cursor   *database.Cursor[*ent.Message, *chat.GetMessagesRequest]
	)

	err = e.ops.GetConnection().WithTx(ctx, func(ctx context.Context, tx *ent.Tx) error {
		messages, cursor, err = e.ops.GetMessages(ctx, tx, req)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	var cursorMetadata *chat.CursorMetadata
	if cursor != nil {
		next, err := database.CursorEncode(cursor)
		if err != nil {
			return nil, errs.New(codes.Internal, errFailedToEncodeCursor, errs.WithInternalError(fmt.Errorf("%w: %w", errFailedToEncodeCursor, err)))
		}

		cursorMetadata = &chat.CursorMetadata{
			NextCursor:  next,
			CurrentPage: cursor.CurrentPage,
			TotalPages:  cursor.TotalPages,
			TotalItems:  cursor.TotalCount,
		}
	}

	return &chat.GetMessagesResponse{
		Messages:       messages,
		CursorMetadata: cursorMetadata,
	}, nil
}
