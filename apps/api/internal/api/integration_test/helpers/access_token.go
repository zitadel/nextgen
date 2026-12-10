//go:build postgres_integration || sqlite_integration

package helpers

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// What the harness's security handler takes a person's access token for: the
// issuer the platform project's tokens name, and the identifiers of the API
// and of the MCP endpoint.
const (
	AccessTokenIssuer = "https://zitadel.test/oauth"
	APIAudience       = "https://zitadel.test/api/v1"
	EndpointAudience  = "https://zitadel.test/api/v1/mcp"
)

// AccessToken signs an access token of the platform project's issuer for the
// person signed in to session, as the token endpoint does: with the project's
// token signing key, for audience, carrying scopes.
func (h *Harness) AccessToken(t testing.TB, session *domain.Session, audience string, scopes ...string) string {
	t.Helper()
	require.NotNil(t, session.UserID)
	signer, err := h.EnsureKeyService(t).GetProjectSigner(t.Context(), session.ProjectID, domain.SigningKeyPurposeToken,
		(&jose.SignerOptions{}).WithType(service.AccessTokenType))
	require.NoError(t, err)
	now := time.Now()
	claims, err := json.Marshal(map[string]any{
		"iss":                           AccessTokenIssuer,
		"sub":                           *session.UserID,
		"aud":                           []string{audience},
		"client_id":                     "client_test_agent",
		"iat":                           now.Unix(),
		"exp":                           now.Add(5 * time.Minute).Unix(),
		"jti":                           "token_" + RandString(12),
		"scope":                         strings.Join(scopes, " "),
		service.AccessTokenSessionClaim: session.ID,
	})
	require.NoError(t, err)
	signed, err := signer.Sign(claims)
	require.NoError(t, err)
	token, err := signed.CompactSerialize()
	require.NoError(t, err)
	return token
}

// ProjectAccessToken signs an access token of a project's issuer for the
// person signed in to session, as the project's token endpoint does for
// clientID: with the project's token signing key, for audience.
func (h *Harness) ProjectAccessToken(t testing.TB, session *domain.Session, issuer, clientID, audience string, scopes ...string) string {
	t.Helper()
	require.NotNil(t, session.UserID)
	signer, err := h.EnsureKeyService(t).GetProjectSigner(t.Context(), session.ProjectID, domain.SigningKeyPurposeToken,
		(&jose.SignerOptions{}).WithType(service.AccessTokenType))
	require.NoError(t, err)
	now := time.Now()
	claims, err := json.Marshal(map[string]any{
		"iss":                           issuer,
		"sub":                           *session.UserID,
		"aud":                           []string{audience},
		"client_id":                     clientID,
		"iat":                           now.Unix(),
		"exp":                           now.Add(5 * time.Minute).Unix(),
		"jti":                           "token_" + RandString(12),
		"scope":                         strings.Join(scopes, " "),
		service.AccessTokenSessionClaim: session.ID,
	})
	require.NoError(t, err)
	signed, err := signer.Sign(claims)
	require.NoError(t, err)
	token, err := signed.CompactSerialize()
	require.NoError(t, err)
	return token
}
