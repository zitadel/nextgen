package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// ADR 103 §11: a cell creates a person's project only when its residency,
// named or their team's default, is the cell's own; another cell's is 421
// naming it, and one the platform does not offer is 400.
func TestCellPlacementRefusesWhatAnotherCellCreates(t *testing.T) {
	t.Parallel()
	us1 := CellPlacement{Self: "us1"}
	answer := func(defaultResidency string) *cell.Answer {
		return &cell.Answer{Principal: cell.Principal{DefaultResidency: defaultResidency}, Residencies: []string{"eu1", "us1"}}
	}
	tests := []struct {
		name      string
		answer    *cell.Answer
		residency string
		named     bool
		wantCell  string
		wantCode  string
	}{
		{name: "named, this cell", answer: answer("eu1"), residency: "us1", named: true},
		{name: "named, another cell", answer: answer("us1"), residency: "eu1", named: true, wantCell: "eu1"},
		{name: "named, no cell the platform offers", answer: answer("us1"), residency: "ap1", named: true, wantCode: domain.ErrProjectResidencyUnknown().Code},
		{name: "the team's default, this cell", answer: answer("us1")},
		{name: "the team's default, another cell", answer: answer("eu1"), wantCell: "eu1"},
		{name: "no answer about where the person creates", answer: nil},
		{name: "no answer, named another cell", answer: nil, residency: "eu1", named: true, wantCell: "eu1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := us1.refuseElsewhere(tt.answer, tt.residency, tt.named)
			switch {
			case tt.wantCell != "":
				require.ErrorIs(t, err, domain.ErrCellMisdirected())
				de, ok := err.(domain.Error)
				require.True(t, ok)
				assert.Equal(t, domain.MisdirectedDetails{ServedBy: domain.ServedByCell, CellID: tt.wantCell}, de.Details)
			case tt.wantCode != "":
				de, ok := err.(domain.Error)
				require.True(t, ok, "%v", err)
				assert.Equal(t, tt.wantCode, de.Code)
				assert.Contains(t, de.Message, "eu1, us1", "the refusal names the residencies offered")
			default:
				assert.NoError(t, err)
			}
		})
	}
}

// A residency is a person's choice in a deployment with cells: an anonymous
// create names none, and a server without cells takes none.
func TestCreateProjectRefusesAResidencyItCannotTake(t *testing.T) {
	t.Parallel()
	params := api.CreateProjectParams{Residency: api.NewOptResidencyID("eu1")}

	h := &Handler{placement: CellPlacement{Self: "eu1"}}
	_, err := h.CreateProject(t.Context(), &api.CreateProjectRequest{Name: "Acme"}, params)
	assert.ErrorIs(t, err, domain.ErrProjectResidencyAnonymous())

	h = &Handler{}
	_, err = h.CreateProject(t.Context(), &api.CreateProjectRequest{Name: "Acme"}, params)
	assert.ErrorIs(t, err, domain.ErrProjectResidencyUnsupported())
}

// A server without a platform project offers no residency.
func TestListResidenciesWithoutAPlatform(t *testing.T) {
	t.Parallel()
	res, err := (&Handler{}).ListResidencies(t.Context())
	require.NoError(t, err)
	assert.Equal(t, &api.ListResidenciesResponse{Residencies: []api.Residency{}}, res)
}
