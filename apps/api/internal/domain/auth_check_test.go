package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestFactorTypes(t *testing.T) {
	t.Parallel()
	var (
		user      = &domain.AuthFactorUser{}
		password  = &domain.AuthFactorPassword{}
		passkey   = &domain.AuthFactorPasskey{}
		passkeyUV = &domain.AuthFactorPasskey{UserVerified: true}
		sso       = &domain.AuthFactorSSO{}
	)
	tests := []struct {
		name   string
		checks []domain.AuthCheck
		want   int
	}{
		{name: "no checks", want: 0},
		{name: "an identifier alone", checks: []domain.AuthCheck{user}, want: 0},
		{name: "password", checks: []domain.AuthCheck{user, password}, want: 1},
		{name: "passkey without user verification", checks: []domain.AuthCheck{passkey}, want: 1},
		{name: "passkey with user verification", checks: []domain.AuthCheck{passkeyUV}, want: 2},
		{name: "password and a passkey without user verification", checks: []domain.AuthCheck{password, passkey}, want: 2},
		{name: "password and a passkey with user verification", checks: []domain.AuthCheck{password, passkeyUV}, want: 2},
		{name: "two passkey checks without user verification", checks: []domain.AuthCheck{passkey, &domain.AuthFactorPasskeyRegistration{}}, want: 1},
		{name: "two passkey checks, one with user verification", checks: []domain.AuthCheck{passkey, &domain.AuthFactorPasskeyRegistration{UserVerified: true}}, want: 2},
		{name: "external sign-in", checks: []domain.AuthCheck{sso, &domain.SSOCallbackCheck{}}, want: 0},
		{name: "external sign-in and a password", checks: []domain.AuthCheck{sso, password}, want: 1},
		{name: "external sign-in and a passkey without user verification", checks: []domain.AuthCheck{sso, passkey}, want: 1},
		{name: "external sign-in and a passkey with user verification", checks: []domain.AuthCheck{sso, passkeyUV}, want: 2},
		{name: "enrolled passkey without user verification", checks: []domain.AuthCheck{&domain.AuthFactorPasskeyRegistration{}}, want: 1},
		{name: "enrolled passkey with user verification", checks: []domain.AuthCheck{&domain.AuthFactorPasskeyRegistration{UserVerified: true}}, want: 2},
		{name: "challenges that are not verified", checks: []domain.AuthCheck{&domain.AuthChallengePassword{}, &domain.AuthChallengePasskey{}, &domain.AuthChallengePasskeyRegistration{}}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, domain.FactorTypes(tt.checks))
		})
	}
}
