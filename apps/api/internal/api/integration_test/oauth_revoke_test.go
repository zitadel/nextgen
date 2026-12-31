//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// revoke posts form to the project's revocation endpoint (RFC 7009) as the
// client and returns the status with the error body, if any.
func (r refreshRun) revoke(t *testing.T, form url.Values) (*http.Response, map[string]any) {
	t.Helper()
	return r.post(t, "revoke", form)
}

// revokedReasons are the reasons of the auth.token.revoked events about the
// fixture's person, oldest first.
func revokedReasons(t *testing.T, f signInFixture) []string {
	t.Helper()
	opts := events.ListOptions(f.project.ID, 100)
	opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldUserID), f.userID))
	page, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), opts)
	require.NoError(t, err)
	var reasons []string
	for i := len(page.Items) - 1; i >= 0; i-- {
		ev := page.Items[i]
		if ev.EventType != domain.EventTypeAuthTokenRevoked {
			continue
		}
		var payload domain.AuthTokenRevokedPayload
		require.NoError(t, json.Unmarshal(ev.Payload, &payload))
		// Session-token rotation on exchange writes an empty-reason revoke;
		// these cases assert the grant-level reasons only.
		if payload.Reason == "" {
			continue
		}
		reasons = append(reasons, payload.Reason)
	}
	return reasons
}

// TestOAuthRevocationEndsTheGrant is RFC 7009 as a client runs it: the
// client revokes its refresh token, and the grant ends with it. A token of
// another client, and an access token, are refused; text that is no token is
// answered as revoked (ADR 082, amendment of 2026-12-03).
func TestOAuthRevocationEndsTheGrant(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	keeper := refreshRun{f: f, clientID: signInKeeperClient}
	tokens, _ := keeper.grant(t, "offline_access")
	refreshToken := refreshTokenOf(t, tokens)
	access, ok := tokens["access_token"].(string)
	require.True(t, ok, tokens)

	other := refreshRun{f: f, clientID: signInOwnClient}
	resp, body := other.revoke(t, url.Values{"token": {refreshToken}})
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
	assert.Equal(t, "invalid_grant", body["error"])

	resp, body = keeper.revoke(t, url.Values{"token": {access}})
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
	assert.Equal(t, "unsupported_token_type", body["error"])

	resp, body = keeper.revoke(t, url.Values{"token": {"not-a-token"}})
	require.Equal(t, http.StatusOK, resp.StatusCode, body)

	resp, body = keeper.revoke(t, url.Values{"token": {refreshToken}, "token_type_hint": {"refresh_token"}})
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	resp, body = keeper.refresh(t, refreshToken)
	requireInvalidGrant(t, resp, body)
	assert.Equal(t, []string{domain.AuthTokenRevokedReasonClientRevoked}, revokedReasons(t, f))

	resp, body = keeper.revoke(t, url.Values{"token": {refreshToken}})
	require.Equal(t, http.StatusOK, resp.StatusCode, "a grant already ended is revoked again without error: %v", body)
}

// TestOAuthAnAdminRevokesAPersonsGrants is revokeUserConsents: an admin of
// the project ends every grant the person gave, and their clients can no
// longer refresh.
func TestOAuthAnAdminRevokesAPersonsGrants(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	keeper := refreshRun{f: f, clientID: signInKeeperClient}
	tokens, _ := keeper.grant(t, "offline_access")
	refreshToken := refreshTokenOf(t, tokens)

	revoked, err := f.client.RevokeUserConsents(t.Context(), api.RevokeUserConsentsParams{ProjectID: f.client.ProjectID(t), UserID: api.UserID(f.userID)})
	require.NoError(t, err)
	require.IsType(t, &api.RevokeUserConsentsNoContent{}, revoked, "%v", revoked)

	resp, body := keeper.refresh(t, refreshToken)
	requireInvalidGrant(t, resp, body)

	again, err := f.client.RevokeUserConsents(t.Context(), api.RevokeUserConsentsParams{ProjectID: f.client.ProjectID(t), UserID: api.UserID(f.userID)})
	require.NoError(t, err)
	assert.IsType(t, &api.RevokeUserConsentsNoContent{}, again, "nothing left to revoke is no error")
	assert.Equal(t, []string{domain.AuthTokenRevokedReasonAdminRevoked, domain.AuthTokenRevokedReasonAdminRevoked}, revokedReasons(t, f),
		"each call by an administrator is recorded, the second with nothing left to end")
}
