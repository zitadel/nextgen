package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// committedCellsRouter runs deploy/cells/urlmap.json, the file Compose
// mounts, against stand-ins for the platform and us1, which answer with
// their name and the request.
func committedCellsRouter(t *testing.T, platform, us1 *url.URL) *CellsRouter {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(cellsDir(), "urlmap.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := readCellsURLMap(data)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newCellsRouter(m, map[string]*url.URL{"platform": platform, "us1": us1})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCellsRouterForwardsAndRefuses(t *testing.T) {
	router := committedCellsRouter(t, backend(t, "platform"), backend(t, "us1"))
	for _, tc := range []struct {
		method, target string
		header         map[string]string
		want           string
	}{
		{"POST", "https://id.example.com/api/v1/projects?residency=us1", nil, "us1 /api/v1/projects?residency=us1 id.example.com https"},
		{"GET", "http://localhost/api/v1/projects/proj_us1_01J/users", nil, "us1 /api/v1/projects/proj_us1_01J/users localhost http"},
		{"GET", "http://localhost/api/v1/projects/proj_us1_01J/members", nil, "platform /api/v1/projects/proj_us1_01J/members localhost http"},
		{"GET", "http://localhost/api/v1/projects/proj_us1_01J/members", map[string]string{"Authorization": "Bearer " + secret("proj_us1_01J")}, "us1 /api/v1/projects/proj_us1_01J/members localhost http"},
		// A create naming no residency: the cell of the client's region,
		// else the platform's own.
		{"POST", "http://localhost/api/v1/projects", map[string]string{"X-Client-Region": "us"}, "us1 /api/v1/projects localhost http"},
		{"POST", "http://localhost/api/v1/projects", map[string]string{"X-Client-Region": "US"}, "us1 /api/v1/projects localhost http"},
		{"POST", "http://localhost/api/v1/projects", map[string]string{"X-Client-Region": "de"}, "platform /api/v1/projects localhost http"},
		{"POST", "http://localhost/api/v1/projects", nil, "platform /api/v1/projects localhost http"},
		{"POST", "http://localhost/api/v1/projects?residency=eu1", map[string]string{"X-Client-Region": "us"}, "platform /api/v1/projects?residency=eu1 localhost http"},
		{"GET", "http://localhost/", nil, "platform / localhost http"},
	} {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		for k, v := range tc.header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if got := rec.Body.String(); got != tc.want {
			t.Errorf("%s %s %v: got %q, want %q", tc.method, tc.target, tc.header, got, tc.want)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/_cp/v1/cells/join", strings.NewReader(`{}`)))
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "platform") {
		t.Errorf("/_cp: %d %q, want the router's own 404", rec.Code, rec.Body.String())
	}
}

func TestCellsRouterRemovesTheHeadersServersTrust(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	router := committedCellsRouter(t, u, u)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj_us1_01J/users", nil)
	for _, h := range []string{"X-Zitadel-Cell-Assertion", "x-zitadel-cell-vouch", "X-Zitadel-Invoked-By", "X-Zitadel-CSRF", "X-Zitadel-Login-Path", "X-Client-Region", "Authorization"} {
		req.Header.Add(h, "client")
	}
	req.Header.Add("X-Zitadel-Cell-Assertion", "again")
	router.ServeHTTP(httptest.NewRecorder(), req)
	for _, h := range []string{"X-Zitadel-Cell-Assertion", "X-Zitadel-Cell-Vouch", "X-Zitadel-Invoked-By"} {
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

func TestCellsRouterRefusesToStartWithoutEveryCellsService(t *testing.T) {
	m := cellsURLMap(t, withAP1(t))
	services := map[string]*url.URL{"platform": {Scheme: "http", Host: "platform"}, "us1": {Scheme: "http", Host: "us1"}}
	if _, err := newCellsRouter(m, services); err == nil || !strings.Contains(err.Error(), "ap1") {
		t.Errorf("started without ap1's service: %v", err)
	}
	services["ap1"] = &url.URL{Scheme: "http", Host: "ap1"}
	if _, err := newCellsRouter(m, services); err != nil {
		t.Errorf("with every service: %v", err)
	}
}

func TestLoadAnyPrefersTheURLMap(t *testing.T) {
	services := "platform=http://platform:8080,us1=http://us1:8080"
	r, names, err := loadAny(filepath.Join(cellsDir(), "urlmap.json"), "/nonexistent/vercel.json", services)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.(*CellsRouter); !ok || strings.Join(names, ",") != "platform,us1" {
		t.Errorf("loaded %T with %v, want the cells router with platform and us1", r, names)
	}
	if _, _, err := loadAny(filepath.Join(cellsDir(), "cells.json"), "", services); err == nil {
		t.Error("read cells.json as a URL map")
	}
}
