package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// withTransaction runs fn in a transaction when client can Begin.
// *pgxpool.Pool → new tx; pgx.Tx → savepoint (joins outer service Transaction).
// If client is not a beginner, runs fn on client as-is.
// The check looks through [tracedExecutor]; fn gets a traced tx.
//
// On CockroachDB a transaction it opens (not a savepoint, whose outer
// transaction retries) is re-run after a serialization failure; fn must be
// replayable, as the storage rules require.
func withTransaction(ctx context.Context, client queryExecutor, fn func(ctx context.Context, tx queryExecutor) error) error {
	if _, inTx := untraced(client).(pgx.Tx); cockroach.Load() && !inTx {
		return retryCockroach(ctx, func() error { return withTransactionOnce(ctx, client, fn) })
	}
	return withTransactionOnce(ctx, client, fn)
}

func withTransactionOnce(ctx context.Context, client queryExecutor, fn func(ctx context.Context, tx queryExecutor) error) (err error) {
	beginner, ok := untraced(client).(interface {
		Begin(ctx context.Context) (pgx.Tx, error)
	})
	if !ok {
		return fn(ctx, client)
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			err = errors.Join(err, tx.Rollback(ctx))
			return
		}
		err = tx.Commit(ctx)
	}()
	return fn(ctx, traced(tx))
}
