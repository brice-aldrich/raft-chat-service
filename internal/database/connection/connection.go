package connection

import (
	"context"
	"raft-chat-service/ent"
)

type Connection interface {
	WithTx(ctx context.Context, fn func(ctx context.Context, tx *ent.Tx) error) error
	Close() error
	Ping(ctx context.Context) error
}
