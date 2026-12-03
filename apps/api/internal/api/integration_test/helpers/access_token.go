//go:build postgres_integration || spanner_integration || sqlite_integration

package helpers

import (
	"encoding/json"
	"maps"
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
// person signed in to session, as the token endpoint does when it redeems a
// code: with the project's token signing key, for audience, carrying scopes,
// and standing on the session.
func (h *Harness) AccessToken(t testing.TB, session *domain.Session, audience string, scopes ...string) string {
	t.Helper()
	require.NotNil(t, session.UserID)
	return h.signAccessToken(t, session.ProjectID, *session.UserID, "client_test_agent", audience, scopes, map[string]any{
		service.AccessTokenSessionClaim: session.ID,
	})
}

// GrantAccessToken signs an access token of the platform project's issuer as
// a refresh of grant issues it: for the grant's person and client, naming
// the grant it stands on and the session it was given in.
func (h *Harness) GrantAccessToken(t testing.TB, grant *domain.RefreshGrant, audience string, scopes ...string) string {
	t.Helper()
	return h.signAccessToken(t, grant.ProjectID, grant.UserID, grant.ClientID, audience, scopes, map[string]any{
		service.AccessTokenSessionClaim: grant.SessionID,
		service.AccessTokenGrantClaim:   grant.ID,
	})
}

func (h *Harness) signAccessToken(t testing.TB, projectID, userID, clientID, audience string, scopes []string, private map[string]any) string {
	t.Helper()
	signer, err := h.EnsureKeyService(t).GetProjectSigner(t.Context(), projectID, domain.SigningKeyPurposeToken,
		(&jose.SignerOptions{}).WithType(service.AccessTokenType))
	require.NoError(t, err)
	now := time.Now()
	claims := map[string]any{
		"iss":       AccessTokenIssuer,
		"sub":       userID,
		"aud":       []string{audience},
		"client_id": clientID,
		"iat":       now.Unix(),
		"exp":       now.Add(5 * time.Minute).Unix(),
		"jti":       "token_" + RandString(12),
		"scope":     strings.Join(scopes, " "),
	}
	maps.Copy(claims, private)
	payload, err := json.Marshal(claims)
	require.NoError(t, err)
	signed, err := signer.Sign(payload)
	require.NoError(t, err)
	token, err := signed.CompactSerialize()
	require.NoError(t, err)
	return token
}
