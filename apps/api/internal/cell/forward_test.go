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

// TestControlPlaneForwardsAnInProcessPersonCall: what the MCP endpoint
// sends the API in-process (ForwardPersons) reaches the project's cell on a
// hop that names the person, with their token's scopes as the ceiling; a
// platform call stays on the control plane.
func TestControlPlaneForwardsAnInProcessPersonCall(t *testing.T) {
	var gotPath, gotAuth string
	cellSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(cellSrv.Close)

	dir := &Directory{}
	dir.cache.Store("proj_eu", dirEntry{cell: "eu1", until: time.Now().Add(time.Hour)})
	cfg := Config{Secret: []byte("hop-secret"), Cells: []string{"eu1"}, Base: cellSrv.URL}
	var local int
	cp := &controlPlane{cfg: cfg, dir: dir, next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		local++
		w.WriteHeader(http.StatusTeapot)
	})}
	person := Person{User: "usr_1", Home: "proj_platform", Limited: true, Ceiling: []string{"project.read"}}
	cp.cfg = withPersonOf(cp.cfg, func(r *http.Request) (Person, bool, error) {
		return person, r.Header.Get("Authorization") == "Bearer mcp-token", nil
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_eu/deployments", nil)
	req.Header.Set("Authorization", "Bearer mcp-token")
	rec := httptest.NewRecorder()
	cp.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotPath != "/eu1/api/v1/projects/proj_eu/deployments" {
		t.Fatalf("forward: code %d, cell saw %q", rec.Code, gotPath)
	}
	token, ok := strings.CutPrefix(gotAuth, "Bearer ")
	if !ok {
		t.Fatalf("cell got Authorization %q", gotAuth)
	}
	hop, err := Config{Self: "eu1", Secret: cfg.Secret}.VerifyHop(token)
	if err != nil {
		t.Fatalf("hop: %v", err)
	}
	if hop.Project != "proj_eu" || hop.Person.User != "usr_1" || !hop.Person.Limited || len(hop.Person.Ceiling) != 1 {
		t.Fatalf("hop = %+v", hop)
	}

	// The person's own platform call is the control plane's.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/platform/me", nil)
	req.Header.Set("Authorization", "Bearer mcp-token")
	rec = httptest.NewRecorder()
	cp.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot || local != 1 {
		t.Fatalf("platform call: code %d, local %d", rec.Code, local)
	}
}

// TestForwardPersonsOffTheControlPlaneIsNext: a cell or a server without
// cells serves its in-process calls itself.
func TestForwardPersonsOffTheControlPlaneIsNext(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	if _, ok := New(Config{Self: "eu1"}).ForwardPersons(next).(*controlPlane); ok {
		t.Fatal("ForwardPersons wrapped off the control plane")
	}
}

// TestControlPlaneTakesWhatACellRelaysOnItsPath: a cell relays what its
// placement copy does not name to the control plane's explicit path (/cp);
// the control plane strips it, passes a cell project on to its cell once
// more, and serves the rest (its own projects, the platform) itself.
func TestControlPlaneTakesWhatACellRelaysOnItsPath(t *testing.T) {
	var gotPath, gotRelayed string
	cellSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotRelayed = r.URL.Path, r.Header.Get(relayedHeader)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(cellSrv.Close)
	far := time.Now().Add(time.Hour)
	dir := &Directory{}
	dir.cache.Store("proj_eu", dirEntry{cell: "eu1", until: far})
	dir.cache.Store("proj_platform", dirEntry{cell: "", until: far})
	var localPath string
	cp := &controlPlane{cfg: Config{Secret: []byte("hop-secret"), Cells: []string{"eu1"}, Base: cellSrv.URL}, dir: dir,
		next: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			localPath = r.URL.Path
			w.WriteHeader(http.StatusTeapot)
		})}

	// A cell project the relaying cell's copy did not have yet.
	relayed := Config{Secret: []byte("hop-secret")}.signRelayed(controlPlanePath, time.Now())
	req := httptest.NewRequest(http.MethodGet, "/cp/oauth/proj_eu/jwks", nil)
	req.Header.Set(relayedHeader, relayed)
	rec := httptest.NewRecorder()
	cp.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotPath != "/eu1/oauth/proj_eu/jwks" || gotRelayed == "" {
		t.Fatalf("cell project: code %d, cell saw %q relayed %q", rec.Code, gotPath, gotRelayed)
	}

	// The platform's own login is the control plane's.
	req = httptest.NewRequest(http.MethodGet, "/cp/oauth/proj_platform/jwks", nil)
	req.Header.Set(relayedHeader, relayed)
	rec = httptest.NewRecorder()
	cp.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot || localPath != "/oauth/proj_platform/jwks" {
		t.Fatalf("platform: code %d, served %q", rec.Code, localPath)
	}

	// The prefix stays a local path.
	rec = httptest.NewRecorder()
	cp.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/cp//evil.example/x", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("double slash: code %d", rec.Code)
	}
}

// TestControlPlaneRelaysASecretByItsProject: a secret names its project, not
// its cell; the control plane finds the cell in its directory and relays it
// once, also when a cell whose copy lagged relayed it here.
func TestControlPlaneRelaysASecretByItsProject(t *testing.T) {
	var gotPath, gotAuth string
	cellSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(cellSrv.Close)
	dir := &Directory{}
	dir.cache.Store("proj_eu", dirEntry{cell: "eu1", until: time.Now().Add(time.Hour)})
	cp := &controlPlane{cfg: Config{Secret: []byte("hop-secret"), Cells: []string{"eu1"}, Base: cellSrv.URL}, dir: dir,
		next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })}
	for _, relayed := range []bool{false, true} {
		gotPath = ""
		req := httptest.NewRequest(http.MethodGet, "/cp/api/v1/users/usr_1", nil)
		req.Header.Set("Authorization", "Bearer zsk_proj_eu.a.b.c.d.e")
		if relayed {
			req.Header.Set(relayedHeader, Config{Secret: []byte("hop-secret")}.signRelayed(controlPlanePath, time.Now()))
		}
		rec := httptest.NewRecorder()
		cp.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || gotPath != "/eu1/api/v1/users/usr_1" || gotAuth != "Bearer zsk_proj_eu.a.b.c.d.e" {
			t.Fatalf("relayed=%v: code %d, cell saw %q with %q", relayed, rec.Code, gotPath, gotAuth)
		}
	}
	// A project's own platform resources are its cell's to authenticate.
	gotPath = ""
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj_eu/claim/init", nil)
	req.Header.Set("Authorization", "Bearer zsk_proj_eu.a.b.c.d.e")
	rec := httptest.NewRecorder()
	cp.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotPath != "/eu1/api/v1/projects/proj_eu/claim/init" {
		t.Fatalf("project's platform resource: code %d, cell saw %q", rec.Code, gotPath)
	}
	// A platform call is the control plane's, whatever the secret.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/platform/me", nil)
	req.Header.Set("Authorization", "Bearer zsk_proj_eu.a.b.c.d.e")
	rec = httptest.NewRecorder()
	cp.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("platform: code %d", rec.Code)
	}
}

// TestForwardTellsAnExpiredSessionToSignInAgain: a person's credential that
// is no longer good is 401 (sign in again), not 403.
func TestForwardTellsAnExpiredSessionToSignInAgain(t *testing.T) {
	cp := &controlPlane{cfg: Config{Cells: []string{"eu1"}, Secret: []byte("s")}}
	cp.cfg = withPersonOf(cp.cfg, func(*http.Request) (Person, bool, error) { return Person{}, false, ErrUnauthenticated })
	r := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_eu/users", nil)
	r.AddCookie(&http.Cookie{Name: "s", Value: "expired"})
	rec := httptest.NewRecorder()
	cp.forward(rec, r, "eu1", "proj_eu")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

// TestHopServesOnlyTheRequestItWasSignedFor: the control plane signs the
// request it forwards into the hop; the cell serves that request and
// refuses the hop on any other method, path, query or body.
func TestHopServesOnlyTheRequestItWasSignedFor(t *testing.T) {
	eu1 := Config{Self: "eu1", Secret: []byte("hop-secret")}
	type seen struct {
		method, path, query, body, auth string
	}
	var got seen
	cellSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = seen{r.Method, strings.TrimPrefix(r.URL.Path, "/eu1"), r.URL.RawQuery, string(b), r.Header.Get("Authorization")}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(cellSrv.Close)

	dir := &Directory{}
	dir.cache.Store("proj_eu", dirEntry{cell: "eu1", until: time.Now().Add(time.Hour)})
	cp := &controlPlane{cfg: Config{Secret: eu1.Secret, Cells: []string{"eu1"}, Base: cellSrv.URL}, dir: dir,
		next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })}
	cp.cfg = withPersonOf(cp.cfg, func(*http.Request) (Person, bool, error) {
		return Person{User: "usr_1", Home: "proj_platform"}, true, nil
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj_eu/teams/query?limit=5", strings.NewReader(`{"filter":{}}`))
	req.Header.Set("Authorization", "Bearer person-token")
	rec := httptest.NewRecorder()
	cp.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("forward: code %d", rec.Code)
	}
	bearer := strings.TrimPrefix(got.auth, "Bearer ")
	hop, err := eu1.VerifyHop(bearer)
	if err != nil {
		t.Fatalf("hop: %v", err)
	}

	serve := func(method, target, body string) int {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		rec := httptest.NewRecorder()
		r, ok := admitHop(rec, r, bearer, hop)
		if !ok {
			return rec.Code
		}
		if AdmittedHop(r.Context()) != bearer {
			t.Fatal("an admitted hop is not marked for the API")
		}
		if b, _ := io.ReadAll(r.Body); string(b) != body {
			t.Fatalf("the body did not survive the check: %q", b)
		}
		return http.StatusOK
	}
	if code := serve(got.method, got.path+"?"+got.query, got.body); code != http.StatusOK {
		t.Fatalf("the forwarded request itself: %d", code)
	}
	for name, c := range map[string][3]string{
		"method":  {http.MethodDelete, got.path + "?" + got.query, got.body},
		"path":    {got.method, "/api/v1/projects/proj_eu/users/query?" + got.query, got.body},
		"query":   {got.method, got.path + "?limit=500", got.body},
		"body":    {got.method, got.path + "?" + got.query, `{"filter":{"all":true}}`},
		"project": {got.method, "/api/v1/projects/proj_other/teams/query?" + got.query, got.body},
	} {
		if code := serve(c[0], c[1], c[2]); code != http.StatusForbidden {
			t.Errorf("another %s: code %d, want 403", name, code)
		}
	}
}

// TestAHopBindsThePathAsTheAPIRoutesIt: a hop the control plane signed for
// a path with an escaped slash is not admitted for the path with a slash,
// which the API routes elsewhere; an escaped unreserved character, which the
// API reads as the character, binds as that character.
func TestAHopBindsThePathAsTheAPIRoutesIt(t *testing.T) {
	eu1 := Config{Self: "eu1", Secret: []byte("hop-secret")}
	var gotPath, gotAuth string
	cellSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = strings.TrimPrefix(r.URL.EscapedPath(), "/eu1"), r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(cellSrv.Close)
	dir := &Directory{}
	dir.cache.Store("proj_eu", dirEntry{cell: "eu1", until: time.Now().Add(time.Hour)})
	cp := &controlPlane{cfg: Config{Secret: eu1.Secret, Cells: []string{"eu1"}, Base: cellSrv.URL}, dir: dir,
		next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })}
	cp.cfg = withPersonOf(cp.cfg, func(*http.Request) (Person, bool, error) {
		return Person{User: "usr_1", Home: "proj_platform"}, true, nil
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_eu/variables/a%2Fb", nil)
	req.Header.Set("Authorization", "Bearer person-token")
	rec := httptest.NewRecorder()
	cp.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "/api/v1/projects/proj_eu/variables/a%2Fb", gotPath)
	bearer := strings.TrimPrefix(gotAuth, "Bearer ")
	hop, err := eu1.VerifyHop(bearer)
	require.NoError(t, err)

	for target, want := range map[string]bool{
		"/api/v1/projects/proj_eu/variables/a%2Fb":   true,
		"/api/v1/projects/proj_eu/variables/%61%2Fb": true,
		"/api/v1/projects/proj_eu/variables/a/b":     false,
	} {
		_, ok := admitHop(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil), bearer, hop)
		assert.Equal(t, want, ok, target)
	}
}

// TestHopInSendsThePersonsPatchOnAHop: a person's project update on the
// control plane reaches the project's cell as a hop bound to that one PATCH,
// so the cell's admitHop takes it and nothing else.
func TestHopInSendsThePersonsPatchOnAHop(t *testing.T) {
	var gotPath, gotAuth, gotBody string
	cellSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotPath, gotAuth, gotBody = r.URL.Path, r.Header.Get("Authorization"), string(b)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"proj_eu"}`))
	}))
	t.Cleanup(cellSrv.Close)
	cfg := Config{Secret: []byte("hop-secret"), Cells: []string{"eu1"}, Base: cellSrv.URL}
	person := Person{User: "usr_1", Home: "proj_platform"}

	status, body, err := (&Runtime{cfg: cfg}).HopIn(t.Context(), "eu1", "proj_eu", person, http.MethodPatch, map[string]string{"name": "Renamed"})
	if err != nil || status != http.StatusOK || string(body) != `{"id":"proj_eu"}` {
		t.Fatalf("HopIn = %d %q %v", status, body, err)
	}
	if gotPath != "/eu1/api/v1/projects/proj_eu" || gotBody != `{"name":"Renamed"}` {
		t.Fatalf("cell saw %q %q", gotPath, gotBody)
	}
	token, _ := strings.CutPrefix(gotAuth, "Bearer ")
	hop, err := Config{Self: "eu1", Secret: cfg.Secret}.VerifyHop(token)
	if err != nil {
		t.Fatalf("hop: %v", err)
	}
	if hop.Project != "proj_eu" || hop.Person.User != "usr_1" ||
		hop.Request != RequestBinding(http.MethodPatch, "/api/v1/projects/proj_eu", "", []byte(gotBody)) {
		t.Fatalf("hop = %+v", hop)
	}
}
