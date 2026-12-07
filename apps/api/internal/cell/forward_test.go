package cell

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
	SetPersonOf(func(r *http.Request) (Person, bool, error) {
		return person, r.Header.Get("Authorization") == "Bearer mcp-token", nil
	})
	t.Cleanup(func() { SetPersonOf(nil) })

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
	if Load().IsControlPlane() {
		t.Skip("the test environment configures a control plane")
	}
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	if _, ok := ForwardPersons(next).(*controlPlane); ok {
		t.Fatal("ForwardPersons wrapped off the control plane")
	}
}
