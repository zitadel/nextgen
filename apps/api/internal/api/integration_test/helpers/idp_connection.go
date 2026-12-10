//go:build postgres_integration || sqlite_integration

package helpers

import (
	"testing"

	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

func (h *Harness) EnsureIDPConnectionService(t testing.TB) service.IDPConnectionService {
	t.Helper()
	h.idpConnectionService.mutex.Lock()
	defer h.idpConnectionService.mutex.Unlock()

	if h.idpConnectionService.value == nil {
		h.idpConnectionService.value = service.NewIDPConnectionService(
			h.EnsureServiceDB(t),
			h.EnsureSchemaValidator(t),
		)
	}
	return h.idpConnectionService.value
}

// EnsureTeamConnectionService is the service of teams' own connections,
// shared by the API handler, the flow engine and the SSO callback.
func (h *Harness) EnsureTeamConnectionService(t testing.TB) *service.TeamConnectionService {
	t.Helper()
	h.teamConnections.mutex.Lock()
	defer h.teamConnections.mutex.Unlock()

	if h.teamConnections.value == nil {
		h.teamConnections.value = service.NewTeamConnectionService(
			h.EnsureServiceDB(t),
			h.EnsureSchemaValidator(t),
			h.EnsureKeyService(t),
		)
	}
	return h.teamConnections.value
}

// OIDCConnection is a minimal valid OIDC connection document. Tests change the
// fields they are about on the returned value.
func OIDCConnection(slug string) api.IdpConnection {
	return api.IdpConnection{
		Slug:        slug,
		Protocol:    api.IdpProtocolOidc,
		DisplayName: "Google",
		Oidc: api.NewOptIdpConnectionOidc(api.IdpConnectionOidc{
			Issuer:       "https://accounts.google.com",
			ClientID:     "google-client",
			ClientSecret: "${{ GOOGLE_CLIENT_SECRET }}",
			Scopes:       []string{"openid"},
		}),
	}
}

// TeamSubjectService finds or creates the user a team connection's
// provider asserts, as an identity assertion grant asks it to.
func (h *Harness) TeamSubjectService(t testing.TB) *service.TeamSubjectService {
	t.Helper()
	return service.NewTeamSubjectService(
		h.EnsureServiceDB(t),
		h.EnsureTeamConnectionService(t),
		h.EnsureFlowService(t),
		h.EnsureUserService(t),
		h.EnsureSchemaStore(t),
		BuiltinSchemaBases(),
	)
}
