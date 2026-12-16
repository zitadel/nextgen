package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dialect/sqlite"
)

func openCellTestPool(t *testing.T, path string) *sqlite.Pool {
	t.Helper()
	pool, err := sqlite.Config{Path: path}.Connect(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close(context.Background()) })
	require.NoError(t, pool.Migrate(t.Context()))
	return pool.(*sqlite.Pool)
}

// ADR 102 §11: the first start stores the cell, a later start with the same
// cell goes on, and one with another cell is refused.
func TestBindCell_TheDatabaseRemembersItsCell(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zitadel.db")

	first := openCellTestPool(t, path)
	require.NoError(t, first.BindCell(t.Context(), "eu1"))
	require.NoError(t, first.Close(t.Context()))

	again := openCellTestPool(t, path)
	require.NoError(t, again.BindCell(t.Context(), "eu1"))

	other := openCellTestPool(t, path)
	err := other.BindCell(t.Context(), "us1")
	require.ErrorIs(t, err, domain.ErrCellIDMismatch("us1", "eu1"))
	var de domain.Error
	require.ErrorAs(t, err, &de)
	assert.Equal(t, cell.ErrCodeCellMismatch, de.Code)
	assert.Contains(t, de.Message, `"eu1"`)
	assert.Contains(t, de.Message, `"us1"`)
}

func TestBindCell_RefusesAnInvalidCellID(t *testing.T) {
	pool := openCellTestPool(t, filepath.Join(t.TempDir(), "zitadel.db"))
	for _, id := range []string{"", "EU1", "eu_1", "1eu", "e", "averyveryverylongcell"} {
		require.Error(t, pool.BindCell(t.Context(), id), id)
	}
}

func TestCreateProject_MintsTheIDInTheBoundCell(t *testing.T) {
	pool := openCellTestPool(t, filepath.Join(t.TempDir(), "zitadel.db"))

	unbound := &domain.Project{Name: "Unbound", Origins: []domain.Origin{}}
	require.Error(t, pool.CreateProject(t.Context(), unbound), "a pool with no cell mints no project id")

	require.NoError(t, pool.BindCell(t.Context(), "eu1"))
	for _, create := range []func(*domain.Project) error{
		func(p *domain.Project) error { return pool.CreateProject(t.Context(), p) },
		func(p *domain.Project) error { return pool.Statements().CreateProject(t.Context(), p) },
	} {
		project := &domain.Project{Name: "Cell", Origins: []domain.Origin{}}
		require.NoError(t, create(project))
		assert.Regexp(t, `^proj_eu1_[0-9A-HJKMNP-TV-Z]{26}$`, project.ID)
		got, ok := domain.ProjectCell(project.ID)
		assert.True(t, ok)
		assert.Equal(t, "eu1", got)
	}
}
