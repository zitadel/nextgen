package api

import (
	"context"
	"net/http"

	"github.com/ogen-go/ogen/uri"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/httputil"
)

// The API's paths say their scope: everything about one project is under
// /projects/{project_id}/..., and what names no project (the signed-in
// person's own, project create and list, search) under /platform/....

type pathProjectKey struct{}

// withPathProject records the project a request's path names.
func withPathProject(ctx context.Context, projectID string) context.Context {
	return context.WithValue(ctx, pathProjectKey{}, projectID)
}

// PathProject is the project the request's path names. A project secret must
// be that project's, and a person's lookups by id stay in it.
func PathProject(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(pathProjectKey{}).(string)
	return id, ok && id != ""
}

// withPathProjects puts the project the path names into the request's
// context (see PathProject), after refusing the platform project's own paths
// and putting a request for one of the platform's paths on the platform
// project's path that serves it (see platformProjectPath). prefix is where
// next answers: client.PathPrefix, or "" for the root path alias.
func withPathProjects(next Router, prefix, platformProjectID string, placement ProjectPlacement) Router {
	return pathProjectRouter{Router: next, prefix: prefix, platformProjectID: platformProjectID, placement: placement}
}

type pathProjectRouter struct {
	Router
	prefix            string
	platformProjectID string
	placement         ProjectPlacement
}

func (p pathProjectRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	servePathProject(w, r, p.prefix, p.platformProjectID, p.placement, p.Router)
}

// servePathProject serves r with next, the path's project in its context: a
// /platform path on the platform project's path that serves it, the platform
// project's own project paths refused, and a project placement does not
// serve refused by its id (see projectCellRefusal).
func servePathProject(w http.ResponseWriter, r *http.Request, prefix, platformProjectID string, placement ProjectPlacement, next http.Handler) {
	// The generated router matches the escaped path with the escapes of
	// unreserved characters undone, so every path check here reads that
	// path: "/projects/%70roj_platform" is the platform project's.
	path := r.URL.EscapedPath()
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	if refusePlatformProjectPath(w, r, path, prefix, platformProjectID) ||
		refuseWithoutPlatform(w, r, path, prefix, platformProjectID) {
		return
	}
	if served, ok := platformProjectPath(path, prefix, platformProjectID); ok {
		r, path = onPath(r, served), served
	}
	if id, ok := httputil.ProjectOfPath(path, prefix); ok {
		if refuseProjectCell(w, r, id, placement, SideOfPath(path) == SidePlatform) {
			return
		}
		r = r.WithContext(withPathProject(r.Context(), id))
	} else if id, ok := searchedProject(r, path, prefix); ok {
		// A search names its project in the query, and is that project's
		// as a path naming it is: served by its cell, asked about it.
		if refuseProjectCell(w, r, id, placement, false) {
			return
		}
		r = r.WithContext(withPathProject(r.Context(), id))
	}
	next.ServeHTTP(w, r)
}

// WithToolPathProjects serves the MCP endpoint's in-process requests as the
// API's mount serves the network's (see PathProject): a tool is an
// operation of the API, the platform's own at their /platform paths, and a
// project tool named with the platform project, or with a project placement
// does not serve, is refused as its path is.
func WithToolPathProjects(next http.Handler, platformProjectID string, placement ProjectPlacement) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		servePathProject(w, r, client.PathPrefix, platformProjectID, placement, next)
	})
}
