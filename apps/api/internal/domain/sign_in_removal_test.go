package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestCheckPasskeyRemoval(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		facts      domain.PasskeyRemovalFacts
		rules      domain.PasskeyRemovalRules
		wantReason string
	}{
		{"nothing else, mfa off", domain.PasskeyRemovalFacts{}, domain.PasskeyRemovalRules{}, domain.SignInRemovalNoWayIn},
		{"nothing else, mfa on", domain.PasskeyRemovalFacts{}, domain.PasskeyRemovalRules{MFARequired: true}, domain.SignInRemovalNoWayIn},
		{"a password, mfa off", domain.PasskeyRemovalFacts{HasPassword: true}, domain.PasskeyRemovalRules{}, ""},
		{"a password, mfa on", domain.PasskeyRemovalFacts{HasPassword: true}, domain.PasskeyRemovalRules{MFARequired: true}, domain.SignInRemovalMFAUnmet},
		{"a linked account, mfa off", domain.PasskeyRemovalFacts{HasLinkedAccount: true}, domain.PasskeyRemovalRules{}, ""},
		{"a linked account, mfa on", domain.PasskeyRemovalFacts{HasLinkedAccount: true}, domain.PasskeyRemovalRules{MFARequired: true}, domain.SignInRemovalMFAUnmet},
		{"a password and a linked account, mfa on", domain.PasskeyRemovalFacts{HasPassword: true, HasLinkedAccount: true}, domain.PasskeyRemovalRules{MFARequired: true}, domain.SignInRemovalMFAUnmet},
		{"another passkey, mfa off", domain.PasskeyRemovalFacts{OtherPasskeys: 1}, domain.PasskeyRemovalRules{}, ""},
		{"another passkey, mfa on", domain.PasskeyRemovalFacts{OtherPasskeys: 1}, domain.PasskeyRemovalRules{MFARequired: true}, ""},
		{"every way in, mfa off", domain.PasskeyRemovalFacts{HasPassword: true, HasLinkedAccount: true, OtherPasskeys: 2}, domain.PasskeyRemovalRules{}, ""},
		{"every way in, mfa on", domain.PasskeyRemovalFacts{HasPassword: true, HasLinkedAccount: true, OtherPasskeys: 2}, domain.PasskeyRemovalRules{MFARequired: true}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := domain.CheckPasskeyRemoval(tt.facts, tt.rules)
			if tt.wantReason == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, domain.ErrUserLastSignInMethod())
			var refused domain.Error
			require.ErrorAs(t, err, &refused)
			assert.Equal(t, domain.SignInRemovalDetails{Reason: tt.wantReason}, refused.Details)
		})
	}
}
