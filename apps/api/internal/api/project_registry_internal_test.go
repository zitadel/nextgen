package api

import (
	"context"
	"errors"
	"net/http"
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

func (m *memRegistry) Unsettled(_ context.Context, before time.Time, limit int) ([]*domain.ProjectEntry, error) {
	m.before = before
	var out []*domain.ProjectEntry
	for _, id := range []string{"proj_a", "proj_b", "proj_c", "proj_d"} {
		if e, ok := m.entries[id]; ok && e.State != domain.ProjectEntryActive && len(out) < limit {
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

func (a *activatingRegistry) Unsettled(ctx context.Context, before time.Time, limit int) ([]*domain.ProjectEntry, error) {
	out, err := a.memRegistry.Unsettled(ctx, before, limit)
	for _, e := range out {
		a.entries[e.ProjectID].State = domain.ProjectEntryActive
	}
	return out, err
}
