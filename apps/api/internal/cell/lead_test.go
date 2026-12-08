package cell

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTheLeadsFunctionRunsTheControlPlane: with a lead, the control plane is
// the lead's cell path for every other cell, and the loopback control plane
// beside the lead's own cell.
func TestTheLeadsFunctionRunsTheControlPlane(t *testing.T) {
	other := Config{Self: "us1", Lead: "eu1", Base: "https://edge.example"}
	assert.Equal(t, "https://edge.example/eu1/cp", other.CellBase(ControlPlanePath))
	assert.Equal(t, "https://edge.example/eu1/cp", other.ControlPlaneBase())
	assert.Equal(t, "https://edge.example/us1", other.CellBase("us1"), "cells keep their own paths")

	lead := withLocal(Config{Self: "eu1", Lead: "eu1", Base: "https://edge.example"}, http.NotFoundHandler())
	assert.Equal(t, "https://edge.example/eu1/cp", lead.CellBase(ControlPlanePath))
	assert.Equal(t, "https://edge.example/eu1/cp", lead.ControlPlaneBase())

	// A direct base still wins, and without a lead nothing changes.
	direct := Config{Self: "us1", Lead: "eu1", Base: "https://edge.example", Bases: map[string]string{ControlPlanePath: "https://cp.run.app"}}
	assert.Equal(t, "https://cp.run.app", direct.CellBase(ControlPlanePath))
	assert.Equal(t, "https://edge.example/cp", Config{Self: "us1", Base: "https://edge.example"}.CellBase(ControlPlanePath))
}

// TestTheLeadsCellHandsTheControlPlaneItsPath: a request on the control
// plane's path reaches the control plane beside the lead's cell unchanged,
// under the deployment's host, and never the cell's own handler.
func TestTheLeadsCellHandsTheControlPlaneItsPath(t *testing.T) {
	var got *http.Request
	var body string
	cp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("X-From", "cp")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "answer")
	})
	called := false
	h := wrap(withLocal(Config{Self: "eu1", Lead: "eu1", Base: "https://edge.example", Secret: []byte("hop-secret")}, cp),
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	for _, path := range []string{"/cp/api/v1/users/me?x=1", "/eu1/cp/api/v1/users/me?x=1"} {
		got, body = nil, ""
		r := httptest.NewRequest(http.MethodPost, "https://app.example"+path, strings.NewReader("payload"))
		r.Header.Set(RelayedHeader, "signed")
		r.Header.Set("Cookie", "zitadel_session=s")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		require.NotNil(t, got, path)
		assert.Equal(t, http.StatusCreated, w.Code, path)
		assert.Equal(t, "cp", w.Header().Get("X-From"), path)
		assert.Equal(t, "answer", w.Body.String(), path)
		assert.Equal(t, "/cp/api/v1/users/me", got.URL.Path, path)
		assert.Equal(t, "x=1", got.URL.RawQuery, path)
		assert.Equal(t, "app.example", got.Host, path)
		assert.Equal(t, "signed", got.Header.Get(RelayedHeader), path)
		assert.Equal(t, "zitadel_session=s", got.Header.Get("Cookie"), path)
		assert.Equal(t, "payload", body, path)
	}
	assert.False(t, called)
}

// TestAnotherCellSendsTheControlPlanesPathToTheLead: a cell beside no control
// plane passes the control plane's path on to the lead's cell, and refuses
// it when it was asked for it by its own cell path (no loop between cells).
func TestAnotherCellSendsTheControlPlanesPathToTheLead(t *testing.T) {
	var got *http.Request
	lead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusNoContent)
	}))
	defer lead.Close()
	called := false
	h := wrap(Config{Self: "us1", Lead: "eu1", Base: "https://edge.example", Bases: map[string]string{"eu1": lead.URL + "/eu1"}, Bypass: "bypass", Secret: []byte("hop-secret")},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/cp/api/v1/sessions/me", nil))
	require.NotNil(t, got)
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Equal(t, "/eu1/cp/api/v1/sessions/me", got.URL.Path)
	assert.Equal(t, "bypass", got.Header.Get(bypassHeader))

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/us1/cp/api/v1/sessions/me", nil))
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.False(t, called)
}

// regionalCell is us1 of a deployment whose control plane runs in eu1's
// function, reached at lead.
func regionalCell(lead string) Config {
	return Config{Self: "us1", Lead: "eu1", Base: "https://edge.example", Bases: map[string]string{"eu1": lead + "/eu1"}, Bypass: "bypass", Secret: []byte("hop-secret")}
}

// TestACellSendsWhatWasTheServersToTheLead: what the edge sent the control
// plane's own function before (a project create, a platform call with a
// project secret) goes to the control plane at the lead, with every header,
// the caller's host signed, and its redirects left to the caller.
func TestACellSendsWhatWasTheServersToTheLead(t *testing.T) {
	var got *http.Request
	lead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Header().Set("Location", "https://idp.example/authorize")
		w.Header().Set("Set-Cookie", "flow=1")
		w.WriteHeader(http.StatusFound)
	}))
	defer lead.Close()
	cfg := regionalCell(lead.URL)
	called := false
	h := wrap(cfg, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	for _, tc := range []struct{ name, method, path, auth string }{
		{"project create", http.MethodPost, "/api/v1/platform/projects", ""},
		{"platform project create", http.MethodPost, "/api/v1/platform/projects", ""},
		{"platform call with a project secret", http.MethodGet, "/api/v1/platform/users/me", "Bearer zsk_proj_1.a.b.c.d.e"},
	} {
		got = nil
		r := httptest.NewRequest(tc.method, "https://app.example"+tc.path, strings.NewReader("{}"))
		r.Header.Set("Idempotency-Key", "k1")
		r.Header.Set("Mcp-Session-Id", "m1")
		if tc.auth != "" {
			r.Header.Set("Authorization", tc.auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		require.NotNil(t, got, tc.name)
		assert.Equal(t, "/eu1/cp"+tc.path, got.URL.Path, tc.name)
		assert.Equal(t, "k1", got.Header.Get("Idempotency-Key"), tc.name)
		assert.Equal(t, "m1", got.Header.Get("Mcp-Session-Id"), tc.name)
		host, ok := cfg.trustedHost(got, ControlPlanePath, time.Now())
		assert.True(t, ok, tc.name)
		assert.Equal(t, "app.example", host, tc.name)
		assert.Equal(t, http.StatusFound, w.Code, "%s: the redirect is the caller's to follow", tc.name)
		assert.Equal(t, "https://idp.example/authorize", w.Header().Get("Location"), tc.name)
		assert.Equal(t, "flow=1", w.Header().Get("Set-Cookie"), tc.name)
	}
	assert.False(t, called)

	// The control plane's own path, passed on: the redirect stays too, and
	// the caller's address goes signed for the control plane.
	got = nil
	r := httptest.NewRequest(http.MethodGet, "https://app.example/cp/oauth/authorize", nil)
	r.Header.Set("X-Forwarded-For", "203.0.113.7")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	require.NotNil(t, got)
	assert.Equal(t, http.StatusFound, w.Code)
	trusted := cfg.trustClientIP(got, ControlPlanePath, time.Now())
	assert.Equal(t, "203.0.113.7", trusted.Header.Get("X-Forwarded-For"))
}

// TestACellKeepsASecretForItsProjectsPlatformResources: a project secret on
// the project's own platform resources (its settings, its claim) is the
// secret's cell's to authenticate, not the control plane's.
func TestACellKeepsASecretForItsProjectsPlatformResources(t *testing.T) {
	lead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer lead.Close()
	cfg := regionalCell(lead.URL)
	called := false
	h := wrap(cfg, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	for _, path := range []string{"/api/v1/platform/projects/proj_1", "/api/v1/platform/projects/proj_1/claim/init"} {
		called = false
		r := httptest.NewRequest(http.MethodGet, "https://app.example"+path, nil)
		r.Header.Set("Authorization", "Bearer zsk_proj_1.a.b.c.d.e")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		assert.True(t, called, path)
		assert.Equal(t, http.StatusOK, w.Code, path)
	}
}

// TestTheLeadsCellGivesTheControlPlaneTheCallersHost: a request another cell
// passed on through the edge has the lead's host; the control plane beside
// the lead gets the caller's back, when its signature holds.
func TestTheLeadsCellGivesTheControlPlaneTheCallersHost(t *testing.T) {
	var got *http.Request
	cp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusNoContent)
	})
	cfg := withLocal(Config{Self: "eu1", Lead: "eu1", Base: "https://edge.example", Secret: []byte("hop-secret")}, cp)
	h := wrap(cfg, http.NotFoundHandler())

	r := httptest.NewRequest(http.MethodGet, "https://lead.example/eu1/cp/api/v1/users/me", nil)
	r.Header.Set(HostHeader, cfg.signHost(ControlPlanePath, "app.example", time.Now()))
	h.ServeHTTP(httptest.NewRecorder(), r)
	require.NotNil(t, got)
	assert.Equal(t, "app.example", got.Host)
	assert.Equal(t, "app.example", got.Header.Get("X-Forwarded-Host"))
	assert.Empty(t, got.Header.Get(HostHeader))

	got = nil
	r = httptest.NewRequest(http.MethodGet, "https://lead.example/eu1/cp/api/v1/users/me", nil)
	r.Header.Set(HostHeader, "evil.example 1 forged")
	h.ServeHTTP(httptest.NewRecorder(), r)
	require.NotNil(t, got)
	assert.Equal(t, "lead.example", got.Host, "a forged host is not believed")
}

// TestAControlPlaneTripThroughTheEdgeHappensOnce: a request that already went
// through the edge toward the control plane and reached a function that would
// send it on again stops there (a lead that names no function running it).
func TestAControlPlaneTripThroughTheEdgeHappensOnce(t *testing.T) {
	calls := 0
	lead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer lead.Close()
	h := wrap(regionalCell(lead.URL), http.NotFoundHandler())
	for _, path := range []string{"/cp/api/v1/projects/proj_platform/users/me", "/api/v1/platform/projects"} {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
		r.Header.Set(platformForwardedHeader, "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		assert.Equal(t, http.StatusLoopDetected, w.Code, path)
	}
	assert.Zero(t, calls)
}

// TestTheControlPlaneAloneTakesTheLeadsPath: a deployment without cells runs
// the control plane alone in the lead's function; another region's function
// sends it everything on the lead's path, which it strips, believing the
// caller's host and address the sender signed.
func TestTheControlPlaneAloneTakesTheLeadsPath(t *testing.T) {
	var got *http.Request
	alone := Config{Lead: "eu1", Secret: []byte("hop-secret")}
	h := wrap(alone, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusNoContent)
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()

	// The other region's function, forwarding as the launcher makes it.
	us := Config{Lead: "eu1", Base: srv.URL, Secret: []byte("hop-secret")}
	fwd := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		passOn(w, r, us, us.CellBase(ControlPlanePath), true)
	})
	r := httptest.NewRequest(http.MethodGet, "https://app.example/api/v1/projects?x=1", nil)
	r.Header.Set("X-Forwarded-For", "198.51.100.4")
	w := httptest.NewRecorder()
	fwd.ServeHTTP(w, r)
	require.NotNil(t, got)
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Equal(t, "/api/v1/projects", got.URL.Path)
	assert.Equal(t, "x=1", got.URL.RawQuery)
	assert.Equal(t, "app.example", got.Host)
	assert.Equal(t, "198.51.100.4", got.Header.Get("X-Forwarded-For"))

	// The edge's own requests reach it as they came.
	got = nil
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "https://app.example/api/v1/users/me", nil))
	require.NotNil(t, got)
	assert.Equal(t, "/api/v1/users/me", got.URL.Path)
	assert.Equal(t, "app.example", got.Host)
}

// TestACellRunsItsOwnCronJobs: the cron path under a cell's prefix runs
// that cell's jobs; the bare path is the control plane's.
func TestACellRunsItsOwnCronJobs(t *testing.T) {
	var atLead string
	lead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atLead = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer lead.Close()
	var local string
	h := wrap(regionalCell(lead.URL), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))

	r := httptest.NewRequest(http.MethodGet, "/us1/cron/jobs", nil)
	r.Header.Set("Authorization", "Bearer cron-secret")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "/cron/jobs", local)
	assert.Empty(t, atLead)

	local = ""
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/cron/jobs", nil))
	assert.Empty(t, local)
	assert.Equal(t, "/eu1/cp/cron/jobs", atLead)
}
