package cell

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResidenciesComeFromTheCells(t *testing.T) {
	cp := Config{Cells: []string{"us1", "eu1", "eu2"}}
	assert.Equal(t, []Residency{
		{ID: "eu", Name: "European Union", Jurisdiction: "EU"},
		{ID: "us", Name: "United States", Jurisdiction: "US"},
	}, cp.Residencies())
	assert.True(t, cp.ResidencyRequired())
	assert.Equal(t, []string{"eu", "us"}, cp.ResidencyIDs())

	for range 20 {
		got, ok := cp.CellFor("eu")
		assert.True(t, ok)
		assert.Contains(t, []string{"eu1", "eu2"}, got)
	}
	got, ok := cp.CellFor("us")
	assert.True(t, ok)
	assert.Equal(t, "us1", got)
	_, ok = cp.CellFor("ap")
	assert.False(t, ok)

	// A cell of another residency offers it, named by its code; nothing
	// else names it.
	withAP := Config{Cells: []string{"eu1", "us1", "ap1"}}
	assert.Equal(t, Residency{ID: "ap", Name: "AP", Jurisdiction: "AP"}, withAP.Residencies()[0])
	got, ok = withAP.CellFor("ap")
	assert.True(t, ok)
	assert.Equal(t, "ap1", got)

	// A cell or a server without cells offers none and places nothing.
	for _, c := range []Config{{}, {Self: "eu1"}} {
		assert.Empty(t, c.Residencies())
		assert.False(t, c.ResidencyRequired())
		_, ok := c.CellFor("eu")
		assert.False(t, ok)
	}
	assert.Equal(t, "eu", ResidencyOf("eu1"))
	assert.Equal(t, "", ResidencyOf(""))
}
