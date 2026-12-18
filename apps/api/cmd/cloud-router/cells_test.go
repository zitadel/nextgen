package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

// The cells prototype's services (deploy/cells/README.md): the platform with
// its built-in cell eu1, and the remote cell us1.
const remoteCell = "us1"

// cellsRouterJSON is deploy/cells/router.json.
func cellsRouterJSON(t *testing.T) []byte {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "deploy", "cells", "router.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// cellsRouter routes deploy/cells/router.json to stand-ins for the
// platform and us1, which answer with their name and the request.
func cellsRouter(t *testing.T) *Router {
	t.Helper()
	router, err := newRouter(cellsRouterJSON(t), map[string]*url.URL{"platform": backend(t, "platform"), remoteCell: backend(t, remoteCell)})
	if err != nil {
		t.Fatal(err)
	}
	return router
}

// sealed is a bearer shaped as a sealed token of project: a compact JWE
// whose protected header names it. Nothing else of it is read to route.
func sealed(project string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"dir","enc":"A256GCM","kid":"enc_key_1","zitadel_project":"` + project + `"}`))
	return header + "..iv.ciphertext.tag"
}

// decided is where the router sends req: a service, "refused <status>", or
// "none".
func decided(r *Router, req *http.Request) string {
	rule := r.route(req)
	switch {
	case rule == nil:
		return "none"
	case rule.status != 0:
		return "refused " + http.StatusText(rule.status)
	}
	return rule.service
}

func TestCellsRouterSendsEachPathWhereTheRulesSay(t *testing.T) {
	router := cellsRouter(t)
	const us, eu, ap = "proj_us1_01JABC", "proj_eu1_01JABC", "proj_ap1_01JABC"
	for _, tc := range []struct {
		method, target string
		header         map[string]string
		want           string
	}{
		// 1. The platform's paths, a us1 project's access included.
		{"GET", "/api/v1/platform/residencies", nil, "platform"},
		{"POST", "/api/v1/platform/search", nil, "platform"},
		{"POST", "/api/v1/platform/search?project_id=" + eu, nil, "platform"},
		{"PATCH", "/api/v1/platform/teams/team_1", nil, "platform"},
		{"GET", "/api/v1/platform/users/me/teams", nil, "platform"},
		{"GET", "/api/v1/platform/users/me/projects", nil, "platform"},
		{"POST", "/api/v1/platform/sessions", nil, "platform"},
		{"GET", "/platform/users/me", nil, "platform"},
		{"POST", "/api/v1/mcp", nil, "platform"},
		{"POST", "/api/v1/mcp/x/all/readonly", nil, "platform"},
		{"POST", "/api/v1/projects/query", nil, "platform"},
		{"POST", "/projects/query", nil, "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", nil, "platform"},
		{"POST", "/api/v1/projects/" + us + "/role_assignments/query", nil, "platform"},
		{"DELETE", "/api/v1/projects/" + us + "/invitations/inv_1", nil, "platform"},
		{"GET", "/projects/" + us + "/members", nil, "platform"},
		{"GET", "/console/", nil, "platform"},
		{"GET", "/console/runtime.json", nil, "platform"},
		{"GET", "/console/login?return_to=%2F", nil, "platform"},
		{"GET", "/oauth/authorize", nil, "platform"},
		{"GET", "/.well-known/oauth-authorization-server/oauth", nil, "platform"},
		{"GET", "/.well-known/oauth-protected-resource/api/v1/mcp", nil, "platform"},
		// The cells' calls are not public: a cell reaches the platform
		// directly.
		{"POST", "/_cp/v1/cells/join", nil, "refused Not Found"},
		{"POST", "/_cp/v1/authorize", nil, "refused Not Found"},
		{"GET", "/_cp", nil, "refused Not Found"},
		{"PUT", "/_cell/v1/projects/" + us, nil, "refused Not Found"},
		// 2. A us1 project's paths.
		{"GET", "/api/v1/projects/" + us, nil, remoteCell},
		{"POST", "/api/v1/projects/" + us + "/search", nil, remoteCell},
		{"POST", "/projects/" + us + "/search", nil, remoteCell},
		// A search naming its project in the query is the platform's, which
		// answers 421 for another cell's project.
		{"POST", "/api/v1/platform/search?project_id=" + us, nil, "platform"},
		{"POST", "/platform/search?project_id=" + us + "&limit_per_type=5", nil, "platform"},
		{"GET", "/api/v1/projects/" + us + "/users?page_size=1", nil, remoteCell},
		{"GET", "/api/v1/projects/" + us + "/claim/window", nil, remoteCell},
		{"POST", "/api/v1/projects/" + us + "/claim/complete", nil, remoteCell},
		{"POST", "/api/v1/projects/" + us + "/mcp", nil, remoteCell},
		{"GET", "/api/v1/projects/" + us + "/membersx", nil, remoteCell},
		{"GET", "/projects/" + us + "/applications", nil, remoteCell},
		{"GET", "/oauth/" + us + "/authorize", nil, remoteCell},
		{"POST", "/oauth/" + us + "/token", nil, remoteCell},
		{"GET", "/oauth/" + us + "/.well-known/openid-configuration", nil, remoteCell},
		{"GET", "/.well-known/oauth-authorization-server/oauth/" + us, nil, remoteCell},
		{"GET", "/.well-known/oauth-protected-resource/api/v1/projects/" + us + "/mcp", nil, remoteCell},
		// Another cell's id, an unknown cell's and an id naming no cell go
		// to the platform, which serves eu1 and answers 421 or 404.
		{"GET", "/api/v1/projects/" + eu + "/users", nil, "platform"},
		{"GET", "/api/v1/projects/" + ap + "/users", nil, "platform"},
		{"GET", "/api/v1/projects/proj_us1_a_b/users", nil, "platform"},
		{"GET", "/api/v1/projects/proj_us1x_01J/users", nil, "platform"},
		{"GET", "/api/v1/projects/proj_platform/users", nil, "platform"},
		{"GET", "/oauth/" + ap + "/authorize", nil, "platform"},
		{"GET", "/oauth/proj_us1_/authorize", nil, "platform"},
		// 3. Create: by residency, else by the client's region, else eu1.
		{"POST", "/api/v1/projects?residency=us1", nil, remoteCell},
		{"POST", "/projects?residency=us1", nil, remoteCell},
		{"POST", "/api/v1/projects?residency=eu1", nil, "platform"},
		{"POST", "/api/v1/projects?residency=ap1", nil, "platform"},
		{"POST", "/api/v1/projects?residency=", nil, "platform"},
		{"POST", "/api/v1/projects?residency=eu1", map[string]string{"X-Client-Region": "us"}, "platform"},
		{"POST", "/api/v1/projects?residency=us1", map[string]string{"X-Client-Region": "de"}, remoteCell},
		{"POST", "/api/v1/projects", map[string]string{"X-Client-Region": "us"}, remoteCell},
		{"POST", "/api/v1/projects", map[string]string{"X-Client-Region": "US"}, remoteCell},
		{"POST", "/api/v1/projects", map[string]string{"X-Client-Region": "usa"}, "platform"},
		{"POST", "/api/v1/projects", map[string]string{"X-Client-Region": "de"}, "platform"},
		{"POST", "/api/v1/projects", nil, "platform"},
		{"GET", "/api/v1/projects?residency=us1", nil, "platform"},
		// A secret of a us1 project takes its access and its own list to
		// us1, which can open it; a person's credential, another cell's
		// secret, or anything that is no sealed token stays with the
		// platform.
		{"GET", "/api/v1/projects/" + us + "/members", map[string]string{"Authorization": "Bearer " + sealed(us)}, remoteCell},
		{"POST", "/projects/" + us + "/role_assignments/query", map[string]string{"Authorization": "Bearer " + sealed(us)}, remoteCell},
		{"DELETE", "/api/v1/projects/" + us + "/invitations/inv_1", map[string]string{"Authorization": "Bearer " + sealed(us)}, remoteCell},
		{"POST", "/api/v1/projects/query", map[string]string{"Authorization": "Bearer " + sealed(us)}, remoteCell},
		{"POST", "/projects/query", map[string]string{"Authorization": "Bearer " + sealed(us)}, remoteCell},
		{"POST", "/api/v1/projects/query", map[string]string{"Authorization": "Bearer " + sealed(eu)}, "platform"},
		{"GET", "/api/v1/projects/" + eu + "/members", map[string]string{"Authorization": "Bearer " + sealed(us)}, "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", map[string]string{"Authorization": "Bearer " + sealed(eu)}, "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", map[string]string{"Authorization": "Bearer zpat_x"}, "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", map[string]string{"Authorization": "Bearer a.b.c"}, "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", map[string]string{"Authorization": "Bearer !.b.c.d.e"}, "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", map[string]string{"Authorization": sealed(us)}, "platform"},
		{"GET", "/api/v1/platform/users/me", map[string]string{"Authorization": "Bearer " + sealed(us)}, "platform"},
		// 4. Everything else.
		{"GET", "/", nil, "platform"},
		{"GET", "/api/v1/livez", nil, "platform"},
		{"GET", "/readyz", nil, "platform"},
		{"GET", "/api/v1/openapi.json", nil, "platform"},
		{"GET", "/idp/okta/callback", nil, "platform"},
		{"GET", "/__nextgen/idp/okta/callback", nil, "platform"},
		{"GET", "/_cpx", nil, "platform"},
	} {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		for k, v := range tc.header {
			req.Header.Set(k, v)
		}
		if got := decided(router, req); got != tc.want {
			t.Errorf("%s %s %v: routed to %q, want %q", tc.method, tc.target, tc.header, got, tc.want)
		}
	}
}

func TestCellsRouterForwardsAndRefuses(t *testing.T) {
	router := cellsRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "https://id.example.com/api/v1/projects?residency=us1", nil))
	if got, want := rec.Body.String(), "us1 /api/v1/projects?residency=us1 id.example.com https"; got != want {
		t.Errorf("create: got %q, want %q", got, want)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/_cp/v1/cells/join", strings.NewReader(`{}`)))
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "platform") {
		t.Errorf("/_cp: %d %q, want the router's own 404", rec.Code, rec.Body.String())
	}
}

func TestCellsRouterDropsTheHeadersServersTrust(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	router, err := newRouter(cellsRouterJSON(t), map[string]*url.URL{"platform": u, remoteCell: u})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj_us1_01J/users", nil)
	for _, h := range []string{"X-Zitadel-Cell-Assertion", "x-zitadel-invoked-by", "X-Zitadel-Anything", "X-Zitadel-CSRF", "X-Zitadel-Login-Path", "X-Client-Region", "Authorization"} {
		req.Header.Set(h, "client")
	}
	router.ServeHTTP(httptest.NewRecorder(), req)
	for _, h := range []string{"X-Zitadel-Cell-Assertion", "X-Zitadel-Invoked-By", "X-Zitadel-Anything"} {
		if v, ok := got[http.CanonicalHeaderKey(h)]; ok {
			t.Errorf("%s reached the cell: %q", h, v)
		}
	}
	// The API's own client headers pass: the CSRF token of a cookie
	// session's writes and the SDK proxy's login path.
	for _, h := range []string{"X-Zitadel-CSRF", "X-Zitadel-Login-Path", "X-Client-Region", "Authorization"} {
		if got.Get(h) != "client" {
			t.Errorf("%s did not reach the cell", h)
		}
	}
}

// TestCellsRouterAgreesWithSideOfPath checks router.json against
// api.SideOfPath, which each server refuses the other side's paths by
// (421): for every operation of the OpenAPI document, at the API's prefix
// and at the root alias, and the paths outside it, a cell gets only its own
// projects' paths, and every other path goes to the platform. A new
// platform path under /projects/{project_id} that router.json does not know
// fails here.
func TestCellsRouterAgreesWithSideOfPath(t *testing.T) {
	router := cellsRouter(t)
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(bundled.Reader()).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	param := regexp.MustCompile(`\{[a-z_]+\}`)
	ids := []string{"proj_us1_01JABC", "proj_eu1_01JABC", "proj_ap1_01JABC", "proj_us1_a_b", "proj_platform", "query"}
	checked := 0
	for template, operations := range doc.Paths {
		for method := range operations {
			method = strings.ToUpper(method)
			if !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE"}, method) {
				continue
			}
			for _, id := range ids {
				path := strings.ReplaceAll(template, "{project_id}", id)
				path = param.ReplaceAllString(path, "x_1")
				for _, p := range []string{client.PathPrefix + path, path} {
					checkSide(t, router, method, p)
					checkSecretSide(t, router, method, p, id)
					checked++
				}
			}
		}
	}
	for _, p := range []string{
		"/oauth", "/oauth/token", "/oauth/proj_us1_01J/authorize", "/oauth/proj_eu1_01J/token", "/oauth/proj_platform/token",
		"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server/oauth/proj_us1_01J",
		"/.well-known/oauth-protected-resource/api/v1/projects/proj_us1_01J/mcp",
		"/.well-known/oauth-authorization-server/oauth/proj_ap1_01J", "/oauth/proj_us1_01J/.well-known/openid-configuration",
		"/api/v1/mcp", "/api/v1/projects/proj_us1_01J/mcp/x/all", "/idp/okta/callback", "/__nextgen/idp/okta/callback",
		"/console/runtime.json", "/livez", "/csp-report",
	} {
		checkSide(t, router, http.MethodGet, p)
	}
	if checked < 500 {
		t.Fatalf("checked %d operation paths; the OpenAPI document was not read", checked)
	}
}

// checkSide checks one request against SideOfPath: a cell's path goes to
// the cell its project id names (the platform's built-in eu1 for any other),
// every other path to the platform. POST /projects is routed by its query
// and headers, so the plain request goes to the platform's eu1.
func checkSide(t *testing.T, router *Router, method, path string) {
	t.Helper()
	want := "platform"
	if api.SideOfPath(path) == api.SideCell {
		if cell, ok := domain.ProjectCell(projectOf(path)); ok && cell == remoteCell {
			want = remoteCell
		}
	}
	if got := decided(router, httptest.NewRequest(method, path, nil)); got != want {
		t.Errorf("%s %s (side %s): routed to %q, want %q", method, path, api.SideOfPath(path), got, want)
	}
}

// checkSecretSide checks a request with a secret of project (the path's,
// or us1's on a path naming none) against SideOfRequest: a request a cell
// serves goes to the cell its path or, on the platform's paths, its secret
// names; every other one to the platform.
func checkSecretSide(t *testing.T, router *Router, method, path, project string) {
	t.Helper()
	if !domain.PrefixProject.Matches(project) || !strings.Contains(path, project) {
		project = "proj_us1_01JABC"
	}
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+sealed(project))
	want := "platform"
	if api.SideOfRequest(req) == api.SideCell {
		named := projectOf(path)
		if api.SideOfPath(path) != api.SideCell {
			named = project
		}
		if cell, ok := domain.ProjectCell(named); ok && cell == remoteCell {
			want = remoteCell
		}
	}
	if got := decided(router, req); got != want {
		t.Errorf("%s %s with a secret of %s (side %s): routed to %q, want %q", method, path, project, api.SideOfRequest(req), got, want)
	}
}

// projectOf is the project a cell's path names, as SideOfPath reads it.
func projectOf(path string) string {
	rest := strings.TrimPrefix(path, client.PathPrefix)
	if id, ok := httputil.ProjectOfPath(rest, ""); ok {
		return id
	}
	for segment := range strings.SplitSeq(path, "/") {
		if domain.PrefixProject.Matches(segment) {
			return segment
		}
	}
	return ""
}

func TestRouterMatchesMethodsAndHasConditions(t *testing.T) {
	config := []byte(`{"rewrites": [
		{"source": "/a", "methods": ["post"], "destination": {"service": "one"}},
		{"source": "/b", "has": [{"type": "query", "key": "q"}], "destination": {"service": "one"}},
		{"source": "/c", "has": [{"type": "query", "key": "q", "value": "x|y"}], "destination": {"service": "one"}},
		{"source": "/d", "has": [{"type": "header", "key": "x-region", "value": "(?i)us"}, {"type": "query", "key": "q", "value": "1"}], "destination": {"service": "one"}},
		{"source": "/e", "has": [{"type": "host", "value": "one.example.com"}, {"type": "header", "key": "X-Any"}], "destination": {"service": "one"}},
		{"source": "/f", "destination": {"status": 403}},
		{"source": "/(.*)", "destination": {"service": "two"}}
	]}`)
	router, err := newRouter(config, map[string]*url.URL{"one": backend(t, "one"), "two": backend(t, "two")})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, target, host string
		header               map[string]string
		want                 string
	}{
		{"POST", "/a", "", nil, "one"},
		{"GET", "/a", "", nil, "two"},
		{"GET", "/b?q", "", nil, "one"},
		{"GET", "/b?q=anything", "", nil, "one"},
		{"GET", "/b?r=1", "", nil, "two"},
		{"GET", "/c?q=x", "", nil, "one"},
		{"GET", "/c?q=y", "", nil, "one"},
		{"GET", "/c?q=xy", "", nil, "two"},
		{"GET", "/c?q=y&q=x", "", nil, "one"},
		{"GET", "/c?q=z&q=x", "", nil, "two"}, // the first value counts
		{"GET", "/d?q=1", "", map[string]string{"X-Region": "US"}, "one"},
		{"GET", "/d?q=2", "", map[string]string{"X-Region": "us"}, "two"},
		{"GET", "/d?q=1", "", nil, "two"},
		{"GET", "/e", "one.example.com:443", map[string]string{"X-Any": ""}, "one"},
		{"GET", "/e", "two.example.com", map[string]string{"X-Any": "1"}, "two"},
		{"GET", "/e", "one.example.com", nil, "two"},
		{"GET", "/f", "", nil, "refused Forbidden"},
	} {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		if tc.host != "" {
			req.Host = tc.host
		}
		for k, v := range tc.header {
			req.Header.Set(k, v)
		}
		if got := decided(router, req); got != tc.want {
			t.Errorf("%s %s %s %v: routed to %q, want %q", tc.method, tc.target, tc.host, tc.header, got, tc.want)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/f", nil))
	if body, _ := io.ReadAll(rec.Body); rec.Code != http.StatusForbidden || strings.HasPrefix(string(body), "two") {
		t.Errorf("/f: %d %q, want the router's 403", rec.Code, body)
	}
}

func TestRouterRefusesARuleItCannotHonour(t *testing.T) {
	services := map[string]*url.URL{"one": {Scheme: "http", Host: "one"}}
	for _, config := range []string{
		`{"rewrites": [{"source": "/a", "destination": "/b"}]}`,
		`{"rewrites": [{"source": "/a", "destination": {}}]}`,
		`{"rewrites": [{"source": "/a", "destination": {"service": "one", "status": 404}}]}`,
		`{"rewrites": [{"source": "/a", "destination": {"status": 302}}]}`,
		`{"rewrites": [{"source": "/a", "methods": [""], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "cookie", "key": "c"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "header", "value": "x"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "query", "key": "q", "value": "("}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "host"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "bearer_project"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "bearer_project", "key": "k", "value": "x"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "header", "key": "h", "value": {"eq": "x"}}], "destination": {"service": "one"}}]}`,
		`{"dropRequestHeaders": ["*"], "rewrites": []}`,
		`{"dropRequestHeaders": ["X-*-a"], "rewrites": []}`,
		`{"keepRequestHeaders": ["X-*"], "rewrites": []}`,
	} {
		if _, err := newRouter([]byte(config), services); err == nil {
			t.Errorf("%s: loaded, want an error", config)
		}
	}
}

func TestURLMapRefusesWhatOnlyTheRouterHonours(t *testing.T) {
	backends := map[string]string{"one": "one"}
	for _, config := range []string{
		`{"rewrites": [{"source": "/a", "methods": ["POST"], "destination": {"service": "one"}}, {"source": "/(.*)", "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "query", "key": "q"}], "destination": {"service": "one"}}, {"source": "/(.*)", "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "destination": {"status": 404}}, {"source": "/(.*)", "destination": {"service": "one"}}]}`,
		`{"dropRequestHeaders": ["X-A"], "rewrites": [{"source": "/(.*)", "destination": {"service": "one"}}]}`,
	} {
		if _, err := buildURLMap([]byte(config), backends); err == nil {
			t.Errorf("%s: translated, want an error", config)
		}
	}
}
