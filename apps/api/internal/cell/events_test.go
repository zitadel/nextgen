package cell

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEventsAreHandedToTheControlPlaneSignedByTheirCell: a cell's batch
// reaches the control plane's answerer as it was queued, named by the cell
// that signed it; a failure to write it is the cell's error, so the batch
// stays queued; a batch no cell signed, or more than one batch, is refused.
func TestEventsAreHandedToTheControlPlaneSignedByTheirCell(t *testing.T) {
	secret := []byte("hop-secret")
	var (
		gotCell   string
		gotEvents []QueuedEvent
		failWrite error
	)
	cpCfg := sharedOf(Config{Secret: secret, Cells: []string{"eu1", "us1"}})
	(&Runtime{cfg: cpCfg}).SetEventAnswerer(func(_ context.Context, cellID string, events []QueuedEvent) error {
		gotCell, gotEvents = cellID, events
		return failWrite
	})
	srv := httptest.NewServer(&controlPlane{cfg: cpCfg, dir: &Directory{}})
	t.Cleanup(srv.Close)

	eu := Config{Self: "eu1", Secret: secret, Bases: map[string]string{controlPlanePath: srv.URL}}
	batch := []QueuedEvent{
		{Event: json.RawMessage(`{"id":"evt_1","event_type":"request.api"}`), WaitedMs: 12},
		{Event: json.RawMessage(`{"id":"evt_2","event_type":"request.api"}`)},
	}
	require.NoError(t, askEvents(t.Context(), eu, batch))
	assert.Equal(t, "eu1", gotCell)
	require.Len(t, gotEvents, 2)
	assert.JSONEq(t, string(batch[0].Event), string(gotEvents[0].Event))
	assert.Equal(t, int64(12), gotEvents[0].WaitedMs)
	assert.JSONEq(t, string(batch[1].Event), string(gotEvents[1].Event))

	failWrite = errors.New("database down")
	assert.Error(t, askEvents(t.Context(), eu, batch), "a batch the control plane did not write is the cell's to send again")
	failWrite = nil

	gotCell = ""
	stranger := Config{Self: "eu1", Secret: []byte("another-secret"), Bases: eu.Bases}
	assert.Error(t, askEvents(t.Context(), stranger, batch))
	assert.Empty(t, gotCell, "a batch no cell signed is not written")

	tooMany := make([]QueuedEvent, eventsBatch+1)
	for i := range tooMany {
		tooMany[i] = QueuedEvent{Event: json.RawMessage(`{}`)}
	}
	assert.Error(t, askEvents(t.Context(), eu, tooMany), "a hand-over is one batch")
	assert.Empty(t, gotCell)
}

// TestEventsGoNowhereWithoutAControlPlaneThatTakesThem: a cell that knows
// no control plane fails the hand-over, and a control plane without an
// answerer refuses it, so the events stay queued in both cases.
func TestEventsGoNowhereWithoutAControlPlaneThatTakesThem(t *testing.T) {
	cfg := Config{Self: "eu1", Secret: []byte("hop-secret")}
	events := []QueuedEvent{{Event: json.RawMessage(`{}`)}}
	assert.Error(t, askEvents(t.Context(), cfg, events))

	cpCfg := sharedOf(Config{Secret: []byte("hop-secret"), Cells: []string{"eu1"}})
	srv := httptest.NewServer(&controlPlane{cfg: cpCfg, dir: &Directory{}})
	t.Cleanup(srv.Close)
	cfg.Bases = map[string]string{controlPlanePath: srv.URL}
	assert.ErrorContains(t, askEvents(t.Context(), cfg, events), "503")
}
