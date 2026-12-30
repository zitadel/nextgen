package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// backend answers with its name, the path and the host it was asked for.
func backend(t *testing.T, name string) *url.URL {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "from-"+name)
		_, _ = io.WriteString(w, name+" "+r.URL.RequestURI()+" "+r.Host+" "+r.Header.Get("X-Forwarded-Proto"))
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// repoVercelJSON is the repository's own vercel.json, which the image ships.
func repoVercelJSON(t *testing.T) []byte {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "vercel.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRouterRoutesTheRepositoryVercelJSONAsVercelDoes(t *testing.T) {
	services := map[string]*url.URL{}
	for _, name := range []string{"server", "console", "docs", "website", "cloud-functions"} {
		services[name] = backend(t, name)
	}
	router, err := newRouter(repoVercelJSON(t), services)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, want string
	}{
		{"/api/v1/users?x=1", "server /api/v1/users?x=1"},
		{"/console/runtime.json", "server /console/runtime.json"},
		{"/console/projects", "console /console/projects"},
		{"/docs", "docs /docs"},
		{"/docs/guides/start", "docs /docs/guides/start"},
		{"/cloud/zitadel/api/v1/flows", "cloud-functions /cloud/zitadel/api/v1/flows"},
		{"/telemetry/mixpanel/track", "cloud-functions /telemetry/mixpanel/track"},
		{"/oauth/token", "server /oauth/token"},
		{"/.well-known/oauth-authorization-server/p/abc", "server /.well-known/oauth-authorization-server/p/abc"},
		{"/projects", "server /projects"},
		{"/projects/prj_1/users", "server /projects/prj_1/users"},
		{"/idp/okta/callback", "server /idp/okta/callback"},
		{"/readyz", "server /readyz"},
		{"/", "website /"},
		{"/_next/static/a.js", "website /_next/static/a.js"},
		{"/projectsx", "website /projectsx"},
		// schemas runs as no service here: its rewrite is skipped and the
		// server's own schemas collection answers, as the next rule says.
		{"/schemas/v1/x.json", "server /schemas/v1/x.json"},
	} {
		req := httptest.NewRequest(http.MethodGet, "https://pr-1.example.run.app"+tc.path, nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		want := tc.want + " pr-1.example.run.app https"
		if got := rec.Body.String(); got != want {
			t.Errorf("%s: got %q, want %q", tc.path, got, want)
		}
		// vercel.json's own headers replace the service's.
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options %q, want nosniff", tc.path, got)
		}
	}
}

func TestRouterRedirectsAsVercelJSONSays(t *testing.T) {
	router, err := newRouter(repoVercelJSON(t), map[string]*url.URL{"server": backend(t, "server")})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, location string
		status         int
	}{
		{"/console", "/console/", http.StatusPermanentRedirect},
		{"/ui/console/projects?a=b", "/console/projects?a=b", http.StatusTemporaryRedirect},
		{"/changelog/", "/changelog", http.StatusPermanentRedirect},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.status || rec.Header().Get("Location") != tc.location {
			t.Errorf("%s: %d %q, want %d %q", tc.path, rec.Code, rec.Header().Get("Location"), tc.status, tc.location)
		}
	}
}

func TestRouterHonoursAHostCondition(t *testing.T) {
	config := []byte(`{"rewrites": [
		{"source": "/(.*)", "has": [{"type": "host", "value": "go.example.com"}], "destination": {"service": "go"}},
		{"source": "/(.*)", "destination": {"service": "website"}}
	]}`)
	router, err := newRouter(config, map[string]*url.URL{"go": backend(t, "go"), "website": backend(t, "website")})
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]string{"go.example.com": "go", "GO.example.com:443": "go", "example.com": "website"} {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if got := rec.Body.String(); got[:len(want)+1] != want+" " {
			t.Errorf("host %s: got %q, want %s", host, got, want)
		}
	}
}

// A rule that says more than the router reads would take requests that Vercel
// sends elsewhere. The URL map is built from the same reading.
func TestRouterAndURLMapRefuseARuleTheyCannotFollow(t *testing.T) {
	const toServer = `{"source": "/(.*)", "destination": {"service": "server"}}`
	for name, config := range map[string]string{
		"a condition on what is missing": `{"rewrites": [{"source": "/(.*)", "missing": [{"type": "host", "value": "example.com"}], "destination": {"service": "server"}}, ` + toServer + `]}`,
		"a condition on a header":        `{"rewrites": [{"source": "/(.*)", "has": [{"type": "header", "key": "x"}], "destination": {"service": "server"}}, ` + toServer + `]}`,
		"a pattern of hostnames":         `{"rewrites": [{"source": "/(.*)", "has": [{"type": "host", "value": "(.*).example.com"}], "destination": {"service": "server"}}, ` + toServer + `]}`,
		"a path inside the service":      `{"rewrites": [{"source": "/a", "destination": {"service": "server", "path": "/b"}}, ` + toServer + `]}`,
		"a rewrite to no service":        `{"rewrites": [{"source": "/a", "destination": "/b"}, ` + toServer + `]}`,
		"a redirect of one hostname":     `{"redirects": [{"source": "/a", "destination": "/b", "has": [{"type": "host", "value": "example.com"}]}], "rewrites": [` + toServer + `]}`,
		"headers of one hostname":        `{"headers": [{"source": "/(.*)", "has": [{"type": "host", "value": "example.com"}], "headers": []}], "rewrites": [` + toServer + `]}`,
	} {
		if _, err := newRouter([]byte(config), map[string]*url.URL{"server": backend(t, "server")}); err == nil {
			t.Errorf("%s: the router starts, want an error", name)
		}
		if _, err := buildURLMap([]byte(config), map[string]string{"server": "server"}); err == nil {
			t.Errorf("%s: the URL map is built, want an error", name)
		}
	}
}

func TestRouterAnswersNotFoundWithoutARoute(t *testing.T) {
	router, err := newRouter([]byte(`{"rewrites": [{"source": "/api/(.*)", "destination": {"service": "server"}}]}`),
		map[string]*url.URL{"server": backend(t, "server")})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/elsewhere", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
}

func TestCompile(t *testing.T) {
	for _, tc := range []struct {
		source string
		match  []string
		miss   []string
	}{
		{"/docs", []string{"/docs"}, []string{"/docs/", "/docsx"}},
		{"/api/(.*)", []string{"/api/", "/api/v1/x"}, []string{"/api"}},
		{"/idp/:slug/callback", []string{"/idp/okta/callback"}, []string{"/idp/a/b/callback", "/idp//callback"}},
		{"/:resource(users|teams)/:path(.*)?", []string{"/users", "/users/", "/teams/t/1"}, []string{"/usersx", "/grants"}},
		{"/.well-known/:document(a|b)/:path(.*)", []string{"/.well-known/a/x"}, []string{"/-well-known/a/x"}},
	} {
		re, err := compile(tc.source)
		if err != nil {
			t.Fatalf("%s: %v", tc.source, err)
		}
		for _, p := range tc.match {
			if !re.MatchString(p) {
				t.Errorf("%s should match %s (%s)", tc.source, p, re)
			}
		}
		for _, p := range tc.miss {
			if re.MatchString(p) {
				t.Errorf("%s should not match %s (%s)", tc.source, p, re)
			}
		}
	}
	for _, source := range []string{"/a/*", "/:", "/(open", "/a+"} {
		if _, err := compile(source); err == nil {
			t.Errorf("%s compiled; want an error", source)
		}
	}
}

func TestParseServices(t *testing.T) {
	got, err := parseServices("server=http://127.0.0.1:8081, docs=http://127.0.0.1:3003")
	if err != nil || len(got) != 2 || got["docs"].Host != "127.0.0.1:3003" {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, bad := range []string{"", "server", "server=127.0.0.1:8081", "=http://x"} {
		if _, err := parseServices(bad); err == nil {
			t.Errorf("%q parsed; want an error", bad)
		}
	}
}

func TestRouterTracesARequestThroughToItsService(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	var traceparent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceparent = r.Header.Get("Traceparent")
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	router, err := newRouter([]byte(`{"rewrites": [{"source": "/api/(.*)", "destination": {"service": "server"}}]}`),
		map[string]*url.URL{"server": u})
	if err != nil {
		t.Fatal(err)
	}
	handler := otelhttp.NewHandler(router, "router")
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))

	var server sdktrace.ReadOnlySpan
	for _, span := range recorder.Ended() {
		if span.SpanKind() == trace.SpanKindServer {
			server = span
		}
	}
	if server == nil || server.Name() != "GET /api/(.*)" {
		t.Fatalf("server span %v, want one named GET /api/(.*)", server)
	}
	found := false
	for _, kv := range server.Attributes() {
		if kv.Key == "zitadel.router.service" && kv.Value.AsString() == "server" {
			found = true
		}
	}
	if !found {
		t.Errorf("server span lacks zitadel.router.service=server: %v", server.Attributes())
	}
	if !strings.Contains(traceparent, server.SpanContext().TraceID().String()) {
		t.Errorf("the service got traceparent %q, not in trace %s", traceparent, server.SpanContext().TraceID())
	}
}
