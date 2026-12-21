package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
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

	t.Run("lists the home project", func(t *testing.T) {
		users := &stubQueryUsersService{}
		h := queryUsersHandler(t, true, true, users)
		resp, err := h.QueryUsers(userCtx, &api.QueryUsersRequest{}, api.QueryUsersParams{ProjectID: "proj_home"})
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
			ProjectID: "proj_target",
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
		_, err := h.QueryUsers(userCtx, &api.QueryUsersRequest{}, api.QueryUsersParams{ProjectID: "proj_home"})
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
				if _, err := h.QueryUsers(userCtx, tt.req, api.QueryUsersParams{ProjectID: "proj_home"}); err != nil {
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
				_, err := h.QueryUsers(userCtx, tt.req, api.QueryUsersParams{ProjectID: "proj_home"})
				assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)
				if len(users.listProjectIDs) != 0 {
					t.Fatalf("ListUsers must not run on a refused expansion, got %v", users.listProjectIDs)
				}
			})
		}
	})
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

func (s *stubQueryUsersService) UnlinkMyIdentity(context.Context, service.UnlinkMyIdentityInput) error {
	return errors.New("unexpected UnlinkMyIdentity")
}

func (s *stubQueryUsersService) DeleteMyPasskey(context.Context, service.DeleteMyPasskeyInput) error {
	return errors.New("unexpected DeleteMyPasskey")
}

func (s *stubQueryUsersService) DeletePasskey(context.Context, service.DeletePasskeyInput) error {
	return errors.New("unexpected DeletePasskey")
}

func (s *stubQueryUsersService) RenameMyPasskey(context.Context, service.RenameMyPasskeyInput) (*domain.UserPasskey, error) {
	return nil, errors.New("unexpected RenameMyPasskey")
}

func (s *stubQueryUsersService) SearchUsers(context.Context, service.SearchUsersInput) (*service.SearchUsersOutput, error) {
	return nil, errors.New("unexpected SearchUsers")
}

func (s *stubQueryUsersService) SearchUsersInProjects(context.Context, service.SearchUsersInProjectsInput) (*service.SearchUsersOutput, error) {
	return nil, errors.New("unexpected SearchUsersInProjects")
}

var _ service.UserService = (*stubQueryUsersService)(nil)

// A password state read must answer even when the project's newest primary
// deployment has no release it can use: the read goes on without a release,
// so the sign-in method reads as on.
func TestWithPrimaryRuntime_ReadsWithoutAUsableRelease(t *testing.T) {
	const projectID = "proj_1"
	revokedAt := time.Now()
	tests := []struct {
		name    string
		release *domain.Release
	}{
		{"revoked release", &domain.Release{ID: "rel_1", ProjectID: projectID, RevokedAt: &revokedAt}},
		{"missing release", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, _ := newPrimaryRuntimePool(t, projectID, tt.release)
			h := &Handler{runtime: service.NewRuntimeResolver(service.NewPool(pool))}

			ctx, err := h.withPrimaryRuntime(t.Context(), projectID)
			if err != nil {
				t.Fatalf("withPrimaryRuntime() error = %v, want nil", err)
			}
			if got := service.RuntimeResolutionFromContext(ctx); got != nil {
				t.Fatalf("RuntimeResolutionFromContext() = %v, want nil", got)
			}
		})
	}
}

// newPrimaryRuntimePool is the pool a runtime resolver reads the project's
// newest primary deployment from, which is deployed with release (nil for a
// deployment with none). It returns the statements too, for a test that reads
// more than the deployment.
func newPrimaryRuntimePool(t *testing.T, projectID string, release *domain.Release) (*servicemocks.MockPool, *servicemocks.MockAllStatements) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(
		&domain.Project{ID: projectID},
		&domain.Deployment{ID: "dep_1", ProjectID: projectID, ReleaseID: "rel_1"},
		release,
		nil,
	)
	return pool, statements
}

// selfSessionContext carries the session of userID in projectID, as requireSelf reads it.
func selfSessionContext(projectID, userID string) context.Context {
	sid := "sess_1"
	return context.WithValue(context.Background(), sessionTokenKey{}, &domain.Token{
		Type:      domain.TokenTypeSessionToken,
		ProjectID: projectID,
		SessionID: &sid,
		TokenID:   "tkn_1",
		UserID:    userID,
	})
}

// requireReleasedUnder asserts that the one read recorded ran under releaseID.
func requireReleasedUnder(t *testing.T, resolutions []*service.RuntimeResolution, releaseID string) {
	t.Helper()
	require.Len(t, resolutions, 1)
	require.NotNil(t, resolutions[0])
	require.NotNil(t, resolutions[0].Release)
	assert.Equal(t, releaseID, resolutions[0].Release.ID)
}

// identityLinksUserService records the release each identity link list runs under.
type identityLinksUserService struct {
	stubQueryUsersService
	resolutions []*service.RuntimeResolution
}

func (s *identityLinksUserService) UnlinkMyIdentity(context.Context, service.UnlinkMyIdentityInput) error {
	return errors.New("unexpected UnlinkMyIdentity")
}

func (s *identityLinksUserService) ListIdentityLinks(ctx context.Context, _ service.ListIdentityLinksInput) ([]*domain.IDPIdentityLink, string, error) {
	s.resolutions = append(s.resolutions, service.RuntimeResolutionFromContext(ctx))
	return nil, "", nil
}

// Both identity link lists read under the project's primary release, so the
// names they carry are the ones the live release pins.
func TestIdentityLinkLists_ReadUnderThePrimaryRelease(t *testing.T) {
	t.Parallel()

	const projectID = "proj_1"
	release := &domain.Release{ID: "rel_1", ProjectID: projectID}

	t.Run("ListUserIdentityLinks", func(t *testing.T) {
		t.Parallel()

		pool, statements := newPrimaryRuntimePool(t, projectID, release)
		statements.EXPECT().GetResourceScope(gomock.Any(), "user_1").Return(&domain.ResourceScope{
			ResourceID:   "user_1",
			ResourceKind: domain.ResourceKindUser,
			ProjectID:    projectID,
		}, nil)
		statements.EXPECT().CheckAuthz(gomock.Any(), gomock.Any()).Return(true, true, false, nil).AnyTimes()
		users := &identityLinksUserService{}
		h := &Handler{pool: service.NewPool(pool), runtime: service.NewRuntimeResolver(service.NewPool(pool)), userService: users}
		ctx := WithScopeContext(t.Context(), ScopeContext{
			ProjectID:     projectID,
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		})

		_, err := h.ListUserIdentityLinks(ctx, api.ListUserIdentityLinksParams{ProjectID: projectID, UserID: "user_1"})

		require.NoError(t, err)
		requireReleasedUnder(t, users.resolutions, "rel_1")
	})

	t.Run("ListMyIdentityLinks", func(t *testing.T) {
		t.Parallel()

		pool, _ := newPrimaryRuntimePool(t, projectID, release)
		users := &identityLinksUserService{}
		h := &Handler{runtime: service.NewRuntimeResolver(service.NewPool(pool)), userService: users}

		_, err := h.ListMyIdentityLinks(selfSessionContext(projectID, "user_1"), api.ListMyIdentityLinksParams{ProjectID: projectID})

		require.NoError(t, err)
		requireReleasedUnder(t, users.resolutions, "rel_1")
	})
}

// A passkey change that is refused answers with its own status, not an internal
// error.
func TestUserErrorResponseStatus(t *testing.T) {
	tests := []struct {
		name   string
		err    domain.Error
		status int
	}{
		{"a stale sign-in is forbidden", domain.ErrUserSignInRequired(), http.StatusForbidden},
		{"the root account is forbidden", domain.ErrUserRootProtected(), http.StatusForbidden},
		{"a missing passkey is not found", domain.ErrUserPasskeyNotFound(), http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := userErrorResponse(tt.err).StatusCode; got != tt.status {
				t.Fatalf("userErrorResponse() status = %d, want %d", got, tt.status)
			}
		})
	}
}

// renameUserService keeps the name of each rename it is asked for.
type renameUserService struct {
	service.UserService
	asked []string
}

func (s *renameUserService) RenameMyPasskey(_ context.Context, input service.RenameMyPasskeyInput) (*domain.UserPasskey, error) {
	s.asked = append(s.asked, input.Name)
	return &domain.UserPasskey{}, nil
}

// A rename is held to the passkey name rule: the name it stores has no
// surrounding spaces, and a blank one never reaches the service.
func TestUpdateMyPasskey_HoldsTheNameToTheRule(t *testing.T) {
	t.Parallel()

	sid := "sess_1"
	ctx := context.WithValue(t.Context(), sessionTokenKey{}, &domain.Token{
		Type:      domain.TokenTypeSessionToken,
		ProjectID: "proj_1",
		SessionID: &sid,
		TokenID:   "tkn_1",
		UserID:    "user_1",
	})

	t.Run("a blank name is refused before the service", func(t *testing.T) {
		t.Parallel()
		users := &renameUserService{}

		_, err := (&Handler{userService: users}).UpdateMyPasskey(ctx, &api.UpdateMyPasskeyRequest{Name: "   "}, api.UpdateMyPasskeyParams{})

		require.ErrorIs(t, err, domain.ErrRequestInvalid())
		assert.Empty(t, users.asked)
	})

	t.Run("the name is stored trimmed", func(t *testing.T) {
		t.Parallel()
		users := &renameUserService{}

		_, err := (&Handler{userService: users}).UpdateMyPasskey(ctx, &api.UpdateMyPasskeyRequest{Name: "  Work laptop  "}, api.UpdateMyPasskeyParams{})

		require.NoError(t, err)
		assert.Equal(t, []string{"Work laptop"}, users.asked)
	})
}

// userPasskeyToAPI carries the last-used time of a passkey that has one, and
// leaves it out of a passkey never used.
func TestUserPasskeyToAPI_CarriesLastUsedAt(t *testing.T) {
	t.Parallel()

	used := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("a used passkey carries its last-used time", func(t *testing.T) {
		t.Parallel()

		got := userPasskeyToAPI(&domain.UserPasskey{ID: "upk_1", LastUsedAt: &used})

		assert.True(t, got.LastUsedAt.IsSet())
		assert.Equal(t, used, got.LastUsedAt.Value)
	})

	t.Run("a passkey never used leaves it out", func(t *testing.T) {
		t.Parallel()

		got := userPasskeyToAPI(&domain.UserPasskey{ID: "upk_1"})

		assert.False(t, got.LastUsedAt.IsSet())
	})
}

func (s *stubQueryUsersService) ChangeMyPassword(context.Context, service.ChangeMyPasswordInput) error {
	return errors.New("unexpected ChangeMyPassword")
}

func (s *stubQueryUsersService) UnlinkMyIdentity(context.Context, service.UnlinkMyIdentityInput) error {
	return errors.New("unexpected UnlinkMyIdentity")
}

func (s *stubQueryUsersService) RequireRecentSignIn(context.Context, service.RecentSignInInput) error {
	return errors.New("unexpected RequireRecentSignIn")
}

func (s *stubQueryUsersService) DeleteMyUser(context.Context, service.DeleteMyUserInput) error {
	return errors.New("unexpected DeleteMyUser")
}
