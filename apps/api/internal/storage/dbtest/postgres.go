//go:build postgres_integration

package dbtest

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"

	v2postgres "github.com/zitadel/nextgen/internal/storage/dialect/postgres"
	"github.com/zitadel/nextgen/internal/storage/testdb"
)

// Postgres returns a connected v2 pool for the Postgres integration tests.
// If ZITADEL_TEST_POSTGRES_URL is set, it connects to that database (no Docker
// required); otherwise it starts a Postgres testcontainer. The returned stop
// function is always non-nil and safe to defer.
func Postgres(ctx context.Context) (Pool, func(), error) {
	dsn, stop, err := testdb.PostgresDSN(ctx)
	if err != nil {
		return nil, nil, err
	}

	dialect, err := v2postgres.DecodeConfig(dsn)
	if err != nil {
		stop()
		return nil, nil, err
	}
	pool, err := dialect.Connect(ctx)
	if err != nil {
		stop()
		return nil, nil, err
	}
	if err := pool.Migrate(ctx); err != nil {
		_ = pool.Close(ctx)
		stop()
		return nil, nil, err
	}
	// Every test database belongs to the default cell, as an `all` server's
	// does, so the projects tests create carry its id.
	if err := pool.BindCell(ctx, domain.DefaultCellID); err != nil {
		_ = pool.Close(ctx)
		stop()
		return nil, nil, err
	}
	out, err := asPool(pool)
	if err != nil {
		_ = pool.Close(ctx)
		stop()
		return nil, nil, err
	}
	return out, stop, nil
}
