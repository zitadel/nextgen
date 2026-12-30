//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/events"
	api "go.zitadel.com/zitadel/v5/api"
)

// A person renames and removes their own passkeys on their session cookie. A
// removal needs a recent sign-in, and the only way in cannot be removed.
func TestMyPasskeys(t *testing.T) {
	t.Parallel()

	// The test server's own origin on localhost, a loopback origin that every
	// project admits, so the request is same-origin.
	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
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

	// proofFor stores an attempt on session that holds checks of userID.
	proofFor := func(t *testing.T, session *domain.Session, userID string, factors ...domain.AuthFactor) string {
		t.Helper()
		checks := []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}}
		for _, factor := range factors {
			checks = append(checks, factor.(domain.AuthCheck))
		}
		attempt := &domain.AuthAttempt{
			ProjectID:  project.ID,
			SessionID:  &session.ID,
			TimeToLive: new(domain.AuthAttemptTTL),
			Checks:     checks,
		}
		stmts := harness.EnsureServiceDB(t).Statements()
		require.NoError(t, stmts.CreateAuthAttempt(t.Context(), attempt))
		t.Cleanup(func() { _ = stmts.DeleteAuthAttemptByID(context.Background(), project.ID, attempt.ID) })
		return attempt.ID
	}
	// registerCredential stores a passkey for userID with a credential of its own.
	registerCredential := func(t *testing.T, userID string) (string, []byte) {
		t.Helper()
		id := "upk_" + helpers.RandString(10)
		credential := []byte(helpers.RandString(24))
		require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
			ID:           id,
			ProjectID:    project.ID,
			UserID:       userID,
			Name:         "Passkey",
			CredentialID: domain.EncodePasskeyCredentialID(credential),
			PublicKey:    []byte("key"),
			Transports:   []string{},
		}))
		return id, credential
	}
	// checked is a passkey check of credential, made just after the attempt
	// that will hold it is created.
	checked := func(credential []byte, verified bool) domain.AuthFactor {
		factor := domain.SetAuthFactorPasskey(time.Now().Add(5 * time.Second))
		factor.CredentialID = credential
		factor.UserVerified = verified
		return factor
	}
	removeProven := func(t *testing.T, client *helpers.ApiClient, id, attemptID string) api.DeleteMyPasskeyRes {
		t.Helper()
		resp, err := client.DeleteMyPasskey(t.Context(), api.DeleteMyPasskeyParams{
			ProjectID:     api.ProjectID(project.ID),
			PasskeyID:     api.PasskeyID(id),
			AuthAttemptID: api.NewOptAttemptID(api.AttemptID(attemptID)),
		})
		require.NoError(t, err)
		return resp
	}
	requireUnmet := func(t *testing.T, resp api.DeleteMyPasskeyRes) {
		t.Helper()
		require.IsType(t, &api.DeleteMyPasskeyConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code), api.ErrorCode(resp.(*api.DeleteMyPasskeyConflict).Type))
	}

	t.Run("a check of another passkey with user verification removes a passkey", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		session := harness.CreateActiveSession(t, project.ID, userID)
		client := clientOf(t, session)
		removed, _ := registerCredential(t, userID)
		kept, keptCredential := registerCredential(t, userID)

		resp := removeProven(t, client, removed, proofFor(t, session, userID, checked(keptCredential, true)))

		assert.IsType(t, &api.DeleteMyPasskeyNoContent{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, []string{kept}, remaining(t, client))
	})

	t.Run("a real verification of another passkey in an attempt on the session removes a passkey", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		session := harness.CreateActiveSession(t, project.ID, userID)
		client := clientOf(t, session)
		removed, _, _ := registerSignInPasskey(t, project.ID, userID)
		kept, authenticator, credential := registerSignInPasskey(t, project.ID, userID)
		attemptID, err := verifyWithPasskeyOn(t, service.CreateAuthAttemptInput{ProjectID: project.ID, SessionID: &session.ID}, userID, authenticator, credential)
		require.NoError(t, err)

		resp := removeProven(t, client, removed, attemptID)

		assert.IsType(t, &api.DeleteMyPasskeyNoContent{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, []string{kept}, remaining(t, client))
	})

	for name, factors := range map[string]func(removing, other []byte) []domain.AuthFactor{
		"a check of the passkey being removed": func(removing, _ []byte) []domain.AuthFactor {
			return []domain.AuthFactor{checked(removing, true)}
		},
		"a check without user verification": func(_, other []byte) []domain.AuthFactor {
			return []domain.AuthFactor{checked(other, false)}
		},
		"a password check only": func(_, _ []byte) []domain.AuthFactor {
			return []domain.AuthFactor{domain.SetAuthFactorPassword(time.Now().Add(5 * time.Second))}
		},
		"no check in the attempt": func(_, _ []byte) []domain.AuthFactor {
			return nil
		},
	} {
		t.Run(name+" does not remove a passkey", func(t *testing.T) {
			t.Parallel()
			userID := newUser(t)
			session := harness.CreateActiveSession(t, project.ID, userID)
			client := clientOf(t, session)
			removing, removingCredential := registerCredential(t, userID)
			other, otherCredential := registerCredential(t, userID)

			resp := removeProven(t, client, removing, proofFor(t, session, userID, factors(removingCredential, otherCredential)...))

			requireUnmet(t, resp)
			assert.ElementsMatch(t, []string{removing, other}, remaining(t, client))
		})
	}

	t.Run("an attempt of another session does not remove a passkey", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		client := signedIn(t, userID)
		removing, _ := registerCredential(t, userID)
		_, otherCredential := registerCredential(t, userID)
		elsewhere := harness.CreateActiveSession(t, project.ID, userID)

		requireUnmet(t, removeProven(t, client, removing, proofFor(t, elsewhere, userID, checked(otherCredential, true))))
		assert.Contains(t, remaining(t, client), removing)
	})

	t.Run("an attempt that does not exist is not replaced by a recent sign-in", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		client := signedIn(t, userID)
		removing, _ := registerCredential(t, userID)
		registerCredential(t, userID)

		requireUnmet(t, removeProven(t, client, removing, "att_"+helpers.RandString(12)))
		assert.Contains(t, remaining(t, client), removing)
	})

	t.Run("without an attempt a recent sign-in removes a passkey", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		client := signedIn(t, userID)
		removing := register(t, userID)
		kept := register(t, userID)

		assert.IsType(t, &api.DeleteMyPasskeyNoContent{}, remove(t, client, removing))
		assert.Equal(t, []string{kept}, remaining(t, client))
	})

	t.Run("the only passkey stays, with and without an attempt", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		session := harness.CreateActiveSession(t, project.ID, userID)
		client := clientOf(t, session)
		only, credential := registerCredential(t, userID)

		requireUnmet(t, remove(t, client, only))
		requireUnmet(t, removeProven(t, client, only, proofFor(t, session, userID, checked(credential, true))))
		assert.Equal(t, []string{only}, remaining(t, client))
	})

	t.Run("mfa_enforced changes nothing", func(t *testing.T) {
		t.Parallel()
		enforced, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		enforcedSchema := harness.CreateUserSchema(t, enforced, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)
		userID := "user_mfapk" + helpers.RandString(10)
		email, err := domain.NewCreateAttribute("email", userID+"@example.com", domain.AttributeUniquenessUnspecified)
		require.NoError(t, err)
		require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
			ProjectID:  enforced.ID,
			SchemaURL:  enforcedSchema,
			ID:         userID,
			Attributes: domain.CreateAttributes{*email},
		}))
		publishMFAEnforced(t, enforced)
		deployPrimary(t, enforced.ID)
		var ids []string
		var credentials [][]byte
		for range 2 {
			id := "upk_" + helpers.RandString(10)
			credential := []byte(helpers.RandString(24))
			require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
				ID:           id,
				ProjectID:    enforced.ID,
				UserID:       userID,
				CredentialID: domain.EncodePasskeyCredentialID(credential),
				PublicKey:    []byte("key"),
				Transports:   []string{},
			}))
			ids = append(ids, id)
			credentials = append(credentials, credential)
		}
		session := harness.CreateActiveSession(t, enforced.ID, userID)
		client := clientOf(t, session)
		prove := func(credential []byte) string {
			attempt := &domain.AuthAttempt{
				ProjectID:  enforced.ID,
				SessionID:  &session.ID,
				TimeToLive: new(domain.AuthAttemptTTL),
				Checks:     []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}, checked(credential, true).(domain.AuthCheck)},
			}
			require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateAuthAttempt(t.Context(), attempt))
			return attempt.ID
		}
		removeWith := func(id, attemptID string) api.DeleteMyPasskeyRes {
			resp, err := client.DeleteMyPasskey(t.Context(), api.DeleteMyPasskeyParams{
				ProjectID:     api.ProjectID(enforced.ID),
				PasskeyID:     api.PasskeyID(id),
				AuthAttemptID: api.NewOptAttemptID(api.AttemptID(attemptID)),
			})
			require.NoError(t, err)
			return resp
		}

		resp := removeWith(ids[0], prove(credentials[1]))
		require.IsType(t, &api.DeleteMyPasskeyNoContent{}, resp, helpers.MustMarshal(t, resp))
		requireUnmet(t, removeWith(ids[1], prove(credentials[1])))
	})

	t.Run("a removal ends the user's other sessions and keeps its own", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		own := harness.CreateActiveSession(t, project.ID, userID)
		other := harness.CreateActiveSession(t, project.ID, userID)
		bystander := harness.CreateActiveSession(t, project.ID, newUser(t))
		removing := register(t, userID)
		register(t, userID)

		assert.IsType(t, &api.DeleteMyPasskeyNoContent{}, remove(t, clientOf(t, own), removing))

		stmts := harness.EnsureServiceDB(t).Statements()
		_, err := stmts.GetSessionByID(t.Context(), project.ID, other.ID)
		assert.ErrorIs(t, err, domain.ErrSessionNotFound())
		_, err = stmts.GetSessionByID(t.Context(), project.ID, own.ID)
		assert.NoError(t, err)
		_, err = stmts.GetSessionByID(t.Context(), project.ID, bystander.ID)
		assert.NoError(t, err)

		var types []string
		for _, event := range passkeyRemovalEvents(t, project.ID, userID) {
			types = append(types, string(event.EventType))
			if event.EventType == domain.EventTypeAuthFactorPasskeyRemoved {
				require.NotNil(t, event.ActorID)
				assert.Equal(t, userID, *event.ActorID)
			}
		}
		assert.ElementsMatch(t, []string{string(domain.EventTypeSessionDeleted), string(domain.EventTypeAuthFactorPasskeyRemoved)}, types)
	})

	for name, finish := range signInFinishes {
		t.Run("after a removal "+name, func(t *testing.T) {
			t.Parallel()
			userID := newUser(t)
			client := signedIn(t, userID)
			register(t, userID)
			finish(t, project.ID, userID, newUser(t), func(t *testing.T, passkeyID string) {
				resp := remove(t, client, passkeyID)
				require.IsType(t, &api.DeleteMyPasskeyNoContent{}, resp, helpers.MustMarshal(t, resp))
			})
		})
	}

	t.Run("a session that signed in long ago cannot remove one", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		mine := register(t, userID)
		second := register(t, userID)
		stale := signedInLongAgo(t, userID)

		removed := remove(t, stale, mine)
		require.IsType(t, &api.DeleteMyPasskeyForbidden{}, removed, helpers.MustMarshal(t, removed))
		assert.Equal(t, api.ErrorCode(domain.ErrUserSignInRequired().Code), api.ErrorCode(removed.(*api.DeleteMyPasskeyForbidden).Type))
		assert.ElementsMatch(t, []string{mine, second}, remaining(t, stale), "the session stays signed in, and the passkey stays")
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

	for name, refused := range map[string]string{
		"an empty name":                      "",
		"a name of more than 200 characters": strings.Repeat("a", 201),
	} {
		t.Run(name+" is refused and nothing changes", func(t *testing.T) {
			t.Parallel()
			userID := newUser(t)
			session := harness.CreateActiveSession(t, project.ID, userID)
			client := clientOf(t, session)
			token := harness.SessionToken(t, session)
			id := register(t, userID)
			before := listed(t, client)[id].Name

			status, body := cookieRequest(t, &http.Cookie{Name: "__Host-zitadel_session", Value: token},
				http.MethodPatch, "/projects/"+project.ID+"/users/me/passkeys/"+id, `{"name":"`+refused+`"}`,
				map[string]string{internalapi.CSRFHeader: internalapi.CSRFToken(token)})

			assert.Equal(t, http.StatusBadRequest, status, body)
			assert.Equal(t, before, listed(t, client)[id].Name)
		})
	}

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
		elsewhere, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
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

// verifyWithPasskey signs userID in with the credential on a new auth attempt
// and returns that attempt's id. The error is the verification's.
func verifyWithPasskey(t *testing.T, projectID, userID string, authenticator virtualwebauthn.Authenticator, credential virtualwebauthn.Credential) (string, error) {
	t.Helper()
	return verifyWithPasskeyOn(t, service.CreateAuthAttemptInput{ProjectID: projectID}, userID, authenticator, credential)
}

// verifyWithPasskeyOn is verifyWithPasskey on an attempt created from input,
// such as one on a session.
func verifyWithPasskeyOn(t *testing.T, input service.CreateAuthAttemptInput, userID string, authenticator virtualwebauthn.Authenticator, credential virtualwebauthn.Credential) (string, error) {
	t.Helper()
	projectID := input.ProjectID
	rp := helpers.PasskeyRelyingParty
	origin, err := url.Parse(rp.Origin)
	require.NoError(t, err)
	attempts := harness.EnsureAuthAttemptService(t)
	attempt, err := attempts.Create(t.Context(), input)
	require.NoError(t, err)
	_, err = harness.EnsureServiceDB(t).Statements().SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: userID}, userID)
	require.NoError(t, err)
	issued, err := attempts.IssueChallenge(t.Context(), service.IssueChallengeInput{
		ProjectID: projectID,
		AttemptID: attempt.ID,
		Challenge: service.PasskeyChallenge{RPID: rp.ID, RPOrigins: []url.URL{*origin}},
	})
	require.NoError(t, err)
	found, ok := issued.ChallengeByType(domain.AuthCheckTypePasskey)
	require.True(t, ok)
	challenge, ok := found.(*domain.AuthChallengePasskey)
	require.True(t, ok)
	options, err := domain.BuildPasskeyRequestOptions(challenge)
	require.NoError(t, err)
	assertionOptions, err := virtualwebauthn.ParseAssertionOptions(string(options))
	require.NoError(t, err)
	assertion := virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *assertionOptions)
	_, err = attempts.VerifyProof(t.Context(), service.VerifyProofInput{
		ProjectID:   projectID,
		AttemptID:   attempt.ID,
		ChallengeID: found.GetID(),
		Proof:       service.PasskeyProof{AssertionResponse: []byte(assertion)},
	})
	return attempt.ID, err
}

// signInFinishes are the ways a sign-in of userID, verified with a passkey
// before that passkey is removed by remove, can be finished afterwards, and
// what each must answer. bystanderID is another user of the project.
var signInFinishes = map[string]func(t *testing.T, projectID, userID, bystanderID string, remove func(t *testing.T, passkeyID string)){
	"an attempt verified with the passkey cannot be handed off": func(t *testing.T, projectID, userID, _ string, remove func(*testing.T, string)) {
		id, authenticator, credential := registerSignInPasskey(t, projectID, userID)
		attemptID, err := verifyWithPasskey(t, projectID, userID, authenticator, credential)
		require.NoError(t, err)

		remove(t, id)

		_, err = harness.EnsureAuthAttemptService(t).Handoff(t.Context(), service.HandoffInput{ProjectID: projectID, AttemptID: attemptID})
		assert.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
	},
	"a handoff token issued before it cannot be exchanged": func(t *testing.T, projectID, userID, _ string, remove func(*testing.T, string)) {
		id, authenticator, credential := registerSignInPasskey(t, projectID, userID)
		token := handOffWithPasskey(t, projectID, userID, authenticator, credential)

		remove(t, id)

		_, err := harness.EnsureSessionService(t).Exchange(t.Context(), service.ExchangeInput{ProjectID: projectID, HandoffToken: token})
		assert.ErrorIs(t, err, domain.ErrSessionInvalidHandoffToken())
	},
	"another user's handoff token still exchanges": func(t *testing.T, projectID, userID, bystanderID string, remove func(*testing.T, string)) {
		id, _, _ := registerSignInPasskey(t, projectID, userID)
		_, authenticator, credential := registerSignInPasskey(t, projectID, bystanderID)
		token := handOffWithPasskey(t, projectID, bystanderID, authenticator, credential)

		remove(t, id)

		_, err := harness.EnsureSessionService(t).Exchange(t.Context(), service.ExchangeInput{ProjectID: projectID, HandoffToken: token})
		assert.NoError(t, err)
	},
}

// registerSignInPasskey registers a passkey for userID that can sign them in,
// and returns its id with the authenticator and credential that hold it.
func registerSignInPasskey(t *testing.T, projectID, userID string) (string, virtualwebauthn.Authenticator, virtualwebauthn.Credential) {
	t.Helper()
	authenticator, credential := harness.RegisterPasskeyCredential(t, projectID, userID, "Sign-in")
	stored, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), projectID, userID)
	require.NoError(t, err)
	for _, passkey := range stored {
		if passkey.CredentialID == domain.EncodePasskeyCredentialID(credential.ID) {
			return passkey.ID, authenticator, credential
		}
	}
	require.FailNow(t, "the registered passkey is not stored")
	return "", authenticator, credential
}

func handOffWithPasskey(t *testing.T, projectID, userID string, authenticator virtualwebauthn.Authenticator, credential virtualwebauthn.Credential) string {
	t.Helper()
	attemptID, err := verifyWithPasskey(t, projectID, userID, authenticator, credential)
	require.NoError(t, err)
	handedOff, err := harness.EnsureAuthAttemptService(t).Handoff(t.Context(), service.HandoffInput{ProjectID: projectID, AttemptID: attemptID})
	require.NoError(t, err)
	return handedOff.HandoffToken.Plain()
}

// passkeyRemovalEvents returns the session.deleted and
// auth.factor.passkey.removed events of userID. It reads the store, because
// the event service lists nothing of a project nobody has claimed.
func passkeyRemovalEvents(t *testing.T, projectID, userID string) []*domain.Event {
	t.Helper()
	listed, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), events.ListOptions(projectID, 100))
	require.NoError(t, err)
	var found []*domain.Event
	for _, event := range listed.Items {
		if event.UserID == nil || *event.UserID != userID {
			continue
		}
		if event.EventType == domain.EventTypeSessionDeleted || event.EventType == domain.EventTypeAuthFactorPasskeyRemoved {
			found = append(found, event)
		}
	}
	return found
}

// An administrator removes any passkey of a user, the last one included, and
// ends every session of the user. A caller without user.write does not.
func TestDeleteUserPasskey(t *testing.T) {
	t.Parallel()

	type fixture struct {
		project *domain.Project
		userID  string
		passkey string
		session *domain.Session
	}
	newUser := func(t *testing.T, project *domain.Project, schemaURL string) string {
		t.Helper()
		userID := "user_admpk" + helpers.RandString(10)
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
	arrangeWith := func(t *testing.T, project *domain.Project, schemaURL string) fixture {
		t.Helper()
		userID := newUser(t, project, schemaURL)
		id := "upk_" + helpers.RandString(10)
		require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
			ID:           id,
			ProjectID:    project.ID,
			UserID:       userID,
			CredentialID: helpers.RandString(20),
			PublicKey:    []byte("key"),
			Transports:   []string{},
		}))
		return fixture{project: project, userID: userID, passkey: id, session: harness.CreateActiveSession(t, project.ID, userID)}
	}
	arrange := func(t *testing.T, project *domain.Project) fixture {
		t.Helper()
		return arrangeWith(t, project, harness.CreateUserSchema(t, project, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema))
	}
	newProject := func(t *testing.T) *domain.Project {
		t.Helper()
		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		return project
	}
	operatorOf := func(t *testing.T, project *domain.Project) *helpers.ApiClient {
		t.Helper()
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, client, project)
		return client
	}
	remove := func(t *testing.T, client *helpers.ApiClient, f fixture, id string) api.DeleteUserPasskeyRes {
		t.Helper()
		resp, err := client.DeleteUserPasskey(t.Context(), api.DeleteUserPasskeyParams{ProjectID: api.ProjectID(f.project.ID), UserID: api.UserID(f.userID), PasskeyID: api.PasskeyID(id)})
		require.NoError(t, err)
		return resp
	}
	remaining := func(t *testing.T, client *helpers.ApiClient, f fixture) []string {
		t.Helper()
		resp, err := client.ListUserPasskeys(t.Context(), api.ListUserPasskeysParams{ProjectID: api.ProjectID(f.project.ID), UserID: api.UserID(f.userID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserPasskeysResponse{}, resp, helpers.MustMarshal(t, resp))
		var ids []string
		for _, item := range resp.(*api.ListUserPasskeysResponse).Passkeys {
			ids = append(ids, item.ID)
		}
		return ids
	}

	t.Run("the last passkey goes, with every session of the user", func(t *testing.T) {
		t.Parallel()
		f := arrange(t, newProject(t))
		second := harness.CreateActiveSession(t, f.project.ID, f.userID)
		client := operatorOf(t, f.project)

		resp := remove(t, client, f, f.passkey)

		require.IsType(t, &api.DeleteUserPasskeyNoContent{}, resp, helpers.MustMarshal(t, resp))
		assert.Empty(t, remaining(t, client, f))
		stmts := harness.EnsureServiceDB(t).Statements()
		for _, id := range []string{f.session.ID, second.ID} {
			_, err := stmts.GetSessionByID(t.Context(), f.project.ID, id)
			assert.ErrorIs(t, err, domain.ErrSessionNotFound(), id)
		}
		counts := map[domain.EventType]int{}
		for _, event := range passkeyRemovalEvents(t, f.project.ID, f.userID) {
			counts[event.EventType]++
			if event.EventType == domain.EventTypeAuthFactorPasskeyRemoved {
				assert.NotNil(t, event.ActorType)
			}
		}
		assert.Equal(t, 2, counts[domain.EventTypeSessionDeleted])
		assert.Equal(t, 1, counts[domain.EventTypeAuthFactorPasskeyRemoved])
	})

	t.Run("a passkey check with the removed passkey fails as with an unknown one", func(t *testing.T) {
		t.Parallel()
		f := arrange(t, newProject(t))
		keptAuthenticator, kept := harness.RegisterPasskeyCredential(t, f.project.ID, f.userID, "Kept")
		removedAuthenticator, removed := harness.RegisterPasskeyCredential(t, f.project.ID, f.userID, "Removed")
		check := func(t *testing.T, authenticator virtualwebauthn.Authenticator, credential virtualwebauthn.Credential) error {
			t.Helper()
			_, err := verifyWithPasskey(t, f.project.ID, f.userID, authenticator, credential)
			return err
		}
		require.NoError(t, check(t, removedAuthenticator, removed), "the passkey verifies before it is removed")

		stored, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), f.project.ID, f.userID)
		require.NoError(t, err)
		var removedID string
		for _, passkey := range stored {
			if passkey.CredentialID == domain.EncodePasskeyCredentialID(removed.ID) {
				removedID = passkey.ID
			}
		}
		require.NotEmpty(t, removedID)
		resp := remove(t, operatorOf(t, f.project), f, removedID)
		require.IsType(t, &api.DeleteUserPasskeyNoContent{}, resp, helpers.MustMarshal(t, resp))

		unknownAuthenticator := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(f.userID)})
		unknown := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		unknownAuthenticator.AddCredential(unknown)
		unknownErr := check(t, unknownAuthenticator, unknown)
		require.Error(t, unknownErr)
		removedErr := check(t, removedAuthenticator, removed)
		require.Error(t, removedErr)
		var unknownRefusal, removedRefusal domain.Error
		require.ErrorAs(t, unknownErr, &unknownRefusal)
		require.ErrorAs(t, removedErr, &removedRefusal)
		assert.Equal(t, unknownRefusal.Code, removedRefusal.Code)

		assert.NoError(t, check(t, keptAuthenticator, kept), "the passkey that stayed still verifies")
	})

	for name, finish := range signInFinishes {
		t.Run("after the removal "+name, func(t *testing.T) {
			t.Parallel()
			project := newProject(t)
			schemaURL := harness.CreateUserSchema(t, project, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)
			f := arrangeWith(t, project, schemaURL)
			finish(t, project.ID, f.userID, newUser(t, project, schemaURL), func(t *testing.T, passkeyID string) {
				resp := remove(t, operatorOf(t, f.project), f, passkeyID)
				require.IsType(t, &api.DeleteUserPasskeyNoContent{}, resp, helpers.MustMarshal(t, resp))
			})
		})
	}

	t.Run("an unknown passkey is not found", func(t *testing.T) {
		t.Parallel()
		f := arrange(t, newProject(t))

		resp := remove(t, operatorOf(t, f.project), f, "upk_"+helpers.RandString(10))

		require.IsType(t, &api.DeleteUserPasskeyNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasskeyNotFound().Code), api.ErrorCode(resp.(*api.DeleteUserPasskeyNotFound).Type))
	})

	t.Run("mfa_enforced changes nothing", func(t *testing.T) {
		t.Parallel()
		project := newProject(t)
		f := arrange(t, project)
		publishMFAEnforced(t, project)
		deployPrimary(t, project.ID)
		client := operatorOf(t, project)

		resp := remove(t, client, f, f.passkey)

		require.IsType(t, &api.DeleteUserPasskeyNoContent{}, resp, helpers.MustMarshal(t, resp))
		assert.Empty(t, remaining(t, client, f))
	})

	t.Run("a token without user.write is refused, and the error names it", func(t *testing.T) {
		t.Parallel()
		project, operator := personOn(t, harness.SeedProjectAdmin)
		f := arrange(t, project)
		token := harness.AccessToken(t, operator, helpers.APIAudience, "user.read")

		status, body := bearerCall(t, token, http.MethodDelete, "/projects/"+project.ID+"/users/"+f.userID+"/passkeys/"+f.passkey, "")

		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
		assert.Contains(t, body, "user.write")
		assert.Equal(t, []string{f.passkey}, remaining(t, operatorOf(t, project), f))
	})
}

// A platform admin removes a person's passkey on the platform project from
// their own recent Console session, and with no token (ADR 098 §3).
func TestDeleteUserPasskeyOnThePlatform(t *testing.T) {
	t.Parallel()
	h := reservedHarness(t)
	platform := h.EnsurePlatformProject(t)
	stmts := h.EnsureServiceDB(t).Statements()

	adminID := reservedUser(t, h)
	named := domain.NewPlatformAdminAssignment(platform.ID, adminID)
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), named))
	t.Cleanup(func() {
		_ = stmts.RevokeAuthzAssignment(context.Background(), platform.ID, named.ID)
	})

	arrange := func(t *testing.T) string {
		t.Helper()
		userID := reservedUser(t, h)
		id := "upk_" + helpers.RandString(10)
		require.NoError(t, h.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
			ID:           id,
			ProjectID:    platform.ID,
			UserID:       userID,
			CredentialID: helpers.RandString(20),
			PublicKey:    []byte("key"),
			Transports:   []string{},
		}))
		return "/platform/users/" + userID + "/passkeys/" + id
	}

	t.Run("their own recent session removes it", func(t *testing.T) {
		t.Parallel()
		path := arrange(t)
		cookie := reservedCookie(t, h, adminID)

		status, body := reservedCall(t, h, cookie, http.MethodDelete, path, "")
		require.Equal(t, http.StatusNoContent, status, body)

		status, body = reservedCall(t, h, cookie, http.MethodDelete, path, "")
		assert.Equal(t, http.StatusNotFound, status, body)
		assert.Contains(t, body, "user.passkey_not_found")
	})

	t.Run("their token does not", func(t *testing.T) {
		t.Parallel()
		token := h.AccessToken(t, h.CreateActiveSession(t, platform.ID, adminID), helpers.APIAudience, "user.write")

		status, body := reservedBearerCall(t, h, token, http.MethodDelete, arrange(t), "")
		assert.Equal(t, http.StatusForbidden, status, body)
		assert.Contains(t, body, "auth.sign_in_required")
	})
}
