package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestSessionsGC_Perform_EmitsAndDeletes(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool := servicemocks.NewMockStatementPool(ctrl)

	expired := &domain.Session{
		ProjectID: "proj_1",
		ID:        "sess_expired",
		ExpiresAt: time.Now().UTC().Add(-time.Minute),
		UserID:    new("usr_1"),
	}

	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			tx := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			tx.EXPECT().Statements().Return(stmts).AnyTimes()
			stmts.EXPECT().DeleteSessions(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, opts *database.ListOptions[domain.SessionField]) ([]*domain.Session, error) {
					require.NotNil(t, opts.Filter)
					assert.Equal(t, uint32(100), opts.Pagination.Limit)
					return []*domain.Session{expired}, nil
				},
			)
			stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, ev *domain.Event) error {
					assert.Equal(t, domain.EventTypeSessionExpired, ev.EventType)
					require.NotNil(t, ev.ActorType)
					assert.Equal(t, domain.EventActorTypeSystem, *ev.ActorType)
					require.NotNil(t, ev.EntityID)
					assert.Equal(t, expired.ID, *ev.EntityID)
					return nil
				},
			)
			return fn(ctx, tx)
		},
	)

	expectNoExpiredRows(pool, stmts)

	gc := service.NewSessionsGC(pool, service.SessionsGCConfig{BatchSize: 100})
	require.NoError(t, gc.Perform(t.Context()))
}

func TestSessionsGC_Perform_IdempotentEmpty(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool := servicemocks.NewMockStatementPool(ctrl)

	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			tx := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			tx.EXPECT().Statements().Return(stmts).AnyTimes()
			stmts.EXPECT().DeleteSessions(gomock.Any(), gomock.Any()).Return([]*domain.Session{}, nil)
			return fn(ctx, tx)
		},
	)

	expectNoExpiredRows(pool, stmts)

	gc := service.NewSessionsGC(pool, service.DefaultSessionsGCConfig())
	require.NoError(t, gc.Perform(t.Context()))
}

func TestSessionsGC_Perform_DrainsUntilShortPage(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool := servicemocks.NewMockStatementPool(ctrl)

	full := []*domain.Session{
		{ProjectID: "proj_1", ID: "sess_a", ExpiresAt: time.Now().UTC().Add(-time.Minute)},
		{ProjectID: "proj_1", ID: "sess_b", ExpiresAt: time.Now().UTC().Add(-time.Minute)},
	}
	short := []*domain.Session{
		{ProjectID: "proj_1", ID: "sess_c", ExpiresAt: time.Now().UTC().Add(-time.Minute)},
	}
	batches := [][]*domain.Session{full, short}
	call := 0

	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).Times(2).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			tx := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			tx.EXPECT().Statements().Return(stmts).AnyTimes()
			batch := batches[call]
			call++
			stmts.EXPECT().DeleteSessions(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, opts *database.ListOptions[domain.SessionField]) ([]*domain.Session, error) {
					assert.Equal(t, uint32(2), opts.Pagination.Limit)
					return batch, nil
				},
			)
			for range batch {
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
			}
			return fn(ctx, tx)
		},
	)

	pool.EXPECT().Statements().Return(stmts)
	page := 0
	stmts.EXPECT().DeleteAuthRequestsExpiredBefore(gomock.Any(), gomock.Any(), uint32(2)).Times(2).DoAndReturn(
		func(_ context.Context, before time.Time, _ uint32) (int64, error) {
			assert.WithinDuration(t, time.Now().Add(-24*time.Hour), before, time.Minute)
			page++
			return int64(3 - page), nil
		},
	)
	stmts.EXPECT().DeleteRefreshGrantsExpiredBefore(gomock.Any(), gomock.Any(), uint32(2)).Return(int64(1), nil)
	tokenPage := 0
	stmts.EXPECT().DeleteTokensExpiredBefore(gomock.Any(), gomock.Any(), uint32(2)).Times(2).DoAndReturn(
		func(_ context.Context, before time.Time, _ uint32) (int64, error) {
			assert.WithinDuration(t, time.Now().Add(-24*time.Hour), before, time.Minute)
			tokenPage++
			return int64(3 - tokenPage), nil
		},
	)

	gc := service.NewSessionsGC(pool, service.SessionsGCConfig{BatchSize: 2})
	require.NoError(t, gc.Perform(t.Context()))
	assert.Equal(t, 2, call)
}

// One table that cannot be cleaned must not keep the others from it.
func TestSessionsGC_Perform_FailedStepDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool := servicemocks.NewMockStatementPool(ctrl)
	errSessions, errRequests := errors.New("sessions"), errors.New("requests")
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).Return(errSessions)
	pool.EXPECT().Statements().Return(stmts)
	stmts.EXPECT().DeleteAuthRequestsExpiredBefore(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(0), errRequests)
	stmts.EXPECT().DeleteRefreshGrantsExpiredBefore(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(0), nil)
	stmts.EXPECT().DeleteTokensExpiredBefore(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(0), nil)

	err := service.NewSessionsGC(pool, service.DefaultSessionsGCConfig()).Perform(t.Context())
	assert.ErrorIs(t, err, errSessions)
	assert.ErrorIs(t, err, errRequests)
}

func expectNoExpiredRows(pool *servicemocks.MockStatementPool, stmts *servicemocks.MockAllStatements) {
	pool.EXPECT().Statements().Return(stmts)
	stmts.EXPECT().DeleteAuthRequestsExpiredBefore(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(0), nil)
	stmts.EXPECT().DeleteRefreshGrantsExpiredBefore(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(0), nil)
	stmts.EXPECT().DeleteTokensExpiredBefore(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(0), nil)
}

func TestApplySessionsGCDefaults(t *testing.T) {
	t.Parallel()
	got := service.ApplySessionsGCDefaults(service.SessionsGCConfig{})
	assert.Equal(t, time.Minute, got.Period)
	assert.Equal(t, 100, got.BatchSize)

	capped := service.ApplySessionsGCDefaults(service.SessionsGCConfig{BatchSize: int(^uint32(0)) + 1})
	assert.Equal(t, int(^uint32(0)), capped.BatchSize)
}
