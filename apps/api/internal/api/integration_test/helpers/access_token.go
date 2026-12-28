//go:build postgres_integration || sqlite_integration

package helpers

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
	"github.com/zitadel/nextgen/internal/service"
)

// What the harness's security handler takes a person's access token for: the
// issuer the platform project's tokens name, and the identifiers of the API
// and of the MCP endpoint. A DPoP proof names a URL on PublicBase, which is
// not where the test server listens: the server goes by its configured
// address.
const (
	PublicBase        = "https://zitadel.test"
	AccessTokenIssuer = "https://zitadel.test/oauth"
	APIAudience       = "https://zitadel.test/api/v1"
	EndpointAudience  = "https://zitadel.test/api/v1/mcp"
)

// AccessToken signs an access token of the platform project's issuer for the
// person signed in to session, as the token endpoint does: with the project's
// token signing key, for audience, carrying scopes.
func (h *Harness) AccessToken(t testing.TB, session *domain.Session, audience string, scopes ...string) string {
	t.Helper()
	return h.signAccessToken(t, session, audience, scopes, nil)
}

// BoundAccessToken is AccessToken, bound to key.
func (h *Harness) BoundAccessToken(t testing.TB, key dpoptest.Key, session *domain.Session, audience string, scopes ...string) string {
	t.Helper()
	return h.signAccessToken(t, session, audience, scopes, map[string]any{"cnf": map[string]any{"jkt": key.Thumbprint}})
}

func (h *Harness) signAccessToken(t testing.TB, session *domain.Session, audience string, scopes []string, more map[string]any) string {
	t.Helper()
	require.NotNil(t, session.UserID)
	signer, err := h.EnsureKeyService(t).GetProjectSigner(t.Context(), session.ProjectID, domain.SigningKeyPurposeToken,
		(&jose.SignerOptions{}).WithType(service.AccessTokenType))
	require.NoError(t, err)
	now := time.Now()
	claims := map[string]any{
		"iss":                           AccessTokenIssuer,
		"sub":                           *session.UserID,
		"aud":                           []string{audience},
		"client_id":                     "client_test_agent",
		"iat":                           now.Unix(),
		"exp":                           now.Add(5 * time.Minute).Unix(),
		"jti":                           "token_" + RandString(12),
		"scope":                         strings.Join(scopes, " "),
		service.AccessTokenSessionClaim: session.ID,
	}
	maps.Copy(claims, more)
	payload, err := json.Marshal(claims)
	require.NoError(t, err)
	signed, err := signer.Sign(payload)
	require.NoError(t, err)
	token, err := signed.CompactSerialize()
	require.NoError(t, err)
	return token
}

// WithProofs reads the DPoP proof of a request as the server does, in front
// of the API and of the MCP endpoint.
func WithProofs(t testing.TB, next http.Handler) http.Handler {
	t.Helper()
	publicBase, err := url.Parse(PublicBase)
	require.NoError(t, err)
	return dpop.Middleware(publicBase, time.Minute)(next)
}
