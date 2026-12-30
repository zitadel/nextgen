package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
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

var update = flag.Bool("update", false, "rewrite deploy/cells/urlmap.json")

// cellsDir is deploy/cells.
func cellsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "deploy", "cells")
}

// committedCells is deploy/cells/cells.json: the platform with its
// built-in cell eu1, and the remote cell us1.
func committedCells(t *testing.T) *CellsConfig {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(cellsDir(), "cells.json"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := parseCellsConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// withAP1 is the committed list with a second remote cell, ap1, which no
// one wrote a rule for.
func withAP1(t *testing.T) *CellsConfig {
	t.Helper()
	c := committedCells(t)
	c.Cells = append(c.Cells, CellConfig{ID: "ap1", Jurisdiction: "sg", Region: "asia-southeast1"})
	return c
}

func cellsURLMap(t *testing.T, c *CellsConfig) *CellsURLMap {
	t.Helper()
	m := buildCellsURLMap(c)
	if err := m.check(); err != nil {
		t.Fatal(err)
	}
	return m
}

// sealed is a bearer shaped as a sealed token of project: a compact JWE
// whose protected header names it. Nothing else of it is read to route.
func sealed(project string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"dir","enc":"A256GCM","kid":"enc_key_1","zitadel_project":"` + project + `"}`))
	return header + "..iv.ciphertext.tag"
}

// secret is project's secret as the server mints it: with its cell in a
// clear-text prefix when its id names one (domain.Token.JWE).
func secret(project string) string {
	if cell, ok := domain.ProjectCell(project); ok && cell != domain.DefaultCellID {
		return domain.CellSecretPrefix + cell + "_" + sealed(project)
	}
	return sealed(project)
}

// mapDecides is where the URL map sends req: a backend, or
// "refused <status>".
func mapDecides(m *CellsURLMap, req *http.Request) string {
	_, backend, status := m.decide(req)
	if status != 0 {
		return "refused " + http.StatusText(status)
	}
	return backend
}

func TestCellsURLMapMatchesTheCommittedFile(t *testing.T) {
	got, err := marshalCellsURLMap(cellsURLMap(t, committedCells(t)))
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join(cellsDir(), "urlmap.json")
	if *update {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s is out of date with cells.json: run go test ./cmd/cloud-router -run TestCellsURLMapMatchesTheCommittedFile -update", golden)
	}
	if _, err := readCellsURLMap(want); err != nil {
		t.Fatalf("the committed URL map does not read back: %v", err)
	}
}

// The Vercel trial has a cell list of its own, and rewrites made from its map.
func TestVercelTrialURLMapMatchesItsCells(t *testing.T) {
	dir := filepath.Join(cellsDir(), "..", "cloud", "cells-vercel")
	data, err := os.ReadFile(filepath.Join(dir, "cells.json"))
	if err != nil {
		t.Fatal(err)
	}
	cells, err := parseCellsConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := marshalCellsURLMap(cellsURLMap(t, cells))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(dir, "urlmap.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s is out of date with its cells.json: run go run ./cmd/cloud-router cells-urlmap ../../deploy/cloud/cells-vercel/cells.json > ../../deploy/cloud/cells-vercel/urlmap.json", dir)
	}
}

func TestCellsURLMapSendsEachPathWhereTheRulesSay(t *testing.T) {
	m := cellsURLMap(t, withAP1(t))
	const us, eu, ap, xx = "proj_us1_01JABC", "proj_eu1_01JABC", "proj_ap1_01JABC", "proj_xx1_01JABC"
	bearer := func(token string) map[string]string { return map[string]string{"Authorization": "Bearer " + token} }
	for _, tc := range []struct {
		method, target string
		header         map[string]string
		want           string
	}{
		// 1. The platform's paths, a remote project's access included.
		{"GET", "/api/v1/platform/residencies", nil, "platform"},
		{"POST", "/api/v1/platform/search", nil, "platform"},
		{"POST", "/api/v1/platform/search?project_id=" + eu, nil, "platform"},
		{"PATCH", "/api/v1/platform/teams/team_1", nil, "platform"},
		{"GET", "/api/v1/platform/users/me/projects", nil, "platform"},
		{"POST", "/api/v1/platform/sessions", nil, "platform"},
		{"GET", "/platform/users/me", nil, "platform"},
		{"POST", "/api/v1/mcp", nil, "platform"},
		{"POST", "/api/v1/mcp/x/all/readonly", nil, "platform"},
		{"POST", "/api/v1/projects/query", nil, "platform"},
		{"POST", "/projects/query", nil, "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", nil, "platform"},
		{"POST", "/api/v1/projects/" + us + "/role_assignments/query", nil, "platform"},
		{"DELETE", "/api/v1/projects/" + ap + "/invitations/inv_1", nil, "platform"},
		{"GET", "/projects/" + us + "/members", nil, "platform"},
		{"GET", "/console/", nil, "platform"},
		{"GET", "/console/runtime.json", nil, "platform"},
		{"GET", "/oauth/authorize", nil, "platform"},
		{"GET", "/.well-known/oauth-authorization-server/oauth", nil, "platform"},
		{"GET", "/.well-known/oauth-protected-resource/api/v1/mcp", nil, "platform"},
		// The cells' calls are not public: a cell reaches the platform
		// directly.
		{"POST", "/_cp/v1/cells/join", nil, "refused Not Found"},
		{"POST", "/_cp/v1/authorize", nil, "refused Not Found"},
		{"GET", "/_cp", nil, "refused Not Found"},
		{"PUT", "/_cell/v1/projects/" + us, nil, "refused Not Found"},
		{"GET", "/_cpx", nil, "platform"},
		// 2. A remote project's paths go to its cell.
		{"GET", "/api/v1/projects/" + us, nil, "us1"},
		{"POST", "/api/v1/projects/" + us + "/search", nil, "us1"},
		{"POST", "/projects/" + ap + "/search", nil, "ap1"},
		{"GET", "/api/v1/projects/" + us + "/users?page_size=1", nil, "us1"},
		{"POST", "/api/v1/projects/" + us + "/claim/complete", nil, "us1"},
		{"POST", "/api/v1/projects/" + us + "/mcp", nil, "us1"},
		{"GET", "/api/v1/projects/" + us + "/membersx", nil, "us1"},
		{"GET", "/projects/" + ap + "/applications", nil, "ap1"},
		{"GET", "/oauth/" + us + "/authorize", nil, "us1"},
		{"POST", "/oauth/" + ap + "/token", nil, "ap1"},
		{"GET", "/oauth/" + us + "/.well-known/openid-configuration", nil, "us1"},
		{"GET", "/.well-known/oauth-authorization-server/oauth/" + us, nil, "us1"},
		{"GET", "/.well-known/openid-configuration/oauth/" + ap, nil, "ap1"},
		{"GET", "/.well-known/oauth-protected-resource/api/v1/projects/" + us + "/mcp", nil, "us1"},
		// Its IdP callbacks, through the SDK's proxy and on the instance.
		{"GET", "/idp/" + us + "/okta/callback?state=x", nil, "us1"},
		{"GET", "/__nextgen/idp/" + ap + "/okta/callback", nil, "ap1"},
		{"GET", "/idp/" + eu + "/okta/callback", nil, "platform"},
		// A search naming its project in the query is the platform's, which
		// answers 421 for another cell's project, whatever the bearer.
		{"POST", "/api/v1/platform/search?project_id=" + us, nil, "platform"},
		{"POST", "/platform/search?project_id=" + us + "&limit_per_type=5", bearer(secret(us)), "platform"},
		// The platform's own cell, an unknown cell and an id naming no
		// cell go to the platform, which serves eu1 and answers 421 or 404.
		{"GET", "/api/v1/projects/" + eu + "/users", nil, "platform"},
		{"GET", "/api/v1/projects/" + xx + "/users", nil, "platform"},
		{"GET", "/api/v1/projects/proj_us1x_01J/users", nil, "platform"},
		{"GET", "/api/v1/projects/proj_platform/users", nil, "platform"},
		{"GET", "/oauth/" + xx + "/authorize", nil, "platform"},
		// 3. Create: by residency; the platform refuses one naming none or an
		// unknown one.
		{"POST", "/api/v1/projects?residency=us1", nil, "us1"},
		{"POST", "/projects?residency=ap1", nil, "ap1"},
		{"POST", "/api/v1/projects?residency=eu1", nil, "platform"},
		{"POST", "/api/v1/projects?residency=xx1", nil, "platform"},
		{"POST", "/api/v1/projects?residency=", nil, "platform"},
		{"POST", "/api/v1/projects?residency=eu1&residency=us1", nil, "platform"},
		{"POST", "/api/v1/projects", nil, "platform"},
		{"POST", "/projects", nil, "platform"},
		{"GET", "/api/v1/projects?residency=us1", nil, "platform"},
		{"PUT", "/api/v1/projects", nil, "platform"},
		// A remote project's secret takes its access and its own list and
		// search to its cell, which can open it; a person's credential,
		// another cell's secret, a secret minted before the prefix, or
		// anything that is no secret stays with the platform.
		{"GET", "/api/v1/projects/" + us + "/members", bearer(secret(us)), "us1"},
		{"POST", "/projects/" + us + "/role_assignments/query", bearer(secret(us)), "us1"},
		{"DELETE", "/api/v1/projects/" + ap + "/invitations/inv_1", bearer(secret(ap)), "ap1"},
		{"POST", "/api/v1/projects/query", bearer(secret(us)), "us1"},
		{"POST", "/projects/query", bearer(secret(ap)), "ap1"},
		{"POST", "/api/v1/platform/search", bearer(secret(us)), "us1"},
		{"POST", "/api/v1/projects/" + us + "/users", bearer(secret(us)), "us1"},
		{"POST", "/api/v1/projects/query", bearer(secret(eu)), "platform"},
		{"GET", "/api/v1/projects/" + eu + "/members", bearer(secret(us)), "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", bearer(secret(ap)), "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", bearer(sealed(us)), "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", bearer("zpat_x"), "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", map[string]string{"Authorization": secret(us)}, "platform"},
		{"GET", "/api/v1/projects/" + us + "/members", map[string]string{"Authorization": "bearer " + secret(us)}, "platform"},
		{"GET", "/api/v1/platform/users/me", bearer(secret(us)), "platform"},
		// 4. Everything else.
		{"GET", "/", nil, "platform"},
		{"GET", "/api/v1/livez", nil, "platform"},
		{"GET", "/api/v1/openapi.json", nil, "platform"},
		{"GET", "/idp/okta/callback", nil, "platform"},
	} {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		for k, v := range tc.header {
			req.Header.Set(k, v)
		}
		if got := mapDecides(m, req); got != tc.want {
			t.Errorf("%s %s %v: routed to %q, want %q", tc.method, tc.target, tc.header, got, tc.want)
		}
	}
}

// TestCellsURLMapAgreesWithTheServers checks the URL map against
// api.SideOfPath and api.SideOfRequest, by which each server refuses the
// other side's requests (421): for every operation of the OpenAPI
// document, at the API's prefix and at the root alias, and the paths
// outside it, a cell gets only its own projects' requests, and every other
// one goes to the platform. It does so for the committed list and for one
// with a second remote cell no one wrote a rule for. A new platform path
// under /projects/{project_id} fails here.
func TestCellsURLMapAgreesWithTheServers(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(bundled.Reader()).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	param := regexp.MustCompile(`\{[a-z_]+\}`)
	ids := []string{"proj_us1_01JABC", "proj_eu1_01JABC", "proj_ap1_01JABC", "proj_us1_a_b", "proj_us1_", "proj_platform", "query"}
	for name, c := range map[string]*CellsConfig{"cells.json": committedCells(t), "with ap1": withAP1(t)} {
		t.Run(name, func(t *testing.T) {
			m := cellsURLMap(t, c)
			remote := map[string]bool{}
			for _, cell := range c.Cells {
				remote[cell.ID] = true
			}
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
							checkMapSide(t, m, remote, method, p)
							checkMapSecretSide(t, m, remote, method, p, id)
							checked++
						}
					}
				}
			}
			for _, p := range []string{
				"/oauth", "/oauth/token", "/oauth/proj_us1_01J/authorize", "/oauth/proj_eu1_01J/token", "/oauth/proj_platform/token",
				"/oauth/proj_ap1_01J/keys", "/oauth/proj_us1_01J/.well-known/openid-configuration",
				"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server/oauth/proj_us1_01J",
				"/.well-known/openid-configuration/oauth/proj_us1_01J",
				"/.well-known/oauth-protected-resource/api/v1/projects/proj_us1_01J/mcp",
				"/.well-known/oauth-protected-resource/projects/proj_ap1_01J/mcp",
				"/.well-known/oauth-authorization-server/oauth/proj_ap1_01J",
				"/api/v1/mcp", "/api/v1/projects/proj_us1_01J/mcp/x/all", "/idp/okta/callback", "/__nextgen/idp/okta/callback",
				"/idp/proj_us1_01J/okta/callback", "/__nextgen/idp/proj_ap1_01J/okta/callback", "/idp/proj_eu1_01J/okta/callback",
				"/idp/proj_01JABCDEFGHJKMNPQRSTVWXYZ0/okta/callback", "/idp/proj_platform/okta/callback",
				"/console/runtime.json", "/livez", "/csp-report",
			} {
				checkMapSide(t, m, remote, http.MethodGet, p)
			}
			if checked < 500 {
				t.Fatalf("checked %d operation paths; the OpenAPI document was not read", checked)
			}
		})
	}
}

// checkMapSide checks one request without a credential against
// SideOfPath: a cell's path goes to the remote cell its project id names
// (the platform, with its built-in eu1, for any other), every other path to
// the platform. POST /projects is routed by its query, so the plain request
// goes to the platform, which refuses it.
func checkMapSide(t *testing.T, m *CellsURLMap, remote map[string]bool, method, path string) {
	t.Helper()
	side := api.SideOfPath(path)
	want := "platform"
	if side == api.SideCell {
		if cell, ok := domain.ProjectCell(projectOf(path)); ok && remote[cell] {
			want = cell
		}
	}
	got := mapDecides(m, httptest.NewRequest(method, path, nil))
	if got != want && !bothRefuse(remote, path, got) {
		t.Errorf("%s %s (side %s): routed to %q, want %q", method, path, side, got, want)
	}
}

// checkMapSecretSide checks a request with a secret of project (the
// path's, or us1's on a path naming none) against SideOfRequest: a request
// a cell serves goes to the remote cell its path or, on the platform's
// paths, its secret names; every other one to the platform.
func checkMapSecretSide(t *testing.T, m *CellsURLMap, remote map[string]bool, method, path, project string) {
	t.Helper()
	if _, ok := domain.ProjectCell(project); !ok || !strings.Contains(path, project) {
		project = "proj_us1_01JABC"
	}
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+secret(project))
	side := api.SideOfRequest(req)
	want := "platform"
	if side == api.SideCell {
		named := projectOf(path)
		if api.SideOfPath(path) != api.SideCell {
			named = project
		}
		if cell, ok := domain.ProjectCell(named); ok && remote[cell] {
			want = cell
		}
	}
	got := mapDecides(m, req)
	if got != want && !bothRefuse(remote, path, got) {
		t.Errorf("%s %s with a secret of %s (side %s): routed to %q, want %q", method, path, project, side, got, want)
	}
}

// bothRefuse reports whether a request the URL map sends to cell got,
// though the servers say it is the platform's, names an id that only looks
// like one of got's projects (proj_us1_a_b, proj_us1_): no regular
// expression can tell it apart, and the cell answers it as the platform
// would, with 404, as no server holds such a project.
func bothRefuse(remote map[string]bool, path, got string) bool {
	if !remote[got] {
		return false
	}
	for segment := range strings.SplitSeq(path, "/") {
		if strings.HasPrefix(segment, projectPrefix(got)) {
			_, ok := domain.ProjectCell(segment)
			return !ok
		}
	}
	return false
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

func TestCellsConfigRefusesAListItCannotRoute(t *testing.T) {
	platform := `"platform": {"service": "platform", "builtin_cell": "eu1", "jurisdiction": "eu", "region": "europe-west3"}`
	for _, config := range []string{
		`{}`,
		`{"platform": {"service": "platform", "builtin_cell": "eu1", "region": "europe-west3"}, "cells": []}`,
		`{"platform": {"service": "platform", "builtin_cell": "EU1", "jurisdiction": "eu", "region": "europe-west3"}, "cells": []}`,
		`{"platform": {"service": "platform", "builtin_cell": "local", "jurisdiction": "eu", "region": "europe-west3"}, "cells": []}`,
		`{` + platform + `, "cells": [{"id": "us_1", "jurisdiction": "us", "region": "us-east4"}]}`,
		`{` + platform + `, "cells": [{"id": "eu1", "jurisdiction": "eu", "region": "europe-west1"}]}`,
		`{` + platform + `, "cells": [{"id": "platform", "jurisdiction": "us", "region": "us-east4"}]}`,
		`{` + platform + `, "cells": [{"id": "us1", "jurisdiction": "us", "region": "us-east4"}, {"id": "us1", "jurisdiction": "us", "region": "us-west1"}]}`,
		`{` + platform + `, "cells": [{"id": "us1", "region": "us-east4"}]}`,
		`{` + platform + `, "cells": [{"id": "us1", "jurisdiction": "us", "region": "us-east4", "active": true}]}`,
	} {
		if _, err := parseCellsConfig([]byte(config)); err == nil {
			t.Errorf("%s: read, want an error", config)
		}
	}
}

func TestCellsURLMapRefusesWhatTheLoadBalancerCannotRun(t *testing.T) {
	for name, change := range map[string]func(*CellsURLMap){
		"a priority twice":       func(m *CellsURLMap) { m.RouteRules[1].Priority = m.RouteRules[0].Priority },
		"an unknown backend":     func(m *CellsURLMap) { m.RouteRules[1].Service = "ap1" },
		"a service and an abort": func(m *CellsURLMap) { m.RouteRules[1].AbortStatus = 404 },
		"no path":                func(m *CellsURLMap) { m.RouteRules[1].MatchRules[0].Full = "" },
		"two paths":              func(m *CellsURLMap) { m.RouteRules[1].MatchRules[0].Prefix = "/a" },
		"** not last":            func(m *CellsURLMap) { m.RouteRules[1].MatchRules[0] = MatchRule{Template: "/a/**/b"} },
		"a regex":                func(m *CellsURLMap) { m.RouteRules[1].MatchRules[0] = MatchRule{Template: "/a/{x=*}"} },
		"six operators":          func(m *CellsURLMap) { m.RouteRules[1].MatchRules[0] = MatchRule{Template: "/*/*/*/*/*/*"} },
		"an empty header match":  func(m *CellsURLMap) { m.RouteRules[1].MatchRules[0].Headers = []HeaderMatch{{Name: "A"}} },
		"two query matches":      func(m *CellsURLMap) { m.RouteRules[1].MatchRules[0].Query[0].Exact = "x" },
		"a cell twice":           func(m *CellsURLMap) { m.Cells = append(m.Cells, m.Cells[0]) },
		"a backend of no cell":   func(m *CellsURLMap) { m.Backends[0].Cells = []string{"ap1"} },
		"a backend of two cells": func(m *CellsURLMap) { m.Backends[0].Cells = []string{"eu1", "us1"} },
		"no default":             func(m *CellsURLMap) { m.DefaultService = "ap1" },
	} {
		m := cellsURLMap(t, committedCells(t))
		change(m)
		if err := m.check(); err == nil {
			t.Errorf("%s: checked, want an error", name)
		}
	}
}

func TestCellsURLMapGrowsByAppendingRules(t *testing.T) {
	one := cellsURLMap(t, committedCells(t))
	two := cellsURLMap(t, withAP1(t))
	priorities := map[int]string{}
	for _, r := range two.RouteRules {
		priorities[r.Priority] = r.Description
	}
	for _, r := range one.RouteRules {
		if priorities[r.Priority] != r.Description {
			t.Errorf("rule %d (%s) moved or changed when ap1 was added", r.Priority, r.Description)
		}
	}
	if got, want := len(two.RouteRules)-len(one.RouteRules), 3; got != want {
		t.Errorf("ap1 added %d route rules, want %d", got, want)
	}
	if !slices.IsSortedFunc(two.RouteRules, func(a, b RouteRule) int { return a.Priority - b.Priority }) {
		t.Error("the route rules are not in priority order")
	}
	for _, r := range two.RouteRules {
		if r.Priority < 0 || r.Priority > 2147483647 {
			t.Errorf("priority %d is out of the load balancer's range", r.Priority)
		}
	}
}
