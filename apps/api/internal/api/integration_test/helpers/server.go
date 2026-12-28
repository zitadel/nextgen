//go:build postgres_integration || sqlite_integration

package helpers

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/api"
	generated "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	"go.opentelemetry.io/otel"
)

// serverLog is a concurrency-safe sink for the test server's request logs.
type serverLog struct {
	mutex sync.Mutex
	buf   bytes.Buffer
}

func (l *serverLog) Write(p []byte) (int, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.buf.Write(p)
}

// ServerLog is everything the server under test has logged so far. Tests use
// it above all negatively: a secret, a code or a state in here is a leak.
func (h *Harness) ServerLog() string {
	h.serverLog.mutex.Lock()
	defer h.serverLog.mutex.Unlock()
	return h.serverLog.buf.String()
}

func (h *Harness) EnsureTestServer(t testing.TB) *httptest.Server {
	t.Helper()
	h.testServer.mutex.Lock()
	defer h.testServer.mutex.Unlock()

	if h.testServer.value == nil {
		h.testServer.value = h.newTestServer(t, h.EnsureAPIServers(t))
	}
	return h.testServer.value
}

// NewTestServerWith is a test server like EnsureTestServer's whose API
// authenticates with security, closed when t ends: a test that compares
// how two security handlers answer the same request mounts one for each.
func (h *Harness) NewTestServerWith(t testing.TB, security *api.SecurityHandler) *httptest.Server {
	t.Helper()
	server := h.newTestServer(t, h.newAPIServers(t, security))
	t.Cleanup(server.Close)
	return server
}

// newTestServer mounts servers as the production mux does.
func (h *Harness) newTestServer(t testing.TB, servers api.Servers) *httptest.Server {
	t.Helper()
	callback := h.withServerLog(api.NewIDPCallbackHandler(service.NewFlowSSOCallback(
		h.EnsureIDPConnectionService(t),
		h.EnsureAuthAttemptService(t),
		h.EnsureKeyService(t),
		h.EnsureVariableService(t),
		h.EnsureHttpClient(t),
	)).WithCell(domain.DefaultCellID))
	// The same paths as the production mux (buildHTTPMux), not its
	// middleware chain: the callback on its spellings with and without the
	// project (ADR 103 §12), then the API's
	// mounts (prefix, OpenAPI document, probes and root alias). Only the
	// API's chain is checked against the spec: the callback and the
	// document are no operations.
	mux := http.NewServeMux()
	mux.Handle(api.IDPCallbackPattern, callback)
	mux.Handle(api.IDPCallbackUpstreamPattern, callback)
	mux.Handle(api.IDPProjectCallbackPattern, callback)
	mux.Handle(api.IDPProjectCallbackUpstreamPattern, callback)
	servers.Proofs = func(next http.Handler) http.Handler { return WithProofs(t, next) }
	api.MountAPI(mux, func(next http.Handler) http.Handler {
		return h.SpecChecked(t, h.withServerLog(api.WithSessionStateNoStore(api.WithCSRFRequest(api.WithAuthRequestBinding(api.WithFlowCookies(api.WithBrowserSessionCookie(next)))))))
	}, h.withServerLog, servers)
	// The OAuth authorization server as oauth.enabled mounts it, with
	// ConsoleOrigin as the server's public base: a forwarded request to
	// that host is the server's own origin, which no customer project
	// may claim as an issuer and the platform project's issuer sits on.
	h.EnsureOAuthHandlers(t).Mount(mux, h.withServerLog)
	// In front of every mount, as on the production server (withTracing),
	// and each request with its correlation, which the request context
	// middleware plants there: a carrier's chain reaches the events of a
	// request only through it.
	return httptest.NewServer(middleware.WithServerSpan(otel.GetTracerProvider())(withCorrelation(mux)))
}

// withCorrelation plants a request's correlation, as
// middleware.WithRequestContextMiddleware does on the production server,
// without the request ID that middleware also assigns.
func withCorrelation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(middleware.WithCorrelation(r.Context())))
	})
}

// EnsureSpecValidator loads the bundled OpenAPI document every answer of the
// test server is checked against, once per run.
func (h *Harness) EnsureSpecValidator(t testing.TB) *SpecValidator {
	t.Helper()
	h.specValidator.mutex.Lock()
	defer h.specValidator.mutex.Unlock()

	if h.specValidator.value == nil {
		document, err := io.ReadAll(openapibundled.Reader())
		require.NoError(t, err)
		validator, err := NewSpecValidator(document)
		require.NoError(t, err)
		h.specValidator.value = validator
	}
	return h.specValidator.value
}

// SpecChecked checks every answer next gives against the OpenAPI spec. The
// test server's API chain goes through it; a test that mounts the API on a
// server of its own puts it in that chain.
func (h *Harness) SpecChecked(t testing.TB, next http.Handler) http.Handler {
	t.Helper()
	return h.EnsureSpecValidator(t).Wrap(next)
}

// ReportSpecConformance ends a run: it prints what the spec validator
// checked and every answer that did not match the spec, and turns a passing
// run's exit code into a failure when one did not. Call it from TestMain
// with m.Run's code.
func (h *Harness) ReportSpecConformance(code int) int {
	validator := h.specValidator.Get()
	if validator == nil {
		return code
	}
	// Close waits for the handlers still running, so an answer a client
	// had in full before its handler returned is checked before the report.
	if server := h.testServer.Get(); server != nil {
		server.Close()
	}
	fmt.Fprintln(os.Stderr, validator.Summary())
	if err := validator.CheckSpecConformance(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		if code == 0 {
			return 1
		}
	}
	return code
}

// APIBaseURL is where the test server answers the API: its origin, then
// client.PathPrefix (ADR 077). A raw request builds its URL on it; the
// generated client takes the origin (NewApiClient).
func (h *Harness) APIBaseURL(t testing.TB) string {
	t.Helper()
	return h.EnsureTestServer(t).URL + client.PathPrefix
}

// withServerLog hands every request a logger collecting into the harness, the
// way the production middleware hands one writing to the process log, and runs
// the production request logging and panic recovery on top so the buffer holds
// real log lines.
func (h *Harness) withServerLog(next http.Handler) http.Handler {
	logger := slog.New(slog.NewTextHandler(&h.serverLog, nil))
	logging := middleware.WithLogging(api.WithRecover(next))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logging.ServeHTTP(w, r.WithContext(zlog.WithLoggingContext(r.Context(), logger)))
	})
}

func (h *Harness) EnsureAPIServers(t testing.TB) api.Servers {
	t.Helper()
	h.apiServers.mutex.Lock()
	defer h.apiServers.mutex.Unlock()

	if h.apiServers.value == nil {
		servers := h.newAPIServers(t, h.EnsureSecurityHandler(t))
		h.apiServers.value = &servers
	}
	return *h.apiServers.value
}

// newAPIServers is the harness's API, authenticating with security.
func (h *Harness) newAPIServers(t testing.TB, security *api.SecurityHandler) api.Servers {
	t.Helper()
	servers, err := api.NewServers(
		h.EnsureHandler(t),
		security,
		generated.WithErrorHandler(api.OgenErrorHandler(0)),
		generated.WithNotFound(api.OgenNotFound(nil)),
		generated.WithMethodNotAllowed(api.OgenMethodNotAllowed),
		generated.WithTracerProvider(api.NewOgenTracerProvider(otel.GetTracerProvider())),
	)
	require.NoError(t, err)
	// As the server does: the platform's own paths are served by the
	// platform project, and refused at its project paths.
	servers.PlatformProjectID = h.platformProjectID(t)
	return servers
}

// ConsoleOrigin is the test server's own origin, the one its
// server.public_base would name: claim URLs point at its console, and the flow
// gate admits it to open any project's flow.
const ConsoleOrigin = "https://console.invalid"

func (h *Harness) EnsureHandler(t testing.TB) *api.Handler {
	t.Helper()
	h.handler.mutex.Lock()
	defer h.handler.mutex.Unlock()

	if h.handler.value == nil {
		platformID := h.platformProjectID(t)
		db := h.EnsureServiceDB(t)
		releaseService := h.EnsureReleaseService(t)
		h.handler.value = api.NewHandler(
			h.EnsureFlowService(t),
			h.EnsureAuthAttemptService(t),
			h.EnsureSessionService(t),
			// Unwrapped: the handler is cached for the whole run, so a wrapper
			// here would register every later test's cleanup on whichever test
			// happened to build the handler first. A test that creates a project
			// over HTTP calls Harness.CleanupProject itself.
			h.ensureProjectService(t),
			h.EnsureUserService(t),
			h.EnsureSchemaService(t),
			h.EnsureFlowDefinitionService(t),
			h.EnsureTeamService(t),
			h.EnsureBrandingService(t),
			releaseService,
			h.EnsureDeploymentService(t),
			h.EnsureIDPConnectionService(t),
			h.EnsureApplicationService(t),
			h.EnsureEventService(t),
			h.EnsureTokenService(t),
			h.EnsureKeyService(t),
			service.NewClaimService(db, ConsoleOrigin+"/ui/console", platformID),
			h.EnsureRoleAssignmentService(t),
			service.NewVariableService(db, h.EnsureKeyService(t)),
			db,
			platformID,
		).
			WithBuiltinSchemaBases(BuiltinSchemaBases()).
			WithRuntimeResolver(h.EnsureRuntimeResolver(t)).
			WithPolicyService(h.EnsurePolicyService(t)).
			WithOAuthSettingsService(h.EnsureOAuthSettingsService(t)).
			WithInvitationService(h.EnsureInvitationService(t)).
			WithSignInService(h.NewSignInService(t, h.RootAccount(t))).
			WithRootAccount(h.RootAccount(t)).
			WithPersonalAccessTokenService(h.PersonalAccessTokenService(t))
	}
	return h.handler.value
}

func (h *Harness) EnsureSecurityHandler(t testing.TB) *api.SecurityHandler {
	t.Helper()
	h.securityHandler.mutex.Lock()
	defer h.securityHandler.mutex.Unlock()

	if h.securityHandler.value == nil {
		// Cached for the whole run, so an HTTP platform it asks lives as long.
		h.securityHandler.value = h.newSecurityHandler(t, h.platformAuthorityMode(), nil)
	}
	return h.securityHandler.value
}

// How a harness's security handler learns about a platform credential
// (ADR 103 §3).
const (
	// PlatformAuthorityLocal asks this server's own database, as an `all`
	// server does: the default.
	PlatformAuthorityLocal = "local"
	// PlatformAuthorityHTTP asks a platform over HTTP: /_cp/v1/authorize on
	// an in-process server that answers from the same database, as a cell
	// asks the platform.
	PlatformAuthorityHTTP = "http"
	// PlatformAuthoritySigned asks a platform as a cell does: signed, through
	// /_cp/v1's Verified, as the joined cell domain.DefaultCellID, with the
	// cell's cache of answers (NewSignedPlatform).
	PlatformAuthoritySigned = "signed"
	// PlatformAuthorityLegacy asks nobody: the handler verifies platform
	// credentials itself and every check reads the platform's rows.
	PlatformAuthorityLegacy = "legacy"
)

// PlatformAuthorityEnv names the mode (PlatformAuthority*) a harness runs
// in when its PlatformAuthority is empty, so a whole package can run against
// each.
const PlatformAuthorityEnv = "NEXTGEN_TEST_PLATFORM_AUTHORITY"

func (h *Harness) platformAuthorityMode() string {
	if h.PlatformAuthority != "" {
		return h.PlatformAuthority
	}
	if mode := os.Getenv(PlatformAuthorityEnv); mode != "" {
		return mode
	}
	return PlatformAuthorityLocal
}

// NewSecurityHandler is a security handler configured as the harness's, in
// mode (PlatformAuthority*). An HTTP platform it asks is closed when t ends.
func (h *Harness) NewSecurityHandler(t testing.TB, mode string) *api.SecurityHandler {
	t.Helper()
	return h.newSecurityHandler(t, mode, t.Cleanup)
}

func (h *Harness) newSecurityHandler(t testing.TB, mode string, cleanup func(func())) *api.SecurityHandler {
	t.Helper()
	security := h.baseSecurityHandler(t)
	switch mode {
	case PlatformAuthorityLegacy:
		return security
	case PlatformAuthorityLocal:
		return security.WithLocalPlatformAuthority(h.EnsureServiceDB(t))
	case PlatformAuthorityHTTP:
		// The platform verifies with a handler of its own, configured the
		// same: the asking one keeps only what a cell has.
		platform := httptest.NewServer(cphttp.Handler(api.NewLocalPlatformAuthority(h.baseSecurityHandler(t), h.EnsureServiceDB(t))))
		if cleanup != nil {
			cleanup(platform.Close)
		}
		return security.WithPlatformAuthority(cphttp.NewClient(platform.URL, platform.Client()))
	case PlatformAuthoritySigned:
		platform := h.newSignedPlatform(t, cleanup)
		return security.WithPlatformAuthority(platform.Client(cphttp.WithCache()))
	default:
		require.FailNow(t, "unknown platform authority mode", "%q", mode)
		return nil
	}
}

// baseSecurityHandler is the harness's security handler without a
// platform authority.
func (h *Harness) baseSecurityHandler(t testing.TB) *api.SecurityHandler {
	t.Helper()
	platformID := h.platformProjectID(t)
	return api.NewSecurityHandler(
		h.EnsureTokenService(t),
	).WithPlatformProject(platformID).WithAccessTokens(
		service.NewAccessTokenVerifier(h.EnsureKeyService(t), h.EnsureServiceDB(t), platformID, AccessTokenIssuer),
		APIAudience, EndpointAudience).WithPersonalAccessTokens(h.PersonalAccessTokenService(t))
}
