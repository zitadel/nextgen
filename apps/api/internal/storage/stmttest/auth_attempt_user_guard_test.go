//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// attemptUserGuard is the refusal the attempt's user guard answers with.
var attemptUserGuard = &database.GuardError{Guard: database.GuardAuthAttemptUser}

// attemptWithPassword returns an attempt whose user is userID and whose
// password factor is verified, as after a sign-in.
func attemptWithPassword(t *testing.T, stmts service.AllStatements, projectID, userID string) *domain.AuthAttempt {
	t.Helper()
	attempt := createBareAttempt(t, stmts, projectID)
	bindAttemptUser(t, stmts, projectID, attempt.ID, userID)
	_, err := stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorPassword{}, userID)
	require.NoError(t, err)
	return attempt
}

func issueChallenge(t *testing.T, stmts service.AllStatements, projectID, attemptID string, challenge domain.AuthChallenge) string {
	t.Helper()
	require.NoError(t, stmts.SetAuthAttemptChallenge(t.Context(), projectID, attemptID, challenge))
	return challenge.GetID()
}

func storedAttempt(t *testing.T, stmts service.AllStatements, projectID, attemptID string) *domain.AuthAttempt {
	t.Helper()
	got, err := stmts.GetAuthAttemptByID(t.Context(), projectID, attemptID)
	require.NoError(t, err)
	return got
}

// The attempt's user cannot change once another factor is verified on it,
// and a factor binds only to the attempt's verified user. The service checks
// both on the attempt it read; the write checks them again on what is
// stored, so a request working from a stale read cannot get past them.
func TestAuthAttemptStatements_UserGuard(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("user_challenge_refuses_another_user_once_a_credential_is_verified", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := attemptWithPassword(t, d.stmts, projectID, "user-1")
			challengeID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengeUser{})

			err := d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorUser{UserID: "user-2"}, challengeID, "user-2")
			require.ErrorIs(t, err, attemptUserGuard)

			got := storedAttempt(t, d.stmts, projectID, attempt.ID)
			assert.Equal(t, "user-1", got.ResolvedUserID())
			_, pending := got.ChallengeByType(domain.AuthCheckTypeUser)
			assert.True(t, pending, "the refused write changes nothing")
		})

		t.Run("user_challenge_allows_the_same_user", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := attemptWithPassword(t, d.stmts, projectID, "user-1")
			challengeID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengeUser{})

			require.NoError(t, d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorUser{UserID: "user-1"}, challengeID, "user-1"))
			assert.Equal(t, "user-1", storedAttempt(t, d.stmts, projectID, attempt.ID).ResolvedUserID())
		})

		t.Run("user_challenge_allows_another_user_while_nothing_else_is_verified", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")
			challengeID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengeUser{})

			require.NoError(t, d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorUser{UserID: "user-2"}, challengeID, "user-2"))
			assert.Equal(t, "user-2", storedAttempt(t, d.stmts, projectID, attempt.ID).ResolvedUserID())
		})

		t.Run("user_challenge_still_reports_a_stale_challenge", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengeUser{})

			err := d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorUser{UserID: "user-1"}, "ch_not_issued", "user-1")
			require.ErrorIs(t, err, domain.ErrAuthAttemptStaleChallenge())
		})

		t.Run("credential_challenge_refuses_another_user", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")
			challengeID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengePassword{})

			err := d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorPassword{}, challengeID, "user-2")
			require.ErrorIs(t, err, attemptUserGuard)

			got := storedAttempt(t, d.stmts, projectID, attempt.ID)
			_, verified := got.FactorByType(domain.AuthCheckTypePassword)
			assert.False(t, verified)
			_, pending := got.ChallengeByType(domain.AuthCheckTypePassword)
			assert.True(t, pending, "the refused write changes nothing")
		})

		t.Run("credential_challenge_refuses_an_attempt_without_a_user", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			challengeID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengePassword{})

			err := d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorPassword{}, challengeID, "user-1")
			require.ErrorIs(t, err, attemptUserGuard)
		})

		t.Run("credential_challenge_binds_to_the_attempt_user", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")
			challengeID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengePassword{})

			factor := &domain.AuthFactorPassword{}
			require.NoError(t, d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID, factor, challengeID, "user-1"))
			assert.False(t, factor.GetLastVerifiedAt().IsZero())
			_, verified := storedAttempt(t, d.stmts, projectID, attempt.ID).FactorByType(domain.AuthCheckTypePassword)
			assert.True(t, verified)
		})

		t.Run("credential_challenge_still_reports_a_stale_challenge", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")
			issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengePassword{})

			err := d.stmts.AuthAttemptChallengeSucceeded(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorPassword{}, "ch_not_issued", "user-1")
			require.ErrorIs(t, err, domain.ErrAuthAttemptStaleChallenge())
		})

		t.Run("direct_user_factor_refuses_another_user_once_a_credential_is_verified", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := attemptWithPassword(t, d.stmts, projectID, "user-1")

			_, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-2"}, "user-2")
			require.ErrorIs(t, err, attemptUserGuard)
			assert.Equal(t, "user-1", storedAttempt(t, d.stmts, projectID, attempt.ID).ResolvedUserID())
		})

		t.Run("direct_user_factor_allows_the_same_user_once_a_credential_is_verified", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := attemptWithPassword(t, d.stmts, projectID, "user-1")

			_, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-1"}, "user-1")
			require.NoError(t, err)
		})

		t.Run("direct_user_factor_replaces_an_identified_user", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")

			_, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-2"}, "user-2")
			require.NoError(t, err)
			assert.Equal(t, "user-2", storedAttempt(t, d.stmts, projectID, attempt.ID).ResolvedUserID())
		})

		t.Run("direct_credential_refuses_another_user", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")

			_, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID,
				&domain.AuthFactorSSO{ConnectionID: "idp_1", LinkID: "connlink_1", AttemptID: attempt.ID}, "user-2")
			require.ErrorIs(t, err, attemptUserGuard)
			_, verified := storedAttempt(t, d.stmts, projectID, attempt.ID).FactorByType(domain.AuthCheckTypeSSO)
			assert.False(t, verified)
		})

		t.Run("direct_credential_refuses_an_attempt_without_a_user", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)

			_, err := d.stmts.SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorPassword{}, "user-1")
			require.ErrorIs(t, err, attemptUserGuard)
		})
	})
}

// The guard holds against a write that commits while the guarded write waits
// for it, not only against one that committed before it read: Postgres reads
// a subquery from the statement's snapshot, which misses the waited-for
// write. SQLite runs one transaction at a time, so nothing interleaves there.
func TestAuthAttemptStatements_UserGuardUnderContention(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		if d.name == "sqlite" {
			t.Skip("sqlite runs one transaction at a time; interleaving not constructible")
		}

		// hold runs write in a transaction and keeps it open until the
		// returned release is called; the returned channel reports how it
		// ended.
		hold := func(t *testing.T, write func(ctx context.Context, stmts service.AllStatements) error) (func(), <-chan error) {
			t.Helper()
			var once sync.Once
			written, commit := make(chan struct{}), make(chan struct{})
			release := sync.OnceFunc(func() { close(commit) })
			t.Cleanup(release)
			done := make(chan error, 1)
			go func() {
				// No require in here: it would leave the transaction open.
				done <- d.pool.Transaction(context.Background(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
					if err := write(ctx, tx.Statements()); err != nil {
						return err
					}
					once.Do(func() { close(written) })
					<-commit
					return nil
				})
			}()
			select {
			case <-written:
			case err := <-done:
				t.Fatalf("the held write ended before it wrote: %v", err)
			}
			return release, done
		}

		t.Run("a_user_change_waiting_on_a_credential_is_refused", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")
			passwordID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengePassword{})
			userID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengeUser{})

			release, credentialErr := hold(t, func(ctx context.Context, stmts service.AllStatements) error {
				return stmts.AuthAttemptChallengeSucceeded(ctx, projectID, attempt.ID, &domain.AuthFactorPassword{}, passwordID, "user-1")
			})
			changeErr := make(chan error, 1)
			go func() {
				changeErr <- d.stmts.AuthAttemptChallengeSucceeded(context.Background(), projectID, attempt.ID,
					&domain.AuthFactorUser{UserID: "user-2"}, userID, "user-2")
			}()
			// Long enough for the change to start and wait on the user row.
			time.Sleep(300 * time.Millisecond)
			release()
			require.NoError(t, <-credentialErr)
			require.Error(t, <-changeErr)

			got := storedAttempt(t, d.stmts, projectID, attempt.ID)
			assert.Equal(t, "user-1", got.ResolvedUserID())
			_, verified := got.FactorByType(domain.AuthCheckTypePassword)
			assert.True(t, verified)
		})

		t.Run("a_direct_user_change_waiting_on_a_credential_is_refused", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")

			release, credentialErr := hold(t, func(ctx context.Context, stmts service.AllStatements) error {
				_, err := stmts.SetAuthAttemptFactor(ctx, projectID, attempt.ID, &domain.AuthFactorPassword{}, "user-1")
				return err
			})
			changeErr := make(chan error, 1)
			go func() {
				_, err := d.stmts.SetAuthAttemptFactor(context.Background(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-2"}, "user-2")
				changeErr <- err
			}()
			time.Sleep(300 * time.Millisecond)
			release()
			require.NoError(t, <-credentialErr)
			require.ErrorIs(t, <-changeErr, attemptUserGuard)
			assert.Equal(t, "user-1", storedAttempt(t, d.stmts, projectID, attempt.ID).ResolvedUserID())
		})

		t.Run("a_credential_waiting_on_a_user_change_is_refused", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			attempt := createBareAttempt(t, d.stmts, projectID)
			bindAttemptUser(t, d.stmts, projectID, attempt.ID, "user-1")
			passwordID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengePassword{})
			userID := issueChallenge(t, d.stmts, projectID, attempt.ID, &domain.AuthChallengeUser{})

			release, changeErr := hold(t, func(ctx context.Context, stmts service.AllStatements) error {
				return stmts.AuthAttemptChallengeSucceeded(ctx, projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user-2"}, userID, "user-2")
			})
			credentialErr := make(chan error, 1)
			go func() {
				credentialErr <- d.stmts.AuthAttemptChallengeSucceeded(context.Background(), projectID, attempt.ID,
					&domain.AuthFactorPassword{}, passwordID, "user-1")
			}()
			time.Sleep(300 * time.Millisecond)
			release()
			require.NoError(t, <-changeErr)
			require.ErrorIs(t, <-credentialErr, attemptUserGuard)

			got := storedAttempt(t, d.stmts, projectID, attempt.ID)
			assert.Equal(t, "user-2", got.ResolvedUserID())
			_, verified := got.FactorByType(domain.AuthCheckTypePassword)
			assert.False(t, verified, "the password verified for user-1 is not bound to user-2")
		})
	})
}
