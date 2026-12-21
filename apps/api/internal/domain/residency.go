package domain

import "strings"

// A residency is the cell a person's project is created in (ADR 103 §11):
// `?residency=` on createProject names one by its cell id, a team of the
// platform keeps a default one, and the platform lists the active cells
// as the residencies a person chooses from.

// Residency is a cell a project can be created in, as the platform lists it.
type Residency struct {
	// CellID is the cell's id, which createProject's residency names.
	CellID string
	// Jurisdiction is the legal area the cell keeps its data in.
	Jurisdiction string
	// Default is the platform's built-in cell: where a person's project goes
	// when their team names no residency.
	Default bool
}

// ErrProjectResidencyUnknown refuses a residency that names no active cell
// of the platform.
func ErrProjectResidencyUnknown() Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_unknown"), "The residency names no cell a project can be created in.", nil, nil)
}

// ErrProjectResidencyNotOneOf is [ErrProjectResidencyUnknown] naming known,
// the residencies the platform offers.
func ErrProjectResidencyNotOneOf(known []string) Error {
	if len(known) == 0 {
		return ErrProjectResidencyUnknown()
	}
	return ErrProjectResidencyUnknown().WithMessage("The residency names no cell a project can be created in. Choose one of: " + strings.Join(known, ", ") + ".")
}

// ErrProjectDefaultResidencyClosed is [ErrProjectResidencyUnknown] for a
// create that names no residency while the team's default, residency, takes
// no new projects (a draining or retired cell): the project is not put in
// another cell, whose jurisdiction the person did not choose. known are the
// residencies the platform offers.
func ErrProjectDefaultResidencyClosed(residency string, known []string) Error {
	return ErrProjectResidencyUnknown().WithMessage("Your team's default residency, " + residency + ", takes no new projects. Name one of " + strings.Join(known, ", ") + " as the residency, or change the team's default.")
}

// ErrProjectCellClosed is [ErrProjectResidencyUnknown] for an anonymous
// create that reached cellID while the cell takes no new projects (draining
// or retired): an anonymous create names no residency, so only a person who
// signs in can choose another. known are the residencies the platform
// offers.
func ErrProjectCellClosed(cellID string, known []string) Error {
	msg := "The cell this request reached, " + cellID + ", takes no new projects."
	if len(known) > 0 {
		msg += " Sign in and name one of " + strings.Join(known, ", ") + " as the residency."
	}
	return ErrProjectResidencyUnknown().WithMessage(msg)
}

// ErrProjectResidencyUnsupported refuses a residency where none can be
// chosen: on a server that keeps every project where it runs (`all`), or on
// a team of a project other than the platform's.
func ErrProjectResidencyUnsupported() Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_unsupported"), "This server keeps every project where it runs and takes no residency.", nil, nil)
}

// ErrProjectResidencyAnonymous refuses a residency on a create without a
// person: only a person who is signed in chooses one, and an anonymous
// project is created in the cell nearest the client.
func ErrProjectResidencyAnonymous() Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_anonymous"), "Only a person who is signed in chooses a residency: leave it out to create the project in the nearest cell, or sign in.", nil, nil)
}

// ErrResidencyOfAnotherCell is [ErrCellMisdirected] for a create whose
// residency, named or the team's default, is cellID: that cell creates it.
func ErrResidencyOfAnotherCell(cellID string) Error {
	return ErrCellMisdirected().
		WithMessage("The project is created in the cell " + cellID + ", its residency: send the request there.").
		WithDetails(MisdirectedDetails{ServedBy: ServedByCell, CellID: cellID})
}
