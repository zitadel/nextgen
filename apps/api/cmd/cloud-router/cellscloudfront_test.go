package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/api/openapi/bundled"
)

// cellsRequests are requests every edge has to route alike: every operation
// of the OpenAPI document at the API's prefix and the root alias, for
// projects in each cell, with and without a credential, and the paths and
// creates outside it.
func cellsRequests(t *testing.T) []*http.Request {
	t.Helper()
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(bundled.Reader()).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	var reqs []*http.Request
	add := func(method, target, bearer string) {
		req := httptest.NewRequest(method, target, nil)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		reqs = append(reqs, req)
	}
	projects := []string{"proj_us1_01JABC", "proj_eu1_01JABC", "proj_ap1_01JABC", "proj_xx1_01JABC", "proj_us1x_01J", "proj_platform"}
	param := regexp.MustCompile(`\{[a-z_]+\}`)
	for template, operations := range doc.Paths {
		for method := range operations {
			method = strings.ToUpper(method)
			if !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE"}, method) {
				continue
			}
			for _, id := range projects {
				path := param.ReplaceAllString(strings.ReplaceAll(template, "{project_id}", id), "x_1")
				for _, bearer := range []string{"", "zpat_x", sealed(id), secret(id), secret("proj_us1_01JABC")} {
					add(method, client.PathPrefix+path, bearer)
					add(method, path, bearer)
				}
			}
		}
	}
	for _, id := range projects {
		for _, path := range []string{
			"/api/v1/projects/%s", "/api/v1/projects/%s/", "/api/v1/projects/%s/membersx", "/api/v1/projects/%s/members/", "/api/v1/projects/%s//members",
			"/oauth/%s/authorize", "/idp/%s/okta/callback?state=x", "/__nextgen/idp/%s/okta/callback",
			"/.well-known/oauth-authorization-server/oauth/%s", "/.well-known/openid-configuration/oauth/%s",
			"/.well-known/oauth-protected-resource/api/v1/projects/%s/mcp", "/_cell/v1/projects/%s",
			"/api/v1/platform/search?project_id=%s", "/platform/search?project_id=%s&limit_per_type=5",
		} {
			for _, bearer := range []string{"", secret(id)} {
				add("GET", fmt.Sprintf(path, id), bearer)
				add("POST", fmt.Sprintf(path, id), bearer)
			}
		}
	}
	for _, path := range []string{"/", "/console/", "/_cp", "/_cp/v1/authorize", "/_cpx", "/_cell", "/api/v1/projects//members", "/api/v1/projects", "/projects"} {
		for _, query := range []string{"", "?residency=", "?residency=us1", "?residency=ap1", "?residency=eu1", "?residency=xx1", "?residency=eu1&residency=us1", "?residency=us1&residency=eu1"} {
			add("GET", path+query, "")
			add("POST", path+query, "")
			add("POST", path+query, secret("proj_us1_01JABC"))
		}
	}
	return reqs
}

// TestTheCloudFrontFunctionRoutesAsTheURLMapDoes runs the function AWS would
// run, in Node with a stand-in for CloudFront's module, on every request of
// cellsRequests and checks it picks what the URL map picks.
func TestTheCloudFrontFunctionRoutesAsTheURLMapDoes(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	m := cellsURLMap(t, withAP1(t))
	function, err := buildCloudFrontFunction(m)
	if err != nil {
		t.Fatal(err)
	}
	type field struct {
		Value      string  `json:"value"`
		MultiValue []field `json:"multiValue,omitempty"`
	}
	type request struct {
		Method      string           `json:"method"`
		URI         string           `json:"uri"`
		Querystring map[string]field `json:"querystring"`
		Headers     map[string]field `json:"headers"`
	}
	reqs := cellsRequests(t)
	events := make([]map[string]request, len(reqs))
	for i, req := range reqs {
		r := request{Method: req.Method, URI: req.URL.EscapedPath(), Querystring: map[string]field{}, Headers: map[string]field{"x-zitadel-cell-vouch": {Value: "forged"}}}
		for k, vs := range req.URL.Query() {
			f := field{Value: vs[0]}
			if len(vs) > 1 {
				for _, v := range vs {
					f.MultiValue = append(f.MultiValue, field{Value: v})
				}
			}
			r.Querystring[k] = f
		}
		if a := req.Header.Get("Authorization"); a != "" {
			r.Headers["authorization"] = field{Value: a}
		}
		events[i] = map[string]request{"request": r}
	}
	harness := strings.Replace(function, `import cf from "cloudfront";`, `import { readFileSync } from "node:fs";
let origin;
const cf = { selectRequestOriginById: (id) => { origin = id; } };`, 1) + `
const out = JSON.parse(readFileSync(0, "utf8")).map((event) => {
  origin = undefined;
  const answer = handler(event);
  if (answer.statusCode) return "refused " + answer.statusCode;
  if (answer.headers["x-zitadel-cell-vouch"]) return "kept a server's header";
  return origin;
});
console.log(JSON.stringify(out));
`
	script := filepath.Join(t.TempDir(), "function.mjs")
	if err := os.WriteFile(script, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), node, script)
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var got []string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for i, req := range reqs {
		want := mapDecides(m, req)
		if want == "refused Not Found" {
			want = "refused 404"
		}
		counts[want]++
		if got[i] != want {
			t.Errorf("%s %s (%.30q): CloudFront picks %q, the URL map %q", req.Method, req.URL, req.Header.Get("Authorization"), got[i], want)
		}
	}
	for _, want := range []string{"platform", "us1", "ap1", "cells-nearest", "refused 404"} {
		if counts[want] == 0 {
			t.Errorf("no request goes to %s", want)
		}
	}
	t.Logf("%d requests agree: %v; the function has %d bytes", len(reqs), counts, len(function))
}

// TestACellAddsOnlyItsIDToTheCloudFrontFunction checks the function stays
// within CloudFront's size for as many cells as anyone will run.
func TestACellAddsOnlyItsIDToTheCloudFrontFunction(t *testing.T) {
	size := func(cells int) int {
		c := committedCells(t)
		for i := range cells {
			c.Cells = append(c.Cells, CellConfig{ID: fmt.Sprintf("zz%d", 100+i), Jurisdiction: "zz", Region: "zz"})
		}
		f, err := buildCloudFrontFunction(cellsURLMap(t, c))
		if err != nil {
			t.Fatal(err)
		}
		return len(f)
	}
	one, hundred := size(0), size(100)
	if perCell := (hundred - one) / 100; perCell > 60 {
		t.Errorf("a cell adds %d bytes", perCell)
	}
	t.Logf("1 remote cell: %d bytes, 101: %d", one, hundred)
}
