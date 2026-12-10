package api

import (
	"context"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// ResolverApproverChecker answers service.ApproverChecker with the FGA
// resolver: approver on the api object the decision names, for a user of the
// decision's own project, and admin on a project for one of Zitadel's own
// operations (docs/design/api/agent-authority.md §4). It lives
// here because the resolver imports the service package.
type ResolverApproverChecker struct {
	stmts    func() service.AuthzResolverStatements
	platform string
}

// NewResolverApproverChecker reads through stmts, called for each check so a
// pool hands out its current statements. platformProjectID is where the
// people who approve one of Zitadel's own operations are homed.
func NewResolverApproverChecker(stmts func() service.AuthzResolverStatements, platformProjectID string) *ResolverApproverChecker {
	return &ResolverApproverChecker{stmts: stmts, platform: platformProjectID}
}

// IsApprover reports whether userID, homed in projectID, holds approver on
// the API with identifier api, directly or through a team.
func (c *ResolverApproverChecker) IsApprover(ctx context.Context, projectID, api, userID string) (bool, error) {
	dec, err := resolver.New().Check(ctx, c.stmts(), approverRequest(projectID, api, userID))
	if err != nil {
		return false, err
	}
	return dec == resolver.DecisionAllow, nil
}

// IsProjectAdmin reports whether userID, homed in the platform project,
// holds admin on projectID, or is a platform operator: who approves one of
// Zitadel's own operations on that project.
func (c *ResolverApproverChecker) IsProjectAdmin(ctx context.Context, projectID, userID string) (bool, error) {
	dec, err := resolver.New().Check(ctx, c.stmts(), resolver.Request{
		PrincipalType:     domain.AuthzPrincipalTypeUser,
		PrincipalID:       userID,
		ProjectID:         projectID,
		HomeProjectID:     c.platform,
		PlatformProjectID: c.platform,
		ObjectType:        "project",
		Relation:          domain.ProjectRoleAdmin,
	})
	if err != nil {
		return false, err
	}
	return dec == resolver.DecisionAllow, nil
}

func approverRequest(projectID, api, userID string) resolver.Request {
	return resolver.Request{
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   userID,
		ProjectID:     projectID,
		HomeProjectID: projectID,
		ObjectType:    domain.AuthzObjectTypeAPI,
		Relation:      domain.AuthzRelationAPIApprover,
		ResourceID:    api,
	}
}
