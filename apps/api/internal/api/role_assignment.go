package api

import (
	"context"
	"net/http"
	"slices"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Handler) CreateRoleAssignment(ctx context.Context, req *api.CreateRoleAssignmentRequest, params api.CreateRoleAssignmentParams) (api.CreateRoleAssignmentRes, error) {
	// opDelete, for its project.admin check: a role assignment can carry any role up to
	// admin, so an editor minting one could escalate itself (e.g. admin to a
	// team it is a member of). The op's miss shape does not matter here —
	// roleAssignmentAccess answers a no-foothold miss with role_assignment.not_found either way.
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), roleAssignmentAccess, opDelete); err != nil {
		return nil, err
	}
	input, err := createRoleAssignmentInput(string(params.ProjectID), req)
	if err != nil {
		return nil, err
	}
	input.CallerUserID = roleAssignmentCallerUserID(ctx)
	roleAssignment, err := h.roleAssignmentService.Create(ctx, input)
	if err != nil {
		return nil, err
	}
	if input.Identifier != "" {
		// Hit, duplicate, miss and ambiguity all land here: an empty 202
		// leaves nothing to compare and no id to replay through user_id.
		return &api.CreateRoleAssignmentAccepted{}, nil
	}
	return roleAssignmentResponse(roleAssignment)
}

func roleAssignmentCallerUserID(ctx context.Context) string {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType != domain.AuthzPrincipalTypeUser {
		return ""
	}
	return scope.PrincipalID
}

func (h *Handler) GetRoleAssignment(ctx context.Context, params api.GetRoleAssignmentParams) (api.GetRoleAssignmentRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), roleAssignmentAccess, opRead); err != nil {
		return nil, err
	}
	includePrincipal := slices.Contains(params.Expand, api.RoleAssignmentExpandPrincipal)
	if includePrincipal {
		if err := requireExpandCeiling(ctx, "role-assignment-expand", string(api.RoleAssignmentExpandPrincipal)); err != nil {
			return nil, err
		}
	}
	// A literal, not the method value: gen_openapi_errors follows a func
	// literal argument, so the operation lists user.permission_denied.
	roleAssignment, err := h.roleAssignmentService.Get(ctx, string(params.ProjectID), params.RoleAssignmentID, includePrincipal, func(ctx context.Context, home string) error {
		return h.requirePrincipalRead(ctx, home)
	})
	if err != nil {
		return nil, err
	}
	return roleAssignmentResponse(roleAssignment)
}

func (h *Handler) QueryRoleAssignments(ctx context.Context, req *api.QueryRoleAssignmentsRequest, params api.QueryRoleAssignmentsParams) (api.QueryRoleAssignmentsRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), roleAssignmentAccess, opRead); err != nil {
		return nil, err
	}
	svcReq := mapQueryRoleAssignmentsToService(string(params.ProjectID), req)
	if svcReq.IncludePrincipal {
		if err := requireExpandCeiling(ctx, "role-assignment-expand", string(api.RoleAssignmentExpandPrincipal)); err != nil {
			return nil, err
		}
	}
	listed, err := h.roleAssignmentService.List(ctx, svcReq, func(ctx context.Context, home string) error {
		return h.requirePrincipalRead(ctx, home)
	})
	if err != nil {
		return nil, err
	}
	roleAssignments := make([]api.RoleAssignment, 0, len(listed.RoleAssignments))
	for _, g := range listed.RoleAssignments {
		mapped, err := roleAssignmentResponse(g)
		if err != nil {
			return nil, err
		}
		roleAssignments = append(roleAssignments, *mapped)
	}
	resp := &api.QueryRoleAssignmentsResponse{RoleAssignments: roleAssignments}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
}

// requirePrincipalRead allows expand=principal only to a caller who may read
// the users of the principal's home project: the same resolver Check, one per
// home. User read and team read both resolve to the project's viewer
// relation, so it covers team principals too. project.write on the protected
// project does not satisfy it, and a session is not exempt (ADR 059).
func (h *Handler) requirePrincipalRead(ctx context.Context, homeProjectID string) error {
	err := h.requireProjectAccess(ctx, homeProjectID, userAccess, opRead)
	if err == nil {
		return nil
	}
	if domain.IsServerFault(err) {
		return err
	}
	return domain.ErrUserPermissionDenied().WithParent(err).
		WithMessage("expanding a role assignment principal requires read access to its home project")
}

func mapQueryRoleAssignmentsToService(projectID string, req *api.QueryRoleAssignmentsRequest) service.ListRoleAssignmentsRequest {
	svcReq := service.ListRoleAssignmentsRequest{
		ProjectID: projectID,
		Limit:     int(req.Limit.Or(0)),
		PageToken: string(req.PageToken.Or("")),
	}
	if sorting, ok := req.Sorting.Get(); ok {
		svcReq.Sorting = sortingToService(sorting.Field, sorting.Direction)
	}
	for _, filter := range req.Filter {
		svcReq.Filters = append(svcReq.Filters, filterToService(filter.Field, filter.Operation, filter.Value))
	}
	svcReq.IncludePrincipal = slices.Contains(req.Expand, api.RoleAssignmentExpandPrincipal)
	return svcReq
}

func (h *Handler) DeleteRoleAssignment(ctx context.Context, params api.DeleteRoleAssignmentParams) (api.DeleteRoleAssignmentRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), roleAssignmentAccess, opDelete); err != nil {
		return nil, err
	}
	if err := h.roleAssignmentService.Revoke(ctx, string(params.ProjectID), params.RoleAssignmentID); err != nil {
		return nil, err
	}
	return &api.DeleteRoleAssignmentNoContent{}, nil
}

func createRoleAssignmentInput(projectID string, req *api.CreateRoleAssignmentRequest) (service.CreateRoleAssignmentInput, error) {
	input := service.CreateRoleAssignmentInput{
		ProjectID: projectID,
		Relation:  string(req.Role),
	}
	if v, ok := req.ExpiresAt.Get(); ok {
		input.ExpiresAt = &v
	}
	user, hasUser := req.User.Get()
	team, hasTeam := req.Team.Get()
	if hasUser == hasTeam {
		return input, domain.ErrRoleAssignmentInvalid().WithDetails("exactly one of user or team is required")
	}
	if hasUser {
		userID, hasID := user.UserID.Get()
		identifier, hasIdentifier := user.Identifier.Get()
		if hasID == hasIdentifier {
			return input, domain.ErrRoleAssignmentInvalid().WithDetails("user requires exactly one of user_id or identifier")
		}
		if hasID {
			input.UserID = string(userID)
		} else {
			input.Identifier = identifier
		}
		return input, nil
	}
	teamID, hasID := team.TeamID.Get()
	name, hasName := team.Name.Get()
	if hasID == hasName {
		return input, domain.ErrRoleAssignmentInvalid().WithDetails("team requires exactly one of team_id or name")
	}
	if hasID {
		input.TeamID = string(teamID)
	} else {
		input.TeamName = name
	}
	return input, nil
}

func roleAssignmentResponse(g *service.RoleAssignment) (*api.RoleAssignment, error) {
	if g == nil || g.Assignment == nil {
		return nil, domain.ErrRoleAssignmentNotFound()
	}
	asgn := g.Assignment
	resp := &api.RoleAssignment{
		ID:         asgn.ID,
		ProjectID:  asgn.ProjectID,
		ObjectType: api.RoleAssignmentObjectTypeProject,
		Role:       api.RoleAssignmentRole(asgn.Relation),
		CreatedAt:  asgn.CreatedAt,
	}
	if asgn.ExpiresAt != nil {
		resp.ExpiresAt = api.NewOptNilDateTime(*asgn.ExpiresAt)
	}
	switch asgn.PrincipalType {
	case domain.AuthzPrincipalTypeUser:
		user, err := roleAssignmentUserResponse(g)
		if err != nil {
			return nil, err
		}
		resp.User.SetTo(user)
	case domain.AuthzPrincipalTypeTeam:
		resp.Team.SetTo(roleAssignmentTeamResponse(g))
	}
	return resp, nil
}

func roleAssignmentUserResponse(g *service.RoleAssignment) (api.RoleAssignmentUser, error) {
	ref := domain.UserRef{UserID: g.Assignment.PrincipalID}
	if g.User != nil {
		ref = *g.User
	}
	out := api.RoleAssignmentUser{UserID: api.UserID(ref.UserID)}
	if ref.Identifier != "" {
		out.Identifier = api.NewOptString(ref.Identifier)
		out.IdentifierProperty = api.NewOptString(ref.IdentifierProperty)
	}
	if ref.Display != "" {
		out.Display = api.NewOptString(ref.Display)
	}
	if g.Principal == nil || g.Principal.User == nil {
		return out, nil
	}
	u := g.Principal.User
	out.Schema.SetTo(u.SchemaURL)
	userData, err := u.Attributes.ToMap()
	if err != nil {
		return out, domain.ErrInternal(err).WithMessage("failed to parse user attributes")
	}
	attributes, err := convertUsingJson[api.UserAttributes](userData)
	if err != nil {
		return out, err
	}
	out.Attributes.SetTo(*attributes)
	out.Metadata.SetTo(userMetadataToAPI(u))
	return out, nil
}

func roleAssignmentTeamResponse(g *service.RoleAssignment) api.RoleAssignmentTeam {
	out := api.RoleAssignmentTeam{TeamID: g.Assignment.PrincipalID}
	if g.Team != nil {
		out.TeamID = g.Team.TeamID
		if g.Team.Name != "" {
			out.Name = api.NewOptString(g.Team.Name)
		}
	}
	if g.Principal != nil && g.Principal.Team != nil {
		t := g.Principal.Team
		out.Status.SetTo(teamStatus(t.Status))
		out.CreatedAt.SetTo(t.CreatedAt)
		out.UpdatedAt.SetTo(t.UpdatedAt)
	}
	return out
}

func roleAssignmentErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrRoleAssignmentInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrRoleAssignmentNotFound().Code, domain.ErrRoleAssignmentPrincipalNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrRoleAssignmentAlreadyExists().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrRoleAssignmentPermissionDenied().Code, domain.ErrRoleAssignmentProjectUnclaimed().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	default:
		return internalErrorResponse(err)
	}
}
