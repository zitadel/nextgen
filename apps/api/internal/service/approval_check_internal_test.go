package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

// A vouch never answers for an approval: it is neither a passkey nor an
// SSO sign-in (docs/design/api/on-ramp.md §2), so a vouch-only session must
// step up, and a passkey verified before a vouch still counts.
func TestApprovalCheckIgnoresVouch(t *testing.T) {
	t.Parallel()
	now := time.Now()
	vouch := &domain.AuthFactorVouch{ClientID: "shop-web", LinkID: "idl_1"}
	vouch.SetLastVerifiedAt(now)

	method, _ := approvalCheck([]domain.AuthFactor{vouch})
	assert.Empty(t, method, "a vouch-only session has no approval method")

	passkey := &domain.AuthFactorPasskey{UserVerified: true}
	passkey.SetLastVerifiedAt(now.Add(-time.Minute))
	method, at := approvalCheck([]domain.AuthFactor{passkey, vouch})
	assert.Equal(t, domain.ApprovalMethodPasskey, method)
	assert.Equal(t, passkey.GetLastVerifiedAt(), at)
}
