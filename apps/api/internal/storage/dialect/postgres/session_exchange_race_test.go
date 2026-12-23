//go:build postgres_integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	v2session "github.com/zitadel/nextgen/internal/storage/session"
)

// pausingExchangeStore stops an exchange right after it read the target
// session: it signals read and waits for release.
type pausingExchangeStore struct {
	sessionExchangeStore
	read, release chan struct{}
}

func (s pausingExchangeStore) GetSessionForExchange(ctx context.Context, projectID, sessionID string) (*domain.Session, []v2session.StoredCheck, error) {
	session, checks, err := s.sessionExchangeStore.GetSessionForExchange(ctx, projectID, sessionID)
	close(s.read)
	<-s.release
	return session, checks, err
}

// startPausedExchange runs an exchange of plain in its own transaction and
// pauses it after the session read. It returns once the read happened; send
// on (close) the returned release to let it finish and read its error from
// done.
func startPausedExchange(t *testing.T, projectID, plain string) (release chan struct{}, done <-chan error) {
	t.Helper()
	read := make(chan struct{})
	release = make(chan struct{})
	errs := make(chan error, 1)
	go func() {
		errs <- withTransaction(context.Background(), testPool.sessionStatements.client, func(ctx context.Context, tx queryExecutor) error {
			store := pausingExchangeStore{
				sessionExchangeStore: sessionExchangeStore{sessionStatements{client: tx}},
				read:                 read,
				release:              release,
			}
			_, err := v2session.RunExchange(ctx, store, projectID, plain, time.Hour, nil)
			return err
		})
	}()
	select {
	case <-read:
	case err := <-errs:
		t.Fatalf("exchange ended before reading the session: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("exchange did not read the session")
	}
	return release, errs
}

func countSessionRows(t *testing.T, query, projectID, sessionID string, args ...any) int64 {
	t.Helper()
	var n int64
	require.NoError(t, testPool.pool.QueryRow(t.Context(), query, append([]any{projectID, sessionID}, args...)...).Scan(&n))
	return n
}

const (
	countSessionPasswordChecks = `SELECT COUNT(*) FROM zitadel_nextgen.checks WHERE project_id = $1 AND session_id = $2 AND type = $3`
	countSessionChecks         = `SELECT COUNT(*) FROM zitadel_nextgen.checks WHERE project_id = $1 AND session_id = $2`
	countSessionTokens         = `SELECT COUNT(*) FROM zitadel_nextgen.tokens WHERE project_id = $1 AND session_id = $2`
)

// Two different handoffs upgrade one session. The one that read the session
// before the other committed must lose instead of adding its checks unpruned.
func TestSessionStatements_Exchange_concurrentHandoffsKeepOneSetOfChecks(t *testing.T) {
	projectID := uniqueSessionFixtureIDs(t)
	ensureSessionProject(t, projectID)

	anonymous, err := domain.NewSession(projectID, nil)
	require.NoError(t, err)
	require.NoError(t, testPool.CreateSession(t.Context(), anonymous))
	t.Cleanup(func() { _ = testPool.DeleteSessionByID(context.Background(), projectID, anonymous.ID) })

	onSession := func(a *domain.AuthAttempt) { a.SessionID = &anonymous.ID }
	first, _ := handoffCompletedAttemptForSession(t, projectID, onSession)
	second, _ := handoffCompletedAttemptForSession(t, projectID, onSession)
	require.NotEqual(t, first, second)

	release, done := startPausedExchange(t, projectID, second)
	winner, _, err := testPool.ExchangeSession(t.Context(), projectID, first, nil, time.Hour, nil)
	require.NoError(t, err)
	close(release)
	require.ErrorIs(t, <-done, domain.ErrSessionExchangeConflict())

	assert.Equal(t, int64(1), countSessionRows(t, countSessionPasswordChecks, projectID, anonymous.ID, int16(domain.AuthCheckTypePassword)), "one password check on the session")
	assert.Equal(t, int64(1), countSessionRows(t, countSessionChecks, projectID, anonymous.ID), "only the winner's checks on the session")
	assert.Equal(t, int64(1), countSessionRows(t, countSessionTokens, projectID, anonymous.ID), "only the winner's token")
	got, err := testPool.GetSessionByID(t.Context(), projectID, anonymous.ID)
	require.NoError(t, err)
	assert.Equal(t, winner.TokenID, got.TokenID)
}

// Two exchanges of one step-up handoff that proves nothing new promote no
// check, so only the attempt delete keeps the handoff single use.
func TestSessionStatements_Exchange_concurrentReuseOfOneHandoffMintsOneToken(t *testing.T) {
	projectID := uniqueSessionFixtureIDs(t)
	ensureSessionProject(t, projectID)

	signIn, _ := handoffCompletedAttemptForSession(t, projectID, func(a *domain.AuthAttempt) {
		a.Checks = []domain.AuthCheck{domain.SetAuthFactorPassword(time.Now().UTC().Add(-20 * time.Minute))}
	})
	session, _, err := testPool.ExchangeSession(t.Context(), projectID, signIn, nil, time.Hour, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = testPool.DeleteSessionByID(context.Background(), projectID, session.ID) })

	stepUp, attempt := handoffCompletedAttemptForSession(t, projectID, func(a *domain.AuthAttempt) {
		a.SessionID = &session.ID
		a.Checks = make([]domain.AuthCheck, len(session.Factors))
		for i, factor := range session.Factors {
			a.Checks[i] = factor
		}
	})

	release, done := startPausedExchange(t, projectID, stepUp)
	renewed, _, err := testPool.ExchangeSession(t.Context(), projectID, stepUp, nil, time.Hour, nil)
	require.NoError(t, err)
	close(release)
	require.ErrorIs(t, <-done, domain.ErrSessionExchangeConflict())

	assert.Equal(t, int64(1), countSessionRows(t, countSessionTokens, projectID, session.ID), "one handoff mints one token")
	got, err := testPool.GetSessionByID(t.Context(), projectID, session.ID)
	require.NoError(t, err)
	assert.Equal(t, renewed.TokenID, got.TokenID)
	_, err = testPool.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
	require.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
}

// FinalizeExchange itself refuses an attempt that is already consumed and a
// session whose token is not the one the exchange read, and mints nothing.
func TestSessionStatements_FinalizeExchange_guards(t *testing.T) {
	projectID := uniqueSessionFixtureIDs(t)
	ensureSessionProject(t, projectID)

	anonymous, err := domain.NewSession(projectID, nil)
	require.NoError(t, err)
	require.NoError(t, testPool.CreateSession(t.Context(), anonymous))
	t.Cleanup(func() { _ = testPool.DeleteSessionByID(context.Background(), projectID, anonymous.ID) })
	_, attempt := handoffCompletedAttemptForSession(t, projectID, func(a *domain.AuthAttempt) { a.SessionID = &anonymous.ID })

	finalize := func(attemptID, previousTokenID string) error {
		return withTransaction(t.Context(), testPool.sessionStatements.client, func(ctx context.Context, tx queryExecutor) error {
			_, err := sessionStatements{client: tx}.FinalizeExchange(ctx, v2session.FinalizeExchangeInput{
				ProjectID:       projectID,
				SessionID:       anonymous.ID,
				AttemptID:       attemptID,
				TTL:             time.Hour,
				PreviousTokenID: previousTokenID,
			})
			return err
		})
	}

	t.Run("consumed attempt", func(t *testing.T) {
		require.ErrorIs(t, finalize("missing-attempt", anonymous.TokenID), domain.ErrSessionExchangeConflict())
	})
	t.Run("token changed since the read", func(t *testing.T) {
		require.ErrorIs(t, finalize(attempt.ID, "tok_other"), domain.ErrSessionExchangeConflict())
		_, err := testPool.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
		require.NoError(t, err, "the attempt delete rolls back")
	})
	t.Run("no token read but one is set", func(t *testing.T) {
		require.ErrorIs(t, finalize(attempt.ID, ""), domain.ErrSessionExchangeConflict())
	})

	got, err := testPool.GetSessionByID(t.Context(), projectID, anonymous.ID)
	require.NoError(t, err)
	assert.Equal(t, anonymous.TokenID, got.TokenID)
	assert.Equal(t, int64(1), countSessionRows(t, countSessionTokens, projectID, anonymous.ID))
}
