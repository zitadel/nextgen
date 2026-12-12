package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestMapQueryRoleAssignmentsToService_Expand(t *testing.T) {
	tests := []struct {
		name     string
		expand   []api.RoleAssignmentExpand
		wantIncl bool
	}{
		{"none", nil, false},
		{"principal", []api.RoleAssignmentExpand{api.RoleAssignmentExpandPrincipal}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := mapQueryRoleAssignmentsToService("proj_a", &api.QueryRoleAssignmentsRequest{Expand: tt.expand})
			assert.Equal(t, tt.wantIncl, input.IncludePrincipal)
		})
	}
}

func TestCreateRoleAssignmentInput_Locators(t *testing.T) {
	t.Run("user id", func(t *testing.T) {
		got, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleViewer,
			User: api.NewOptUserLocator(api.UserLocator{
				UserID: api.NewOptUserID("user_1"),
			}),
		})
		require.NoError(t, err)
		assert.Equal(t, "user_1", got.UserID)
		assert.Empty(t, got.Identifier)
		assert.Empty(t, got.TeamID)
	})
	t.Run("user identifier", func(t *testing.T) {
		got, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleAdmin,
			User: api.NewOptUserLocator(api.UserLocator{
				Identifier: api.NewOptString("alice@acme.com"),
			}),
		})
		require.NoError(t, err)
		assert.Equal(t, "alice@acme.com", got.Identifier)
		assert.Empty(t, got.UserID)
	})
	t.Run("team id", func(t *testing.T) {
		got, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleEditor,
			Team: api.NewOptTeamLocator(api.TeamLocator{
				TeamID: api.NewOptTeamID("team_1"),
			}),
		})
		require.NoError(t, err)
		assert.Equal(t, "team_1", got.TeamID)
		assert.Empty(t, got.TeamName)
	})
	t.Run("team name", func(t *testing.T) {
		got, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleAdmin,
			Team: api.NewOptTeamLocator(api.TeamLocator{
				Name: api.NewOptString("Acme AI Admins"),
			}),
		})
		require.NoError(t, err)
		assert.Equal(t, "Acme AI Admins", got.TeamName)
		assert.Empty(t, got.TeamID)
	})
	t.Run("neither user nor team", func(t *testing.T) {
		_, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{Role: api.CreateRoleAssignmentRequestRoleViewer})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
	})
	t.Run("both user and team", func(t *testing.T) {
		_, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleViewer,
			User: api.NewOptUserLocator(api.UserLocator{UserID: api.NewOptUserID("user_1")}),
			Team: api.NewOptTeamLocator(api.TeamLocator{TeamID: api.NewOptTeamID("team_1")}),
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
	})
	t.Run("user both fields", func(t *testing.T) {
		_, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleViewer,
			User: api.NewOptUserLocator(api.UserLocator{
				UserID:     api.NewOptUserID("user_1"),
				Identifier: api.NewOptString("alice@acme.com"),
			}),
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
	})
	t.Run("team both fields", func(t *testing.T) {
		_, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleViewer,
			Team: api.NewOptTeamLocator(api.TeamLocator{
				TeamID: api.NewOptTeamID("team_1"),
				Name:   api.NewOptString("Acme AI Admins"),
			}),
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
	})
	t.Run("empty user locator", func(t *testing.T) {
		_, err := createRoleAssignmentInput("proj_a", &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleViewer,
			User: api.NewOptUserLocator(api.UserLocator{}),
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
	})
}

func TestRoleAssignmentCallerUserID(t *testing.T) {
	t.Parallel()

	t.Run("user session copies principal id", func(t *testing.T) {
		ctx := WithScopeContext(t.Context(), ScopeContext{
			ProjectID:     "proj_platform",
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		})
		assert.Equal(t, "user_alice", roleAssignmentCallerUserID(ctx))
	})
	t.Run("project secret is empty", func(t *testing.T) {
		ctx := WithScopeContext(t.Context(), ScopeContext{
			ProjectID:     "proj_customer",
			PrincipalType: domain.AuthzPrincipalTypeSKProj,
			PrincipalID:   "proj_customer",
		})
		assert.Empty(t, roleAssignmentCallerUserID(ctx))
	})
	t.Run("missing scope is empty", func(t *testing.T) {
		assert.Empty(t, roleAssignmentCallerUserID(t.Context()))
	})
}

func TestRoleAssignmentResponse_UserAndTeam(t *testing.T) {
	asgn := &domain.AuthzAssignment{
		ID:            "asgn_1",
		ProjectID:     "proj_a",
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   "user_1",
		ObjectType:    "project",
		Relation:      "viewer",
	}
	userRef := &domain.UserRef{UserID: "user_1", Identifier: "alice@acme.com", IdentifierProperty: "email"}

	t.Run("ref only when Principal is nil", func(t *testing.T) {
		resp, err := roleAssignmentResponse(&service.RoleAssignment{Assignment: asgn, User: userRef})
		require.NoError(t, err)
		require.True(t, resp.User.IsSet())
		assert.Equal(t, api.UserID("user_1"), resp.User.Value.UserID)
		assert.False(t, resp.User.Value.Schema.IsSet())
		assert.False(t, resp.Team.IsSet())
	})
	t.Run("expand extras on user when Principal is loaded", func(t *testing.T) {
		resp, err := roleAssignmentResponse(&service.RoleAssignment{
			Assignment: asgn,
			User:       userRef,
			Principal: &service.RoleAssignmentPrincipal{
				User: &domain.User{
					ID:        "user_1",
					SchemaURL: "sch_1",
					Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
				},
			},
		})
		require.NoError(t, err)
		require.True(t, resp.User.Value.Schema.IsSet())
		assert.Equal(t, "sch_1", resp.User.Value.Schema.Value)
	})
	t.Run("degraded ref when expand asked but user missing", func(t *testing.T) {
		resp, err := roleAssignmentResponse(&service.RoleAssignment{
			Assignment: asgn,
			User:       &domain.UserRef{UserID: "user_1"},
			Principal:  &service.RoleAssignmentPrincipal{},
		})
		require.NoError(t, err)
		assert.Equal(t, api.UserID("user_1"), resp.User.Value.UserID)
		assert.False(t, resp.User.Value.Schema.IsSet())
	})
	t.Run("nil role assignment", func(t *testing.T) {
		_, err := roleAssignmentResponse(nil)
		require.ErrorIs(t, err, domain.ErrRoleAssignmentNotFound())
	})
}

func TestRoleAssignmentErrorResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  domain.Error
		want int
	}{
		{"invalid", domain.ErrRoleAssignmentInvalid(), http.StatusBadRequest},
		{"not_found", domain.ErrRoleAssignmentNotFound(), http.StatusNotFound},
		{"principal_not_found", domain.ErrRoleAssignmentPrincipalNotFound(), http.StatusNotFound},
		{"already_exists", domain.ErrRoleAssignmentAlreadyExists(), http.StatusConflict},
		{"permission_denied", domain.ErrRoleAssignmentPermissionDenied(), http.StatusForbidden},
		{"project_unclaimed", domain.ErrRoleAssignmentProjectUnclaimed(), http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := roleAssignmentErrorResponse(tt.err); got.StatusCode != tt.want {
				t.Fatalf("roleAssignmentErrorResponse(%q) status = %d, want %d", tt.err.Code, got.StatusCode, tt.want)
			}
		})
	}
}

func TestQueryRoleAssignments_PrincipalExpandCeiling(t *testing.T) {
	params := api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID("proj_customer")}
	expand := &api.QueryRoleAssignmentsRequest{Expand: []api.RoleAssignmentExpand{api.RoleAssignmentExpandPrincipal}}
	userCtx := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_platform",
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   "user_alice",
	})
	secretCtx := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_customer",
		Scope:         []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   "proj_customer",
	})
	customerOnly := map[string]bool{"proj_customer": true}

	t.Run("session user with read on the home project may expand", func(t *testing.T) {
		h := queryRoleAssignmentsHandler(t, map[string]bool{"proj_customer": true, "proj_platform": true}, true, true)
		resp, err := h.QueryRoleAssignments(userCtx, expand, params)
		if err != nil {
			t.Fatalf("user expand: %v", err)
		}
		if _, ok := resp.(*api.QueryRoleAssignmentsResponse); !ok {
			t.Fatalf("got %T, want QueryRoleAssignmentsResponse", resp)
		}
	})

	t.Run("project.write on the protected project does not expand", func(t *testing.T) {
		h := queryRoleAssignmentsHandler(t, customerOnly, false, true)
		_, err := h.QueryRoleAssignments(secretCtx, expand, params)
		assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)
	})

	t.Run("session user without read on the home project does not expand", func(t *testing.T) {
		h := queryRoleAssignmentsHandler(t, customerOnly, false, true)
		_, err := h.QueryRoleAssignments(userCtx, expand, params)
		assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)
	})

	t.Run("session user still needs Check before expand", func(t *testing.T) {
		h := queryRoleAssignmentsHandler(t, nil, true, false)
		_, err := h.QueryRoleAssignments(userCtx, expand, params)
		assertDomainCode(t, err, domain.ErrRoleAssignmentPermissionDenied().Code)
	})

	t.Run("session user without foothold is not found", func(t *testing.T) {
		h := queryRoleAssignmentsHandler(t, nil, false, false)
		_, err := h.QueryRoleAssignments(userCtx, expand, params)
		assertDomainCode(t, err, domain.ErrRoleAssignmentNotFound().Code)
	})
}

// queryRoleAssignmentsHandler answers Check with allowed[project]; a denied Check has
// a foothold when foothold is set.
func queryRoleAssignmentsHandler(t *testing.T, allowed map[string]bool, foothold, expectList bool) Handler {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().ActiveSystemCatalogID(gomock.Any()).Return(domain.SystemCatalogID, nil).AnyTimes()
	stmts.EXPECT().CheckAuthz(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, p domain.AuthzCheckParams) (bool, bool, error) {
			return allowed[p.ProjectID], foothold, nil
		}).AnyTimes()
	if expectList {
		stmts.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(
			&database.ListResult[*domain.AuthzAssignment]{}, nil)
	}
	db := service.NewPool(pool)
	return Handler{
		pool:                  db,
		roleAssignmentService: service.NewRoleAssignmentService(db, nil, "proj_platform"),
	}
}
