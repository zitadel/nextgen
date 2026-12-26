//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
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

// TestRootAccountIsManagedByConfiguration holds ADR 098 §2: configuration
// manages the root account, so the API deletes it, changes it or sets its
// credentials for no one, the root account itself included. Otherwise it is
// a platform admin like any other.
//
// The other caller is a platform admin, who covers every user (ADR 099 §3):
// the most a caller other than the root account can hold over it.
func TestRootAccountIsManagedByConfiguration(t *testing.T) {
	t.Parallel()
	rootID := reservedRootID
	rootEmail := strings.ToLower(helpers.RandString(10)) + "@example.com"
	h := reservedHarness(t)
	platform := h.EnsurePlatformProject(t)
	require.Equal(t, domain.PlatformProjectID, platform.ID)
	createRootUser(t, h, platform.ID, rootID, rootEmail)

	adminID := reservedUser(t, h)
	platformAdmin := domain.NewPlatformAdminAssignment(platform.ID, adminID)
	require.NoError(t, h.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(), platformAdmin))
	t.Cleanup(func() {
		_ = h.EnsureServiceDB(t).Statements().RevokeAuthzAssignment(context.Background(), platform.ID, platformAdmin.ID)
	})
	admin := reservedCookie(t, h, adminID)
	root := reservedCookie(t, h, rootID)

	t.Run("no one deletes it", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, admin, http.MethodDelete, "/platform/users/"+rootID, "")
		rootProtected(t, status, body)
	})

	t.Run("no one else changes its attributes", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, admin, http.MethodPatch, "/platform/users/"+rootID,
			`{"attributes":{"email":"taken-`+helpers.RandString(6)+`@example.com"}}`)
		rootProtected(t, status, body)
	})

	t.Run("no one else sets its password", func(t *testing.T) {
		t.Parallel()
		// The credential tier takes a bearer token (ADR 094 §5): a platform
		// admin's, the strongest credential short of the root's own.
		token := h.AccessToken(t, h.CreateActiveSession(t, platform.ID, adminID), helpers.APIAudience, "user.set_password")
		status, body := reservedBearerCall(t, h, token, http.MethodPut, "/platform/users/"+rootID+"/password",
			`{"password":"a long enough password 1!"}`)
		rootProtected(t, status, body)
	})

	t.Run("it does not change itself", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodPatch, "/platform/users/me", `{"attributes":{"email":"`+rootEmail+`"}}`)
		rootProtected(t, status, body)
	})

	t.Run("it does not add a passkey to itself", func(t *testing.T) {
		t.Parallel()
		origin := http.Header{"Origin": {h.APIBaseURL(t)}}
		status, body := reservedCallWith(t, h, root, http.MethodPost, "/platform/users/me/passkeys/registrations", `{"auth_attempt_id":"att_`+helpers.RandString(10)+`"}`, origin)
		rootProtected(t, status, body)
		status, body = reservedCallWith(t, h, root, http.MethodPost, "/platform/users/me/passkeys/registrations/att_"+helpers.RandString(10), `{"auth_attempt_id":"att_`+helpers.RandString(10)+`","attestation":{}}`, origin)
		rootProtected(t, status, body)
	})

	t.Run("it does not rename its own passkeys", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodPatch, "/platform/users/me/passkeys/upk_"+helpers.RandString(10), `{"name":"Laptop"}`)
		rootProtected(t, status, body)
	})

	t.Run("it does not remove its own passkeys", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodDelete, "/platform/users/me/passkeys/upk_"+helpers.RandString(10), "")
		rootProtected(t, status, body)
	})

	t.Run("it holds a personal access token as any platform user does", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodPost, personalAccessTokens, patBody("root "+helpers.RandString(6), "user.read"))
		require.Equal(t, http.StatusCreated, status, body)
		status, body = reservedBearerCall(t, h, decodePAT(t, body).Token, http.MethodGet, "/platform/users/me", "")
		assert.Equal(t, http.StatusOK, status, body)
	})
}

// TestRootAccountAddsNoPasskeyInASignIn is ADR 098 §2 for a sign-in. A project
// that asks for a second factor has people set up a passkey in the middle of
// it, and whoever has the root account's password must not add one that way.
func TestRootAccountAddsNoPasskeyInASignIn(t *testing.T) {
	t.Parallel()
	const password = "correct-horse-battery-staple"
	rootID, otherID := "user_"+helpers.RandString(10), "user_"+helpers.RandString(10)
	// A deployment of its own: the policy reaches everyone on the platform.
	h := &helpers.Harness{DB: harness.DB, RootUserID: rootID}
	platform := h.EnsurePlatformProject(t)
	client, err := helpers.NewApiClient(h.EnsureTestServer(t).URL)
	require.NoError(t, err)
	h.SetProjectSecretOnApiClient(t, client, platform)
	for _, id := range []string{rootID, otherID} {
		createRootUser(t, h, platform.ID, id, id+"@example.com")
		setAttemptPassword(t, platform, id, password)
	}
	publishMFAPoliciesWith(t, client, platform)
	deployPrimary(t, platform.ID)

	app := &loginApp{client: client, project: platform, origin: primaryOriginForTests}
	app.refused(t, app.signIn(t, rootID+"@example.com", password), "user.root_protected")
	app.asks(t, app.signIn(t, otherID+"@example.com", password), api.SignInActionTypePasskeyRegister)
}
