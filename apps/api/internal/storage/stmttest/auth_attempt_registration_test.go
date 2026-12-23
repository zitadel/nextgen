//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func createBareAttempt(t *testing.T, stmts service.AllStatements, projectID string) *domain.AuthAttempt {
	t.Helper()
	attempt := &domain.AuthAttempt{ProjectID: projectID}
	require.NoError(t, stmts.CreateAuthAttempt(t.Context(), attempt))
	return attempt
}

// bindAttemptUser stores a verified user factor for userID on the attempt,
// which a factor of any other type is bound to.
func bindAttemptUser(t *testing.T, stmts service.AllStatements, projectID, attemptID, userID string) {
	t.Helper()
	_, err := stmts.SetAuthAttemptFactor(t.Context(), projectID, attemptID, &domain.AuthFactorUser{UserID: userID}, userID)
	require.NoError(t, err)
}

func newRegistrationChallengePayload(userID string) *domain.PasskeyRegistrationChallenge {
	return &domain.PasskeyRegistrationChallenge{
		Challenge:   "test-challenge",
		RPID:        "example.com",
		UserID:      userID,
		Username:    "alice@example.com",
		DisplayName: "Alice Example",
		ExcludeIDs:  [][]byte{[]byte("cred-1")},
		Expires:     time.Now().Add(5 * time.Minute).UTC(),
	}
}

func TestAuthAttemptStatements_PasskeyRegistrationRoundTrip(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("challenge_payload_survives_the_round_trip", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)

			challenge := &domain.AuthChallengePasskeyRegistration{
				PasskeyRegistrationChallenge: newRegistrationChallengePayload("user_prov01"),
				Provisional:                  true,
			}
			require.NoError(t, d.stmts.SetAuthAttemptChallenge(t.Context(), projectID, attempt.ID, challenge))
			require.NotEmpty(t, challenge.GetID())

			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			check, ok := got.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
			require.True(t, ok)
			decoded, ok := check.(*domain.AuthChallengePasskeyRegistration)
			require.True(t, ok)
			assert.Equal(t, challenge.GetID(), decoded.GetID())
			assert.True(t, decoded.Provisional)
			assert.Equal(t, "test-challenge", decoded.Challenge)
			assert.Equal(t, "user_prov01", decoded.UserID)
			assert.Equal(t, "alice@example.com", decoded.Username)
			assert.Equal(t, [][]byte{[]byte("cred-1")}, decoded.ExcludeIDs)
		})

		t.Run("succeeded_challenge_decodes_as_registration_factor", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)

			challenge := &domain.AuthChallengePasskeyRegistration{
				PasskeyRegistrationChallenge: newRegistrationChallengePayload("user_prov01"),
				Provisional:                  true,
			}
			require.NoError(t, d.stmts.SetAuthAttemptChallenge(t.Context(), projectID, attempt.ID, challenge))
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user_prov01")

			factor := &domain.AuthFactorPasskeyRegistration{
				UserID:         "user_prov01",
				CredentialID:   "cred-enc-1",
				UserVerified:   true,
				BackupEligible: true,
			}
			require.NoError(t, d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID, factor, challenge.GetID(), "user_prov01"))

			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			gotFactor, ok := got.FactorByType(domain.AuthCheckTypePasskeyRegistration)
			require.True(t, ok)
			decoded, ok := gotFactor.(*domain.AuthFactorPasskeyRegistration)
			require.True(t, ok)
			assert.Equal(t, "user_prov01", decoded.UserID)
			assert.Equal(t, "cred-enc-1", decoded.CredentialID)
			assert.True(t, decoded.UserVerified)
			assert.True(t, decoded.BackupEligible)
			assert.False(t, decoded.GetLastVerifiedAt().IsZero())
			_, stillChallenged := got.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
			assert.False(t, stillChallenged)
		})
	})
}

// TestSessionExchange_PasskeyClassPruning drives two exchanges into the same
// session — one carrying a passkey login factor, one a passkey enrollment —
// in both orders, and asserts the session ends up with exactly one
// passkey-class factor: the newer one, normalized to a passkey factor. This
// exercises the class-wide loser pruning in every dialect's ApplyExchange.
func TestSessionExchange_PasskeyClassPruning(t *testing.T) {
	newLoginFactor := func(credentialID string) domain.AuthCheck {
		return &domain.AuthFactorPasskey{UserID: "user-1", CredentialID: []byte(credentialID)}
	}
	newEnrollmentFactor := func(credentialID string) domain.AuthCheck {
		return &domain.AuthFactorPasskeyRegistration{
			UserID:       "user-1",
			CredentialID: domain.EncodePasskeyCredentialID([]byte(credentialID)),
		}
	}

	run := func(t *testing.T, stmts service.AllStatements, first, second domain.AuthCheck, wantCredentialID string) {
		t.Helper()
		projectID := ensureProject(t, stmts)

		firstToken, _ := handoffCompletedAttempt(t, stmts, projectID, func(a *domain.AuthAttempt) {
			a.RequiredChecks = nil
			a.Checks = []domain.AuthCheck{first}
		})
		sess, _, err := stmts.ExchangeSession(t.Context(), projectID, firstToken, nil, time.Hour, nil)
		require.NoError(t, err)

		// Distinct verification timestamps so newest-wins is unambiguous.
		time.Sleep(50 * time.Millisecond)

		secondToken, _ := handoffCompletedAttempt(t, stmts, projectID, func(a *domain.AuthAttempt) {
			a.RequiredChecks = nil
			a.SessionID = &sess.ID
			a.Checks = []domain.AuthCheck{second}
		})
		upgraded, _, err := stmts.ExchangeSession(t.Context(), projectID, secondToken, nil, time.Hour, nil)
		require.NoError(t, err)
		require.Equal(t, sess.ID, upgraded.ID)

		var passkeyFactors []*domain.AuthFactorPasskey
		for _, factor := range upgraded.Factors {
			require.NotEqual(t, domain.AuthCheckTypePasskeyRegistration, factor.Type(),
				"a session must never surface the enrollment type")
			if passkey, ok := factor.(*domain.AuthFactorPasskey); ok {
				passkeyFactors = append(passkeyFactors, passkey)
			}
		}
		require.Len(t, passkeyFactors, 1, "login and enrollment compete for one passkey slot")
		assert.Equal(t, []byte(wantCredentialID), passkeyFactors[0].CredentialID)
	}

	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("enrollment_after_login_wins_the_slot", func(t *testing.T) {
			run(t, d.stmts, newLoginFactor("cred-login"), newEnrollmentFactor("cred-enroll"), "cred-enroll")
		})
		t.Run("login_after_enrollment_wins_the_slot", func(t *testing.T) {
			run(t, d.stmts, newEnrollmentFactor("cred-enroll"), newLoginFactor("cred-login"), "cred-login")
		})
	})
}

// TestAuthAttemptStatements_InternalFlagRoundTrip pins the internal marker
// that gates handoff/read for server-orchestrated ceremonies (ADR 056).
func TestAuthAttemptStatements_InternalFlagRoundTrip(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)

		internal := &domain.AuthAttempt{ProjectID: projectID, Internal: true}
		require.NoError(t, d.stmts.CreateAuthAttempt(t.Context(), internal))
		got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, internal.ID)
		require.NoError(t, err)
		assert.True(t, got.Internal)

		regular := createBareAttempt(t, d.stmts, projectID)
		got, err = d.stmts.GetAuthAttemptByID(t.Context(), projectID, regular.ID)
		require.NoError(t, err)
		assert.False(t, got.Internal)
	})
}

func TestAuthAttemptStatements_SetAuthAttemptFactor(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("inserts_a_fresh_verified_factor", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)

			factor := &domain.AuthFactorUser{UserID: "user-1"}
			checkID, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, factor, "user-1")
			require.NoError(t, err)
			assert.NotEmpty(t, checkID)
			assert.False(t, factor.GetLastVerifiedAt().IsZero())

			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			gotFactor, ok := got.FactorByType(domain.AuthCheckTypeUser)
			require.True(t, ok)
			assert.Equal(t, "user-1", gotFactor.(*domain.AuthFactorUser).UserID)
		})

		t.Run("upsert_overwrites_and_clears_challenge_state", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)

			challenge := &domain.AuthChallengeUser{}
			require.NoError(t, d.stmts.SetAuthAttemptChallenge(t.Context(), projectID, attempt.ID, challenge))
			require.NoError(t, d.stmts.AuthAttemptChallengeFailed(t.Context(), projectID, attempt.ID, challenge))

			factor := &domain.AuthFactorUser{UserID: "user-2"}
			checkID, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, factor, "user-2")
			require.NoError(t, err)
			assert.NotEmpty(t, checkID)

			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			gotFactor, ok := got.FactorByType(domain.AuthCheckTypeUser)
			require.True(t, ok)
			assert.Equal(t, "user-2", gotFactor.(*domain.AuthFactorUser).UserID)
			// The pending challenge and its failure bookkeeping are gone.
			_, stillChallenged := got.ChallengeByType(domain.AuthCheckTypeUser)
			assert.False(t, stillChallenged)
		})
	})
}

func TestAuthAttemptStatements_AddAuthAttemptFactorRefusesSecond(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		boundUser := func(t *testing.T, projectID, attemptID string) string {
			t.Helper()
			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attemptID)
			require.NoError(t, err)
			factor, ok := domain.CheckAs[*domain.AuthFactorUser](got, domain.AuthCheckTypeUser)
			require.True(t, ok)
			return factor.UserID
		}

		t.Run("refuses_a_second_factor", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)

			checkID, err := d.stmts.AddAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-1"})
			require.NoError(t, err)
			assert.NotEmpty(t, checkID)

			_, err = d.stmts.AddAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-2"})
			var unique *database.UniqueError
			require.ErrorAs(t, err, &unique)
			assert.Equal(t, "user-1", boundUser(t, projectID, attempt.ID))
		})

		t.Run("fills_a_pending_challenge", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			challenge := &domain.AuthChallengeUser{}
			require.NoError(t, d.stmts.SetAuthAttemptChallenge(t.Context(), projectID, attempt.ID, challenge))
			require.NoError(t, d.stmts.AuthAttemptChallengeFailed(t.Context(), projectID, attempt.ID, challenge))

			_, err := d.stmts.AddAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-1"})
			require.NoError(t, err)

			assert.Equal(t, "user-1", boundUser(t, projectID, attempt.ID))
			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			_, stillChallenged := got.ChallengeByType(domain.AuthCheckTypeUser)
			assert.False(t, stillChallenged)
		})

		// A verified factor without a payload (password) is still verified.
		t.Run("refuses_a_payload_less_verified_factor", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")
			stored := &domain.AuthFactorPassword{}
			_, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, stored, "user-1")
			require.NoError(t, err)

			_, err = d.stmts.AddAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorPassword{})
			var unique *database.UniqueError
			require.ErrorAs(t, err, &unique)

			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			factor, ok := domain.CheckAs[*domain.AuthFactorPassword](got, domain.AuthCheckTypePassword)
			require.True(t, ok)
			assert.True(t, factor.GetLastVerifiedAt().Equal(stored.GetLastVerifiedAt()), "the stored factor is untouched")
		})

		t.Run("invalidates_an_earlier_challenge", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			challenge := &domain.AuthChallengeUser{}
			require.NoError(t, d.stmts.SetAuthAttemptChallenge(t.Context(), projectID, attempt.ID, challenge))

			_, err := d.stmts.AddAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-1"})
			require.NoError(t, err)

			// The identifier submission that issued the challenge finishes after
			// the bind: it must not rebind the attempt to its own user.
			err = d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorUser{UserID: "user-2"}, challenge.GetID(), "user-2")
			require.ErrorIs(t, err, domain.ErrAuthAttemptStaleChallenge())
			assert.Equal(t, "user-1", boundUser(t, projectID, attempt.ID))
		})
	})
}
