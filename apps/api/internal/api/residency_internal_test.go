package api

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// refusal is what a create a cell does not serve is refused with: the code,
// the residencies the message names, and the cell a 421 names.
type refusal struct {
	code   string
	offers string
	cell   string
}

func assertRefused(t *testing.T, want refusal, err error) {
	t.Helper()
	if want == (refusal{}) {
		assert.NoError(t, err)
		return
	}
	de, ok := errors.AsType[domain.Error](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, want.code, de.Code)
	if want.offers != "" {
		assert.Contains(t, de.Message, "one of: "+want.offers+".")
	}
	if want.cell != "" {
		assert.Equal(t, domain.MisdirectedDetails{ServedBy: domain.ServedByCell, CellID: want.cell}, de.Details)
	}
}

// ADR 104 §11: a cell creates a project only when the request names the cell
// as its residency. Nothing chooses one: a request naming none is 400 with
// the residencies to choose from, as is one the platform takes no new
// projects in (a draining cell included). Another cell's is 421 naming it.
func TestCellPlacementTakesOnlyItsOwnResidency(t *testing.T) {
	t.Parallel()
	us1 := CellPlacement{Self: "us1"}
	both := []string{"eu1", "us1"}
	required, unknown := domain.ErrProjectResidencyRequired().Code, domain.ErrProjectResidencyUnknown().Code
	misdirected := domain.ErrCellMisdirected().Code
	for _, tt := range []struct {
		name      string
		residency string
		known     []string
		want      refusal
	}{
		{name: "this cell", residency: "us1", known: both},
		{name: "another cell", residency: "eu1", known: both, want: refusal{code: misdirected, cell: "eu1"}},
		{name: "none", known: both, want: refusal{code: required, offers: "eu1, us1"}},
		{name: "no cell the platform offers", residency: "ap1", known: both, want: refusal{code: unknown, offers: "eu1, us1"}},
		{name: "this cell, which takes no new projects", residency: "us1", known: []string{"eu1"}, want: refusal{code: unknown, offers: "eu1"}},
		{name: "this cell, and the platform did not say", residency: "us1"},
		{name: "another cell, and the platform did not say", residency: "eu1", want: refusal{code: misdirected, cell: "eu1"}},
		{name: "none, and the platform did not say", want: refusal{code: required}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertRefused(t, tt.want, us1.refuseResidency(tt.residency, tt.known))
			assertRefused(t, tt.want, us1.refusePerson(&cell.Answer{Residencies: tt.known}, tt.residency, ""))
			assertRefused(t, tt.want, CellPlacement{Self: "us1", Gate: stubGate{takes: true, residencies: tt.known}}.refuseAnonymous(t.Context(), tt.residency))
		})
	}
}

// stubGate is what the platform says about the cell.
type stubGate struct {
	takes       bool
	residencies []string
	err         error
}

func (g stubGate) TakesNewProjects(context.Context) (bool, []string, error) {
	return g.takes, g.residencies, g.err
}

func (g stubGate) AskAgain(context.Context, cell.AuthorizeRequest) (*cell.Answer, error) {
	return nil, domain.ErrPlatformUnavailable()
}

// An anonymous create brings no answer of the platform's, so the cell asks
// about itself: a cell the platform retired is told nothing but no, and one
// that cannot reach the platform goes on creating in its own residency.
func TestCellPlacementAsksWhetherItTakesAnonymousProjects(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		gate CellGate
		want refusal
	}{
		{name: "no gate"},
		{name: "a retired cell", gate: stubGate{}, want: refusal{code: domain.ErrProjectResidencyUnknown().Code}},
		{name: "the platform cannot be reached", gate: stubGate{takes: true, err: domain.ErrPlatformUnavailable()}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertRefused(t, tt.want, CellPlacement{Self: "us1", Gate: tt.gate}.refuseAnonymous(t.Context(), "us1"))
		})
	}
}

// ADR 054 §7 on a cell: a team the person may not have hold the project is
// refused as the platform would refuse it, before the cell creates anything
// and whatever the residency.
func TestCellPlacementRefusesATeamThePersonDoesNotAdmin(t *testing.T) {
	t.Parallel()
	us1 := CellPlacement{Self: "us1"}
	answer := &cell.Answer{
		Principal: cell.Principal{Teams: []cell.Team{
			{ID: "team_admin", Admin: true},
			{ID: "team_member"},
		}},
		Residencies: []string{"eu1", "us1"},
	}
	for _, tt := range []struct {
		name      string
		teamID    string
		residency string
		want      refusal
	}{
		{name: "a team the person admins", teamID: "team_admin", residency: "us1"},
		{name: "a team the person admins, without a residency", teamID: "team_admin", want: refusal{code: domain.ErrProjectResidencyRequired().Code, offers: "eu1, us1"}},
		{name: "a team the person belongs to without admin", teamID: "team_member", residency: "us1", want: refusal{code: domain.ErrTeamAdminRequired().Code}},
		{name: "a team the person cannot see", teamID: "team_other", residency: "us1", want: refusal{code: domain.ErrTeamNotFound().Code}},
		{name: "a team the person cannot see, without a residency", teamID: "team_other", want: refusal{code: domain.ErrTeamNotFound().Code}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertRefused(t, tt.want, us1.refusePerson(answer, tt.residency, tt.teamID))
		})
	}
}

// A deployment with cells creates no project without a residency, and a
// server without cells takes none.
func TestCreateProjectRefusesAResidencyItCannotTake(t *testing.T) {
	t.Parallel()
	h := &Handler{placement: CellPlacement{Self: "eu1"}}
	_, err := h.CreateProject(t.Context(), &api.CreateProjectRequest{Name: "Acme"}, api.CreateProjectParams{})
	assert.ErrorIs(t, err, domain.ErrProjectResidencyRequired())

	h = &Handler{}
	_, err = h.CreateProject(t.Context(), &api.CreateProjectRequest{Name: "Acme"}, api.CreateProjectParams{Residency: api.NewOptResidencyID("eu1")})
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
			projects.EXPECT().Create(gomock.Any(), "Acme", gomock.Any(), true, gomock.Any()).Return(project, nil)
			claims.EXPECT().ClaimCreated(gomock.Any(), project, "token", cell.EndpointAPI, "", tt.teamID).Return(nil, domain.ErrPlatformUnavailable())
			if tt.dropped {
				projects.EXPECT().Delete(gomock.Any(), project.ID).Return(nil)
			}
			h := &Handler{placement: CellPlacement{Self: "us1"}, projectService: projects, claimService: claims}
			answer := &cell.Answer{
				Principal:   cell.Principal{Teams: []cell.Team{{ID: "team_us_admins", Admin: true}}},
				Residencies: []string{"us1"},
			}
			ctx := WithScopeContext(t.Context(), ScopeContext{PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_1"})
			ctx = withVerifiedBearer(ctx, &verifiedBearer{raw: "token", platform: &platformAuthorization{answer: answer}})
			req := &api.CreateProjectRequest{Name: "Acme"}
			if tt.teamID != "" {
				req.TeamID = api.NewOptTeamID(api.TeamID(tt.teamID))
			}

			created, claimed, err := h.createOnCell(ctx, req, api.CreateProjectParams{Residency: api.NewOptResidencyID("us1")})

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

// stubPlatform answers every question the same and keeps them.
type stubPlatform struct {
	stubGate
	answer *cell.Answer
	err    error
	asked  []cell.AuthorizeRequest
}

func (s *stubPlatform) AskAgain(_ context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	s.asked = append(s.asked, req)
	return s.answer, s.err
}

// A team the person created, or became an admin of, since the cell cached the
// platform's answer can hold a project at once: a refusal a cached answer
// leads to is checked once against the platform's answer now.
func TestAdmitPersonAsksAgainBeforeACachedRefusal(t *testing.T) {
	t.Parallel()
	known := []string{"eu1", "us1"}
	answerWith := func(cached bool, residencies []string, teams ...cell.Team) *cell.Answer {
		return &cell.Answer{Principal: cell.Principal{Teams: teams}, Residencies: residencies, Cached: cached}
	}
	admin, member := cell.Team{ID: "team_new", Admin: true}, cell.Team{ID: "team_new"}
	for _, tt := range []struct {
		name      string
		answer    *cell.Answer
		now       *stubPlatform
		residency string
		want      error
		asked     int
	}{
		{name: "a team created since", answer: answerWith(true, known), now: &stubPlatform{answer: answerWith(false, known, admin)}, residency: "us1", asked: 1},
		{name: "an admin role given since", answer: answerWith(true, known, member), now: &stubPlatform{answer: answerWith(false, known, admin)}, residency: "us1", asked: 1},
		{name: "a cell taken in since", answer: answerWith(true, []string{"eu1"}, admin), now: &stubPlatform{answer: answerWith(false, known, admin)}, residency: "us1", asked: 1},
		{name: "a team that is still unknown", answer: answerWith(true, known), now: &stubPlatform{answer: answerWith(false, known)}, residency: "us1", want: domain.ErrTeamNotFound(), asked: 1},
		{name: "a credential revoked since", answer: answerWith(true, known), now: &stubPlatform{err: cell.ErrRefused}, residency: "us1", want: domain.ErrAuthUnauthorized(nil), asked: 1},
		{name: "a platform that does not answer", answer: answerWith(true, known), now: &stubPlatform{err: domain.ErrPlatformUnavailable()}, residency: "us1", want: domain.ErrPlatformUnavailable(), asked: 1},
		{name: "the platform's own refusal just now", answer: answerWith(false, known), now: &stubPlatform{}, residency: "us1", want: domain.ErrTeamNotFound()},
		{name: "a cached answer that admits", answer: answerWith(true, known, admin), now: &stubPlatform{}, residency: "us1"},
		{name: "a request no newer answer helps", answer: answerWith(true, known, admin), now: &stubPlatform{}, want: domain.ErrProjectResidencyRequired()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			asked := cell.AuthorizeRequest{Credential: "zpat_a", Endpoint: cell.EndpointAPI, ClientAddress: "192.0.2.1"}
			err := CellPlacement{Self: "us1", Gate: tt.now}.admitPerson(t.Context(), asked, tt.answer, tt.residency, "team_new")
			if tt.want == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.want)
			}
			require.Len(t, tt.now.asked, tt.asked)
			if tt.asked > 0 {
				assert.Equal(t, asked, tt.now.asked[0])
			}
		})
	}
}
