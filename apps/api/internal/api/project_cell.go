package api

import (
	"net/http"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// projectCellRefusal is the answer to a path's project this server does not
// hold by its id alone, before any lookup (ADR 102 §8, §11), or nil when the
// id names cell, this server's cell, or is the platform project's.
//
// In `all` the answer is 404: an id of another cell, or of none, is never
// minted here (a server mints every project id in its own cell), so no
// operation under that path can find anything. It is the router's own
// req.not_found, as for the platform project's paths, and not an operation's
// proj.not_found: it comes before authentication and before any operation
// runs, and no operation declares it. The cell role answers an id of another
// cell with 421 cell.misdirected naming that cell instead; this is the one
// place that decides it.
func projectCellRefusal(projectID, cell string) error {
	place, idCell := domain.PlaceProject(projectID, cell)
	switch place {
	case domain.ProjectHere:
		return nil
	case domain.ProjectElsewhere:
		return domain.ErrRequestNotFound().WithMessage("No such project on this server: its id names the cell " + idCell + ".")
	default: // domain.ProjectNowhere
		return domain.ErrRequestNotFound().WithMessage("No such project: its id names no cell.")
	}
}

// refuseProjectCell answers a request whose path names a project of another
// cell, or of none, with projectCellRefusal's answer, and reports whether it
// did.
func refuseProjectCell(w http.ResponseWriter, r *http.Request, projectID, cell string) bool {
	err := projectCellRefusal(projectID, cell)
	if err == nil {
		return false
	}
	errlog.Log(r.Context(), err)
	writeErrorResponse(r.Context(), w, errorResponse(err))
	return true
}
