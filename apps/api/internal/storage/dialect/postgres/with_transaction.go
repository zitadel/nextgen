package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/zitadel/nextgen/internal/pgxbench"
)

// withTransaction runs fn in a transaction when client can Begin.
// *pgxpool.Pool → new tx; pgx.Tx → savepoint (joins outer service Transaction).
// If client is not a beginner, runs fn on client as-is.
// The check looks through [tracedExecutor]; fn gets a traced tx.
func withTransaction(ctx context.Context, client queryExecutor, fn func(ctx context.Context, tx queryExecutor) error) (err error) {
	b, ok := untraced(client).(beginner)
	if !ok {
		return fn(ctx, client)
	}
	if _, nested := b.(pgx.Tx); !nested {
		ctx = pgxbench.Start(ctx, "tx")
		defer pgxbench.End(ctx, "tx")
	}
	ctx, end := startTransaction(ctx, b)
	defer end(&err)
	tx, err := b.Begin(ctx)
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
