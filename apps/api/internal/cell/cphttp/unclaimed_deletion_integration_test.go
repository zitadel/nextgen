//go:build postgres_integration || sqlite_integration

package cphttp_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	storagedb "github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// ADR 046, amendment of 2026-12-16: a cell deletes its projects nobody
// claimed once the window has passed, records project.expired, and tells the
// platform through its outbox. The cell here shares the platform's database,
// as the built-in cell does.
func TestACellDeletesItsUnclaimedProjects(t *testing.T) {
	require.NotEmpty(t, databases)
	for _, d := range databases {
		t.Run(d.name, func(t *testing.T) {
			p := newPlatform(t, d)
			home := p.joinedCell()
			ctx := t.Context()
			stmts := p.db.Statements()

			// unclaimed is a project of home's that no team holds.
			id, err := stmts.NewManagedID(string(domain.ProjectIDPrefix(home.id)))
			require.NoError(t, err)
			unclaimed := &domain.Project{ID: id, Name: "unclaimed", Origins: []domain.Origin{}}
			require.NoError(t, stmts.CreateProject(ctx, unclaimed))
			t.Cleanup(func() {
				_, _ = p.db.Statements().DeleteProjectByID(context.Background(), id)
				_, _ = p.db.Statements().DeleteProjectRegistryEntry(context.Background(), id)
			})
			entry, err := domain.NewProjectRegistryEntry(unclaimed)
			require.NoError(t, err)
			require.NoError(t, stmts.PutProjectRegistryEntry(ctx, entry))

			// claimed is one of home's the platform holds for a team.
			summary := p.newCellProject(home.id)
			credential, _, teamID := p.teamAdmin()
			_, err = home.client.CompleteClaim(ctx, cell.ClaimCompleteRequest{Credential: credential, TeamID: teamID, Project: summary})
			require.NoError(t, err)

			sync := service.CellOutbox{PlatformProjectID: p.projectID}
			run := func(t *testing.T, after time.Duration, cfg service.UnclaimedDeletionConfig) []string {
				t.Helper()
				clock := func() time.Time { return time.Now().Add(after) }
				report, err := service.NewUnclaimedDeletionWithClock(p.db, sync, home.id, cfg, clock).Perform(ctx)
				require.NoError(t, err)
				ids := make([]string, 0, len(report.Deleted))
				for _, project := range report.Deleted {
					ids = append(ids, project.ProjectID)
				}
				return ids
			}
			deletions := func(t *testing.T) []*domain.CellOutboxItem {
				t.Helper()
				items, err := stmts.ListDueCellOutbox(ctx, time.Now().Add(24*time.Hour), 1000)
				require.NoError(t, err)
				var mine []*domain.CellOutboxItem
				for _, item := range items {
					if item.ProjectID == unclaimed.ID && item.Kind == domain.CellOutboxDeletion {
						mine = append(mine, item)
					}
				}
				return mine
			}
			exists := func(t *testing.T, projectID string) bool {
				t.Helper()
				_, err := stmts.GetProjectByID(ctx, projectID)
				if err == nil {
					return true
				}
				require.ErrorIs(t, err, new(storagedb.NoRowFoundError))
				return false
			}

			t.Run("nothing goes before the window has passed", func(t *testing.T) {
				assert.Empty(t, run(t, 13*24*time.Hour, service.UnclaimedDeletionConfig{}))
				assert.True(t, exists(t, unclaimed.ID))
			})

			t.Run("a dry run reports what it would delete, and deletes nothing", func(t *testing.T) {
				assert.Equal(t, []string{unclaimed.ID}, run(t, 15*24*time.Hour, service.UnclaimedDeletionConfig{DryRun: true}))
				assert.True(t, exists(t, unclaimed.ID))
				assert.Empty(t, deletions(t))
			})

			t.Run("after the window the project goes, with an event, and the platform is told", func(t *testing.T) {
				assert.Equal(t, []string{unclaimed.ID}, run(t, 15*24*time.Hour, service.UnclaimedDeletionConfig{}),
					"the claimed project stays")
				assert.False(t, exists(t, unclaimed.ID))
				assert.True(t, exists(t, summary.ProjectID), "the claimed project stays")
				_, err := stmts.GetProjectRegistryEntry(ctx, unclaimed.ID)
				require.ErrorIs(t, err, new(storagedb.NoRowFoundError))

				opts := events.ListOptions(unclaimed.ID, 10)
				opts.Filter = storagedb.And(opts.Filter, storagedb.Equal(storagedb.Col(domain.EventFieldEventType), string(domain.EventTypeProjectExpired)))
				page, err := stmts.ListEvents(ctx, opts)
				require.NoError(t, err)
				require.Len(t, page.Items, 1)
				ev := page.Items[0]
				require.NotNil(t, ev.ActorType)
				assert.Equal(t, domain.EventActorTypeSystem, *ev.ActorType)
				var payload domain.ProjectExpiredPayload
				require.NoError(t, json.Unmarshal(ev.Payload, &payload))
				assert.True(t, domain.ClaimDeadline(unclaimed.CreatedAt).Equal(payload.ClaimDeadline))

				queued := deletions(t)
				require.Len(t, queued, 1, "the deletion waits in the outbox for the platform")
				var deletion cell.ProjectDeletion
				require.NoError(t, json.Unmarshal(queued[0].Payload, &deletion))
				require.NoError(t, home.client.SendDeletion(ctx, deletion), "the platform takes it")
				_, err = stmts.DeleteCellOutbox(ctx, queued[0].Seq, queued[0].Revision)
				require.NoError(t, err)
			})

			t.Run("a second run deletes nothing again", func(t *testing.T) {
				assert.Empty(t, run(t, 15*24*time.Hour, service.UnclaimedDeletionConfig{}))
				assert.Empty(t, deletions(t))
			})
		})
	}
}
