package api

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The cover check (ADR 094 §4). A write that can take over or lock out a user
// (setting their password, registering a passkey for them, changing what a
// sign-in identifies them by, deleting them) needs the caller to cover the
// target: for every role the target holds on any project, the caller holds at
// least that role there, and when the target is a platform operator the
// caller is one too. Adding a member to a team is held to the same rule for
// the roles the membership would confer (§7).
//
// It counts what the target holds only for a user or team of the platform
// project. Elsewhere the target's home project decides: a project that grants
// a role to another project's user or team trusts that project with the
// principal's identity and roster, as it already does with its status (ADR
// 053 §4), and on a deployment without a platform project any project may
// grant to any principal, so counting such grants would let an outsider stop
// a project from managing its own users.
//
// It runs after the operation's gate, like requirePlatformConfigurationAdmin:
// "holds everything the target holds" compares two principals' whole grant
// sets, which no relation expresses. A refusal is the operation's
// permission_denied with a reason, and never names the project or role the
// caller lacks, which would say what the target holds.

// coverPageSize is how many of the target's projects one statement reads.
const coverPageSize = 500

// heldRoles are the roles a principal holds or would confer, by project, and
// whether that includes platform#operator.
type heldRoles struct {
	byProject map[string]string
	operator  bool
}

// hold records role on projectID, keeping the stronger of two.
func (h *heldRoles) hold(projectID, role string) {
	if h.byProject == nil {
		h.byProject = map[string]string{}
	}
	if slices.Index(domain.ProjectRoles, role) > slices.Index(domain.ProjectRoles, h.byProject[projectID]) {
		h.byProject[projectID] = role
	}
}

// coverRefused is res's denial with the reason a caller does not cover.
func coverRefused(res resourceAccess, reason, message string) error {
	return res.denied().WithMessage(message).WithDetails(domain.AuthzRefusalDetails{Reason: reason})
}

// platformHomed reports whether projectID is the deployment's platform
// project, whose users and teams the cover check holds.
func (h *Handler) platformHomed(projectID string) bool {
	return h != nil && h.platformProjectID != "" && projectID == h.platformProjectID
}

// requireUserCover holds a write to the user targetUserID of targetProjectID
// to the cover check. A user's own account is theirs, and a user of any
// project but the platform project is its home project's. On the reserved
// platform project, whose users are customer accounts that can come to own
// any customer project, another user's credentials, identifiers and deletion
// are operators' only (ADR 094 §4), and the cover check still runs, so an
// operator cannot take over another operator's account unnoticed.
func (h *Handler) requireUserCover(ctx context.Context, res resourceAccess, targetProjectID, targetUserID string) error {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType == "" || scope.PrincipalID == "" {
		return res.denied()
	}
	if scope.PrincipalType == domain.AuthzPrincipalTypeUser && scope.PrincipalID == targetUserID && scope.ProjectID == targetProjectID {
		return nil
	}
	if !h.platformHomed(targetProjectID) {
		return nil
	}
	if h.pool == nil {
		return domain.ErrInternal(errors.New("authz statements not configured"))
	}
	stmts := h.pool.Statements()
	r := resolver.New()
	if reserved := domain.ReservedPlatformProjectID(h.platformProjectID); reserved != "" && targetProjectID == reserved {
		operator, err := h.platformOperatorWith(ctx, r, scope)
		if err != nil {
			return err
		}
		if !operator {
			return coverRefused(res, domain.AuthzRefusalOperatorsOnly,
				"another user of the platform project is a customer account: only an operator sets their credentials, changes their identifiers or deletes them")
		}
	}
	held, err := h.userHoldings(ctx, r, stmts, targetProjectID, targetUserID)
	if err != nil {
		return err
	}
	return h.requireCovers(ctx, r, stmts, scope, res, held)
}

// userHoldings is what listMyProjects would answer for the user, with the
// strongest role on each project (ADR 094 §4), and whether they are a
// platform operator. A project the user is listed on but where no role is
// found now (a deactivated user keeps their direct grants) counts as admin:
// the write would outlast the user's next reactivation.
func (h *Handler) userHoldings(ctx context.Context, r *resolver.Resolver, stmts service.AllStatements, homeProjectID, userID string) (heldRoles, error) {
	var held heldRoles
	req := resolver.Request{
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   userID,
		HomeProjectID: homeProjectID,
		ObjectType:    "project",
	}
	if h.platformProjectID != "" && homeProjectID == h.platformProjectID {
		req.PlatformProjectID = h.platformProjectID
	}
	if req.PlatformOperatorEligible() {
		req.Relation = domain.ProjectRoleViewer
		operator, err := r.PlatformOperator(ctx, stmts, req)
		if err != nil {
			return held, domain.ErrInternal(err).WithMessage("authz permission check failed")
		}
		held.operator = operator
	}

	ids, err := authorizedProjectIDs(ctx, stmts, homeProjectID, userID)
	if err != nil {
		return held, err
	}
	// Strongest first: a project found at one level is not asked again.
	for _, role := range slices.Backward(domain.ProjectRoles) {
		if len(ids) == 0 {
			break
		}
		req.Relation = role
		decisions, _, err := r.CheckProjects(ctx, stmts, req, ids)
		if err != nil {
			return held, domain.ErrInternal(err).WithMessage("authz permission check failed")
		}
		var rest []string
		for i, id := range ids {
			if decisions[i] == resolver.DecisionAllow {
				held.hold(id, role)
				continue
			}
			rest = append(rest, id)
		}
		ids = rest
	}
	for _, id := range ids {
		held.hold(id, domain.ProjectRoleAdmin)
	}
	return held, nil
}

// authorizedProjectIDs pages through every project the user is listed on.
func authorizedProjectIDs(ctx context.Context, stmts service.AllStatements, homeProjectID, userID string) ([]string, error) {
	var ids []string
	var cursor []byte
	for {
		page, err := stmts.ListAuthorizedProjects(ctx, homeProjectID, userID, &database.ListOptions[domain.ProjectField]{
			Pagination: database.Page[domain.ProjectField]{
				Limit: coverPageSize,
				OrderBy: database.OrderBy[domain.ProjectField]{
					Columns:   []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldID)},
					Direction: database.OrderAsc,
				},
				Cursor: cursor,
			},
		})
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the target's projects")
		}
		for _, project := range page.Items {
			ids = append(ids, project.ID)
		}
		if len(page.NextCursor) == 0 {
			return ids, nil
		}
		cursor = page.NextCursor
	}
}

// teamHoldings are the roles a membership in the team confers (ADR 094 §7):
// admin on every project the team owns, and the role of each of its team
// grants, wherever they sit. A grant scoped narrower than its project counts
// as the role on the whole project, and a relation that is no project role
// counts as admin: the rule may refuse more than it must, never less. owns
// reports whether the team owns a project.
func teamHoldings(ctx context.Context, stmts service.AllStatements, teamID string) (held heldRoles, owns bool, err error) {
	assignments, err := stmts.ListActiveAuthzAssignmentsByPrincipal(ctx, domain.AuthzPrincipalTypeTeam, teamID)
	if err != nil {
		return held, false, domain.ErrInternal(err).WithMessage("failed to list the team's grants")
	}
	now := time.Now()
	for _, a := range assignments {
		if a.ExpiresAt != nil && !a.ExpiresAt.After(now) {
			continue
		}
		role := domain.ProjectRoleAdmin
		if a.ObjectType == "project" && slices.Contains(domain.ProjectRoles, a.Relation) {
			role = a.Relation
		}
		if a.ObjectType == "project" && a.Relation == "team" {
			owns = true
		}
		held.hold(a.ProjectID, role)
	}
	return held, owns, nil
}

// requireCovers refuses a caller who does not hold every role in held, each
// on its project, or held's platform operator: one CheckProjects for each
// role held anywhere, and the operator question only when it matters.
func (h *Handler) requireCovers(ctx context.Context, r *resolver.Resolver, stmts service.AllStatements, scope ScopeContext, res resourceAccess, held heldRoles) error {
	const message = "the target holds a role the caller does not: the caller must hold, on every project, at least each role the target holds there"
	if held.operator {
		operator, err := h.platformOperatorWith(ctx, r, scope)
		if err != nil {
			return err
		}
		if !operator {
			return coverRefused(res, domain.AuthzRefusalTargetHoldsMore, message)
		}
	}
	marked := false
	for _, role := range domain.ProjectRoles {
		var ids []string
		for id, held := range held.byProject {
			if held == role {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		slices.Sort(ids)
		req := projectCheckRequest(scope, ids[0], opRead, nil)
		req.Relation = role
		decisions, paths, err := r.CheckProjects(ctx, stmts, req, ids)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("authz permission check failed")
		}
		for i, decision := range decisions {
			if decision != resolver.DecisionAllow {
				return coverRefused(res, domain.AuthzRefusalTargetHoldsMore, message)
			}
			if paths[i] == resolver.PathPlatformOperator && !marked {
				markPlatformOperator(ctx, scope)
				marked = true
			}
		}
	}
	return nil
}

// requireTeamCover holds adding a member to, or deactivating, the team to
// the roles it confers (ADR 094 §7), after the operation's gate allowed.
func (h *Handler) requireTeamCover(ctx context.Context, res resourceAccess, teamProjectID, teamID string) error {
	if !h.platformHomed(teamProjectID) {
		return nil
	}
	if h.pool == nil {
		return domain.ErrInternal(errors.New("authz statements not configured"))
	}
	held, owns, err := teamHoldings(ctx, h.pool.Statements(), teamID)
	if err != nil {
		return err
	}
	return h.requireTeamHeld(ctx, res, teamProjectID, teamID, held, owns)
}

// requireTeamDeactivation holds deactivating a team to the roles its
// members hold through it (ADR 094 §7). A team that owns a project is never
// deactivated (team.owns_project, #1231), so the service answers that one,
// whoever asks, and only a team's grants are held to the cover check here.
func (h *Handler) requireTeamDeactivation(ctx context.Context, teamProjectID, teamID string) error {
	if !h.platformHomed(teamProjectID) {
		return nil
	}
	if h.pool == nil {
		return domain.ErrInternal(errors.New("authz statements not configured"))
	}
	held, owns, err := teamHoldings(ctx, h.pool.Statements(), teamID)
	if err != nil || owns {
		return err
	}
	return h.requireTeamHeld(ctx, teamAccess, teamProjectID, teamID, held, false)
}

// requireTeamHeld is requireTeamCover with the team's holdings read. On a
// team that owns a project the gate is membership: only an active member of
// the team, who already holds what it confers, or an operator, may act, and
// an admin of the team's own project may not (ADR 054 §8's recovery path for
// a team without an active member is #1261's, not built).
func (h *Handler) requireTeamHeld(ctx context.Context, res resourceAccess, teamProjectID, teamID string, held heldRoles, owns bool) error {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType == "" || scope.PrincipalID == "" {
		return res.denied()
	}
	stmts := h.pool.Statements()
	r := resolver.New()
	if owns {
		member, err := h.activeTeamMember(ctx, r, stmts, scope, teamProjectID, teamID)
		if err != nil {
			return err
		}
		if !member {
			return coverRefused(res, domain.AuthzRefusalOwningTeamMembersOnly,
				"the team owns a project: only one of its active members or an operator adds a member or deactivates it")
		}
	}
	return h.requireCovers(ctx, r, stmts, scope, res, held)
}

// activeTeamMember reports whether the caller is an active member of the
// team, read from the membership edge the resolver expands grants through
// (deactivating the user or ending the membership removes it), or a platform
// operator, who may always add one (ADR 094 §7).
func (h *Handler) activeTeamMember(ctx context.Context, r *resolver.Resolver, stmts service.AllStatements, scope ScopeContext, teamProjectID, teamID string) (bool, error) {
	if scope.PrincipalType == domain.AuthzPrincipalTypeUser && scope.ProjectID == teamProjectID {
		_, err := stmts.GetAuthzMembershipEdge(ctx, domain.AuthzMembershipEdgeKey{
			ProjectID:  teamProjectID,
			SetType:    domain.AuthzSetTypeTeam,
			SetID:      teamID,
			MemberType: domain.AuthzMemberTypeUser,
			MemberID:   scope.PrincipalID,
		})
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, new(database.NoRowFoundError)) {
			return false, domain.ErrInternal(err).WithMessage("failed to read the caller's team membership")
		}
	}
	return h.platformOperatorWith(ctx, r, scope)
}
