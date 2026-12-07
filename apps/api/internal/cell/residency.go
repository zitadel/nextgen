package cell

import (
	"math/rand/v2"
	"slices"
	"strings"
)

// A residency is what a person chooses for a project's data: the legal area
// it is kept in ("eu", "us"), never a cell. The control plane places the
// project in one of the residency's cells, so cells can be added or split
// without any client noticing. In the POC a cell's residency is its
// jurisdiction, read off its code ("eu1" -> "eu").

// Residency is one residency a project can be created in.
type Residency struct {
	// ID is what a create names ("eu").
	ID string
	// Name is what a person reads ("Europe (EU + UK)").
	Name string
	// Jurisdiction is the legal area, as placements carry it ("EU").
	Jurisdiction string
}

var residencyNames = map[string]string{
	"eu": "Europe (EU + UK)",
	"us": "United States",
	"ap": "Asia Pacific",
	"ch": "Switzerland",
}

// ResidencyOf is the residency a cell keeps its projects in ("eu1" -> "eu"),
// or "" for no cell.
func ResidencyOf(cellID string) string {
	return strings.ToLower(Jurisdiction(cellID))
}

func residencyFor(id string) Residency {
	name := residencyNames[id]
	if name == "" {
		name = strings.ToUpper(id)
	}
	return Residency{ID: id, Name: name, Jurisdiction: strings.ToUpper(id)}
}

// Residencies lists the residencies a project can be created in here, in a
// stable order. A server that places no projects in cells has none: its
// projects stay where it runs, and a create names none.
func (c Config) Residencies() []Residency {
	if !c.IsControlPlane() {
		return nil
	}
	var ids []string
	for _, cellID := range c.Cells {
		if id := ResidencyOf(cellID); id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	out := make([]Residency, 0, len(ids))
	for _, id := range ids {
		out = append(out, residencyFor(id))
	}
	return out
}

// ResidencyRequired says a create must name a residency: on a control plane,
// a customer project lives in a cell, and which one is the creator's choice.
func (c Config) ResidencyRequired() bool {
	return len(c.Residencies()) > 0
}

// CellFor picks the cell a new project of the residency goes to, or false
// when this server has no such residency. Of several cells it picks one at
// random, which spreads new projects until cells report their load.
func (c Config) CellFor(residency string) (string, bool) {
	var cells []string
	for _, cellID := range c.Cells {
		if ResidencyOf(cellID) == residency {
			cells = append(cells, cellID)
		}
	}
	if len(cells) == 0 || !c.IsControlPlane() {
		return "", false
	}
	return cells[rand.IntN(len(cells))], true
}

// ResidencyIDs lists the residency ids, for an error that names the choices.
func (c Config) ResidencyIDs() []string {
	var ids []string
	for _, r := range c.Residencies() {
		ids = append(ids, r.ID)
	}
	return ids
}
