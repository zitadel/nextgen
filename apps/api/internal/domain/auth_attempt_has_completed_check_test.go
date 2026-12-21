package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestAuthAttempt_HasCompletedCheck(t *testing.T) {
	t.Parallel()
	attempt, err := domain.NewAuthAttempt("proj", nil)
	require.NoError(t, err)
	assert.False(t, attempt.HasCompletedCheck())

	user := domain.SetAuthFactorUser(time.Now())
	user.UserID = "u1"
	attempt.Checks = []domain.AuthCheck{user}
	assert.False(t, attempt.HasCompletedCheck(), "identifier alone is not a completed check")

	inv := domain.SetAuthFactorInvitation(time.Now())
	inv.InvitationID = "inv-1"
	attempt.Checks = append(attempt.Checks, inv)
	assert.True(t, attempt.HasCompletedCheck(), "invitation redeem counts")

	attempt2, err := domain.NewAuthAttempt("proj", nil)
	require.NoError(t, err)
	attempt2.Checks = []domain.AuthCheck{domain.SetAuthFactorPassword(time.Now())}
	assert.True(t, attempt2.HasCompletedCheck())

	unlinked, err := domain.NewAuthAttempt("proj", nil)
	require.NoError(t, err)
	unlinked.Checks = []domain.AuthCheck{&domain.AuthFactorSSO{ConnectionID: "c"}}
	assert.False(t, unlinked.HasCompletedCheck(), "SSO without an identity link is not a completed check")

	linked, err := domain.NewAuthAttempt("proj", nil)
	require.NoError(t, err)
	linked.Checks = []domain.AuthCheck{&domain.AuthFactorSSO{ConnectionID: "c", LinkID: "l"}}
	assert.True(t, linked.HasCompletedCheck())
}
