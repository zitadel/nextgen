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

func TestRouterMatchesMethodsAndHasConditions(t *testing.T) {
	config := []byte(`{"rewrites": [
		{"source": "/a", "methods": ["post"], "destination": {"service": "one"}},
		{"source": "/b", "has": [{"type": "query", "key": "q"}], "destination": {"service": "one"}},
		{"source": "/c", "has": [{"type": "query", "key": "q", "value": "x|y"}], "destination": {"service": "one"}},
		{"source": "/d", "has": [{"type": "header", "key": "x-region", "value": "(?i)us"}, {"type": "query", "key": "q", "value": "1"}], "destination": {"service": "one"}},
		{"source": "/e", "has": [{"type": "host", "value": "one.example.com"}, {"type": "header", "key": "X-Any"}], "destination": {"service": "one"}},
		{"source": "/f", "destination": {"status": 403}},
		{"source": "/(.*)", "destination": {"service": "two"}}
	]}`)
	router, err := newRouter(config, map[string]*url.URL{"one": backend(t, "one"), "two": backend(t, "two")})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, target, host string
		header               map[string]string
		want                 string
	}{
		{"POST", "/a", "", nil, "one"},
		{"GET", "/a", "", nil, "two"},
		{"GET", "/b?q", "", nil, "one"},
		{"GET", "/b?q=anything", "", nil, "one"},
		{"GET", "/b?r=1", "", nil, "two"},
		{"GET", "/c?q=x", "", nil, "one"},
		{"GET", "/c?q=y", "", nil, "one"},
		{"GET", "/c?q=xy", "", nil, "two"},
		{"GET", "/c?q=y&q=x", "", nil, "one"},
		{"GET", "/c?q=z&q=x", "", nil, "two"}, // the first value counts
		{"GET", "/d?q=1", "", map[string]string{"X-Region": "US"}, "one"},
		{"GET", "/d?q=2", "", map[string]string{"X-Region": "us"}, "two"},
		{"GET", "/d?q=1", "", nil, "two"},
		{"GET", "/e", "one.example.com:443", map[string]string{"X-Any": ""}, "one"},
		{"GET", "/e", "two.example.com", map[string]string{"X-Any": "1"}, "two"},
		{"GET", "/e", "one.example.com", nil, "two"},
		{"GET", "/f", "", nil, "refused Forbidden"},
	} {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		if tc.host != "" {
			req.Host = tc.host
		}
		for k, v := range tc.header {
			req.Header.Set(k, v)
		}
		if got := decided(router, req); got != tc.want {
			t.Errorf("%s %s %s %v: routed to %q, want %q", tc.method, tc.target, tc.host, tc.header, got, tc.want)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/f", nil))
	if body, _ := io.ReadAll(rec.Body); rec.Code != http.StatusForbidden || strings.HasPrefix(string(body), "two") {
		t.Errorf("/f: %d %q, want the router's 403", rec.Code, body)
	}
}

func TestRouterRefusesARuleItCannotHonour(t *testing.T) {
	services := map[string]*url.URL{"one": {Scheme: "http", Host: "one"}}
	for _, config := range []string{
		`{"rewrites": [{"source": "/a", "destination": "/b"}]}`,
		`{"rewrites": [{"source": "/a", "destination": {}}]}`,
		`{"rewrites": [{"source": "/a", "destination": {"service": "one", "status": 404}}]}`,
		`{"rewrites": [{"source": "/a", "destination": {"status": 302}}]}`,
		`{"rewrites": [{"source": "/a", "methods": [""], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "cookie", "key": "c"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "header", "value": "x"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "query", "key": "q", "value": "("}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "host"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "bearer_project", "value": "x"}], "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "header", "key": "h", "value": {"eq": "x"}}], "destination": {"service": "one"}}]}`,
		`{"dropRequestHeaders": ["*"], "rewrites": []}`,
		`{"dropRequestHeaders": ["X-*-a"], "rewrites": []}`,
		`{"keepRequestHeaders": ["X-*"], "rewrites": []}`,
	} {
		if _, err := newRouter([]byte(config), services); err == nil {
			t.Errorf("%s: loaded, want an error", config)
		}
	}
}

func TestURLMapRefusesWhatOnlyTheRouterHonours(t *testing.T) {
	backends := map[string]string{"one": "one"}
	for _, config := range []string{
		`{"rewrites": [{"source": "/a", "methods": ["POST"], "destination": {"service": "one"}}, {"source": "/(.*)", "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "has": [{"type": "query", "key": "q"}], "destination": {"service": "one"}}, {"source": "/(.*)", "destination": {"service": "one"}}]}`,
		`{"rewrites": [{"source": "/a", "destination": {"status": 404}}, {"source": "/(.*)", "destination": {"service": "one"}}]}`,
		`{"dropRequestHeaders": ["X-A"], "rewrites": [{"source": "/(.*)", "destination": {"service": "one"}}]}`,
	} {
		if _, err := buildURLMap([]byte(config), backends); err == nil {
			t.Errorf("%s: translated, want an error", config)
		}
	}
}

// decided is where the router sends req: a service, "refused <status>", or
// "none".
func decided(r *Router, req *http.Request) string {
	rule := r.route(req)
	switch {
	case rule == nil:
		return "none"
	case rule.status != 0:
		return "refused " + http.StatusText(rule.status)
	}
	return rule.service
}
