package api

import (
	"net/http"
	"strings"

	"github.com/ogen-go/ogen/uri"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errorpage"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// Side is which server of a deployment with cells serves a path (ADR 103 §1,
// §8): the platform, a cell, or any server.
type Side int

const (
	// SideAny is served by every server: the probes, the OpenAPI document,
	// the operators' triggers, CSP reports, the IdP callbacks (which name no
	// project yet), and every path no operation answers.
	SideAny Side = iota
	// SidePlatform is served by the platform only: /platform/…, the list of
	// a person's projects, a project's access (role assignments, members,
	// invitations), the MCP endpoint, the platform project's issuer and the
	// cells' calls (/_cp/v1).
	SidePlatform
	// SideCell is served by the cell holding the path's project: everything
	// else about a project, its issuer, and project create.
	SideCell
)

// String names the side, for logs.
func (s Side) String() string {
	switch s {
	case SidePlatform:
		return "platform"
	case SideCell:
		return "cell"
	}
	return "any"
}

// projectAccessPaths are a project's paths the platform serves: who of the
// platform may act on the project (ADR 103 §4).
var projectAccessPaths = []string{"/role_assignments", "/members", "/invitations"}

// SideOfPath is the side that serves path, an escaped request path, at the
// API's prefix or at the root path alias.
func SideOfPath(path string) Side {
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	if hasSegmentPrefix(path, "/_cp") {
		return SidePlatform
	}
	rest := path
	if after, ok := strings.CutPrefix(path, client.PathPrefix); ok && (after == "" || after[0] == '/') {
		rest = after
	}
	switch {
	case hasSegmentPrefix(rest, "/platform"), hasSegmentPrefix(rest, "/mcp"), rest == "/projects/query":
		return SidePlatform
	case rest == "/projects":
		return SideCell
	}
	if id, ok := httputil.ProjectOfPath(rest, ""); ok {
		if id == domain.PlatformProjectID {
			return SidePlatform
		}
		below := strings.TrimPrefix(rest, "/projects/"+id)
		for _, access := range projectAccessPaths {
			if hasSegmentPrefix(below, access) {
				return SidePlatform
			}
		}
		return SideCell
	}
	// A project's issuer is /oauth/{project_id}, the platform project's
	// /oauth; their metadata sits under /.well-known with the issuer's path.
	if hasSegmentPrefix(path, "/oauth") || hasSegmentPrefix(path, "/.well-known") {
		for segment := range strings.SplitSeq(path, "/") {
			if domain.PrefixProject.Matches(segment) && segment != domain.PlatformProjectID {
				return SideCell
			}
		}
		return SidePlatform
	}
	return SideAny
}

// SideOfRequest is the side that serves r: its path's (SideOfPath), except
// that a search naming a project (/platform/search?project_id=…) is served
// by that project's cell, which holds what it searches (ADR 103 §8). A
// search naming no project, or the platform project, is the platform's.
func SideOfRequest(r *http.Request) Side {
	path := r.URL.EscapedPath()
	if _, ok := searchedProject(r, path, client.PathPrefix); ok {
		return SideCell
	}
	if _, ok := searchedProject(r, path, ""); ok {
		return SideCell
	}
	return SideOfPath(path)
}

// searchPath is the search's path below the API's prefix.
const searchPath = "/platform/search"

// searchedProject is the project a search names, when r, at path under
// prefix, is a search that names one other than the platform project.
func searchedProject(r *http.Request, path, prefix string) (string, bool) {
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	if rest, ok := strings.CutPrefix(path, prefix); !ok || strings.TrimSuffix(rest, "/") != searchPath {
		return "", false
	}
	id := r.URL.Query().Get("project_id")
	if !domain.PrefixProject.Matches(id) || id == domain.PlatformProjectID {
		return "", false
	}
	return id, true
}

// hasSegmentPrefix reports whether path is prefix or below it.
func hasSegmentPrefix(path, prefix string) bool {
	rest, ok := strings.CutPrefix(path, prefix)
	return ok && (rest == "" || rest[0] == '/')
}

// ServeSide serves next only the requests of side serves (or [SideAny]):
// sideOf says whose a request is. A request of the other side is answered
// 421 cell.misdirected, saying who serves it, before anything else reads it
// (ADR 103 §8): the edge routes it, and a server never relays. refused takes
// the refusal through the middleware a request needs to be logged
// (request ID, access log, panic recovery). With serves [SideAny] it is next.
func ServeSide(serves Side, sideOf func(*http.Request) Side, refused func(http.Handler) http.Handler, next http.Handler) http.Handler {
	if serves == SideAny {
		return next
	}
	refusal := refused(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeMisdirected(w, r, sideOf(r))
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if side := sideOf(r); side != SideAny && side != serves {
			refusal.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// writeMisdirected answers a request of side, which this server does not
// serve: a page for a browser that navigated to a path outside the API, the
// error envelope for everyone else (ADR 076).
func writeMisdirected(w http.ResponseWriter, r *http.Request, side Side) {
	err := domain.ErrServedByPlatform()
	page := errorpage.Page{
		Status:      http.StatusMisdirectedRequest,
		Title:       "Wrong server",
		Description: "This address is served by the platform, not by this cell.",
	}
	if side == SideCell {
		err = domain.ErrCellMisdirected().
			WithMessage("This path is served by a cell, not by the platform: send the request to the cell holding its project.").
			WithDetails(domain.MisdirectedDetails{ServedBy: domain.ServedByCell})
		page.Description = "This address is served by a cell, not by the platform."
	}
	errlog.Log(r.Context(), err)
	path := r.URL.EscapedPath()
	if !hasSegmentPrefix(path, client.PathPrefix) && errorpage.Wants(r) {
		errorpage.Write(w, r, page)
		return
	}
	writeErrorResponse(r.Context(), w, errorResponse(err))
}
