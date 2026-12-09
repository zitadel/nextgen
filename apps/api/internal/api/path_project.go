package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/ogen-go/ogen/uri"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/domain"
)

// The API's paths say their scope (the path map, docs/design): everything
// about one project is under /api/v1/projects/{project_id}/..., and what
// names no project (the signed-in person's own, project create and list,
// search) under /api/v1/platform/....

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

// pathProject is the project path names, under /api/v1/projects/.
func pathProject(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, client.PathPrefix)
	if !ok {
		return "", false
	}
	tail, ok := strings.CutPrefix(rest, "/projects/")
	if !ok {
		return "", false
	}
	id, _, _ := strings.Cut(tail, "/")
	if !domain.ValidCellSecretProject(id) {
		return "", false
	}
	return id, true
}

// withPathProjects puts the path's project into the request's context (see
// PathProject), after refusing the platform project's own paths and putting
// a request for one of the platform's paths on the platform project's path
// that serves it (see platformProjectPath).
func withPathProjects(next Router, platformProjectID string) Router {
	return pathProjectRouter{Router: next, platformProjectID: platformProjectID}
}

type pathProjectRouter struct {
	Router
	platformProjectID string
}

func (p pathProjectRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The generated router matches the escaped path with the escapes of
	// unreserved characters undone, so every path check here reads that path:
	// "/projects/%70roj_platform" is the platform project's.
	if normalized, ok := uri.NormalizeEscapedPath(r.URL.RawPath); ok && normalized != r.URL.RawPath {
		r = onPath(r, normalized)
	}
	if refusePlatformProjectPath(w, r, p.platformProjectID) {
		return
	}
	r = onPlatformProjectPath(r, p.platformProjectID)
	if id, ok := pathProject(r.URL.Path); ok {
		r = r.WithContext(withPathProject(r.Context(), id))
	}
	p.Router.ServeHTTP(w, r)
}

// WithToolPathProjects puts the path's project into the context of the MCP
// endpoint's in-process requests (see PathProject), as withPathProjects does
// for the network's. A tool is the project operation it names, for the
// platform project too (internal/mcp), so its path is the endpoint's own
// address and not one a caller chose: the refusal of the platform project's
// own paths is the network's alone.
func WithToolPathProjects(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := pathProject(r.URL.Path); ok {
			r = r.WithContext(withPathProject(r.Context(), id))
		}
		next.ServeHTTP(w, r)
	})
}
