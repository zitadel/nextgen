package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// withTransaction runs fn in a transaction when client can Begin.
// *pgxpool.Pool → new tx; pgx.Tx → fn runs on it directly (joins the outer
// service Transaction, no savepoint round trips, as in the SQLite dialect).
// If client is not a beginner, runs fn on client as-is.
// The check looks through [tracedExecutor]; fn gets a traced tx.
//
// A caller that catches a SQL error and keeps using the same outer
// transaction needs [withSavepoint]: without one, Postgres refuses every
// further statement of the aborted transaction (25P02).
func withTransaction(ctx context.Context, client queryExecutor, fn func(ctx context.Context, tx queryExecutor) error) (err error) {
	if _, inTx := untraced(client).(pgx.Tx); inTx {
		return fn(ctx, client)
	}
	return withSavepoint(ctx, client, fn)
}

// withSavepoint is withTransaction that also begins inside an open
// transaction: pgx.Tx → savepoint, which a failed fn rolls back alone.
func withSavepoint(ctx context.Context, client queryExecutor, fn func(ctx context.Context, tx queryExecutor) error) (err error) {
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
