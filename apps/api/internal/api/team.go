package api

import (
	"context"
	"errors"
	"net/http"
	"slices"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Handler) CreateTeam(ctx context.Context, req *api.CreateTeamRequest, params api.CreateTeamParams) (r api.CreateTeamRes, _ error) {
	input := service.CreateTeamInput{
		ProjectID: string(params.ProjectID),
		Name:      req.Name,
	}
	if err := h.requireProjectAccess(ctx, input.ProjectID, teamAccess, opWrite); err != nil {
		// A person signed in to the platform creates a team of it without a
		// role there, and becomes its first member and admin
		// (platform_team.go).
		// Without a foothold in the platform project yet, the refusal reads
		// as the project's miss; the platform project exists either way.
		person, ok := h.platformPerson(ctx, input.ProjectID)
		refused := errors.Is(err, teamAccess.denied()) || errors.Is(err, domain.ErrTeamProjectNotFound())
		if !ok || !refused {
			return nil, err
		}
		// The service counts the person's teams in the transaction that
		// creates this one, so concurrent creates cannot pass the limit.
		input.FirstAdmin = person
		input.TeamLimit = domain.PlatformTeamsPerPerson
	}
	if h.platformHomed(input.ProjectID) {
		if err := refuseReservedTeamName(input.Name); err != nil {
			return nil, err
		}
	}
	team, err := h.teamService.Create(ctx, input)
	if err != nil {
		return nil, err
	}
	return teamResponse(team), nil
}

// requireTeamRead gates reading a team: the project's roles, or, on the
// platform, an active membership of the team (orPlatformTeamMember). Reading
// a member's role on the team asks the same, so whoever reads the team reads
// its roles too.
func (h *Handler) requireTeamRead(ctx context.Context, teamID string) (string, error) {
	projectID, err := h.requireResourceAccess(ctx, teamID, teamAccess, opRead)
	if err == nil {
		return projectID, nil
	}
	return h.orPlatformTeamMember(ctx, teamID, err)
}

func (h *Handler) GetTeam(ctx context.Context, params api.GetTeamParams) (api.GetTeamRes, error) {
	projectID, err := h.requireTeamRead(ctx, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	team, err := h.teamService.Get(ctx, projectID, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	return teamResponse(team), nil
}

func (h *Handler) UpdateTeam(ctx context.Context, req *api.UpdateTeamRequest, params api.UpdateTeamParams) (api.UpdateTeamRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.TeamID), teamAccess, opWrite)
	if err != nil {
		return nil, err
	}
	if name, ok := req.Name.Get(); ok && h.platformHomed(projectID) {
		if err := refuseReservedTeamName(name); err != nil {
			return nil, err
		}
	}
	input := service.UpdateTeamInput{
		ProjectID: projectID,
		TeamID:    string(params.TeamID),
	}
	if name, ok := req.Name.Get(); ok {
		input.Name = &name
	}
	if req.DefaultResidency.IsSet() {
		residency, err := h.teamDefaultResidency(ctx, projectID, req.DefaultResidency)
		if err != nil {
			return nil, err
		}
		input.DefaultResidency = &residency
	}
	team, err := h.teamService.Update(ctx, input)
	if err != nil {
		return nil, err
	}
	return teamResponse(team), nil
}

func (h *Handler) DeactivateTeam(ctx context.Context, params api.DeactivateTeamParams) (api.DeactivateTeamRes, error) {
	projectID, err := h.requireTeamDelete(ctx, string(params.TeamID))
	if err != nil {
		if errors.Is(err, errResourceGone) {
			return &api.DeactivateTeamNoContent{}, nil
		}
		return nil, err
	}
	// Deactivating a team ends what its members hold through it (ADR 094 §7).
	if err := h.requireTeamDeactivation(ctx, projectID, string(params.TeamID)); err != nil {
		return nil, err
	}
	if err := h.refusePersonalTeamDeactivation(ctx, projectID, string(params.TeamID)); err != nil {
		return nil, err
	}
	if err := h.teamService.Delete(ctx, projectID, string(params.TeamID)); err != nil {
		return nil, err
	}
	return &api.DeactivateTeamNoContent{}, nil
}

func (h *Handler) CreateTeamMembership(ctx context.Context, req *api.CreateTeamMembershipRequest, params api.CreateTeamMembershipParams) (api.CreateTeamMembershipRes, error) {
	projectID, err := h.requireTeamMembershipChange(ctx, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseJoiningPersonalTeam(ctx, teamAccess, projectID, string(params.TeamID), string(req.UserID)); err != nil {
		return nil, err
	}
	membership, err := h.teamService.AddMember(ctx, service.AddTeamMemberInput{
		ProjectID: projectID,
		TeamID:    string(params.TeamID),
		UserID:    string(req.UserID),
	})
	if err != nil {
		return nil, err
	}
	return &api.TeamMembership{
		TeamID:    membership.TeamID,
		UserID:    membership.UserID,
		Status:    api.TeamMembershipStatus(membership.Status),
		CreatedAt: membership.CreatedAt,
		UpdatedAt: membership.UpdatedAt,
	}, nil
}

// DeleteTeamMembership is held to the team rule as adding one is: removing a
// member ends the roles the team gave them (ADR 094 §7).
func (h *Handler) DeleteTeamMembership(ctx context.Context, params api.DeleteTeamMembershipParams) (api.DeleteTeamMembershipRes, error) {
	projectID, err := h.requireTeamMembershipChange(ctx, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseLeavingPersonalTeam(ctx, projectID, string(params.TeamID), string(params.UserID)); err != nil {
		return nil, err
	}
	if err := h.teamService.RemoveMember(ctx, projectID, string(params.TeamID), string(params.UserID)); err != nil {
		return nil, err
	}
	return &api.DeleteTeamMembershipNoContent{}, nil
}

func (h *Handler) QueryTeams(ctx context.Context, req *api.QueryTeamsRequest, params api.QueryTeamsParams) (api.QueryTeamsRes, error) {
	projectID := string(params.ProjectID)
	ctx, _, err := h.requireProjectListAccess(ctx, projectID, teamAccess, domain.ResourceKindTeam)
	if err != nil {
		return nil, err
	}

	listed, err := h.teamService.List(ctx, mapQueryTeamsToService(projectID, req))
	if err != nil {
		return nil, err
	}

	teams := make([]api.TeamResponse, 0, len(listed.Teams))
	for _, team := range listed.Teams {
		teams = append(teams, *teamResponse(team))
	}
	resp := &api.QueryTeamsResponse{Teams: teams}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
}

// ------------------ Converters ---------------

func mapQueryTeamsToService(projectID string, req *api.QueryTeamsRequest) service.ListTeamsRequest {
	svcReq := service.ListTeamsRequest{
		ProjectID: projectID,
		Limit:     int(req.Limit.Or(0)), // if not defined, set to default value in the service layer
		PageToken: string(req.PageToken.Or("")),
	}
	if sorting, ok := req.Sorting.Get(); ok {
		svcReq.Sorting = sortingToService(sorting.Field, sorting.Direction)
	}
	for _, filter := range req.Filter {
		svcReq.Filters = append(svcReq.Filters, filterToService(filter.Field, filter.Operation, filter.Value))
	}
	return svcReq
}

// teamResponse is the shared team body: createTeam, getTeam, updateTeam, and
// every item in queryTeams answer with it.
func teamResponse(team *domain.Team) *api.TeamResponse {
	resp := &api.TeamResponse{
		ID:        team.ID,
		Name:      team.Name,
		Status:    teamStatus(team.Status),
		CreatedAt: team.CreatedAt,
		UpdatedAt: team.UpdatedAt,
	}
	if team.DefaultResidency != "" {
		resp.DefaultResidency = api.NewOptResidencyID(api.ResidencyID(team.DefaultResidency))
	}
	return resp
}

// teamDefaultResidency is the default residency an update sets on a team of
// projectID, "" for null (ADR 103 §11): only a team of the platform project
// has one, and it names an active cell of the platform.
func (h *Handler) teamDefaultResidency(ctx context.Context, projectID string, field api.OptNilResidencyID) (string, error) {
	if !h.platformHomed(projectID) || h.pool == nil {
		return "", domain.ErrProjectResidencyUnsupported().WithMessage("Only a team of the platform keeps a default residency.")
	}
	residency, ok := field.Get()
	if !ok {
		return "", nil
	}
	residencies, err := service.NewCellService(h.pool, h.platformProjectID).Residencies(ctx, h.placement.Builtin)
	if err != nil {
		return "", err
	}
	known := service.ResidencyIDs(residencies)
	if !slices.Contains(known, string(residency)) {
		return "", domain.ErrProjectResidencyNotOneOf(known)
	}
	return string(residency), nil
}

func teamStatus(status domain.TeamStatus) api.TeamStatus {
	if status == domain.TeamStatusActive {
		return api.TeamStatusActive
	}
	// pending_purge is not part of the contract, such a team is no longer usable.
	return api.TeamStatusDeactivated
}

// ------------------ Errors ---------------

func teamErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrTeamNameInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrTeamNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrTeamProjectNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrTeamMemberNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrTeamRoleNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrTeamPermissionDenied().Code, domain.ErrTeamAdminRequired().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrTeamAlreadyExists().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrTeamUserNotActive().Code, domain.ErrTeamLastAdmin().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	// Conflict, not forbidden: the caller has the permission, the team's
	// current state is what refuses.
	case domain.ErrTeamOwnsProject().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

// onPlatformTeams holds the lookups of a team role operation to the platform
// project, as a project's path holds them to its project (PathProject): team
// roles are the platform's (ADR 099 §1), and a team of any other project is
// one of that project's tenants, not found here. A server with no platform
// project has no team roles.
func (h *Handler) onPlatformTeams(ctx context.Context) (context.Context, error) {
	if h.platformProjectID == "" {
		return nil, domain.ErrTeamNotFound()
	}
	return withPathProject(ctx, h.platformProjectID), nil
}

// GetPlatformTeamRole reads a member's role on a team of the platform:
// reading the team is enough.
func (h *Handler) GetPlatformTeamRole(ctx context.Context, params api.GetPlatformTeamRoleParams) (api.GetPlatformTeamRoleRes, error) {
	ctx, err := h.onPlatformTeams(ctx)
	if err != nil {
		return nil, err
	}
	projectID, err := h.requireTeamRead(ctx, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	role, err := h.teamService.GetRole(ctx, projectID, string(params.TeamID), string(params.UserID))
	if err != nil {
		return nil, err
	}
	return teamRoleResponse(role), nil
}

// SetPlatformTeamRole is held to the team rule adding a member is held to: a
// role on the team holds on every project the team holds, so a team admin or
// a platform admin gives it (ADR 099 §2). The owner of a personal team keeps
// admin on it: a lesser role for them is refused unless a platform admin
// asks, since a personal team holds what its owner creates and claims.
func (h *Handler) SetPlatformTeamRole(ctx context.Context, req *api.SetTeamRoleRequest, params api.SetPlatformTeamRoleParams) (api.SetPlatformTeamRoleRes, error) {
	ctx, err := h.onPlatformTeams(ctx)
	if err != nil {
		return nil, err
	}
	projectID, err := h.requireTeamMembershipChange(ctx, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	if string(req.Role) != domain.ProjectRoleAdmin {
		if err := h.refusePersonalTeamStepDown(ctx, projectID, string(params.TeamID), string(params.UserID)); err != nil {
			return nil, err
		}
	}
	role, err := h.teamService.SetRole(ctx, projectID, string(params.TeamID), string(params.UserID), string(req.Role))
	if err != nil {
		return nil, err
	}
	return teamRoleResponse(role), nil
}

// DeletePlatformTeamRole takes a member's role on a team away, held as
// SetPlatformTeamRole is. Like a lesser role, it never takes admin from the
// owner of a personal team: only a platform admin does.
func (h *Handler) DeletePlatformTeamRole(ctx context.Context, params api.DeletePlatformTeamRoleParams) (api.DeletePlatformTeamRoleRes, error) {
	ctx, err := h.onPlatformTeams(ctx)
	if err != nil {
		return nil, err
	}
	projectID, err := h.requireTeamMembershipChange(ctx, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	if err := h.refusePersonalTeamStepDown(ctx, projectID, string(params.TeamID), string(params.UserID)); err != nil {
		return nil, err
	}
	if err := h.teamService.RemoveRole(ctx, projectID, string(params.TeamID), string(params.UserID)); err != nil {
		return nil, err
	}
	return &api.DeletePlatformTeamRoleNoContent{}, nil
}

func teamRoleResponse(a *domain.AuthzAssignment) *api.TeamRole {
	teamID := ""
	if a.ScopeTeamID != nil {
		teamID = *a.ScopeTeamID
	}
	return &api.TeamRole{
		TeamID:           teamID,
		UserID:           a.PrincipalID,
		Role:             api.TeamRoleName(a.Relation),
		RoleAssignmentID: a.ID,
		CreatedAt:        a.CreatedAt,
	}
}
