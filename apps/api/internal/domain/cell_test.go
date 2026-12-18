package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

func TestProjectCell(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]string{
		"proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5": "local",
		"proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5":   "eu1",
		"proj_us1_x":                            "us1",
	} {
		got, ok := domain.ProjectCell(id)
		assert.True(t, ok, id)
		assert.Equal(t, want, got, id)
	}
	for _, id := range []string{
		"",
		domain.PlatformProjectID,
		"proj_01KWH1P4MYS7F0N9WD3P2E4YM5", // no cell
		"proj_eu1_",                       // no ulid
		"proj__01KWH1P4MYS7F0N9WD3P2E4YM5",
		"proj_EU1_01KWH1P4MYS7F0N9WD3P2E4YM5",
		"proj_1eu_01KWH1P4MYS7F0N9WD3P2E4YM5",
		"proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5_extra",
		"proj_averyveryverylongcell_01KWH1P4MYS7F0N9WD3P2E4YM5",
		"user_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5",
		"proj-eu1-01KWH1P4MYS7F0N9WD3P2E4YM5",
	} {
		got, ok := domain.ProjectCell(id)
		assert.False(t, ok, id)
		assert.Empty(t, got, id)
	}
}

func TestPlaceProject(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		id        string
		wantPlace domain.ProjectPlace
		wantCell  string
	}{
		{id: "proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5", wantPlace: domain.ProjectHere, wantCell: "eu1"},
		{id: "proj_us1_01KWH1P4MYS7F0N9WD3P2E4YM5", wantPlace: domain.ProjectElsewhere, wantCell: "us1"},
		{id: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", wantPlace: domain.ProjectNowhere},
		{id: "query", wantPlace: domain.ProjectNowhere},
		{id: domain.PlatformProjectID, wantPlace: domain.ProjectHere},
	} {
		place, cellID := domain.PlaceProject(tt.id, "eu1")
		assert.Equal(t, tt.wantPlace, place, tt.id)
		assert.Equal(t, tt.wantCell, cellID, tt.id)
	}
}

// An `all` server upgraded from a release before cells holds the projects
// that release created, whose ids name no cell (ADR 103 §8); no other
// server holds them.
func TestPlaceProjectGivesTheDefaultCellThePreCellIDs(t *testing.T) {
	t.Parallel()
	const legacy = "proj_01KWH1P4MYS7F0N9WD3P2E4YM5"
	place, cellID := domain.PlaceProject(legacy, domain.DefaultCellID)
	assert.Equal(t, domain.ProjectHere, place)
	assert.Empty(t, cellID)
	for _, id := range []string{"proj_01KWH1P4MYS7F0N9WD3P2E4YM", "proj_query", "proj_", "query", "user_01KWH1P4MYS7F0N9WD3P2E4YM5"} {
		place, _ := domain.PlaceProject(id, domain.DefaultCellID)
		assert.Equal(t, domain.ProjectNowhere, place, id)
	}
	place, _ = domain.PlaceProject("proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5", domain.DefaultCellID)
	assert.Equal(t, domain.ProjectElsewhere, place)
}

func TestProjectIDPrefix(t *testing.T) {
	t.Parallel()
	assert.Equal(t, domain.ResourcePrefix("proj_eu1"), domain.ProjectIDPrefix("eu1"))
}

func TestValidCellID(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.ValidCellID(domain.DefaultCellID))
	for _, id := range []string{"eu1", "us1", "ab", "a234567890123456"} {
		assert.True(t, domain.ValidCellID(id), id)
	}
	for _, id := range []string{"", "a", "a2345678901234567", "eu_1", "Eu1", "1eu", "eu-1"} {
		assert.False(t, domain.ValidCellID(id), id)
	}
}

func TestErrCellIDMismatch(t *testing.T) {
	t.Parallel()
	err := domain.ErrCellIDMismatch("us1", "eu1")
	assert.Equal(t, cell.ErrCodeCellMismatch, err.Code)
	assert.Contains(t, err.Error(), `"us1"`)
	assert.Contains(t, err.Error(), `"eu1"`)
	require.ErrorIs(t, err, domain.ErrCellIDMismatch("", ""))
}

func TestNewProjectRegistryEntry(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	entry, err := domain.NewProjectRegistryEntry(&domain.Project{
		ID:        "proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5",
		Name:      "Acme",
		CreatedAt: now,
		UpdatedAt: now,
		Origins:   []domain.Origin{{Pattern: "https://acme.test", Kind: domain.OriginKindPrimary}},
	})
	require.NoError(t, err)
	assert.Equal(t, &domain.ProjectRegistryEntry{
		ProjectID: "proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5",
		CellID:    "eu1",
		Name:      "Acme",
		Origins:   []domain.Origin{{Pattern: "https://acme.test", Kind: domain.OriginKindPrimary}},
		CreatedAt: now,
		UpdatedAt: now,
	}, entry)

	_, err = domain.NewProjectRegistryEntry(&domain.Project{ID: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5"})
	require.Error(t, err, "an id with no cell has no entry")
}

func TestRegistryOriginsZipsPatternsAndKinds(t *testing.T) {
	t.Parallel()
	origins := []domain.Origin{
		{Pattern: "https://acme.test", Kind: domain.OriginKindPrimary},
		{Pattern: "https://*.preview.acme.test", Kind: domain.OriginKindPreview},
	}
	assert.Equal(t, origins, domain.RegistryOrigins(domain.OriginPatterns(origins), domain.OriginKinds(origins)))
	assert.Equal(t, []domain.Origin{{Pattern: "https://acme.test", Kind: domain.OriginKindPrimary}},
		domain.RegistryOrigins([]string{"https://acme.test"}, nil), "an entry stored without kinds reads its origins as primary")
}
