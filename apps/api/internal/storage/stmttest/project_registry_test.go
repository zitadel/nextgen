//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ADR 103 §11: a project the dialect mints names the cell its pool is bound
// to; the test pools are bound to the default cell.
func TestProjectStatements_CreateMintsTheIDInTheCell(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		project := &domain.Project{Name: "project-" + uniqueSuffix(t), Origins: []domain.Origin{}}
		require.NoError(t, d.stmts.CreateProject(t.Context(), project))
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })

		assert.Regexp(t, `^proj_local_[0-9A-HJKMNP-TV-Z]{26}$`, project.ID)
		cell, ok := domain.ProjectCell(project.ID)
		require.True(t, ok)
		assert.Equal(t, domain.DefaultCellID, cell)

		// Through a transaction as through the pool.
		require.NoError(t, d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			inTx := &domain.Project{Name: "project-" + uniqueSuffix(t), Origins: []domain.Origin{}}
			if err := tx.Statements().CreateProject(ctx, inTx); err != nil {
				return err
			}
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), inTx.ID) })
			assert.Regexp(t, `^proj_local_`, inTx.ID)
			return nil
		}))
	})
}

func TestProjectRegistryStatements(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := uniqueProjectID(t)
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectRegistryEntry(context.Background(), projectID) })

		_, err := d.stmts.GetProjectRegistryEntry(t.Context(), projectID)
		require.ErrorIs(t, err, new(database.NoRowFoundError), "no entry before it is put")

		// Updating or claiming a project without an entry leaves it without one.
		require.NoError(t, d.stmts.UpdateProjectRegistrySummary(t.Context(), projectID, "x", nil, time.Now()))
		require.NoError(t, d.stmts.ClaimProjectRegistryEntry(t.Context(), projectID, "team_x", time.Now()))
		_, err = d.stmts.GetProjectRegistryEntry(t.Context(), projectID)
		require.ErrorIs(t, err, new(database.NoRowFoundError))

		created := time.Now().UTC().Truncate(time.Microsecond)
		entry := &domain.ProjectRegistryEntry{
			ProjectID: projectID,
			CellID:    domain.DefaultCellID,
			Name:      "Acme",
			Origins: []domain.Origin{
				{Pattern: "https://acme.test", Kind: domain.OriginKindPrimary},
				{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview},
			},
			CreatedAt: created,
			UpdatedAt: created,
		}
		require.NoError(t, d.stmts.PutProjectRegistryEntry(t.Context(), entry))
		got, err := d.stmts.GetProjectRegistryEntry(t.Context(), projectID)
		require.NoError(t, err)
		assert.Equal(t, entry, got, "an unclaimed project: no holding team, no claim")

		updated := created.Add(time.Minute)
		// The kind of each origin is kept beside its pattern.
		require.NoError(t, d.stmts.UpdateProjectRegistrySummary(t.Context(), projectID, "Acme renamed",
			[]domain.Origin{{Pattern: "https://*--acme.netlify.app", Kind: domain.OriginKindPreview}}, updated))
		got, err = d.stmts.GetProjectRegistryEntry(t.Context(), projectID)
		require.NoError(t, err)
		assert.Equal(t, []domain.Origin{{Pattern: "https://*--acme.netlify.app", Kind: domain.OriginKindPreview}}, got.Origins)
		require.NoError(t, d.stmts.UpdateProjectRegistrySummary(t.Context(), projectID, "Acme renamed", nil, updated))
		got, err = d.stmts.GetProjectRegistryEntry(t.Context(), projectID)
		require.NoError(t, err)
		assert.Equal(t, "Acme renamed", got.Name)
		assert.Equal(t, []domain.Origin{}, got.Origins)
		assert.True(t, updated.Equal(got.UpdatedAt))
		assert.True(t, created.Equal(got.CreatedAt))

		claimed := created.Add(2 * time.Minute)
		require.NoError(t, d.stmts.ClaimProjectRegistryEntry(t.Context(), projectID, "team_holding", claimed))
		got, err = d.stmts.GetProjectRegistryEntry(t.Context(), projectID)
		require.NoError(t, err)
		assert.Equal(t, "team_holding", got.HoldingTeamID)
		require.NotNil(t, got.ClaimedAt)
		assert.True(t, claimed.Equal(*got.ClaimedAt))
		assert.Equal(t, "Acme renamed", got.Name, "a claim leaves the summary as it is")

		// A put replaces the entry whole.
		entry.Name = "Acme again"
		require.NoError(t, d.stmts.PutProjectRegistryEntry(t.Context(), entry))
		got, err = d.stmts.GetProjectRegistryEntry(t.Context(), projectID)
		require.NoError(t, err)
		assert.Equal(t, entry, got)

		deleted, err := d.stmts.DeleteProjectRegistryEntry(t.Context(), projectID)
		require.NoError(t, err)
		assert.True(t, deleted)
		deleted, err = d.stmts.DeleteProjectRegistryEntry(t.Context(), projectID)
		require.NoError(t, err)
		assert.False(t, deleted)
		_, err = d.stmts.GetProjectRegistryEntry(t.Context(), projectID)
		require.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

// ADR 103 §11: the database keeps the cell it was first bound to. Binding it
// again to that cell is a no-op; binding it to another is refused with
// cell.id_mismatch, and leaves the pool in its cell.
func TestPool_BindCellKeepsTheDatabasesCell(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		binder, ok := d.pool.(interface {
			BindCell(ctx context.Context, cellID string) error
		})
		require.True(t, ok, "the dialect's pool binds a cell")

		require.NoError(t, binder.BindCell(t.Context(), domain.DefaultCellID))

		err := binder.BindCell(t.Context(), "eu1")
		var mismatch domain.Error
		require.ErrorAs(t, err, &mismatch)
		assert.Equal(t, cell.ErrCodeCellMismatch, mismatch.Code)

		project := &domain.Project{Name: "project-" + uniqueSuffix(t), Origins: []domain.Origin{}}
		require.NoError(t, d.pool.Statements().CreateProject(t.Context(), project))
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
		assert.Regexp(t, `^proj_local_`, project.ID, "a refused bind leaves the pool in its cell")
	})
}

// ADR 046, amendment of 2026-12-16: the cell.unclaimed_deletion job reads the
// cell's projects that this database holds and no team holds, oldest first,
// a page at a time.
func TestProjectRegistryStatements_ListUnclaimedProjects(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		// A cell of the test's own, so other tests' projects stay out.
		cellID := "t" + strings.ToLower(rand.Text())[:12]
		base := time.Now().UTC().Add(-30 * 24 * time.Hour).Truncate(time.Microsecond)
		put := func(at time.Duration, cell string, row bool) string {
			t.Helper()
			id := uniqueProjectID(t)
			if row {
				require.NoError(t, d.stmts.CreateProject(ctx, newTestProject(id)))
				t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), id) })
			}
			require.NoError(t, d.stmts.PutProjectRegistryEntry(ctx, &domain.ProjectRegistryEntry{
				ProjectID: id, CellID: cell, Name: "x", CreatedAt: base.Add(at), UpdatedAt: base.Add(at),
			}))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectRegistryEntry(context.Background(), id) })
			return id
		}
		first := put(0, cellID, true)
		claimed := put(time.Second, cellID, true)
		require.NoError(t, d.stmts.ClaimProjectRegistryEntry(ctx, claimed, "team_x", base.Add(time.Hour)))
		second := put(2*time.Second, cellID, true)
		put(3*time.Second, cellID, false)        // held by no row here: a project of this cell kept elsewhere
		put(4*time.Second, "o"+cellID[1:], true) // another cell's
		put(48*time.Hour, cellID, true)          // created after the cutoff

		cutoff := base.Add(24 * time.Hour)
		ids := func(projects []domain.UnclaimedProject) []string {
			out := make([]string, len(projects))
			for i, p := range projects {
				out[i] = p.ProjectID
			}
			return out
		}
		got, err := d.stmts.ListUnclaimedProjects(ctx, cellID, cutoff, domain.UnclaimedProject{}, 10)
		require.NoError(t, err)
		assert.Equal(t, []string{first, second}, ids(got))
		require.Len(t, got, 2)
		assert.True(t, base.Equal(got[0].CreatedAt), "%s is not %s", got[0].CreatedAt, base)

		page, err := d.stmts.ListUnclaimedProjects(ctx, cellID, cutoff, domain.UnclaimedProject{}, 1)
		require.NoError(t, err)
		assert.Equal(t, []string{first}, ids(page))
		page, err = d.stmts.ListUnclaimedProjects(ctx, cellID, cutoff, page[0], 1)
		require.NoError(t, err)
		assert.Equal(t, []string{second}, ids(page), "the next page starts after the cursor")
		page, err = d.stmts.ListUnclaimedProjects(ctx, cellID, cutoff, page[0], 1)
		require.NoError(t, err)
		assert.Empty(t, page)

		none, err := d.stmts.ListUnclaimedProjects(ctx, cellID, base, domain.UnclaimedProject{}, 10)
		require.NoError(t, err)
		assert.Empty(t, none, "nothing created before the cutoff")
	})
}

// An `all` server upgraded from a release that kept no registry records the
// projects it finds, and what that release changes while both serve.
func TestProjectRegistryStatements_Reconcile(t *testing.T) {
	// Alone: it reads every project of the cell.
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		reconcile := func(t *testing.T, cellID string) int64 {
			t.Helper()
			changed, err := d.stmts.ReconcileProjectRegistry(ctx, cellID)
			require.NoError(t, err)
			return changed
		}
		ulid := func() string { return rand.Text()[:26] }
		store := func(t *testing.T, id string) *domain.Project {
			t.Helper()
			project := newTestProject(id)
			project.Origins = []domain.Origin{
				{Pattern: "https://acme.test", Kind: domain.OriginKindPrimary},
				{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview},
			}
			require.NoError(t, d.stmts.CreateProject(ctx, project))
			t.Cleanup(func() {
				_, _ = d.stmts.DeleteProjectByID(context.Background(), id)
				_, _ = d.stmts.DeleteProjectRegistryEntry(context.Background(), id)
			})
			stored, err := d.stmts.GetProjectByID(ctx, id)
			require.NoError(t, err)
			return stored
		}
		entryOf := func(t *testing.T, id string) *domain.ProjectRegistryEntry {
			t.Helper()
			entry, err := d.stmts.GetProjectRegistryEntry(ctx, id)
			require.NoError(t, err)
			return entry
		}
		hold := func(t *testing.T, id string) *domain.AuthzAssignment {
			t.Helper()
			grant := domain.NewClaimTeamAssignment(id, "team_"+ulid())
			require.NoError(t, d.stmts.CreatePlatformGrant(ctx, grant))
			held, err := d.stmts.GetActiveOwningTeamGrant(ctx, id)
			require.NoError(t, err)
			return held
		}
		// What other tests left behind is not this test's to count.
		reconcile(t, domain.DefaultCellID)

		t.Run("records exactly the projects the cell serves", func(t *testing.T) {
			ids := []string{
				"proj_" + ulid(), "proj_local_" + ulid(), "proj_local_demo_" + ulid(), "proj_local_",
				"proj_eu1_" + ulid(), "proj_" + ulid()[:20], "proj_" + ulid()[:20] + "_abcde", "other-" + ulid(), "projx" + ulid(),
			}
			for _, id := range ids {
				store(t, id)
			}
			for _, cellID := range []string{"eu1", domain.DefaultCellID} {
				reconcile(t, cellID)
				for _, id := range ids {
					entry, err := d.stmts.GetProjectRegistryEntry(ctx, id)
					if place, _ := domain.PlaceProject(id, cellID); place == domain.ProjectHere {
						require.NoError(t, err, "%s in %s", id, cellID)
						assert.Equal(t, cellID, entry.CellID, id)
					} else if err == nil {
						assert.NotEqual(t, cellID, entry.CellID, "%s is not a project of %s", id, cellID)
					}
				}
			}
		})

		t.Run("records an unclaimed and a claimed project", func(t *testing.T) {
			unclaimed, claimed := store(t, "proj_"+ulid()), store(t, "proj_"+ulid())
			held := hold(t, claimed.ID)

			assert.EqualValues(t, 2, reconcile(t, domain.DefaultCellID))

			want := domain.ProjectRegistryEntry{
				ProjectID: unclaimed.ID, CellID: domain.DefaultCellID, Name: unclaimed.Name,
				Origins:   domain.RegistryOrigins(domain.OriginPatterns(unclaimed.Origins), domain.OriginKinds(unclaimed.Origins)),
				CreatedAt: unclaimed.CreatedAt, UpdatedAt: unclaimed.UpdatedAt,
			}
			assert.Equal(t, &want, entryOf(t, unclaimed.ID))
			got := entryOf(t, claimed.ID)
			assert.Equal(t, held.PrincipalID, got.HoldingTeamID)
			require.NotNil(t, got.ClaimedAt)
			assert.True(t, held.CreatedAt.Equal(*got.ClaimedAt))

			assert.Zero(t, reconcile(t, domain.DefaultCellID), "nothing is left to change")
		})

		t.Run("follows what a release without a registry changed", func(t *testing.T) {
			project := store(t, "proj_"+ulid())
			gone := store(t, "proj_"+ulid())
			reconcile(t, domain.DefaultCellID)

			project.Name = "renamed-" + ulid()
			require.NoError(t, d.stmts.UpdateProject(ctx, project))
			_, _, err := d.stmts.DeleteOriginByPattern(ctx, project.ID, "https://acme.test")
			require.NoError(t, err)
			held := hold(t, project.ID)
			_, err = d.stmts.DeleteProjectByID(ctx, gone.ID)
			require.NoError(t, err)

			assert.EqualValues(t, 2, reconcile(t, domain.DefaultCellID))

			got := entryOf(t, project.ID)
			assert.Equal(t, project.Name, got.Name)
			assert.Equal(t, []domain.Origin{{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview}}, got.Origins)
			assert.Equal(t, held.PrincipalID, got.HoldingTeamID)
			_, err = d.stmts.GetProjectRegistryEntry(ctx, gone.ID)
			require.ErrorIs(t, err, new(database.NoRowFoundError), "a deleted project is listed no longer")
		})

		t.Run("keeps a holding team no grant names", func(t *testing.T) {
			project := store(t, "proj_"+ulid())
			reconcile(t, domain.DefaultCellID)
			require.NoError(t, d.stmts.ClaimProjectRegistryEntry(ctx, project.ID, "team_x", project.CreatedAt))
			project.Name = "renamed-" + ulid()
			require.NoError(t, d.stmts.UpdateProject(ctx, project))
			reconcile(t, domain.DefaultCellID)
			got := entryOf(t, project.ID)
			assert.Equal(t, project.Name, got.Name)
			assert.Equal(t, "team_x", got.HoldingTeamID)
			assert.NotNil(t, got.ClaimedAt)
		})
	})
}
