package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

type stubProjectService struct {
	created *domain.Project
	// owned records what CreateOwned was asked for: the platform project,
	// the person and the team they named. Nil, CreateOwned is not expected.
	owned *[3]string
}

func (s stubProjectService) Create(context.Context, string, []domain.Origin, bool, *string) (*domain.Project, error) {
	return s.created, nil
}
func (s stubProjectService) CreateOwned(_ context.Context, _ string, _ []domain.Origin, _ bool, platformProjectID, userID, teamID string, _ *string) (*domain.Project, error) {
	if s.owned == nil {
		return nil, domain.ErrInternal(nil).WithMessage("CreateOwned was not expected")
	}
	*s.owned = [3]string{platformProjectID, userID, teamID}
	owned := *s.created
	owned.OwningTeamID = "team_personal"
	if teamID != "" {
		owned.OwningTeamID = teamID
	}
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
func (stubProjectService) ListAuthorized(context.Context, service.ListAuthorizedProjectsRequest) (*service.ListMyProjectsResponse, error) {
	return nil, domain.ErrSessionTokenInvalid()
}
func (stubProjectService) ListEveryProject(context.Context, service.ListAuthorizedProjectsRequest) (*service.ListMyProjectsResponse, error) {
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
		{"team_anonymous", domain.ErrProjectTeamAnonymous(), http.StatusBadRequest},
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

	res, err := h.CreateProject(ctx, &api.CreateProjectRequest{Name: "Acme"}, api.CreateProjectParams{})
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

	var owned [3]string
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

	res, err := h.CreateProject(ctx, &api.CreateProjectRequest{Name: "Acme"}, api.CreateProjectParams{})
	require.NoError(t, err)
	got, ok := res.(*api.CreateProjectResponse)
	require.True(t, ok)
	assert.Equal(t, [3]string{"proj_platform", "user_dev", ""}, owned)
	assert.Equal(t, api.NewOptTeamID("team_personal"), got.TeamID)
	assert.Equal(t, "jwe_proj", got.ProjectSecret)
}

// A person's create that names a team asks for the project owned by that
// team, and answers it as the owner (ADR 054 §7).
func TestCreateProject_ANamedTeamOwnsIt(t *testing.T) {
	ctrl := gomock.NewController(t)
	tokens := servicemocks.NewMockTokenService(ctrl)
	tokens.EXPECT().GenerateJWE(gomock.Any(), gomock.Any()).Return("jwe_proj", nil).Times(2)

	var owned [3]string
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
	})

	res, err := h.CreateProject(ctx, &api.CreateProjectRequest{Name: "Acme", TeamID: api.NewOptTeamID("team_company")}, api.CreateProjectParams{})
	require.NoError(t, err)
	got, ok := res.(*api.CreateProjectResponse)
	require.True(t, ok)
	assert.Equal(t, [3]string{"proj_platform", "user_dev", "team_company"}, owned)
	assert.Equal(t, api.NewOptTeamID("team_company"), got.TeamID)
	assert.True(t, got.Claimed)
}

// Only a person chooses the team: a create without a person's token (no
// credential, or a project secret, which the security handler lets through
// as none) that names one is refused, on a server with cells and without,
// before anything is created.
func TestCreateProject_ATeamWithoutAPersonIsRefused(t *testing.T) {
	t.Parallel()
	req := &api.CreateProjectRequest{Name: "Acme", TeamID: api.NewOptTeamID("team_company")}
	for name, h := range map[string]*Handler{
		"without cells": {projectService: stubProjectService{}},
		"on a cell":     {projectService: stubProjectService{}, placement: CellPlacement{Self: "eu1"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := h.CreateProject(t.Context(), req, api.CreateProjectParams{})
			assert.ErrorIs(t, err, domain.ErrProjectTeamAnonymous())
		})
	}
}

// TestProjectResponseNamesTheResidencyOnlyWithCells: every server mints ids
// that name a cell, and only one of a deployment with cells answers it as the
// project's residency.
func TestProjectResponseNamesTheResidencyOnlyWithCells(t *testing.T) {
	for _, tt := range []struct{ name, self, id, want string }{
		{name: "a cell", self: "us1", id: "proj_us1_01M9A4M28BGASK74HRPCH1KEW2", want: "us1"},
		{name: "a server without cells", id: "proj_us1_01M9A4M28BGASK74HRPCH1KEW2"},
		{name: "the platform project", self: "eu1", id: domain.PlatformProjectID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := (&Handler{}).WithCellPlacement(CellPlacement{Self: tt.self})
			got := h.projectResponse(&domain.Project{ID: tt.id}).Residency
			assert.Equal(t, tt.want, string(got.Value))
			assert.Equal(t, tt.want != "", got.Set)
		})
	}
}

func TestMyProjectResponseIsTheRegistryEntry(t *testing.T) {
	now := time.Now()
	entry := &domain.ProjectRegistryEntry{
		ProjectID:     "proj_local_mine",
		CellID:        "local",
		HoldingTeamID: "team_owner",
		Name:          "Acme",
		Origins:       []domain.Origin{{Pattern: "https://preview.example.com", Kind: domain.OriginKindPreview}},
		CreatedAt:     now.Add(-time.Hour),
		UpdatedAt:     now,
	}
	got := myProjectResponse(entry)
	assert.Equal(t, api.MyProject{
		ID:        "proj_local_mine",
		Name:      "Acme",
		Origins:   []api.ProjectOrigin{{Pattern: "https://preview.example.com", Kind: api.ProjectOriginKindPreview}},
		CreatedAt: now.Add(-time.Hour),
		UpdatedAt: now,
		TeamID:    api.NewNilTeamID("team_owner"),
	}, got)
	entry.HoldingTeamID = ""
	assert.True(t, myProjectResponse(entry).TeamID.IsNull(), "a project no team holds names none")
}
