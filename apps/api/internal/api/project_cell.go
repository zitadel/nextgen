package api

import (
	"net/http"
	"strings"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// ProjectPlacement says which projects a server's project paths serve, read
// from the id alone (ADR 103 §8, §11).
type ProjectPlacement struct {
	// Cell is the server's cell: a project path names a project of it.
	Cell string
	// Misdirect answers a project of another cell 421 cell.misdirected,
	// naming that cell, as a server of a deployment with cells does. Off, it
	// is 404, as for a project that does not exist: an `all` server is
	// alone, and no other cell's project is anywhere it knows of.
	Misdirect bool
	// Platform serves a project of every cell on the platform's own paths
	// ([SidePlatform], a project's access), as the platform does: it keeps
	// the access of every project, wherever the project is.
	Platform bool
	// Access serves, on a cell, its own project's access paths
	// ([SidePlatform]) when a secret of the project takes them there
	// (cellSecretOnPlatformPath): [SecretAccessForwarder]. Nil elsewhere.
	Access http.Handler
}

// projectCellRefusal is the answer to a path's project this server does not
// hold by its id alone, before any lookup (ADR 103 §8, §11), or nil when the
// id names placement's cell, is the platform project's, or the path is one
// the platform serves for every cell (platformPath) and placement is the
// platform's.
//
// An id that names no cell is 404: no server holds it. It is the router's
// own req.not_found, as for the platform project's paths, and not an
// operation's proj.not_found: it comes before authentication and before any
// operation runs. An id of another cell is 404 in `all` too, where no other
// cell exists; in a deployment with cells it is 421 cell.misdirected naming
// that cell, which every operation declares. This is the one place that
// decides it.
func projectCellRefusal(projectID string, placement ProjectPlacement, platformPath bool) error {
	place, idCell := domain.PlaceProject(projectID, placement.Cell)
	switch place {
	case domain.ProjectHere:
		return nil
	case domain.ProjectElsewhere:
		switch {
		case placement.Platform && platformPath:
			return nil
		case placement.Misdirect:
			return domain.ErrProjectOfAnotherCell(idCell)
		}
		return domain.ErrRequestNotFound().WithMessage("No such project on this server: its id names the cell " + idCell + ".")
	default: // domain.ProjectNowhere
		return domain.ErrRequestNotFound().WithMessage("No such project: its id names no cell.")
	}
}

// refuseProjectCell answers a request whose path names a project this server
// does not serve with projectCellRefusal's answer, and reports whether it
// did.
func refuseProjectCell(w http.ResponseWriter, r *http.Request, projectID string, placement ProjectPlacement, platformPath bool) bool {
	err := projectCellRefusal(projectID, placement, platformPath)
	if err == nil {
		return false
	}
	errlog.Log(r.Context(), err)
	writeErrorResponse(r.Context(), w, errorResponse(err))
	return true
}

// refuseSecretOfAnotherCell answers a secret that lists or searches its own
// project (cellSecretOnPlatformPath), on a server of a deployment with cells
// that does not hold that project, 421 naming the cell that does, and reports
// whether it did. Only that cell can open the secret: here it would be 401,
// as if it were no good. The path names no project, so the secret's protected
// header says whose it is, read as the router's rules read its prefix. One
// without the prefix, minted before there was one, reaches the platform for
// every cell, so the answer says how to add it.
func refuseSecretOfAnotherCell(w http.ResponseWriter, r *http.Request, path string, placement ProjectPlacement) bool {
	if !placement.Misdirect || r.Header.Get(cell.VouchHeader) != "" {
		return false
	}
	projectID, ok := cellSecretOnPlatformPath(r, path)
	if !ok {
		return false
	}
	place, cellID := domain.PlaceProject(projectID, placement.Cell)
	if place != domain.ProjectElsewhere {
		return false
	}
	err := domain.ErrSecretOfAnotherCell(cellID, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "+domain.CellSecretPrefix))
	errlog.Log(r.Context(), err)
	writeErrorResponse(r.Context(), w, errorResponse(err))
	return true
}

// RefuseProjectCell answers a request for projectID, on a path of the
// project's own that the API's mount does not serve (a project's MCP
// endpoint), as the mount answers one it does not hold: 421 naming the
// project's cell, or 404. It reports whether it answered.
func RefuseProjectCell(w http.ResponseWriter, r *http.Request, projectID string, placement ProjectPlacement) bool {
	return refuseProjectCell(w, r, projectID, placement, false)
}
