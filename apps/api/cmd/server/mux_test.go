package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/sdk/resource"

	"github.com/zitadel/nextgen/internal/api"
	oasapi "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/instrumentation/zotel"
	"github.com/zitadel/nextgen/internal/jobs"
	"github.com/zitadel/nextgen/internal/mcp"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/securityheaders"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/staticui/console"
	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
)

// The mux's routing table is a cross-surface contract: the embedded console is
// built against the paths it mounts, and nothing in a TypeScript build fails
// when they disagree. The console shipped calling `/api/*` — a path this mux
// had never served — because that disagreement had no test on either side.
//
// These cases pin the whole table, including the fallthrough: whatever is not
// one of the named mounts reaches the API's root alias with its path intact.
// Add a mount here when you add one to buildHTTPMux.

// apiDouble stands in for a generated server: it routes as one, through a
// real server on UnimplementedHandler, and hands the request to serve.
type apiDouble struct {
	*oasapi.Server
	serve http.HandlerFunc
}

func (d apiDouble) ServeHTTP(w http.ResponseWriter, r *http.Request) { d.serve(w, r) }

// doubleServers are the API's mounts as doubles that route as the real
// servers do, each handing its requests to serve with its mount's name.
func doubleServers(t *testing.T, serve func(mount string) http.HandlerFunc) api.Servers {
	t.Helper()
	servers, err := api.NewServers(oasapi.UnimplementedHandler{}, api.NewSecurityHandler(nil))
	require.NoError(t, err)
	double := func(server api.Router, mount string) api.Router {
		return apiDouble{Server: server.(*oasapi.Server), serve: serve(mount)}
	}
	return api.Servers{
		API:       double(servers.API, "api"),
		Probes:    double(servers.Probes, "probes"),
		Root:      double(servers.Root, "root"),
		Placement: servers.Placement,
	}
}

// echo reports the mount that served a request and the path it received, so
// a case can tell the mounts apart and catch a rewrite on the way.
func echo(mount string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Handler", mount)
		w.Header().Set("X-Test-Path", r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	}
}

// serveTheSourceConsole has the mux serve the console's source page in place
// of its build: Vite copies the page's inline script into the build as it is,
// so the policies match, and the cases test routing and headers, not the
// build. The server's tests compile without the console (-tags noconsole), so
// they wait for no console build. The swap is the package's, so a case that
// makes it does not run in parallel.
func serveTheSourceConsole(t *testing.T) {
	t.Helper()
	index, err := os.ReadFile(filepath.Join("..", "..", "..", "console", "index.html"))
	require.NoError(t, err)
	embedded := embeddedConsole
	embeddedConsole = func(prefix string) (http.Handler, error) {
		return console.HandlerFor(prefix, fstest.MapFS{"index.html": {Data: index}})
	}
	t.Cleanup(func() { embeddedConsole = embedded })
}

func idpCallbackEcho() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Test-Handler", "idp-callback")
		w.WriteHeader(http.StatusTeapot)
	})
}

func newTestMux(t *testing.T, cfg ServerConfig) http.Handler {
	t.Helper()
	mux, err := buildHTTPMux(cfg, idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil),
		nil, nil, nil, nil)
	require.NoError(t, err)
	return mux
}

func uiConfig(consoleEnabled bool) ServerConfig {
	return ServerConfig{
		ConsoleEnabled: consoleEnabled,
		ConsolePath:    "/ui/console",
	}
}

func get(t *testing.T, mux http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	return serve(t, mux, http.MethodGet, path)
}

func serve(t *testing.T, mux http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestBuildHTTPMuxServesTheConsoleBesideTheAPI(t *testing.T) {
	serveTheSourceConsole(t)
	mux := newTestMux(t, uiConfig(true))

	rec := get(t, mux, "/ui/console/")
	assert.Equal(t, http.StatusOK, rec.Code, "the console should be served by its static handler")
	assert.Empty(t, rec.Header().Get("X-Test-Handler"), "the console must not reach the API")

	// The server serves no login page of its own: the customer's app does.
	assert.Equal(t, "root", get(t, mux, "/ui/login/").Header().Get("X-Test-Handler"))

	rec = get(t, mux, consoleRuntimePath)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"mode":"standalone","console_project_id":"proj_first","oauth_enabled":false}`, rec.Body.String())
}

// The API answers under /api/v1, and until 1.0.0 at the root, where a
// response for an operation says it is deprecated (ADR 077). The probes
// answer at the root for good. No path is rewritten on the way. `/api/flow` is the base the embedded console once
// called: under no prefix the API serves, it is no operation of the root
// alias either, and stays a 404.
func TestBuildHTTPMuxRoutesThePrefixTheProbesAndTheRootAlias(t *testing.T) {
	serveTheSourceConsole(t)
	mux := newTestMux(t, uiConfig(true))

	for _, tt := range []struct {
		method, path, mount string
		deprecated          bool
		reaches             string // the path the mount receives, when not path
	}{
		{method: http.MethodGet, path: "/api/v1/projects/proj_local_1/users/me", mount: "api"},
		{method: http.MethodPost, path: "/api/v1/projects/proj_local_1/flows", mount: "api"},
		{method: http.MethodGet, path: "/api/v1/platform/users/me/projects", mount: "api"},
		{method: http.MethodGet, path: "/api/v1/projects/proj_local_1/flow_definitions", mount: "api"},
		{method: http.MethodGet, path: "/api/v1/livez", mount: "api"},
		{method: http.MethodGet, path: "/api/v1", mount: "api"},
		{method: http.MethodGet, path: "/api/v1/", mount: "api"},
		{method: http.MethodGet, path: "/api/v1/nope", mount: "api"},
		{method: http.MethodOptions, path: "/api/v1/projects/proj_local_1/users/me", mount: "api"},

		{method: http.MethodGet, path: "/livez", mount: "probes"},
		{method: http.MethodGet, path: "/readyz", mount: "probes"},
		{method: http.MethodPost, path: "/livez", mount: "probes"},

		{method: http.MethodGet, path: "/projects/proj_local_1/users/me", mount: "root", deprecated: true},
		{method: http.MethodPost, path: "/projects/proj_local_1/flows", mount: "root", deprecated: true},
		{method: http.MethodGet, path: "/projects/proj_local_1/sessions/me", mount: "root", deprecated: true},
		{method: http.MethodOptions, path: "/projects/proj_local_1/users/me", mount: "root"},
		{method: http.MethodPost, path: "/projects/proj_local_1/sessions/me/csrf", mount: "root"},
		// The paths before the project moved into them are no operation.
		{method: http.MethodGet, path: "/users/me", mount: "root"},
		{method: http.MethodPost, path: "/flow", mount: "root"},
		{method: http.MethodGet, path: "/nope", mount: "root"},
		{method: http.MethodGet, path: "/livez/", mount: "root"},
		{method: http.MethodGet, path: "/api/flow", mount: "root"},
		{method: http.MethodGet, path: "/api/v2/projects/proj_local_1/users/me", mount: "root"},
		// With oauth.enabled off, the OAuth server's paths are nobody's.
		{method: http.MethodGet, path: "/.well-known/oauth-authorization-server/oauth/proj_123", mount: "root"},
		{method: http.MethodGet, path: "/oauth/proj_123/.well-known/openid-configuration", mount: "root"},
		{method: http.MethodPost, path: "/oauth/proj_123/token", mount: "root"},
	} {
		name := tt.method + " " + tt.path
		rec := serve(t, mux, tt.method, tt.path)
		assert.Equal(t, tt.mount, rec.Header().Get("X-Test-Handler"), name)
		if tt.reaches == "" {
			assert.Equal(t, tt.path, rec.Header().Get("X-Test-Path"), "%s must reach its mount unrewritten", name)
		} else {
			assert.Equal(t, tt.reaches, rec.Header().Get("X-Test-Path"), name)
		}
		assert.Equal(t, tt.deprecated, rec.Header().Get("Deprecation") != "", "%s: Deprecation", name)
	}
}

// denyAll admits no origin as an issuer and notEnabled has OAuth off for
// every project: the OAuth server with nothing behind it.
type (
	denyAll    struct{}
	notEnabled struct{}
)

func (denyAll) Admit(context.Context, string, string) error { return domain.ErrOriginNotFound() }
func (notEnabled) Get(context.Context, oauth.Issuer) (oauth.Settings, error) {
	return oauth.Settings{}, nil
}

// noKeys is a project without signing keys, as an unknown project is.
type noKeys struct{}

func (noKeys) GetProjectPublicSigningKeys(context.Context, string, domain.SigningKeyPurpose) ([]jose.JSONWebKey, error) {
	return nil, nil
}

// With oauth.enabled, the OAuth server takes the well-known metadata paths
// and the endpoints under its prefix ahead of the API's root alias, through
// the request ID and logging chain only: a client's request carries no CSRF
// token or session. Every other path stays with the mounts above.
func TestBuildHTTPMuxMountsTheOAuthServer(t *testing.T) {
	publicBase, err := url.Parse("https://api.example.com")
	require.NoError(t, err)
	handlers := oauth.New(oauth.Config{PublicBase: publicBase, Admission: denyAll{}, Settings: notEnabled{}, SigningKeys: noKeys{}})
	mux, err := buildHTTPMux(uiConfig(false), idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil),
		nil, nil, nil, handlers)
	require.NoError(t, err)

	for _, tt := range []struct {
		method, path string
		status       int
	}{
		{method: http.MethodGet, path: "/.well-known/oauth-authorization-server/oauth/proj_123", status: http.StatusNotFound},
		{method: http.MethodGet, path: "/.well-known/openid-configuration/oauth/proj_123", status: http.StatusNotFound},
		{method: http.MethodGet, path: "/oauth/proj_123/.well-known/openid-configuration", status: http.StatusNotFound},
		{method: http.MethodGet, path: "/oauth/.well-known/openid-configuration", status: http.StatusNotFound},
		{method: http.MethodPost, path: "/oauth/proj_123/token", status: http.StatusBadRequest},
		{method: http.MethodGet, path: "/oauth/proj_123/jwks", status: http.StatusNotFound},
	} {
		name := tt.method + " " + tt.path
		rec := serve(t, mux, tt.method, tt.path)
		assert.Equal(t, tt.status, rec.Code, name)
		assert.Empty(t, rec.Header().Get("X-Test-Handler"), "%s must not reach the API", name)
		assert.Contains(t, rec.Body.String(), `"error":`, "%s: the OAuth server's error body", name)
		assert.NotEmpty(t, rec.Header().Get("X-Request-Id"), "%s: the request ID chain", name)
	}
	for _, path := range []string{"/oauth-not", "/users/me", "/nope"} {
		assert.Equal(t, "root", get(t, mux, path).Header().Get("X-Test-Handler"), path)
	}
}

// The MCP endpoint takes its path under the API's prefix, ahead of the API's
// catch-all there and behind the request ID chain; with mcp.enabled off the
// path is the API's, which knows no such operation. The root has no MCP path.
// A request without a credential is challenged before anything is checked.
func TestBuildHTTPMuxMountsTheMCPEndpoint(t *testing.T) {
	resolver := staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil)
	mounted, err := buildHTTPMux(uiConfig(false), idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		resolver, nil, nil, nil, nil, mountMCP(api.NewSecurityHandler(nil), nil))
	require.NoError(t, err)
	unmounted, err := buildHTTPMux(uiConfig(false), idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		resolver, nil, nil, nil, nil)
	require.NoError(t, err)

	rec := serve(t, mounted, http.MethodPost, mcp.Path)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
	assert.Empty(t, rec.Header().Get("X-Test-Handler"), "the endpoint answers, not the API")
	assert.NotEmpty(t, rec.Header().Get("X-Request-Id"), "the request ID chain")

	assert.Equal(t, "/api/v1/mcp", mcp.Path, "the path clients store in their configuration")
	assert.Equal(t, "api", serve(t, unmounted, http.MethodPost, mcp.Path).Header().Get("X-Test-Handler"))
	assert.Equal(t, "api", get(t, mounted, mcp.Path+"-not").Header().Get("X-Test-Handler"))
	assert.Equal(t, "root", serve(t, mounted, http.MethodPost, "/mcp").Header().Get("X-Test-Handler"))

	// The URLs below the endpoint that choose its tool sets are its own, and
	// one its grammar has no place for is its refusal, not the API's.
	sets := serve(t, mounted, http.MethodPost, mcp.Path+"/x/users/readonly")
	assert.Equal(t, http.StatusUnauthorized, sets.Code)
	assert.Empty(t, sets.Header().Get("X-Test-Handler"))
	stray := get(t, mounted, mcp.Path+"/x")
	assert.Equal(t, http.StatusNotFound, stray.Code)
	assert.Empty(t, stray.Header().Get("X-Test-Handler"))
}

func TestBuildHTTPMuxServesPrometheusMetricsOnlyWhenMounted(t *testing.T) {
	provider, scrape, err := zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{Type: zotel.ExporterTypePrometheus}, nil, resource.Empty())
	require.NoError(t, err)
	counter, err := provider.Meter("test").Int64Counter("mux.requests")
	require.NoError(t, err)
	counter.Add(t.Context(), 2)
	resolver := staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil)
	mounted, err := buildHTTPMux(uiConfig(false), idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		resolver, nil, nil, nil, nil, mountMetrics(scrape))
	require.NoError(t, err)
	unmounted := newTestMux(t, uiConfig(false))

	rec := get(t, mounted, "/metrics")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "mux_requests_total 2")
	assert.Empty(t, rec.Header().Get("X-Test-Handler"), "the scrape answers, not the API")

	assert.Equal(t, "root", get(t, unmounted, "/metrics").Header().Get("X-Test-Handler"), "without the Prometheus exporter /metrics is not the server's")
	assert.Equal(t, "root", serve(t, mounted, http.MethodPost, "/metrics").Header().Get("X-Test-Handler"))
}

// With something signing tokens for it, the MCP endpoint names its metadata in
// its challenge and serves it at a path of its own, ahead of the OAuth
// server's well-known subtree. Without, the path is not the endpoint's.
func TestBuildHTTPMuxServesTheMCPEndpointsMetadata(t *testing.T) {
	publicBase, err := url.Parse("https://api.example.com")
	require.NoError(t, err)
	handlers := oauth.New(oauth.Config{PublicBase: publicBase, Admission: denyAll{}, Settings: notEnabled{}, SigningKeys: noKeys{}})
	resolver := staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil)
	discovery := &mcp.Discovery{
		Resource:             "https://api.example.com" + mcp.Path,
		MetadataURL:          "https://api.example.com" + mcp.MetadataPath,
		AuthorizationServers: []string{oauth.PlatformIssuer(publicBase)},
		Scopes:               func() ([]string, error) { return []string{"user.read"}, nil },
	}
	discovering, err := buildHTTPMux(uiConfig(false), idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		resolver, nil, nil, nil, handlers, mountMCP(api.NewSecurityHandler(nil), discovery))
	require.NoError(t, err)
	silent, err := buildHTTPMux(uiConfig(false), idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		resolver, nil, nil, nil, nil, mountMCP(api.NewSecurityHandler(nil), nil))
	require.NoError(t, err)

	challenged := serve(t, discovering, http.MethodPost, mcp.Path)
	assert.Equal(t, http.StatusUnauthorized, challenged.Code)
	assert.Equal(t, `Bearer resource_metadata="https://api.example.com/.well-known/oauth-protected-resource/api/v1/mcp"`,
		challenged.Header().Get("WWW-Authenticate"))

	metadata := get(t, discovering, mcp.MetadataPath)
	require.Equal(t, http.StatusOK, metadata.Code, metadata.Body.String())
	assert.JSONEq(t, `{
		"resource": "https://api.example.com/api/v1/mcp",
		"authorization_servers": ["https://api.example.com/oauth"],
		"scopes_supported": ["user.read"],
		"bearer_methods_supported": ["header"],
		"dpop_signing_alg_values_supported": ["ES256", "EdDSA"]
	}`, metadata.Body.String())
	assert.NotEmpty(t, metadata.Header().Get("X-Request-Id"), "the request ID chain")

	// A URL below the endpoint is a resource of its own: its challenge and
	// its metadata name it (RFC 9728 §3.3).
	narrowed := serve(t, discovering, http.MethodPost, mcp.Path+"/readonly")
	assert.Equal(t, `Bearer resource_metadata="https://api.example.com/.well-known/oauth-protected-resource/api/v1/mcp/readonly"`,
		narrowed.Header().Get("WWW-Authenticate"))
	below := get(t, discovering, mcp.MetadataPath+"/readonly")
	require.Equal(t, http.StatusOK, below.Code, below.Body.String())
	assert.Contains(t, below.Body.String(), `"resource":"https://api.example.com/api/v1/mcp/readonly"`)

	assert.Equal(t, "root", get(t, silent, mcp.MetadataPath).Header().Get("X-Test-Handler"))
}

// The IdP callback is mounted per connection ahead of the API catch-all: the
// provider redirects the browser to it, so it must exist whatever UI surfaces
// are on. Both spellings are served: the prefixed path when the instance is
// the browser origin, the stripped one as a scaffolded app's SDK proxy
// forwards it.
func TestBuildHTTPMuxMountsTheIDPCallback(t *testing.T) {
	mux := newTestMux(t, uiConfig(false))

	for _, path := range []string{
		api.IDPCallbackPath("google"), api.IDPCallbackUpstreamPath("google"),
		api.IDPProjectCallbackPath("proj_local_01J", "google"), api.IDPProjectCallbackUpstreamPath("proj_local_01J", "google"),
	} {
		rec := get(t, mux, path+"?state=s&code=c")
		assert.Equal(t, "idp-callback", rec.Header().Get("X-Test-Handler"), path)
		assert.Empty(t, rec.Header().Get("Deprecation"), path)
		// A longer path is not the callback and stays with the API namespace.
		assert.Equal(t, "root", get(t, mux, path+"/x").Header().Get("X-Test-Handler"), path)
	}
}

// The shared callback that preceded the per-connection routes is not mounted:
// a callback that names no connection is the shape the mix-up attack relies on
// (RFC 9700 §4.4). It falls through to the API, which does not process it.
func TestBuildHTTPMuxServesNoSharedIDPCallback(t *testing.T) {
	mux := newTestMux(t, uiConfig(false))

	for _, path := range []string{"/__nextgen/idp/callback", "/idp/callback"} {
		assert.Equal(t, "root", get(t, mux, path+"?state=s&code=c").Header().Get("X-Test-Handler"), path)
	}
}

// slugRecorder is the callback's service half, recording what the handler
// read from the request.
type slugRecorder struct{ in service.FlowSSOCallbackInput }

func (s *slugRecorder) Process(_ context.Context, in service.FlowSSOCallbackInput) (service.FlowSSOCallbackOutput, error) {
	s.in = in
	return service.FlowSSOCallbackOutput{ReturnTarget: "https://app.example.com/login"}, nil
}

// The real handler behind the production chain: a middleware that rebuilt the
// request would drop the path wildcard, and every callback would then fail the
// connection check.
func TestBuildHTTPMuxHandsTheCallbackItsConnectionSlug(t *testing.T) {
	for _, path := range []string{
		api.IDPCallbackPath("google"), api.IDPCallbackUpstreamPath("google"),
		api.IDPProjectCallbackPath("proj_local_01J", "google"), api.IDPProjectCallbackUpstreamPath("proj_local_01J", "google"),
	} {
		recorder := &slugRecorder{}
		mux, err := buildHTTPMux(uiConfig(false), idgen.NewULID(), doubleServers(t, echo), api.NewIDPCallbackHandler(recorder),
			staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil),
			nil, nil, nil, nil)
		require.NoError(t, err)

		rec := get(t, mux, path+"?state=s&code=c")
		require.Equal(t, http.StatusSeeOther, rec.Code, path)
		assert.Equal(t, "google", recorder.in.ConnectionSlug, path)
	}
}

// A console served elsewhere still discovers its project from this server:
// the hosted cloud runs the console as a service of its own, and the console's
// dev server proxies the document. So a deployment with its own console off
// must still serve it.
func TestBuildHTTPMuxServesRuntimeDocumentWithTheConsoleOff(t *testing.T) {
	mux := newTestMux(t, uiConfig(false))

	rec := get(t, mux, consoleRuntimePath)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("X-Test-Handler"), "runtime document must not fall through to the API")
	assert.JSONEq(t, `{"mode":"standalone","console_project_id":"proj_first","oauth_enabled":false}`, rec.Body.String())

	// With the console off, its prefix is not a mount at all.
	assert.Equal(t, "root", get(t, mux, "/ui/console/").Header().Get("X-Test-Handler"))
}

// The event retention trigger is a mount only when a scheduler outside the
// process runs the purge; otherwise its path is the API's like any other. It
// takes the request ID the proxy sent, so the scheduler's log and the
// server's lines name the same run.
func TestBuildHTTPMuxMountsTheRetentionTriggerOnlyWhenGiven(t *testing.T) {
	cfg := ServerConfig{RequestIDHeader: "x-vercel-id"}
	trigger := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Test-Handler", "retention-trigger")
	})
	mux, err := buildHTTPMux(cfg, idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil),
		nil, trigger, nil, nil)
	require.NoError(t, err)

	r := httptest.NewRequest(http.MethodGet, audit.RetentionTriggerPath, nil)
	r.Header.Set("x-vercel-id", "fra1::2vxlh-1792820352212-3ce3eb4ad630")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	assert.Equal(t, "retention-trigger", rec.Header().Get("X-Test-Handler"))
	assert.Equal(t, "req_2vxlh-1792820352212-3ce3eb4ad630", rec.Header().Get("X-Request-Id"))
	// A longer path is not the trigger and stays with the API's root alias.
	assert.Equal(t, "root", get(t, mux, audit.RetentionTriggerPath+"/x").Header().Get("X-Test-Handler"))

	assert.Equal(t, "root", get(t, newTestMux(t, cfg), audit.RetentionTriggerPath).Header().Get("X-Test-Handler"),
		"without a trigger the path falls through to the API's root alias")
}

// The jobs Cron drain is a mount only when jobs.trigger_secret is set;
// otherwise its path falls through to the API like retention's.
func TestBuildHTTPMuxMountsTheJobsTriggerOnlyWhenGiven(t *testing.T) {
	cfg := ServerConfig{RequestIDHeader: "x-vercel-id"}
	trigger := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Test-Handler", "jobs-trigger")
	})
	mux, err := buildHTTPMux(cfg, idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil),
		nil, nil, trigger, nil)
	require.NoError(t, err)

	r := httptest.NewRequest(http.MethodGet, jobs.TriggerPath, nil)
	r.Header.Set("x-vercel-id", "fra1::2vxlh-1792820352212-3ce3eb4ad630")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	assert.Equal(t, "jobs-trigger", rec.Header().Get("X-Test-Handler"))
	assert.Equal(t, "req_2vxlh-1792820352212-3ce3eb4ad630", rec.Header().Get("X-Request-Id"))
	assert.Equal(t, "root", get(t, mux, jobs.TriggerPath+"/x").Header().Get("X-Test-Handler"))

	assert.Equal(t, "root", get(t, newTestMux(t, cfg), jobs.TriggerPath).Header().Get("X-Test-Handler"),
		"without a trigger the path falls through to the API's root alias")
}

// A token sent with a DPoP proof is read where a handler asks which key it is
// bound to, the API and the MCP endpoint. Every other handler sees the header
// the client sent, so none takes such a token for a bearer token by mistake.
func TestBuildHTTPMuxReadsProofsOnlyWhereATokenIsChecked(t *testing.T) {
	seen := func(mount string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Test-Handler", mount)
			w.Header().Set("X-Test-Authorization", r.Header.Get("Authorization"))
		}
	}
	servers := doubleServers(t, seen)
	servers.Proofs = dpop.Middleware(&url.URL{Scheme: "https", Host: "api.example.com"}, time.Minute)
	mux, err := buildHTTPMux(uiConfig(false), idgen.NewULID(), servers, idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil),
		nil, seen("retention"), seen("jobs"), nil,
		mountMCP(api.NewSecurityHandler(nil), &mcp.Discovery{MetadataURL: "https://api.example.com" + mcp.MetadataPath}))
	require.NoError(t, err)
	send := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.Header.Set("Authorization", "DPoP the-token")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec
	}

	for path, want := range map[string][2]string{
		"/api/v1/users/me":         {"api", "Bearer the-token"},
		"/users/me":                {"root", "Bearer the-token"},
		audit.RetentionTriggerPath: {"retention", "DPoP the-token"},
		jobs.TriggerPath:           {"jobs", "DPoP the-token"},
	} {
		got := send(path).Header()
		assert.Equal(t, want, [2]string{got.Get("X-Test-Handler"), got.Get("X-Test-Authorization")}, path)
	}
	for _, path := range []string{mcp.Path, mcp.Path + "/x/users"} {
		rec := send(path)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, path)
		assert.Contains(t, strings.Join(rec.Header().Values("WWW-Authenticate"), "\n"), `DPoP error="invalid_dpop_proof"`, path)
	}
}

// checkSessionCSRF refuses every cookie-authenticated request that did not pass
// through api.WithCSRFRequest, so a mux without it would lock the Console out;
// pinned here, on every mount, so a refactor of the chain cannot drop it
// unnoticed.
func TestBuildHTTPMuxRecordsCSRFRequestState(t *testing.T) {
	t.Parallel()
	recorded := map[string]bool{}
	mux, err := buildHTTPMux(uiConfig(false), idgen.NewULID(),
		doubleServers(t, func(mount string) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				recorded[mount] = api.CSRFRequestRecorded(r.Context())
				w.WriteHeader(http.StatusTeapot)
			}
		}),
		idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil),
		nil, nil, nil, nil)
	require.NoError(t, err)

	for _, path := range []string{"/api/v1/teams", "/teams", "/livez"} {
		rec := serve(t, mux, http.MethodPost, path)
		require.Equal(t, http.StatusTeapot, rec.Code, "%s must reach the API", path)
	}
	assert.Equal(t, map[string]bool{"api": true, "root": true, "probes": true}, recorded,
		"api.WithCSRFRequest must wrap every mount of the API")
}

// The generated reader knows only __Host-zitadel_session. A browser on a
// loopback http server holds zitadel_session, which reaches it only through
// api.WithLoopbackSessionCookie, and only after api.WithRequestHostMiddleware
// has said the request is loopback http; pinned so neither can drop out of
// the chain or swap places unnoticed.
func TestBuildHTTPMuxHandsTheAPITheLoopbackSessionCookie(t *testing.T) {
	t.Parallel()
	var found string
	mux, err := buildHTTPMux(uiConfig(false), idgen.NewULID(),
		doubleServers(t, func(string) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				found = ""
				if cookie, err := r.Cookie("__Host-zitadel_session"); err == nil {
					found = cookie.Value
				}
				w.WriteHeader(http.StatusTeapot)
			}
		}),
		idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil),
		nil, nil, nil, nil)
	require.NoError(t, err)

	// Under the prefix and at the root alias (ADR 077).
	for _, path := range []string{"/api/v1/sessions/me", "/sessions/me"} {
		loopback := httptest.NewRequest(http.MethodGet, "http://localhost:8080"+path, nil)
		loopback.Header.Set("Cookie", "zitadel_session=tok")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, loopback)
		require.Equal(t, http.StatusTeapot, rec.Code, "%s must reach the API handler", path)
		assert.Equal(t, "tok", found, "loopback http hands the API the loopback cookie at %s", path)

		forwarded := httptest.NewRequest(http.MethodGet, "http://localhost:8080"+path, nil)
		forwarded.Header.Set("X-Forwarded-Proto", "https")
		forwarded.Header.Set("Cookie", "zitadel_session=tok")
		mux.ServeHTTP(httptest.NewRecorder(), forwarded)
		assert.Empty(t, found, "https leaves the loopback cookie unread at %s", path)
	}
}

// The flow handlers read the browser's cookies only through
// api.WithFlowCookies and api.WithBrowserSessionCookie: a chain without the
// first refuses every flow but a new one, and without the second a signed-in
// browser always gets the login page. The session cookie is read after
// api.WithLoopbackSessionCookie gave a loopback cookie its canonical name.
// Pinned so neither can drop out of the chain or move above it unnoticed.
func TestBuildHTTPMuxHandsTheFlowsTheBrowsersCookies(t *testing.T) {
	t.Parallel()
	var flow, session string
	mux, err := buildHTTPMux(uiConfig(false), idgen.NewULID(),
		doubleServers(t, func(string) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				flow, session = api.FlowCookie(r.Context(), "flow_1"), api.BrowserSessionCookie(r.Context())
				w.WriteHeader(http.StatusTeapot)
			}
		}),
		idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil),
		nil, nil, nil, nil)
	require.NoError(t, err)

	// Under the prefix and at the root alias (ADR 077).
	for _, path := range []string{"/api/v1/flows", "/flows"} {
		flow, session = "", ""
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8080"+path, nil)
		req.Header.Set("Cookie", api.FlowCookieName("flow_1")+"=sealed; zitadel_session=tok")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		require.Equal(t, http.StatusTeapot, rec.Code, "%s must reach the API handler", path)
		assert.Equal(t, "sealed", flow, "the flow's cookie reaches the handler at %s", path)
		assert.Equal(t, "tok", session, "the loopback session cookie reaches the handler at %s", path)
	}
}

// Every response carries the security headers, and each surface its own
// policy: the console the pair its page needs, everything else the policy of
// a response that is no page.
func TestBuildHTTPMuxSendsTheSecurityHeaders(t *testing.T) {
	serveTheSourceConsole(t)
	mux := newTestMux(t, uiConfig(true))

	for _, path := range []string{"/ui/console/", "/ui/console/assets/missing.js", "/api/v1/users", "/users", consoleRuntimePath} {
		header := get(t, mux, path).Header()
		assert.Equal(t, "nosniff", header.Get("X-Content-Type-Options"), path)
		assert.Equal(t, "strict-origin-when-cross-origin", header.Get("Referrer-Policy"), path)
		assert.Equal(t, "DENY", header.Get("X-Frame-Options"), path)
		assert.Contains(t, header.Get(securityheaders.PolicyHeader), "frame-ancestors 'none'", path)
	}

	console := get(t, mux, "/ui/console/").Header()
	assert.Contains(t, console.Get(securityheaders.PolicyHeader), "script-src 'self' 'sha256-")
	assert.Contains(t, console.Get(securityheaders.ReportOnlyPolicyHeader), "default-src 'self'")
	api := get(t, mux, "/users").Header()
	assert.Equal(t, "default-src 'none'; frame-ancestors 'none'", api.Get(securityheaders.PolicyHeader))
	assert.Empty(t, api.Get(securityheaders.ReportOnlyPolicyHeader))
}

// Browsers post policy violations without a session or the CSRF token, so
// the report path is a mount of its own, ahead of the API.
func TestBuildHTTPMuxTakesPolicyReports(t *testing.T) {
	mux := newTestMux(t, uiConfig(false))

	r := httptest.NewRequest(http.MethodPost, securityheaders.ReportPath,
		strings.NewReader(`{"csp-report":{"effective-directive":"script-src-elem","blocked-uri":"inline"}}`))
	r.Header.Set("Content-Type", "application/csp-report")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Header().Get("X-Test-Handler"))
}

// The runtime document is served behind the request chain: a request gets an
// id and a request line, which the error line of a failed resolve joins.
func TestBuildHTTPMuxLogsTheConsoleRuntimeRequest(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	ctx := zlog.WithLoggingContext(t.Context(), slog.New(slog.NewJSONHandler(&logs, nil)))
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, consoleRuntimePath, nil)
	rec := httptest.NewRecorder()

	newTestMux(t, uiConfig(false)).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var record map[string]any
	require.NoError(t, json.Unmarshal(logs.Bytes(), &record), "one line: %q", logs.String())
	assert.Regexp(t, "^GET "+regexp.QuoteMeta(consoleRuntimePath)+" 200 ", record["msg"])
	assert.NotEmpty(t, record["request_id"])
	assert.Equal(t, consoleRuntimePath, record["url.path"])
	assert.Equal(t, consoleRuntimePath, record["http.route"], "the route the mux matched")
	assert.EqualValues(t, http.StatusOK, record["http.response.status_code"])
}

// The platform issuer's login is the Console's sign-in page on the public
// base's origin, under whatever prefixes the base and the Console carry.
func TestPlatformLoginPath(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		publicBase  string
		consolePath string
		want        string
	}{
		{publicBase: "https://zitadel.example", consolePath: "/ui/console", want: "/ui/console/login"},
		{publicBase: "https://zitadel.example/", consolePath: "/console/", want: "/console/login"},
		{publicBase: "https://example.com/zitadel", consolePath: "/ui/console", want: "/zitadel/ui/console/login"},
		{publicBase: "https://zitadel.example", consolePath: "/", want: "/login"},
	} {
		base, err := url.Parse(tt.publicBase)
		require.NoError(t, err)
		assert.Equal(t, tt.want, platformLoginPath(base, tt.consolePath), tt.publicBase+" "+tt.consolePath)
	}
}
