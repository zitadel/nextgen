package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/zitadel/nextgen/api/client"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// The scoped paths (cell POC, step 1 of the path move): every operation also
// answers under one of two prefixes that say its scope, so routing can go by
// the path alone.
//
//   - /api/v1/platform/... is about the people, teams and access around
//     projects, which the control plane holds.
//   - /api/v1/projects/{project_id}/... is everything inside a project, which
//     its cell holds.
//
// Until the OpenAPI paths move (step 2) a scoped path is served by today's
// operation: the path's project becomes its project_id, in the query and,
// for the four operations that take it there, in the body. Today's paths keep
// working beside them.

const (
	platformScope = "/platform"
	projectsScope = "/projects/"
)

// projectResources are the collections that move under a project. What else
// sits under /projects/{id} (the project record, members, claim, origins,
// previews) is an operation of its own today and is left as it is.
var projectResources = map[string]bool{
	"users": true, "sessions": true, "flows": true, "auth_attempts": true,
	"schemas": true, "flow_definitions": true, "branding": true,
	"oauth_settings": true, "idps": true, "applications": true,
	"policies": true, "releases": true, "deployments": true,
	"variables": true, "events": true, "teams": true,
}

// bodyProjectOperations take their project in the body, not the query.
var bodyProjectOperations = map[string]bool{
	api.CreateFlowOperation:            true,
	api.CreateAuthAttemptOperation:     true,
	api.CreateSessionOperation:         true,
	api.PublishFlowDefinitionOperation: true,
}

const maxScopedBody = 4 << 20

type pathProjectKey struct{}

// withPathProject records the project a scoped path names.
func withPathProject(ctx context.Context, projectID string) context.Context {
	return context.WithValue(ctx, pathProjectKey{}, projectID)
}

// PathProject is the project the request's path names, when it is a scoped
// path under /projects/{project_id}. A project secret must be that project's,
// and a person's lookups by id stay in it.
func PathProject(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(pathProjectKey{}).(string)
	return id, ok && id != ""
}

// scopedPath maps a path under client.PathPrefix onto today's operation path.
// It returns the path, the project the path names (empty for a platform
// path) and whether the path was a scoped one.
func scopedPath(path string) (target, projectID string, ok bool) {
	rest, ok := strings.CutPrefix(path, client.PathPrefix)
	if !ok || !strings.HasPrefix(rest, "/") {
		return "", "", false
	}
	if p, ok := strings.CutPrefix(rest, platformScope); ok && (p == "" || p[0] == '/') {
		return platformPath(p)
	}
	tail, ok := strings.CutPrefix(rest, projectsScope)
	if !ok {
		return "", "", false
	}
	id, sub, _ := strings.Cut(tail, "/")
	if id == "" || !domain.ValidCellSecretProject(id) {
		return "", "", false
	}
	res, _, _ := strings.Cut(sub, "/")
	if !projectResources[res] {
		return "", "", false
	}
	return client.PathPrefix + "/" + sub, id, true
}

// platformPath maps a path below /platform. Unknown paths map to nothing and
// get the API's 404.
func platformPath(p string) (string, string, bool) {
	switch {
	case p == "/me" || strings.HasPrefix(p, "/me/"):
		return client.PathPrefix + "/users" + p, "", true
	case p == "/search", p == "/residencies", p == "/invitations/lookup", p == "/invitations/accept", p == "/invitations/reject":
		return client.PathPrefix + p, "", true
	case p == "/teams" || strings.HasPrefix(p, "/teams/"):
		return client.PathPrefix + p, domain.PlatformProjectID, true
	}
	tail, ok := strings.CutPrefix(p, "/projects")
	if !ok || (tail != "" && tail[0] != '/') {
		return "", "", false
	}
	if tail == "" || tail == "/" || tail == "/query" {
		return client.PathPrefix + "/projects" + tail, "", true
	}
	id, sub, _ := strings.Cut(strings.TrimPrefix(tail, "/"), "/")
	if id == "" {
		return "", "", false
	}
	res, below, _ := strings.Cut(sub, "/")
	switch res {
	case "", "members", "claim":
		return client.PathPrefix + "/projects" + tail, "", true
	case "grants", "invitations":
		if below != "" {
			below = "/" + below
		}
		return client.PathPrefix + "/" + res + below, id, true
	}
	return "", "", false
}

// withScopedPaths serves the scoped paths with today's operations (see
// scopedPath). It maps the path for FindPath too, so a wrapper around it sees
// the operation a scoped path names.
func withScopedPaths(next Router) Router {
	return scopedPathRouter{next}
}

type scopedPathRouter struct{ Router }

func (s scopedPathRouter) FindPath(method string, u *url.URL) (api.Route, bool) {
	if target, _, ok := scopedTarget(u); ok {
		u = target
	}
	return s.Router.FindPath(method, u)
}

func (s scopedPathRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	target, projectID, ok := scopedTarget(r.URL)
	if !ok {
		s.Router.ServeHTTP(w, r)
		return
	}
	served := r.WithContext(r.Context())
	served.URL = target
	if projectID != "" {
		served = served.WithContext(withPathProject(served.Context(), projectID))
		if route, ok := s.Router.FindPath(r.Method, target); ok && bodyProjectOperations[route.Name()] {
			if !setBodyProject(served, projectID) {
				mismatch := domain.ErrRequestInvalid().WithMessage("the body's project_id is not the project the path names")
				writeErrorResponse(r.Context(), w, errorResponse(mismatch))
				return
			}
		}
	}
	s.Router.ServeHTTP(w, served)
}

// scopedTarget is u at today's operation path, with the path's project as
// its project_id query parameter (any project_id the caller sent is
// replaced). A URL with an escaped path is not mapped.
func scopedTarget(u *url.URL) (*url.URL, string, bool) {
	if u.RawPath != "" {
		return nil, "", false
	}
	path, projectID, ok := scopedPath(u.Path)
	if !ok {
		return nil, "", false
	}
	target := *u
	target.Path = path
	if projectID != "" {
		q := target.Query()
		q.Set("project_id", projectID)
		target.RawQuery = q.Encode()
	}
	return &target, projectID, true
}

// setBodyProject puts projectID into a JSON body's project_id, or checks the
// one it has. A body that is not a JSON object is left for the operation to
// refuse.
func setBodyProject(r *http.Request, projectID string) bool {
	if r.Body == nil || r.Body == http.NoBody {
		return true
	}
	read, err := io.ReadAll(io.LimitReader(r.Body, maxScopedBody+1))
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(read))
	r.ContentLength = int64(len(read))
	if err != nil || len(read) > maxScopedBody {
		return true
	}
	var body map[string]json.RawMessage
	if json.Unmarshal(read, &body) != nil {
		return true
	}
	if raw, ok := body["project_id"]; ok {
		var got string
		if json.Unmarshal(raw, &got) != nil || got != projectID {
			return false
		}
		return true
	}
	body["project_id"], _ = json.Marshal(projectID)
	out, err := json.Marshal(body)
	if err != nil {
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(out))
	r.ContentLength = int64(len(out))
	r.Header.Del("Content-Length")
	return true
}
