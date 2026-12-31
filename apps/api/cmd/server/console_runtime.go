package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/serviceping"
)

// consoleRuntimePath is where the embedded console discovers its pre-session
// runtime metadata (Console ADR 0004 §3). Served by the mux directly — like
// the static UI mounts, this is a console-internal contract, deliberately
// outside the OpenAPI product surface.
const consoleRuntimePath = "/console/runtime.json"

// ConsoleModeStandalone is the only deployment mode implemented today;
// platform (cloud portal) mode is future work tracked in Console ADR 0004.
const ConsoleModeStandalone = "standalone"

// consoleRuntime is the payload of GET /console/runtime.json. Every field is
// public runtime metadata in the root ADR 005 sense — ids, an enum and the
// one server switch the console cannot learn otherwise, never secrets or
// feature inventories (per-surface gating rides effective permissions,
// Console ADR 0004 §5).
type consoleRuntime struct {
	// Mode is "standalone" or, in the future, "platform".
	Mode string `json:"mode"`
	// ConsoleProjectID is the one project the console signs into and
	// manages: the resolved default in standalone (Console ADR 0004 §2),
	// the platform project in future platform mode. Omitted while the
	// deployment has no project yet — the customer's integration
	// (`zitadel project create`) creates the first project, which becomes the
	// default.
	ConsoleProjectID string `json:"console_project_id,omitempty"`
	// PublishableKey is the default project's browser-safe, origin-scoped
	// public-plane bearer (root ADR 036: today's preview secret, promoted).
	// The console's login widget sends it on flow calls and the
	// body-delivered handoff exchange. Publishing it here is by design —
	// it carries `project.read` only and no management operation accepts
	// it (`internal/api/authz.go`).
	PublishableKey string `json:"publishable_key,omitempty"`
	// PlatformProjectID marks the sign-in project as the deployment's
	// reserved platform project (Console ADR 0004 §3, D42): present, and equal
	// to ConsoleProjectID, only when that is the built-in row bootstrap
	// provisioned. The console draws that project's surfaces at its root and
	// never offers it as a project. A pin to an ordinary project and the
	// first-created fallback leave it out, so a self-hoster's only project
	// stays a project.
	PlatformProjectID string `json:"platform_project_id,omitempty"`
	// OAuthEnabled is the server's oauth.enabled (ADR 081): whether the OAuth
	// authorization server's routes are mounted at all. Without them no
	// issuer answers, whatever a release's OAuth settings say, so the console
	// shows the server as off instead of issuer URLs that 404 (Console ADR
	// 0004 §3, amendment 2026-11-30). Always sent: a console reads a missing
	// field, from a server that predates it, as off. Anyone can probe the
	// well-known metadata for the same answer.
	OAuthEnabled bool `json:"oauth_enabled"`
	// Analytics is present only while console.analytics.enabled is on
	// (Console ADR 0008): the console sends product analytics only when it
	// reads this, so a server that predates the field, and one whose operator
	// turned it off, both read as off.
	Analytics *consoleAnalytics `json:"analytics,omitempty"`
}

// consoleAnalytics is what the console needs for the header every analytics
// event carries (docs/product-analytics-events.yaml): enums, never a host,
// an id or the server's version. Anyone can read the document, and a version
// tells them which known vulnerabilities to try.
type consoleAnalytics struct {
	// ServerKind is "cloud", "local" or "self_hosted".
	ServerKind string `json:"server_kind"`
	// Environment is "production" for a deployment whose traffic is
	// customers', else "development": the console cannot tell a release from
	// the version, which in the cloud is a commit on every deployment.
	Environment string `json:"environment"`
}

// withConsoleAnalytics adds analytics to every document resolve produces. A
// nil analytics, the operator's off switch, leaves the documents as they are.
func withConsoleAnalytics(resolve runtimeResolver, analytics *consoleAnalytics) runtimeResolver {
	if analytics == nil {
		return resolve
	}
	return func(ctx context.Context) (consoleRuntime, error) {
		meta, err := resolve(ctx)
		if err != nil {
			return consoleRuntime{}, err
		}
		meta.Analytics = analytics
		return meta, nil
	}
}

// consoleAnalyticsFor returns what the runtime document says about analytics:
// nil while the operator has it off, otherwise the deployment's kind as the
// service ping reports it, and its environment. vercelEnv is
// Vercel's VERCEL_ENV, empty outside the cloud.
func consoleAnalyticsFor(cfg ConsoleAnalyticsConfig, facts serviceping.Facts, vercelEnv string) *consoleAnalytics {
	if !cfg.Enabled {
		return nil
	}
	return &consoleAnalytics{
		ServerKind:  facts.Kind(),
		Environment: consoleAnalyticsEnvironment(facts, vercelEnv),
	}
}

// consoleAnalyticsEnvironment is "production" for the cloud's production
// deployment and for a released server anywhere else. A preview deployment of
// the cloud and a server built outside a release, whose version is "dev" or
// "dev+" and its commit, are "development", so our own work stays out of
// customer data.
func consoleAnalyticsEnvironment(facts serviceping.Facts, vercelEnv string) string {
	switch {
	case facts.OnVercel && vercelEnv == "production",
		!facts.OnVercel && facts.Version != "dev" && !strings.HasPrefix(facts.Version, "dev+"):
		return "production"
	default:
		return "development"
	}
}

// runtimeResolver produces the current runtime document. Resolved per
// request: the default project changes when `zitadel project create` creates the
// deployment's first project, without a server restart.
type runtimeResolver func(ctx context.Context) (consoleRuntime, error)

// withCachedConsoleRuntime caches a resolved console runtime document for ttl
// once a default project exists. Uninitialized deployments (empty
// ConsoleProjectID) and errors are never cached, so creating the first project
// takes effect immediately without waiting for the TTL.
//
// A cache hit still asks currentProjectID for the deployment's default
// project, one cheap read, and serves the cached document only while it names
// that project. A deleted or replaced default project therefore resolves anew
// on the next request instead of handing the console a project that is gone.
func withCachedConsoleRuntime(resolve runtimeResolver, currentProjectID func(context.Context) (string, error), ttl time.Duration) runtimeResolver {
	return withCachedConsoleRuntimeClock(resolve, currentProjectID, ttl, time.Now)
}

func withCachedConsoleRuntimeClock(resolve runtimeResolver, currentProjectID func(context.Context) (string, error), ttl time.Duration, now func() time.Time) runtimeResolver {
	if ttl <= 0 {
		return resolve
	}
	var (
		mu        sync.Mutex
		cached    consoleRuntime
		expiresAt time.Time
		hasCached bool
	)
	return func(ctx context.Context) (consoleRuntime, error) {
		current := now()
		mu.Lock()
		meta, fresh := cached, hasCached && current.Before(expiresAt)
		mu.Unlock()
		if fresh {
			projectID, err := currentProjectID(ctx)
			if err != nil {
				return consoleRuntime{}, err
			}
			if projectID == meta.ConsoleProjectID {
				return meta, nil
			}
		}

		meta, err := resolve(ctx)
		if err != nil {
			return consoleRuntime{}, err
		}
		mu.Lock()
		if meta.ConsoleProjectID != "" {
			cached = meta
			expiresAt = now().Add(ttl)
			hasCached = true
		} else {
			hasCached = false
		}
		mu.Unlock()
		return meta, nil
	}
}

// defaultProjectID is the id of the deployment's default project, or empty
// while it has none.
func defaultProjectID(projects service.ProjectService, cfgProjectID string) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		project, err := projects.DefaultProject(ctx, cfgProjectID)
		if err != nil || project == nil {
			return "", err
		}
		return project.ID, nil
	}
}

// standaloneRuntimeResolver resolves the standalone runtime document from
// the deployment's default project (configured pin or first-created),
// including the project's publishable key derived from its token encryption
// key, and whether the server runs the OAuth authorization server.
func standaloneRuntimeResolver(
	projects service.ProjectService,
	tokens service.TokenService,
	keys service.KeyService,
	cfgProjectID string,
	oauthEnabled bool,
) runtimeResolver {
	return func(ctx context.Context) (consoleRuntime, error) {
		project, err := projects.DefaultProject(ctx, cfgProjectID)
		if err != nil {
			return consoleRuntime{}, err
		}
		meta := consoleRuntime{Mode: ConsoleModeStandalone, OAuthEnabled: oauthEnabled}
		if project == nil {
			return meta, nil
		}
		meta.ConsoleProjectID = project.ID
		meta.PlatformProjectID = domain.ReservedPlatformProjectID(project.ID)

		key, err := publishableKey(ctx, tokens, keys, project)
		if err != nil {
			return consoleRuntime{}, err
		}
		meta.PublishableKey = key
		return meta, nil
	}
}

// projectPublishableKey is the publishable key of a project by its id, for
// the login page on the project's own hostname.
func projectPublishableKey(projects service.ProjectService, tokens service.TokenService, keys service.KeyService) func(context.Context, string) (string, error) {
	return func(ctx context.Context, projectID string) (string, error) {
		project, err := projects.Get(ctx, projectID, service.ProjectQueryOptions{})
		if err != nil {
			return "", err
		}
		return publishableKey(ctx, tokens, keys, project)
	}
}

func publishableKey(
	ctx context.Context,
	tokens service.TokenService,
	keys service.KeyService,
	project *domain.Project,
) (string, error) {
	previewToken, err := tokens.GetActivePreviewToken(ctx, project.ID)
	if err != nil {
		// No record yet (or none that still grants anything): mint one. Any
		// other failure is a real one and must not silently issue a key.
		if !errors.Is(err, domain.TokenNotFound()) {
			return "", err
		}
		return tokens.GenerateJWE(ctx, project.PreviewToken())
	}

	tokenCrypter, err := keys.GetProjectCrypter(ctx, project.ID, domain.EncryptionKeyPurposeToken)
	if err != nil {
		return "", err
	}
	return previewToken.JWE(tokenCrypter)
}

// newConsoleRuntimeHandler serves the runtime document.
func newConsoleRuntimeHandler(resolve runtimeResolver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			errlog.Log(ctx, domain.ErrRequestMethodNotAllowed())
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		meta, err := resolve(ctx)
		if err != nil {
			// This endpoint bootstraps the console: a failure here surfaces in
			// the browser as a blank sign-in screen with nothing to explain it,
			// and the causes are all server-side (default-project lookup, key
			// access, key derivation). Without this line the only signal is a
			// bare 500 in the access log.
			errlog.LogFault(ctx, err, slog.String("path", consoleRuntimePath))
			http.Error(w, "failed to resolve console runtime metadata", http.StatusInternalServerError)
			return
		}
		body, err := json.Marshal(meta)
		if err != nil {
			errlog.LogFault(ctx, domain.ErrInternal(err).WithMessage("failed to encode console runtime metadata"),
				slog.String("path", consoleRuntimePath))
			http.Error(w, "failed to encode console runtime metadata", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// The document changes with deployment state (first project created,
		// config changes), so clients must not cache it across sessions.
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(body)
	})
}
