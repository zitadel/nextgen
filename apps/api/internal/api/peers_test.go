package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// TestAnyServerTakesAnyRequest has two servers, neither with a router in
// front, and sends each request to both: the one that owns it serves it.
func TestAnyServerTakesAnyRequest(t *testing.T) {
	serve := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, name) })
	}
	var platform, us1 http.Handler
	platformSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { platform.ServeHTTP(w, r) }))
	defer platformSrv.Close()
	us1Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { us1.ServeHTTP(w, r) }))
	defer us1Srv.Close()
	parse := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	takes := true
	platform = Peers{Self: PlatformServer, URL: map[string]*url.URL{"us1": parse(us1Srv.URL)}}.Forward(SideOfRequest, serve("platform"))
	us1 = Peers{Self: "us1", URL: map[string]*url.URL{PlatformServer: parse(platformSrv.URL)}, Takes: func(context.Context) bool { return takes }}.Forward(SideOfRequest, serve("us1"))

	for _, tc := range []struct {
		name, method, target string
		header               map[string]string
		closed               bool
		atPlatform, atUS1    string
	}{
		{"a us1 project", "GET", "/api/v1/projects/proj_us1_01J/users", nil, false, "us1", "us1"},
		{"an eu1 project", "GET", "/api/v1/projects/proj_eu1_01J/users", nil, false, "platform", "platform"},
		{"a platform path", "GET", "/api/v1/platform/residencies", nil, false, "platform", "platform"},
		{"a us1 issuer", "GET", "/oauth/proj_us1_01J/authorize", nil, false, "us1", "us1"},
		{"a us1 callback", "GET", "/__nextgen/idp/proj_us1_01J/okta/callback", nil, false, "us1", "us1"},
		{"a create in us1", "POST", "/api/v1/projects?residency=us1", nil, false, "us1", "us1"},
		{"a create naming no residency stays where it entered", "POST", "/api/v1/projects", nil, false, "platform", "us1"},
		{"and leaves a cell that takes none", "POST", "/api/v1/projects", nil, true, "platform", "platform"},
		{"a request sent on already is not sent on again", "GET", "/api/v1/projects/proj_us1_01J", map[string]string{forwardedHeader: "1"}, false, "platform", "us1"},
		{"a cell's call is never sent on", "POST", "/_cp/v1/authorize", nil, false, "platform", "us1"},
		{"however it is spelled", "POST", "/%5Fcp/v1/authorize", nil, false, "platform", "us1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			takes = !tc.closed
			for base, want := range map[string]string{platformSrv.URL: tc.atPlatform, us1Srv.URL: tc.atUS1} {
				req, err := http.NewRequest(tc.method, base+tc.target, nil)
				if err != nil {
					t.Fatal(err)
				}
				for k, v := range tc.header {
					req.Header.Set(k, v)
				}
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				got, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if string(got) != want {
					t.Errorf("%s: served by %q, want %q", base, got, want)
				}
			}
		})
	}
}
