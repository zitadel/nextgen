//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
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

// TestRootAccountIsManagedByConfiguration holds ADR 098 §2: configuration
// manages the root account, so the API deletes it, changes it or sets its
// credentials for no one, the root account itself included. Otherwise it is
// a platform admin like any other.
//
// The reserved harness names no platform operator, so an admin of the
// platform project stands in for one under the cover check (ADR 094): the
// most a caller other than the root account can hold over it.
func TestRootAccountIsManagedByConfiguration(t *testing.T) {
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

	t.Run("no one deletes it", func(t *testing.T) {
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
		answered, ok := reset.(*api.SetUserPasswordForbidden)
		require.True(t, ok, helpers.MustMarshal(t, reset))
		rootProtected(t, http.StatusForbidden, string(helpers.MustMarshal(t, answered)))
	})

	t.Run("it does not change itself", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodPatch, "/users/me", `{"attributes":{"email":"`+rootEmail+`"}}`)
		rootProtected(t, status, body)
	})

	t.Run("it holds a personal access token as any platform user does", func(t *testing.T) {
		t.Parallel()
		status, body := reservedCall(t, h, root, http.MethodPost, personalAccessTokens, patBody("root "+helpers.RandString(6), "user.read"))
		require.Equal(t, http.StatusCreated, status, body)
		status, body = reservedBearerCall(t, h, decodePAT(t, body).Token, http.MethodGet, "/users/me", "")
		assert.Equal(t, http.StatusOK, status, body)
	})

	selfRoutes := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"it does not delete itself", http.MethodDelete, "/users/me", ""},
		{"it does not change its own password", http.MethodPut, "/users/me/password", `{"new_password":"a long enough password 1!"}`},
		{"it does not begin a passkey registration", http.MethodPost, "/users/me/passkeys/registrations", ""},
		{"it does not finish a passkey registration", http.MethodPost, "/users/me/passkeys/registrations/att_root", `{"attestation":{}}`},
		{"it does not rename its passkeys", http.MethodPatch, "/users/me/passkeys/upk_root", `{"name":"renamed"}`},
		{"it does not remove its passkeys", http.MethodDelete, "/users/me/passkeys/upk_root", ""},
		{"it does not remove its linked accounts", http.MethodDelete, "/users/me/identity_links/idplink_root", ""},
	}
	for _, route := range selfRoutes {
		t.Run(route.name, func(t *testing.T) {
			t.Parallel()
			status, body := reservedCall(t, h, root, route.method, route.path, route.body)
			rootProtected(t, status, body)
		})
	}
}
