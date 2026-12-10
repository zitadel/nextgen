//go:build postgres_integration || sqlite_integration

package helpers

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/api"
	generated "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/oauth"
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
		callback := h.withServerLog(api.NewIDPCallbackHandler(service.NewFlowSSOCallback(
			h.EnsureIDPConnectionService(t),
			h.EnsureAuthAttemptService(t),
			h.EnsureKeyService(t),
			h.EnsureVariableService(t),
			h.EnsureHttpClient(t),
		).WithTeamConnections(h.EnsureTeamConnectionService(t))))
		// The same paths as the production mux (buildHTTPMux), not its
		// middleware chain: the callback on both its spellings, then the API's
		// mounts (prefix, OpenAPI document, probes and root alias). Only the
		// API's chain is checked against the spec: the callback and the
		// document are no operations.
		mux := http.NewServeMux()
		mux.Handle(api.IDPCallbackPattern, callback)
		mux.Handle(api.IDPCallbackUpstreamPattern, callback)
		api.MountAPI(mux, func(next http.Handler) http.Handler {
			return h.SpecChecked(t, h.withServerLog(api.WithSessionStateNoStore(api.WithCSRFRequest(api.WithAuthRequestBinding(api.WithFlowCookies(api.WithBrowserSessionCookie(next)))))))
		}, h.withServerLog, h.EnsureAPIServers(t))
		// The OAuth authorization server as oauth.enabled mounts it, with
		// ConsoleOrigin as the server's public base: a forwarded request to
		// that host is the server's own origin, which no customer project
		// may claim as an issuer and the platform project's issuer sits on.
		h.EnsureOAuthHandlers(t).Mount(mux, h.withServerLog)
		// In front of every mount, as on the production server (withTracing),
		// and each request with its correlation, which the request context
		// middleware plants there: a carrier's chain reaches the events of a
		// request only through it.
		h.testServer.value = httptest.NewServer(middleware.WithServerSpan(otel.GetTracerProvider())(withCorrelation(mux)))
	}
	return h.testServer.value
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
		servers, err := api.NewServers(
			h.EnsureHandler(t),
			h.EnsureSecurityHandler(t),
			generated.WithErrorHandler(api.OgenErrorHandler(0)),
			generated.WithNotFound(api.OgenNotFound(nil)),
			generated.WithMethodNotAllowed(api.OgenMethodNotAllowed),
			generated.WithTracerProvider(api.NewOgenTracerProvider(otel.GetTracerProvider())),
		)
		require.NoError(t, err)
		h.apiServers.value = &servers
	}
	return *h.apiServers.value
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
			service.NewClaimService(db, h.EnsureKeyService(t), ConsoleOrigin+"/ui/console", platformID),
			h.EnsureGrantService(t),
			service.NewVariableService(db, h.EnsureKeyService(t)),
			db,
			platformID,
		).
			WithBuiltinSchemaBases(BuiltinSchemaBases()).
			WithRuntimeResolver(h.EnsureRuntimeResolver(t)).
			WithPolicyService(h.EnsurePolicyService(t)).
			WithOAuthSettingsService(h.EnsureOAuthSettingsService(t)).
			WithInvitationService(h.EnsureInvitationService(t)).
			WithDestinationService(service.NewDestinationService(db, h.EnsureKeyService(t))).
			WithTeamConnections(h.EnsureTeamConnectionService(t)).
			WithPlatformOperatorsNamed(!h.NoOperatorsNamed).
			WithPersonalAccessTokenService(h.PersonalAccessTokenService(t)).
			WithLiveConfig(h.EnsureLiveConfigService(t)).
			WithDevInboxService(service.NewDevInboxService(db)).
			WithDecisionService(h.decisionService(t), ApprovalBase()).
			WithAuthorizationService(h.EnsureAuthorizationService(t)).
			WithApprovalService(h.approvalService(t), ApprovalPageClientID(), AccessTokenIssuer)
	}
	return h.handler.value
}

// ApprovalBase is where the server under test serves the approval page, as
// the production server does: in the console, mounted at /console on the
// public base.
func ApprovalBase() *url.URL {
	return &url.URL{Scheme: "https", Host: strings.TrimPrefix(ConsoleOrigin, "https://"), Path: "/console"}
}

// ApprovalPageClientID is the client whose tokens may answer an approval on
// the server under test.
func ApprovalPageClientID() string {
	return ApprovalBase().JoinPath("approvals", "client.json").String()
}

// ApprovalPageCallback is where the approval page's sign-in comes back to.
func ApprovalPageCallback() string {
	return ApprovalBase().JoinPath("approvals", "callback").String()
}

// decisionService is the production server's: the API and its clients read
// from the project's live login config, the caller's token from its issuers.
func (h *Harness) decisionService(t testing.TB) *service.DecisionService {
	t.Helper()
	db := h.EnsureServiceDB(t)
	directory := service.NewDecisionDirectory(db, h.EnsureClientDirectory(t))
	base, err := url.Parse(ConsoleOrigin)
	require.NoError(t, err)
	return service.NewDecisionService(db, directory, directory, service.NewProjectDecisionTokens(h.EnsureKeyService(t), db),
		service.NewDecisionReceipts(h.EnsureKeyService(t), func(projectID string) string {
			return oauth.BackChannelIssuer(base, projectID)
		}),
		h.EnsureAuthorizationService(t))
}

// EnsureAuthorizationService is the production server's service for a
// project's own authorization model, over the harness's live config.
func (h *Harness) EnsureAuthorizationService(t testing.TB) *service.AuthorizationService {
	t.Helper()
	db := h.EnsureServiceDB(t)
	directory := service.NewDecisionDirectory(db, h.EnsureClientDirectory(t))
	return service.NewAuthorizationService(db, h.EnsureLiveConfigService(t).Live, directory,
		service.NewProjectDecisionTokens(h.EnsureKeyService(t), db), directory)
}

// approvalService is the production server's, with the approval page's
// client as the only one whose tokens answer.
func (h *Harness) approvalService(t testing.TB) *service.ApprovalService {
	t.Helper()
	db := h.EnsureServiceDB(t)
	platformID := h.platformProjectID(t)
	return service.NewApprovalService(db, platformID,
		service.NewProjectApprovers(h.EnsureKeyService(t), db, func(string) []string { return []string{ApprovalPageClientID()} }),
		api.NewResolverApproverChecker(func() service.AuthzResolverStatements { return db.Statements() }, platformID),
		h.EnsureClientDirectory(t), service.StatementsUserRefResolver{Pool: db})
}

func (h *Harness) EnsureSecurityHandler(t testing.TB) *api.SecurityHandler {
	t.Helper()
	h.securityHandler.mutex.Lock()
	defer h.securityHandler.mutex.Unlock()

	if h.securityHandler.value == nil {
		platformID := h.platformProjectID(t)
		h.securityHandler.value = api.NewSecurityHandler(
			h.EnsureTokenService(t),
		).WithPlatformProject(platformID).WithAccessTokens(
			service.NewAccessTokenVerifier(h.EnsureKeyService(t), h.EnsureServiceDB(t), platformID, AccessTokenIssuer),
			APIAudience, EndpointAudience).WithPersonalAccessTokens(h.PersonalAccessTokenService(t)).
			WithOwnDecisions(h.decisionService(t), func(approvalID string) string {
				return ApprovalBase().JoinPath("approvals", approvalID).String()
			})
	}
	return h.securityHandler.value
}
