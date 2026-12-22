package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"

	slogctx "github.com/veqryn/slog-context"

	"github.com/zitadel/nextgen/api/client"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CellPlacement says where this server creates projects in a deployment
// with cells (ADR 103 §11). The zero value is a server without cells
// (`all`), which keeps every project where it runs and takes no residency.
type CellPlacement struct {
	// Self is the cell this server's project paths serve, when it serves a
	// cell's side: it creates a project only when the project's residency is
	// Self, and completes a person's claim on the platform.
	Self string
	// Builtin is the platform's built-in cell, the residency of a team that
	// names none, for the residencies the platform lists.
	Builtin string
	// Gate says whether Self still takes new projects, which an anonymous
	// create asks: no credential brings the platform's list of the cells it
	// creates in. Nil takes every one.
	Gate CellGate
}

// CellGate says whether this cell takes new projects: it is active on the
// platform (cphttp.Client.TakesNewProjects). residencies are the cells the
// platform creates new projects in. An error comes with takes true: the
// platform could not say, and the create goes on.
type CellGate interface {
	TakesNewProjects(ctx context.Context) (takes bool, residencies []string, err error)
}

// WithCellPlacement has the handler create projects as a server of a
// deployment with cells does (ADR 103 §11).
func (h *Handler) WithCellPlacement(placement CellPlacement) *Handler {
	h.placement = placement
	return h
}

// ListResidencies lists the cells a project can be created in: the
// platform's active cells, the built-in one marked as the default. A server
// without a platform project has none.
func (h *Handler) ListResidencies(ctx context.Context) (api.ListResidenciesRes, error) {
	out := make([]api.Residency, 0)
	if h.platformProjectID == "" || h.pool == nil {
		return &api.ListResidenciesResponse{Residencies: out}, nil
	}
	residencies, err := service.NewCellService(h.pool, h.platformProjectID).Residencies(ctx, h.placement.Builtin)
	if err != nil {
		return nil, err
	}
	for _, r := range residencies {
		out = append(out, api.Residency{ID: api.ResidencyID(r.CellID), Jurisdiction: r.Jurisdiction, Default: r.Default})
	}
	return &api.ListResidenciesResponse{Residencies: out}, nil
}

// createOnCell is CreateProject on a cell (ADR 103 §11). An anonymous
// project is created here, the cell the client reached, and stays unclaimed.
// A person's project is created in the cell its residency names, or the
// default residency of the team that will hold it: the team the create names
// (ADR 054 §7), else their personal team. Another cell creates nothing: it
// answers a residency the request names 421 naming its cell, and a default
// with [createElsewhere], which CreateProject sends the client on to. This
// cell creates it, then completes the claim on the platform: a credential the
// platform refuses drops the project and answers 401. A create that names a
// team drops it on any failed claim, answering the failure, since only this
// claim attaches the named team; without one, any other failure keeps it
// unclaimed, to be claimed later with its secret.
func (h *Handler) createOnCell(ctx context.Context, req *api.CreateProjectRequest, params api.CreateProjectParams) (*domain.Project, bool, error) {
	origins, seedDefaults := apiOriginsToDomain(req.Origins), req.SeedDefaults.Or(true)
	residency, named := params.Residency.Get()
	teamID := string(req.TeamID.Or(""))
	if _, signedIn := projectCreator(ctx); !signedIn {
		if named {
			return nil, false, domain.ErrProjectResidencyAnonymous()
		}
		if teamID != "" {
			return nil, false, domain.ErrProjectTeamAnonymous()
		}
		if err := h.placement.refuseClosed(ctx); err != nil {
			return nil, false, err
		}
		project, err := h.projectService.Create(ctx, req.Name, origins, seedDefaults)
		return project, false, err
	}
	credential, answer := platformBearerOf(ctx)
	if err := h.placement.refuseElsewhere(answer, string(residency), named, teamID); err != nil {
		return nil, false, err
	}
	project, err := h.projectService.Create(ctx, req.Name, origins, seedDefaults)
	if err != nil {
		return nil, false, err
	}
	var clientAddress string
	if ua, ok := middleware.UserAgentFromContext(ctx); ok {
		clientAddress = ua.IP
	}
	held, err := h.claimService.ClaimCreated(ctx, project, credential, clientAddress, teamID)
	switch {
	case err == nil:
		project.OwningTeamID = held.TeamID
		return project, true, nil
	case errors.Is(err, cell.ErrRefused):
		// The platform does not take the person's credential: nobody would
		// hold the project, and nobody who asked for it may claim it.
		h.dropUnheld(ctx, project.ID, "could not drop a project whose creator the platform refused")
		return nil, false, domain.ErrAuthUnauthorized(err).WithMessage("The platform refused the credential, so the project was not kept. Sign in again.")
	case teamID != "":
		// The platform did not attach the team the person named: it refused
		// the team, which this cell's answer still took (it may be up to
		// platformAnswerFor old), or the claim failed. Either way the person
		// asked for that team, not for an unclaimed project, and a later
		// claim would attach their personal team instead.
		h.dropUnheld(ctx, project.ID, "could not drop a project whose team the platform did not attach")
		return nil, false, err
	default:
		// Kept unclaimed: the answer says so, and its secret claims it later.
		slog.WarnContext(ctx, "a project was created but its claim was not completed on the platform", slog.String("project_id", project.ID), slogctx.Err(err))
		return project, false, nil
	}
}

// dropUnheld deletes a project this cell just created and the platform would
// not have held, logging why when it cannot.
func (h *Handler) dropUnheld(ctx context.Context, projectID, failure string) {
	if err := h.projectService.Delete(context.WithoutCancel(ctx), projectID); err != nil {
		slog.ErrorContext(ctx, failure, slog.String("project_id", projectID), slogctx.Err(err))
	}
}

// refuseClosed refuses an anonymous create while this cell takes no new
// projects (a draining or retired cell). A person's create is held to the
// platform's list of residencies by refuseElsewhere instead.
func (p CellPlacement) refuseClosed(ctx context.Context) error {
	if p.Gate == nil {
		return nil
	}
	takes, residencies, err := p.Gate.TakesNewProjects(ctx)
	if err != nil {
		slog.WarnContext(ctx, "the platform could not say whether this cell takes new projects; creating the project", slogctx.Err(err))
	}
	if takes {
		return nil
	}
	return domain.ErrProjectCellClosed(p.Self, residencies)
}

// refuseElsewhere refuses a person's create this cell does not serve: a
// residency, named, or the default of the team that will hold the project
// (teamID's, from answer.Principal.Teams, else the personal team's,
// answer.Principal.DefaultResidency), that is not one of the cells the
// platform takes new projects in (answer.Residencies: its active cells, so
// not a draining one), or one of another cell. A named one is 421 naming its
// cell: the request said where it goes and still came here, so sending it
// again changes nothing. The team's default is [createElsewhere]: neither the
// client nor the edge could know it. A teamID the person may not have hold a
// project is refused as the platform would refuse it
// (domain.ChooseTeamToHold), whatever the residency.
func (p CellPlacement) refuseElsewhere(answer *cell.Answer, residency string, named bool, teamID string) error {
	target := residency
	if answer != nil {
		defaultResidency := answer.Principal.DefaultResidency
		if teamID != "" {
			team, err := domain.ChooseTeamToHold(holdableTeams(answer.Principal.Teams), teamID)
			if err != nil {
				return err
			}
			defaultResidency = team.DefaultResidency
		}
		if !named {
			target = defaultResidency
		}
		if target != "" && len(answer.Residencies) > 0 && !slices.Contains(answer.Residencies, target) {
			if named {
				return domain.ErrProjectResidencyNotOneOf(answer.Residencies)
			}
			return domain.ErrProjectDefaultResidencyClosed(target, answer.Residencies)
		}
	}
	if target == "" || target == p.Self {
		return nil
	}
	if !named {
		return createElsewhere{cell: target}
	}
	return domain.ErrResidencyOfAnotherCell(target)
}

// createElsewhere is a create that names no residency and belongs in cell, the
// default of the team that will hold the project. CreateProject answers it
// with a redirect, so it never reaches a client as an error.
type createElsewhere struct{ cell string }

func (e createElsewhere) Error() string {
	return "the project is created in the cell " + e.cell + ", its team's default residency"
}

// createQueryKey is the context key of the query a create was sent with.
type createQueryKey struct{}

// withCreateQuery keeps the query of a request for createElsewhereResponse:
// the generated server hands the handler only the parameters the spec names.
func withCreateQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.RawQuery != "" {
			r = r.WithContext(context.WithValue(r.Context(), createQueryKey{}, r.URL.Query()))
		}
		next.ServeHTTP(w, r)
	})
}

// createElsewhereResponse sends the client to the same create with its
// residency named, which the edge routes to that cell (ADR 103 §11). 307 has
// it repeat the POST with its body, and is not kept, since a team's default
// can change. The Location names no host, so the client returns to the
// address it used, with its credential. The request it repeats names a
// residency, so a cell that cannot serve it answers 421 and never redirects.
func createElsewhereResponse(ctx context.Context, cell string) *api.CreateProjectTemporaryRedirect {
	query := url.Values{}
	if sent, ok := ctx.Value(createQueryKey{}).(url.Values); ok {
		query = sent
	}
	query.Set("residency", cell)
	return &api.CreateProjectTemporaryRedirect{Location: client.PathPrefix + "/projects?" + query.Encode()}
}

// holdableTeams are the teams of the platform's answer as
// domain.ChooseTeamToHold weighs them.
func holdableTeams(teams []cell.Team) []domain.HoldableTeam {
	out := make([]domain.HoldableTeam, 0, len(teams))
	for _, team := range teams {
		out = append(out, domain.HoldableTeam{ID: team.ID, Admin: team.Admin, DefaultResidency: team.DefaultResidency})
	}
	return out
}

// platformBearerOf is the bearer a request presented and the platform's
// answer about it, when the platform was asked about it.
func platformBearerOf(ctx context.Context) (string, *cell.Answer) {
	verified := verifiedBearerFromContext(ctx)
	if verified == nil {
		return "", nil
	}
	if verified.platform == nil {
		return verified.raw, nil
	}
	return verified.raw, verified.platform.answer
}
