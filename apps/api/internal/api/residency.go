package api

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	slogctx "github.com/veqryn/slog-context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CellPlacement says where this server creates projects in a deployment
// with cells (ADR 104 §11). The zero value is a server without cells
// (`all`), which keeps every project where it runs and takes no residency.
type CellPlacement struct {
	// Self is the cell this server's project paths serve, when it serves a
	// cell's side: it creates a project only when the project's residency is
	// Self, and completes a person's claim on the platform.
	Self string
	// Builtin is the platform's built-in cell, marked among the residencies
	// the platform lists.
	Builtin string
	// Gate says whether Self still takes new projects and which cells do,
	// which an anonymous create asks: no credential brings the platform's
	// list of them. Nil takes every one.
	Gate CellGate
}

// CellGate is what a create asks the platform. TakesNewProjects says whether
// this cell takes new projects: it is active on the platform
// (cphttp.Client.TakesNewProjects). residencies are the cells the
// platform creates new projects in. An error comes with takes true: the
// platform could not say, and the create goes on.
type CellGate interface {
	TakesNewProjects(ctx context.Context) (takes bool, residencies []string, err error)
	// AskAgain asks the platform again about a person whose create its cached
	// answer refuses. A credential it refuses by now is cell.ErrRefused.
	AskAgain(ctx context.Context, req cell.AuthorizeRequest) (*cell.Answer, error)
}

// WithCellPlacement has the handler create projects as a server of a
// deployment with cells does (ADR 104 §11).
func (h *Handler) WithCellPlacement(placement CellPlacement) *Handler {
	h.placement = placement
	return h
}

// ListResidencies lists the cells a project can be created in: the
// platform's active cells, the built-in one marked. A server without a
// platform project has none.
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
		out = append(out, api.Residency{ID: api.ResidencyID(r.CellID), Jurisdiction: r.Jurisdiction, Platform: r.Platform})
	}
	return &api.ListResidenciesResponse{Residencies: out}, nil
}

// createOnCell is CreateProject on a cell (ADR 104 §11). The request names
// the project's residency, signed in or not, and only that cell creates it:
// refuseResidency answers every other request. An anonymous project stays
// unclaimed. A person's is held by the team the create names (ADR 054 §7),
// else their personal team: this cell creates it, then completes the claim
// on the platform. A credential the platform refuses drops the project and
// answers 401. A create that names a team drops it on any failed claim,
// answering the failure, since only this claim attaches the named team;
// without one, any other failure keeps it unclaimed, to be claimed later
// with its secret.
func (h *Handler) createOnCell(ctx context.Context, req *api.CreateProjectRequest, params api.CreateProjectParams) (*domain.Project, bool, error) {
	origins, seedDefaults := apiOriginsToDomain(req.Origins), req.SeedDefaults.Or(true)
	residency, teamID := string(params.Residency.Or("")), string(req.TeamID.Or(""))
	if _, signedIn := projectCreator(ctx); !signedIn {
		if teamID != "" {
			return nil, false, domain.ErrProjectTeamAnonymous()
		}
		if err := h.placement.refuseAnonymous(ctx, residency); err != nil {
			return nil, false, err
		}
		project, err := h.projectService.Create(ctx, req.Name, origins, seedDefaults, requestedLinkTarget(req))
		return project, false, err
	}
	var clientAddress string
	if ua, ok := middleware.UserAgentFromContext(ctx); ok {
		clientAddress = ua.IP
	}
	credential, answer := platformBearerOf(ctx)
	if err := h.placement.admitPerson(ctx, cell.AuthorizeRequest{
		Credential: credential, Endpoint: platformEndpointOf(ctx), ClientAddress: clientAddress,
	}, answer, residency, teamID); err != nil {
		return nil, false, err
	}
	project, err := h.projectService.Create(ctx, req.Name, origins, seedDefaults, requestedLinkTarget(req))
	if err != nil {
		return nil, false, err
	}
	held, err := h.claimService.ClaimCreated(ctx, project, credential, platformEndpointOf(ctx), clientAddress, teamID)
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

// refuseAnonymous refuses a create without a person this cell does not
// serve: a residency refuseResidency refuses, or this cell's own while it
// takes no new projects (a draining or retired cell).
func (p CellPlacement) refuseAnonymous(ctx context.Context, residency string) error {
	takes, residencies := true, []string(nil)
	if p.Gate != nil {
		var err error
		if takes, residencies, err = p.Gate.TakesNewProjects(ctx); err != nil {
			slog.WarnContext(ctx, "the platform could not say which cells take new projects", slogctx.Err(err))
		}
	}
	if err := p.refuseResidency(residency, residencies); err != nil {
		return err
	}
	if !takes {
		return residencyUnknown(residencies)
	}
	return nil
}

// admitPerson is refusePerson on answer, the platform's answer to asked. A
// cached answer does not know a team or a role the person got since, nor a
// cell the platform took in since, so a refusal it leads to is checked once
// more against what the platform says now.
func (p CellPlacement) admitPerson(ctx context.Context, asked cell.AuthorizeRequest, answer *cell.Answer, residency, teamID string) error {
	err := p.refusePerson(answer, residency, teamID)
	if err == nil || answer == nil || !answer.Cached || p.Gate == nil || !errors.Is(err, domain.ErrTeamNotFound()) &&
		!errors.Is(err, domain.ErrTeamAdminRequired()) && !errors.Is(err, domain.ErrProjectResidencyUnknown()) {
		return err
	}
	answer, asking := p.Gate.AskAgain(ctx, asked)
	switch {
	case errors.Is(asking, cell.ErrRefused):
		return domain.ErrAuthUnauthorized(asking)
	case asking != nil:
		return asking
	}
	return p.refusePerson(answer, residency, teamID)
}

// refusePerson refuses a person's create this cell does not serve: a teamID
// the person may not have hold a project, as the platform would refuse it
// (domain.ChooseTeamToHold), whatever the residency, or a residency
// refuseResidency refuses.
func (p CellPlacement) refusePerson(answer *cell.Answer, residency, teamID string) error {
	if answer == nil {
		return p.refuseResidency(residency, nil)
	}
	if teamID != "" {
		if _, err := domain.ChooseTeamToHold(holdableTeams(answer.Principal.Teams), teamID); err != nil {
			return err
		}
	}
	return p.refuseResidency(residency, answer.Residencies)
}

// refuseResidency refuses a create that names no residency, one the platform
// takes no new projects in, or another cell's, which is 421 naming that cell.
// known are the platform's active cells, so not a draining one; empty when
// the platform did not say.
func (p CellPlacement) refuseResidency(residency string, known []string) error {
	switch {
	case residency == "":
		return residencyRequired(known)
	case len(known) > 0 && !slices.Contains(known, residency):
		return residencyUnknown(known)
	case residency != p.Self:
		return domain.ErrResidencyOfAnotherCell(residency)
	}
	return nil
}

// residencyRequired is [domain.ErrProjectResidencyRequired] naming known, the
// residencies the platform offers.
func residencyRequired(known []string) error {
	if len(known) == 0 {
		return domain.ErrProjectResidencyRequired()
	}
	return domain.ErrProjectResidencyRequired().WithMessage("A project is created in the cell its residency names. Send the request again with ?residency= and one of: " + strings.Join(known, ", ") + ".")
}

// residencyUnknown is [domain.ErrProjectResidencyUnknown] naming known, the
// residencies the platform offers.
func residencyUnknown(known []string) error {
	if len(known) == 0 {
		return domain.ErrProjectResidencyUnknown()
	}
	return domain.ErrProjectResidencyUnknown().WithMessage("The residency names no cell a project can be created in. Choose one of: " + strings.Join(known, ", ") + ".")
}

// holdableTeams are the teams of the platform's answer as
// domain.ChooseTeamToHold weighs them.
func holdableTeams(teams []cell.Team) []domain.HoldableTeam {
	out := make([]domain.HoldableTeam, 0, len(teams))
	for _, team := range teams {
		out = append(out, domain.HoldableTeam{ID: team.ID, Admin: team.Admin})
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
