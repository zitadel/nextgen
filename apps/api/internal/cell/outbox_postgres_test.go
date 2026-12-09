//go:build postgres_integration

package cell

import (
	"context"
	"errors"
	"testing"
	"time"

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
	o.drain(ctx)

	var n, oldest int
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*), min((event->>'n')::int) FROM zitadel_nextgen.cell_event_outbox`).Scan(&n, &oldest))
	assert.Equal(t, outboxMax, n)
	assert.Equal(t, 6, oldest, "the oldest are dropped")
}

// TestTheOutboxTrimDoesNotWaitOnAnotherInstance: the trim of a full queue
// gives up after eventsTimeout when another instance holds the oldest rows
// in a batch that stays open (an instance frozen mid-hand-over), so this
// instance's hand-overs go on.
func TestTheOutboxTrimDoesNotWaitOnAnotherInstance(t *testing.T) {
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
	frozen, err := admin.Begin(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = frozen.Rollback(context.Background()) })
	_, err = frozen.Exec(ctx, `SELECT seq FROM zitadel_nextgen.cell_event_outbox ORDER BY seq LIMIT 1 FOR UPDATE`)
	require.NoError(t, err)

	o := newOutbox(Config{Directory: dsn})
	o.send = func(context.Context, Config, []QueuedEvent) error { return errors.New("the control plane is down") }
	done := make(chan struct{})
	go func() {
		o.drain(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(eventsTimeout + 5*time.Second):
		t.Fatal("the trim waits on another instance's batch")
	}
}
