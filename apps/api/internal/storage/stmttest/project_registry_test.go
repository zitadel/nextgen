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

// ADR 102 §11: a project the dialect mints names the cell its pool is bound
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

// ADR 102 §11: the database keeps the cell it was first bound to. Binding it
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
