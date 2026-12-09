package api

import (
	"context"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

type stubProjectService struct {
	created *domain.Project
	// owned records what CreateOwned was asked for: the platform project and
	// the person. Nil, CreateOwned is not expected.
	owned *[2]string
}

func (s stubProjectService) Create(context.Context, string, []domain.Origin, bool) (*domain.Project, error) {
	return s.created, nil
}
func (s stubProjectService) CreateOwned(_ context.Context, _ string, _ []domain.Origin, _ bool, platformProjectID, userID string) (*domain.Project, error) {
	if s.owned == nil {
		return nil, domain.ErrInternal(nil).WithMessage("CreateOwned was not expected")
	}
	*s.owned = [2]string{platformProjectID, userID}
	owned := *s.created
	owned.OwningTeamID = "team_personal"
	return &owned, nil
}
func (s stubProjectService) CreateWithID(context.Context, string, string, []domain.Origin, bool) (*domain.Project, error) {
	return s.created, nil
}
func (stubProjectService) Get(context.Context, string, service.ProjectQueryOptions) (*domain.Project, error) {
	return nil, domain.ErrProjectNotFound()
}
func (stubProjectService) DefaultProject(context.Context, string) (*domain.Project, error) {
	return nil, nil
}
func (stubProjectService) Update(context.Context, service.UpdateProjectRequest) (*domain.Project, error) {
	return nil, domain.ErrProjectNotFound()
}
func (stubProjectService) List(context.Context, service.ListProjectsRequest) (*service.ListProjectsResponse, error) {
	return nil, domain.ErrProjectMissingID()
}
func (stubProjectService) ListAuthorized(context.Context, service.ListAuthorizedProjectsRequest) (*service.ListProjectsResponse, error) {
	return nil, domain.ErrSessionTokenInvalid()
}
func (stubProjectService) ListEveryProject(context.Context, service.ListAuthorizedProjectsRequest) (*service.ListProjectsResponse, error) {
	return nil, domain.ErrSessionTokenInvalid()
}
func (stubProjectService) Delete(context.Context, string) error { return nil }
func (stubProjectService) AddOrigin(context.Context, string, domain.Origin) (*domain.Origin, error) {
	return nil, domain.ErrNotImplemented()
}
func (stubProjectService) RemoveOrigin(context.Context, string, string) error {
	return domain.ErrNotImplemented()
}

var _ service.ProjectService = stubProjectService{}

// Every public project error code must map to its documented HTTP status, so a
// handler returning one of these sentinels produces the status the OpenAPI
// contract advertises rather than falling through to 500.
func TestProjectErrorResponse(t *testing.T) {
	tests := []struct {
		name string
		err  domain.Error
		want int
	}{
		{"not_found", domain.ErrProjectNotFound(), http.StatusNotFound},
		{"permission_denied", domain.ErrProjectPermissionDenied(), http.StatusForbidden},
		{"name_invalid", domain.ErrProjectNameInvalid(), http.StatusBadRequest},
		{"missing_id", domain.ErrProjectMissingID(), http.StatusBadRequest},
		{"already_claimed", domain.ErrProjectAlreadyClaimed(), http.StatusConflict},
		{"claim_expired", domain.ErrProjectClaimExpired(), http.StatusGone},
		{"claim_window_expired", domain.ErrProjectClaimWindowExpired(), http.StatusGone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := projectErrorResponse(tt.err); got.StatusCode != tt.want {
				t.Fatalf("projectErrorResponse(%q) status = %d, want %d", tt.err.Code, got.StatusCode, tt.want)
			}
		})
	}
}

func TestCreateProject_StampsActorSlot(t *testing.T) {
	ctrl := gomock.NewController(t)
	tokens := servicemocks.NewMockTokenService(ctrl)
	now := time.Now().UTC()
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Return("jwe_proj", nil)
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Return("jwe_prev", nil)

	h := Handler{
		projectService: stubProjectService{created: &domain.Project{
			ID:        "proj_new",
			Name:      "Acme",
			CreatedAt: now,
		}},
		tokenService: tokens,
	}
	ctx := audit.WithActorSlot(t.Context())
	ctx = middleware.WithRequestIDContext(ctx, "req_create")

	res, err := h.CreateProject(ctx, &api.CreateProjectRequest{Name: "Acme"})
	require.NoError(t, err)
	got, ok := res.(*api.CreateProjectResponse)
	require.True(t, ok)
	assert.Equal(t, "proj_new", got.ID)

	slot, ok := audit.ActorSlotFromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, "proj_new", slot.ProjectID)
	require.NotNil(t, slot.RequestID)
	assert.Equal(t, "req_create", *slot.RequestID)
	assert.False(t, slot.Authenticated)
	assert.False(t, got.TeamID.IsSet(), "a project created without a credential has no owning team")
}

// A person's token creates the project under their personal team in the
// platform project (ADR 094 §5): the handler asks for an owned project for
// the token's principal and answers the team that owns it.
func TestCreateProject_APersonsTokenOwnsIt(t *testing.T) {
	ctrl := gomock.NewController(t)
	tokens := servicemocks.NewMockTokenService(ctrl)
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Return("jwe_proj", nil)
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Return("jwe_prev", nil)

	var owned [2]string
	h := Handler{
		projectService: stubProjectService{
			created: &domain.Project{ID: "proj_new", Name: "Acme", CreatedAt: time.Now().UTC()},
			owned:   &owned,
		},
		tokenService:      tokens,
		platformProjectID: "proj_platform",
	}
	ctx := WithScopeContext(audit.WithActorSlot(t.Context()), ScopeContext{
		ProjectID:     "proj_platform",
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   "user_dev",
		Ceiling:       []string{"project.write"},
		Limited:       true,
	})

	res, err := h.CreateProject(ctx, &api.CreateProjectRequest{Name: "Acme"})
	require.NoError(t, err)
	got, ok := res.(*api.CreateProjectResponse)
	require.True(t, ok)
	assert.Equal(t, [2]string{"proj_platform", "user_dev"}, owned)
	assert.Equal(t, api.NewOptTeamID("team_personal"), got.TeamID)
	assert.Equal(t, "jwe_proj", got.ProjectSecret)
}

// TestACellCreatesAProjectOnlyForTheControlPlane: a cell's API creates a
// project only on the control plane's signed create, also for a call that no
// router stands in front of (an MCP tool call with a project secret, which
// the security handler takes as no credential).
func TestACellCreatesAProjectOnlyForTheControlPlane(t *testing.T) {
	rt := cell.New(cell.Config{Self: "eu1", Secret: []byte("hop-secret")})
	_, err := NewSecurityHandler(nil).WithCell(rt).HandleOAuth2(t.Context(), api.CreateProjectOperation, api.OAuth2{Token: "zsk_proj_mine.a.b.c.d.e"})
	require.ErrorIs(t, err, ogenerrors.ErrSkipServerSecurity)

	h := Handler{projectService: stubProjectService{created: &domain.Project{ID: "proj_ghost", Name: "ghost"}}, cell: rt}
	_, err = h.CreateProject(t.Context(), &api.CreateProjectRequest{Name: "ghost"})
	assert.ErrorIs(t, err, domain.ErrProjectCellForbidden())
}

// TestProjectDetailResponseCarriesProjectResponse keeps the two project bodies
// in step: every field projectResponse sets must reach projectDetailResponse
// with the same value, so a field added to one cannot be left out of the
// other. The fixture fills every field, which the first check enforces.
func TestProjectDetailResponseCarriesProjectResponse(t *testing.T) {
	now := time.Now()
	project := &domain.Project{
		ID:        "proj_detail",
		Name:      "Acme",
		Origins:   []domain.Origin{{Pattern: "https://preview.example.com", Kind: domain.OriginKindPreview}},
		CreatedAt: now.Add(-time.Hour),
		UpdatedAt: now,
		PasswordHashPolicy: &domain.PasswordHashPolicy{
			Algorithm: "bcrypt",
			Params:    map[string]any{"cost": float64(10)},
		},
	}
	h := &Handler{residencyOf: func(context.Context, string) api.OptResidencyID { return api.NewOptResidencyID("eu") }}
	base := reflect.ValueOf(*h.projectResponse(context.Background(), project))
	project.OwningTeamID = "team_owner"
	detail := reflect.ValueOf(*h.projectDetailResponse(context.Background(), project))
	for i := range base.NumField() {
		name := base.Type().Field(i).Name
		require.False(t, base.Field(i).IsZero(), "the fixture must set %s so the comparison covers it", name)
		got := detail.FieldByName(name)
		require.True(t, got.IsValid(), "ProjectDetailResponse has no field %s", name)
		assert.Equal(t, base.Field(i).Interface(), got.Interface(), "projectDetailResponse must copy %s", name)
	}
	assert.Equal(t, api.NewNilTeamID("team_owner"), detail.FieldByName("OwningTeamID").Interface())
	project.OwningTeamID = ""
	assert.True(t, h.projectDetailResponse(context.Background(), project).OwningTeamID.IsNull(), "no owning team is null")
}
