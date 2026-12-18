//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// A person deletes their own account on their session cookie, with a recent
// sign-in.
func TestDeleteMyUser(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	userService := harness.EnsureUserService(t)

	newUser := func(t *testing.T, email string) *domain.User {
		t.Helper()
		user, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, email),
		})
		require.NoError(t, err)
		return user
	}
	clientOf := func(t *testing.T, session *domain.Session) *helpers.ApiClient {
		t.Helper()
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		client.SetSessionToken(harness.SessionToken(t, session))
		return client
	}
	remove := func(t *testing.T, client *helpers.ApiClient) api.DeleteMyUserRes {
		t.Helper()
		resp, err := client.DeleteMyUser(t.Context(), api.DeleteMyUserParams{})
		require.NoError(t, err)
		return resp
	}

	t.Run("a person deletes their account, which signs them out", func(t *testing.T) {
		t.Parallel()
		user := newUser(t, "delete-me@example.com")
		client := clientOf(t, harness.CreateActiveSession(t, project.ID, user.ID))

		resp := remove(t, client)

		require.IsType(t, &api.DeleteMyUserNoContent{}, resp, helpers.MustMarshal(t, resp))
		assert.Contains(t, resp.(*api.DeleteMyUserNoContent).SetCookie, "Max-Age=0")
		me, err := client.GetMyUser(t.Context(), api.GetMyUserParams{})
		require.NoError(t, err)
		assert.IsNotType(t, &api.User{}, me, helpers.MustMarshal(t, me))
	})

	t.Run("a session that signed in long ago cannot", func(t *testing.T) {
		t.Parallel()
		user := newUser(t, "delete-stale@example.com")
		at := time.Now().Add(-domain.PersonalAccessTokenSignInWindow - time.Minute)
		client := clientOf(t, exchangeAttempt(t, &domain.AuthAttempt{
			ProjectID: project.ID,
			Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: user.ID}, domain.SetAuthFactorPassword(at)},
		}))

		resp := remove(t, client)

		require.IsType(t, &api.DeleteMyUserForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrUserSignInRequired().Code), api.ErrorCode(resp.(*api.DeleteMyUserForbidden).Type))
	})

	t.Run("a request without the CSRF header is refused, and the account stays", func(t *testing.T) {
		t.Parallel()
		user := newUser(t, "delete-csrf@example.com")
		client := clientOf(t, harness.CreateActiveSession(t, project.ID, user.ID))
		client.SetOmitCSRF(true)

		resp := remove(t, client)

		require.IsType(t, &api.DeleteMyUserForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(resp.(*api.DeleteMyUserForbidden).Type))
		client.SetOmitCSRF(false)
		me, err := client.GetMyUser(t.Context(), api.GetMyUserParams{})
		require.NoError(t, err)
		assert.IsType(t, &api.User{}, me, helpers.MustMarshal(t, me))
	})

	t.Run("the last member of a team that owns a project is refused with a conflict, and the account stays", func(t *testing.T) {
		t.Parallel()
		user := newUser(t, "delete-last-owner@example.com")
		team := createLastOwnerTeam(t, project.ID, user.ID)
		harness.SeedOwningTeam(t, project.ID, team.ID)
		client := clientOf(t, harness.CreateActiveSession(t, project.ID, user.ID))

		resp := remove(t, client)

		require.IsType(t, &api.DeleteMyUserConflict{}, resp, helpers.MustMarshal(t, resp))
		conflict := resp.(*api.DeleteMyUserConflict)
		assertLastOwner(t, api.ErrorCode(conflict.Type), conflict.ProjLastOwner.Message, conflict.ProjLastOwner.Details, project.ID)
		me, err := client.GetMyUser(t.Context(), api.GetMyUserParams{})
		require.NoError(t, err)
		assert.IsType(t, &api.User{}, me, helpers.MustMarshal(t, me))
	})
}
