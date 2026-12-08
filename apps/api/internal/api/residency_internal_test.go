package api

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestPlaceProjectByResidency: a person names a residency, never a cell. The
// control plane requires one and picks its cell; a self-hosted server refuses
// one; a cell takes only its own; naming a cell is for operators.
func TestPlaceProjectByResidency(t *testing.T) {
	cp := cell.Config{Cells: []string{"eu1", "us1"}}
	self := cell.Config{}
	inCell := cell.Config{Self: "us1"}
	h := &Handler{}
	ctx := context.Background()
	eu, us, ch := api.NewOptResidencyID("eu"), api.NewOptResidencyID("us"), api.NewOptResidencyID("ch")

	got, err := h.placeProjectIn(ctx, cp, eu)
	require.NoError(t, err)
	assert.Equal(t, "eu1", got)
	got, err = h.placeProjectIn(ctx, cp, us)
	require.NoError(t, err)
	assert.Equal(t, "us1", got)

	_, err = h.placeProjectIn(ctx, cp, api.OptResidencyID{})
	assert.True(t, errors.Is(err, domain.ErrProjectResidencyRequired(nil)), "a cloud create must name a residency: %v", err)
	_, err = h.placeProjectIn(ctx, cp, ch)
	assert.True(t, errors.Is(err, domain.ErrProjectResidencyUnknown(nil)), "%v", err)

	got, err = h.placeProjectIn(ctx, self, api.OptResidencyID{})
	require.NoError(t, err)
	assert.Empty(t, got, "a self-hosted server keeps the project where it runs")
	_, err = h.placeProjectIn(ctx, self, eu)
	assert.True(t, errors.Is(err, domain.ErrProjectResidencyUnsupported()), "%v", err)

	got, err = h.placeProjectIn(ctx, inCell, us)
	require.NoError(t, err)
	assert.Empty(t, got, "the control plane placed it here already")
	_, err = h.placeProjectIn(ctx, inCell, eu)
	assert.True(t, errors.Is(err, domain.ErrProjectResidencyUnknown(nil)), "%v", err)

	_, err = h.placeProjectIn(cell.WithRequestedCell(ctx, "eu1"), cp, api.OptResidencyID{})
	assert.True(t, errors.Is(err, domain.ErrProjectCellForbidden()), "only an operator names a cell: %v", err)
}

func TestResidenciesListEveryResidencyOnce(t *testing.T) {
	cfg := cell.Config{Cells: []string{"us1", "eu1", "eu2"}}
	assert.Equal(t, []string{"eu", "us"}, cfg.ResidencyIDs())
	assert.True(t, cfg.ResidencyRequired())
	assert.False(t, cell.Config{}.ResidencyRequired())
	assert.False(t, cell.Config{Self: "eu1", Cells: []string{"eu1"}}.ResidencyRequired())
}
