//go:build postgres_integration

package postgres

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/testdb"
)

// readOnlyFirstPool is a pool of one connection whose first connection is
// read-only, as a writer is after a switchover demoted it; the next one is
// writable, as the endpoint's new writer.
func readOnlyFirstPool(t *testing.T) (*Pool, *atomic.Int32) {
	t.Helper()
	ctx := context.Background()
	dsn, stop, err := testdb.PostgresDSN(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.MaxConns = 1
	var conns atomic.Int32
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		if conns.Add(1) == 1 {
			_, err := c.Exec(ctx, "SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY")
			return err
		}
		return nil
	}
	pgxPool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	p := newPool(pgxPool)
	t.Cleanup(func() { _ = p.Close(context.Background()) })
	return p, &conns
}

// TestAWriteTheOldWriterRefusedRunsOnTheNewOne: a statement and a
// transaction the old writer refused (read-only, 25006) run once more on a
// fresh connection, which reaches the new writer, and succeed; a
// transaction only where replay is turned on.
func TestAWriteTheOldWriterRefusedRunsOnTheNewOne(t *testing.T) {
	if os.Getenv("ZITADEL_TEST_POSTGRES_URL") == "" {
		t.Skip("needs a database whose sessions can be set read-only")
	}
	ctx := context.Background()
	table := "writer_change_" + strings.ToLower(strings.NewReplacer("-", "_", "/", "_").Replace(uniqueSuffix(t)))
	_, err := testPool.pool.Exec(ctx, "CREATE TABLE "+pgx.Identifier{table}.Sanitize()+" (v int)")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testPool.pool.Exec(context.Background(), "DROP TABLE "+pgx.Identifier{table}.Sanitize())
	})
	insert := "INSERT INTO " + pgx.Identifier{table}.Sanitize() + " (v) VALUES (1)"

	t.Run("statement", func(t *testing.T) {
		p, conns := readOnlyFirstPool(t)
		_, err := p.client().Exec(ctx, insert)
		require.NoError(t, err)
		assert.Equal(t, int32(2), conns.Load(), "the refused statement ran on a fresh connection")
	})
	t.Run("query row", func(t *testing.T) {
		p, conns := readOnlyFirstPool(t)
		var v int
		require.NoError(t, p.client().QueryRow(ctx, insert+" RETURNING v").Scan(&v))
		assert.Equal(t, 1, v)
		assert.Equal(t, int32(2), conns.Load())
	})
	t.Run("transaction without replay", func(t *testing.T) {
		p, _ := readOnlyFirstPool(t)
		runs := 0
		err := p.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			runs++
			_, err := tx.(transaction).tx.Exec(ctx, insert)
			return err
		})
		require.Error(t, err, "off by default: a callback may act outside the database")
		assert.Equal(t, 1, runs)
	})
	t.Run("transaction", func(t *testing.T) {
		p, conns := readOnlyFirstPool(t)
		p.replay = true
		runs := 0
		err := p.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			runs++
			_, err := tx.(transaction).tx.Exec(ctx, insert)
			return err
		})
		require.NoError(t, err)
		assert.Equal(t, 2, runs, "the refused transaction ran once more")
		assert.Equal(t, int32(2), conns.Load())
	})
	var n int
	require.NoError(t, testPool.pool.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&n))
	assert.Equal(t, 3, n, "each write landed once")
}
