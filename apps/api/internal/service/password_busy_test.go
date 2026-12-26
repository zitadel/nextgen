package service_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/crypto"
	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A password check that never ran because the server is hashing as much as it
// allows is not a wrong password: no failed check is recorded (that feeds the
// lockout) and the attempt's proof is not rejected. The service answers with
// the busy code itself, which the API turns into a 429. It does so for an
// account without a password too, or the answer would tell which accounts have
// one.
func TestAuthAttemptService_VerifyProof_PasswordBusyIsNotAFailure(t *testing.T) {
	for name, expect := range map[string]func(*mocks.MockAllStatements, *cryptomock.MockPasswordHasher){
		"an account with a password": func(stmts *mocks.MockAllStatements, hasher *cryptomock.MockPasswordHasher) {
			stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(&domain.UserPassword{EncodedHash: domaintest.Hashed(t, "encoded")}, nil)
			hasher.EXPECT().VerifyAndRehash(gomock.Any(), "encoded", "secret").Return("", crypto.ErrHashingBusy)
		},
		"an account without a password": func(stmts *mocks.MockAllStatements, hasher *cryptomock.MockPasswordHasher) {
			stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
			hasher.EXPECT().Hash(gomock.Any(), "secret").Return("", crypto.ErrHashingBusy)
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			hasher := cryptomock.NewMockPasswordHasher(ctrl)
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.AuthAttempt{
				ProjectID: "proj",
				ID:        "att-1",
				Checks: []domain.AuthCheck{
					&domain.AuthFactorUser{UserID: "user-1"},
					domain.SetAuthChallengePassword("ch-pass", time.Now(), time.Time{}, 0),
				},
			}, nil)
			expect(stmts, hasher)
			// No AuthAttemptChallengeFailed: recording one here fails the test.

			svc := newAuthAttemptSvcWithHashers(ctrl, stmts, nil, nil, service.FixedProjectHasherResolver{Hasher: hasher}, nil)
			got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
				ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-pass",
				Proof: service.PasswordProof{Password: "secret"},
			})

			assert.Nil(t, got)
			assert.ErrorIs(t, err, domain.ErrUserPasswordHashingBusy())
			assert.NotErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
		})
	}
}

// A hash above the limits is answered like a wrong password, so the log says
// whose it is.
func TestAuthAttemptService_VerifyProof_LogsAHashAboveTheLimits(t *testing.T) {
	ctrl := gomock.NewController(t)
	hasher := cryptomock.NewMockPasswordHasher(ctrl)
	stmts := mocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.AuthAttempt{
		ProjectID: "proj",
		ID:        "att-1",
		Checks: []domain.AuthCheck{
			&domain.AuthFactorUser{UserID: "user-1"},
			domain.SetAuthChallengePassword("ch-pass", time.Now(), time.Time{}, 0),
		},
	}, nil)
	stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(&domain.UserPassword{
		ProjectID: "proj", UserID: "user-1", EncodedHash: domaintest.Hashed(t, "encoded"),
	}, nil)
	hasher.EXPECT().VerifyAndRehash(gomock.Any(), "encoded", "secret").Return("", crypto.ErrBoundsError)
	// The time that an account with a hash within the limits takes.
	hasher.EXPECT().Hash(gomock.Any(), "secret").Return("", nil)
	stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	var logged bytes.Buffer
	ctx := zlog.WithLoggingContext(t.Context(), slog.New(slog.NewTextHandler(&logged, nil)))

	svc := newAuthAttemptSvcWithHashers(ctrl, stmts, nil, nil, service.FixedProjectHasherResolver{Hasher: hasher}, nil)
	_, err := svc.VerifyProof(ctx, service.VerifyProofInput{
		ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-pass",
		Proof: service.PasswordProof{Password: "secret"},
	})

	require.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
	assert.Contains(t, logged.String(), "above password_hasher.limits")
	assert.Contains(t, logged.String(), "user_id=user-1")
}

// A history comparison the limiter refused is neither a match nor a miss; the
// set is answered busy, not failed closed as an internal error.
func TestPasswordPolicy_HistoryBusyPassesThrough(t *testing.T) {
	f := newHistoryFixture(t, 2)
	f.stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(&domain.UserPassword{ID: "upw_current", EncodedHash: domaintest.Hashed(t, "current")}, nil)
	f.stmts.EXPECT().GetUserPasswordHistory(gomock.Any(), "p", "u").Return(nil, nil)
	f.verifier.EXPECT().VerifyHash(gomock.Any(), "current", gomock.Any()).Return(crypto.ErrHashingBusy)

	_, err := f.gate.CheckPassword(t.Context(), service.SetPasswordInput{ProjectID: "p", UserID: "u", Password: "candidate", SelfService: true})
	derr, ok := errors.AsType[domain.Error](err)
	require.True(t, ok)
	assert.Equal(t, domain.ErrUserPasswordHashingBusy().Code, derr.Code)
}

// The set-password action carries the busy answer out of the hash as the busy
// code, through HashPassword, rather than as a failure to hash.
func TestSetPasswordAction_Prepare_busy(t *testing.T) {
	ctrl := gomock.NewController(t)
	hasher := cryptomock.NewMockPasswordHasher(ctrl)
	hasher.EXPECT().Hash(gomock.Any(), "s3cret").DoAndReturn(func(context.Context, string) (string, error) {
		return "", crypto.ErrHashingBusy
	})

	action := service.NewSetUserPasswordAction(service.SetPasswordInput{
		ProjectID: "proj_1",
		UserID:    "user_1",
		Password:  "s3cret",
	}, service.FixedProjectHasherResolver{Hasher: hasher}, noPolicyGate(t))
	err := action.Prepare(t.Context())
	assert.ErrorIs(t, err, domain.ErrUserPasswordHashingBusy())
}
