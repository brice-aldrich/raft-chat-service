package connection

import (
	"context"
	"fmt"
	"raft-chat-service/ent"

	"entgo.io/ent/dialect"
	_ "github.com/mattn/go-sqlite3"
)

type sqlite struct {
	client *ent.Client
}

// NewSQLite returns a new SQLite in memory database connection.
// This implementation of Connection is really only meant to be used for writing tests.
func NewSQLite(ctx context.Context) (Connection, error) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&cache=shared&_fk=1")
	if err != nil {
		return nil, fmt.Errorf("failed to open in memory SQLite database: %w", err)
	}

	if err := client.Schema.Create(ctx); err != nil {
		return nil, fmt.Errorf("failed to apply schema to sqlite in memory database: %w", err)
	}

	return sqlite{
		client: client,
	}, nil
}

func (c sqlite) WithTx(ctx context.Context, fn func(ctx context.Context, tx *ent.Tx) error) error {
	return withTx(ctx, c.client, fn)
}

func (c sqlite) Close() error {
	return c.client.Close()
}

func (c sqlite) Ping(ctx context.Context) error {
	return nil
}
