package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// memRegistry keeps reservations the way the registry's statements do.
type memRegistry struct {
	service.ProjectRegistry
	entries map[string]*domain.ProjectEntry
	before  time.Time
}

// Unsettled orders by id, which stands in for (created_at, project_id).
func (m *memRegistry) Unsettled(_ context.Context, before time.Time, after *domain.ProjectEntry, limit int) ([]*domain.ProjectEntry, error) {
	m.before = before
	ids := slices.Sorted(maps.Keys(m.entries))
	var out []*domain.ProjectEntry
	for _, id := range ids {
		e := m.entries[id]
		if after != nil && id <= after.ProjectID {
			continue
		}
		if e.State != domain.ProjectEntryActive && len(out) < limit {
			out = append(out, &domain.ProjectEntry{ProjectID: e.ProjectID, Cell: e.Cell, State: e.State})
		}
	}
	return out, nil
}

func (m *memRegistry) AbandonReservation(_ context.Context, id string) (bool, error) {
	e, ok := m.entries[id]
	if !ok || e.State != domain.ProjectEntryReserving {
		return false, nil
	}
	e.State = domain.ProjectEntryAbandoning
	return true, nil
}

func (m *memRegistry) DropReservation(_ context.Context, id string) error {
	if e, ok := m.entries[id]; ok && e.State != domain.ProjectEntryActive {
		delete(m.entries, id)
	}
	return nil
}

type cellsAnswering map[string]int

func (c cellsAnswering) AbandonIn(_ context.Context, cellID, projectID string) (int, []byte, error) {
	status, ok := c[cellID]
	if !ok {
		return 0, nil, errors.New("unreachable")
	}
	return status, nil, nil
}

// TestReservationsAreAbandonedBeforeTheirCellIsAsked: the sweeper marks a
// reservation abandoning first, so a create that finishes late cannot
// activate it; it drops the entry only once the cell removed the project,
// and keeps it for the next run while the cell cannot.
func TestReservationsAreAbandonedBeforeTheirCellIsAsked(t *testing.T) {
	reg := &memRegistry{entries: map[string]*domain.ProjectEntry{
		"proj_a": {ProjectID: "proj_a", Cell: "eu1", State: domain.ProjectEntryReserving},
		"proj_b": {ProjectID: "proj_b", Cell: "us1", State: domain.ProjectEntryReserving},
		"proj_c": {ProjectID: "proj_c", Cell: "eu1", State: domain.ProjectEntryAbandoning},
		"proj_d": {ProjectID: "proj_d", Cell: "eu1", State: domain.ProjectEntryActive},
	}}
	cells := cellsAnswering{"eu1": http.StatusNoContent, "us1": http.StatusServiceUnavailable}
	sweeper := NewProjectReservations(reg, cells)

	require.NoError(t, sweeper.Perform(context.Background()))
	assert.WithinDuration(t, time.Now().Add(-projectReservationAge), reg.before, time.Second, "a create in flight is left alone")
	assert.NotContains(t, reg.entries, "proj_a")
	assert.NotContains(t, reg.entries, "proj_c", "an abandon a run left half done is finished")
	require.Contains(t, reg.entries, "proj_b", "kept while its cell cannot remove it")
	assert.Equal(t, domain.ProjectEntryAbandoning, reg.entries["proj_b"].State, "and no create can activate it any more")
	assert.Equal(t, domain.ProjectEntryActive, reg.entries["proj_d"].State, "an active project is never touched")

	cells["us1"] = http.StatusNoContent
	require.NoError(t, sweeper.Perform(context.Background()))
	assert.NotContains(t, reg.entries, "proj_b")
	assert.Contains(t, reg.entries, "proj_d")
}

// TestAReservationThatTurnedActiveIsLeft: a create that activates between the
// sweeper's list and its abandon wins.
func TestAReservationThatTurnedActiveIsLeft(t *testing.T) {
	reg := &memRegistry{entries: map[string]*domain.ProjectEntry{
		"proj_a": {ProjectID: "proj_a", Cell: "eu1", State: domain.ProjectEntryReserving},
	}}
	cells := &countingCells{}
	sweeper := NewProjectReservations(&activatingRegistry{reg}, cells)
	require.NoError(t, sweeper.Perform(context.Background()))
	assert.Equal(t, domain.ProjectEntryActive, reg.entries["proj_a"].State)
	assert.Zero(t, cells.calls, "its cell is not asked to remove it")
}

type countingCells struct{ calls int }

func (c *countingCells) AbandonIn(context.Context, string, string) (int, []byte, error) {
	c.calls++
	return http.StatusNoContent, nil, nil
}

// activatingRegistry activates every entry just after listing it.
type activatingRegistry struct{ *memRegistry }

func (a *activatingRegistry) Unsettled(ctx context.Context, before time.Time, after *domain.ProjectEntry, limit int) ([]*domain.ProjectEntry, error) {
	out, err := a.memRegistry.Unsettled(ctx, before, after, limit)
	for _, e := range out {
		a.entries[e.ProjectID].State = domain.ProjectEntryActive
	}
	return out, err
}

// downCells fails every call to a cell it names and counts the calls.
type downCells struct {
	down  string
	calls map[string]int
}

func (c *downCells) AbandonIn(_ context.Context, cellID, _ string) (int, []byte, error) {
	c.calls[cellID]++
	if cellID == c.down {
		return 0, nil, errors.New("unreachable")
	}
	return http.StatusNoContent, nil, nil
}

// TestOneUnreachableCellHoldsUpNoOtherReservation: more stuck reservations
// of one cell than a batch holds, oldest first, do not keep the sweeper from
// a younger reservation of a healthy cell, and the unreachable cell is asked
// once a run, not once per entry.
func TestOneUnreachableCellHoldsUpNoOtherReservation(t *testing.T) {
	reg := &memRegistry{entries: map[string]*domain.ProjectEntry{}}
	for i := range projectReservationBatch + 10 {
		id := fmt.Sprintf("proj_%03d", i)
		reg.entries[id] = &domain.ProjectEntry{ProjectID: id, Cell: "us1", State: domain.ProjectEntryReserving}
	}
	reg.entries["proj_zzz"] = &domain.ProjectEntry{ProjectID: "proj_zzz", Cell: "eu1", State: domain.ProjectEntryReserving}
	cells := &downCells{down: "us1", calls: map[string]int{}}

	require.NoError(t, NewProjectReservations(reg, cells).Perform(context.Background()))
	assert.NotContains(t, reg.entries, "proj_zzz", "the healthy cell's reservation is settled in the same run")
	assert.Equal(t, 1, cells.calls["us1"], "the unreachable cell is asked once")
	assert.Len(t, reg.entries, projectReservationBatch+10, "every entry of the unreachable cell is kept")
	for id, e := range reg.entries {
		assert.Equal(t, domain.ProjectEntryAbandoning, e.State, "%s can no longer turn active", id)
	}
}
