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
// context (see PathProject). prefix is where next answers: client.PathPrefix,
// or "" for the root path alias.
func withPathProjects(next Router, prefix string) Router {
	return pathProjectRouter{Router: next, prefix: prefix}
}

type pathProjectRouter struct {
	Router
	prefix string
}

func (p pathProjectRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The generated router matches the escaped path with the escapes of
	// unreserved characters undone, so the project is read from that path:
	// "/projects/%70roj_1" names proj_1.
	path := r.URL.EscapedPath()
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	if id, ok := httputil.ProjectOfPath(path, p.prefix); ok {
		r = r.WithContext(withPathProject(r.Context(), id))
	}
	p.Router.ServeHTTP(w, r)
}

// WithToolPathProjects puts the path's project into the context of the MCP
// endpoint's in-process requests (see PathProject), as the API's mount does
// for the network's.
func WithToolPathProjects(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := httputil.ProjectOfPath(r.URL.EscapedPath(), client.PathPrefix); ok {
			r = r.WithContext(withPathProject(r.Context(), id))
		}
		next.ServeHTTP(w, r)
	})
}
