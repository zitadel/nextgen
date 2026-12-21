package api

import (
	"context"
	"errors"
	"slices"
	"strconv"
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
// least that role there, and when the target is a platform admin the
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

const (
	// coverChunk is how many projects one CheckProjects statement of the
	// check decides. A statement writes the check once per project, and
	// planning grows faster than the projects: on Postgres 16, 200 projects
	// took 0.17 s as 20 statements of 10 and 0.66 s as one, and one of 840
	// took 73 s.
	coverChunk = 10
	// coverLimit is how many of a target's projects the check decides. A
	// target who holds roles on more is refused, unless the caller is an
	// operator, who covers every target without the walk.
	coverLimit = 200
)

// heldRoles are the roles a team confers, by project.
type heldRoles struct {
	byProject map[string]string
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
// are platform admins' only (ADR 094 §4, ADR 099 §3). A platform admin covers
// every target, another platform admin included, so for one the check ends
// there and the write's events carry the platform admin path.
func (h *Handler) requireUserCover(ctx context.Context, res resourceAccess, targetProjectID, targetUserID string) error {
	return h.userCover(ctx, res, targetProjectID, targetUserID, false)
}

// requireUserCredentialCover is requireUserCover for a write that signs in as
// the target: their credentials or identifiers. One hop from such a write to
// a platform-project user is whatever that user holds, a platform admin role
// included, so a platform admin makes it, their own account included, only
// from their own console session, signed in within the last 15 minutes (ADR
// 098 §3, own session only).
func (h *Handler) requireUserCredentialCover(ctx context.Context, res resourceAccess, targetProjectID, targetUserID string) error {
	return h.userCover(ctx, res, targetProjectID, targetUserID, true)
}

func (h *Handler) userCover(ctx context.Context, res resourceAccess, targetProjectID, targetUserID string, signsInAs bool) error {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType == "" || scope.PrincipalID == "" {
		return res.denied()
	}
	// Configuration manages the root account: nobody covers it, a platform
	// admin and the root account itself included (ADR 098 §2).
	if err := h.refuseRoot(targetProjectID, targetUserID); err != nil {
		return err
	}
	if signsInAs {
		// Asked before the caller's own account too: a platform admin's
		// token that sets their own password is one sign-in from the same
		// session.
		if err := h.requirePlatformAdminsOwnSession(ctx, targetProjectID); err != nil {
			return err
		}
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
	r := resolverFromContext(ctx)
	admin, err := h.platformAdminWith(ctx, r, scope)
	if err != nil {
		return err
	}
	if admin {
		markPlatformAdmin(ctx, scope)
		return nil
	}
	if reserved := domain.ReservedPlatformProjectID(h.platformProjectID); reserved != "" && targetProjectID == reserved {
		// The platform project has no admins of its own (ADR 099 §3), so
		// nobody stands in for a platform admin here.
		return coverRefused(res, domain.AuthzRefusalPlatformAdminsOnly,
			"another user of the platform project is a customer account: only a platform admin sets their credentials, changes their identifiers or deletes them"+platformAdminsHint)
	}
	target := resolver.Request{
		PrincipalType:     domain.AuthzPrincipalTypeUser,
		PrincipalID:       targetUserID,
		HomeProjectID:     targetProjectID,
		PlatformProjectID: h.platformProjectID,
		ObjectType:        "project",
		// Any platform role is more than a caller who is no platform admin
		// holds: they would have to cover every project.
		Relation: domain.ProjectRoleViewer,
	}
	targetOperator, err := r.PlatformAdmin(ctx, stmts, target)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("authz permission check failed")
	}
	if targetOperator {
		return coverRefused(res, domain.AuthzRefusalTargetHoldsMore, coverMessage)
	}
	ids, err := authorizedProjectIDs(ctx, stmts, targetProjectID, targetUserID)
	if err != nil {
		return err
	}
	if len(ids) > coverLimit {
		return h.coverRefusedBeyondLimit(res)
	}
	return requireCoversUser(ctx, r, stmts, scope, res, target, ids)
}

// coverMessage is the refusal of a caller who does not cover the target.
const coverMessage = "the target holds a role the caller does not: the caller must hold, on every project, at least each role the target holds there"

// coverRefusedBeyondLimit refuses a target the check does not decide: one
// who holds roles on more than coverLimit projects. A platform admin covers
// every target without the walk, so only one acts on such a target, and the
// refusal says how a deployment names one.
func (h *Handler) coverRefusedBeyondLimit(res resourceAccess) error {
	return coverRefused(res, domain.AuthzRefusalPlatformAdminsOnly,
		"the target holds roles on more than "+strconv.Itoa(coverLimit)+" projects: only a platform admin makes this change"+platformAdminsHint)
}

// platformAdminsHint ends a refusal only a platform admin passes: it says
// where a deployment names them, since none stands in where it names none
// (ADR 099 §3).
const platformAdminsHint = ": a deployment names its platform admins in platform.root_user_id and platform.operators"

// requireCoversUser walks the target's projects coverChunk at a time and
// refuses at the first one the caller does not cover. A project the target
// is listed on but holds no role on now (a deactivated user keeps their
// direct grants) counts as admin: the write would outlast the user's next
// reactivation. Each chunk asks the caller first: a caller who administers
// every project in it costs one statement. On the rest it asks whether the
// target holds a role there at all and whether admin, then the caller and
// target at editor, then the caller at viewer: at most six statements.
func requireCoversUser(ctx context.Context, r *resolver.Resolver, stmts service.AllStatements, scope ScopeContext, res resourceAccess, target resolver.Request, ids []string) error {
	refused := coverRefused(res, domain.AuthzRefusalTargetHoldsMore, coverMessage)
	for chunk := range slices.Chunk(ids, coverChunk) {
		belowAdmin, err := callerBelow(ctx, r, stmts, scope, domain.ProjectRoleAdmin, chunk)
		if err != nil {
			return err
		}
		if len(belowAdmin) == 0 {
			continue
		}
		// Where the caller holds less than admin, the target must hold a
		// role now, and not admin.
		holdsAny, err := targetHolds(ctx, r, stmts, target, domain.ProjectRoleViewer, belowAdmin)
		if err != nil {
			return err
		}
		if len(holdsAny) < len(belowAdmin) {
			return refused
		}
		holdsAdmin, err := targetHolds(ctx, r, stmts, target, domain.ProjectRoleAdmin, belowAdmin)
		if err != nil {
			return err
		}
		if len(holdsAdmin) > 0 {
			return refused
		}
		belowEditor, err := callerBelow(ctx, r, stmts, scope, domain.ProjectRoleEditor, belowAdmin)
		if err != nil {
			return err
		}
		if len(belowEditor) == 0 {
			continue
		}
		holdsEditor, err := targetHolds(ctx, r, stmts, target, domain.ProjectRoleEditor, belowEditor)
		if err != nil {
			return err
		}
		if len(holdsEditor) > 0 {
			return refused
		}
		// The target holds viewer on each of these, so the caller must too.
		belowViewer, err := callerBelow(ctx, r, stmts, scope, domain.ProjectRoleViewer, belowEditor)
		if err != nil {
			return err
		}
		if len(belowViewer) > 0 {
			return refused
		}
	}
	return nil
}

// callerBelow is the projects of ids the caller holds less than role on.
func callerBelow(ctx context.Context, r *resolver.Resolver, stmts service.AllStatements, scope ScopeContext, role string, ids []string) ([]string, error) {
	req := projectCheckRequest(scope, ids[0], opRead, nil)
	req.Relation = role
	decisions, _, err := r.CheckProjects(ctx, stmts, req, ids)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("authz permission check failed")
	}
	var below []string
	for i, id := range ids {
		if decisions[i] != resolver.DecisionAllow {
			below = append(below, id)
		}
	}
	return below, nil
}

// targetHolds is the projects of ids the target holds at least role on now.
func targetHolds(ctx context.Context, r *resolver.Resolver, stmts service.AllStatements, target resolver.Request, role string, ids []string) ([]string, error) {
	target.Relation = role
	decisions, _, err := r.CheckProjects(ctx, stmts, target, ids)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("authz permission check failed")
	}
	var held []string
	for i, id := range ids {
		if decisions[i] == resolver.DecisionAllow {
			held = append(held, id)
		}
	}
	return held, nil
}

// authorizedProjectIDs lists the projects the user is listed on, in one
// statement of at most coverLimit+1: more than coverLimit is all the check
// needs to know of a longer list.
func authorizedProjectIDs(ctx context.Context, stmts service.AllStatements, homeProjectID, userID string) ([]string, error) {
	page, err := service.NewPlatformAccess(homeProjectID).MyProjects(ctx, stmts, homeProjectID, userID, &database.ListOptions[domain.ProjectField]{
		Pagination: database.Page[domain.ProjectField]{
			Limit: coverLimit + 1,
			OrderBy: database.OrderBy[domain.ProjectField]{
				Columns:   []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldID)},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list the target's projects")
	}
	ids := make([]string, 0, len(page.Items))
	for _, project := range page.Items {
		ids = append(ids, project.ProjectID)
	}
	return ids, nil
}

// teamHoldings are the roles a membership in the team confers: the role of
// each of its team grants, wherever they sit (ADR 094 §7). Holding a project
// (project.team) confers nothing on a member (ADR 099 §2): the team's roles
// do, and they are given to users, not by membership. A grant scoped narrower
// than its project counts as the role on the whole project, and a relation
// that is no project role counts as admin: the rule may refuse more than it
// must, never less. owned are the projects the team holds.
func teamHoldings(ctx context.Context, stmts service.AllStatements, teamID string) (held heldRoles, owned []string, err error) {
	assignments, err := stmts.ListActiveAuthzAssignmentsByPrincipal(ctx, domain.AuthzPrincipalTypeTeam, teamID)
	if err != nil {
		return held, nil, domain.ErrInternal(err).WithMessage("failed to list the team's grants")
	}
	now := time.Now()
	for _, a := range assignments {
		if a.ExpiresAt != nil && !a.ExpiresAt.After(now) {
			continue
		}
		if a.ObjectType == "project" && a.Relation == domain.AuthzTuplesetTeam {
			owned = append(owned, a.ProjectID)
			continue
		}
		role := domain.ProjectRoleAdmin
		if a.ObjectType == "project" && slices.Contains(domain.ProjectRoles, a.Relation) {
			role = a.Relation
		}
		held.hold(a.ProjectID, role)
	}
	return held, owned, nil
}

// requireCovers refuses a caller who does not hold every role in held, each
// on its project: for each role, coverChunk projects a statement, stopping at
// the first the caller lacks it on. A team that holds roles on more than
// coverLimit projects is refused; an operator, who covers it without asking,
// does not reach here.
func (h *Handler) requireCovers(ctx context.Context, r *resolver.Resolver, stmts service.AllStatements, scope ScopeContext, res resourceAccess, held heldRoles) error {
	if len(held.byProject) > coverLimit {
		return h.coverRefusedBeyondLimit(res)
	}
	for _, role := range domain.ProjectRoles {
		var ids []string
		for id, held := range held.byProject {
			if held == role {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		for chunk := range slices.Chunk(ids, coverChunk) {
			req := projectCheckRequest(scope, chunk[0], opRead, nil)
			req.Relation = role
			decisions, _, err := r.CheckProjects(ctx, stmts, req, chunk)
			if err != nil {
				return domain.ErrInternal(err).WithMessage("authz permission check failed")
			}
			if slices.ContainsFunc(decisions, func(d resolver.Decision) bool { return d != resolver.DecisionAllow }) {
				return coverRefused(res, domain.AuthzRefusalTargetHoldsMore, coverMessage)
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
	held, owned, err := teamHoldings(ctx, h.pool.Statements(), teamID)
	if err != nil {
		return err
	}
	return h.requireTeamHeld(ctx, res, teamProjectID, teamID, held, owned)
}

// requireLifecycleOwner holds creating a user a team owns the lifecycle
// of (ADR 024). On the platform project such a team is one only a platform admin
// deactivates, since that deactivates a customer's account
// (requireTeamDeactivation), so only a platform admin makes a team into one. A
// team of any other project is that project's to manage.
func (h *Handler) requireLifecycleOwner(ctx context.Context, teamProjectID string) error {
	if !h.platformHomed(teamProjectID) {
		return nil
	}
	return h.requirePlatformAdmin(ctx, userAccess,
		"a team that owns the lifecycle of an account of the platform project deactivates it when the team is deactivated: only a platform admin creates such an account")
}

// requirePlatformAdmin refuses every caller who is not a platform admin, with
// message, which goes on to say where a deployment names its platform admins.
func (h *Handler) requirePlatformAdmin(ctx context.Context, res resourceAccess, message string) error {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType == "" || scope.PrincipalID == "" {
		return res.denied()
	}
	operator, err := h.platformAdmin(ctx, scope)
	if err != nil {
		return err
	}
	if !operator {
		return coverRefused(res, domain.AuthzRefusalPlatformAdminsOnly, message+platformAdminsHint)
	}
	markPlatformAdmin(ctx, scope)
	return nil
}

// requireTeamDeactivation holds deactivating a team of the platform project
// to the roles its members hold through it (ADR 094 §7). A team that owns a
// project is never deactivated (team.owns_project, #1231), so the service
// answers that one, whoever asks. A team that owns the lifecycle of an active
// account deactivates that account with it (ADR 024): on the platform project
// that is a customer account's lockout, so only a platform admin deactivates such
// a team, and the service still refuses one whose cascade would leave a
// project without an active owner.
func (h *Handler) requireTeamDeactivation(ctx context.Context, teamProjectID, teamID string) error {
	if !h.platformHomed(teamProjectID) {
		return nil
	}
	if h.pool == nil {
		return domain.ErrInternal(errors.New("authz statements not configured"))
	}
	stmts := h.pool.Statements()
	held, owned, err := teamHoldings(ctx, stmts, teamID)
	if err != nil || len(owned) > 0 {
		return err
	}
	ownsAccounts, err := ownsActiveLifecycle(ctx, stmts, teamProjectID, teamID)
	if err != nil {
		return err
	}
	if ownsAccounts {
		return h.requirePlatformAdmin(ctx, teamAccess,
			"the team owns the lifecycle of accounts of the platform project, which deactivating it deactivates: only a platform admin does")
	}
	return h.requireTeamHeld(ctx, teamAccess, teamProjectID, teamID, held, nil)
}

// ownsActiveLifecycle reports whether the team owns the lifecycle of an
// active user of its project (ADR 024).
func ownsActiveLifecycle(ctx context.Context, stmts service.AllStatements, projectID, teamID string) (bool, error) {
	// A check of the server's own, not a list the caller reads.
	page, err := stmts.ListUsers(service.WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.UserField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserFieldLifecycleOwnerTeamID), teamID),
			database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
		),
		Pagination: database.Page[domain.UserField]{
			Limit: 1,
			OrderBy: database.OrderBy[domain.UserField]{
				Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
				Direction: database.OrderAsc,
			},
		},
	}, service.UserQueryOptions{})
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to list the team's users")
	}
	return len(page.Items) > 0, nil
}

// requireTeamHeld is requireTeamCover with the team's holdings read. An
// operator covers every team. A team of the platform project that holds a
// project is managed by its admins and platform admins only (ADR 099 §2):
// the platform project has no admins of its own (ADR 099 §3), and removing a
// member ends the team roles they hold and so locks them out of the team's
// projects. An active
// member of the team already holds what membership confers, so needs no
// walk; anyone else must hold each role the team's grants confer.
func (h *Handler) requireTeamHeld(ctx context.Context, res resourceAccess, teamProjectID, teamID string, held heldRoles, owned []string) error {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType == "" || scope.PrincipalID == "" {
		return res.denied()
	}
	stmts := h.pool.Statements()
	r := resolverFromContext(ctx)
	operator := func() (bool, error) {
		operator, err := h.platformAdminWith(ctx, r, scope)
		if operator {
			markPlatformAdmin(ctx, scope)
		}
		return operator, err
	}
	if len(owned) > 0 {
		if op, err := operator(); err != nil || op {
			return err
		}
		admin, err := teamAdmin(ctx, stmts, scope, teamProjectID, teamID)
		if err != nil {
			return err
		}
		if !admin {
			return coverRefused(res, domain.AuthzRefusalTeamAdminsOnly,
				"the team holds a project: only its admins or a platform admin change its members")
		}
	}
	member, err := teamMember(ctx, stmts, scope, teamProjectID, teamID)
	if err != nil || member {
		return err
	}
	if len(owned) == 0 {
		if op, err := operator(); err != nil || op {
			return err
		}
	}
	return h.requireCovers(ctx, r, stmts, scope, res, held)
}

// teamAdmin reports whether the caller is a user of the team's project who
// holds an active team.admin on the team (ADR 099 §1).
func teamAdmin(ctx context.Context, stmts service.AllStatements, scope ScopeContext, teamProjectID, teamID string) (bool, error) {
	if scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.ProjectID != teamProjectID {
		return false, nil
	}
	assignments, err := stmts.ListAuthzAssignments(ctx, teamProjectID, domain.AuthzPrincipalTypeUser, scope.PrincipalID, false)
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to read the caller's team roles")
	}
	now := time.Now()
	return slices.ContainsFunc(assignments, func(a *domain.AuthzAssignment) bool {
		return a.HoldsTeamRole(teamID, domain.ProjectRoleAdmin, now)
	}), nil
}

// teamMember reports whether the caller is an active member of the team,
// read from the membership edge the resolver expands grants through:
// deactivating the user or ending the membership removes it.
func teamMember(ctx context.Context, stmts service.AllStatements, scope ScopeContext, teamProjectID, teamID string) (bool, error) {
	if scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.ProjectID != teamProjectID {
		return false, nil
	}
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
	if errors.Is(err, new(database.NoRowFoundError)) {
		return false, nil
	}
	return false, domain.ErrInternal(err).WithMessage("failed to read the caller's team membership")
}
