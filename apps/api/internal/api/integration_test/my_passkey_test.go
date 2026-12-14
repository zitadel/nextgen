//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// A person adds and removes their own passkeys on their session cookie. Both
// need a recent sign-in, and the only way in cannot be removed.
func TestMyPasskeys(t *testing.T) {
	t.Parallel()

	// The test server's own origin on localhost, a loopback origin that every
	// project admits and WebAuthn takes as a domain. A browser on that origin
	// calls the server on the same host, so the request is same-origin.
	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)
	rp := virtualwebauthn.RelyingParty{ID: "localhost", Name: "localhost", Origin: origin.String()}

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
	begin := func(t *testing.T, client *helpers.ApiClient, from *url.URL) api.CreateMyPasskeyRegistrationRes {
		t.Helper()
		params := api.CreateMyPasskeyRegistrationParams{}
		if from != nil {
			params.Origin = api.NewOptURI(*from)
		}
		resp, err := client.CreateMyPasskeyRegistration(t.Context(), params)
		require.NoError(t, err)
		return resp
	}
	register := func(t *testing.T, client *helpers.ApiClient) string {
		t.Helper()
		resp := begin(t, client, origin)
		require.IsType(t, &api.BeginUserPasskeyRegistrationResponse{}, resp, helpers.MustMarshal(t, resp))
		begun := resp.(*api.BeginUserPasskeyRegistrationResponse)

		options, err := json.Marshal(begun.Options)
		require.NoError(t, err)
		attestationOptions, err := virtualwebauthn.ParseAttestationOptions(string(options))
		require.NoError(t, err)
		authenticator := virtualwebauthn.NewAuthenticator()
		credential := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		authenticator.AddCredential(credential)
		var attestation api.FinishUserPasskeyRegistrationRequestAttestation
		require.NoError(t, json.Unmarshal(
			[]byte(virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *attestationOptions)),
			&attestation,
		))

		finished, err := client.CompleteMyPasskeyRegistration(t.Context(), &api.FinishUserPasskeyRegistrationRequest{
			Attestation: attestation,
		}, api.CompleteMyPasskeyRegistrationParams{RegistrationID: api.AttemptID(begun.RegistrationID)})
		require.NoError(t, err)
		require.IsType(t, &api.FinishUserPasskeyRegistrationResponse{}, finished, helpers.MustMarshal(t, finished))
		return finished.(*api.FinishUserPasskeyRegistrationResponse).ID
	}
	remaining := func(t *testing.T, client *helpers.ApiClient) []string {
		t.Helper()
		resp, err := client.ListMyPasskeys(t.Context(), api.ListMyPasskeysParams{})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserPasskeysResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
		var ids []string
		for _, item := range resp.(*api.ListUserPasskeysResponseHeaders).Response.Passkeys {
			ids = append(ids, item.ID)
		}
		return ids
	}
	remove := func(t *testing.T, client *helpers.ApiClient, id string) api.DeleteMyPasskeyRes {
		t.Helper()
		resp, err := client.DeleteMyPasskey(t.Context(), api.DeleteMyPasskeyParams{PasskeyID: api.PasskeyID(id)})
		require.NoError(t, err)
		return resp
	}

	listed := func(t *testing.T, client *helpers.ApiClient) map[string]api.UserPasskey {
		t.Helper()
		resp, err := client.ListMyPasskeys(t.Context(), api.ListMyPasskeysParams{})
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
		resp, err := client.UpdateMyPasskey(t.Context(), &api.UpdateMyPasskeyRequest{Name: name}, api.UpdateMyPasskeyParams{PasskeyID: api.PasskeyID(id)})
		require.NoError(t, err)
		return resp
	}

	t.Run("a person adds passkeys and removes all but the last", func(t *testing.T) {
		t.Parallel()
		client := signedIn(t, newUser(t))
		first := register(t, client)
		second := register(t, client)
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

		refused := remove(t, client, id)

		require.IsType(t, &api.DeleteMyPasskeyConflict{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.ErrorCode(domain.ErrUserLastSignInMethod().Code), api.ErrorCode(refused.(*api.DeleteMyPasskeyConflict).Type))
	})

	t.Run("a registration is refused when the deployed release turns passkey sign-in off", func(t *testing.T) {
		t.Parallel()
		deployed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		// The test server's origin is the one the request comes from, so the
		// project deploys to it: the release that turns passkey sign-in off serves it.
		_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), deployed.ID, domain.Origin{Pattern: origin.String(), Kind: domain.OriginKindPrimary})
		require.NoError(t, err)
		createdUnder := deployWithout(t, deployed, "passkey")
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  deployed.ID,
			SchemaURL:  createdUnder,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "passkey.off.begin@example.com"),
		})
		require.NoError(t, err)
		client := clientOf(t, harness.CreateActiveSession(t, deployed.ID, user.ID))

		refused := begin(t, client, origin)

		require.IsType(t, &api.CreateMyPasskeyRegistrationForbidden{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasskeyDisabled().Code), api.ErrorCode(refused.(*api.CreateMyPasskeyRegistrationForbidden).Type))
	})

	t.Run("a registration is judged by the deployment its Origin is served", func(t *testing.T) {
		t.Parallel()
		deployed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		// The primary deployment turns passkey sign-in off; the preview deployment
		// the registration comes from keeps it on.
		createdUnder := deployWithout(t, deployed, "passkey")
		deployRevisionToPreview(t, deployed, createdUnder, previewOriginForTests)
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  deployed.ID,
			SchemaURL:  createdUnder,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "passkey.preview.begin@example.com"),
		})
		require.NoError(t, err)
		cookie := sessionCookieIn(t, deployed, user.ID)

		// A browser on the preview posts through the app's proxy: its Origin is
		// the preview, and the proxy forwards that host.
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, serverBehindProxy(t).URL+client.PathPrefix+"/users/me/passkeys/registrations", nil)
		require.NoError(t, err)
		req.AddCookie(cookie)
		req.Header.Set("Origin", previewOriginForTests)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Host", previewHostForTests)
		req.Header.Set(internalapi.CSRFHeader, internalapi.CSRFToken(cookie.Value))
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.NotEmpty(t, helpers.MustUnmarshal[api.BeginUserPasskeyRegistrationResponse](t, body).RegistrationID)
	})

	t.Run("a registration begun before the release turns passkey sign-in off is refused on finish", func(t *testing.T) {
		t.Parallel()
		deployed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		createdUnder := signInRevision(t, deployed, "passkey", true)
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  deployed.ID,
			SchemaURL:  createdUnder,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "passkey.off.finish@example.com"),
		})
		require.NoError(t, err)
		client := clientOf(t, harness.CreateActiveSession(t, deployed.ID, user.ID))
		begun := begin(t, client, origin)
		require.IsType(t, &api.BeginUserPasskeyRegistrationResponse{}, begun, helpers.MustMarshal(t, begun))
		deployRevision(t, deployed, signInRevision(t, deployed, "passkey", false))

		refused, err := client.CompleteMyPasskeyRegistration(t.Context(), &api.FinishUserPasskeyRegistrationRequest{}, api.CompleteMyPasskeyRegistrationParams{
			RegistrationID: api.AttemptID(begun.(*api.BeginUserPasskeyRegistrationResponse).RegistrationID),
		})

		require.NoError(t, err)
		require.IsType(t, &api.CompleteMyPasskeyRegistrationForbidden{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasskeyDisabled().Code), api.ErrorCode(refused.(*api.CompleteMyPasskeyRegistrationForbidden).Type))
	})

	t.Run("a session that signed in long ago can neither add nor remove one", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		mine := register(t, signedIn(t, userID))
		stale := signedInLongAgo(t, userID)

		added := begin(t, stale, origin)
		require.IsType(t, &api.CreateMyPasskeyRegistrationForbidden{}, added, helpers.MustMarshal(t, added))
		assert.Equal(t, api.ErrorCode(domain.ErrUserSignInRequired().Code), api.ErrorCode(added.(*api.CreateMyPasskeyRegistrationForbidden).Type))

		removed := remove(t, stale, mine)
		require.IsType(t, &api.DeleteMyPasskeyForbidden{}, removed, helpers.MustMarshal(t, removed))
		assert.Equal(t, api.ErrorCode(domain.ErrUserSignInRequired().Code), api.ErrorCode(removed.(*api.DeleteMyPasskeyForbidden).Type))
		assert.Equal(t, []string{mine}, remaining(t, stale), "the session stays signed in, and the passkey stays")
	})

	t.Run("another person's passkey is not found", func(t *testing.T) {
		t.Parallel()
		theirs := register(t, signedIn(t, newUser(t)))

		resp := remove(t, signedIn(t, newUser(t)), theirs)

		require.IsType(t, &api.DeleteMyPasskeyNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasskeyNotFound().Code), api.ErrorCode(resp.(*api.DeleteMyPasskeyNotFound).Type))
	})

	t.Run("a registration needs an origin the project admits", func(t *testing.T) {
		t.Parallel()
		client := signedIn(t, newUser(t))

		without := begin(t, client, nil)
		assert.IsType(t, &api.CreateMyPasskeyRegistrationBadRequest{}, without, helpers.MustMarshal(t, without))

		foreign, err := url.Parse("https://elsewhere.example.test")
		require.NoError(t, err)
		refused := begin(t, client, foreign)
		assert.IsType(t, &api.CreateMyPasskeyRegistrationForbidden{}, refused, helpers.MustMarshal(t, refused))
	})

	t.Run("a request without the CSRF header is refused", func(t *testing.T) {
		t.Parallel()
		client := signedIn(t, newUser(t))
		client.SetOmitCSRF(true)

		resp := begin(t, client, origin)

		require.IsType(t, &api.CreateMyPasskeyRegistrationForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(resp.(*api.CreateMyPasskeyRegistrationForbidden).Type))
	})

	t.Run("a person renames their own passkey, and the list shows the new name", func(t *testing.T) {
		t.Parallel()
		client := signedIn(t, newUser(t))
		id := register(t, client)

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
		mine := register(t, signedIn(t, userID))

		resp := rename(t, signedInLongAgo(t, userID), mine, "Work laptop")

		require.IsType(t, &api.UserPasskey{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("a passkey that has never signed the user in has no last-used time", func(t *testing.T) {
		t.Parallel()
		client := signedIn(t, newUser(t))
		id := register(t, client)

		assert.False(t, listed(t, client)[id].LastUsedAt.IsSet())
	})

	t.Run("another person's passkey is not found on rename", func(t *testing.T) {
		t.Parallel()
		theirs := register(t, signedIn(t, newUser(t)))

		resp := rename(t, signedIn(t, newUser(t)), theirs, "Stolen")

		require.IsType(t, &api.UpdateMyPasskeyNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasskeyNotFound().Code), api.ErrorCode(resp.(*api.UpdateMyPasskeyNotFound).Type))
	})

	t.Run("an empty name is refused and nothing changes", func(t *testing.T) {
		t.Parallel()
		session := harness.CreateActiveSession(t, project.ID, newUser(t))
		client := clientOf(t, session)
		token := harness.SessionToken(t, session)
		id := register(t, client)
		before := listed(t, client)[id].Name

		status, body := cookieRequest(t, &http.Cookie{Name: "__Host-zitadel_session", Value: token},
			http.MethodPatch, "/users/me/passkeys/"+id, `{"name":""}`,
			map[string]string{internalapi.CSRFHeader: internalapi.CSRFToken(token)})

		assert.Equal(t, http.StatusBadRequest, status, body)
		assert.Equal(t, before, listed(t, client)[id].Name)
	})

	t.Run("a rename without the CSRF header is refused", func(t *testing.T) {
		t.Parallel()
		client := signedIn(t, newUser(t))
		id := register(t, client)
		client.SetOmitCSRF(true)

		resp := rename(t, client, id, "Work laptop")

		require.IsType(t, &api.UpdateMyPasskeyForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(resp.(*api.UpdateMyPasskeyForbidden).Type))
	})
}
