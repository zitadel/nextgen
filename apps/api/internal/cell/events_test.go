package cell

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTheOutboxKeepsItsNewestEvents runs against Postgres
// (ZITADEL_TEST_POSTGRES_URL) as the cell's database: while the control
// plane takes no events, the queue keeps the newest outboxMax and drops the
// oldest.
func TestTheOutboxKeepsItsNewestEvents(t *testing.T) {
	dsn := os.Getenv("ZITADEL_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("ZITADEL_TEST_POSTGRES_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	_, err = admin.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS zitadel_nextgen; DROP TABLE IF EXISTS zitadel_nextgen.cell_event_outbox; `+outboxDDL)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DROP TABLE IF EXISTS zitadel_nextgen.cell_event_outbox`)
	})
	_, err = admin.Exec(ctx, `INSERT INTO zitadel_nextgen.cell_event_outbox (event) SELECT jsonb_build_object('n', n) FROM generate_series(1, $1::int) n`, outboxMax+5)
	require.NoError(t, err)

	o := newOutbox(Config{Directory: dsn})
	o.send = func(context.Context, Config, []QueuedEvent) error { return errors.New("the control plane is down") }
	o.Send(ctx)

	var n, oldest int
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*), min((event->>'n')::int) FROM zitadel_nextgen.cell_event_outbox`).Scan(&n, &oldest))
	assert.Equal(t, outboxMax, n)
	assert.Equal(t, 6, oldest, "the oldest are dropped")
}
