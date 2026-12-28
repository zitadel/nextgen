package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A proof is recorded by its key and its ID, in a fixed width, for longer than
// it lasts: another client that picks the same ID is not refused.
func TestDPoPProofService_Use(t *testing.T) {
	t.Parallel()
	expiresAt := time.Now().Add(time.Minute)
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	seen := map[string]bool{}
	stmts.EXPECT().UseAssertionJTI(gomock.Any(), "proj_1", "dpop", gomock.Any(), expiresAt.Add(domain.AssertionClockSkew), gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _, hash string, _, now time.Time) (bool, error) {
			assert.Len(t, hash, 64)
			assert.WithinDuration(t, time.Now(), now, time.Minute)
			fresh := !seen[hash]
			seen[hash] = true
			return fresh, nil
		},
	).Times(4)
	proofs := service.NewDPoPProofService(service.NewPool(pool))

	for _, tt := range []struct {
		name  string
		proof dpop.Proof
		fresh bool
	}{
		{name: "new", proof: dpop.Proof{Thumbprint: "key_1", ID: "a"}, fresh: true},
		{name: "used before", proof: dpop.Proof{Thumbprint: "key_1", ID: "a"}},
		{name: "another key", proof: dpop.Proof{Thumbprint: "key_2", ID: "a"}, fresh: true},
		{name: "a long ID", proof: dpop.Proof{Thumbprint: "key_1", ID: strings.Repeat("a", 5000)}, fresh: true},
	} {
		tt.proof.ExpiresAt = expiresAt
		fresh, err := proofs.Use(t.Context(), "proj_1", tt.proof)
		require.NoError(t, err, tt.name)
		assert.Equal(t, tt.fresh, fresh, tt.name)
	}
}

// A proof that cannot be recorded is not new: the grant is refused, and an
// outage is told from a fault.
func TestDPoPProofService_UseFails(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ err, want error }{
		"unavailable": {err: database.NewUnavailableError(nil), want: domain.ErrUnavailable()},
		"fault":       {err: errors.New("boom"), want: domain.ErrInternal(nil)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			pool.EXPECT().Statements().Return(stmts)
			stmts.EXPECT().UseAssertionJTI(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(true, tt.err)

			fresh, err := service.NewDPoPProofService(service.NewPool(pool)).Use(t.Context(), "proj_1", dpop.Proof{Thumbprint: "key_1", ID: "a"})

			assert.ErrorIs(t, err, tt.want)
			assert.False(t, fresh)
		})
	}
}
