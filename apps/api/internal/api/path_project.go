package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/domain"
)

// The API's paths say their scope (the path map, docs/design): everything
// inside a project is under /api/v1/projects/{project_id}/..., and what is
// about the people, teams and access around projects under
// /api/v1/platform/..., where a project's access sits under
// /api/v1/platform/projects/{project_id}/....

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

// pathProject is the project path names, under /api/v1/projects/ or
// /api/v1/platform/projects/.
func pathProject(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, client.PathPrefix)
	if !ok {
		return "", false
	}
	rest = strings.TrimPrefix(rest, "/platform")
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
// PathProject).
func withPathProjects(next Router) Router {
	return pathProjectRouter{next}
}

type pathProjectRouter struct{ Router }

func (p pathProjectRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathProject(r.URL.Path); ok {
		r = r.WithContext(withPathProject(r.Context(), id))
	}
	p.Router.ServeHTTP(w, r)
}
