package resolver

import (
	"context"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// checkSession answers a relation of a session (ADR 094 §2). Nothing stores a
// session tuple: the session's user and its project are facts of its row, so
// a Check of session#reader or session#revoker is two questions:
//
//   - is the caller the session's own user? Only a user homed in the session's
//     project can be; the statement reads sessions.user_id and the user's
//     status by primary key.
//   - does the caller hold admin on the session's project? That is the Check
//     every project gate asks, so it already includes owning teams, grants,
//     team grants and the platform operator path, and it decides the foothold.
//
// req.ProjectID is the session's project (the gate locates it through
// resource_scope_index) and req.ResourceID the session; a session that is
// not in that project has no user there, so only the admin question remains.
func (r *Resolver) checkSession(ctx context.Context, stmts service.AuthzResolverStatements, req Request) (outcome, error) {
	switch req.Relation {
	case domain.AuthzRelationSessionReader, domain.AuthzRelationSessionRevoker, domain.AuthzRelationSessionUser:
	default:
		return outcome{}, fmt.Errorf("resolver: session#%s is not a relation the resolver answers", req.Relation)
	}
	if req.ResourceID == "" {
		return outcome{}, fmt.Errorf("resolver: session id is required")
	}

	if req.PrincipalType == domain.AuthzPrincipalTypeUser &&
		domain.AuthzHomeProjectID(req.HomeProjectID, req.ProjectID) == req.ProjectID {
		own, err := stmts.CheckSessionUser(ctx, domain.AuthzSessionUserParams{
			ProjectID: req.ProjectID,
			SessionID: req.ResourceID,
			UserID:    req.PrincipalID,
		})
		if err != nil {
			return outcome{}, err
		}
		if own {
			return outcome{decision: DecisionAllow, path: PathSessionUser}, nil
		}
	}
	if req.Relation == domain.AuthzRelationSessionUser {
		return outcome{decision: DecisionNotFound}, nil
	}

	admin := req
	admin.ObjectType = "project"
	admin.Relation = domain.ProjectRoleAdmin
	d, path, err := r.CheckPath(ctx, stmts, admin)
	if err != nil {
		return outcome{}, err
	}
	return outcome{decision: d, path: path}, nil
}
