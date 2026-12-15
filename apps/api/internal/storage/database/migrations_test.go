package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompareMigrations(t *testing.T) {
	embedded := []int64{1, 2, 3}

	require.NoError(t, CompareMigrations(embedded, []int64{0, 1, 2, 3}))
	require.NoError(t, CompareMigrations(embedded, []int64{0, 1, 2, 3, 4}), "a newer release's migration")

	err := CompareMigrations(embedded, nil)
	require.ErrorIs(t, err, ErrSchemaBehind)
	assert.Contains(t, err.Error(), "it is at migration 0 and lacks 1, 2, 3, this build needs 3")

	err = CompareMigrations(embedded, []int64{0, 1, 3})
	require.ErrorIs(t, err, ErrSchemaBehind, "a gap below the newest")
	assert.Contains(t, err.Error(), "lacks 2")
}
