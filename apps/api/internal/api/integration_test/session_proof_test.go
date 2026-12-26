//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// A step-up sign-in runs against an existing session and inherits its verified
// factors, so a caller that names a session_id also sends that session's own
// token. A session id alone, or with another session's token, is refused before
// any attempt is linked to the session. A sign-in takes no session_id at all.
func TestStepUpRequiresSessionProof(t *testing.T) {
	project, _ := attemptProject(t)
	client := attemptClient(t, project)
	own := newAnonymousSession(t, client, project)

	createAttempt := func(t *testing.T, sessionID api.SessionID, token *string) api.CreateAuthAttemptRes {
		t.Helper()
		req := &api.CreateAuthAttemptRequest{
			SessionID: api.NewOptNilSessionID(sessionID),
		}
		if token != nil {
			req.SessionToken = api.NewOptSessionProofToken(api.SessionProofToken(*token))
		}
		resp, err := client.CreateAuthAttempt(t.Context(), req, api.CreateAuthAttemptParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		return resp
	}

	t.Run("session id alone is refused", func(t *testing.T) {
		requireAttemptRefused(t, createAttempt(t, own.Session.SessionID, nil))
	})
	t.Run("the session's own token links the attempt", func(t *testing.T) {
		resp := createAttempt(t, own.Session.SessionID, &own.SessionToken)
		require.IsType(t, &api.AuthAttemptResponse{}, resp, helpers.MustMarshal(t, resp))
		linked, ok := resp.(*api.AuthAttemptResponse).SessionID.Get()
		require.True(t, ok, "attempt not linked to the session")
		assert.Equal(t, own.Session.SessionID, linked)
	})

}

// newAnonymousSession creates a building session over HTTP, so its
// session_token has a stored token record and the proof runs introspection's
// full path, the revocation and expiry lookup included. A session seeded in
// storage has no record, and Harness.SessionToken would mint it a token that
// introspection accepts without that lookup.
func newAnonymousSession(t *testing.T, client *helpers.ApiClient, project *domain.Project) api.SessionWithTokenResponse {
	t.Helper()
	resp, err := client.CreateSession(t.Context(), &api.CreateSessionRequest{}, api.CreateSessionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.SessionWithTokenResponseHeaders).Response
}

// requireAttemptRefused asserts the proof refusal itself, so a broken endpoint
// or another validation error cannot pass for it.
func requireAttemptRefused(t *testing.T, resp api.CreateAuthAttemptRes) {
	t.Helper()
	refused, ok := resp.(*api.CreateAuthAttemptBadRequest)
	require.True(t, ok, "expected a refusal, got %s", helpers.MustMarshal(t, resp))
	require.Equal(t, api.AttInvalidRequestCreateAuthAttemptBadRequest, refused.Type, helpers.MustMarshal(t, refused))
}
