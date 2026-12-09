package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
)

// TestPlatformPathsServeThePlatformProject: each of the platform's paths is
// served by the platform project's operation; the /platform paths written by
// hand are the platform's own, even where a twin's template matches them.
func TestPlatformPathsServeThePlatformProject(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/platform":                              "/api/v1/projects/proj_platform",
		"/api/v1/platform/users":                        "/api/v1/projects/proj_platform/users",
		"/api/v1/platform/users/query":                  "/api/v1/projects/proj_platform/users/query",
		"/api/v1/platform/users/usr_1/passkeys":         "/api/v1/projects/proj_platform/users/usr_1/passkeys",
		"/api/v1/platform/me":                           "/api/v1/projects/proj_platform/users/me",
		"/api/v1/platform/me/passkeys":                  "/api/v1/projects/proj_platform/users/me/passkeys",
		"/api/v1/platform/sessions/me/csrf":             "/api/v1/projects/proj_platform/sessions/me/csrf",
		"/api/v1/platform/teams/team_1/memberships/u_1": "/api/v1/projects/proj_platform/teams/team_1/memberships/u_1",
		"/api/v1/platform/flows":                        "/api/v1/projects/proj_platform/flows",
		"/api/v1/platform/flows/flow_1/submit":          "/api/v1/projects/proj_platform/flows/flow_1/submit",
		"/api/v1/platform/auth_attempts/att_1/handoff":  "/api/v1/projects/proj_platform/auth_attempts/att_1/handoff",
		"/api/v1/platform/branding/brand_1":             "/api/v1/projects/proj_platform/branding/brand_1",
		"/api/v1/platform/idps/query":                   "/api/v1/projects/proj_platform/idps/query",
		"/api/v1/platform/members":                      "/api/v1/projects/proj_platform/members",
		"/api/v1/platform/origins/remove":               "/api/v1/projects/proj_platform/origins/remove",
		"/api/v1/platform/invitations":                  "/api/v1/projects/proj_platform/invitations",
		"/api/v1/platform/invitations/inv_1":            "/api/v1/projects/proj_platform/invitations/inv_1",
		"/api/v1/platform/invitations/lookup":           "",
		"/api/v1/platform/invitations/accept":           "",
		"/api/v1/platform/me/projects":                  "",
		"/api/v1/platform/me/personal_access_tokens":    "",
		"/api/v1/platform/me/personal_access_tokens/x":  "",
		"/api/v1/platform/residencies":                  "",
		"/api/v1/platform/search":                       "",
		"/api/v1/platform/claim/init":                   "",
		"/api/v1/platform/users//passkeys":              "",
		"/api/v1/platformx":                             "",
		"/api/v1/projects/proj_1/users":                 "",
	} {
		got, ok := platformProjectPath(path, "proj_platform")
		assert.Equal(t, want != "", ok, path)
		assert.Equal(t, want, got, path)
	}
	_, ok := platformProjectPath("/api/v1/platform/users", "")
	assert.False(t, ok, "no platform project, no platform paths")
}

// TestThePlatformPathOfAPlatformProjectPath: every path of the platform
// project that the platform has a path for maps to it; its claim and other
// projects' paths do not.
func TestThePlatformPathOfAPlatformProjectPath(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/projects/proj_platform":                            "/api/v1/platform",
		"/api/v1/projects/proj_platform/users":                      "/api/v1/platform/users",
		"/api/v1/projects/proj_platform/users/query":                "/api/v1/platform/users/query",
		"/api/v1/projects/proj_platform/users/usr_1/passkeys":       "/api/v1/platform/users/usr_1/passkeys",
		"/api/v1/projects/proj_platform/users/me":                   "/api/v1/platform/me",
		"/api/v1/projects/proj_platform/users/me/passkeys":          "/api/v1/platform/me/passkeys",
		"/api/v1/projects/proj_platform/sessions/me/csrf":           "/api/v1/platform/sessions/me/csrf",
		"/api/v1/projects/proj_platform/sessions/exchange":          "/api/v1/platform/sessions/exchange",
		"/api/v1/projects/proj_platform/teams/team_1/memberships/u": "/api/v1/platform/teams/team_1/memberships/u",
		"/api/v1/projects/proj_platform/flows":                      "/api/v1/platform/flows",
		"/api/v1/projects/proj_platform/auth_attempts":              "/api/v1/platform/auth_attempts",
		"/api/v1/projects/proj_platform/flow_definitions":           "/api/v1/platform/flow_definitions",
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
		"/api/v1/projects/proj_platform/users/me":        "/api/v1/platform/me.",
		"/api/v1/projects/proj_platform/claim/init":      "its operations are under /api/v1/platform.",
		"/api/v1/projects/proj_platform/no/such/path/at": "its operations are under /api/v1/platform.",
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		require.True(t, refusePlatformProjectPath(w, r, "proj_platform"), path)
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
		assert.False(t, refusePlatformProjectPath(w, r, "proj_platform"), path)
	}
	w := httptest.NewRecorder()
	assert.False(t, refusePlatformProjectPath(w, httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_platform", nil), ""),
		"no platform project, nothing refused")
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
	onACell := cell.New(cell.Config{Self: "eu1", Secret: []byte("hop-secret")}).Wrap(mux)
	for _, path := range []string{
		"/eu1/api/v1/projects/%70roj_platform/claim/window?challenge_id=ch_1",
		"/eu1/api/v1/projects/proj%5Fplatform/claim/window?challenge_id=ch_1",
	} {
		rec := httptest.NewRecorder()
		onACell.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
	}
	assert.Empty(t, got)

	var routed []string
	router := withPathProjects(routeRecorder{Router: servers.API, routed: &routed}, "proj_platform")
	for _, path := range []string{"/api/v1/platform/flows", "/api/v1/%70latform/flows", "/api/v1/projects/proj%5Fplatform/flows"} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, nil))
	}
	assert.Equal(t, []string{"createFlow", "createFlow"}, routed)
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
