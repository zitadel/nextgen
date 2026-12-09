//go:build postgres_integration

package cell

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTheOutboxKeepsItsNewestEvents: while the control plane takes no
// events, a cell's queue keeps the newest outboxMax and drops the oldest.
func TestTheOutboxKeepsItsNewestEvents(t *testing.T) {
	ctx := context.Background()
	dsn, admin := migratedDSN(t)
	require.NoError(t, migrate(ctx, Config{Self: "eu1", Directory: dsn}))
	_, err := admin.Exec(ctx, `TRUNCATE zitadel_nextgen.cell_event_outbox`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `TRUNCATE zitadel_nextgen.cell_event_outbox`)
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
