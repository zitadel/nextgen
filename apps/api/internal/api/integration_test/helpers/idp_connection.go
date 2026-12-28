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

// OIDCConnection is a minimal valid OIDC connection document. Tests change the
// fields they are about on the returned value.
func OIDCConnection(slug string) api.Connection {
	return api.Connection{
		Slug:        slug,
		Protocol:    api.NewOptConnectionProtocol(api.ConnectionProtocolOidc),
		DisplayName: "Google",
		Oidc: api.NewOptConnectionOidc(api.ConnectionOidc{
			Issuer:       "https://accounts.google.com",
			ClientID:     "google-client",
			ClientSecret: api.NewOptString("${{ GOOGLE_CLIENT_SECRET }}"),
			Scopes:       []string{"openid"},
		}),
	}
}
