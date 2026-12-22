package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// ADR 103 §11: a cell creates a person's project only when its residency,
// named or their team's default, is the cell's own. Another cell's is 421
// naming it when named, and a redirect there when it is the default; one the
// platform does not offer (a draining cell included) is 400.
func TestCellPlacementRefusesWhatAnotherCellCreates(t *testing.T) {
	t.Parallel()
	us1 := CellPlacement{Self: "us1"}
	answer := func(defaultResidency string) *cell.Answer {
		return &cell.Answer{Principal: cell.Principal{DefaultResidency: defaultResidency}, Residencies: []string{"eu1", "us1"}}
	}
	tests := []struct {
		name      string
		answer    *cell.Answer
		residency string
		named     bool
		wantCell  string
		// wantElsewhere is the cell the create is redirected to.
		wantElsewhere string
		wantCode      string
		// wantNamed is what the refusal names, "eu1, us1" when empty.
		wantNamed string
	}{
		{name: "named, this cell", answer: answer("eu1"), residency: "us1", named: true},
		{name: "named, another cell", answer: answer("us1"), residency: "eu1", named: true, wantCell: "eu1"},
		{name: "named, no cell the platform offers", answer: answer("us1"), residency: "ap1", named: true, wantCode: domain.ErrProjectResidencyUnknown().Code},
		{name: "the team's default, this cell", answer: answer("us1")},
		{name: "the team's default, another cell", answer: answer("eu1"), wantElsewhere: "eu1"},
		{
			name:      "the team's default, a cell that takes no new projects",
			answer:    &cell.Answer{Principal: cell.Principal{DefaultResidency: "us1"}, Residencies: []string{"eu1"}},
			wantCode:  domain.ErrProjectResidencyUnknown().Code,
			wantNamed: "us1, takes no new projects. Name one of eu1",
		},
		{
			name:      "named, a cell that takes no new projects",
			answer:    &cell.Answer{Principal: cell.Principal{DefaultResidency: "eu1"}, Residencies: []string{"eu1"}},
			residency: "us1", named: true,
			wantCode:  domain.ErrProjectResidencyUnknown().Code,
			wantNamed: "Choose one of: eu1.",
		},
		{name: "no answer about where the person creates", answer: nil},
		{name: "no answer, named another cell", answer: nil, residency: "eu1", named: true, wantCell: "eu1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := us1.refuseElsewhere(tt.answer, tt.residency, tt.named, "")
			switch {
			case tt.wantCell != "":
				require.ErrorIs(t, err, domain.ErrCellMisdirected())
				de, ok := err.(domain.Error)
				require.True(t, ok)
				assert.Equal(t, domain.MisdirectedDetails{ServedBy: domain.ServedByCell, CellID: tt.wantCell}, de.Details)
			case tt.wantElsewhere != "":
				assert.Equal(t, createElsewhere{cell: tt.wantElsewhere}, err)
			case tt.wantCode != "":
				de, ok := err.(domain.Error)
				require.True(t, ok, "%v", err)
				assert.Equal(t, tt.wantCode, de.Code)
				named := tt.wantNamed
				if named == "" {
					named = "eu1, us1"
				}
				assert.Contains(t, de.Message, named, "the refusal names the residencies offered")
			default:
				assert.NoError(t, err)
			}
		})
	}
}

// ADR 054 §7 on a cell: a create that names a team goes to that team's
// default residency (the platform answers it already resolved, the built-in
// cell for a team that names none), a named residency wins over it, and a
// team the person may not have hold the project is refused as the platform
// would refuse it, before the cell creates anything or redirects.
func TestCellPlacementFollowsTheNamedTeam(t *testing.T) {
	t.Parallel()
	us1 := CellPlacement{Self: "us1"}
	answer := &cell.Answer{
		Principal: cell.Principal{
			DefaultResidency: "eu1",
			Teams: []cell.Team{
				{ID: "team_us_admins", Admin: true, DefaultResidency: "us1"},
				{ID: "team_eu", Admin: true, DefaultResidency: "eu1"},
				{ID: "team_member", DefaultResidency: "us1"},
			},
		},
		Residencies: []string{"eu1", "us1"},
	}
	tests := []struct {
		name      string
		teamID    string
		residency string
		// wantElsewhere is the cell the create is redirected to.
		wantElsewhere string
		wantErr       error
	}{
		{name: "the team's default, this cell, though the personal team's is another", teamID: "team_us_admins"},
		{name: "the team's default, another cell", teamID: "team_eu", wantElsewhere: "eu1"},
		{name: "a named residency wins over the team's default", teamID: "team_eu", residency: "us1"},
		{name: "a team the person belongs to without admin", teamID: "team_member", wantErr: domain.ErrTeamAdminRequired()},
		{name: "a team the person cannot see", teamID: "team_other", wantErr: domain.ErrTeamNotFound()},
		{name: "a team the person cannot see, with a residency", teamID: "team_other", residency: "us1", wantErr: domain.ErrTeamNotFound()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := us1.refuseElsewhere(answer, tt.residency, tt.residency != "", tt.teamID)
			switch {
			case tt.wantErr != nil:
				assert.ErrorIs(t, err, tt.wantErr)
			case tt.wantElsewhere != "":
				assert.Equal(t, createElsewhere{cell: tt.wantElsewhere}, err)
			default:
				assert.NoError(t, err)
			}
		})
	}
}

// The redirect of a create repeats its request, with the residency named: its
// path under the API's prefix, no host, and the rest of its query.
func TestARedirectedCreateKeepsItsQuery(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]string{
		"":                        "/api/v1/projects?residency=us1",
		"?trace=a%26b&trace=c%20": "/api/v1/projects?residency=us1&trace=a%26b&trace=c+",
	} {
		var location string
		withCreateQuery(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			location = createElsewhereResponse(r.Context(), "us1").Location
		})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/projects"+query, nil))
		assert.Equal(t, want, location)
	}
}

// A residency is a person's choice in a deployment with cells: an anonymous
// create names none, and a server without cells takes none.
func TestCreateProjectRefusesAResidencyItCannotTake(t *testing.T) {
	t.Parallel()
	params := api.CreateProjectParams{Residency: api.NewOptResidencyID("eu1")}

	h := &Handler{placement: CellPlacement{Self: "eu1"}}
	_, err := h.CreateProject(t.Context(), &api.CreateProjectRequest{Name: "Acme"}, params)
	assert.ErrorIs(t, err, domain.ErrProjectResidencyAnonymous())

	h = &Handler{}
	_, err = h.CreateProject(t.Context(), &api.CreateProjectRequest{Name: "Acme"}, params)
	assert.ErrorIs(t, err, domain.ErrProjectResidencyUnsupported())
}

// A server without a platform project offers no residency.
func TestListResidenciesWithoutAPlatform(t *testing.T) {
	t.Parallel()
	res, err := (&Handler{}).ListResidencies(t.Context())
	require.NoError(t, err)
	assert.Equal(t, &api.ListResidenciesResponse{Residencies: []api.Residency{}}, res)
}

// A search across projects reads only the projects of the server's own cell:
// another cell's are named for the caller to search at their own paths.
// A server without cells holds every project it lists.
func TestOfAnotherCell(t *testing.T) {
	t.Parallel()
	platform := &Handler{placement: CellPlacement{Self: "eu1", Builtin: "eu1"}}
	assert.False(t, platform.ofAnotherCell("proj_eu1_01KAAAAAAAAAAAAAAAAAAAAAAA"), "the built-in cell's project")
	assert.True(t, platform.ofAnotherCell("proj_us1_01KAAAAAAAAAAAAAAAAAAAAAAA"), "another cell's project")
	assert.False(t, platform.ofAnotherCell(domain.PlatformProjectID), "the platform project")
	assert.False(t, platform.ofAnotherCell("proj_01KAAAAAAAAAAAAAAAAAAAAAAA"), "a project from before cells")

	all := &Handler{}
	assert.False(t, all.ofAnotherCell("proj_us1_01KAAAAAAAAAAAAAAAAAAAAAAA"), "a server without cells")
}

// ADR 054 §7: only the create's own claim attaches the team it names, so a
// cell whose claim fails for any reason drops a project created for a named
// team and answers the failure; a later claim would attach the personal team.
// Without a team, a claim the platform could not complete keeps the project
// unclaimed, to be claimed with its secret.
func TestCreateOnCellWhenTheClaimFails(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		teamID  string
		dropped bool
	}{
		{name: "a named team drops the project", teamID: "team_us_admins", dropped: true},
		{name: "the personal team keeps it unclaimed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			projects := servicemocks.NewMockProjectService(ctrl)
			claims := servicemocks.NewMockClaimService(ctrl)
			project := &domain.Project{ID: "proj_us1_new"}
			projects.EXPECT().Create(gomock.Any(), "Acme", gomock.Any(), true).Return(project, nil)
			claims.EXPECT().ClaimCreated(gomock.Any(), project, "token", "", tt.teamID).Return(nil, domain.ErrPlatformUnavailable())
			if tt.dropped {
				projects.EXPECT().Delete(gomock.Any(), project.ID).Return(nil)
			}
			h := &Handler{placement: CellPlacement{Self: "us1"}, projectService: projects, claimService: claims}
			answer := &cell.Answer{
				Principal: cell.Principal{
					DefaultResidency: "us1",
					Teams:            []cell.Team{{ID: "team_us_admins", Admin: true, DefaultResidency: "us1"}},
				},
				Residencies: []string{"us1"},
			}
			ctx := WithScopeContext(t.Context(), ScopeContext{PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_1"})
			ctx = withVerifiedBearer(ctx, &verifiedBearer{raw: "token", platform: &platformAuthorization{answer: answer}})
			req := &api.CreateProjectRequest{Name: "Acme"}
			if tt.teamID != "" {
				req.TeamID = api.NewOptTeamID(api.TeamID(tt.teamID))
			}

			created, claimed, err := h.createOnCell(ctx, req, api.CreateProjectParams{})

			assert.False(t, claimed)
			if tt.dropped {
				assert.ErrorIs(t, err, domain.ErrPlatformUnavailable())
				assert.Nil(t, created)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, project, created)
		})
	}
}
