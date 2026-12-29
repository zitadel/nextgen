package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// TestAssertionGrantRefusesAnAssertionExpiredByItsOwnClock pins that the
// grant checks expiry with the clock it hands the jti store, which forgets
// a jti once it is past: an assertion the store could have forgotten is
// refused before the store is asked, so it is never fresh twice.
func TestAssertionGrantRefusesAnAssertionExpiredByItsOwnClock(t *testing.T) {
	t.Parallel()
	exp := time.Now()
	s := &AssertionGrantService{now: func() time.Time { return exp.Add(domain.AssertionClockSkew) }}
	_, err := s.Grant(t.Context(), AssertionGrantInput{
		ProjectID: "proj_1", Issuer: "https://zitadel.example/oauth",
		Trusted: &TrustedAssertionIssuer{Issuer: "https://issuer.example", Connection: &domain.IDJAGConnection{ID: "idp_1", Issuer: "https://issuer.example"}},
		JTI:     "jti-1", ExpiresAt: exp, ClientID: "https://claude.example/client.json",
		Resource: "https://zitadel.example/api/v1/mcp",
	})
	require.ErrorIs(t, err, ErrAssertionExpired)
}
