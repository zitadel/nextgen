//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// A person renames and removes their own passkeys on their session cookie. A
// removal needs a recent sign-in, and the only way in cannot be removed.
func TestMyPasskeys(t *testing.T) {
	t.Parallel()

	// The test server's own origin on localhost, a loopback origin that every
	// project admits, so the request is same-origin.
	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	// The schema lets its users sign in with a passkey, and not with a password.
	schemaURL := harness.CreateUserSchema(t, project, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)

	newUser := func(t *testing.T) string {
		t.Helper()
		userID := "user_mypk" + helpers.RandString(10)
		email, err := domain.NewCreateAttribute("email", userID+"@example.com", domain.AttributeUniquenessUnspecified)
		require.NoError(t, err)
		require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
			ProjectID:  project.ID,
			SchemaURL:  schemaURL,
			ID:         userID,
			Attributes: domain.CreateAttributes{*email},
		}))
		return userID
	}
	clientOf := func(t *testing.T, session *domain.Session) *helpers.ApiClient {
		t.Helper()
		client, err := helpers.NewApiClient(origin.String())
		require.NoError(t, err)
		client.SetSessionToken(harness.SessionToken(t, session))
		return client
	}
	signedIn := func(t *testing.T, userID string) *helpers.ApiClient {
		t.Helper()
		return clientOf(t, harness.CreateActiveSession(t, project.ID, userID))
	}
	signedInLongAgo := func(t *testing.T, userID string) *helpers.ApiClient {
		t.Helper()
		at := time.Now().Add(-domain.PersonalAccessTokenSignInWindow - time.Minute)
		return clientOf(t, exchangeAttempt(t, &domain.AuthAttempt{
			ProjectID: project.ID,
			Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}, domain.SetAuthFactorPassword(at)},
		}))
	}
	// register stores a passkey for userID. Only its name and owner matter here.
	register := func(t *testing.T, userID string) string {
		t.Helper()
		id := "upk_" + helpers.RandString(10)
		require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
			ID:           id,
			ProjectID:    project.ID,
			UserID:       userID,
			Name:         "Passkey",
			CredentialID: helpers.RandString(20),
			PublicKey:    []byte("key"),
			Transports:   []string{},
		}))
		return id
	}
	remaining := func(t *testing.T, client *helpers.ApiClient) []string {
		t.Helper()
		resp, err := client.ListMyPasskeys(t.Context(), api.ListMyPasskeysParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserPasskeysResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
		var ids []string
		for _, item := range resp.(*api.ListUserPasskeysResponseHeaders).Response.Passkeys {
			ids = append(ids, item.ID)
		}
		return ids
	}
	removeIn := func(t *testing.T, client *helpers.ApiClient, projectID, id string) api.DeleteMyPasskeyRes {
		t.Helper()
		resp, err := client.DeleteMyPasskey(t.Context(), api.DeleteMyPasskeyParams{ProjectID: api.ProjectID(projectID), PasskeyID: api.PasskeyID(id)})
		require.NoError(t, err)
		return resp
	}
	remove := func(t *testing.T, client *helpers.ApiClient, id string) api.DeleteMyPasskeyRes {
		t.Helper()
		return removeIn(t, client, project.ID, id)
	}

	listed := func(t *testing.T, client *helpers.ApiClient) map[string]api.UserPasskey {
		t.Helper()
		resp, err := client.ListMyPasskeys(t.Context(), api.ListMyPasskeysParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserPasskeysResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
		byID := make(map[string]api.UserPasskey)
		for _, item := range resp.(*api.ListUserPasskeysResponseHeaders).Response.Passkeys {
			byID[item.ID] = item
		}
		return byID
	}
	rename := func(t *testing.T, client *helpers.ApiClient, id, name string) api.UpdateMyPasskeyRes {
		t.Helper()
		resp, err := client.UpdateMyPasskey(t.Context(), &api.UpdateMyPasskeyRequest{Name: name}, api.UpdateMyPasskeyParams{ProjectID: api.ProjectID(project.ID), PasskeyID: api.PasskeyID(id)})
		require.NoError(t, err)
		return resp
	}

	t.Run("a person removes their passkeys, all but the last", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		client := signedIn(t, userID)
		first := register(t, userID)
		second := register(t, userID)
		assert.ElementsMatch(t, []string{first, second}, remaining(t, client))

		assert.IsType(t, &api.DeleteMyPasskeyNoContent{}, remove(t, client, first))

		refused := remove(t, client, second)
		require.IsType(t, &api.DeleteMyPasskeyConflict{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.ErrorCode(domain.ErrUserLastSignInMethod().Code), api.ErrorCode(refused.(*api.DeleteMyPasskeyConflict).Type))
		assert.Equal(t, []string{second}, remaining(t, client), "the refused removal removed nothing")
	})

	t.Run("the deployed schema decides whether a password is a way in", func(t *testing.T) {
		t.Parallel()
		deployed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  deployed.ID,
			SchemaURL:  deployWithout(t, deployed, "password"),
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "passkey.deployed@example.com"),
		})
		require.NoError(t, err)
		require.NoError(t, harness.EnsureUserService(t).SetPassword(releaseContext(t), service.SetPasswordInput{
			ProjectID: deployed.ID, UserID: user.ID, Password: "a-fine-long-password",
		}))
		id := "upk_" + helpers.RandString(10)
		require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
			ID:           id,
			ProjectID:    deployed.ID,
			UserID:       user.ID,
			CredentialID: helpers.RandString(20),
			PublicKey:    []byte("key"),
			Transports:   []string{},
		}))
		client := clientOf(t, harness.CreateActiveSession(t, deployed.ID, user.ID))

		refused := removeIn(t, client, deployed.ID, id)

		require.IsType(t, &api.DeleteMyPasskeyConflict{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.ErrorCode(domain.ErrUserLastSignInMethod().Code), api.ErrorCode(refused.(*api.DeleteMyPasskeyConflict).Type))
	})

	t.Run("a session that signed in long ago cannot remove one", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		mine := register(t, userID)
		stale := signedInLongAgo(t, userID)

		removed := remove(t, stale, mine)
		require.IsType(t, &api.DeleteMyPasskeyForbidden{}, removed, helpers.MustMarshal(t, removed))
		assert.Equal(t, api.ErrorCode(domain.ErrUserSignInRequired().Code), api.ErrorCode(removed.(*api.DeleteMyPasskeyForbidden).Type))
		assert.Equal(t, []string{mine}, remaining(t, stale), "the session stays signed in, and the passkey stays")
	})

	t.Run("another person's passkey is not found", func(t *testing.T) {
		t.Parallel()
		theirs := register(t, newUser(t))

		resp := remove(t, signedIn(t, newUser(t)), theirs)

		require.IsType(t, &api.DeleteMyPasskeyNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasskeyNotFound().Code), api.ErrorCode(resp.(*api.DeleteMyPasskeyNotFound).Type))
	})

	t.Run("a person renames their own passkey, and the list shows the new name", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		client := signedIn(t, userID)
		id := register(t, userID)

		before := listed(t, client)[id]

		resp := rename(t, client, id, "Work laptop")

		require.IsType(t, &api.UserPasskey{}, resp, helpers.MustMarshal(t, resp))
		renamed := resp.(*api.UserPasskey)
		assert.Equal(t, id, renamed.ID)
		assert.Equal(t, "Work laptop", renamed.Name)
		assert.Equal(t, before.CreatedAt, renamed.CreatedAt)
		assert.Equal(t, "Work laptop", listed(t, client)[id].Name)
	})

	t.Run("a session that signed in long ago can still rename one", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		mine := register(t, userID)

		resp := rename(t, signedInLongAgo(t, userID), mine, "Work laptop")

		require.IsType(t, &api.UserPasskey{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("a passkey that has never signed the user in has no last-used time", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		client := signedIn(t, userID)
		id := register(t, userID)

		assert.False(t, listed(t, client)[id].LastUsedAt.IsSet())
	})

	t.Run("another person's passkey is not found on rename", func(t *testing.T) {
		t.Parallel()
		theirs := register(t, newUser(t))

		resp := rename(t, signedIn(t, newUser(t)), theirs, "Stolen")

		require.IsType(t, &api.UpdateMyPasskeyNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasskeyNotFound().Code), api.ErrorCode(resp.(*api.UpdateMyPasskeyNotFound).Type))
	})

	t.Run("an empty name is refused and nothing changes", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		session := harness.CreateActiveSession(t, project.ID, userID)
		client := clientOf(t, session)
		token := harness.SessionToken(t, session)
		id := register(t, userID)
		before := listed(t, client)[id].Name

		status, body := cookieRequest(t, &http.Cookie{Name: "__Host-zitadel_session", Value: token},
			http.MethodPatch, "/projects/"+project.ID+"/users/me/passkeys/"+id, `{"name":""}`,
			map[string]string{internalapi.CSRFHeader: internalapi.CSRFToken(token)})

		assert.Equal(t, http.StatusBadRequest, status, body)
		assert.Equal(t, before, listed(t, client)[id].Name)
	})

	t.Run("a rename without the CSRF header is refused", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		client := signedIn(t, userID)
		id := register(t, userID)
		client.SetOmitCSRF(true)

		resp := rename(t, client, id, "Work laptop")

		require.IsType(t, &api.UpdateMyPasskeyForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(resp.(*api.UpdateMyPasskeyForbidden).Type))
	})

	t.Run("a removal without the CSRF header is refused", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		client := signedIn(t, userID)
		id := register(t, userID)
		register(t, userID)
		client.SetOmitCSRF(true)

		resp := remove(t, client, id)

		require.IsType(t, &api.DeleteMyPasskeyForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(resp.(*api.DeleteMyPasskeyForbidden).Type))
		assert.Contains(t, remaining(t, client), id)
	})

	t.Run("another project's id is refused and nothing changes", func(t *testing.T) {
		t.Parallel()
		elsewhere, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		other := api.ProjectID(elsewhere.ID)
		userID := newUser(t)
		client := signedIn(t, userID)
		id := register(t, userID)
		register(t, userID)
		before := listed(t, client)[id].Name

		renamed, err := client.UpdateMyPasskey(t.Context(), &api.UpdateMyPasskeyRequest{Name: "Work laptop"},
			api.UpdateMyPasskeyParams{PasskeyID: api.PasskeyID(id), ProjectID: other})
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyPasskeyForbidden{}, renamed, helpers.MustMarshal(t, renamed))
		assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(renamed.(*api.UpdateMyPasskeyForbidden).Type))

		removed, err := client.DeleteMyPasskey(t.Context(), api.DeleteMyPasskeyParams{PasskeyID: api.PasskeyID(id), ProjectID: other})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteMyPasskeyForbidden{}, removed, helpers.MustMarshal(t, removed))
		assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(removed.(*api.DeleteMyPasskeyForbidden).Type))

		assert.Equal(t, before, listed(t, client)[id].Name)
	})
}
