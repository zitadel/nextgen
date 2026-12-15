package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The membership gate on POST /users/query keys off this, so a field that reads
// like a team but is not a membership must not trip it: lifecycle_owner_team_id
// is a column on the user and carries no membership read (ADR 024).
func TestFiltersOnTeamID(t *testing.T) {
	filter := func(fields ...api.UserFilterField) []api.QueryUsersRequestFilterItem {
		items := make([]api.QueryUsersRequestFilterItem, 0, len(fields))
		for _, field := range fields {
			items = append(items, api.QueryUsersRequestFilterItem{Field: field})
		}
		return items
	}

	tests := []struct {
		name    string
		filters []api.QueryUsersRequestFilterItem
		want    bool
	}{
		{"no filters", nil, false},
		{"unrelated field", filter(api.UserFilterFieldStatus), false},
		{"lifecycle owner is not membership", filter(api.UserFilterFieldLifecycleOwnerTeamID), false},
		{"team id", filter(api.UserFilterFieldTeamID), true},
		{"team id among others", filter(api.UserFilterFieldStatus, api.UserFilterFieldTeamID), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := filtersOnTeamID(tt.filters); got != tt.want {
				t.Fatalf("filtersOnTeamID() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Each expand value drives its own gate and its own storage option, so the two
// must not bleed into each other.
func TestMapQueryUsersToService_Expand(t *testing.T) {
	tests := []struct {
		name          string
		expand        []api.UserExpand
		wantTeams     bool
		wantOwnerTeam bool
	}{
		{"none", nil, false, false},
		{"teams", []api.UserExpand{api.UserExpandTeams}, true, false},
		{"owner team", []api.UserExpand{api.UserExpandLifecycleOwnerTeam}, false, true},
		{"both", []api.UserExpand{api.UserExpandTeams, api.UserExpandLifecycleOwnerTeam}, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := mapQueryUsersToService("proj_a", &api.QueryUsersRequest{Expand: tt.expand})
			if input.IncludeTeams != tt.wantTeams {
				t.Fatalf("IncludeTeams = %v, want %v", input.IncludeTeams, tt.wantTeams)
			}
			if input.IncludeLifecycleOwnerTeam != tt.wantOwnerTeam {
				t.Fatalf("IncludeLifecycleOwnerTeam = %v, want %v", input.IncludeLifecycleOwnerTeam, tt.wantOwnerTeam)
			}
		})
	}
}

func TestQueryUsers_SessionCaller(t *testing.T) {
	userCtx := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_home",
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   "user_alice",
	})

	t.Run("lists credential home", func(t *testing.T) {
		users := &stubQueryUsersService{}
		h := queryUsersHandler(t, true, true, users)
		resp, err := h.QueryUsers(userCtx, &api.QueryUsersRequest{}, api.QueryUsersParams{})
		if err != nil {
			t.Fatalf("session list: %v", err)
		}
		if _, ok := resp.(*api.QueryUsersResponse); !ok {
			t.Fatalf("got %T, want QueryUsersResponse", resp)
		}
		if len(users.listProjectIDs) != 1 || users.listProjectIDs[0] != "proj_home" {
			t.Fatalf("ListUsers projects = %v, want [proj_home]", users.listProjectIDs)
		}
	})

	t.Run("project_id names the target instead of the home project", func(t *testing.T) {
		users := &stubQueryUsersService{}
		h := queryUsersHandler(t, true, true, users)
		_, err := h.QueryUsers(userCtx, &api.QueryUsersRequest{}, api.QueryUsersParams{
			ProjectID: api.NewOptProjectID("proj_target"),
		})
		if err != nil {
			t.Fatalf("session list: %v", err)
		}
		if len(users.listProjectIDs) != 1 || users.listProjectIDs[0] != "proj_target" {
			t.Fatalf("ListUsers projects = %v, want [proj_target]", users.listProjectIDs)
		}
	})

	t.Run("no foothold is not found", func(t *testing.T) {
		users := &stubQueryUsersService{}
		h := queryUsersHandler(t, false, false, users)
		_, err := h.QueryUsers(userCtx, &api.QueryUsersRequest{}, api.QueryUsersParams{})
		assertDomainCode(t, err, domain.ErrUserNotFound().Code)
		if len(users.listProjectIDs) != 0 {
			t.Fatalf("ListUsers must not run before Check, got %v", users.listProjectIDs)
		}
	})

	// #1300 §4: a session mints no scopes, so the list check's resolver answer
	// stands in for them. Project-wide read (Allow) expands and filters.
	t.Run("expand and membership filter pass for a session that reads the project", func(t *testing.T) {
		tests := []struct {
			name string
			req  *api.QueryUsersRequest
		}{
			{"expand teams", &api.QueryUsersRequest{Expand: []api.UserExpand{api.UserExpandTeams}}},
			{"team_id filter", &api.QueryUsersRequest{Filter: []api.QueryUsersRequestFilterItem{{
				Field: api.UserFilterFieldTeamID,
			}}}},
			{"expand owner team", &api.QueryUsersRequest{Expand: []api.UserExpand{api.UserExpandLifecycleOwnerTeam}}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				users := &stubQueryUsersService{}
				h := queryUsersHandler(t, true, true, users)
				if _, err := h.QueryUsers(userCtx, tt.req, api.QueryUsersParams{}); err != nil {
					t.Fatalf("QueryUsers: %v", err)
				}
				if len(users.listProjectIDs) != 1 {
					t.Fatalf("ListUsers must run once, got %v", users.listProjectIDs)
				}
			})
		}
	})

	// A foothold short of project-wide read (Forbidden: a team- or
	// resource-scoped grant) still lists, through the partial filter, but does
	// not expand or filter on team_id: 403 user.permission_denied.
	t.Run("expand and membership filter are refused on a partial foothold", func(t *testing.T) {
		tests := []struct {
			name string
			req  *api.QueryUsersRequest
		}{
			{"expand teams", &api.QueryUsersRequest{Expand: []api.UserExpand{api.UserExpandTeams}}},
			{"team_id filter", &api.QueryUsersRequest{Filter: []api.QueryUsersRequestFilterItem{{
				Field: api.UserFilterFieldTeamID,
			}}}},
			{"expand owner team", &api.QueryUsersRequest{Expand: []api.UserExpand{api.UserExpandLifecycleOwnerTeam}}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				users := &stubQueryUsersService{}
				h := queryUsersHandler(t, false, true, users)
				_, err := h.QueryUsers(userCtx, tt.req, api.QueryUsersParams{})
				assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)
				if len(users.listProjectIDs) != 0 {
					t.Fatalf("ListUsers must not run on a refused expansion, got %v", users.listProjectIDs)
				}
			})
		}
	})
}

// An administrator still reads a user's password state when the release of the
// newest primary deployment is revoked, since a revoked release turns nothing
// off.
func TestGetUserPasswordState_RevokedRelease(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().LookupResourceScopeInProject(gomock.Any(), domain.ResourceKindUser, "proj_1", "user_1").
		Return(&domain.ResourceScope{ResourceID: "user_1", ResourceKind: domain.ResourceKindUser, ProjectID: "proj_1"}, nil)
	stmts.EXPECT().CheckAuthz(gomock.Any(), gomock.Any()).Return(true, true, false, nil)
	stmts.EXPECT().GetProjectByID(gomock.Any(), "proj_1").Return(&domain.Project{ID: "proj_1"}, nil)
	stmts.EXPECT().ListDeployments(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Deployment]{
		Items: []*domain.Deployment{{ID: "dep_1", ProjectID: "proj_1", ReleaseID: "rel_1"}},
	}, nil)
	releases := servicemocks.NewMockReleaseService(ctrl)
	releases.EXPECT().Get(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{ProjectID: "proj_1", ID: "rel_1", RevokedAt: new(time.Now())}, nil)
	db := service.NewPool(pool)
	setAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	h := Handler{
		pool:        db,
		runtime:     service.NewRuntimeResolver(db, releases),
		userService: passwordStateUsers{setAt: setAt},
	}
	ctx := WithScopeContext(t.Context(), ScopeContext{
		ProjectID:     "proj_1",
		Scope:         []string{"project.write"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   "proj_1",
	})

	resp, err := h.GetUserPasswordState(ctx, api.GetUserPasswordStateParams{UserID: "user_1"})
	if err != nil {
		t.Fatalf("GetUserPasswordState: %v", err)
	}
	state, ok := resp.(*api.UserPasswordState)
	if !ok {
		t.Fatalf("GetUserPasswordState() = %T, want *api.UserPasswordState", resp)
	}
	if !state.Enabled || !state.SetAt.Value.Equal(setAt) {
		t.Fatalf("GetUserPasswordState() = %+v, want enabled and set at %s", state, setAt)
	}
}

// A project with no primary deployment refuses a self-service password change,
// whatever Origin the request sent: the change is judged by the primary release,
// and an origin's release is never read for it.
func TestUpdateMyPassword_JudgedByPrimaryDeployment(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().GetProjectByID(gomock.Any(), "proj_1").Return(&domain.Project{ID: "proj_1"}, nil).AnyTimes()
	stmts.EXPECT().ListDeployments(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Deployment]{}, nil).AnyTimes()
	db := service.NewPool(pool)
	h := Handler{
		pool:        db,
		runtime:     service.NewRuntimeResolver(db, servicemocks.NewMockReleaseService(ctrl)),
		userService: passwordStateUsers{},
	}
	origin, err := url.Parse("https://www.acme.example")
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}

	_, err = h.UpdateMyPassword(ownSessionContext(t), &api.UpdateMyPasswordRequest{NewPassword: "the-new-password"}, api.UpdateMyPasswordParams{
		ProjectID: api.NewOptProjectID("proj_1"),
		Origin:    api.NewOptURI(*origin),
	})
	if !errors.Is(err, domain.ErrReleaseNoDefault()) {
		t.Fatalf("UpdateMyPassword() error = %v, want %v", err, domain.ErrReleaseNoDefault())
	}
}

// The own password state is read from the primary deployment too, so a request
// from an origin nothing is deployed to still reads it: the Origin is not gated.
func TestGetMyPasswordState_ReadsPrimaryDeployment(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().GetProjectByID(gomock.Any(), "proj_1").Return(&domain.Project{ID: "proj_1"}, nil).AnyTimes()
	stmts.EXPECT().ListDeployments(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Deployment]{}, nil).AnyTimes()
	db := service.NewPool(pool)
	setAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	h := Handler{
		pool:        db,
		runtime:     service.NewRuntimeResolver(db, servicemocks.NewMockReleaseService(ctrl)),
		userService: passwordStateUsers{setAt: setAt},
	}
	origin, err := url.Parse("https://elsewhere.example")
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}

	resp, err := h.GetMyPasswordState(ownSessionContext(t), api.GetMyPasswordStateParams{
		ProjectID: api.NewOptProjectID("proj_1"),
		Origin:    api.NewOptURI(*origin),
	})
	if err != nil {
		t.Fatalf("GetMyPasswordState: %v", err)
	}
	state, ok := resp.(*api.UserPasswordStateHeaders)
	if !ok {
		t.Fatalf("GetMyPasswordState() = %T, want *api.UserPasswordStateHeaders", resp)
	}
	if !state.Response.Enabled || !state.Response.SetAt.Value.Equal(setAt) {
		t.Fatalf("GetMyPasswordState() = %+v, want enabled and set at %s", state.Response, setAt)
	}
}

// ownSessionContext is a request carrying the session of user_1 in proj_1.
func ownSessionContext(t *testing.T) context.Context {
	t.Helper()
	sid := "sess_own"
	return context.WithValue(t.Context(), sessionTokenKey{}, &domain.Token{
		Type:      domain.TokenTypeSessionToken,
		ProjectID: "proj_1",
		UserID:    "user_1",
		SessionID: &sid,
		TokenID:   "tkn_1",
	})
}

// passwordStateUsers answers the two reads of a password state.
type passwordStateUsers struct {
	service.UserService
	setAt time.Time
}

func (s passwordStateUsers) GetPasswordSetAt(context.Context, service.GetPasswordInput) (*time.Time, error) {
	return &s.setAt, nil
}

func (s passwordStateUsers) PasswordSignInEnabled(context.Context, service.GetPasswordInput) (bool, error) {
	return true, nil
}

func queryUsersHandler(t *testing.T, allowed, foothold bool, users *stubQueryUsersService) Handler {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().CheckAuthz(gomock.Any(), gomock.Any()).Return(allowed, foothold, false, nil).AnyTimes()
	if users == nil {
		users = &stubQueryUsersService{}
	}
	return Handler{
		pool:        service.NewPool(pool),
		userService: users,
	}
}

type stubQueryUsersService struct {
	listProjectIDs []string
}

func (s *stubQueryUsersService) ApplyActions(context.Context, ...service.UserAction) error {
	return errors.New("unexpected ApplyActions")
}
func (s *stubQueryUsersService) CreateUser(context.Context, service.CreateUserInput) (*domain.User, error) {
	return nil, errors.New("unexpected CreateUser")
}
func (s *stubQueryUsersService) DeleteUser(context.Context, service.DeleteUserInput) error {
	return errors.New("unexpected DeleteUser")
}
func (s *stubQueryUsersService) ListUsers(_ context.Context, input service.ListUsersInput) (*service.ListUsersOutput, error) {
	s.listProjectIDs = append(s.listProjectIDs, input.ProjectID)
	return &service.ListUsersOutput{}, nil
}
func (s *stubQueryUsersService) ListPasskeys(context.Context, service.ListPasskeysInput) ([]*domain.UserPasskey, string, error) {
	return nil, "", errors.New("unexpected ListPasskeys")
}
func (s *stubQueryUsersService) ListIdentityLinks(context.Context, service.ListIdentityLinksInput) ([]*domain.IDPIdentityLink, string, error) {
	return nil, "", errors.New("unexpected ListIdentityLinks")
}
func (s *stubQueryUsersService) ListUserTeams(context.Context, service.ListUserTeamsInput) (*service.ListUserTeamsOutput, error) {
	return nil, errors.New("unexpected ListUserTeams")
}
func (s *stubQueryUsersService) GetUserByID(context.Context, service.GetUserInput) (*domain.User, error) {
	return nil, errors.New("unexpected GetUserByID")
}
func (s *stubQueryUsersService) SetPassword(context.Context, service.SetPasswordInput) error {
	return errors.New("unexpected SetPassword")
}
func (s *stubQueryUsersService) GetPasswordSetAt(context.Context, service.GetPasswordInput) (*time.Time, error) {
	return nil, errors.New("unexpected GetPasswordSetAt")
}
func (s *stubQueryUsersService) PasswordSignInEnabled(context.Context, service.GetPasswordInput) (bool, error) {
	return false, errors.New("unexpected PasswordSignInEnabled")
}
func (s *stubQueryUsersService) GetMyUser(context.Context, service.GetMyUserInput) (*domain.User, error) {
	return nil, errors.New("unexpected GetMyUser")
}
func (s *stubQueryUsersService) PatchUser(context.Context, service.PatchUserInput) (*domain.User, error) {
	return nil, errors.New("unexpected PatchUser")
}
func (s *stubQueryUsersService) GetMyUserSchema(context.Context, service.GetMyUserInput) (*domain.JSONSchema, error) {
	return nil, errors.New("unexpected GetMyUserSchema")
}

func (s *stubQueryUsersService) PatchMyUser(context.Context, service.PatchMyUserInput) (*domain.User, error) {
	return nil, errors.New("unexpected PatchMyUser")
}

func (s *stubQueryUsersService) ChangeMyPassword(context.Context, service.ChangeMyPasswordInput) error {
	return errors.New("unexpected ChangeMyPassword")
}

func (s *stubQueryUsersService) SearchUsers(context.Context, service.SearchUsersInput) (*service.SearchUsersOutput, error) {
	return nil, errors.New("unexpected SearchUsers")
}

func (s *stubQueryUsersService) SearchUsersInProjects(context.Context, service.SearchUsersInProjectsInput) (*service.SearchUsersOutput, error) {
	return nil, errors.New("unexpected SearchUsersInProjects")
}

var _ service.UserService = (*stubQueryUsersService)(nil)

// A password change refused because the release turns password sign-in off is
// forbidden, not an internal error, and a wrong current password stays a bad
// request.
func TestUserErrorResponseStatus(t *testing.T) {
	tests := []struct {
		name   string
		err    domain.Error
		status int
	}{
		{"a disabled password is forbidden", domain.ErrUserPasswordDisabled(), http.StatusForbidden},
		{"a wrong current password is a bad request", domain.ErrUserPasswordInvalid(), http.StatusBadRequest},
		{"a stale sign-in is forbidden", domain.ErrUserSignInRequired(), http.StatusForbidden},
		{"the root account is forbidden", domain.ErrUserRootProtected(), http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := userErrorResponse(tt.err).StatusCode; got != tt.status {
				t.Fatalf("userErrorResponse() status = %d, want %d", got, tt.status)
			}
		})
	}
}
