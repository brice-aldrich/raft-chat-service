package connection

import (
	"context"
	"fmt"
	"raft-chat-service/ent"
)

func withTx(ctx context.Context, client *ent.Client, fn func(ctx context.Context, tx *ent.Tx) error) (err error) {
	tx, err := client.Tx(ctx)
	if err != nil {
		return fmt.Errorf("failed to create database transaction: %w", err)
	}

	defer func() {
		if recoverErr := recover(); recoverErr != nil {
			if e, ok := recoverErr.(error); ok {
				err = e
			} else {
				panic(recoverErr)
			}
		}

		if err != nil {
			if rollBackErr := tx.Rollback(); rollBackErr != nil {
				err = fmt.Errorf("%w: %w", err, fmt.Errorf("failed to rollback database transaction: %w", rollBackErr))
			}
		} else {
			if commitErr := tx.Commit(); commitErr != nil {
				err = fmt.Errorf("failed to commit database transaction: %w", commitErr)
			}
		}
	}()

	return fn(ctx, tx)
}
