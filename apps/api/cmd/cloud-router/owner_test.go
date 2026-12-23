package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/api"
)

// TestTheServersRouteAsTheURLMapDoes checks api.OwnerOf, by which a server
// sends a request on, against the URL map: for every operation of the
// OpenAPI document, with and without a project secret, both name the same
// server. No rule is written for it: the server reads what side.go says.
func TestTheServersRouteAsTheURLMapDoes(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(bundled.Reader()).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	m := cellsURLMap(t, withAP1(t))
	remote := func(cell string) bool { return cell == "us1" || cell == "ap1" }
	owner := func(r *http.Request) string {
		if owner, ok := api.OwnerOf(r, api.SideOfRequest(r), remote); ok {
			return owner
		}
		if r.Method == http.MethodPost && strings.TrimPrefix(r.URL.Path, client.PathPrefix) == "/projects" {
			return nearestBackend
		}
		return api.PlatformServer // any server; the map's default
	}
	param := regexp.MustCompile(`\{[a-z_]+\}`)
	checked := 0
	for template, operations := range doc.Paths {
		for method := range operations {
			method = strings.ToUpper(method)
			if !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE"}, method) {
				continue
			}
			for _, id := range []string{"proj_us1_01JABC", "proj_eu1_01JABC", "proj_ap1_01JABC", "proj_platform"} {
				path := param.ReplaceAllString(strings.ReplaceAll(template, "{project_id}", id), "x_1")
				for _, p := range []string{client.PathPrefix + path, path} {
					for _, bearer := range []string{"", secret(id)} {
						req := httptest.NewRequest(method, p, nil)
						if bearer != "" {
							req.Header.Set("Authorization", "Bearer "+bearer)
						}
						if got, want := owner(req), mapDecides(m, req); got != want {
							t.Errorf("%s %s (secret %t): the server says %q, the URL map %q", method, p, bearer != "", got, want)
						}
						checked++
					}
				}
			}
		}
	}
	if checked < 500 {
		t.Fatalf("checked %d requests; the OpenAPI document was not read", checked)
	}
	t.Logf("%d requests agree", checked)
}
