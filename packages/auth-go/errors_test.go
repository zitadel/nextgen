package auth_test

import (
	"errors"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/failure"
)

func TestErrorValuesMatchTheErrorsOfTheParts(t *testing.T) {
	t.Parallel()
	err := error(failure.New(failure.CodeTryAgain))
	var typed *auth.ZitadelAuthError
	if !errors.Is(err, auth.ErrTryAgain) || errors.Is(err, auth.ErrTokenInvalid) || !errors.As(err, &typed) {
		t.Fatal(err)
	}
}
