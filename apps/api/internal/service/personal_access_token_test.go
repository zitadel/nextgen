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

// A Console session creates a personal access token only when its own person
// proved a credential in it within the window (ADR 095 §5). Each refusal
// answers before anything is stored, and a store that could not be read is
// never a refusal.
func TestPersonalAccessTokenCreate_SessionNeedsARecentSignIn(t *testing.T) {
	t.Parallel()
	const platform, owner, sessionID = "proj_platform", "usr_owner", "sess_1"
	errStored := errors.New("reached the transaction")
	signedIn := func(userID string, ago time.Duration) *domain.Session {
		session := &domain.Session{ProjectID: platform, ID: sessionID, Factors: []domain.AuthFactor{
			domain.SetAuthFactorPassword(time.Now().Add(-ago)),
		}}
		if userID != "" {
			session.UserID = &userID
		}
		return session
	}
	input := func() service.CreatePersonalAccessTokenInput {
		return service.CreatePersonalAccessTokenInput{
			ProjectID: platform,
			UserID:    owner,
			Name:      "CI",
			Scopes:    []string{"user.read"},
			ExpiresAt: time.Now().Add(time.Hour),
			SessionID: sessionID,
		}
	}

	tests := []struct {
		name string
		// session and readErr are what reading the session answers; neither
		// set means the session must not be read at all.
		session *domain.Session
		readErr error
		change  func(*service.CreatePersonalAccessTokenInput)
		// stored says the request got as far as the transaction.
		stored bool
		check  func(t *testing.T, err error)
	}{
		{
			name:    "the person signed in just now",
			session: signedIn(owner, time.Minute),
			stored:  true,
		},
		{
			name:    "the sign-in is older than the window",
			session: signedIn(owner, domain.PersonalAccessTokenSignInWindow+time.Minute),
		},
		{
			name:    "the session is another person's",
			session: signedIn("usr_other", time.Minute),
		},
		{
			name:    "the session has no person",
			session: signedIn("", time.Minute),
		},
		{
			name:    "the session is gone",
			readErr: domain.ErrSessionNotFound(),
		},
		{
			name:   "no session and no scopes to be held to",
			change: func(in *service.CreatePersonalAccessTokenInput) { in.SessionID = "" },
		},
		{
			name:    "the session store is unavailable",
			readErr: database.NewUnavailableError(errors.New("no connection")),
			check: func(t *testing.T, err error) {
				require.ErrorIs(t, err, domain.ErrUnavailable(), "a 503, so the client retries")
				assert.NotErrorIs(t, err, domain.ErrPersonalAccessTokenSignInRequired())
			},
		},
		{
			name:    "the session cannot be read",
			readErr: errors.New("connection reset"),
			check: func(t *testing.T, err error) {
				assert.True(t, domain.IsServerFault(err), "a failure to decide is no refusal: %v", err)
				assert.NotErrorIs(t, err, domain.ErrPersonalAccessTokenSignInRequired())
			},
		},
		{
			name: "a token issued for the person is held to its scopes, not to the window",
			change: func(in *service.CreatePersonalAccessTokenInput) {
				in.Limited, in.Ceiling, in.SessionID = true, []string{"user.read"}, ""
			},
			stored: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockStatementPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			if tt.session != nil || tt.readErr != nil {
				pool.EXPECT().Statements().Return(stmts)
				stmts.EXPECT().GetSessionByID(gomock.Any(), platform, sessionID).Return(tt.session, tt.readErr)
			}
			if tt.stored {
				pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).Return(errStored)
			}
			in := input()
			if tt.change != nil {
				tt.change(&in)
			}

			svc := service.NewPersonalAccessTokenService(pool, platform, func() ([]string, error) { return []string{"user.read"}, nil })
			_, token, err := svc.Create(context.Background(), in)
			require.Error(t, err)
			assert.Empty(t, token)
			switch {
			case tt.check != nil:
				tt.check(t, err)
			case tt.stored:
				assert.ErrorIs(t, err, errStored)
			default:
				require.ErrorIs(t, err, domain.ErrPersonalAccessTokenSignInRequired())
				var refusal domain.Error
				require.ErrorAs(t, err, &refusal)
				assert.Equal(t, domain.PersonalAccessTokenSignInRequiredDetails{MaxAgeSeconds: 900}, refusal.Details)
			}
		})
	}
}
