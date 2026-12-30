package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	api "github.com/zitadel/nextgen/internal/api/generated"
)

// TestPlatformPathsServeThePlatformProject: each of the platform's paths is
// served by the platform project's operation; the /platform paths written by
// hand are the platform's own, even where a twin's template matches them.
func TestPlatformPathsServeThePlatformProject(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/platform":                                   "/api/v1/projects/proj_platform",
		"/api/v1/platform/users":                             "/api/v1/projects/proj_platform/users",
		"/api/v1/platform/users/query":                       "/api/v1/projects/proj_platform/users/query",
		"/api/v1/platform/users/usr_1/passkeys":              "/api/v1/projects/proj_platform/users/usr_1/passkeys",
		"/api/v1/platform/users/me":                          "/api/v1/projects/proj_platform/users/me",
		"/api/v1/platform/users/me/passkeys":                 "/api/v1/projects/proj_platform/users/me/passkeys",
		"/api/v1/platform/me":                                "",
		"/api/v1/platform/sessions/me/csrf":                  "/api/v1/projects/proj_platform/sessions/me/csrf",
		"/api/v1/platform/teams/team_1/memberships/u_1":      "/api/v1/projects/proj_platform/teams/team_1/memberships/u_1",
		"/api/v1/platform/sign_ins":                          "/api/v1/projects/proj_platform/sign_ins",
		"/api/v1/platform/sign_ins/att_1/verify":             "/api/v1/projects/proj_platform/sign_ins/att_1/verify",
		"/api/v1/platform/auth_attempts/att_1/handoff":       "/api/v1/projects/proj_platform/auth_attempts/att_1/handoff",
		"/api/v1/platform/branding/brand_1":                  "/api/v1/projects/proj_platform/branding/brand_1",
		"/api/v1/platform/connections/query":                 "/api/v1/projects/proj_platform/connections/query",
		"/api/v1/platform/members":                           "",
		"/api/v1/platform/role_assignments":                  "",
		"/api/v1/platform/deployments/dep_1/rollback":        "/api/v1/projects/proj_platform/deployments/dep_1/rollback",
		"/api/v1/platform/origins/remove":                    "/api/v1/projects/proj_platform/origins/remove",
		"/api/v1/platform/invitations":                       "",
		"/api/v1/platform/invitations/inv_1":                 "",
		"/api/v1/platform/invitations/lookup":                "",
		"/api/v1/platform/invitations/accept":                "",
		"/api/v1/platform/users/me/projects":                 "",
		"/api/v1/platform/users/me/personal_access_tokens":   "",
		"/api/v1/platform/users/me/personal_access_tokens/x": "",
		"/api/v1/platform/residencies":                       "",
		"/api/v1/platform/search":                            "",
		"/api/v1/platform/claim/init":                        "",
		"/api/v1/platform/users//passkeys":                   "",
		"/api/v1/platformx":                                  "",
		"/api/v1/projects/proj_1/users":                      "",
	} {
		got, ok := platformProjectPath(http.MethodGet, path, client.PathPrefix, "proj_platform")
		assert.Equal(t, want != "", ok, path)
		assert.Equal(t, want, got, path)
	}
	_, ok := platformProjectPath(http.MethodGet, "/api/v1/platform/users", client.PathPrefix, "")
	assert.False(t, ok, "no platform project, no platform paths")
	got, ok := platformProjectPath(http.MethodGet, "/platform/users/me", "", "proj_platform")
	assert.True(t, ok, "the root path alias has the platform's paths too")
	assert.Equal(t, "/projects/proj_platform/users/me", got)
}

// TestThePlatformPathOfAPlatformProjectPath: every path of the platform
// project that the platform has a path for maps to it; operations available
// on projects only (claim, role assignments, members, invitations) and other
// projects' paths do not.
func TestThePlatformPathOfAPlatformProjectPath(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/projects/proj_platform":                            "/api/v1/platform",
		"/api/v1/projects/proj_platform/users":                      "/api/v1/platform/users",
		"/api/v1/projects/proj_platform/users/query":                "/api/v1/platform/users/query",
		"/api/v1/projects/proj_platform/users/usr_1/passkeys":       "/api/v1/platform/users/usr_1/passkeys",
		"/api/v1/projects/proj_platform/users/me":                   "/api/v1/platform/users/me",
		"/api/v1/projects/proj_platform/users/me/passkeys":          "/api/v1/platform/users/me/passkeys",
		"/api/v1/projects/proj_platform/role_assignments":           "",
		"/api/v1/projects/proj_platform/members":                    "",
		"/api/v1/projects/proj_platform/invitations":                "",
		"/api/v1/projects/proj_platform/sessions/me/csrf":           "/api/v1/platform/sessions/me/csrf",
		"/api/v1/projects/proj_platform/sessions/exchange":          "/api/v1/platform/sessions/exchange",
		"/api/v1/projects/proj_platform/teams/team_1/memberships/u": "/api/v1/platform/teams/team_1/memberships/u",
		"/api/v1/projects/proj_platform/sign_ins":                   "/api/v1/platform/sign_ins",
		"/api/v1/projects/proj_platform/auth_attempts":              "/api/v1/platform/auth_attempts",
		"/api/v1/projects/proj_platform/sign_ups":                   "/api/v1/platform/sign_ups",
		"/api/v1/projects/proj_platform/deployments/dep_1/rollback": "/api/v1/platform/deployments/dep_1/rollback",
		"/api/v1/projects/proj_platform/claim/init":                 "",
		"/api/v1/projects/proj_platformx/users":                     "",
		"/api/v1/projects/proj_1/users":                             "",
		"/api/v1/projects/proj_1/users/me":                          "",
		"/api/v1/platform/users":                                    "",
	} {
		got, ok := PlatformPath(path, "proj_platform")
		assert.Equal(t, want != "", ok, path)
		assert.Equal(t, want, got, path)
	}
	_, ok := PlatformPath("/api/v1/projects/proj_platform/users", "")
	assert.False(t, ok, "no platform project, no platform paths")
}

// TestThePlatformProjectPathIsRefused: no client names the platform project.
// Every path below it is refused with req.not_found, naming the /platform
// path where there is one; other projects' paths are not.
func TestThePlatformProjectPathIsRefused(t *testing.T) {
	for path, use := range map[string]string{
		"/api/v1/projects/proj_platform":                 "/api/v1/platform.",
		"/api/v1/projects/proj_platform/":                "/api/v1/platform.",
		"/api/v1/projects/proj_platform/branding":        "/api/v1/platform/branding.",
		"/api/v1/projects/proj_platform/users/me":        "/api/v1/platform/users/me.",
		"/api/v1/projects/proj_platform/members":         "its operations are under /api/v1/platform.",
		"/api/v1/projects/proj_platform/claim/init":      "its operations are under /api/v1/platform.",
		"/api/v1/projects/proj_platform/no/such/path/at": "its operations are under /api/v1/platform.",
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		require.True(t, refusePlatformProjectPath(w, r, path, client.PathPrefix, "proj_platform"), path)
		assert.Equal(t, http.StatusNotFound, w.Code, path)
		var answer struct{ Code, Message string }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &answer), path)
		assert.Equal(t, "req.not_found", answer.Code, path)
		assert.Contains(t, answer.Message, use, path)
	}
	for _, path := range []string{
		"/api/v1/projects/proj_1/branding",
		"/api/v1/projects/proj_platformx",
		"/api/v1/platform/branding",
		"/api/v1/projects",
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		assert.False(t, refusePlatformProjectPath(w, r, path, client.PathPrefix, "proj_platform"), path)
	}
	w := httptest.NewRecorder()
	assert.False(t, refusePlatformProjectPath(w, httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_platform", nil), "/api/v1/projects/proj_platform", client.PathPrefix, ""),
		"no platform project, nothing refused")
}

// TestThePlatformProjectIsNotDeleted: deleteProject shares its path with
// getProject, which the platform has, but is available on projects only: a
// DELETE of /platform must not be put on the platform project's path, and
// that path stays refused, without sending the caller to /platform.
func TestThePlatformProjectIsNotDeleted(t *testing.T) {
	var deleted []string
	servers, err := NewServers(deleteProjectHandler{deleted: &deleted}, NewSecurityHandler(nil),
		api.WithErrorHandler(OgenErrorHandler(0)), api.WithNotFound(OgenNotFound(nil)), api.WithMethodNotAllowed(OgenMethodNotAllowed))
	require.NoError(t, err)
	servers.PlatformProjectID = "proj_platform"
	mux := http.NewServeMux()
	identity := func(h http.Handler) http.Handler { return h }
	MountAPI(mux, identity, identity, servers)

	for path, want := range map[string]int{
		"/api/v1/platform":                 http.StatusMethodNotAllowed,
		"/api/v1/%70latform":               http.StatusMethodNotAllowed,
		"/platform":                        http.StatusMethodNotAllowed,
		"/api/v1/projects/proj_platform":   http.StatusNotFound,
		"/api/v1/projects/%70roj_platform": http.StatusNotFound,
		"/projects/proj_platform":          http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, path, nil))
		assert.Equal(t, want, rec.Code, path)
		assert.NotContains(t, rec.Body.String(), "use /api/v1/platform", path)
	}
	assert.Empty(t, deleted)

	got, ok := platformProjectPath(http.MethodPatch, "/api/v1/platform", client.PathPrefix, "proj_platform")
	assert.True(t, ok, "the path's other methods are the platform's")
	assert.Equal(t, "/api/v1/projects/proj_platform", got)
}

type deleteProjectHandler struct {
	api.UnimplementedHandler
	deleted *[]string
}

func (h deleteProjectHandler) DeleteProject(_ context.Context, params api.DeleteProjectParams) (api.DeleteProjectRes, error) {
	*h.deleted = append(*h.deleted, string(params.ProjectID))
	return &api.DeleteProjectAccepted{}, nil
}

// TestAnEscapedPlatformProjectPathIsRefused: the generated router undoes the
// escapes of unreserved characters before it routes, so the platform
// project's path spelled with one is refused as the plain path is, and an
// escaped /platform path is served by the platform project's operation, not
// by its unimplemented twin.
func TestAnEscapedPlatformProjectPathIsRefused(t *testing.T) {
	var got []string
	servers, err := NewServers(claimWindowHandler{got: &got}, NewSecurityHandler(nil),
		api.WithErrorHandler(OgenErrorHandler(0)), api.WithNotFound(OgenNotFound(nil)), api.WithMethodNotAllowed(OgenMethodNotAllowed))
	require.NoError(t, err)
	servers.PlatformProjectID = "proj_platform"
	mux := http.NewServeMux()
	identity := func(h http.Handler) http.Handler { return h }
	MountAPI(mux, identity, identity, servers)
	serve := func(method, path string) int {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec.Code
	}

	for _, path := range []string{
		"/api/v1/projects/proj_platform/users/me",
		"/api/v1/projects/proj%5Fplatform/users/me",
		"/api/v1/projects/proj%5fplatform/users/me",
		"/api/v1/projects/%70roj_platform/users/me",
		"/api/v1/%70rojects/proj_platform/users/me",
		"/api/v1/projects/%70roj_platform/claim/window?challenge_id=ch_1",
	} {
		assert.Equal(t, http.StatusNotFound, serve(http.MethodGet, path), path)
	}
	// The root path alias refuses it too.
	assert.Equal(t, http.StatusNotFound, serve(http.MethodGet, "/projects/%70roj_platform/users/me"))
	assert.Empty(t, got)

	var routed []string
	router := withPathProjects(routeRecorder{Router: servers.API, routed: &routed}, client.PathPrefix, "proj_platform")
	for _, path := range []string{"/api/v1/platform/sign_ins", "/api/v1/%70latform/sign_ins", "/api/v1/projects/proj%5Fplatform/sign_ins"} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, nil))
	}
	assert.Equal(t, []string{"createSignIn", "createSignIn"}, routed)
}

type routeRecorder struct {
	Router
	routed *[]string
}

func (r routeRecorder) ServeHTTP(_ http.ResponseWriter, req *http.Request) {
	route, _ := r.FindPath(req.Method, req.URL)
	*r.routed = append(*r.routed, route.OperationID())
}

type claimWindowHandler struct {
	api.UnimplementedHandler
	got *[]string
}

func (h claimWindowHandler) GetProjectClaimWindow(_ context.Context, params api.GetProjectClaimWindowParams) (api.GetProjectClaimWindowRes, error) {
	*h.got = append(*h.got, string(params.ProjectID))
	return &api.ClaimWindowResponse{ExpiresAt: time.Now()}, nil
}

// TestPlatformTwinsMirrorTheirProjectOperation: a /platform twin is served
// by the project operation it names, so it must promise what that operation
// does: the same method, credentials and scopes. Every twin names an
// operation of the spec, and no twin is left for an operation that has none.
func TestPlatformTwinsMirrorTheirProjectOperation(t *testing.T) {
	t.Parallel()
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&doc))
	type operation struct {
		OperationID string                `json:"operationId"`
		PlatformOf  string                `json:"x-zitadel-platform-of"`
		Security    []map[string][]string `json:"security"`
	}
	projectOps := map[string]operation{}
	type twin struct {
		method string
		op     operation
	}
	var twins []twin
	methods := map[string]string{}
	for _, item := range doc.Paths {
		for method, raw := range item {
			var op operation
			if json.Unmarshal(raw, &op) != nil || op.OperationID == "" {
				continue
			}
			if op.PlatformOf != "" {
				twins = append(twins, twin{method: method, op: op})
				continue
			}
			projectOps[op.OperationID] = op
			methods[op.OperationID] = method
		}
	}
	require.NotEmpty(t, twins)
	for _, tw := range twins {
		of, ok := projectOps[tw.op.PlatformOf]
		if !assert.True(t, ok, "%s is the twin of %s, which the spec has not", tw.op.OperationID, tw.op.PlatformOf) {
			continue
		}
		assert.Equal(t, methods[of.OperationID], tw.method, tw.op.OperationID)
		assert.True(t, slices.EqualFunc(of.Security, tw.op.Security, func(a, b map[string][]string) bool {
			if len(a) != len(b) {
				return false
			}
			for scheme, scopes := range a {
				if !slices.Equal(scopes, b[scheme]) {
					return false
				}
			}
			return true
		}), "%s: security differs from %s", tw.op.OperationID, of.OperationID)
	}
}

// TestToolRequestsAreServedAsTheNetworksAre: the MCP endpoint's in-process
// requests take the same paths as the network's: a platform tool's /platform
// path is served by the platform project's operation, and a project tool
// named with the platform project is refused.
func TestToolRequestsAreServedAsTheNetworksAre(t *testing.T) {
	var served []string
	handler := WithToolPathProjects(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		project, _ := PathProject(r.Context())
		served = append(served, r.URL.Path+" "+project)
	}), "proj_platform")

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/platform/users/query", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj_acme/users/query", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj_platform/users/query", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "/api/v1/platform/users/query")

	assert.Equal(t, []string{
		"/api/v1/projects/proj_platform/users/query proj_platform",
		"/api/v1/projects/proj_acme/users/query proj_acme",
	}, served)
}

// TestAPathBelowProjectsQueryNamesAProject: /projects/query lists projects
// and names none, but a path below it names "query" as its project like any
// other id, so the checks held to the path's project still run: a project
// secret is refused there, and a lookup finds nothing in a project that does
// not exist, instead of falling back to the credential's project.
func TestAPathBelowProjectsQueryNamesAProject(t *testing.T) {
	var served []string
	handler := WithToolPathProjects(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		project, ok := PathProject(r.Context())
		served = append(served, fmt.Sprintf("%s %s %t", r.URL.Path, project, ok))
	}), "proj_platform")

	for _, path := range []string{"/api/v1/projects/query", "/api/v1/projects/query/users/usr_1", "/api/v1/projects/query/users/query"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, nil))
	}
	assert.Equal(t, []string{
		"/api/v1/projects/query  false",
		"/api/v1/projects/query/users/usr_1 query true",
		"/api/v1/projects/query/users/query query true",
	}, served)
}

// TestPlatformPathsWithoutAPlatformProject: a server with no platform
// project serves none of the platform's paths that a project path would,
// rather than running their generated operations.
func TestPlatformPathsWithoutAPlatformProject(t *testing.T) {
	servers, err := NewServers(claimWindowHandler{got: new([]string)}, NewSecurityHandler(nil),
		api.WithErrorHandler(OgenErrorHandler(0)), api.WithNotFound(OgenNotFound(nil)), api.WithMethodNotAllowed(OgenMethodNotAllowed))
	require.NoError(t, err)
	mux := http.NewServeMux()
	identity := func(h http.Handler) http.Handler { return h }
	MountAPI(mux, identity, identity, servers)

	for _, path := range []string{"/api/v1/platform/users/query", "/platform/users/query"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
		assert.Contains(t, rec.Body.String(), "no platform project", path)
	}
}

// TestTheGoClientHasEveryPath: the public Go client (api/.ogen-client.yaml)
// is generated from every path of the spec, the platform's included, so the
// platform's operations are methods of their own (QueryPlatformUsers) and no
// caller names the platform project.
func TestTheGoClientHasEveryPath(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", ".ogen-client.yaml"))
	require.NoError(t, err)
	var cfg struct {
		Generator struct {
			Filters struct {
				PathRegex string `yaml:"path_regex"`
			} `yaml:"filters"`
		} `yaml:"generator"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &cfg))
	filter := regexp.MustCompile(cfg.Generator.Filters.PathRegex)

	var doc struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&doc))
	for path := range doc.Paths {
		assert.True(t, filter.MatchString(path), path)
	}
}
