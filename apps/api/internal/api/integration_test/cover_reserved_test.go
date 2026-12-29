//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
)

var (
	reservedOnce sync.Once
	reserved     helpers.Harness
)

// reservedRootID is the reserved harness's root account (ADR 098 §2), a user
// TestRootAccountIsManagedByConfiguration creates: no other test names it.
var reservedRootID = "user_root" + helpers.RandString(8)

// reservedHarness is a deployment as `zitadel start` makes it: the reserved
// platform project (platform.bootstrap_project) and platform.root_user_id;
// tests that need a platform admin grant one. It shares the package's database. Every test on the
// reserved project uses this one harness: the project's keys are encrypted
// with its master key.
func reservedHarness(t *testing.T) *helpers.Harness {
	t.Helper()
	reservedOnce.Do(func() {
		reserved = helpers.Harness{DB: harness.DB, ReservedPlatformProject: true, RootUserID: reservedRootID}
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
	return reservedCallWith(t, h, cookie, method, path, body, nil)
}

// reservedCallWith is reservedCall with the given request headers.
func reservedCallWith(t *testing.T, h *helpers.Harness, cookie *http.Cookie, method, path, body string, headers http.Header) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, h.APIBaseURL(t)+path, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, values := range headers {
		req.Header[name] = values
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

// TestPlatformProjectHasNoAdminsOfItsOwn holds ADR 099 §3 on a deployment
// as `zitadel start` makes it: nobody is given a role on the platform
// project, so its admins are exactly the platform admins and nobody stands in
// for one where the configuration names none. A person who holds no platform
// role writes no other user and no sign-in configuration there; a platform
// admin does both, and changes a team that holds a project and has no admin.
func TestPlatformProjectHasNoAdminsOfItsOwn(t *testing.T) {
	t.Parallel()
	h := reservedHarness(t)
	platform := h.EnsurePlatformProject(t)
	require.Equal(t, domain.PlatformProjectID, platform.ID)
	stmts := h.EnsureServiceDB(t).Statements()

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

	t.Run("nobody is given a role on the platform project", func(t *testing.T) {
		t.Parallel()
		for _, role := range []string{domain.ProjectRoleAdmin, domain.ProjectRoleEditor, domain.ProjectRoleViewer} {
			a := &domain.AuthzAssignment{
				ProjectID:     platform.ID,
				CatalogID:     domain.SystemCatalogID,
				PrincipalType: domain.AuthzPrincipalTypeUser,
				PrincipalID:   reservedUser(t, h),
				ObjectType:    "project",
				Relation:      role,
			}
			a.ApplyScope(domain.NewProjectAssignmentScope())
			assert.ErrorIs(t, stmts.CreateAuthzAssignment(t.Context(), a), authz.ErrPlatformProjectAssignment, role)
		}
		team := createLastOwnerTeam(t, platform.ID)
		t.Cleanup(func() {
			_, _ = stmts.DeactivateTeam(context.Background(), platform.ID, team.ID)
		})
		assert.ErrorIs(t, stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(platform.ID, team.ID)),
			authz.ErrPlatformProjectAssignment, "no team holds the platform project")
	})

	t.Run("a person who is no platform admin writes no other user and no sign-in configuration", func(t *testing.T) {
		t.Parallel()
		person := reservedUser(t, h)
		cookie := reservedCookie(t, h, person)
		status, body := reservedCall(t, h, cookie, http.MethodDelete, "/platform/users/"+reservedUser(t, h), "")
		assert.Equal(t, http.StatusNotFound, status, "the gate answers a caller without a foothold as it answers an unknown user: %s", body)

		status, body = variables(t, person)
		assert.Equal(t, http.StatusForbidden, status, body)
	})

	t.Run("a platform admin writes users, the sign-in configuration and a team without an admin", func(t *testing.T) {
		t.Parallel()
		adminID := reservedUser(t, h)
		named := domain.NewPlatformAdminAssignment(platform.ID, adminID)
		require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), named))
		t.Cleanup(func() {
			_ = stmts.RevokeAuthzAssignment(context.Background(), platform.ID, named.ID)
		})
		admin := reservedCookie(t, h, adminID)

		status, body := reservedCall(t, h, admin, http.MethodPatch, "/platform/users/"+reservedUser(t, h),
			`{"attributes":{"email":"renamed-`+helpers.RandString(6)+`@example.com"}}`)
		assert.Equal(t, http.StatusOK, status, body)
		status, body = reservedCall(t, h, admin, http.MethodDelete, "/platform/users/"+reservedUser(t, h), "")
		assert.Equal(t, http.StatusNoContent, status, body)

		status, body = variables(t, adminID)
		assert.Equal(t, http.StatusOK, status, body)

		empty := createLastOwnerTeam(t, platform.ID)
		other, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		h.SeedOwningTeam(t, other.ID, empty.ID)
		t.Cleanup(func() {
			_, _ = stmts.DeactivateTeam(context.Background(), platform.ID, empty.ID)
		})
		status, body = reservedCall(t, h, admin, http.MethodPost, "/platform/teams/"+empty.ID+"/memberships", `{"user_id":"`+reservedUser(t, h)+`"}`)
		assert.Equal(t, http.StatusCreated, status, body)
	})

	t.Run("deactivating a lifecycle team does not end an owning team's last admin", func(t *testing.T) {
		t.Parallel()
		// The only admin of a team that owns a customer project has their
		// lifecycle owned by another team; deactivating that team would
		// deactivate them and leave the owning team without an admin.
		memberID, lifecycleTeamID := h.CreateUserOwnedByTeam(t, platform.ID)
		t.Cleanup(func() {
			_ = stmts.DeleteUserByID(context.Background(), platform.ID, memberID)
		})
		owning := createLastOwnerTeam(t, platform.ID, memberID)
		owned, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		h.SeedOwningTeam(t, owned.ID, owning.ID)
		t.Cleanup(func() {
			_, _ = stmts.DeactivateTeam(context.Background(), platform.ID, owning.ID)
		})
		err = h.EnsureTeamService(t).Delete(t.Context(), platform.ID, lifecycleTeamID)
		require.ErrorIs(t, err, domain.ErrProjectLastOwner([]string{owned.ID}))
	})
}
