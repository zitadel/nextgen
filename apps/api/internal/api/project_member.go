package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Handler) ListProjectMembers(ctx context.Context, params api.ListProjectMembersParams) (api.ListProjectMembersRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, projectAccess, opRead); err != nil {
		return nil, err
	}
	listed, err := h.roleAssignmentService.ListProjectMembers(ctx, service.ListProjectMembersInput{
		ProjectID:   projectID,
		MinRelation: string(params.Role.Value),
		PageToken:   string(params.PageToken.Value),
		Limit:       int(params.Limit.Value),
	})
	if err != nil {
		return nil, err
	}
	res := &api.ListProjectMembersResponse{Members: make([]api.ProjectMember, 0, len(listed.Members))}
	if listed.NextPageToken != "" {
		res.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	for _, member := range listed.Members {
		res.Members = append(res.Members, projectMemberResponse(member))
	}
	return res, nil
}

func projectMemberResponse(member *service.ProjectMember) api.ProjectMember {
	return api.ProjectMember{
		User:    userRefToAPI(member.User),
		Role:    api.ProjectMemberRole(member.Relation),
		Sources: projectMemberSources(member.Sources),
	}
}

// projectMemberSources maps domain sources in order: owning_team first, then
// role assignments, with an optional team on a role assignment.
func projectMemberSources(sources []domain.ProjectMemberSourceRecord) []api.ProjectMemberSource {
	out := make([]api.ProjectMemberSource, 0, len(sources))
	for _, source := range sources {
		if source.OwningTeam {
			out = append(out, api.NewProjectMemberOwningTeamSourceProjectMemberSource(api.ProjectMemberOwningTeamSource{
				Type: api.ProjectMemberOwningTeamSourceTypeOwningTeam,
				Team: projectMemberTeamRef(source.TeamID, source.TeamName),
			}))
			continue
		}
		var team api.OptTeamRef
		if source.TeamID != "" {
			team = api.NewOptTeamRef(projectMemberTeamRef(source.TeamID, source.TeamName))
		}
		out = append(out, api.NewProjectMemberRoleAssignmentSourceProjectMemberSource(api.ProjectMemberRoleAssignmentSource{
			Type:             api.ProjectMemberRoleAssignmentSourceTypeRoleAssignment,
			RoleAssignmentID: source.RoleAssignmentID,
			Team:             team,
		}))
	}
	return out
}

func projectMemberTeamRef(teamID, name string) api.TeamRef {
	out := api.TeamRef{TeamID: teamID}
	if name != "" {
		out.Name = api.NewOptString(name)
	}
	return out
}
