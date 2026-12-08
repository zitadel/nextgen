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

// directCell is the us1 cell of a deployment whose cells are all reached
// under one origin (edge), with eu1 leading and proj_eu placed there.
func directCell(edge string) Config {
	p := newPlatform(Config{Self: "us1"})
	until := time.Now().Add(time.Hour)
	p.pl["proj_eu"] = placementEntry{pl: Placement{ProjectID: "proj_eu", Cell: "eu1"}, found: true, until: until}
	p.pl["proj_us"] = placementEntry{pl: Placement{ProjectID: "proj_us", Cell: "us1"}, found: true, until: until}
	p.pl["proj_gone"] = placementEntry{found: false, until: until}
	return Config{Self: "us1", Lead: "eu1", Base: edge, Bypass: "bypass", Secret: []byte("hop-secret"), s: &shared{platform: p}}
}

// TestARelayedAnswerNamesTheCellThatAnswersDirectly: an answer a cell
// fetched from another one names the cell whose prefix reaches it without
// the detour: the project's cell for its data, the lead for what the
// control plane serves. An answer the cell gave itself names none.
func TestARelayedAnswerNamesTheCellThatAnswersDirectly(t *testing.T) {
	var got string
	edge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer edge.Close()
	called := false
	h := wrap(directCell(edge.URL), http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	for _, tc := range []struct{ name, method, path, at, direct string }{
		{"another cell's project", http.MethodGet, "/api/v1/projects/proj_eu/users", "/eu1/api/v1/projects/proj_eu/users", "eu1"},
		{"the platform's surface", http.MethodGet, "/api/v1/platform/users/me", "/eu1/cp/api/v1/platform/users/me", "eu1"},
		{"a project's access, which the control plane serves", http.MethodGet, "/api/v1/projects/proj_us/members", "/eu1/cp/api/v1/projects/proj_us/members", "eu1"},
		{"a project create", http.MethodPost, "/api/v1/projects", "/eu1/cp/api/v1/projects", "eu1"},
		{"this cell's own project", http.MethodGet, "/api/v1/projects/proj_us/users", "", ""},
	} {
		got, called = "", false
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, "https://app.example"+tc.path, strings.NewReader("{}")))
		assert.Equal(t, tc.at, got, tc.name)
		assert.Equal(t, tc.direct, w.Header().Get(DirectHeader), tc.name)
		assert.Equal(t, tc.at == "", called, tc.name)
	}
}

// TestNoDirectCellWhereAPrefixWouldNotReachIt: a cell with a base of its own
// is on another origin, and the control plane in this process is already as
// direct as it gets.
func TestNoDirectCellWhereAPrefixWouldNotReachIt(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer other.Close()

	cfg := directCell("https://edge.example")
	cfg.Bases = map[string]string{"eu1": other.URL + "/eu1"}
	h := wrap(cfg, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for _, path := range []string{"/api/v1/projects/proj_eu/users", "/api/v1/platform/users/me"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://app.example"+path, nil))
		require.Equal(t, http.StatusOK, w.Code, path)
		assert.Empty(t, w.Header().Get(DirectHeader), path)
	}

	lead := directCell("https://edge.example")
	lead.Self = "eu1"
	lead.s.local = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h = wrap(lead, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://app.example/api/v1/platform/users/me", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, w.Header().Get(DirectHeader))
}

// TestACellNamedForTheControlPlanesCallsPassesThemOn: a client that puts a
// cell's prefix in front of an API call (the direct cell it learnt) gets the
// answer it would get without: what the control plane serves goes there,
// a project another cell holds goes to that cell, and a create is still the
// control plane's to place. What is not an API call stays this cell's own.
func TestACellNamedForTheControlPlanesCallsPassesThemOn(t *testing.T) {
	var got string
	edge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer edge.Close()
	var local string
	h := wrap(directCell(edge.URL), http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { local = r.URL.Path }))

	for _, tc := range []struct{ name, method, path, at, local string }{
		{"the platform's surface", http.MethodGet, "/us1/api/v1/platform/users/me", "/eu1/cp/api/v1/platform/users/me", ""},
		{"a project's access", http.MethodGet, "/us1/api/v1/projects/proj_us/members", "/eu1/cp/api/v1/projects/proj_us/members", ""},
		{"a project no cell holds", http.MethodGet, "/us1/api/v1/projects/proj_gone/users", "/eu1/cp/api/v1/projects/proj_gone/users", ""},
		{"a project create", http.MethodPost, "/us1/api/v1/projects", "/eu1/cp/api/v1/projects", ""},
		{"another cell's project", http.MethodGet, "/us1/api/v1/projects/proj_eu/users", "/eu1/api/v1/projects/proj_eu/users", ""},
		{"this cell's project", http.MethodGet, "/us1/api/v1/projects/proj_us/users", "", "/api/v1/projects/proj_us/users"},
		{"this cell's probe", http.MethodGet, "/us1/readyz", "", "/readyz"},
	} {
		got, local = "", ""
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, "https://app.example"+tc.path, strings.NewReader("{}")))
		assert.Equal(t, tc.at, got, tc.name)
		assert.Equal(t, tc.local, local, tc.name)
	}
}

// TestTheLeadsPrefixReachesTheControlPlaneBesideIt: what a client sends
// under the lead's prefix for the control plane is handed to it in this
// process, as it is without the prefix.
func TestTheLeadsPrefixReachesTheControlPlaneBesideIt(t *testing.T) {
	lead := directCell("https://edge.example")
	lead.Self = "eu1"
	var got []string
	lead.s.local = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusOK)
	})
	served := false
	h := wrap(lead, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served = true }))

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/eu1/api/v1/platform/users/me"},
		{http.MethodGet, "/eu1/api/v1/projects/proj_us/members"},
		{http.MethodPost, "/eu1/api/v1/projects"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, "https://app.example"+tc.path, strings.NewReader("{}")))
		require.Equal(t, http.StatusOK, w.Code, tc.path)
	}
	assert.Equal(t, []string{
		"GET /cp/api/v1/platform/users/me",
		"GET /cp/api/v1/projects/proj_us/members",
		"POST /cp/api/v1/projects",
	}, got)
	assert.False(t, served, "the cell itself answers none of them")
}
