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
func withPathProjects(next Router, prefix, platformProjectID string) Router {
	return pathProjectRouter{Router: next, prefix: prefix, platformProjectID: platformProjectID}
}

type pathProjectRouter struct {
	Router
	prefix            string
	platformProjectID string
}

func (p pathProjectRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The generated router matches the escaped path with the escapes of
	// unreserved characters undone, so every path check here reads that
	// path: "/projects/%70roj_platform" is the platform project's.
	path := r.URL.EscapedPath()
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	if refusePlatformProjectPath(w, r, path, p.prefix, p.platformProjectID) {
		return
	}
	if served, ok := platformProjectPath(path, p.prefix, p.platformProjectID); ok {
		r, path = onPath(r, served), served
	}
	if id, ok := httputil.ProjectOfPath(path, p.prefix); ok {
		r = r.WithContext(withPathProject(r.Context(), id))
	}
	p.Router.ServeHTTP(w, r)
}

// WithToolPathProjects puts the path's project into the context of the MCP
// endpoint's in-process requests (see PathProject), as the API's mount does
// for the network's. A tool is the project operation it names, for the
// platform project too (internal/mcp), so its path is the endpoint's own
// address and not one a caller chose: the refusal of the platform project's
// own paths is the network's alone.
func WithToolPathProjects(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := httputil.ProjectOfPath(r.URL.EscapedPath(), client.PathPrefix); ok {
			r = r.WithContext(withPathProject(r.Context(), id))
		}
		next.ServeHTTP(w, r)
	})
}
