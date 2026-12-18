package main

import (
	"encoding/json"
	"flag"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite deploy/cloud/base/staging-routes.json and deploy/cells/urlmap.json")

// stagingBackends is how staging runs vercel.json's services: one Cloud Run
// service each, with the console embedded in the server.
const stagingBackends = "server=server,console=server,cloud-functions=cloud-functions,docs=docs,website=website"

// decide is where the URL map sends a path, in the load balancer's order:
// the routes by priority, then the default service. It answers the backend,
// or "redirect <location>".
func (m *URLMap) decide(path string) string {
	for _, r := range m.Routes {
		for _, match := range r.Matches {
			ok, rest := false, ""
			switch {
			case match.Full != "":
				ok = path == match.Full
			case match.Prefix != "":
				ok = strings.HasPrefix(path, match.Prefix)
				rest = strings.TrimPrefix(path, match.Prefix)
			case match.Template != "":
				ok = templateMatches(match.Template, path)
			}
			if !ok {
				continue
			}
			if r.Redirect != nil {
				if r.Redirect.Prefix != "" {
					return "redirect " + r.Redirect.Prefix + rest
				}
				return "redirect " + r.Redirect.Path
			}
			return r.Service
		}
	}
	return m.DefaultService
}

// templateMatches reads a template of literal segments and {name}
// variables, each variable one non-empty segment.
func templateMatches(template, path string) bool {
	want, got := strings.Split(template, "/"), strings.Split(path, "/")
	if len(want) != len(got) {
		return false
	}
	for i, w := range want {
		if strings.HasPrefix(w, "{") {
			if got[i] == "" {
				return false
			}
			continue
		}
		if w != got[i] {
			return false
		}
	}
	return true
}

// routerDecides is where the router sends a path, in the same form.
func routerDecides(r *Router, backends map[string]string, path string) string {
	for _, d := range r.redirects {
		if m := d.source.FindStringSubmatch(path); m != nil {
			return "redirect " + expand(d.destination, d.source, m)
		}
	}
	for _, rule := range r.rewrites {
		if len(rule.has) == 0 && len(rule.methods) == 0 && rule.source.MatchString(path) {
			return backends[rule.service]
		}
	}
	return "none"
}

func TestURLMapRoutesAsTheRouterDoes(t *testing.T) {
	backends, err := parseBackends(stagingBackends)
	if err != nil {
		t.Fatal(err)
	}
	upstreams := map[string]*url.URL{}
	for name := range backends {
		upstreams[name] = &url.URL{Scheme: "http", Host: name}
	}
	router, err := newRouter(repoVercelJSON(t), upstreams)
	if err != nil {
		t.Fatal(err)
	}
	m, err := buildURLMap(repoVercelJSON(t), backends)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"/", "/pricing", "/_next/static/a.js", "/changelog", "/changelog/",
		"/console", "/console/", "/console/projects", "/console/runtime.json",
		"/ui/console", "/ui/console/projects/x",
		"/api/v1/users", "/api/", "/api",
		"/docs", "/docs/", "/docs/guides/start", "/docsx",
		"/cloud/zitadel/api", "/cloud", "/telemetry/mixpanel/track",
		"/livez", "/readyz", "/csp-report", "/cron/jobs", "/cron/events-retention", "/cron/other",
		"/idp/okta/callback", "/idp//callback", "/idp/okta/callback/x", "/__nextgen/idp/a/callback",
		"/oauth/token", "/oauth",
		"/.well-known/oauth-authorization-server/p/abc", "/.well-known/oauth-protected-resource/",
		"/.well-known/oauth-authorization-server", "/.well-known/openid-configuration",
		"/projects", "/projects/", "/projects/prj_1/users", "/projectsx", "/users", "/flow_definitions/x",
		"/schemas/v1/x.json", "/schemas",
	}
	for _, p := range paths {
		want := routerDecides(router, backends, p)
		if want == "none" {
			want = m.DefaultService // the router's /(.*) rewrite, which the map keeps as its default
		}
		if got := m.decide(p); got != want {
			t.Errorf("%s: URL map sends it to %q, the router to %q", p, got, want)
		}
	}
}

func TestURLMapMatchesTheCommittedStagingRoutes(t *testing.T) {
	backends, err := parseBackends(stagingBackends)
	if err != nil {
		t.Fatal(err)
	}
	m, err := buildURLMap(repoVercelJSON(t), backends)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	_, file, _, _ := runtime.Caller(0)
	golden := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "deploy", "cloud", "base", "staging-routes.json")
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
		t.Fatalf("%s is out of date with vercel.json: run go test ./cmd/cloud-router -run TestURLMapMatchesTheCommittedStagingRoutes -update", golden)
	}
}

func TestTranslateRefusesWhatAURLMapCannotMatch(t *testing.T) {
	for _, source := range []string{
		"/a/:x(\\d+)",
		"/((?!assets/).*)",
		"/a/:x/(.*)",
		"/a:b",
	} {
		if _, err := translate(source); err == nil {
			t.Errorf("%s: translated, want an error", source)
		}
	}
}
