package postgres

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestMemoAuthzEnv(t *testing.T) {
	t.Parallel()
	user := domain.AuthzPrincipalTypeUser
	assert.Nil(t, memoAuthzEnv(context.Background(), user, "p", "u").ActiveUser, "no memo")

	ctx := domain.WithPrincipalStatusMemo(context.Background())
	memo := domain.PrincipalStatusMemoFrom(ctx)
	assert.Nil(t, memoAuthzEnv(ctx, user, "p", "u").ActiveUser, "nothing read yet")

	memo.Store("p", "u", false)
	assert.Nil(t, memoAuthzEnv(ctx, user, "p", "u").ActiveUser, "inactive leaves the read to the statement")

	memo.Store("p", "u", true)
	got := memoAuthzEnv(ctx, user, "p", "u").ActiveUser
	if assert.NotNil(t, got) {
		assert.Equal(t, "p", got.ProjectID)
		assert.Equal(t, "u", got.UserID)
	}
	assert.Nil(t, memoAuthzEnv(ctx, user, "p", "other").ActiveUser, "another user")
	assert.Nil(t, memoAuthzEnv(ctx, domain.AuthzPrincipalTypeTeam, "p", "u").ActiveUser, "not a user")
}
