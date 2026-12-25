package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/crypto"
	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// unknownIdentifiers knows nobody by any login name.
type unknownIdentifiers struct{ service.AuthAttemptService }

func (unknownIdentifiers) IssueChallenge(context.Context, service.IssueChallengeInput) (*domain.AuthAttempt, error) {
	return nil, domain.ErrAuthAttemptProofRejected(nil)
}

// A login name nobody has costs what a wrong password costs, so neither the
// time to answer nor a busy server tells the two apart.
func TestSignIn_UnknownIdentifierCostsAPasswordCheck(t *testing.T) {
	long := strings.Repeat("a", 100)
	for name, tt := range map[string]struct {
		password, hashed string
		hashErr, want    error
	}{
		"a refusal hashes once":                {"secret", "secret", nil, domain.ErrAuthAttemptProofRejected(nil)},
		"a password longer than bcrypt hashes": {long, long[:72], nil, domain.ErrAuthAttemptProofRejected(nil)},
		"a server that is too busy to hash it": {"secret", "secret", crypto.ErrHashingBusy, domain.ErrUserPasswordHashingBusy()},
	} {
		t.Run(name, func(t *testing.T) {
			hasher := cryptomock.NewMockPasswordHasher(gomock.NewController(t))
			hasher.EXPECT().Hash(gomock.Any(), tt.hashed).Return("", tt.hashErr)

			err := service.ProvePassword(t.Context(), unknownIdentifiers{}, service.FixedProjectHasherResolver{Hasher: hasher},
				service.SignInProof{Identifier: "nobody@example.com", Password: tt.password})

			assert.ErrorIs(t, err, tt.want)
		})
	}
}
