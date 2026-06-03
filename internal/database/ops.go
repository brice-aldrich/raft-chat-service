package database

import (
	"context"
	"raft-chat-service/ent"
	"raft-chat-service/gen/grpc/chat"
	"raft-chat-service/internal/database/connection"

	"github.com/google/uuid"
)

type Ops interface {
	CreateRoom(ctx context.Context, tx *ent.Tx, room *chat.Room) (*chat.Room, error)
	GetRooms(ctx context.Context, tx *ent.Tx, req *chat.GetRoomsRequest) (rooms []*chat.Room, c *Cursor[*ent.Room, *chat.GetRoomsRequest], err error)
	CreateMessage(ctx context.Context, tx *ent.Tx, message *chat.Message, roomUUID uuid.UUID) (*chat.Message, error)
	GetMessages(ctx context.Context, tx *ent.Tx, req *chat.GetMessagesRequest) (messages []*chat.Message, c *Cursor[*ent.Message, *chat.GetMessagesRequest], err error)

	GetConnection() connection.Connection
}

type ops struct {
	conn connection.Connection
}

func New(conn connection.Connection) Ops {
	return &ops{
		conn: conn,
	}
}

func (o ops) GetConnection() connection.Connection {
	return o.conn
}

// getLimit takes in a paginate-able request limit and determines whether to use maximum/default of 20 or the user provided limit.
// The limit aligns with this part of the assignment: https://gist.github.com/ccampo133/4f7e0e74a372216e285575aac50cc796#requirements
func getLimit(reqLimit *int32) int {
	if reqLimit == nil {
		return 20 // default to maximum
	}

	if *reqLimit == 0 {
		return 20 // default to maximum
	}

	if *reqLimit > 20 {
		return 20 // enforce maximum
	}

	return int(*reqLimit)
}
