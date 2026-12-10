//go:build postgres_integration || sqlite_integration

package helpers

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/service"
)

// EnsureRuntimeResolver is the resolver the handler and the OAuth server
// share: the console's origin is ConsoleOrigin, as server.public_base would
// name it.
func (h *Harness) EnsureRuntimeResolver(t testing.TB) *service.RuntimeResolver {
	t.Helper()
	h.runtimeResolver.mutex.Lock()
	defer h.runtimeResolver.mutex.Unlock()

	if h.runtimeResolver.value == nil {
		h.runtimeResolver.value = service.NewRuntimeResolver(h.EnsureServiceDB(t), h.EnsureReleaseService(t), ConsoleOrigin)
	}
	return h.runtimeResolver.value
}

// EnsureOAuthHandlers builds the OAuth server the way cmd/server does with
// oauth.enabled and a platform project: ConsoleOrigin is the public base,
// so the platform issuer is ConsoleOrigin + "/oauth", and the admission and
// settings read the same projects and deployments the API writes.
func (h *Harness) EnsureOAuthHandlers(t testing.TB) *oauth.Handlers {
	t.Helper()
	h.oauthHandlers.mutex.Lock()
	defer h.oauthHandlers.mutex.Unlock()

	if h.oauthHandlers.value == nil {
		publicBase, err := url.Parse(ConsoleOrigin)
		require.NoError(t, err)
		h.oauthHandlers.value = oauth.New(oauth.Config{
			PublicBase:      publicBase,
			PlatformEnabled: true,
			Admission:       oauth.NewProjectAdmission(h.ensureProjectService(t), []string{ConsoleOrigin}),
			Settings:        oauth.NewReleaseSettings(h.EnsureRuntimeResolver(t), h.EnsureOAuthSettingsService(t)),
			Clients:         h.EnsureClientDirectory(t),
			ClientDocuments: h.EnsureClientDirectory(t),
			APIs:            h.EnsureClientDirectory(t),
			AuthRequests:    service.NewAuthRequestService(h.EnsureServiceDB(t), h.EnsureKeyService(t)),
			RefreshTokens:   service.NewRefreshService(h.EnsureServiceDB(t), h.EnsureKeyService(t)),
			AgentTokens:     service.NewAgentTokenService(h.EnsureServiceDB(t), h.EnsureKeyService(t)),
			Assertions: service.NewAssertionGrantService(h.EnsureServiceDB(t), h.EnsureKeyService(t), h.EnsureTeamConnectionService(t),
				service.NewTrustedIssuerService(h.EnsureServiceDB(t)), h.TeamSubjectService(t)),
			IssuerKeys:  oauth.NewIssuerKeys(h.EnsureAssertionIssuer(t).Client()),
			SigningKeys: h.EnsureKeyService(t),
			JWKSMaxAge:  5 * time.Minute,
			// The platform issuer signs for the API and the MCP endpoint,
			// by the identifiers the security handler takes, and an
			// identity assertion gets a token for the endpoint alone.
			PlatformAPI: &oauth.ProtectedAPI{
				Identifiers:    []string{APIAudience, EndpointAudience},
				Narrowed:       []string{EndpointAudience},
				Scopes:         api.DeclaredScopes,
				Asserted:       EndpointAudience,
				AssertedScopes: api.PersonScopes,
			},
			// Every approval is a fresh sign-in.
			ApprovalClientID: ApprovalPageClientID(),
		})
	}
	return h.oauthHandlers.value
}
