//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func uniqueBrandingIDs(t *testing.T) (projectID, brandingID string) {
	t.Helper()
	suffix := uniqueSuffix(t)
	return "proj-brnd-" + suffix, "brnd-" + suffix
}

func ensureBrandingProject(t *testing.T, stmts service.AllStatements, projectID string) {
	t.Helper()
	project := newTestProject(projectID)
	require.NoError(t, stmts.CreateProject(t.Context(), project))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })
}

func sampleBranding(projectID, id string) *domain.Branding {
	return &domain.Branding{
		ProjectID:      projectID,
		RevisionID:     id,
		Layout:         domain.BrandingLayoutSplit,
		LiquidTemplate: `<zl-page-shell>{% mandatory_gates %}</zl-page-shell>`,
		LogoURL:        "https://cdn.example.com/logo.svg",
		Typography:     domain.BrandingTypography{FontFamily: "Inter, sans-serif", FontURL: "https://fonts.example.com/css2"},
		HeroURL:        "https://cdn.example.com/hero.png",
	}
}

func TestBrandingStatements_CreateAndGet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, brandingID := uniqueBrandingIDs(t)
		ensureBrandingProject(t, d.stmts, projectID)

		entity := sampleBranding(projectID, brandingID)
		require.NoError(t, d.stmts.CreateBranding(t.Context(), entity))
		assert.False(t, entity.CreatedAt.IsZero())
		assert.WithinDuration(t, time.Now(), entity.CreatedAt, 5*time.Second)

		got, err := d.stmts.GetBrandingRevision(t.Context(), projectID, brandingID)
		require.NoError(t, err)

		assert.Equal(t, entity.ProjectID, got.ProjectID)
		assert.Equal(t, entity.RevisionID, got.RevisionID)
		assert.Equal(t, entity.Layout, got.Layout)
		assert.Equal(t, entity.LiquidTemplate, got.LiquidTemplate)
		assert.Equal(t, entity.LogoURL, got.LogoURL)
		assert.Equal(t, entity.Typography, got.Typography)
		assert.Equal(t, entity.HeroURL, got.HeroURL)
		assert.WithinDuration(t, time.Now(), got.CreatedAt, 5*time.Second)
	})
}

func TestBrandingStatements_Create_EmptyIDAssigned(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := uniqueBrandingIDs(t)
		ensureBrandingProject(t, d.stmts, projectID)

		entity := sampleBranding(projectID, "")
		require.NoError(t, d.stmts.CreateBranding(t.Context(), entity))
		require.NotEmpty(t, entity.RevisionID)
		assert.True(t, domain.PrefixBrandingRevision.Matches(entity.RevisionID), entity.RevisionID)
		assert.True(t, domain.PrefixBranding.Matches(entity.ID), entity.ID)

		got, err := d.stmts.GetBrandingRevision(t.Context(), projectID, entity.RevisionID)
		require.NoError(t, err)
		assert.Equal(t, entity.RevisionID, got.RevisionID)
	})
}

func TestBrandingStatements_ListNewestFirst(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := uniqueBrandingIDs(t)
		ensureBrandingProject(t, d.stmts, projectID)

		first := sampleBranding(projectID, "brnd-001")
		require.NoError(t, d.stmts.CreateBranding(t.Context(), first))

		second := sampleBranding(projectID, "brnd-002")
		second.LiquidTemplate = `<p data-rev="2">{% mandatory_gates %}</p>`
		require.NoError(t, d.stmts.CreateBranding(t.Context(), second))

		got, err := d.stmts.ListBrandings(unfilteredListCtx(t), branding.ListOptions(projectID, 0))
		require.NoError(t, err)
		require.Len(t, got.Items, 2)
		assert.Equal(t, "brnd-002", got.Items[0].RevisionID)
		assert.Equal(t, second.LiquidTemplate, got.Items[0].LiquidTemplate)
		assert.Equal(t, "brnd-001", got.Items[1].RevisionID)

		latest, err := d.stmts.ListBrandings(unfilteredListCtx(t), branding.ListOptions(projectID, 1))
		require.NoError(t, err)
		require.Len(t, latest.Items, 1)
		assert.Equal(t, "brnd-002", latest.Items[0].RevisionID)
	})
}

func TestBrandingStatements_ListEmpty(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := uniqueBrandingIDs(t)
		ensureBrandingProject(t, d.stmts, projectID)

		got, err := d.stmts.ListBrandings(unfilteredListCtx(t), branding.ListOptions(projectID, 1))
		require.NoError(t, err)
		assert.Empty(t, got.Items)
	})
}

func TestBrandingStatements_Get_NotFound(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, brandingID := uniqueBrandingIDs(t)
		ensureBrandingProject(t, d.stmts, projectID)

		_, err := d.stmts.GetBrandingRevision(t.Context(), projectID, brandingID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}
