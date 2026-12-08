package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/domain"
)

// The API's paths say their scope (the path map, docs/design): everything
// about a project is under /api/v1/projects/{project_id}/..., its access and
// lifecycle included, and what names no project (a person's own projects and
// tokens, residencies, search, an invitation's answer) under
// /api/v1/platform/....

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
