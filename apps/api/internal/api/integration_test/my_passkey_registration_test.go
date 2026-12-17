//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/events"
	api "go.zitadel.com/zitadel/v5/api"
)

// A person adds a passkey to their own account on their session cookie, once
// an auth attempt on that session proves it.
func TestMyPasskeyRegistration(t *testing.T) {
	t.Parallel()

	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	schemaURL := harness.CreateUserSchema(t, project, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)
	stmts := harness.EnsureServiceDB(t).Statements()

	newUser := func(t *testing.T) string {
		t.Helper()
		userID := "user_addpk" + helpers.RandString(10)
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
	withPassword := func(t *testing.T) string {
		t.Helper()
		userID := newUser(t)
		require.NoError(t, harness.EnsureUserFixture(t).SetPassword(t.Context(), &domain.SetUserPassword{
			ProjectID:   project.ID,
			UserID:      userID,
			EncodedHash: "not-a-real-hash",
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
	signedIn := func(t *testing.T, userID string) (*domain.Session, *helpers.ApiClient) {
		t.Helper()
		session := harness.CreateActiveSession(t, project.ID, userID)
		return session, clientOf(t, session)
	}
	proofFor := func(t *testing.T, session *domain.Session, userID string, factors ...domain.AuthCheck) string {
		t.Helper()
		attempt := &domain.AuthAttempt{
			ProjectID:  project.ID,
			SessionID:  &session.ID,
			TimeToLive: new(domain.AuthAttemptTTL),
			Checks:     append([]domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}}, factors...),
		}
		require.NoError(t, stmts.CreateAuthAttempt(t.Context(), attempt))
		t.Cleanup(func() { _ = stmts.DeleteAuthAttemptByID(context.Background(), project.ID, attempt.ID) })
		return attempt.ID
	}
	password := func() domain.AuthCheck {
		return domain.SetAuthFactorPassword(time.Now().Add(5 * time.Second))
	}
	begin := func(t *testing.T, client *helpers.ApiClient, attemptID string) api.CreateMyPasskeyRegistrationRes {
		t.Helper()
		resp, err := client.CreateMyPasskeyRegistration(t.Context(),
			&api.CreateMyPasskeyRegistrationRequest{AuthAttemptID: api.AttemptID(attemptID)},
			api.CreateMyPasskeyRegistrationParams{ProjectID: api.ProjectID(project.ID), Origin: *origin})
		require.NoError(t, err)
		return resp
	}
	began := func(t *testing.T, client *helpers.ApiClient, attemptID string) *api.CreateMyPasskeyRegistrationResponse {
		t.Helper()
		resp := begin(t, client, attemptID)
		require.IsType(t, &api.CreateMyPasskeyRegistrationResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.CreateMyPasskeyRegistrationResponse)
	}
	complete := func(t *testing.T, client *helpers.ApiClient, attemptID string, begun *api.CreateMyPasskeyRegistrationResponse) api.CompleteMyPasskeyRegistrationRes {
		t.Helper()
		rp := virtualwebauthn.RelyingParty{ID: origin.Hostname(), Name: origin.Hostname(), Origin: origin.String()}
		authenticator := virtualwebauthn.NewAuthenticator()
		credential := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		authenticator.AddCredential(credential)
		options, err := json.Marshal(begun.Options)
		require.NoError(t, err)
		parsed, err := virtualwebauthn.ParseAttestationOptions(string(options))
		require.NoError(t, err)
		var attestation api.CompleteMyPasskeyRegistrationRequestAttestation
		require.NoError(t, json.Unmarshal([]byte(virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *parsed)), &attestation))
		resp, err := client.CompleteMyPasskeyRegistration(t.Context(),
			&api.CompleteMyPasskeyRegistrationRequest{
				AuthAttemptID: api.AttemptID(attemptID),
				Attestation:   attestation,
				Name:          api.NewOptString("Work laptop"),
			},
			api.CompleteMyPasskeyRegistrationParams{ProjectID: api.ProjectID(project.ID), RegistrationID: begun.RegistrationID})
		require.NoError(t, err)
		return resp
	}
	stored := func(t *testing.T, userID string) int {
		t.Helper()
		passkeys, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), project.ID, userID)
		require.NoError(t, err)
		return len(passkeys)
	}
	requireUnmet := func(t *testing.T, resp api.CreateMyPasskeyRegistrationRes) {
		t.Helper()
		require.IsType(t, &api.CreateMyPasskeyRegistrationConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code), api.ErrorCode(resp.(*api.CreateMyPasskeyRegistrationConflict).Type))
	}

	requireNotEnabled := func(t *testing.T, resp api.CreateMyPasskeyRegistrationRes) {
		t.Helper()
		require.IsType(t, &api.CreateMyPasskeyRegistrationConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrUserPasskeysNotEnabled().Code), api.ErrorCode(resp.(*api.CreateMyPasskeyRegistrationConflict).Type))
	}

	t.Run("a password check adds the first passkey", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)
		attemptID := proofFor(t, session, userID, password())

		resp := complete(t, client, attemptID, began(t, client, attemptID))

		require.IsType(t, &api.FinishUserPasskeyRegistrationResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, "Work laptop", resp.(*api.FinishUserPasskeyRegistrationResponse).Name)
		assert.Equal(t, 1, stored(t, userID))

		listed, err := stmts.ListEvents(t.Context(), events.ListOptions(project.ID, 1000))
		require.NoError(t, err)
		var enrolled []*domain.Event
		for _, event := range listed.Items {
			if event.EventType == domain.EventTypeAuthFactorPasskeyEnrolled && event.UserID != nil && *event.UserID == userID {
				enrolled = append(enrolled, event)
			}
		}
		require.Len(t, enrolled, 1)
		require.NotNil(t, enrolled[0].EntityType)
		assert.Equal(t, "user_passkey", *enrolled[0].EntityType)
		require.NotNil(t, enrolled[0].EntityID)
		assert.Equal(t, resp.(*api.FinishUserPasskeyRegistrationResponse).ID, *enrolled[0].EntityID)
	})

	t.Run("a real check of the password adds the first passkey", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		setAttemptPassword(t, project, userID, "correct horse battery staple")
		session, client := signedIn(t, userID)
		attempts := harness.EnsureAuthAttemptService(t)
		attempt, err := attempts.Create(t.Context(), service.CreateAuthAttemptInput{ProjectID: project.ID, SessionID: &session.ID})
		require.NoError(t, err)
		_, err = stmts.SetAuthAttemptFactor(t.Context(), project.ID, attempt.ID, &domain.AuthFactorUser{UserID: userID}, userID)
		require.NoError(t, err)
		issued, err := attempts.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: project.ID,
			AttemptID: attempt.ID,
			Challenge: service.PasswordChallenge{},
		})
		require.NoError(t, err)
		challenge, ok := issued.ChallengeByType(domain.AuthCheckTypePassword)
		require.True(t, ok)
		_, err = attempts.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   project.ID,
			AttemptID:   attempt.ID,
			ChallengeID: challenge.GetID(),
			Proof:       service.PasswordProof{Password: "correct horse battery staple"},
		})
		require.NoError(t, err)

		resp := complete(t, client, attempt.ID, began(t, client, attempt.ID))

		require.IsType(t, &api.FinishUserPasskeyRegistrationResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, 1, stored(t, userID))
	})

	t.Run("a check copied from the session is refused", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)

		requireUnmet(t, begin(t, client, proofFor(t, session, userID, domain.SetAuthFactorPassword(time.Now().Add(-time.Minute)))))
	})

	t.Run("a user whose schema does not enable passkeys is refused", func(t *testing.T) {
		t.Parallel()
		withoutPasskeys := harness.CreateUserSchema(t, project, fmt.Sprintf(`{
			"title": "without passkeys",
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"$id": "without-passkeys",
			"objectType": "without-passkeys",
			"metaSchema": "%s/user-schema.json",
			"kind": "user-schema",
			"type": "object",
			"x-auth-methods": {
				"password": { "enabled": true }
			},
			"x-identifier": "email",
			"properties": {
				"email": { "type": "string", "format": "email", "x-unique": "project" }
			}
		}`, helpers.BuiltinSchemaBaseURL))
		userID := "user_addpk" + helpers.RandString(10)
		email, err := domain.NewCreateAttribute("email", userID+"@example.com", domain.AttributeUniquenessUnspecified)
		require.NoError(t, err)
		require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
			ProjectID:  project.ID,
			SchemaURL:  withoutPasskeys,
			ID:         userID,
			Attributes: domain.CreateAttributes{*email},
		}))
		require.NoError(t, harness.EnsureUserFixture(t).SetPassword(t.Context(), &domain.SetUserPassword{
			ProjectID:   project.ID,
			UserID:      userID,
			EncodedHash: "not-a-real-hash",
		}))
		session, client := signedIn(t, userID)

		requireNotEnabled(t, begin(t, client, proofFor(t, session, userID, password())))
	})

	t.Run("a real check of a passkey adds another one", func(t *testing.T) {
		t.Parallel()
		userID := newUser(t)
		session, client := signedIn(t, userID)
		_, authenticator, credential := registerSignInPasskey(t, project.ID, userID)
		attemptID, err := verifyWithPasskeyOn(t, service.CreateAuthAttemptInput{ProjectID: project.ID, SessionID: &session.ID}, userID, authenticator, credential)
		require.NoError(t, err)

		resp := complete(t, client, attemptID, began(t, client, attemptID))

		require.IsType(t, &api.FinishUserPasskeyRegistrationResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, 2, stored(t, userID))
		requireUnmet(t, begin(t, client, attemptID))
		assert.Equal(t, 2, stored(t, userID))
	})

	t.Run("an attempt without a check of its own is refused", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)

		requireUnmet(t, begin(t, client, proofFor(t, session, userID)))
	})

	t.Run("a password is not enough for a user who has a passkey", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)
		registerSignInPasskey(t, project.ID, userID)

		requireUnmet(t, begin(t, client, proofFor(t, session, userID, password())))
		assert.Equal(t, 1, stored(t, userID))
	})

	t.Run("an attempt of another session is refused", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		other, _ := signedIn(t, userID)
		_, client := signedIn(t, userID)

		requireUnmet(t, begin(t, client, proofFor(t, other, userID, password())))
	})

	t.Run("an attempt of another user is refused", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)

		requireUnmet(t, begin(t, client, proofFor(t, session, withPassword(t), password())))
	})

	t.Run("an attempt that does not exist is refused", func(t *testing.T) {
		t.Parallel()
		_, client := signedIn(t, withPassword(t))

		requireUnmet(t, begin(t, client, "att_"+helpers.RandString(12)))
	})

	t.Run("a proof that is gone before the ceremony finishes stores nothing", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)
		attemptID := proofFor(t, session, userID, password())
		begun := began(t, client, attemptID)
		require.NoError(t, stmts.DeleteAuthAttemptByID(t.Context(), project.ID, attemptID))

		resp := complete(t, client, attemptID, begun)

		require.IsType(t, &api.CompleteMyPasskeyRegistrationConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, 0, stored(t, userID))
	})

	t.Run("a proof that no longer proves the change before the ceremony finishes stores nothing", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)
		attemptID := proofFor(t, session, userID, password())
		begun := began(t, client, attemptID)
		registerSignInPasskey(t, project.ID, userID)

		resp := complete(t, client, attemptID, begun)

		require.IsType(t, &api.CompleteMyPasskeyRegistrationConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, 1, stored(t, userID))
	})

	t.Run("another session cannot finish the ceremony", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)
		begun := began(t, client, proofFor(t, session, userID, password()))
		other, otherClient := signedIn(t, userID)

		resp := complete(t, otherClient, proofFor(t, other, userID, password()), begun)

		require.IsType(t, &api.CompleteMyPasskeyRegistrationNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, 0, stored(t, userID))
	})

	t.Run("adding a passkey leaves the user's other sessions", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)
		other, _ := signedIn(t, userID)
		attemptID := proofFor(t, session, userID, password())

		require.IsType(t, &api.FinishUserPasskeyRegistrationResponse{}, complete(t, client, attemptID, began(t, client, attemptID)))

		_, err := stmts.GetSessionByID(t.Context(), project.ID, other.ID)
		assert.NoError(t, err)
	})

	for _, tt := range []struct {
		name     string
		atSignUp string
		now      string
		allowed  bool
	}{
		{name: "passkeys turned off after sign-up are refused", atSignUp: uvWithPass, now: `{"password": {"enabled": true}}`},
		{name: "passkeys turned on after sign-up are allowed", atSignUp: `{"password": {"enabled": true}}`, now: uvWithPass, allowed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			released, _ := uvProject(t)
			signUpSchema := uvDeploy(t, released.ID, tt.atSignUp, false, nil)
			userID := "user_addpk" + helpers.RandString(10)
			email, err := domain.NewCreateAttribute("email", userID+"@example.com", domain.AttributeUniquenessUnspecified)
			require.NoError(t, err)
			require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
				ProjectID:  released.ID,
				SchemaURL:  signUpSchema,
				ID:         userID,
				Attributes: domain.CreateAttributes{*email},
			}))
			require.NoError(t, harness.EnsureUserFixture(t).SetPassword(t.Context(), &domain.SetUserPassword{
				ProjectID:   released.ID,
				UserID:      userID,
				EncodedHash: "not-a-real-hash",
			}))
			nowSchema := uvDeploy(t, released.ID, tt.now, false, nil)
			_, _, releases, err := stmts.GetPrimaryRuntime(t.Context(), released.ID)
			require.NoError(t, err)
			pin, ok := releases.Pins(domain.ReleasePointerKindSchema)[uvObjectType]
			require.True(t, ok)
			require.Equal(t, nowSchema, pin.RevisionID)

			session := harness.CreateActiveSession(t, released.ID, userID)
			client := clientOf(t, session)
			attempt := &domain.AuthAttempt{
				ProjectID:  released.ID,
				SessionID:  &session.ID,
				ReleaseID:  releases.ID,
				TimeToLive: new(domain.AuthAttemptTTL),
				Checks:     []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}, password()},
			}
			require.NoError(t, stmts.CreateAuthAttempt(t.Context(), attempt))
			t.Cleanup(func() { _ = stmts.DeleteAuthAttemptByID(context.Background(), released.ID, attempt.ID) })

			resp, err := client.CreateMyPasskeyRegistration(t.Context(),
				&api.CreateMyPasskeyRegistrationRequest{AuthAttemptID: api.AttemptID(attempt.ID)},
				api.CreateMyPasskeyRegistrationParams{ProjectID: api.ProjectID(released.ID), Origin: *origin})
			require.NoError(t, err)

			if !tt.allowed {
				requireNotEnabled(t, resp)
				return
			}
			require.IsType(t, &api.CreateMyPasskeyRegistrationResponse{}, resp, helpers.MustMarshal(t, resp))
		})
	}

	t.Run("a request without the CSRF header is refused", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)
		client.SetOmitCSRF(true)

		resp := begin(t, client, proofFor(t, session, userID, password()))

		require.IsType(t, &api.CreateMyPasskeyRegistrationForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(resp.(*api.CreateMyPasskeyRegistrationForbidden).Type))
	})

	t.Run("an origin the project does not allow is refused", func(t *testing.T) {
		t.Parallel()
		userID := withPassword(t)
		session, client := signedIn(t, userID)

		resp, err := client.CreateMyPasskeyRegistration(t.Context(),
			&api.CreateMyPasskeyRegistrationRequest{AuthAttemptID: api.AttemptID(proofFor(t, session, userID, password()))},
			api.CreateMyPasskeyRegistrationParams{ProjectID: api.ProjectID(project.ID), Origin: url.URL{Scheme: "https", Host: "evil.example"}})
		require.NoError(t, err)

		require.IsType(t, &api.CreateMyPasskeyRegistrationForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("proj.origin_not_allowed"), api.ErrorCode(resp.(*api.CreateMyPasskeyRegistrationForbidden).Type))
	})

	t.Run("another project's id is refused", func(t *testing.T) {
		t.Parallel()
		elsewhere, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		userID := withPassword(t)
		session, client := signedIn(t, userID)

		resp, err := client.CreateMyPasskeyRegistration(t.Context(),
			&api.CreateMyPasskeyRegistrationRequest{AuthAttemptID: api.AttemptID(proofFor(t, session, userID, password()))},
			api.CreateMyPasskeyRegistrationParams{ProjectID: api.ProjectID(elsewhere.ID), Origin: url.URL{Scheme: origin.Scheme, Host: origin.Host}})
		require.NoError(t, err)

		require.IsType(t, &api.CreateMyPasskeyRegistrationForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("sess.project_mismatch"), api.ErrorCode(resp.(*api.CreateMyPasskeyRegistrationForbidden).Type))
	})
}
