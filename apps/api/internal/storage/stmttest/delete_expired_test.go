//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The sweeps of expired rows span every project: the first expired go
// first, up to the limit, and a row that has not expired stays.
func TestDeleteExpiredBefore(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		for _, tc := range []struct {
			name string
			// create stores a row that expires at expiresAt in a project of its
			// own and returns how to read it.
			create func(t *testing.T, expiresAt time.Time) (get func() error)
			delete func(ctx context.Context, before time.Time, limit uint32) (int64, error)
		}{
			{
				name: "authorization requests",
				create: func(t *testing.T, expiresAt time.Time) func() error {
					request := createAuthRequest(t, d)
					request.ID, request.ExpiresAt = "", expiresAt
					require.NoError(t, d.stmts.CreateAuthRequest(t.Context(), &request))
					return func() error {
						_, err := d.stmts.GetAuthRequest(t.Context(), request.ProjectID, request.ID)
						return err
					}
				},
				delete: d.stmts.DeleteAuthRequestsExpiredBefore,
			},
			{
				name: "refresh grants",
				create: func(t *testing.T, expiresAt time.Time) func() error {
					grant := createRefreshGrant(t, d, "sess_1")
					grant.ID, grant.TokenID, grant.ExpiresAt = "", "tkn_second", expiresAt
					require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), &grant))
					return func() error {
						_, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
						return err
					}
				},
				delete: d.stmts.DeleteRefreshGrantsExpiredBefore,
			},
			{
				name: "tokens",
				create: func(t *testing.T, expiresAt time.Time) func() error {
					token := createPersonalAccessToken(t, d, &expiresAt)
					return func() error {
						_, err := d.stmts.GetTokenByID(t.Context(), token.ProjectID, token.TokenID)
						return err
					}
				},
				delete: d.stmts.DeleteTokensExpiredBefore,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				now := time.Now().UTC()
				// What other tests left goes first, so the numbers below are
				// this one's.
				_, err := tc.delete(t.Context(), now, 1<<20)
				require.NoError(t, err)

				live := tc.create(t, now.Add(time.Hour))
				newer := tc.create(t, now.Add(-time.Hour))
				oldest := tc.create(t, now.Add(-3*time.Hour))
				older := tc.create(t, now.Add(-2*time.Hour))

				for _, step := range []struct {
					before time.Time
					limit  uint32
					want   int64
					left   int
				}{
					{before: now.Add(-4 * time.Hour), limit: 10, want: 0, left: 4},
					{before: now, limit: 1, want: 1, left: 3},
					{before: now.Add(-90 * time.Minute), limit: 10, want: 1, left: 2},
					{before: now, limit: 10, want: 1, left: 1},
				} {
					deleted, err := tc.delete(t.Context(), step.before, step.limit)
					require.NoError(t, err)
					assert.Equal(t, step.want, deleted)
					for i, get := range []func() error{live, newer, older, oldest} {
						if i < step.left {
							assert.NoError(t, get())
						} else {
							assert.ErrorIs(t, get(), new(database.NoRowFoundError))
						}
					}
				}
			})
		}
	})
}

// A token without an expiry, such as a project secret, lives until it is
// revoked, however late the sweep runs.
func TestDeleteTokensExpiredBefore_KeepsTokensWithoutExpiry(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		secret := &domain.Token{ProjectID: ensureProject(t, d.stmts), Type: domain.TokenTypeProjectToken}
		require.NoError(t, d.stmts.CreateToken(t.Context(), secret))
		personal := createPersonalAccessToken(t, d, nil)

		_, err := d.stmts.DeleteTokensExpiredBefore(t.Context(), time.Now().AddDate(100, 0, 0), 1<<20)
		require.NoError(t, err)

		for _, token := range []*domain.Token{secret, personal} {
			_, err := d.stmts.GetTokenByID(t.Context(), token.ProjectID, token.TokenID)
			assert.NoError(t, err)
		}
	})
}

// createPersonalAccessToken stores a personal access token in a project of its
// own. A nil expiresAt stores one that never expires.
func createPersonalAccessToken(t *testing.T, d dialect, expiresAt *time.Time) *domain.Token {
	t.Helper()
	projectID, schemaURL := ensureUserTestProject(t, d.stmts)
	userID := "usr-expired-" + uniqueSuffix(t)
	require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Token User")))
	token := &domain.Token{
		ProjectID:  projectID,
		UserID:     userID,
		Type:       domain.TokenTypePersonalAccessToken,
		ExpiresAt:  expiresAt,
		SecretHash: domain.HashOf(userID),
	}
	require.NoError(t, d.stmts.CreateToken(t.Context(), token))
	return token
}
