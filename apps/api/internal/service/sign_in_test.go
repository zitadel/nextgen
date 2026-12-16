package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// fakeShortfallStatements serves one session and one password from memory.
type fakeShortfallStatements struct {
	AllStatements
	session     *domain.Session
	sessionErr  error
	password    *domain.UserPassword
	passwordErr error
}

func (f fakeShortfallStatements) GetSessionByID(context.Context, string, string) (*domain.Session, error) {
	return f.session, f.sessionErr
}

func (f fakeShortfallStatements) GetUserPassword(context.Context, database.Filter[domain.UserPasswordField]) (*domain.UserPassword, error) {
	return f.password, f.passwordErr
}

func TestSignInShortfall(t *testing.T) {
	t.Parallel()

	now := time.Now()
	owner := "user_1"
	other := "user_2"
	sessionSignedInAt := func(at time.Time, user *string) *domain.Session {
		return &domain.Session{
			ID:        "sess_1",
			ProjectID: "proj_1",
			UserID:    user,
			Factors:   []domain.AuthFactor{domain.SetAuthFactorPassword(at)},
		}
	}
	passwordSetAt := now.Add(-time.Hour)
	password := &domain.UserPassword{ID: "pw_1", CreatedAt: passwordSetAt}

	tests := []struct {
		name          string
		stmts         fakeShortfallStatements
		sessionID     string
		requireRecent bool
		want          string
		wantErr       bool
	}{
		{
			name:      "no session is too old",
			sessionID: "",
			want:      domain.SignInTooOld,
		},
		{
			name:          "a session that does not exist is too old",
			stmts:         fakeShortfallStatements{sessionErr: domain.ErrSessionNotFound()},
			sessionID:     "sess_1",
			requireRecent: false,
			want:          domain.SignInTooOld,
		},
		{
			name:      "another person's session is too old",
			stmts:     fakeShortfallStatements{session: sessionSignedInAt(now.Add(-time.Minute), &other), password: password},
			sessionID: "sess_1",
			want:      domain.SignInTooOld,
		},
		{
			name:          "a sign-in older than the window is too old when a recent one is required",
			stmts:         fakeShortfallStatements{session: sessionSignedInAt(now.Add(-domain.PersonalAccessTokenSignInWindow-time.Minute), &owner), password: password},
			sessionID:     "sess_1",
			requireRecent: true,
			want:          domain.SignInTooOld,
		},
		{
			name:      "an older sign-in holds when no recent one is required",
			stmts:     fakeShortfallStatements{session: sessionSignedInAt(now.Add(-time.Minute), &owner), password: password},
			sessionID: "sess_1",
			want:      "",
		},
		{
			name:      "a sign-in before the password was set is refused",
			stmts:     fakeShortfallStatements{session: sessionSignedInAt(now.Add(-2*time.Hour), &owner), password: password},
			sessionID: "sess_1",
			want:      domain.SignInBeforePassword,
		},
		{
			name:          "a person with no password has none a sign-in could predate",
			stmts:         fakeShortfallStatements{session: sessionSignedInAt(now.Add(-time.Minute), &owner), passwordErr: new(database.NoRowFoundError)},
			sessionID:     "sess_1",
			requireRecent: true,
			want:          "",
		},
		{
			name:      "an unreadable session is a fault, not a refusal",
			stmts:     fakeShortfallStatements{sessionErr: errors.New("connection lost")},
			sessionID: "sess_1",
			wantErr:   true,
		},
		{
			name:      "an unreadable password is a fault, not a refusal",
			stmts:     fakeShortfallStatements{session: sessionSignedInAt(now.Add(-time.Minute), &owner), passwordErr: errors.New("connection lost")},
			sessionID: "sess_1",
			wantErr:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := signInShortfall(t.Context(), tt.stmts, "proj_1", owner, tt.sessionID, tt.requireRecent, now)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRequireRecentSignIn(t *testing.T) {
	t.Parallel()

	owner := "user_1"
	signedInAt := time.Date(2026, time.December, 15, 14, 0, 0, 0, time.UTC)
	stmts := fakeShortfallStatements{
		session: &domain.Session{
			ID:        "sess_1",
			ProjectID: "proj_1",
			UserID:    &owner,
			Factors:   []domain.AuthFactor{domain.SetAuthFactorPassword(signedInAt)},
		},
		password: &domain.UserPassword{ID: "pw_1", CreatedAt: signedInAt.Add(-time.Hour)},
	}

	tests := []struct {
		name    string
		elapsed time.Duration
		refused bool
	}{
		{name: "14:59 after the sign-in holds", elapsed: 14*time.Minute + 59*time.Second},
		{name: "15:00 after the sign-in still holds, the window is inclusive", elapsed: domain.PersonalAccessTokenSignInWindow},
		{name: "15:01 after the sign-in is refused", elapsed: domain.PersonalAccessTokenSignInWindow + time.Second, refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := requireRecentSignIn(t.Context(), stmts, "proj_1", owner, "sess_1", signedInAt.Add(tt.elapsed))
			if tt.refused {
				assert.ErrorIs(t, err, domain.ErrUserSignInRequired())
				return
			}
			require.NoError(t, err)
		})
	}
}
