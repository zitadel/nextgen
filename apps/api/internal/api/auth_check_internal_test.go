package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestChecksToAPI_SkipsInvitation pins that attempt-scoped invitation proofs
// never reach the wire with an empty FactorMethod / ChallengeMethod.
func TestChecksToAPI_SkipsInvitation(t *testing.T) {
	t.Parallel()
	invFactor := &domain.AuthFactorInvitation{InvitationID: "inv_1"}
	invFactor.SetLastVerifiedAt(time.Now())
	checks := []domain.AuthCheck{
		domain.SetAuthFactorPassword(time.Now()),
		invFactor,
		domain.SetAuthChallengeInvitation("ch-inv", time.Now(), time.Time{}, 0),
	}

	factors, challenges := checksToAPI(checks)
	require.Len(t, factors, 1)
	assert.Empty(t, challenges)
	assert.Equal(t, checkTypeToAPI(domain.AuthCheckTypePassword), factors[0].Method)
	assert.Empty(t, checkTypeToAPI(domain.AuthCheckTypeInvitation))
	assert.Empty(t, checkTypeToChallengeMethod(domain.AuthCheckTypeInvitation))
}

// TestChecksToAPI_SkipsSSOCallback pins that the SSO state record never
// reaches the wire. It holds by construction, because the record is neither an
// AuthFactor nor an AuthChallenge, and there is no wire method for it.
func TestChecksToAPI_SkipsSSOCallback(t *testing.T) {
	t.Parallel()
	checks := []domain.AuthCheck{
		domain.SetAuthFactorPassword(time.Now()),
		&domain.SSOCallbackCheck{
			ID:     "statehash",
			Result: &domain.SSOCallbackResult{Subject: "sub-1"},
		},
	}

	factors, challenges := checksToAPI(checks)
	require.Len(t, factors, 1)
	assert.Empty(t, challenges)
	assert.Equal(t, checkTypeToAPI(domain.AuthCheckTypePassword), factors[0].Method)
	assert.Empty(t, checkTypeToAPI(domain.AuthCheckTypeSSOCallback))
}

// TestFactorToAPI_SSO pins that a promoted sso factor renders with its own
// method and no payload: the connection and link ids stay server-side.
func TestFactorToAPI_SSO(t *testing.T) {
	t.Parallel()
	factor := &domain.AuthFactorSSO{ConnectionID: "idp_1", LinkID: "connlink_1"}
	factor.SetLastVerifiedAt(time.Now())

	got := factorToAPI(factor)
	assert.Equal(t, api.FactorMethodSSO, got.Method)
	assert.False(t, got.Payload.Set)
}

func TestCheckTypeToChallengeMethod_LeavesOutSSO(t *testing.T) {
	t.Parallel()
	assert.Equal(t, api.ChallengeMethodPasskey, checkTypeToChallengeMethod(domain.AuthCheckTypePasskey))
	assert.Empty(t, checkTypeToChallengeMethod(domain.AuthCheckTypeSSO))
}
