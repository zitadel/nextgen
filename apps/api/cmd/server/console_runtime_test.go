package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/serviceping"
	"go.uber.org/mock/gomock"
)

func staticResolver(meta consoleRuntime, err error) runtimeResolver {
	return func(context.Context) (consoleRuntime, error) { return meta, err }
}

func TestConsoleRuntimeHandlerServesPublicMetadata(t *testing.T) {
	handler := newConsoleRuntimeHandler(staticResolver(consoleRuntime{
		Mode:             ConsoleModeStandalone,
		ConsoleProjectID: "proj_first",
		PublishableKey:   "pk_test",
	}, nil))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, consoleRuntimePath, nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	var payload map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	assert.Equal(t, map[string]any{
		"mode":               "standalone",
		"console_project_id": "proj_first",
		"publishable_key":    "pk_test",
		"oauth_enabled":      false,
	}, payload)
}

// A deployment with no project yet answers with mode only: the console shows
// its "run zitadel project create" state until the first project exists (ADR 0004 §2).
func TestConsoleRuntimeHandlerOmitsAbsentProject(t *testing.T) {
	handler := newConsoleRuntimeHandler(staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, consoleRuntimePath, nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"mode":"standalone","oauth_enabled":false}`, rec.Body.String())
}

// The 500 body is deliberately opaque, so the underlying cause has to reach
// the log or a broken deployment is undiagnosable from the server side.
func TestConsoleRuntimeHandlerAnswers500OnResolverError(t *testing.T) {
	handler := newConsoleRuntimeHandler(staticResolver(consoleRuntime{}, errors.New("db down")))
	records := &recordingHandler{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, consoleRuntimePath, nil)
	req = req.WithContext(zlog.WithLoggingContext(req.Context(), slog.New(records)))
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Len(t, records.records, 1)
	logged := records.records[0]
	assert.Equal(t, slog.LevelError, logged.Level)
	assert.Equal(t, "api error", logged.Message)
	attrs := recordAttrs(logged)
	assert.Contains(t, attrs, "path="+consoleRuntimePath)
	assert.Contains(t, attrs, "error=[code=internal message=An unexpected error occurred. parent=db down]")
}

// recordingHandler captures emitted records so tests can assert on them.
type recordingHandler struct {
	records []slog.Record
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordingHandler) Handle(_ context.Context, r slog.Record) error {
	h.records = append(h.records, r)
	return nil
}

func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *recordingHandler) WithGroup(string) slog.Handler { return h }

func recordAttrs(r slog.Record) []string {
	var attrs []string
	r.Attrs(func(attr slog.Attr) bool {
		attrs = append(attrs, attr.Key+"="+attr.Value.Resolve().String())
		return true
	})
	return attrs
}

func TestConsoleRuntimeHandlerHeadHasNoBody(t *testing.T) {
	handler := newConsoleRuntimeHandler(staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, consoleRuntimePath, nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Body.Bytes())
}

func TestConsoleRuntimeHandlerRejectsNonReadMethods(t *testing.T) {
	handler := newConsoleRuntimeHandler(staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, consoleRuntimePath, nil))

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Equal(t, "GET, HEAD", rec.Header().Get("Allow"))
}

// TestLoadConfigReadsPlatformProjectIDEnv locks in the config surface:
// NEXTGEN_PLATFORM_PROJECT_ID names the built-in platform project, and the
// empty default means "first-created project wins" (Console ADR 0004 §2).
func TestLoadConfigReadsPlatformProjectIDEnv(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_ENCRYPTION_KEY", "4D61737465726B65794E65656473546F48617665333243686172616374657273")
	t.Setenv("NEXTGEN_PLATFORM_PROJECT_ID", "proj_platform")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "proj_platform", cfg.Platform.ProjectID)
}

func TestLoadConfigPlatformProjectIDDefaultsToEmpty(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_ENCRYPTION_KEY", "4D61737465726B65794E65656473546F48617665333243686172616374657273")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.Empty(t, cfg.Platform.ProjectID)
}

// fakeProjectService pins DefaultProject for resolver tests; the other
// ProjectService methods are unused by the resolver.
type fakeProjectService struct {
	project *domain.Project
	err     error
}

var _ service.ProjectService = (*fakeProjectService)(nil)

func (f *fakeProjectService) Create(context.Context, string, []domain.Origin, bool) (*domain.Project, error) {
	panic("unused")
}

func (f *fakeProjectService) CreateWithID(context.Context, string, string, []domain.Origin, bool) (*domain.Project, error) {
	panic("unused")
}

func (f *fakeProjectService) CreateOwned(context.Context, string, []domain.Origin, bool, string, string) (*domain.Project, error) {
	panic("unused")
}

func (f *fakeProjectService) IntegrityMode(context.Context, string) (domain.IntegrityMode, error) {
	return domain.IntegrityModeOff, nil
}

func (f *fakeProjectService) Get(context.Context, string, service.ProjectQueryOptions) (*domain.Project, error) {
	panic("unused")
}

func (f *fakeProjectService) Update(context.Context, service.UpdateProjectRequest) (*domain.Project, error) {
	panic("unused")
}

func (f *fakeProjectService) List(context.Context, service.ListProjectsRequest) (*service.ListProjectsResponse, error) {
	panic("unused")
}

func (f *fakeProjectService) ListAuthorized(context.Context, service.ListAuthorizedProjectsRequest) (*service.ListProjectsResponse, error) {
	panic("unused")
}

func (f *fakeProjectService) ListEveryProject(context.Context, service.ListAuthorizedProjectsRequest) (*service.ListProjectsResponse, error) {
	panic("unused")
}

func (f *fakeProjectService) Delete(context.Context, string) error {
	panic("unused")
}

func (f *fakeProjectService) AddOrigin(context.Context, string, domain.Origin) (*domain.Origin, error) {
	panic("unused")
}

func (f *fakeProjectService) RemoveOrigin(context.Context, string, string) error {
	panic("unused")
}

func (f *fakeProjectService) DefaultProject(context.Context, string) (*domain.Project, error) {
	return f.project, f.err
}

func TestStandaloneRuntimeResolverWithoutProject(t *testing.T) {
	ctrl := gomock.NewController(t)
	tokens := servicemocks.NewMockTokenService(ctrl)
	tokens.EXPECT().GetActivePreviewToken(gomock.Any(), gomock.Any()).Times(0)
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Times(0)

	resolve := standaloneRuntimeResolver(&fakeProjectService{}, tokens, servicemocks.NewMockKeyService(ctrl), "", false)
	meta, err := resolve(context.Background())

	require.NoError(t, err)
	assert.Equal(t, consoleRuntime{Mode: ConsoleModeStandalone}, meta)
}

// The document is resolved per request, so the project's existing preview
// record is re-encrypted rather than replaced: no token row per page load, and
// revoking the preview secret retires the published key with it.
func TestStandaloneRuntimeResolverReusesPreviewToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	project := &domain.Project{ID: "proj_first"}

	tokens := servicemocks.NewMockTokenService(ctrl)
	tokens.EXPECT().
		GetActivePreviewToken(gomock.Any(), project.ID).
		Return(&domain.Token{ProjectID: project.ID, TokenID: "tkn_preview", Type: domain.TokenTypeProjectPreview}, nil)
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Times(0)

	crypter := cryptomock.NewMockCrypter(ctrl)
	crypter.EXPECT().
		Encrypt(gomock.Any()).
		DoAndReturn(func(payload string) (string, error) {
			assert.Contains(t, payload, `"TokenID":"tkn_preview"`)
			return "pk_preview", nil
		})
	keys := servicemocks.NewMockKeyService(ctrl)
	keys.EXPECT().
		GetProjectCrypter(gomock.Any(), project.ID, domain.EncryptionKeyPurposeToken).
		Return(crypter, nil)

	resolve := standaloneRuntimeResolver(&fakeProjectService{project: project}, tokens, keys, "", false)
	meta, err := resolve(context.Background())

	require.NoError(t, err)
	assert.Equal(t, consoleRuntime{
		Mode:             ConsoleModeStandalone,
		ConsoleProjectID: "proj_first",
		PublishableKey:   "pk_preview",
	}, meta)
}

// A project with no preview record yet — a fresh deployment, or one whose
// preview secret was revoked — mints one, or the console never boots.
func TestStandaloneRuntimeResolverMintsWhenPreviewTokenIsGone(t *testing.T) {
	ctrl := gomock.NewController(t)
	project := &domain.Project{ID: "proj_first"}

	tokens := servicemocks.NewMockTokenService(ctrl)
	tokens.EXPECT().
		GetActivePreviewToken(gomock.Any(), project.ID).
		Return(nil, domain.TokenNotFound())
	tokens.EXPECT().
		GenerateJWE(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, token *domain.Token) (string, error) {
			assert.Equal(t, domain.TokenTypeProjectPreview, token.Type)
			return "pk_minted", nil
		})

	resolve := standaloneRuntimeResolver(&fakeProjectService{project: project}, tokens, servicemocks.NewMockKeyService(ctrl), "", false)
	meta, err := resolve(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "pk_minted", meta.PublishableKey)
}

// The bootstrapped platform project is marked as reserved, so the console
// draws it at its root (D42). An ordinary, first-created project is never
// marked: TestStandaloneRuntimeResolverReusesPreviewToken's document
// carries no platform_project_id.
func TestStandaloneRuntimeResolverMarksReservedPlatformProject(t *testing.T) {
	ctrl := gomock.NewController(t)
	project := &domain.Project{ID: domain.PlatformProjectID}

	tokens := servicemocks.NewMockTokenService(ctrl)
	tokens.EXPECT().GetActivePreviewToken(gomock.Any(), project.ID).Return(nil, domain.TokenNotFound())
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Return("pk_platform", nil)

	resolve := standaloneRuntimeResolver(&fakeProjectService{project: project}, tokens, servicemocks.NewMockKeyService(ctrl), domain.PlatformProjectID, false)
	meta, err := resolve(context.Background())

	require.NoError(t, err)
	assert.Equal(t, consoleRuntime{
		Mode:              ConsoleModeStandalone,
		ConsoleProjectID:  domain.PlatformProjectID,
		PublishableKey:    "pk_platform",
		PlatformProjectID: domain.PlatformProjectID,
	}, meta)
}

// The server's oauth.enabled reaches the console with or without a project:
// while it is off no issuer answers, so the console must not show one.
func TestStandaloneRuntimeResolverCarriesOAuthEnabled(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		ctrl := gomock.NewController(t)
		tokens := servicemocks.NewMockTokenService(ctrl)

		resolve := standaloneRuntimeResolver(&fakeProjectService{}, tokens, servicemocks.NewMockKeyService(ctrl), "", enabled)
		meta, err := resolve(context.Background())

		require.NoError(t, err)
		assert.Equal(t, consoleRuntime{Mode: ConsoleModeStandalone, OAuthEnabled: enabled}, meta)
	}
}

// A lookup that fails for any other reason must not fall through to minting:
// that would write a row per request whenever the read is broken.
func TestStandaloneRuntimeResolverPropagatesPreviewTokenError(t *testing.T) {
	ctrl := gomock.NewController(t)
	project := &domain.Project{ID: "proj_first"}

	tokens := servicemocks.NewMockTokenService(ctrl)
	tokens.EXPECT().
		GetActivePreviewToken(gomock.Any(), project.ID).
		Return(nil, domain.ErrInternal(errors.New("db down")))
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Times(0)

	resolve := standaloneRuntimeResolver(&fakeProjectService{project: project}, tokens, servicemocks.NewMockKeyService(ctrl), "", false)
	_, err := resolve(context.Background())

	assert.Error(t, err)
}

func TestStandaloneRuntimeResolverPropagatesProjectError(t *testing.T) {
	ctrl := gomock.NewController(t)
	tokens := servicemocks.NewMockTokenService(ctrl)

	resolve := standaloneRuntimeResolver(&fakeProjectService{err: errors.New("db down")}, tokens, servicemocks.NewMockKeyService(ctrl), "", false)
	_, err := resolve(context.Background())

	assert.Error(t, err)
}

// Console ADR 0008: the document carries analytics only while the operator
// leaves console.analytics.enabled on, so the console reads an absent field,
// from this server or an older one, as off.
func TestConsoleAnalyticsForFollowsTheSwitch(t *testing.T) {
	facts := serviceping.Facts{Version: "1.2.3", PublicBase: "http://localhost:8080"}

	assert.Nil(t, consoleAnalyticsFor(ConsoleAnalyticsConfig{Enabled: false}, facts, ""))
	assert.Equal(t,
		&consoleAnalytics{ServerKind: "local", Environment: "production"},
		consoleAnalyticsFor(ConsoleAnalyticsConfig{Enabled: true}, facts, ""),
	)
}

// Only the cloud's production deployment and a released server count as
// production: in the cloud every deployment reports a commit, so the version
// cannot tell a pull request's preview from production.
func TestConsoleAnalyticsEnvironment(t *testing.T) {
	cloud := serviceping.Facts{Version: "1.2.3+cloud", Commit: "76055f332a66", OnVercel: true}
	for name, tc := range map[string]struct {
		facts     serviceping.Facts
		vercelEnv string
		want      string
	}{
		"released server":          {serviceping.Facts{Version: "1.2.3"}, "", "production"},
		"unstamped build":          {serviceping.Facts{Version: "dev"}, "", "development"},
		"build from a checkout":    {serviceping.Facts{Version: "dev+ebe0e1a1fbc7"}, "", "development"},
		"cloud production":         {cloud, "production", "production"},
		"cloud preview":            {cloud, "preview", "development"},
		"cloud without VERCEL_ENV": {cloud, "", "development"},
	} {
		t.Run(name, func(t *testing.T) {
			got := consoleAnalyticsFor(ConsoleAnalyticsConfig{Enabled: true}, tc.facts, tc.vercelEnv)
			assert.Equal(t, tc.want, got.Environment)
		})
	}
}

func TestWithConsoleAnalyticsAddsItToTheDocument(t *testing.T) {
	base := staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil)
	handler := newConsoleRuntimeHandler(withConsoleAnalytics(base, &consoleAnalytics{
		ServerKind:  "self_hosted",
		Environment: "production",
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, consoleRuntimePath, nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t,
		`{"mode":"standalone","oauth_enabled":false,"analytics":{"server_kind":"self_hosted","environment":"production"}}`,
		rec.Body.String(),
	)
}

func TestWithConsoleAnalyticsOffLeavesTheDocument(t *testing.T) {
	base := staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil)
	handler := newConsoleRuntimeHandler(withConsoleAnalytics(base, nil))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, consoleRuntimePath, nil))

	assert.JSONEq(t, `{"mode":"standalone","oauth_enabled":false}`, rec.Body.String())
}

func TestWithCachedConsoleRuntime(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	calls := 0
	var current consoleRuntime
	var currentErr error
	cached := withCachedConsoleRuntimeClock(func(context.Context) (consoleRuntime, error) {
		calls++
		return current, currentErr
	}, func(context.Context) (string, error) {
		return current.ConsoleProjectID, nil
	}, 30*time.Second, func() time.Time { return now })

	// Uninitialized deployment (no default project yet) is never cached.
	current = consoleRuntime{Mode: ConsoleModeStandalone}
	got, err := cached(context.Background())
	require.NoError(t, err)
	assert.Empty(t, got.ConsoleProjectID)
	assert.Equal(t, 1, calls)

	// Once a project exists, it is immediately visible and cached for the TTL.
	current = consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_1", PublishableKey: "pk_1"}
	got, err = cached(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "proj_1", got.ConsoleProjectID)
	assert.Equal(t, 2, calls)

	now = now.Add(15 * time.Second)
	got, err = cached(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "proj_1", got.ConsoleProjectID)
	assert.Equal(t, 2, calls, "within TTL the cached runtime document must be reused")

	// After TTL expiry, the resolver runs again.
	now = now.Add(20 * time.Second)
	current = consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_1", PublishableKey: "pk_2"}
	got, err = cached(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "pk_2", got.PublishableKey)
	assert.Equal(t, 3, calls)

	// Errors after expiry are returned and not cached.
	now = now.Add(31 * time.Second)
	currentErr = errors.New("db down")
	_, err = cached(context.Background())
	require.Error(t, err)
	assert.Equal(t, 4, calls)

	currentErr = nil
	got, err = cached(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "pk_2", got.PublishableKey)
	assert.Equal(t, 5, calls)

	// Within the TTL, a changed default project (the old one deleted)
	// resolves anew instead of serving the cached document.
	now = now.Add(5 * time.Second)
	current = consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_2", PublishableKey: "pk_3"}
	got, err = cached(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "proj_2", got.ConsoleProjectID)
	assert.Equal(t, "pk_3", got.PublishableKey)
	assert.Equal(t, 6, calls)

	// With no default project left, nothing is served from the cache.
	current = consoleRuntime{Mode: ConsoleModeStandalone}
	got, err = cached(context.Background())
	require.NoError(t, err)
	assert.Empty(t, got.ConsoleProjectID)
	assert.Equal(t, 7, calls)
}
