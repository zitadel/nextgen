package service_test

import (
	"context"

	"github.com/zitadel/nextgen/internal/crypto/pow"
)

type stubSignupProtection struct{ err error }

func (s stubSignupProtection) Challenge(context.Context, string, string) (*pow.PublicChallenge, error) {
	return nil, s.err
}
func (s stubSignupProtection) Consume(context.Context, string, string, string) error {
	return s.err
}
