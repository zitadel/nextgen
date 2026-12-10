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

// newTrustedIssuerService runs the service over statements whose
// transaction calls through, recording every event.
func newTrustedIssuerService(t *testing.T, events *[]*domain.Event, setup func(*servicemocks.MockAllStatements)) *service.TrustedIssuerService {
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
	return service.NewTrustedIssuerService(service.NewPool(pool))
}

func TestTrustedIssuerService_Set(t *testing.T) {
	t.Parallel()

	const (
		issuerA = "https://issuer-a.example"
		issuerB = "https://issuer-b.example"
	)
	trusted := func(issuer string, enabled bool) *domain.TeamTrustedIssuer {
		return &domain.TeamTrustedIssuer{ProjectID: "proj_1", TeamID: "team_1", Issuer: issuer, Enabled: enabled}
	}
	lock := func(s *servicemocks.MockAllStatements) *servicemocks.MockAllStatementsLockTeamTrustedIssuerCall {
		return s.EXPECT().LockTeamTrustedIssuer(gomock.Any(), "proj_1", "team_1").Return(nil)
	}
	existing := func(s *servicemocks.MockAllStatements, row *domain.TeamTrustedIssuer) *servicemocks.MockAllStatementsGetTeamTrustedIssuerCall {
		if row == nil {
			return s.EXPECT().GetTeamTrustedIssuer(gomock.Any(), "proj_1", "team_1").Return(nil, database.NewNoRowFoundError(nil))
		}
		return s.EXPECT().GetTeamTrustedIssuer(gomock.Any(), "proj_1", "team_1").Return(row, nil)
	}
	put := func(s *servicemocks.MockAllStatements, issuer string, enabled bool) *servicemocks.MockAllStatementsPutTeamTrustedIssuerCall {
		return s.EXPECT().PutTeamTrustedIssuer(gomock.Any(), gomock.Cond(func(x any) bool {
			row, ok := x.(*domain.TeamTrustedIssuer)
			return ok && row.Issuer == issuer && row.Enabled == enabled
		})).Return(nil)
	}
	revokes := func(s *servicemocks.MockAllStatements, ids ...string) *servicemocks.MockAllStatementsRevokeTeamDelegationsCall {
		var revoked []*domain.Delegation
		for _, id := range ids {
			revoked = append(revoked, &domain.Delegation{
				ProjectID: "proj_1", ID: id, UserID: "user_" + id, ClientID: "client_agent", Grantor: "user_" + id,
				TeamID: "team_1", Issuer: issuerA, RevokedReason: domain.DelegationRevokedReasonIssuerDisabled,
			})
		}
		return s.EXPECT().RevokeTeamDelegations(gomock.Any(), "proj_1", "team_1", "", gomock.Any(), domain.DelegationRevokedReasonIssuerDisabled).Return(revoked, nil)
	}
	type event struct{ eventType, entityID, payload string }
	updated := func(payload string) event { return event{"team.trusted_issuer.updated", "team_1", payload} }
	revoked := func(id string) event {
		return event{"authz.delegation.revoked", id, `{"reason":"issuer_disabled","client_id":"client_agent","grantor":"user_` + id + `","issuer":"` + issuerA + `","team_id":"team_1"}`}
	}

	tests := []struct {
		name       string
		issuer     string
		enabled    bool
		setup      func(*servicemocks.MockAllStatements)
		wantErr    error
		wantEvents []event
	}{
		{
			name: "a first issuer is written", issuer: issuerA, enabled: true,
			setup: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(lock(s), existing(s, nil), put(s, issuerA, true))
			},
			wantEvents: []event{updated(`{"issuer":"` + issuerA + `","enabled":true}`)},
		},
		{
			name: "an unchanged issuer writes nothing and records nothing", issuer: issuerA, enabled: true,
			setup: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(lock(s), existing(s, trusted(issuerA, true)))
			},
		},
		{
			name: "turning the issuer off revokes the team's delegations", issuer: issuerA, enabled: false,
			setup: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(lock(s), existing(s, trusted(issuerA, true)), put(s, issuerA, false), revokes(s, "dlg_1", "dlg_2"))
			},
			wantEvents: []event{revoked("dlg_1"), revoked("dlg_2"), updated(`{"issuer":"` + issuerA + `","enabled":false,"previous_issuer":"` + issuerA + `"}`)},
		},
		{
			name: "replacing the issuer revokes the team's delegations", issuer: issuerB, enabled: true,
			setup: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(lock(s), existing(s, trusted(issuerA, true)), put(s, issuerB, true), revokes(s, "dlg_1"))
			},
			wantEvents: []event{revoked("dlg_1"), updated(`{"issuer":"` + issuerB + `","enabled":true,"previous_issuer":"` + issuerA + `"}`)},
		},
		{
			name: "turning an issuer that was off back on revokes nothing", issuer: issuerA, enabled: true,
			setup: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(lock(s), existing(s, trusted(issuerA, false)), put(s, issuerA, true))
			},
			wantEvents: []event{updated(`{"issuer":"` + issuerA + `","enabled":true,"previous_issuer":"` + issuerA + `"}`)},
		},
		{
			name: "an issuer another team has enabled is taken", issuer: issuerA, enabled: true,
			setup: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(lock(s), existing(s, nil),
					s.EXPECT().PutTeamTrustedIssuer(gomock.Any(), gomock.Any()).Return(database.NewUniqueError("team_trusted_issuers", "uq_team_trusted_issuers_issuer", nil)))
			},
			wantErr: domain.ErrTeamTrustedIssuerTaken(),
		},
		{
			name: "a team that is not active is not found", issuer: issuerA, enabled: true,
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().LockTeamTrustedIssuer(gomock.Any(), "proj_1", "team_1").Return(database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrTeamNotFound(),
		},
		{
			name: "an issuer that is no https URL is refused before storage", issuer: "http://issuer.example", enabled: true,
			setup:   func(*servicemocks.MockAllStatements) {},
			wantErr: domain.ErrTeamTrustedIssuerInvalid(nil),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var events []*domain.Event
			svc := newTrustedIssuerService(t, &events, tc.setup)

			got, err := svc.Set(t.Context(), service.SetTeamTrustedIssuerInput{ProjectID: "proj_1", TeamID: "team_1", Issuer: tc.issuer, Enabled: tc.enabled})

			var recorded []event
			for _, ev := range events {
				recorded = append(recorded, event{string(ev.EventType), *ev.EntityID, string(ev.Payload)})
			}
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.issuer, got.Issuer)
			assert.Equal(t, tc.enabled, got.Enabled)
			assert.Equal(t, tc.wantEvents, recorded)
		})
	}
}
