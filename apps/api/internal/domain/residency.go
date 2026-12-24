package domain

// A residency is the cell a project is created in (ADR 103 §11):
// `?residency=` on createProject names one by its cell id, and the platform
// lists the active cells as the residencies to choose from. Nothing chooses
// one for whoever creates the project.

// Residency is a cell a project can be created in, as the platform lists it.
type Residency struct {
	// CellID is the cell's id, which createProject's residency names.
	CellID string
	// Jurisdiction is the legal area the cell keeps its data in.
	Jurisdiction string
	// Platform is the platform's built-in cell: the platform's own data, such
	// as the people who manage projects, is kept where this cell's is.
	Platform bool
}

// ErrProjectResidencyRequired refuses a create that names no residency in a
// deployment with cells.
func ErrProjectResidencyRequired() Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_required"), "A project is created in the cell its residency names. Send the request again with ?residency= and the id of a cell that GET /platform/residencies lists.", nil, nil)
}

// ErrProjectResidencyUnknown refuses a residency that names no active cell
// of the platform.
func ErrProjectResidencyUnknown() Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_unknown"), "The residency names no cell a project can be created in.", nil, nil)
}

// ErrProjectResidencyUnsupported refuses a residency where none can be
// chosen: on a server that keeps every project where it runs (`all`).
func ErrProjectResidencyUnsupported() Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_unsupported"), "This server keeps every project where it runs and takes no residency.", nil, nil)
}

// ErrProjectTeamAnonymous refuses a team on a create without a person's
// token: a team is chosen only by one of its admins, and a request without a
// credential, or with a project secret, names no person (ADR 054 §7).
func ErrProjectTeamAnonymous() Error {
	return newError(PrefixProject.ErrorCodePrefix("team_anonymous"), "A team is chosen only by a create that carries a person's token, a personal access token or an OAuth access token; a project secret or a console session does not count. Leave team_id out to create the project unowned, or send a token of an admin of the team.", nil, nil)
}

// ErrResidencyOfAnotherCell is [ErrCellMisdirected] for a create whose
// named residency is cellID: that cell creates it.
func ErrResidencyOfAnotherCell(cellID string) Error {
	return ErrCellMisdirected().
		WithMessage("The project belongs in the cell " + cellID + ", its residency. Send the request again with ?residency=" + cellID + " to the deployment's address, which routes it to that cell.").
		WithDetails(MisdirectedDetails{ServedBy: ServedByCell, CellID: cellID})
}
