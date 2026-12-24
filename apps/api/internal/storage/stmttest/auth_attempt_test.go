//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestAuthAttemptStatements_Handoff(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("sets handed_off_at on success", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			_, attempt := handoffCompletedAttempt(t, d.stmts, projectID, nil)
			require.NotNil(t, attempt.HandedOffAt)
			assert.False(t, attempt.HandedOffAt.IsZero())
		})

		t.Run("missing attempt returns NoRowFoundError", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			err := d.stmts.HandoffAuthAttempt(t.Context(), newMissingHandoffAttempt(projectID))
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}

// Two requests that both saw the attempt not handed off must not both mint a
// token: the later write would replace the token the earlier one returned.
func TestAuthAttemptStatements_HandoffRefusesSecond(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		_, attempt := handoffCompletedAttempt(t, d.stmts, projectID, nil)
		first := attempt.HandoffToken.TokenHash

		second := sha256.Sum256([]byte("handoff_second"))
		again := &domain.AuthAttempt{ProjectID: projectID, ID: attempt.ID, HandoffToken: &domain.HandoffToken{TokenHash: second[:]}}
		require.ErrorIs(t, d.stmts.HandoffAuthAttempt(t.Context(), again), domain.ErrAuthAttemptAlreadyHandedOff())

		got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
		require.NoError(t, err)
		require.NotNil(t, got.HandoffToken)
		assert.Equal(t, first, got.HandoffToken.TokenHash, "the first token stays")
	})
}

func TestAuthAttemptStatements_DeleteUserAuthAttempts(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		otherProjectID := ensureProject(t, d.stmts)
		userID := "user_" + uniqueSuffix(t)

		verified := attemptWithPassword(t, d.stmts, projectID, userID)
		_, handedOff := handoffCompletedAttempt(t, d.stmts, projectID, func(a *domain.AuthAttempt) {
			a.RequiredChecks = []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword}
			a.Checks = []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}, domain.SetAuthFactorPassword(time.Now().UTC())}
		})
		someoneElses := attemptWithPassword(t, d.stmts, projectID, userID+"_other")
		elsewhere := attemptWithPassword(t, d.stmts, otherProjectID, userID)
		unbound := createBareAttempt(t, d.stmts, projectID)

		require.NoError(t, d.stmts.DeleteUserAuthAttempts(t.Context(), projectID, userID))

		for _, id := range []string{verified.ID, handedOff.ID} {
			_, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, id)
			assert.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
		}
		_, err := d.stmts.GetAuthAttemptByHandoffToken(t.Context(), projectID, handedOff.HandoffToken.TokenHash)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
		for _, kept := range []*domain.AuthAttempt{someoneElses, unbound} {
			_, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, kept.ID)
			assert.NoError(t, err)
		}
		_, err = d.stmts.GetAuthAttemptByID(t.Context(), otherProjectID, elsewhere.ID)
		assert.NoError(t, err)

		require.NoError(t, d.stmts.DeleteUserAuthAttempts(t.Context(), projectID, userID))
	})
}

func TestAuthAttemptStatements_DeleteAuthAttemptsCreatedBefore(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		// What other tests left goes first, so the numbers below are this one's.
		_, err := d.stmts.DeleteAuthAttemptsCreatedBefore(t.Context(), time.Now().Add(time.Hour), 1<<20)
		require.NoError(t, err)

		projectID := ensureProject(t, d.stmts)
		_, oldest := handoffCompletedAttempt(t, d.stmts, projectID, nil)
		time.Sleep(5 * time.Millisecond)
		older := attemptWithPassword(t, d.stmts, ensureProject(t, d.stmts), "user_"+uniqueSuffix(t))
		time.Sleep(5 * time.Millisecond)
		newest := createBareAttempt(t, d.stmts, projectID)

		for _, step := range []struct {
			before        time.Time
			limit         uint32
			deleted, left int
		}{
			{before: oldest.CreatedAt, limit: 10, deleted: 0, left: 3},
			{before: newest.CreatedAt, limit: 1, deleted: 1, left: 2},
			{before: newest.CreatedAt, limit: 10, deleted: 1, left: 1},
		} {
			deleted, err := d.stmts.DeleteAuthAttemptsCreatedBefore(t.Context(), step.before, step.limit)
			require.NoError(t, err)
			assert.EqualValues(t, step.deleted, deleted)
			for i, attempt := range []*domain.AuthAttempt{newest, older, oldest} {
				_, err := d.stmts.GetAuthAttemptByID(t.Context(), attempt.ProjectID, attempt.ID)
				if i < step.left {
					assert.NoError(t, err)
				} else {
					assert.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
				}
			}
		}
	})
}

func TestAuthAttemptStatements_Get(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("by_id_returns_handed_off_attempt", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			_, attempt := handoffCompletedAttempt(t, d.stmts, projectID, nil)

			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			assert.Equal(t, attempt.ID, got.ID)
			assert.Equal(t, projectID, got.ProjectID)
			require.NotNil(t, got.HandoffToken)
			assert.Equal(t, attempt.HandoffToken.TokenHash, got.HandoffToken.TokenHash)
			require.NotNil(t, got.HandedOffAt)
			assert.False(t, got.HandedOffAt.IsZero())
		})

		t.Run("by_handoff_token_returns_same_attempt", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			plain, attempt := handoffCompletedAttempt(t, d.stmts, projectID, nil)
			sum := sha256.Sum256([]byte(plain))

			got, err := d.stmts.GetAuthAttemptByHandoffToken(t.Context(), projectID, sum[:])
			require.NoError(t, err)
			assert.Equal(t, attempt.ID, got.ID)
			require.NotNil(t, got.HandoffToken)
			assert.Equal(t, attempt.HandoffToken.TokenHash, got.HandoffToken.TokenHash)
		})

		t.Run("missing_id_returns_not_found", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			_, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, "999999999")
			assert.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
		})

		t.Run("unknown_handoff_token_returns_not_found", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			sum := sha256.Sum256([]byte("unknown-handoff-" + uniqueSuffix(t)))
			_, err := d.stmts.GetAuthAttemptByHandoffToken(t.Context(), projectID, sum[:])
			assert.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
		})
	})
}

func TestAuthAttemptStatements_SetSSOFactorRoundTrip(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		attempt := createBareAttempt(t, d.stmts, projectID)
		bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user_1")

		_, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID,
			&domain.AuthFactorSSO{ConnectionID: "idp_1", LinkID: "connlink_1", AttemptID: attempt.ID, AuthTime: time.Unix(1767225600, 0), UserCreated: true}, "user_1")
		require.NoError(t, err)

		got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
		require.NoError(t, err)
		factor, ok := domain.CheckAs[*domain.AuthFactorSSO](got, domain.AuthCheckTypeSSO)
		require.True(t, ok)
		assert.Equal(t, "idp_1", factor.ConnectionID)
		assert.Equal(t, "connlink_1", factor.LinkID)
		assert.Equal(t, attempt.ID, factor.AttemptID)
		assert.True(t, factor.AuthTime.Equal(time.Unix(1767225600, 0)))
		assert.True(t, factor.UserCreated)
		assert.False(t, factor.GetLastVerifiedAt().IsZero())
	})
}

func TestAuthAttemptStatements_RuntimeSealRoundTrip(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		attempt := &domain.AuthAttempt{
			ProjectID:    projectID,
			DeploymentID: "dep_seal1",
			ReleaseID:    "rel_seal1",
		}
		require.NoError(t, d.stmts.CreateAuthAttempt(t.Context(), attempt))

		got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
		require.NoError(t, err)
		assert.Equal(t, "dep_seal1", got.DeploymentID)
		assert.Equal(t, "rel_seal1", got.ReleaseID)
	})
}

// An attempt keeps the chain it belongs to, which the handoff exchange joins
// before it writes its events; one stored without it keeps none.
func TestAuthAttemptStatements_CorrelationIDRoundTrip(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		chained := &domain.AuthAttempt{ProjectID: projectID, CorrelationID: "chain_roundtrip1"}
		require.NoError(t, d.stmts.CreateAuthAttempt(t.Context(), chained))
		alone := &domain.AuthAttempt{ProjectID: projectID}
		require.NoError(t, d.stmts.CreateAuthAttempt(t.Context(), alone))

		got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, chained.ID)
		require.NoError(t, err)
		assert.Equal(t, "chain_roundtrip1", got.CorrelationID, "the chain the exchange and the callback join")

		got, err = d.stmts.GetAuthAttemptByID(t.Context(), projectID, alone.ID)
		require.NoError(t, err)
		assert.Empty(t, got.CorrelationID, "an attempt stored without a chain reads back none")
	})
}

// Only an attempt the sign-in calls started keeps something for them, and an
// empty one still tells it apart from an attempt they do not continue.
func TestAuthAttemptStatements_SignInRoundTrip(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		for _, signIn := range []*domain.AttemptSignIn{
			nil,
			{},
			{Can: []domain.SignInActionType{domain.SignInActionPassword, domain.SignInActionRedirect}, Schema: "customer"},
		} {
			attempt := &domain.AuthAttempt{ProjectID: projectID, SignIn: signIn}
			require.NoError(t, d.stmts.CreateAuthAttempt(t.Context(), attempt))
			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			assert.Equal(t, signIn, got.SignIn)

			changed := &domain.AttemptSignIn{AuthRequestID: "authreq_1", ShownClient: "digest", MaxAge: new(time.Minute)}
			err = d.stmts.SetAuthAttemptSignIn(t.Context(), projectID, attempt.ID, changed)
			if signIn == nil {
				require.ErrorIs(t, err, domain.ErrAuthAttemptNotFound(), "an attempt of another surface is no sign-in")
				continue
			}
			require.NoError(t, err)
			got, err = d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			assert.Equal(t, changed, got.SignIn)
		}
	})
}

// TestAuthAttemptStatements_InheritedFactorKeepsItsTime pins what "a recent
// sign-in" rests on (ADR 095 §5): a factor that comes to an attempt already
// verified, as a step-up attempt inherits its session's, keeps the time it
// was verified at, through the attempt and through the exchange. Stamping it
// as verified now would let whoever holds a session renew its sign-in time
// without proving anything.
func TestAuthAttemptStatements_InheritedFactorKeepsItsTime(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		// Whole microseconds, the least any dialect keeps.
		signedInAt := time.Now().UTC().Add(-20 * time.Minute).Truncate(time.Microsecond)

		t.Run("on the attempt", func(t *testing.T) {
			inherited := domain.SetAuthFactorPassword(signedInAt)
			attempt := &domain.AuthAttempt{ProjectID: projectID, Checks: []domain.AuthCheck{inherited}}
			require.NoError(t, d.stmts.CreateAuthAttempt(t.Context(), attempt))
			t.Cleanup(func() { _ = d.stmts.DeleteAuthAttemptByID(context.Background(), projectID, attempt.ID) })
			assert.True(t, inherited.GetLastVerifiedAt().Equal(signedInAt), "the factor handed in keeps its time: %s", inherited.GetLastVerifiedAt())

			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			factor, ok := domain.CheckAs[*domain.AuthFactorPassword](got, domain.AuthCheckTypePassword)
			require.True(t, ok)
			assert.True(t, factor.GetLastVerifiedAt().Equal(signedInAt), "stored %s, want %s", factor.GetLastVerifiedAt(), signedInAt)
		})

		t.Run("a factor with no time is verified now", func(t *testing.T) {
			attempt := &domain.AuthAttempt{ProjectID: projectID, Checks: []domain.AuthCheck{&domain.AuthFactorPassword{}}}
			require.NoError(t, d.stmts.CreateAuthAttempt(t.Context(), attempt))
			t.Cleanup(func() { _ = d.stmts.DeleteAuthAttemptByID(context.Background(), projectID, attempt.ID) })

			got, err := d.stmts.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
			require.NoError(t, err)
			factor, ok := domain.CheckAs[*domain.AuthFactorPassword](got, domain.AuthCheckTypePassword)
			require.True(t, ok)
			assert.WithinDuration(t, time.Now(), factor.GetLastVerifiedAt(), time.Minute)
		})

		t.Run("through a step-up exchange that proves nothing", func(t *testing.T) {
			// A session whose person signed in 20 minutes ago.
			plain, _ := handoffCompletedAttempt(t, d.stmts, projectID, func(a *domain.AuthAttempt) {
				a.Checks = []domain.AuthCheck{domain.SetAuthFactorPassword(signedInAt)}
			})
			session, _, err := d.stmts.ExchangeSession(t.Context(), projectID, plain, nil, time.Hour)
			require.NoError(t, err)
			t.Cleanup(func() { _ = d.stmts.DeleteSessionByID(context.Background(), projectID, session.ID) })
			require.True(t, session.AuthenticatedAt().Equal(signedInAt), "the session's sign-in time: %s", session.AuthenticatedAt())

			// A step-up attempt inherits the session's factors and is complete
			// with them, so it exchanges without a new proof.
			stepUp, _ := handoffCompletedAttempt(t, d.stmts, projectID, func(a *domain.AuthAttempt) {
				a.SessionID = &session.ID
				a.Checks = make([]domain.AuthCheck, len(session.Factors))
				for i, factor := range session.Factors {
					a.Checks[i] = factor
				}
			})
			renewed, _, err := d.stmts.ExchangeSession(t.Context(), projectID, stepUp, nil, time.Hour)
			require.NoError(t, err)
			require.Equal(t, session.ID, renewed.ID)
			assert.NotEqual(t, session.TokenID, renewed.TokenID, "the exchange did renew the session's token")
			assert.True(t, renewed.AuthenticatedAt().Equal(signedInAt), "the sign-in time did not move: %s", renewed.AuthenticatedAt())
		})

		t.Run("a step-up that verifies a credential again moves it", func(t *testing.T) {
			plain, _ := handoffCompletedAttempt(t, d.stmts, projectID, func(a *domain.AuthAttempt) {
				a.Checks = []domain.AuthCheck{domain.SetAuthFactorPassword(signedInAt)}
			})
			session, _, err := d.stmts.ExchangeSession(t.Context(), projectID, plain, nil, time.Hour)
			require.NoError(t, err)
			t.Cleanup(func() { _ = d.stmts.DeleteSessionByID(context.Background(), projectID, session.ID) })

			stepUp, _ := handoffCompletedAttempt(t, d.stmts, projectID, func(a *domain.AuthAttempt) {
				a.SessionID = &session.ID
				a.Checks = []domain.AuthCheck{&domain.AuthFactorPassword{}}
			})
			renewed, _, err := d.stmts.ExchangeSession(t.Context(), projectID, stepUp, nil, time.Hour)
			require.NoError(t, err)
			assert.WithinDuration(t, time.Now(), renewed.AuthenticatedAt(), time.Minute)
		})
	})
}
