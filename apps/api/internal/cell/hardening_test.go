package cell

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAHopServesOnlyAProjectsOwnPaths: the control plane signs hops for a
// project's own paths, so a hop on a path that names no project (the
// platform's, a search) is refused, even with a binding that holds.
func TestAHopServesOnlyAProjectsOwnPaths(t *testing.T) {
	eu1 := Config{Self: "eu1", Secret: []byte("hop-secret")}
	person := Person{User: "usr_1", Home: "proj_platform"}
	for _, path := range []string{"/api/v1/platform/me", "/api/v1/platform/search", "/api/v1/projects", "/oauth/proj_eu/token"} {
		bearer, err := eu1.SignHop("proj_eu", "eu1", person, RequestBinding(http.MethodGet, path, "", nil))
		require.NoError(t, err)
		hop, err := eu1.VerifyHop(bearer)
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		_, ok := admitHop(rec, httptest.NewRequest(http.MethodGet, path, nil), bearer, hop)
		assert.False(t, ok, path)
		assert.Equal(t, http.StatusForbidden, rec.Code, path)
	}

	// The project's own resource and those below it are served.
	for _, path := range []string{"/api/v1/projects/proj_eu", "/api/v1/projects/proj_eu/users"} {
		bearer, err := eu1.SignHop("proj_eu", "eu1", person, RequestBinding(http.MethodGet, path, "", nil))
		require.NoError(t, err)
		hop, err := eu1.VerifyHop(bearer)
		require.NoError(t, err)
		_, ok := admitHop(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil), bearer, hop)
		assert.True(t, ok, path)
	}
}

// TestForwardTakesAnEdgesCookieForNoCredential: a request whose only cookie
// is a hosting provider's carries no credential, so the control plane answers
// it as its own (401), and is not told "only a person's request is
// forwarded".
func TestForwardTakesAnEdgesCookieForNoCredential(t *testing.T) {
	local := 0
	cp := &controlPlane{cfg: Config{Cells: []string{"eu1"}, Secret: []byte("s")},
		next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			local++
			w.WriteHeader(http.StatusUnauthorized)
		})}
	cp.cfg = withPersonOf(cp.cfg, func(*http.Request) (Person, bool, error) { return Person{}, false, nil })

	r := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_eu/users", nil)
	r.AddCookie(&http.Cookie{Name: "_vercel_jwt", Value: "edge"})
	rec := httptest.NewRecorder()
	cp.forward(rec, r, "eu1", "proj_eu")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, 1, local)

	// A session cookie that names no person is still refused here.
	r = httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_eu/users", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-zitadel_session", Value: "s"})
	rec = httptest.NewRecorder()
	cp.forward(rec, r, "eu1", "proj_eu")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, 1, local)
}

// TestAnInProcessCallGoesOnAHopNotAsItCame: the MCP endpoint's bearer is a
// token only this server takes, so a tool call on a path a browser calls as
// it is (a project's users/me) reaches the cell on a hop naming the person,
// never with the token itself. Over the network the same path is relayed as
// it came.
func TestAnInProcessCallGoesOnAHopNotAsItCame(t *testing.T) {
	var gotAuth string
	cellSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(cellSrv.Close)
	dir := &Directory{}
	dir.cache.Store("proj_eu", dirEntry{cell: "eu1", until: time.Now().Add(time.Hour)})
	cfg := withPersonOf(Config{Secret: []byte("hop-secret"), Cells: []string{"eu1"}, Base: cellSrv.URL},
		func(*http.Request) (Person, bool, error) {
			return Person{User: "usr_1", Home: "proj_platform"}, true, nil
		})
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })

	call := func(h http.Handler) {
		gotAuth = ""
		r := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_eu/users/me", nil)
		r.Header.Set("Authorization", "Bearer mcp-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		require.Equal(t, http.StatusOK, rec.Code)
	}

	call(&controlPlane{cfg: cfg, dir: dir, next: next, inProcess: true})
	assert.True(t, strings.HasPrefix(gotAuth, "Bearer "+HopPrefix), "in-process: %q", gotAuth)

	call(&controlPlane{cfg: cfg, dir: dir, next: next})
	assert.Equal(t, "Bearer mcp-token", gotAuth, "over the network")
}

// TestACellSendsTheMCPEndpointToTheControlPlane: the MCP endpoint's tool
// calls run in-process, behind no routing, so a cell sends a person's (or an
// anonymous) MCP request to the control plane. A project secret's stays: its
// project is the cell's.
func TestACellSendsTheMCPEndpointToTheControlPlane(t *testing.T) {
	var leadPath string
	lead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leadPath = r.URL.Path
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(lead.Close)
	called := false
	h := wrap(regionalCell(lead.URL), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	for _, path := range []string{"/api/v1/mcp", "/api/v1/mcp/x/all", "/us1/api/v1/mcp"} {
		called, leadPath = false, ""
		r := httptest.NewRequest(http.MethodPost, "https://app.example"+path, strings.NewReader(`{}`))
		r.Header.Set("Authorization", "Bearer person-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		assert.False(t, called, path)
		assert.Equal(t, http.StatusTeapot, rec.Code, path)
		assert.True(t, strings.HasSuffix(leadPath, "/cp"+strings.TrimPrefix(path, "/us1")), "%s reached %q", path, leadPath)
	}

	called = false
	r := httptest.NewRequest(http.MethodPost, "https://app.example/api/v1/mcp", strings.NewReader(`{}`))
	r.Header.Set("Authorization", "Bearer zsk_proj_1.a.b.c.d.e")
	h.ServeHTTP(httptest.NewRecorder(), r)
	assert.True(t, called, "a project secret's MCP call stays on its cell")

	assert.False(t, isMCPPath("/api/v1/mcpx"))
	assert.False(t, isMCPPath("/api/v1/projects/proj_1/mcp"))
}
