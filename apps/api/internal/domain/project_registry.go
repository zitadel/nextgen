package domain

import "time"

// ProjectEntryState is where a registry entry is in the control plane's
// create of a project in a cell (D94).
type ProjectEntryState string

const (
	// ProjectEntryReserving: the control plane named the id and asked the
	// cell to create the project, and has not heard back. Nothing routes to
	// the entry, lists it or grants on it.
	ProjectEntryReserving ProjectEntryState = "reserving"
	// ProjectEntryAbandoning: a reservation the sweeper found old, whose
	// cell is being asked to remove what it may have created. It can no
	// longer become active.
	ProjectEntryAbandoning ProjectEntryState = "abandoning"
	// ProjectEntryActive: the project exists, here or in its cell.
	ProjectEntryActive ProjectEntryState = "active"
)

// ProjectEntry is one project in a database's project registry: every
// project the database knows, whether it holds the project's data or not
// (D94). A server that holds a project itself has an entry for it with no
// cell, written with the project. A control plane has one for each project
// its cells hold, naming the cell, with the name and origins the console
// lists the project with.
type ProjectEntry struct {
	ProjectID string
	Name      string
	Origins   []Origin
	// Cell holds the project's data; empty where this database does.
	Cell string
	// Jurisdiction is the legal area of the cell ("EU", "US").
	Jurisdiction string
	// EdgeCache is where the project's answers may be cached (none,
	// jurisdiction, global).
	EdgeCache string
	State     ProjectEntryState
	// CreatedBy is the person who created the project, where one did.
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}
