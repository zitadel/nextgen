package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func newDelegationService(t *testing.T, events *[]*domain.Event, setup func(*servicemocks.MockAllStatements)) service.DelegationService {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	recordEvents(statements, events)
	setup(statements)
	return service.NewDelegationService(service.NewPool(pool))
}

func TestDelegationService_Query(t *testing.T) {
	t.Parallel()

	t.Run("the project scopes the list, and the default order is oldest first", func(t *testing.T) {
		t.Parallel()
		var opts *database.ListOptions[domain.DelegationField]
		svc := newDelegationService(t, new([]*domain.Event), func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListDelegations(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, o *database.ListOptions[domain.DelegationField]) (*database.ListResult[*domain.Delegation], error) {
					opts = o
					return &database.ListResult[*domain.Delegation]{
						Items:      []*domain.Delegation{{ProjectID: "proj_1", ID: "dlg_1"}},
						NextCursor: []byte("next"),
					}, nil
				})
		})

		got, err := svc.Query(t.Context(), service.QueryDelegationsRequest{
			ProjectID: "proj_1",
			Filters: []service.Filter{
				{Field: "user_id", Operation: "equals", Value: "user_1"},
				{Field: "active", Operation: "equals", Value: true},
			},
		})

		require.NoError(t, err)
		assert.Equal(t, "next", got.NextPageToken)
		require.Len(t, got.Delegations, 1)
		require.NotNil(t, opts)
		for _, field := range []domain.DelegationField{domain.DelegationFieldProjectID, domain.DelegationFieldUserID, domain.DelegationFieldRevokedAt, domain.DelegationFieldExpiresAt} {
			assert.True(t, opts.Filter.Restricts(database.Col(field)), "the filter restricts field %d", field)
		}
		assert.Equal(t, []database.Column[domain.DelegationField]{database.Col(domain.DelegationFieldCreatedAt), database.Col(domain.DelegationFieldID)}, opts.Pagination.OrderBy.Columns)
		assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
		assert.EqualValues(t, 20, opts.Pagination.Limit)
	})

	for _, tc := range []struct {
		name   string
		filter service.Filter
	}{
		{"active takes a boolean", service.Filter{Field: "active", Operation: "equals", Value: "yes"}},
		{"active takes equals only", service.Filter{Field: "active", Operation: "greater_than", Value: true}},
		{"type takes a known type", service.Filter{Field: "type", Operation: "equals", Value: "client_credentials"}},
		{"an unknown field", service.Filter{Field: "grantor", Operation: "equals", Value: "user_1"}},
		{"a user id is a string", service.Filter{Field: "user_id", Operation: "equals", Value: 3.0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newDelegationService(t, new([]*domain.Event), func(*servicemocks.MockAllStatements) {})
			_, err := svc.Query(t.Context(), service.QueryDelegationsRequest{ProjectID: "proj_1", Filters: []service.Filter{tc.filter}})
			require.ErrorIs(t, err, domain.ErrRequestInvalid())
		})
	}
}

func TestDelegationService_Revoke(t *testing.T) {
	t.Parallel()

	delegation := &domain.Delegation{
		ProjectID: "proj_1", ID: "dlg_1", UserID: "user_1", ClientID: "client_agent", Grantor: "user_1",
		IDPConnectionID: "idp_1", Issuer: "https://issuer.example", RevokedReason: domain.DelegationRevokedReasonAdmin,
	}
	for _, tc := range []struct {
		name       string
		revoked    bool
		err        error
		wantErr    error
		wantEvents int
	}{
		{name: "a live delegation is revoked and recorded", revoked: true, wantEvents: 1},
		{name: "one revoked already is answered as it is, with no event", revoked: false},
		{name: "an unknown one is not found", err: database.NewNoRowFoundError(nil), wantErr: domain.ErrDelegationNotFound()},
		{name: "a domain error is kept", err: domain.ErrUnavailable(), wantErr: domain.ErrUnavailable()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var events []*domain.Event
			svc := newDelegationService(t, &events, func(s *servicemocks.MockAllStatements) {
				s.EXPECT().RevokeDelegation(gomock.Any(), "proj_1", "dlg_1", gomock.Any(), domain.DelegationRevokedReasonAdmin).Return(delegation, tc.revoked, tc.err)
			})

			got, err := svc.Revoke(t.Context(), "proj_1", "dlg_1")

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, events)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, delegation, got)
			require.Len(t, events, tc.wantEvents)
			if tc.wantEvents == 1 {
				ev := events[0]
				assert.Equal(t, domain.EventTypeAuthzDelegationRevoked, ev.EventType)
				assert.Equal(t, "user_1", *ev.UserID, "the user acted for")
				assert.Empty(t, ev.DelegationID, "the envelope keeps the request's own delegation")
				assert.Empty(t, ev.ClientID, "the envelope keeps the request's own client")
				assert.JSONEq(t, `{"reason":"admin_revoked","client_id":"client_agent","grantor":"user_1","issuer":"https://issuer.example","connection_id":"idp_1"}`, string(ev.Payload))
			}
		})
	}
}

// TestDelegationService_QueryActiveFromText pins that the active filter
// takes "true" and "false" as text, as the CLI sends every filter value.
func TestDelegationService_QueryActiveFromText(t *testing.T) {
	t.Parallel()
	for _, value := range []any{"true", "false", true, false} {
		svc := newDelegationService(t, new([]*domain.Event), func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListDelegations(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Delegation]{}, nil)
		})
		_, err := svc.Query(t.Context(), service.QueryDelegationsRequest{
			ProjectID: "proj_1",
			Filters:   []service.Filter{{Field: "active", Operation: "equals", Value: value}},
		})
		require.NoError(t, err, "active = %v", value)
	}
}
