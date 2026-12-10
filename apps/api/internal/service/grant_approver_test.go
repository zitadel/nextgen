package service_test

import (
	"context"
	"encoding/json"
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

const approverAPI = "https://shop.example/mcp"

// expectProjectPrincipal answers a principal that lives in the customer
// project itself, as an approver does.
func expectProjectPrincipal(s *servicemocks.MockAllStatements, kind domain.ResourceKind, id, projectID string) {
	s.EXPECT().GetResourceScope(gomock.Any(), id).Return(&domain.ResourceScope{
		ResourceID: id, ResourceKind: kind, ProjectID: projectID,
	}, nil)
	switch kind {
	case domain.ResourceKindUser:
		s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
			ProjectID: projectID, ID: id, Metadata: domain.UserMetadata{Status: domain.UserStatusActive},
		}, nil)
	case domain.ResourceKindTeam:
		s.EXPECT().GetTeam(gomock.Any(), gomock.Any()).Return(&domain.Team{
			ProjectID: projectID, ID: id, Status: domain.TeamStatusActive,
		}, nil)
	}
}

func TestGrantService_CreateApprover(t *testing.T) {
	t.Parallel()

	const project = "proj_customer"
	created := func(s *servicemocks.MockAllStatements, events *[]*domain.Event) {
		s.EXPECT().CreateAuthzAssignment(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a *domain.AuthzAssignment) error {
				a.ID = "asgn_apv"
				a.CreatedAt = time.Now()
				return nil
			})
		s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, ev *domain.Event) error {
				*events = append(*events, ev)
				return nil
			})
	}

	for _, tc := range []struct {
		name   string
		input  service.CreateGrantInput
		kind   domain.ResourceKind
		target string
		want   domain.AuthzPrincipalType
	}{
		{"a user of the project", service.CreateGrantInput{UserID: "user_ann"}, domain.ResourceKindUser, "user_ann", domain.AuthzPrincipalTypeUser},
		{"a team of the project", service.CreateGrantInput{TeamID: "team_ops"}, domain.ResourceKindTeam, "team_ops", domain.AuthzPrincipalTypeTeam},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var events []*domain.Event
			svc := newMockedGrantService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
				expectClaimedProject(s, project)
				expectProjectPrincipal(s, tc.kind, tc.target, project)
				created(s, &events)
			})
			input := tc.input
			input.ProjectID, input.Relation, input.API = project, "approver", " "+approverAPI+" "
			got, err := svc.Create(t.Context(), input)
			require.NoError(t, err)
			a := got.Assignment
			assert.Equal(t, tc.want, a.PrincipalType)
			assert.Equal(t, tc.target, a.PrincipalID)
			assert.Equal(t, domain.AuthzObjectTypeAPI, a.ObjectType)
			assert.Equal(t, domain.AuthzRelationAPIApprover, a.Relation)
			assert.Equal(t, domain.AuthzScopeKindResource, a.ScopeKind)
			require.NotNil(t, a.ScopeResourceID)
			assert.Equal(t, approverAPI, *a.ScopeResourceID, "the identifier is trimmed")
			assert.Equal(t, approverAPI, service.GrantAPI(a))

			require.Len(t, events, 1)
			assert.Equal(t, domain.EventTypeAuthzGranted, events[0].EventType)
			var payload domain.AuthzGrantedPayload
			require.NoError(t, json.Unmarshal(events[0].Payload, &payload))
			assert.Equal(t, approverAPI, payload.API)
			assert.Equal(t, "approver", payload.Relation)
		})
	}

	t.Run("a platform principal is no approver", func(t *testing.T) {
		t.Parallel()
		svc := newMockedGrantService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, project)
			s.EXPECT().GetResourceScope(gomock.Any(), "user_op").Return(&domain.ResourceScope{
				ResourceID: "user_op", ResourceKind: domain.ResourceKindUser, ProjectID: grantPlatformProjID,
			}, nil)
		})
		_, err := svc.Create(t.Context(), service.CreateGrantInput{
			ProjectID: project, UserID: "user_op", Relation: "approver", API: approverAPI,
		})
		require.ErrorIs(t, err, domain.ErrGrantPrincipalNotFound())
	})

	t.Run("a project user holds no role", func(t *testing.T) {
		t.Parallel()
		svc := newMockedGrantService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, project)
			s.EXPECT().GetResourceScope(gomock.Any(), "user_ann").Return(&domain.ResourceScope{
				ResourceID: "user_ann", ResourceKind: domain.ResourceKindUser, ProjectID: project,
			}, nil)
		})
		_, err := svc.Create(t.Context(), service.CreateGrantInput{
			ProjectID: project, UserID: "user_ann", Relation: "viewer",
		})
		require.ErrorIs(t, err, domain.ErrGrantPrincipalNotFound())
	})

	for name, input := range map[string]service.CreateGrantInput{
		"approver without an api":  {Relation: "approver"},
		"an api on a role":         {Relation: "viewer", API: approverAPI},
		"a relative api":           {Relation: "approver", API: "/mcp"},
		"an api with a fragment":   {Relation: "approver", API: approverAPI + "#x"},
		"an api with a space":      {Relation: "approver", API: "https://shop.example/m cp"},
		"an api over plain http":   {Relation: "approver", API: "http://shop.example/mcp"},
		"an api with a query":      {Relation: "approver", API: approverAPI + "?x=1"},
		"an api not canonical":     {Relation: "approver", API: "https://Shop.example/mcp"},
		"an api past the max size": {Relation: "approver", API: "https://shop.example/" + string(make([]byte, 2048))},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc := newMockedGrantService(t, grantPlatformProjID, func(*servicemocks.MockAllStatements) {})
			input.ProjectID, input.UserID = project, "user_ann"
			_, err := svc.Create(t.Context(), input)
			require.ErrorIs(t, err, domain.ErrGrantInvalid())
		})
	}
}

func TestGrantService_GetApprover(t *testing.T) {
	t.Parallel()

	approver := &domain.AuthzAssignment{
		ID: "asgn_apv", ProjectID: "proj_customer", CatalogID: domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_ann",
		ObjectType: domain.AuthzObjectTypeAPI, Relation: domain.AuthzRelationAPIApprover,
	}
	approver.ApplyScope(domain.NewResourceAssignmentScope(approverAPI))

	t.Run("is managed, and its principal lives in the project", func(t *testing.T) {
		t.Parallel()
		svc := newMockedGrantService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_apv").Return(approver, nil)
			s.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).Return(
				&database.ListResult[*domain.User]{Items: []*domain.User{{ProjectID: "proj_customer", ID: "user_ann"}}}, nil)
		})
		check, homes := recordPrincipalReads(nil)
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_apv", true, check)
		require.NoError(t, err)
		assert.Equal(t, approverAPI, service.GrantAPI(got.Assignment))
		assert.Contains(t, *homes, "proj_customer", "expand reads the project's own users")
	})

	t.Run("another resource-scoped row is not found", func(t *testing.T) {
		t.Parallel()
		other := *approver
		other.ObjectType = domain.AuthzObjectTypeSession
		other.Relation = domain.AuthzRelationSessionReader
		svc := newMockedGrantService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_apv").Return(&other, nil)
		})
		_, err := svc.Get(t.Context(), "proj_customer", "asgn_apv", false, nil)
		require.ErrorIs(t, err, domain.ErrGrantNotFound())
	})
}
