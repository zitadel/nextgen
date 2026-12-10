//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The registry (D94) holds an entry for every project: the projects this
// database holds, active from their create on, and the reservations and
// active entries of projects a cell holds.
func TestProjectRegistryStatements(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		reserve := func(t *testing.T, cell string) *domain.ProjectEntry {
			t.Helper()
			entry := &domain.ProjectEntry{
				Name: "project-" + uniqueSuffix(t), Cell: cell, Jurisdiction: "EU",
				Origins: []domain.Origin{{Pattern: "https://app.example.com", Kind: domain.OriginKindPrimary}},
			}
			require.NoError(t, d.stmts.ReserveProject(t.Context(), entry))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), entry.ProjectID) })
			return entry
		}

		t.Run("a project this database holds has an active entry", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			entry, err := d.stmts.GetProjectEntry(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Equal(t, domain.ProjectEntryActive, entry.State)
			assert.Empty(t, entry.Cell)
			assert.Equal(t, project.Name, entry.Name)

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Empty(t, stored.Cell, "held here")

			err = d.stmts.DescribeProjectEntry(t.Context(), project.ID, "renamed", nil)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "a cell describes only what it holds")

			changed, err := d.stmts.DeleteProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.True(t, changed)
			_, err = d.stmts.GetProjectEntry(t.Context(), project.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "the entry goes with the project")
		})

		t.Run("a reservation is minted, invisible, and turns active once", func(t *testing.T) {
			entry := reserve(t, "eu1")
			require.NotEmpty(t, entry.ProjectID)
			assert.Equal(t, domain.ProjectEntryReserving, entry.State)
			assert.WithinDuration(t, time.Now(), entry.CreatedAt, 5*time.Second)

			_, err := d.stmts.GetProjectByID(t.Context(), entry.ProjectID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "nothing reads a reservation as a project")

			origins := []domain.Origin{{Pattern: "https://other.example.com", Kind: domain.OriginKindPrimary}}
			active, err := d.stmts.ActivateProject(t.Context(), entry.ProjectID, "as created", origins)
			require.NoError(t, err)
			assert.Equal(t, domain.ProjectEntryActive, active.State)
			assert.Equal(t, "as created", active.Name)
			assert.Equal(t, "eu1", active.Cell)
			assert.Equal(t, "EU", active.Jurisdiction)
			assert.Equal(t, origins, active.Origins)

			_, err = d.stmts.ActivateProject(t.Context(), entry.ProjectID, "again", nil)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "only a reservation turns active")

			project, err := d.stmts.GetProjectByID(t.Context(), entry.ProjectID)
			require.NoError(t, err)
			assert.Equal(t, "eu1", project.Cell, "read with the cell that holds it")
			assert.Equal(t, "as created", project.Name)

			require.NoError(t, d.stmts.DescribeProjectEntry(t.Context(), entry.ProjectID, "renamed", nil))
			got, err := d.stmts.GetProjectEntry(t.Context(), entry.ProjectID)
			require.NoError(t, err)
			assert.Equal(t, "renamed", got.Name)
			assert.Empty(t, got.Origins)

			changed, err := d.stmts.AbandonProjectReservation(t.Context(), entry.ProjectID)
			require.NoError(t, err)
			assert.False(t, changed, "an active entry is never abandoned")
			changed, err = d.stmts.DropProjectReservation(t.Context(), entry.ProjectID)
			require.NoError(t, err)
			assert.False(t, changed, "nor dropped")
		})

		t.Run("an abandoned reservation cannot turn active and is dropped", func(t *testing.T) {
			entry := reserve(t, "eu1")
			changed, err := d.stmts.AbandonProjectReservation(t.Context(), entry.ProjectID)
			require.NoError(t, err)
			assert.True(t, changed)
			changed, err = d.stmts.AbandonProjectReservation(t.Context(), entry.ProjectID)
			require.NoError(t, err)
			assert.False(t, changed, "one sweep takes it")

			_, err = d.stmts.ActivateProject(t.Context(), entry.ProjectID, entry.Name, nil)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "a create that finishes late loses")

			changed, err = d.stmts.DropProjectReservation(t.Context(), entry.ProjectID)
			require.NoError(t, err)
			assert.True(t, changed)
			_, err = d.stmts.GetProjectEntry(t.Context(), entry.ProjectID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("unsettled lists the old entries that are not active", func(t *testing.T) {
			reserving := reserve(t, "eu1")
			abandoning := reserve(t, "us1")
			_, err := d.stmts.AbandonProjectReservation(t.Context(), abandoning.ProjectID)
			require.NoError(t, err)
			active := reserve(t, "eu1")
			_, err = d.stmts.ActivateProject(t.Context(), active.ProjectID, active.Name, nil)
			require.NoError(t, err)

			ids := func(before time.Time) []string {
				entries, err := d.stmts.UnsettledProjectEntries(t.Context(), before, nil, 1000)
				require.NoError(t, err)
				var out []string
				for _, e := range entries {
					out = append(out, e.ProjectID)
				}
				return out
			}
			assert.NotContains(t, ids(reserving.CreatedAt.Add(-time.Minute)), reserving.ProjectID, "a create in flight is left alone")
			later := ids(time.Now().Add(time.Minute))
			assert.Contains(t, later, reserving.ProjectID)
			assert.Contains(t, later, abandoning.ProjectID)
			assert.NotContains(t, later, active.ProjectID)
		})

		t.Run("unsettled pages past the entries a sweep could not settle", func(t *testing.T) {
			first, second := reserve(t, "us1"), reserve(t, "eu1")
			before := time.Now().Add(time.Minute)
			// Other tests reserve in parallel: page through all of it and
			// check the order and that both entries come back once.
			var seen []*domain.ProjectEntry
			var after *domain.ProjectEntry
			for {
				page, err := d.stmts.UnsettledProjectEntries(t.Context(), before, after, 1)
				require.NoError(t, err)
				if len(page) == 0 {
					break
				}
				require.Len(t, page, 1)
				seen = append(seen, page[0])
				after = page[0]
			}
			var got []string
			for i, e := range seen {
				if i > 0 {
					prev := seen[i-1]
					assert.True(t, prev.CreatedAt.Before(e.CreatedAt) ||
						(prev.CreatedAt.Equal(e.CreatedAt) && prev.ProjectID < e.ProjectID), "ordered by created_at, project_id")
				}
				if e.ProjectID == first.ProjectID || e.ProjectID == second.ProjectID {
					got = append(got, e.ProjectID)
				}
			}
			assert.ElementsMatch(t, []string{first.ProjectID, second.ProjectID}, got, "each once")
		})

		t.Run("a deployment sink keeps its place in a project a cell holds", func(t *testing.T) {
			if d.name == "sqlite" {
				t.Skip("a SQLite server holds every project itself")
			}
			entry := reserve(t, "eu1")
			_, err := d.stmts.ActivateProject(t.Context(), entry.ProjectID, entry.Name, nil)
			require.NoError(t, err)

			sink := &domain.EventSink{
				Type:    domain.EventSinkTypeWebhook,
				Scope:   domain.EventSinkScopeDeployment,
				URL:     "https://example.invalid/sink-" + uniqueSuffix(t),
				Enabled: true,
			}
			require.NoError(t, d.stmts.EnsureEventSink(t.Context(), sink))
			at := time.Now().UTC().Truncate(time.Microsecond)
			require.NoError(t, d.stmts.UpsertEventSinkCursor(t.Context(), &domain.EventSinkCursor{
				SinkID: sink.ID, ProjectID: entry.ProjectID, LastCreatedAt: at, LastEventID: "evt-1",
			}), "the shipper saves its place, or it sends the same events on every run")
			got, err := d.stmts.GetEventSinkCursor(t.Context(), sink.ID, entry.ProjectID)
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, "evt-1", got.LastEventID)

			_, err = d.stmts.DeleteProjectByID(t.Context(), entry.ProjectID)
			require.NoError(t, err)
			got, err = d.stmts.GetEventSinkCursor(t.Context(), sink.ID, entry.ProjectID)
			require.NoError(t, err)
			assert.Nil(t, got, "the cursor goes with the entry")
		})

		t.Run("an entry's id is unique", func(t *testing.T) {
			entry := reserve(t, "eu1")
			err := d.stmts.ReserveProject(t.Context(), &domain.ProjectEntry{ProjectID: entry.ProjectID, Name: "twin", Cell: "us1"})
			assert.ErrorIs(t, err, new(database.UniqueError))
			err = d.stmts.CreateProject(t.Context(), newTestProject(entry.ProjectID))
			assert.ErrorIs(t, err, new(database.UniqueError), "no project is created under a reserved id")
		})
	})
}
