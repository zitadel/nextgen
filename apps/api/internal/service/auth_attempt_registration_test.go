package service_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func passkeyTestOrigins(t *testing.T) []url.URL {
	t.Helper()
	origin, err := url.Parse(passkeyOrigin)
	require.NoError(t, err)
	return []url.URL{*origin}
}

// registrationChallengeAttempt returns an attempt carrying an issued passkey
// registration challenge plus the creation options a client would answer.
func registrationChallengeAttempt(t *testing.T, userID string, provisional bool, challengedAt time.Time) (*domain.AuthAttempt, []byte) {
	t.Helper()
	registrationChallenge, err := domain.CreatePasskeyRegistrationChallenge(
		userID, "alice@example.com", "Alice Example", nil, "", passkeyRPID, passkeyTestOrigins(t))
	require.NoError(t, err)
	check := domain.SetAuthChallengePasskeyRegistration("ch-reg-1", challengedAt, time.Time{}, 0)
	check.PasskeyRegistrationChallenge = registrationChallenge
	check.Provisional = provisional

	attempt := &domain.AuthAttempt{
		ProjectID: "proj",
		ID:        "att-1",
		Checks:    []domain.AuthCheck{check},
	}
	options, err := domain.BuildPasskeyCreationOptions(check)
	require.NoError(t, err)
	return attempt, options
}

// attestRegistration answers creation options with a real attestation from a
// fresh virtual authenticator.
func attestRegistration(t *testing.T, options []byte) []byte {
	t.Helper()

	rp := virtualwebauthn.RelyingParty{ID: passkeyRPID, Name: "Example", Origin: passkeyOrigin}
	auth := virtualwebauthn.NewAuthenticator()
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	auth.AddCredential(cred)

	attestationOptions, err := virtualwebauthn.ParseAttestationOptions(string(options))
	require.NoError(t, err)

	return []byte(virtualwebauthn.CreateAttestationResponse(rp, auth, cred, *attestationOptions))
}

func TestAuthAttemptService_IssueChallenge_PasskeyRegistration(t *testing.T) {
	t.Run("provisional mints a user handle without listing passkeys", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
			Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}, nil)
		stmts.EXPECT().NewManagedID(string(domain.PrefixUser)).Return("user_minted01", nil)
		stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), "proj", "att-1", gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ string, ch domain.AuthChallenge) error {
				ch.SetID("ch-reg-1")
				ch.SetLastChallengedAt(time.Now())
				return nil
			})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		attempt, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{
				Username:  "alice@example.com",
				RPID:      passkeyRPID,
				RPOrigins: passkeyTestOrigins(t),
			},
		})
		require.NoError(t, err)

		check, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
		require.True(t, ok)
		registration, ok := check.(*domain.AuthChallengePasskeyRegistration)
		require.True(t, ok)
		assert.True(t, registration.Provisional)
		assert.Equal(t, "user_minted01", registration.UserID)
		assert.Empty(t, registration.ExcludeIDs)
	})

	t.Run("pinned user excludes existing credentials", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
			Return(&domain.AuthAttempt{
				ProjectID: "proj", ID: "att-1",
				// Signed in with a passkey that verified the user: the user
				// has one, so the password alone would not do.
				Checks: []domain.AuthCheck{
					&domain.AuthFactorUser{UserID: passkeyUserID},
					&domain.AuthFactorPasskey{UserID: passkeyUserID, UserVerified: true},
				},
			}, nil)
		expectListUserPasskeys(stmts, []*domain.UserPasskey{{
			ProjectID:    "proj",
			UserID:       passkeyUserID,
			CredentialID: base64.RawURLEncoding.EncodeToString([]byte("existing-cred")),
		}})
		expectRegistrationUser(stmts, `{"type":"object"}`, nil)
		stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), "proj", "att-1", gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ string, ch domain.AuthChallenge) error {
				ch.SetID("ch-reg-1")
				ch.SetLastChallengedAt(time.Now())
				return nil
			})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		attempt, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{
				RPID:      passkeyRPID,
				RPOrigins: passkeyTestOrigins(t),
			},
		})
		require.NoError(t, err)

		check, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
		require.True(t, ok)
		registration := check.(*domain.AuthChallengePasskeyRegistration)
		assert.False(t, registration.Provisional)
		assert.Equal(t, passkeyUserID, registration.UserID)
		assert.Len(t, registration.ExcludeIDs, 1)
	})

	t.Run("caller-chosen handle for a fresh ceremony is replaced by a mint", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
			Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}, nil)
		stmts.EXPECT().NewManagedID(string(domain.PrefixUser)).Return("user_minted01", nil)
		stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), "proj", "att-1", gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ string, ch domain.AuthChallenge) error {
				ch.SetID("ch-reg-1")
				ch.SetLastChallengedAt(time.Now())
				return nil
			})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		attempt, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{
				UserID:    "user_attacker_chosen",
				RPID:      passkeyRPID,
				RPOrigins: passkeyTestOrigins(t),
			},
		})
		require.NoError(t, err)

		check, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
		require.True(t, ok)
		registration := check.(*domain.AuthChallengePasskeyRegistration)
		assert.True(t, registration.Provisional)
		assert.Equal(t, "user_minted01", registration.UserID,
			"a caller-chosen handle must never become the ceremony's user id")
	})

	t.Run("re-issue keeps the in-flight provisional handle", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		priorAttempt, _ := registrationChallengeAttempt(t, "user_minted01", true, time.Now())
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(priorAttempt, nil)
		// No NewManagedID expectation: the prior ceremony's handle is kept.
		stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), "proj", "att-1", gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ string, ch domain.AuthChallenge) error {
				ch.SetID("ch-reg-2")
				ch.SetLastChallengedAt(time.Now())
				return nil
			})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		attempt, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{
				UserID:    "user_minted01",
				RPID:      passkeyRPID,
				RPOrigins: passkeyTestOrigins(t),
			},
		})
		require.NoError(t, err)

		check, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
		require.True(t, ok)
		registration := check.(*domain.AuthChallengePasskeyRegistration)
		assert.True(t, registration.Provisional)
		assert.Equal(t, "user_minted01", registration.UserID)
	})

	t.Run("pinned user rejects a mismatching requested user", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
			Return(&domain.AuthAttempt{
				ProjectID: "proj", ID: "att-1",
				Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}},
			}, nil)
		expectListUserPasskeys(stmts, nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{
				UserID:    "someone-else",
				RPID:      passkeyRPID,
				RPOrigins: passkeyTestOrigins(t),
			},
		})
		assert.ErrorIs(t, err, domain.ErrAuthAttemptInvalidRequest())
	})
}

// TestAuthAttemptService_IssueChallenge_PasskeyRegistration_CreationOptions
// pins the browser-facing ceremony options: a passkey must be created as a
// discoverable credential (residentKey required — without it usernameless
// login breaks silently), and a ceremony without a collected identifier gets
// the neutral account label rather than an empty one.
func TestAuthAttemptService_IssueChallenge_PasskeyRegistration_CreationOptions(t *testing.T) {
	ctrl := gomock.NewController(t)
	stmts := mocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
		Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}, nil)
	stmts.EXPECT().NewManagedID(string(domain.PrefixUser)).Return("user_minted01", nil)
	stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), "proj", "att-1", gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, ch domain.AuthChallenge) error {
			ch.SetID("ch-reg-1")
			ch.SetLastChallengedAt(time.Now())
			return nil
		})

	svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
	attempt, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
		ProjectID: "proj",
		AttemptID: "att-1",
		Challenge: service.PasskeyRegistrationChallenge{
			RPID:      passkeyRPID,
			RPOrigins: passkeyTestOrigins(t),
		},
	})
	require.NoError(t, err)

	check, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
	require.True(t, ok)
	options, err := domain.BuildPasskeyCreationOptions(check.(*domain.AuthChallengePasskeyRegistration))
	require.NoError(t, err)

	var optMap map[string]any
	require.NoError(t, json.Unmarshal(options, &optMap))
	selection, ok := optMap["authenticatorSelection"].(map[string]any)
	require.True(t, ok, "creation options must include authenticatorSelection")
	assert.Equal(t, "required", selection["residentKey"])
	assert.Equal(t, "preferred", selection["userVerification"])
	user, ok := optMap["user"].(map[string]any)
	require.True(t, ok, "creation options must include a user object")
	assert.Equal(t, "Passkey account", user["name"],
		"a ceremony without a collected identifier gets the neutral label")
	assert.Empty(t, user["displayName"])
}

const registrationUserSchemaURL = "https://s/human"

// expectRegistrationUser serves the user-ref reads for passkeyUserID: the
// project's one user schema, and the user with the given attributes, or no
// user when attributes is nil.
func expectRegistrationUser(stmts *mocks.MockAllStatements, schemaDocument string, attributes map[string]any) {
	stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.JSONSchema]{
		Items: []*domain.JSONSchema{{
			ProjectID: "proj",
			URL:       registrationUserSchemaURL,
			Kind:      domain.JSONSchemaKindUserSchema,
			Schema:    []byte(schemaDocument),
		}},
	}, nil)
	var users []*domain.User
	if attributes != nil {
		users = append(users, &domain.User{
			ProjectID:  "proj",
			ID:         passkeyUserID,
			SchemaURL:  registrationUserSchemaURL,
			Attributes: domain.AttributesFromMap(attributes),
		})
	}
	stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.User]{Items: users}, nil)
}

// TestAuthAttemptService_IssueChallenge_PasskeyRegistration_Labels pins the
// user labels of a ceremony that enrolls a signed-in user.
func TestAuthAttemptService_IssueChallenge_PasskeyRegistration_Labels(t *testing.T) {
	const identifierSchema = `{"type":"object","x-identifier":"email","properties":{"email":{"type":"string"}}}`
	signedIn := func() *domain.AuthAttempt {
		return &domain.AuthAttempt{
			ProjectID: "proj", ID: "att-1",
			Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}, &domain.AuthFactorPassword{}},
		}
	}
	tests := []struct {
		name            string
		attempt         func() *domain.AuthAttempt
		username        string
		expect          func(stmts *mocks.MockAllStatements)
		wantName        string
		wantDisplayName string
	}{
		{
			name:    "no typed identifier uses the designated identifier",
			attempt: signedIn,
			expect: func(stmts *mocks.MockAllStatements) {
				expectRegistrationUser(stmts, identifierSchema, map[string]any{"email": "a@example.com"})
			},
			wantName:        "a@example.com",
			wantDisplayName: "a@example.com",
		},
		{
			name:            "typed identifier wins",
			attempt:         signedIn,
			username:        "b@example.com",
			wantName:        "b@example.com",
			wantDisplayName: "b@example.com",
		},
		{
			name:    "schema without x-identifier keeps the default",
			attempt: signedIn,
			expect: func(stmts *mocks.MockAllStatements) {
				expectRegistrationUser(stmts, `{"type":"object"}`, map[string]any{"email": "a@example.com"})
			},
			wantName: "Passkey account",
		},
		{
			name:    "user without the identifier value keeps the default",
			attempt: signedIn,
			expect: func(stmts *mocks.MockAllStatements) {
				expectRegistrationUser(stmts, identifierSchema, map[string]any{"name": "Alice"})
			},
			wantName: "Passkey account",
		},
		{
			name:     "deleted user keeps the default",
			attempt:  signedIn,
			expect:   func(stmts *mocks.MockAllStatements) { expectRegistrationUser(stmts, identifierSchema, nil) },
			wantName: "Passkey account",
		},
		{
			name: "internal attempt keeps the default",
			attempt: func() *domain.AuthAttempt {
				return &domain.AuthAttempt{
					ProjectID: "proj", ID: "att-1", Internal: true,
					Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}},
				}
			},
			wantName: "Passkey account",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(tt.attempt(), nil)
			expectListUserPasskeys(stmts, nil)
			if tt.expect != nil {
				tt.expect(stmts)
			}
			stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), "proj", "att-1", gomock.Any()).
				DoAndReturn(func(_ context.Context, _, _ string, ch domain.AuthChallenge) error {
					ch.SetID("ch-reg-1")
					ch.SetLastChallengedAt(time.Now())
					return nil
				})

			svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
			attempt, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
				ProjectID: "proj",
				AttemptID: "att-1",
				Challenge: service.PasskeyRegistrationChallenge{
					Username:  tt.username,
					RPID:      passkeyRPID,
					RPOrigins: passkeyTestOrigins(t),
				},
			})
			require.NoError(t, err)

			check, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
			require.True(t, ok)
			options, err := domain.BuildPasskeyCreationOptions(check.(*domain.AuthChallengePasskeyRegistration))
			require.NoError(t, err)
			var parsed struct {
				User struct {
					Name        string `json:"name"`
					DisplayName string `json:"displayName"`
				} `json:"user"`
			}
			require.NoError(t, json.Unmarshal(options, &parsed))
			assert.Equal(t, tt.wantName, parsed.User.Name)
			assert.Equal(t, tt.wantDisplayName, parsed.User.DisplayName)
		})
	}

	t.Run("storage fault is an internal error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(signedIn(), nil)
		expectListUserPasskeys(stmts, nil)
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("database down"))

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{
				RPID:      passkeyRPID,
				RPOrigins: passkeyTestOrigins(t),
			},
		})
		assert.ErrorIs(t, err, domain.ErrInternal(nil))
	})

	t.Run("identified user without a credential is refused before the label is read", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		// No ListJSONSchemas or ListUsers expectation: the guard refuses first.
		// It reads the user's passkeys, which decide the checks an enrollment
		// takes, and records the refusal.
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(&domain.AuthAttempt{
			ProjectID: "proj", ID: "att-1",
			Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}},
		}, nil)
		expectListUserPasskeys(stmts, nil)
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{
				RPID:      passkeyRPID,
				RPOrigins: passkeyTestOrigins(t),
			},
		})
		assert.ErrorIs(t, err, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	})
}

// Under a release whose authentication policy sets mfa_enforced, a
// registration asks for user verification when the flow's user schema does
// not enable password, and prefers it otherwise. Verification then holds the
// attestation to it.
func TestAuthAttemptService_IssueChallenge_PasskeyRegistration_UserVerification(t *testing.T) {
	const (
		releaseID    = "rel-1"
		policyRevID  = "polrev-1"
		schemaURL    = "sch-pinned"
		schemaHandle = "human-user"
		withPassword = `{"type": "object", "x-auth-methods": {"password": {"enabled": true}, "passkey": {"enabled": true}}}`
		passkeyOnly  = `{"type": "object", "x-auth-methods": {"passkey": {"enabled": true}}}`
	)
	release := &domain.Release{ID: releaseID, Pointers: []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindPolicy, Handle: domain.PolicyAuthentication, RevisionID: policyRevID},
		{Kind: domain.ReleasePointerKindSchema, Handle: schemaHandle, RevisionID: schemaURL},
	}}
	tests := []struct {
		name      string
		releaseID string
		mfa       string
		schema    string
		want      string
	}{
		{name: "no release prefers it", want: "preferred"},
		{name: "mfa_enforced false prefers it", releaseID: releaseID, mfa: `{"mfa_enforced": false}`, want: "preferred"},
		{name: "mfa_enforced with password prefers it", releaseID: releaseID, mfa: `{"mfa_enforced": true}`, schema: withPassword, want: "preferred"},
		{name: "mfa_enforced without password requires it", releaseID: releaseID, mfa: `{"mfa_enforced": true}`, schema: passkeyOnly, want: "required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
				Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1", ReleaseID: tt.releaseID}, nil)
			stmts.EXPECT().NewManagedID(string(domain.PrefixUser)).Return("user_minted01", nil)
			if tt.releaseID != "" {
				stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(release, nil)
				stmts.EXPECT().GetPolicyRevision(gomock.Any(), "proj", policyRevID).
					Return(&domain.Policy{Name: domain.PolicyAuthentication, RevisionID: policyRevID, Config: []byte(tt.mfa)}, nil)
			}
			if tt.schema != "" {
				stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj", schemaURL).Times(2).
					Return(&domain.JSONSchema{URL: schemaURL, ObjectType: new(schemaHandle), Schema: []byte(tt.schema)}, nil)
			}
			stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), "proj", "att-1", gomock.Any()).Return(nil)

			svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
			attempt, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
				ProjectID: "proj",
				AttemptID: "att-1",
				Challenge: service.PasskeyRegistrationChallenge{
					UserSchemaURL: schemaURL,
					RPID:          passkeyRPID,
					RPOrigins:     passkeyTestOrigins(t),
				},
			})
			require.NoError(t, err)

			check, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
			require.True(t, ok)
			options, err := domain.BuildPasskeyCreationOptions(check.(*domain.AuthChallengePasskeyRegistration))
			require.NoError(t, err)
			var optMap struct {
				AuthenticatorSelection struct {
					UserVerification string `json:"userVerification"`
				} `json:"authenticatorSelection"`
			}
			require.NoError(t, json.Unmarshal(options, &optMap))
			assert.Equal(t, tt.want, optMap.AuthenticatorSelection.UserVerification)
		})
	}
}

// A ceremony that requires user verification refuses an attestation without
// it, and stores nothing.
func TestAuthAttemptService_VerifyProof_PasskeyRegistration_RequiredUserVerification(t *testing.T) {
	ctrl := gomock.NewController(t)
	stmts := mocks.NewMockAllStatements(ctrl)
	attempt, _ := registrationChallengeAttempt(t, "user_minted01", true, time.Now())
	registration, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
	require.True(t, ok)
	challenge := registration.(*domain.AuthChallengePasskeyRegistration)
	challenge.UserVerification = "required"
	options, err := domain.BuildPasskeyCreationOptions(challenge)
	require.NoError(t, err)
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)
	// The failure is recorded against the challenge; no credential is stored.
	stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), "proj", "att-1", gomock.Any()).Return(nil)
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

	rp := virtualwebauthn.RelyingParty{ID: passkeyRPID, Name: "Example", Origin: passkeyOrigin}
	auth := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserNotVerified: true})
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	auth.AddCredential(cred)
	attestationOptions, err := virtualwebauthn.ParseAttestationOptions(string(options))
	require.NoError(t, err)

	svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
	_, err = svc.VerifyProof(t.Context(), service.VerifyProofInput{
		ProjectID:   "proj",
		AttemptID:   "att-1",
		ChallengeID: "ch-reg-1",
		Proof: service.PasskeyRegistrationProof{
			AttestationResponse: []byte(virtualwebauthn.CreateAttestationResponse(rp, auth, cred, *attestationOptions)),
			CreateUser:          createUserFactory(),
		},
	})
	assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
}

// A refused enrollment writes auth.factor.passkey.enrollment_refused with the
// user, the attempt and the reason, at issue and at verification, and stores
// nothing. A flow's attempt writes each reason once.
func TestAuthAttemptService_PasskeyEnrollmentRefused(t *testing.T) {
	expectRefusedEvent := func(t *testing.T, stmts *mocks.MockAllStatements) {
		t.Helper()
		var event *domain.Event
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, ev *domain.Event) error {
				event = ev
				return nil
			})
		t.Cleanup(func() {
			require.NotNil(t, event)
			assert.Equal(t, domain.EventTypeAuthFactorPasskeyEnrollmentRefused, event.EventType)
			assert.Equal(t, new("user"), event.EntityType)
			assert.Equal(t, new(passkeyUserID), event.EntityID)
			assert.Equal(t, new(passkeyUserID), event.UserID)
			var payload domain.AuthFactorPasskeyEnrollmentRefusedPayload
			require.NoError(t, json.Unmarshal(event.Payload, &payload))
			assert.Equal(t, domain.AuthFactorPasskeyEnrollmentRefusedPayload{
				AuthAttemptID: "att-1",
				Reason:        domain.PasskeyEnrollmentRefusedNoUserVerifiedPasskey,
			}, payload)
		})
	}
	existing := []*domain.UserPasskey{{ProjectID: "proj", UserID: passkeyUserID, CredentialID: "ZXhpc3Rpbmc"}}

	t.Run("at issue", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
			Return(&domain.AuthAttempt{
				ProjectID: "proj", ID: "att-1",
				Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}, &domain.AuthFactorPassword{}},
			}, nil)
		expectListUserPasskeys(stmts, existing)
		expectRefusedEvent(t, stmts)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{RPID: passkeyRPID, RPOrigins: passkeyTestOrigins(t)},
		})
		assert.ErrorIs(t, err, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	})

	t.Run("at verification", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		attempt, options := registrationChallengeAttempt(t, passkeyUserID, false, time.Now())
		attempt.SetCheck(&domain.AuthFactorUser{UserID: passkeyUserID})
		attempt.SetCheck(&domain.AuthFactorPassword{})
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)
		expectListUserPasskeys(stmts, existing)
		expectRefusedEvent(t, stmts)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-reg-1",
			Proof:       service.PasskeyRegistrationProof{AttestationResponse: attestRegistration(t, options)},
		})
		assert.ErrorIs(t, err, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	})

	for name, tc := range map[string]struct {
		recordedAttempt, recordedReason string
		writes                          bool
	}{
		"a flow's attempt writes a reason once": {
			recordedAttempt: "att-1", recordedReason: domain.PasskeyEnrollmentRefusedNoUserVerifiedPasskey,
		},
		"a flow's attempt writes another reason": {
			recordedAttempt: "att-1", recordedReason: domain.PasskeyEnrollmentRefusedNoCheck, writes: true,
		},
		"another attempt of the flow does not count": {
			recordedAttempt: "att-0", recordedReason: domain.PasskeyEnrollmentRefusedNoUserVerifiedPasskey, writes: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
				Return(&domain.AuthAttempt{
					ProjectID: "proj", ID: "att-1", FlowID: "flow-1",
					Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}, &domain.AuthFactorPassword{}},
				}, nil)
			expectListUserPasskeys(stmts, existing)
			recorded, err := json.Marshal(domain.AuthFactorPasskeyEnrollmentRefusedPayload{AuthAttemptID: tc.recordedAttempt, Reason: tc.recordedReason})
			require.NoError(t, err)
			stmts.EXPECT().ListEvents(gomock.Any(), gomock.Any()).
				Return(&database.ListResult[*domain.Event]{Items: []*domain.Event{{
					EventType: domain.EventTypeAuthFactorPasskeyEnrollmentRefused,
					Payload:   recorded,
				}}}, nil)
			if tc.writes {
				expectRefusedEvent(t, stmts)
			}

			svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
			_, err = svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
				ProjectID: "proj",
				AttemptID: "att-1",
				Challenge: service.PasskeyRegistrationChallenge{RPID: passkeyRPID, RPOrigins: passkeyTestOrigins(t)},
			})
			assert.ErrorIs(t, err, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		})
	}

	// The caller sends the user to the provider again, and the enrollment can
	// still succeed. Another reason is an event with or without that trip.
	for name, tc := range map[string]struct {
		factor      domain.AuthCheck
		reauthAhead bool
		passkeys    []*domain.UserPasskey
		writes      []string
	}{
		"an external sign-in that is not recent, before the trip to the provider": {
			factor: &domain.AuthFactorSSO{LinkID: "l"}, reauthAhead: true,
		},
		"an external sign-in that is not recent, without a trip": {
			factor: &domain.AuthFactorSSO{LinkID: "l"}, writes: []string{domain.PasskeyEnrollmentRefusedExternalSignInNotRecent},
		},
		"another reason before a trip": {
			factor: &domain.AuthFactorPassword{}, reauthAhead: true, passkeys: existing,
			writes: []string{domain.PasskeyEnrollmentRefusedNoUserVerifiedPasskey},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
				Return(&domain.AuthAttempt{
					ProjectID: "proj", ID: "att-1",
					Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}, tc.factor},
				}, nil)
			expectListUserPasskeys(stmts, tc.passkeys)
			// Registered before the service's catch-all InsertEvent, so it
			// sees every event.
			var written []string
			stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, ev *domain.Event) error {
					var payload domain.AuthFactorPasskeyEnrollmentRefusedPayload
					require.NoError(t, json.Unmarshal(ev.Payload, &payload))
					written = append(written, payload.Reason)
					return nil
				}).AnyTimes()

			svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
			_, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
				ProjectID: "proj",
				AttemptID: "att-1",
				Challenge: service.PasskeyRegistrationChallenge{RPID: passkeyRPID, RPOrigins: passkeyTestOrigins(t), SSOReauthFollows: tc.reauthAhead},
			})
			assert.ErrorIs(t, err, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
			assert.Equal(t, tc.writes, written)
		})
	}

	// A mismatching user is a bad request, not a refusal: no event.
	t.Run("another error writes nothing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
			Return(&domain.AuthAttempt{
				ProjectID: "proj", ID: "att-1",
				Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}, &domain.AuthFactorPassword{}},
			}, nil)
		expectListUserPasskeys(stmts, existing)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyRegistrationChallenge{UserID: "someone-else", RPID: passkeyRPID, RPOrigins: passkeyTestOrigins(t)},
		})
		assert.ErrorIs(t, err, domain.ErrAuthAttemptInvalidRequest())
	})
}

// TestAuthAttemptService_VerifyProof_DiscoverableLoginPersistsUserFactor pins
// that a usernameless assertion writes the resolved user as a real check row:
// exchange user binding, password step-up, and enrollment targeting all key
// on the persisted user factor.
func TestAuthAttemptService_VerifyProof_DiscoverableLoginPersistsUserFactor(t *testing.T) {
	ctrl := gomock.NewController(t)
	stmts := mocks.NewMockAllStatements(ctrl)
	f := newPasskeyFixture(t)

	challenge, err := domain.CreatePasskeyChallenge("", nil, "preferred", passkeyRPID, f.origins)
	require.NoError(t, err)
	check := domain.SetAuthChallengePasskey("ch-pk-1", time.Now(), time.Time{}, 0)
	check.PasskeyChallenge = challenge
	attempt := &domain.AuthAttempt{
		ProjectID: "proj",
		ID:        "att-1",
		Checks:    []domain.AuthCheck{check},
	}
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)
	// The assertion's user handle resolves the user; their credentials load
	// for verification.
	expectListUserPasskeys(stmts, []*domain.UserPasskey{f.passkey})
	stmts.EXPECT().UpdateUserPasskey(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

	var pinnedUser domain.AuthFactor
	stmts.EXPECT().SetAuthAttemptFactor(gomock.Any(), "proj", "att-1", gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, factor domain.AuthFactor, _ string) (string, error) {
			pinnedUser = factor
			return "ch-user-1", nil
		})
	stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), "proj", "att-1", gomock.Any(), "ch-pk-1", gomock.Any()).Return(nil)

	rawChallenge, err := base64.RawURLEncoding.DecodeString(challenge.Challenge)
	require.NoError(t, err)
	assertion := virtualwebauthn.CreateAssertionResponse(f.rp, f.auth, f.cred, virtualwebauthn.AssertionOptions{
		Challenge:      rawChallenge,
		RelyingPartyID: challenge.RPID,
	})

	svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
	got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
		ProjectID:   "proj",
		AttemptID:   "att-1",
		ChallengeID: "ch-pk-1",
		Proof:       service.PasskeyProof{AssertionResponse: []byte(assertion)},
	})
	require.NoError(t, err)

	require.NotNil(t, pinnedUser, "the discoverable login must persist the resolved user factor")
	assert.Equal(t, passkeyUserID, pinnedUser.(*domain.AuthFactorUser).UserID)
	gotUser, ok := got.FactorByType(domain.AuthCheckTypeUser)
	require.True(t, ok)
	assert.Equal(t, passkeyUserID, gotUser.(*domain.AuthFactorUser).UserID)
}

func TestAuthAttemptService_VerifyProof_PasskeyRegistration(t *testing.T) {
	t.Run("provisional creates user, credential, and factors in one transaction", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		var events []*domain.Event
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, ev *domain.Event) error {
				events = append(events, ev)
				return nil
			}).AnyTimes()
		attempt, options := registrationChallengeAttempt(t, "user_minted01", true, time.Now())
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)

		var createdPasskey *domain.CreateUserPasskey
		var userFactor domain.AuthFactor
		var succeededFactor domain.AuthFactor
		createUser := mocks.NewMockUserAction(ctrl)
		gomock.InOrder(
			createUser.EXPECT().Prepare(gomock.Any()).Return(nil),
			createUser.EXPECT().Apply(gomock.Any(), gomock.Any()).Return(nil),
			stmts.EXPECT().CreateUserPasskey(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, p *domain.CreateUserPasskey) error {
					p.ID = "upk_test01"
					createdPasskey = p
					return nil
				}),
			stmts.EXPECT().SetAuthAttemptFactor(gomock.Any(), "proj", "att-1", gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, _, _ string, factor domain.AuthFactor, _ string) (string, error) {
					userFactor = factor
					return "ch-user-1", nil
				}),
			stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), "proj", "att-1", gomock.Any(), "ch-reg-1", gomock.Any()).
				DoAndReturn(func(_ context.Context, _, _ string, factor domain.AuthFactor, _, _ string) error {
					succeededFactor = factor
					return nil
				}),
		)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-reg-1",
			Proof: service.PasskeyRegistrationProof{
				AttestationResponse: attestRegistration(t, options),
				Name:                "Work laptop",
				CreateUser: func(_ context.Context, userID string) ([]service.UserAction, error) {
					assert.Equal(t, "user_minted01", userID,
						"the factory must receive the challenge's authoritative handle")
					return []service.UserAction{createUser}, nil
				},
			},
		})
		require.NoError(t, err)

		require.NotNil(t, createdPasskey)
		assert.Equal(t, "proj", createdPasskey.ProjectID)
		assert.Equal(t, "user_minted01", createdPasskey.UserID)
		assert.Equal(t, "Work laptop", createdPasskey.Name)

		require.NotNil(t, userFactor)
		user, ok := userFactor.(*domain.AuthFactorUser)
		require.True(t, ok)
		assert.Equal(t, "user_minted01", user.UserID)

		registration, ok := succeededFactor.(*domain.AuthFactorPasskeyRegistration)
		require.True(t, ok)
		assert.Equal(t, "user_minted01", registration.UserID)
		assert.Equal(t, createdPasskey.CredentialID, registration.CredentialID)

		gotUser, ok := got.FactorByType(domain.AuthCheckTypeUser)
		require.True(t, ok)
		assert.Equal(t, "user_minted01", gotUser.(*domain.AuthFactorUser).UserID)
		_, ok = got.FactorByType(domain.AuthCheckTypePasskeyRegistration)
		assert.True(t, ok)

		// The credential row's identity rides on the factor.
		assert.Equal(t, "upk_test01", registration.PasskeyID)
		assert.Equal(t, "Work laptop", registration.Name)

		// The directly-set user factor emits its own check-succeeded event.
		var userCheckEvents int
		for _, ev := range events {
			if ev.EventType != domain.EventTypeAuthCheckSucceeded {
				continue
			}
			var payload domain.AuthCheckPayload
			require.NoError(t, json.Unmarshal(ev.Payload, &payload))
			if payload.CheckID == "ch-user-1" {
				userCheckEvents++
				assert.Equal(t, domain.AuthCheckTypeUser.String(), payload.CheckType)
				assert.Equal(t, "att-1", payload.AuthAttemptID)
			}
		}
		assert.Equal(t, 1, userCheckEvents, "the user factor must emit exactly one auth.check.succeeded event")
	})

	t.Run("existing user skips the create-user actions", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		attempt, options := registrationChallengeAttempt(t, passkeyUserID, false, time.Now())
		attempt.SetCheck(&domain.AuthFactorUser{UserID: passkeyUserID})
		attempt.SetCheck(&domain.AuthFactorPassword{})
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)
		expectListUserPasskeys(stmts, nil)

		var createdPasskey *domain.CreateUserPasskey
		stmts.EXPECT().CreateUserPasskey(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, p *domain.CreateUserPasskey) error {
				p.ID = "upk_test01"
				createdPasskey = p
				return nil
			})
		// No SetAuthAttemptFactor expectation: the user factor is proof-backed
		// and must not be rewritten (nor re-emitted) by an enrollment.
		stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), "proj", "att-1", gomock.Any(), "ch-reg-1", gomock.Any()).Return(nil)

		// No Prepare/Apply expectations: applying it would fail the test.
		createUser := mocks.NewMockUserAction(ctrl)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-reg-1",
			Proof: service.PasskeyRegistrationProof{
				AttestationResponse: attestRegistration(t, options),
				CreateUser:          createUserFactory(createUser),
			},
		})
		require.NoError(t, err)
		require.NotNil(t, createdPasskey)
		assert.Equal(t, passkeyUserID, createdPasskey.UserID)
		assert.NotEmpty(t, createdPasskey.Name, "a fallback name must be derived when none is supplied")
	})

	t.Run("invalid attestation bumps the failure count", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		attempt, _ := registrationChallengeAttempt(t, "user_minted01", true, time.Now())
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)
		stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), "proj", "att-1", gomock.Any()).Return(nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-reg-1",
			Proof: service.PasskeyRegistrationProof{
				AttestationResponse: []byte(`{"not":"valid-webauthn"}`),
			},
		})
		assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
	})

	t.Run("challenge older than the ceremony TTL is stale without a failure bump", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		attempt, options := registrationChallengeAttempt(t, "user_minted01", true,
			time.Now().Add(-domain.PasskeyRegistrationChallengeTTL-time.Minute))
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-reg-1",
			Proof: service.PasskeyRegistrationProof{
				AttestationResponse: attestRegistration(t, options),
			},
		})
		assert.ErrorIs(t, err, domain.ErrAuthAttemptStaleChallenge())
	})

	t.Run("a refused user aborts before any write and records no failed check", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		attempt, options := registrationChallengeAttempt(t, "user_minted01", true, time.Now())
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)

		// No Prepare, no transaction and no AuthAttemptChallengeFailed: the
		// attestation verified, so the refusal is not a failed passkey check.
		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-reg-1",
			Proof: service.PasskeyRegistrationProof{
				AttestationResponse: attestRegistration(t, options),
				CreateUser: func(context.Context, string) ([]service.UserAction, error) {
					return nil, domain.ErrFlowProofInvalid()
				},
			},
		})
		assert.ErrorIs(t, err, domain.ErrFlowProofInvalid())
	})

	t.Run("create-user prepare error aborts before any write", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		attempt, options := registrationChallengeAttempt(t, "user_minted01", true, time.Now())
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)

		createUser := mocks.NewMockUserAction(ctrl)
		createUser.EXPECT().Prepare(gomock.Any()).Return(domain.ErrUserInvalid())

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-reg-1",
			Proof: service.PasskeyRegistrationProof{
				AttestationResponse: attestRegistration(t, options),
				CreateUser:          createUserFactory(createUser),
			},
		})
		assert.ErrorIs(t, err, domain.ErrUserInvalid())
	})

	t.Run("user_already_exists rolls back without a failure bump", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		attempt, options := registrationChallengeAttempt(t, "user_minted01", true, time.Now())
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)

		createUser := mocks.NewMockUserAction(ctrl)
		createUser.EXPECT().Prepare(gomock.Any()).Return(nil)
		createUser.EXPECT().Apply(gomock.Any(), gomock.Any()).Return(domain.ErrUserAlreadyExists())

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-reg-1",
			Proof: service.PasskeyRegistrationProof{
				AttestationResponse: attestRegistration(t, options),
				CreateUser:          createUserFactory(createUser),
			},
		})
		assert.ErrorIs(t, err, domain.ErrUserAlreadyExists())
	})
}

// createUserFactory is a provisional registration's factory that builds the
// given actions and refuses nothing.
func createUserFactory(actions ...service.UserAction) func(context.Context, string) ([]service.UserAction, error) {
	return func(context.Context, string) ([]service.UserAction, error) { return actions, nil }
}
