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
)

// exchangeTestSession creates a user and an anonymous building session for it
// to sign in to. It returns the project, the user and the session's id.
func exchangeTestSession(t *testing.T, stmts service.AllStatements, name string) (projectID, userID, sessionID string) {
	t.Helper()
	projectID, schemaURL := ensureUserTestProject(t, stmts)
	user := newTestUser(t, projectID, schemaURL, name+"-"+uniqueSuffix(t), name+"@example.com", "Exchange User")
	require.NoError(t, stmts.CreateUser(t.Context(), user))

	session, err := domain.NewSession(projectID, nil)
	require.NoError(t, err)
	require.NoError(t, stmts.InsertSession(t.Context(), session))
	sessionID = session.ID
	t.Cleanup(func() {
		_ = stmts.DeleteSessionByID(context.Background(), projectID, sessionID)
	})
	return projectID, user.ID, sessionID
}

// handoffForSession hands off a completed user and password sign-in that
// upgrades sessionID.
func handoffForSession(t *testing.T, stmts service.AllStatements, projectID, userID, sessionID string) string {
	t.Helper()
	plain, _ := handoffCompletedAttempt(t, stmts, projectID, func(a *domain.AuthAttempt) {
		a.SessionID = &sessionID
		a.RequiredChecks = []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword}
		a.Checks = []domain.AuthCheck{
			&domain.AuthFactorUser{UserID: userID},
			&domain.AuthFactorPassword{},
		}
	})
	return plain
}

type exchangeResult struct {
	session *domain.Session
	err     error
}

// exchangeAtOnce starts one ExchangeSession per handoff at the same moment
// and waits for all of them.
func exchangeAtOnce(stmts service.AllStatements, projectID string, handoffs []string) []exchangeResult {
	results := make([]exchangeResult, len(handoffs))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, plain := range handoffs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			session, _, err := stmts.ExchangeSession(context.Background(), projectID, plain, nil, time.Hour)
			results[i] = exchangeResult{session: session, err: err}
		}()
	}
	close(start)
	wg.Wait()
	return results
}

// assertOneSetOfFactors asserts the session holds each factor type at most
// once: no exchange added its checks next to another's unpruned.
func assertOneSetOfFactors(t *testing.T, session *domain.Session) {
	t.Helper()
	seen := map[domain.AuthCheckType]int{}
	for _, factor := range session.Factors {
		seen[factor.Type()]++
	}
	for typ, n := range seen {
		assert.Equal(t, 1, n, "factor %s on the session", typ)
	}
}

// A handoff is single-use: of several exchanges of it at once exactly one
// wins, and exchanging it again afterwards is refused and changes nothing.
func TestSessionStatements_Exchange_handoffIsSingleUse(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, userID, sessionID := exchangeTestSession(t, d.stmts, "exchange-reuse")
		plain := handoffForSession(t, d.stmts, projectID, userID, sessionID)

		results := exchangeAtOnce(d.stmts, projectID, []string{plain, plain, plain, plain})
		var winner *domain.Session
		for i, r := range results {
			if r.err != nil {
				continue
			}
			require.Nil(t, winner, "exchange %d won as well", i)
			winner = r.session
		}
		require.NotNil(t, winner, "one exchange wins: %v", results)

		got, err := d.stmts.GetSessionByID(t.Context(), projectID, sessionID)
		require.NoError(t, err)
		assert.Equal(t, winner.TokenID, got.TokenID, "the session holds the winner's token")
		assert.Equal(t, domain.SessionStateActive, got.State())
		assertOneSetOfFactors(t, got)

		_, _, err = d.stmts.ExchangeSession(t.Context(), projectID, plain, nil, time.Hour)
		require.Error(t, err, "a consumed handoff is refused")

		after, err := d.stmts.GetSessionByID(t.Context(), projectID, sessionID)
		require.NoError(t, err)
		assert.Equal(t, got.TokenID, after.TokenID)
		assert.Len(t, after.Factors, len(got.Factors))
		_, err = d.stmts.GetTokenByID(t.Context(), projectID, got.TokenID)
		assert.NoError(t, err, "the refused exchange leaves the token live")
	})
}

// Two handoffs of one session exchanged at once: whichever exchanges win, the
// session ends with one live token and one set of factors.
func TestSessionStatements_Exchange_concurrentHandoffsOfOneSession(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, userID, sessionID := exchangeTestSession(t, d.stmts, "exchange-race")
		first := handoffForSession(t, d.stmts, projectID, userID, sessionID)
		second := handoffForSession(t, d.stmts, projectID, userID, sessionID)

		results := exchangeAtOnce(d.stmts, projectID, []string{first, second})
		won := 0
		var tokenIDs []string
		for _, r := range results {
			if r.err == nil {
				won++
				tokenIDs = append(tokenIDs, r.session.TokenID)
			}
		}
		require.Positive(t, won, "an exchange wins: %v", results)

		got, err := d.stmts.GetSessionByID(t.Context(), projectID, sessionID)
		require.NoError(t, err)
		assert.Contains(t, tokenIDs, got.TokenID, "the session holds a winner's token")
		assertOneSetOfFactors(t, got)
		for _, tokenID := range tokenIDs {
			if tokenID == got.TokenID {
				continue
			}
			_, err := d.stmts.GetTokenByID(t.Context(), projectID, tokenID)
			assert.Error(t, err, "a superseded token %s is revoked", tokenID)
		}
	})
}

// A sign-in announces the session its exchange creates: its id and the device it
// is on. A session that exists keeps both.
func TestSessionStatements_Exchange_announcedSession(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, userID, sessionID := exchangeTestSession(t, d.stmts, "exchange-announced")
		announced := &domain.AttemptSession{ID: "sess_" + uniqueSuffix(t), UserAgent: &domain.UserAgent{IP: "203.0.113.9", Info: map[string]any{"user_agent": "a phone"}}}
		handOff := func(sessionID *string) string {
			plain, _ := handoffCompletedAttempt(t, d.stmts, projectID, func(a *domain.AuthAttempt) {
				a.SessionID = sessionID
				a.RequiredChecks = []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword}
				a.Checks = []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}, &domain.AuthFactorPassword{}}
				a.SignIn = &domain.AttemptSignIn{Session: announced}
			})
			return plain
		}

		exchanged, _, err := d.stmts.ExchangeSession(t.Context(), projectID, handOff(nil), nil, time.Hour)
		require.NoError(t, err)
		t.Cleanup(func() { _ = d.stmts.DeleteSessionByID(context.Background(), projectID, announced.ID) })
		assert.Equal(t, announced.ID, exchanged.ID)
		got, err := d.stmts.GetSessionByID(t.Context(), projectID, announced.ID)
		require.NoError(t, err)
		assert.Equal(t, "203.0.113.9", got.UserAgent.IP)
		assert.Equal(t, "a phone", got.UserAgent.Info["user_agent"])

		exchanged, _, err = d.stmts.ExchangeSession(t.Context(), projectID, handOff(&sessionID), nil, time.Hour)
		require.NoError(t, err)
		assert.Equal(t, sessionID, exchanged.ID)
	})
}
