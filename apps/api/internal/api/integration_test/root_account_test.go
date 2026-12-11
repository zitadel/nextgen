//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// createRootUser creates a user of the reserved platform project with email
// and no team, as the root account's bootstrap document makes it, and
// deletes it when the test ends.
func createRootUser(t *testing.T, h *helpers.Harness, projectID, userID, email string) {
	t.Helper()
	attr, err := domain.NewCreateAttribute("email", email, domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, h.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:  projectID,
		SchemaURL:  apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
		ID:         userID,
		Attributes: domain.CreateAttributes{*attr},
	}))
	t.Cleanup(func() {
		_ = h.EnsureServiceDB(t).Statements().DeleteUserByID(context.Background(), projectID, userID)
	})
}

// rootProtected asserts the API refused the call with user.root_protected.
func rootProtected(t *testing.T, status int, body string) {
	t.Helper()
	assert.Equal(t, http.StatusForbidden, status, body)
	assert.Contains(t, body, `"code":"user.root_protected"`)
}

// TestRootAccountChokepoints holds ADR 098 §2: nothing in the API changes
// the root account but the root account itself, and nothing hands it a
// team, a grant or a token. Each subtest is one chokepoint of
// internal/api/root.go; a new write that can change a user or give one
// access adds its own here.
//
// The reserved harness names no platform operator, so an admin of the
// platform project stands in for one under the cover check (ADR 094): the
// most a caller other than the root account can hold over it.
func TestRootAccountChokepoints(t *testing.T) {
	t.Parallel()
	rootID := reservedRootID
	rootEmail := strings.ToLower(helpers.RandString(10)) + "@example.com"
	h := reservedHarness(t)
	platform := h.EnsurePlatformProject(t)
	require.Equal(t, domain.PlatformProjectID, platform.ID)
	createRootUser(t, h, platform.ID, rootID, rootEmail)

	adminID := reservedUser(t, h)
	platformAdmin := h.SeedProjectAdmin(t, platform.ID, adminID)
	t.Cleanup(func() {
		_ = h.EnsureServiceDB(t).Statements().RevokeAuthzAssignment(context.Background(), platform.ID, platformAdmin.ID)
	})
	admin := reservedCookie(t, h, adminID)
	root := reservedCookie(t, h, rootID)

	// A customer project the admin administers, where a grant or an
	// invitation would give the root account a role.
	customer, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	h.SeedProjectAdmin(t, customer.ID, adminID)
	owners, err := h.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: platform.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = h.EnsureServiceDB(t).Statements().DeactivateTeam(context.Background(), platform.ID, owners.ID)
	})
	h.SeedOwningTeam(t, customer.ID, owners.ID) // claimed: it grants and invites

	t.Run("no one else deletes it", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, admin, http.MethodDelete, "/users/"+rootID, "")
		rootProtected(t, status, body)
	})

	t.Run("no one else changes its attributes", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, admin, http.MethodPatch, "/users/"+rootID,
			`{"attributes":{"email":"taken-`+helpers.RandString(6)+`@example.com"}}`)
		rootProtected(t, status, body)
	})

	t.Run("no one else sets its password", func(t *testing.T) {
		t.Parallel()
		// The credential tier takes a project secret of the platform project
		// (ADR 094 §5): the strongest credential short of the root's own.
		secret, err := helpers.NewApiClient(h.EnsureTestServer(t).URL)
		require.NoError(t, err)
		h.SetProjectSecretOnApiClient(t, secret, platform)
		reset, err := secret.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "a long enough password 1!"},
			api.SetUserPasswordParams{UserID: api.UserID(rootID)})
		require.NoError(t, err)
		answered, ok := reset.(*api.SetUserPasswordErrorResponseStatusCode)
		require.True(t, ok, helpers.MustMarshal(t, reset))
		rootProtected(t, answered.StatusCode, string(helpers.MustMarshal(t, answered.Response)))
	})

	t.Run("it joins no team", func(t *testing.T) {
		t.Parallel()
		team, err := h.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: platform.ID, Name: helpers.TeamName()})
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = h.EnsureServiceDB(t).Statements().DeactivateTeam(context.Background(), platform.ID, team.ID)
		})
		status, body := reservedCall(t, h, admin, http.MethodPost, "/teams/"+team.ID+"/memberships", `{"user_id":"`+rootID+`"}`)
		rootProtected(t, status, body)
	})

	t.Run("it takes no grant by its id", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, admin, http.MethodPost, "/grants?project_id="+url.QueryEscape(customer.ID),
			`{"relation":"viewer","user":{"user_id":"`+rootID+`"}}`)
		rootProtected(t, status, body)
	})

	t.Run("it takes no grant by its address, and the answer does not say so", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, admin, http.MethodPost, "/grants?project_id="+url.QueryEscape(customer.ID),
			`{"relation":"viewer","user":{"identifier":"`+rootEmail+`"}}`)
		assert.Equal(t, http.StatusAccepted, status, "answered as an address no user has: %s", body)
		held, err := h.EnsureServiceDB(t).Statements().ListAuthzAssignments(t.Context(), customer.ID, domain.AuthzPrincipalTypeUser, rootID, false)
		require.NoError(t, err)
		assert.Empty(t, held)
	})

	t.Run("it accepts no invitation", func(t *testing.T) {
		t.Parallel()
		inviter, err := helpers.NewApiClient(h.EnsureTestServer(t).URL)
		require.NoError(t, err)
		inviter.SetSessionToken(admin.Value)
		resp, err := inviter.CreateInvitation(t.Context(),
			api.NewCreateInvitationProjectMemberRequestCreateInvitationRequest(projectMemberInvitation(api.InvitationProjectMemberPayloadRelationViewer, "")),
			api.CreateInvitationParams{ProjectID: api.ProjectID(customer.ID)})
		require.NoError(t, err)
		created, ok := resp.(*api.CreateInvitationResponse)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		member, ok := created.GetCreateInvitationProjectMemberResponse()
		require.True(t, ok)
		link, err := url.Parse(member.Link)
		require.NoError(t, err)
		token, ok := strings.CutPrefix(link.Fragment, "token=")
		require.True(t, ok, link.Fragment)

		body, err := json.Marshal(map[string]string{"token": token})
		require.NoError(t, err)
		status, answer := reservedCall(t, h, root, http.MethodPost, "/invitations/accept", string(body))
		rootProtected(t, status, answer)
	})

	t.Run("no one else ends its sessions", func(t *testing.T) {
		t.Parallel()
		session := h.CreateActiveSession(t, platform.ID, rootID)
		revoker := h.AccessToken(t, h.CreateActiveSession(t, platform.ID, adminID), helpers.APIAudience, "session.delete")
		status, body := reservedBearerCall(t, h, revoker, http.MethodDelete, "/sessions/"+session.ID, "")
		rootProtected(t, status, body)
		// A session of its own, not the one the other subtests share.
		status, body = reservedCall(t, h, reservedCookie(t, h, rootID), http.MethodDelete, "/sessions/me", "")
		assert.Less(t, status, 300, "it signs itself out: %s", body)
	})

	t.Run("it holds no personal access token", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodPost, personalAccessTokens, patBody("root "+helpers.RandString(6), "user.read"))
		rootProtected(t, status, body)
	})

	t.Run("the API takes no token issued for it", func(t *testing.T) {
		t.Parallel()
		// Issued below the API, as a client the platform issuer signed in
		// before the account became root would hold it.
		session := h.CreateActiveSession(t, platform.ID, rootID)
		access := h.AccessToken(t, session, helpers.APIAudience, "user.read")
		status, body := reservedBearerCall(t, h, access, http.MethodGet, "/users/me", "")
		assert.Equal(t, http.StatusUnauthorized, status, body)

		_, pat, err := h.PersonalAccessTokenService(t).Create(t.Context(), service.CreatePersonalAccessTokenInput{
			ProjectID: platform.ID, UserID: rootID, Name: "root " + helpers.RandString(6),
			Scopes: []string{"user.read"}, ExpiresAt: time.Now().Add(time.Hour), SessionID: session.ID,
		})
		require.NoError(t, err)
		status, body = reservedBearerCall(t, h, pat, http.MethodGet, "/users/me", "")
		assert.Equal(t, http.StatusUnauthorized, status, body)
	})

	t.Run("it changes itself", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodPatch, "/users/me",
			`{"attributes":{"email":"`+rootEmail+`"}}`)
		assert.Equal(t, http.StatusOK, status, body)
	})

	t.Run("its own session reads it", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodGet, "/users/me", "")
		assert.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, rootID)
	})
}

// TestRootAccountMatchesNoConnection holds ADR 098 §2 for Cross App Access:
// an identity assertion that names the root account's email gets no token,
// though its connection's domains take that address.
func TestRootAccountMatchesNoConnection(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	member := newTrustedPlatformMember(t, platform.ID, apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL))
	rootID := "user_" + helpers.RandString(8)
	rootEmail := "root-" + strings.ToLower(helpers.RandString(6)) + "@" + member.domain()
	createRootUser(t, &harness, platform.ID, rootID, rootEmail)

	scopes, err := internalapi.AssertionScopes()
	require.NoError(t, err)
	grant := func(t *testing.T, grants *service.AssertionGrantService, email string) error {
		t.Helper()
		trusted, err := grants.Trusted(t.Context(), platform.ID, member.issuer)
		require.NoError(t, err)
		require.NotNil(t, trusted)
		_, err = grants.Grant(middleware.WithCorrelation(t.Context()), service.AssertionGrantInput{
			ProjectID: platform.ID,
			Issuer:    helpers.AccessTokenIssuer,
			Trusted:   trusted,
			Email:     email,
			JTI:       helpers.RandString(16),
			ExpiresAt: time.Now().Add(4 * time.Minute),
			ClientID:  claudeClient,
			Resource:  helpers.EndpointAudience,
			Scopes:    scopes,
		})
		return err
	}

	unnamed := service.NewAssertionGrantService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t), domain.RootAccount{})
	require.NoError(t, grant(t, unnamed, rootEmail), "any other user at the connection's domains is matched")

	named := service.NewAssertionGrantService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t),
		domain.RootAccount{ProjectID: platform.ID, UserID: rootID})
	assert.ErrorIs(t, grant(t, named, rootEmail), domain.ErrUserNotFound(), "answered as an address no user has")
	require.NoError(t, grant(t, named, member.email), "the connection still matches everyone else")
}
