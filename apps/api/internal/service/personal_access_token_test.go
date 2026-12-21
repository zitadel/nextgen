package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A personal access token is created only by a credential whose sign-in
// holds (ADR 095 §3, §5): its session is the person's own and signed in with
// their current password, and a Console session signed in within the window.
// Each refusal is decided in the transaction that would store the token,
// before anything is stored, and a store that could not be read is never a
// refusal.
func TestPersonalAccessTokenCreate_NeedsASignInThatHolds(t *testing.T) {
	t.Parallel()
	const platform, owner, sessionID = "proj_platform", "usr_owner", "sess_1"
	errStored := errors.New("reached the token's own statements")
	signedIn := func(userID string, ago time.Duration) *domain.Session {
		session := &domain.Session{ProjectID: platform, ID: sessionID, Factors: []domain.AuthFactor{
			domain.SetAuthFactorPassword(time.Now().Add(-ago)),
		}}
		if userID != "" {
			session.UserID = &userID
		}
		return session
	}
	passwordSet := func(ago time.Duration) *domain.UserPassword {
		return &domain.UserPassword{CreatedAt: time.Now().Add(-ago)}
	}
	fromAToken := func(in *service.CreatePersonalAccessTokenInput) {
		in.Limited, in.Ceiling = true, []string{"user.read"}
	}
	refused := func(reason string, maxAge int) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			require.ErrorIs(t, err, domain.ErrPersonalAccessTokenSignInRequired())
			var refusal domain.Error
			require.ErrorAs(t, err, &refusal)
			assert.Equal(t, domain.PersonalAccessTokenSignInRequiredDetails{Reason: reason, MaxAgeSeconds: maxAge}, refusal.Details)
		}
	}
	tooOld, beforePassword := refused(domain.SignInTooOld, 900), refused(domain.SignInBeforePassword, 0)
	noRefusal := func(want error) func(*testing.T, error) {
		return func(t *testing.T, err error) {
			if want != nil {
				require.ErrorIs(t, err, want)
			}
			assert.True(t, domain.IsServerFault(err), "a failure to decide is no refusal: %v", err)
			assert.NotErrorIs(t, err, domain.ErrPersonalAccessTokenSignInRequired())
		}
	}
	noPassword := database.NewNoRowFoundError(nil)

	tests := []struct {
		name string
		// session and sessionErr are what reading the session answers;
		// neither set means the session must not be read at all.
		session    *domain.Session
		sessionErr error
		// password and passwordErr are what reading the person's current
		// password answers; neither set means it must not be read.
		password    *domain.UserPassword
		passwordErr error
		change      func(*service.CreatePersonalAccessTokenInput)
		// check judges the error; nil means the request got past the sign-in
		// to the token's own statements.
		check func(t *testing.T, err error)
	}{
		{name: "a session that signed in just now, of a person with no password", session: signedIn(owner, time.Minute), passwordErr: noPassword},
		{name: "a session that signed in after the password was set", session: signedIn(owner, time.Minute), password: passwordSet(time.Hour)},
		{name: "a session's sign-in older than the window", session: signedIn(owner, domain.PersonalAccessTokenSignInWindow+time.Minute), check: tooOld},
		{name: "another person's session", session: signedIn("usr_other", time.Minute), check: tooOld},
		{name: "a session with no person", session: signedIn("", time.Minute), check: tooOld},
		{name: "a session that is gone", sessionErr: domain.ErrSessionNotFound(), check: tooOld},
		{name: "no session at all", change: func(in *service.CreatePersonalAccessTokenInput) { in.SessionID = "" }, check: tooOld},
		{name: "a session that signed in before the password was set", session: signedIn(owner, 10*time.Minute), password: passwordSet(time.Minute), check: beforePassword},
		{name: "a token whose session signed in long ago, of a person with no password", session: signedIn(owner, 24*time.Hour), passwordErr: noPassword, change: fromAToken},
		{name: "a token whose session signed in long ago, after the password was set", session: signedIn(owner, 24*time.Hour), password: passwordSet(48 * time.Hour), change: fromAToken},
		{name: "a token whose session signed in before the password was set", session: signedIn(owner, time.Hour), password: passwordSet(time.Minute), change: fromAToken, check: beforePassword},
		{name: "a token whose session is another person's", session: signedIn("usr_other", time.Minute), change: fromAToken, check: tooOld},
		{name: "a token with no session", change: func(in *service.CreatePersonalAccessTokenInput) { fromAToken(in); in.SessionID = "" }, check: tooOld},
		{name: "the session store is unavailable", sessionErr: database.NewUnavailableError(errors.New("no connection")), check: noRefusal(domain.ErrUnavailable())},
		{name: "the session cannot be read", sessionErr: errors.New("connection reset"), check: noRefusal(nil)},
		{name: "the password store is unavailable", session: signedIn(owner, time.Minute), passwordErr: database.NewUnavailableError(errors.New("no connection")), check: noRefusal(domain.ErrUnavailable())},
		{name: "the password cannot be read", session: signedIn(owner, time.Minute), passwordErr: errors.New("connection reset"), check: noRefusal(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockStatementPool(ctrl)
			statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
					return fn(ctx, statementer)
				})
			statementer.EXPECT().Statements().Return(stmts).AnyTimes()
			locked := stmts.EXPECT().LockUserSignInMethods(gomock.Any(), platform, owner).Return(nil)
			if tt.session != nil || tt.sessionErr != nil {
				stmts.EXPECT().GetSessionByID(gomock.Any(), platform, sessionID).Return(tt.session, tt.sessionErr).After(locked.Call)
			}
			if tt.password != nil || tt.passwordErr != nil {
				stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(tt.password, tt.passwordErr)
			}
			if tt.check == nil {
				// Past the sign-in, the token's own statements begin with the
				// count of the person's tokens.
				stmts.EXPECT().ListTokens(gomock.Any(), gomock.Any()).Return(nil, errStored)
			}
			in := service.CreatePersonalAccessTokenInput{
				ProjectID: platform,
				UserID:    owner,
				Name:      "CI",
				Scopes:    []string{"user.read"},
				ExpiresAt: time.Now().Add(time.Hour),
				SessionID: sessionID,
			}
			if tt.change != nil {
				tt.change(&in)
			}

			svc := service.NewPersonalAccessTokenService(pool, platform, func() ([]string, error) { return []string{"user.read"}, nil })
			_, token, err := svc.Create(context.Background(), in)
			require.Error(t, err)
			assert.Empty(t, token)
			if tt.check != nil {
				tt.check(t, err)
				return
			}
			assert.ErrorIs(t, err, errStored)
		})
	}
}

// The person's lock is the transaction's first statement: a token whose lock
// cannot be taken reads no sign-in and stores nothing, so a password set or a
// passkey removal that runs beside it cannot miss the token.
func TestPersonalAccessTokenCreate_LocksThePersonFirst(t *testing.T) {
	t.Parallel()
	const platform, owner = "proj_platform", "usr_owner"
	errLock := errors.New("the lock was not taken")
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		})
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().LockUserSignInMethods(gomock.Any(), platform, owner).Return(errLock)

	svc := service.NewPersonalAccessTokenService(pool, platform, func() ([]string, error) { return []string{"user.read"}, nil })
	_, token, err := svc.Create(context.Background(), service.CreatePersonalAccessTokenInput{
		ProjectID: platform,
		UserID:    owner,
		Name:      "CI",
		Scopes:    []string{"user.read"},
		ExpiresAt: time.Now().Add(time.Hour),
		SessionID: "sess_1",
	})

	require.ErrorIs(t, err, errLock)
	assert.Empty(t, token)
}
