package api

import (
	"net/http"
	"strings"

	"github.com/ogen-go/ogen/uri"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/cell"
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
	// the operators' triggers, CSP reports, the IdP callback of a project
	// whose id names no cell (the callback handler sends one of another
	// cell's project on to its own path), and every path no operation
	// answers.
	SideAny Side = iota
	// SidePlatform is served by the platform only: /platform/…, the list of
	// a person's projects, a project's access (role assignments, members,
	// invitations), the MCP endpoint, the platform project's issuer and the
	// cells' calls (/_cp/v1).
	SidePlatform
	// SideCell is served by the cell holding the path's project: everything
	// else about a project, its issuer, its IdP callbacks, and project
	// create.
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
		if isProjectAccessPath(strings.TrimPrefix(rest, "/projects/"+id)) {
			return SidePlatform
		}
		return SideCell
	}
	if _, ok := idpCallbackProject(path); ok {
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

// idpCallbackProject is the project an IdP callback path names
// (IDPProjectCallbackUpstreamPattern, also under the proxy prefix).
func idpCallbackProject(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, idpCallbackProxyPrefix)
	if !ok || (rest != "" && rest[0] != '/') {
		rest = path
	}
	rest, ok = strings.CutPrefix(rest, idpCallbackUpstreamPrefix+"/")
	if !ok {
		return "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] == "" || parts[2] != "callback" || !domain.PrefixProject.Matches(parts[0]) {
		return "", false
	}
	return parts[0], true
}

// SideOfRequest is the side that serves r: its path's (SideOfPath), except
// that a secret of a cell's project on the platform's paths it uses is its
// cell's (cellSecretOnPlatformPath). A search of one project is served at
// the project's own path (searchProject), so its path routes it; a
// search naming a project in its query is the platform's, which answers
// 421 naming the project's cell when that is another one.
func SideOfRequest(r *http.Request) Side {
	path := r.URL.EscapedPath()
	side := SideOfPath(path)
	if side == SidePlatform && r.Header.Get(cell.VouchHeader) == "" {
		if _, ok := cellSecretOnPlatformPath(r, path); ok {
			return SideCell
		}
	}
	return side
}

// cellSecretOnPlatformPath is the project of the secret r carries as its
// bearer, when r, at path, is one of the platform's requests a secret of a
// cell's project makes: the project's access (role assignments, members,
// invitations), the list of the secret's own project (/projects/query), or
// a search of it that names no project (/platform/search).
// Only the secret's cell can open it, so its cell takes the request: it
// serves the list itself and forwards the access, which the platform keeps,
// with its word for the secret (ADR 103 §5, [cell.Vouch]). A request the
// cell forwarded carries that word, and is the platform's again.
//
// The protected header is read without decrypting anything, only to route,
// as the router does: whoever opens the secret holds it to its header.
func cellSecretOnPlatformPath(r *http.Request, path string) (string, bool) {
	bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return "", false
	}
	cellID, raw, prefixed := domain.SplitCellSecret(bearer)
	if strings.Count(raw, ".") != 4 {
		return "", false
	}
	header, err := domain.DecodeJWEHeader(raw)
	if err != nil || !domain.CellSecretMatches(cellID, prefixed, header.Project) {
		return "", false
	}
	if _, ok := domain.ProjectCell(header.Project); !ok {
		return "", false
	}
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	rest := path
	if after, ok := strings.CutPrefix(path, client.PathPrefix); ok && (after == "" || after[0] == '/') {
		rest = after
	}
	if rest == "/projects/query" {
		return header.Project, true
	}
	// A secret's search naming no project searches its own project, whose
	// rows only its cell holds.
	if strings.TrimSuffix(rest, "/") == searchPath && !r.URL.Query().Has("project_id") {
		return header.Project, true
	}
	// A secret of another project than the path's is the cell's to refuse
	// (403 auth.project_mismatch), as any server refuses it.
	id, ok := httputil.ProjectOfPath(rest, "")
	if !ok || !isProjectAccessPath(strings.TrimPrefix(rest, "/projects/"+id)) {
		return "", false
	}
	if _, ok := domain.ProjectCell(id); !ok {
		return "", false
	}
	return header.Project, true
}

// isProjectAccessPath reports whether below, a path below a project's own,
// is one of its access paths (projectAccessPaths).
func isProjectAccessPath(below string) bool {
	for _, access := range projectAccessPaths {
		if hasSegmentPrefix(below, access) {
			return true
		}
	}
	return false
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
// (ADR 103 §8): the edge routes it. Only a cell relays, and only a secret of
// its own project to the platform (cellSecretOnPlatformPath). refused takes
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
