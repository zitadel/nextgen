//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
	api "go.zitadel.com/zitadel/v5/api"
)

var (
	reservedOnce sync.Once
	reserved     helpers.Harness
)

// reservedRootID is the reserved harness's root account (ADR 098 §2), a user
// TestRootAccountIsManagedByConfiguration creates: no other test names it.
var reservedRootID = "user_root" + helpers.RandString(8)

// reservedHarness is a deployment as `zitadel start` makes it: the reserved
// platform project (platform.bootstrap_project), no platform.operators, and
// platform.root_user_id. It shares the package's database. Every test on the
// reserved project uses this one harness: the project's keys are encrypted
// with its master key.
func reservedHarness(t *testing.T) *helpers.Harness {
	t.Helper()
	reservedOnce.Do(func() {
		reserved = helpers.Harness{DB: harness.DB, ReservedPlatformProject: true, NoOperatorsNamed: true, RootUserID: reservedRootID}
	})
	return &reserved
}

// reservedUser creates a user of the reserved platform project, a member of
// a team of its own as a bootstrap user is, and deletes it when the test ends.
func reservedUser(t *testing.T, h *helpers.Harness) string {
	t.Helper()
	platform := h.EnsurePlatformProject(t)
	userID := h.CreateUserWithTeam(t, platform.ID)
	t.Cleanup(func() {
		_ = h.EnsureServiceDB(t).Statements().DeleteUserByID(context.Background(), platform.ID, userID)
	})
	return userID
}

// reservedCookie is sessionCookieIn on the reserved harness, whose keys its
// own master key encrypts.
func reservedCookie(t *testing.T, h *helpers.Harness, userID string) *http.Cookie {
	t.Helper()
	platform := h.EnsurePlatformProject(t)
	session := h.CreateActiveSession(t, platform.ID, userID)
	crypter, err := h.EnsureKeyService(t).GetProjectCrypter(t.Context(), platform.ID, domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)
	token, err := session.Token(crypter)
	require.NoError(t, err)
	return &http.Cookie{Name: "__Host-zitadel_session", Value: token}
}

// reservedCall is consoleCall against the reserved harness's server.
func reservedCall(t *testing.T, h *helpers.Harness, cookie *http.Cookie, method, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, h.APIBaseURL(t)+path, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(cookie)
	if method != http.MethodGet {
		req.Header.Set(internalapi.CSRFHeader, internalapi.CSRFToken(cookie.Value))
	}
	resp, err := h.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(payload)
}

// reservedBearerCall is bearerCall against the reserved harness's server.
func reservedBearerCall(t *testing.T, h *helpers.Harness, bearer, method, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, h.APIBaseURL(t)+path, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+bearer)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := h.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(payload)
}

// TestCoverCheckWithoutAnOperator holds ADR 094 §4 and §7 on a deployment
// that names no operator, as `zitadel start` makes one. Its bootstrap admin
// holds no role on the platform project, so neither before ADR 094 nor after
// does anyone write another user's credentials there; whoever is made an
// admin of it stands in for the operator, under the cover check, and may
// recover an owning team without an active member (ADR 054 §8). Once an
// operator is named, those writes are the operator's again.
func TestCoverCheckWithoutAnOperator(t *testing.T) {
	t.Parallel()
	h := reservedHarness(t)
	platform := h.EnsurePlatformProject(t)
	require.Equal(t, domain.PlatformProjectID, platform.ID)

	adminID := reservedUser(t, h)
	grant := h.SeedProjectAdmin(t, platform.ID, adminID)
	t.Cleanup(func() {
		_ = h.EnsureServiceDB(t).Statements().RevokeAuthzAssignment(context.Background(), platform.ID, grant.ID)
	})
	admin := reservedCookie(t, h, adminID)

	// variables sets and removes a variable on the platform project with a
	// person's token, and answers the set's status and body.
	variables := func(t *testing.T, userID string) (int, string) {
		t.Helper()
		token := h.AccessToken(t, h.CreateActiveSession(t, platform.ID, userID), helpers.APIAudience, "variable.write")
		name := "AGENT_" + strings.ToUpper(helpers.RandString(8))
		status, body := reservedBearerCall(t, h, token, http.MethodPatch, "/platform/variables", `{"`+name+`":"set"}`)
		if status == http.StatusOK {
			removed, answer := reservedBearerCall(t, h, token, http.MethodDelete, "/platform/variables/"+name, "")
			require.Less(t, removed, 300, answer)
		}
		return status, body
	}

	// The cases run in order: the last names an operator.
	t.Run("an admin of the platform project does not stand in for the operator on its sign-in configuration", func(t *testing.T) {
		// No cover check holds what an identity provider or a release signs
		// someone in as, so no person writes it until an operator is named.
		status, body := variables(t, adminID)
		assert.Equal(t, http.StatusForbidden, status, body)
		assert.Contains(t, body, "names none")
	})

	t.Run("the bootstrap admin, who holds no role on the platform project, writes no other user", func(t *testing.T) {
		bootstrapAdmin := reservedCookie(t, h, reservedUser(t, h))
		status, body := reservedCall(t, h, bootstrapAdmin, http.MethodDelete, "/platform/users/"+reservedUser(t, h), "")
		assert.Equal(t, http.StatusNotFound, status, "the gate answers a caller without a foothold as it answers an unknown user: %s", body)
	})

	t.Run("an admin of the platform project deletes, resets and re-identifies a user who holds nothing elsewhere", func(t *testing.T) {
		status, body := reservedCall(t, h, admin, http.MethodPatch, "/platform/users/"+reservedUser(t, h),
			`{"attributes":{"email":"renamed-`+helpers.RandString(6)+`@example.com"}}`)
		assert.Equal(t, http.StatusOK, status, body)

		// The credential tier takes no session cookie yet (ADR 094 §5), so the
		// reset is a secret's of the platform project, an admin of it like
		// the session above.
		secret, err := helpers.NewApiClient(h.EnsureTestServer(t).URL)
		require.NoError(t, err)
		h.SetProjectSecretOnApiClient(t, secret, platform)
		reset, err := secret.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "a long enough password 1!"},
			api.SetUserPasswordParams{ProjectID: api.ProjectID(domain.PlatformProjectID), UserID: api.UserID(reservedUser(t, h))})
		require.NoError(t, err)
		// The project has no deployment, so the password policy the write
		// reads next is not found: that answer comes from the service, past
		// every permission check.
		answered, ok := reset.(*api.SetUserPasswordConflict)
		require.True(t, ok, helpers.MustMarshal(t, reset))
		assert.Equal(t, "rel.no_default", answered.RelNoDefault.Code, helpers.MustMarshal(t, reset))

		status, body = reservedCall(t, h, admin, http.MethodDelete, "/platform/users/"+reservedUser(t, h), "")
		assert.Equal(t, http.StatusNoContent, status, body)
	})

	t.Run("the cover check still holds the admin", func(t *testing.T) {
		customer, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		grantee := reservedUser(t, h)
		h.SeedProjectViewer(t, customer.ID, grantee)
		status, body := reservedCall(t, h, admin, http.MethodDelete, "/platform/users/"+grantee, "")
		_, reason := coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason)
	})

	t.Run("the cover check holds the admin's personal access token as it holds their session", func(t *testing.T) {
		// A PAT acts as its owner (ADR 095), so it writes a user its owner
		// covers and is refused one who holds more, for the same reason.
		status, body := reservedCall(t, h, admin, http.MethodPost, personalAccessTokens,
			patBody("cover "+helpers.RandString(6), "user.write", "user.delete"))
		require.Equal(t, http.StatusCreated, status, body)
		pat := decodePAT(t, body)

		status, body = reservedBearerCall(t, h, pat.Token, http.MethodPatch, "/platform/users/"+reservedUser(t, h),
			`{"attributes":{"email":"renamed-`+helpers.RandString(6)+`@example.com"}}`)
		assert.Equal(t, http.StatusOK, status, body)

		customer, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		grantee := reservedUser(t, h)
		h.SeedProjectViewer(t, customer.ID, grantee)
		for _, write := range []struct{ method, body string }{
			{http.MethodPatch, `{"attributes":{"email":"taken-` + helpers.RandString(6) + `@example.com"}}`},
			{http.MethodDelete, ""},
		} {
			status, body = reservedBearerCall(t, h, pat.Token, write.method, "/platform/users/"+grantee, write.body)
			_, reason := coverRefusal(t, status, body)
			assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason, write.method)
		}
	})

	ownerless := createLastOwnerTeam(t, platform.ID)
	customer, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	h.SeedOwningTeam(t, customer.ID, ownerless.ID)
	t.Cleanup(func() {
		_, _ = h.EnsureServiceDB(t).Statements().DeactivateTeam(context.Background(), platform.ID, ownerless.ID)
	})

	t.Run("an admin of the platform project recovers an owning team without an active member", func(t *testing.T) {
		status, body := reservedCall(t, h, admin, http.MethodDelete, "/platform/teams/"+ownerless.ID+"/memberships/"+reservedUser(t, h), "")
		_, reason := coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason, "the recovery adds a member, it removes none")

		recovered := reservedUser(t, h)
		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/teams/"+ownerless.ID+"/memberships", `{"user_id":"`+recovered+`"}`)
		require.Equal(t, http.StatusCreated, status, body)

		opts := events.ListOptions(platform.ID, 100)
		opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldActorID), adminID))
		page, err := h.EnsureServiceDB(t).Statements().ListEvents(t.Context(), opts)
		require.NoError(t, err)
		marked := false
		for _, ev := range page.Items {
			var meta domain.EventMetadata
			require.NoError(t, json.Unmarshal(ev.Metadata, &meta))
			if meta.Authorization != nil && meta.Authorization.Path == domain.EventAuthorizationPathOwningTeamRecovery {
				marked = true
			}
		}
		assert.True(t, marked, "the recovery is marked in the platform project's events")

		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/teams/"+ownerless.ID+"/memberships", `{"user_id":"`+reservedUser(t, h)+`"}`)
		_, reason = coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason, "a recovered team is a healthy one: its members add the next")
	})

	t.Run("deactivating a lifecycle team does not make an owning team ownerless for a recovery", func(t *testing.T) {
		// The only member of a team that owns a customer project has their
		// lifecycle owned by another team; deactivating that team would
		// deactivate them and leave the owning team for a recovery.
		memberID, lifecycleTeamID := h.CreateUserOwnedByTeam(t, platform.ID)
		t.Cleanup(func() {
			_ = h.EnsureServiceDB(t).Statements().DeleteUserByID(context.Background(), platform.ID, memberID)
		})
		owning := createLastOwnerTeam(t, platform.ID, memberID)
		owned, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		h.SeedOwningTeam(t, owned.ID, owning.ID)
		t.Cleanup(func() {
			_, _ = h.EnsureServiceDB(t).Statements().DeactivateTeam(context.Background(), platform.ID, owning.ID)
		})

		secret, err := helpers.NewApiClient(h.EnsureTestServer(t).URL)
		require.NoError(t, err)
		h.SetProjectSecretOnApiClient(t, secret, platform)
		resp, err := secret.DeactivateTeam(t.Context(), api.DeactivateTeamParams{ProjectID: api.ProjectID(domain.PlatformProjectID), TeamID: api.TeamID(lifecycleTeamID)})
		require.NoError(t, err)
		refused, ok := resp.(*api.DeactivateTeamForbidden)
		require.True(t, ok, "deactivating a team that owns accounts' lifecycles is an operator's: %s", helpers.MustMarshal(t, resp))
		_, reason := coverRefusal(t, http.StatusForbidden, string(helpers.MustMarshal(t, refused)))
		assert.Equal(t, domain.AuthzRefusalOperatorsOnly, reason)

		// Nor does an admin create an account under such a team: for a request
		// that names only the owner, this is the handler's one check on the
		// team the user ends up in.
		status, body := reservedCall(t, h, admin, http.MethodPost,
			"/platform/users?lifecycle_owner_team_id="+lifecycleTeamID,
			string(helpers.MustMarshal(t, map[string]any{
				"schema":     test_data.UserSchemaURL,
				"attributes": h.EnsureTestData(t).Generator.GenerateUser(t, "cover.lifecycleowner@example.com"),
			})))
		_, reason = coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOperatorsOnly, reason, "creating a user a team owns is an operator's on the platform project")

		// Whoever deactivates it, the cascade may not end the project's last owner.
		err = h.EnsureTeamService(t).Delete(t.Context(), platform.ID, lifecycleTeamID)
		require.ErrorIs(t, err, domain.ErrProjectLastOwner([]string{owned.ID}))

		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/teams/"+owning.ID+"/memberships", `{"user_id":"`+reservedUser(t, h)+`"}`)
		_, reason = coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason, "the owning team kept its member, so there is nothing to recover")
	})

	// platform.operators lists an operator whose user is not seeded yet, or
	// whose account was deleted: the configuration names one and no grant is
	// live. The configuration decides, so the admins still stand in for no one.
	t.Run("an operator the configuration names but nobody seeded leaves the admins no stand-in", func(t *testing.T) {
		h.EnsureHandler(t).WithPlatformOperatorsNamed(true)
		t.Cleanup(func() { h.EnsureHandler(t).WithPlatformOperatorsNamed(false) })
		live, err := h.EnsureServiceDB(t).Statements().ListActiveAuthzAssignmentsByRelation(t.Context(),
			platform.ID, domain.AuthzObjectTypePlatform, domain.AuthzRelationOperator)
		require.NoError(t, err)
		require.Empty(t, live, "no operator's grant is live")

		status, body := reservedCall(t, h, admin, http.MethodDelete, "/platform/users/"+reservedUser(t, h), "")
		_, reason := coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOperatorsOnly, reason)

		empty := createLastOwnerTeam(t, platform.ID)
		other, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		h.SeedOwningTeam(t, other.ID, empty.ID)
		t.Cleanup(func() {
			_, _ = h.EnsureServiceDB(t).Statements().DeactivateTeam(context.Background(), platform.ID, empty.ID)
		})
		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/teams/"+empty.ID+"/memberships", `{"user_id":"`+reservedUser(t, h)+`"}`)
		_, reason = coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason, "recovery is the named operator's")
	})

	t.Run("once an operator is named, the platform project's admins are no operators", func(t *testing.T) {
		// As listing one in platform.operators does: the configuration names
		// the operator, and seeding grants them.
		h.EnsureHandler(t).WithPlatformOperatorsNamed(true)
		t.Cleanup(func() { h.EnsureHandler(t).WithPlatformOperatorsNamed(false) })
		operatorID := reservedUser(t, h)
		named := domain.NewPlatformOperatorAssignment(platform.ID, operatorID)
		require.NoError(t, h.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(), named))
		t.Cleanup(func() {
			_ = h.EnsureServiceDB(t).Statements().RevokeAuthzAssignment(context.Background(), platform.ID, named.ID)
		})

		status, body := reservedCall(t, h, admin, http.MethodDelete, "/platform/users/"+reservedUser(t, h), "")
		_, reason := coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOperatorsOnly, reason)

		empty := createLastOwnerTeam(t, platform.ID)
		other, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		h.SeedOwningTeam(t, other.ID, empty.ID)
		t.Cleanup(func() {
			_, _ = h.EnsureServiceDB(t).Statements().DeactivateTeam(context.Background(), platform.ID, empty.ID)
		})
		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/teams/"+empty.ID+"/memberships", `{"user_id":"`+reservedUser(t, h)+`"}`)
		_, reason = coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason, "recovery is the operator's")

		operator := reservedCookie(t, h, operatorID)
		status, body = reservedCall(t, h, operator, http.MethodPost, "/platform/teams/"+empty.ID+"/memberships", `{"user_id":"`+reservedUser(t, h)+`"}`)
		assert.Equal(t, http.StatusCreated, status, body)

		// The platform project's sign-in configuration is the operator's too
		// (ADR 094 §5): its admin's token is refused, the operator's is not.
		status, body = variables(t, adminID)
		assert.Equal(t, http.StatusForbidden, status, body)
		assert.Contains(t, body, "platform operators")
		status, body = variables(t, operatorID)
		assert.Equal(t, http.StatusOK, status, body)
	})
}
