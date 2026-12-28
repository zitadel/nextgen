package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// PlatformAccess is the platform's access store (ADR 103 §2, §4): everything
// about which platform users and teams may act on a customer project. It
// writes and reads the roles they hold there, the team that holds each
// project, the project's members, the rule that a holding team keeps an
// admin (proj.last_owner), and the projects a person can act on, and it
// records access changes in the platform's events, not the project's.
//
// A cell holds none of this data. In `all` it is the server's own database
// and tables, the rows the resolver reads; the seam is that nothing else in
// the service calls [PlatformAccessStatements] or revokes a principal's
// roles across projects (TestOnlyThePlatformAccessStoreCallsItsStatements),
// and that CreateAuthzAssignment refuses a platform user or team on a
// customer project. The roles of a project's own users and teams stay with
// the project.
//
// Methods take the statements of the caller's transaction: in `all` an
// access change commits with the change that caused it (a claim, a project
// create, an invitation accepted, a member removed).
type PlatformAccess struct {
	platformProjectID string
}

// NewPlatformAccess is the access store of a server whose people sign in to
// platformProjectID ("" on a server without a platform project, where any
// principal may hold a role on any project and every event stays with the
// project it is about).
func NewPlatformAccess(platformProjectID string) PlatformAccess {
	return PlatformAccess{platformProjectID: platformProjectID}
}

// eventProject is the project whose event list records a change of asgn: the
// platform project for a role on a customer project of a server with one,
// otherwise the role's own project.
func (a PlatformAccess) eventProject(asgn *domain.AuthzAssignment) string {
	if a.platformProjectID == domain.PlatformProjectID && asgn.ProjectID != domain.PlatformProjectID {
		return domain.PlatformProjectID
	}
	return asgn.ProjectID
}

// emit records role_assignment.created or .deleted for asgn in the
// platform's events, naming the project in the payload when the event is not
// on it. actorID and actorType, when set, name the actor in place of the
// request's.
func (a PlatformAccess) emit(ctx context.Context, stmts EventStatements, typ domain.EventType, asgn *domain.AuthzAssignment, actorID *string, actorType *domain.EventActorType) error {
	payload := domain.NewRoleAssignmentCreatedPayload(asgn)
	project := a.eventProject(asgn)
	if project != asgn.ProjectID {
		payload.ProjectID = asgn.ProjectID
	}
	var body any = payload
	if typ == domain.EventTypeRoleAssignmentDeleted {
		body = domain.RoleAssignmentDeletedPayload(payload)
	}
	return emitManagedGrant(ctx, stmts, typ, asgn, body, func(ev *domain.Event) {
		ev.ProjectID = project
		if actorID != nil {
			ev.ActorID = actorID
		}
		if actorType != nil {
			ev.ActorType = actorType
		}
	})
}

// Grant writes a role a platform user or team holds on a customer project,
// and records role_assignment.created.
func (a PlatformAccess) Grant(ctx context.Context, stmts AllStatements, asgn *domain.AuthzAssignment) error {
	if err := stmts.CreatePlatformGrant(ctx, asgn); err != nil {
		return err
	}
	return a.emit(ctx, stmts, domain.EventTypeRoleAssignmentCreated, asgn, nil, nil)
}

// Revoke revokes one such role and records role_assignment.deleted. A role
// revoked since it was read is already cleared.
func (a PlatformAccess) Revoke(ctx context.Context, stmts AllStatements, asgn *domain.AuthzAssignment) error {
	if err := stmts.RevokePlatformGrant(ctx, asgn.ProjectID, asgn.ID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil
		}
		return err
	}
	return a.emit(ctx, stmts, domain.EventTypeRoleAssignmentDeleted, asgn, nil, nil)
}

// RevokeRole is Revoke for the role assignment API: a role revoked since it
// was read is domain.ErrRoleAssignmentNotFound.
func (a PlatformAccess) RevokeRole(ctx context.Context, stmts AllStatements, asgn *domain.AuthzAssignment) error {
	if err := stmts.RevokePlatformGrant(ctx, asgn.ProjectID, asgn.ID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrRoleAssignmentNotFound()
		}
		return err
	}
	return a.emit(ctx, stmts, domain.EventTypeRoleAssignmentDeleted, asgn, nil, nil)
}

// Role returns the managed role assignment id of the project
// (isManagedGrant), or domain.ErrRoleAssignmentNotFound for a missing,
// revoked or unmanaged one.
func (a PlatformAccess) Role(ctx context.Context, stmts AllStatements, projectID, id string) (*domain.AuthzAssignment, error) {
	asgn, err := stmts.GetAuthzAssignment(ctx, projectID, id)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrRoleAssignmentNotFound()
		}
		return nil, err
	}
	if asgn.RevokedAt != nil || !isManagedGrant(asgn) {
		return nil, domain.ErrRoleAssignmentNotFound()
	}
	return asgn, nil
}

// RolesOf lists every assignment userID holds on the project, expired ones
// included.
func (a PlatformAccess) RolesOf(ctx context.Context, stmts AllStatements, projectID, userID string) ([]*domain.AuthzAssignment, error) {
	return stmts.ListAuthzAssignments(ctx, projectID, domain.AuthzPrincipalTypeUser, userID, false)
}

// ListRoles pages the project's managed role assignments.
func (a PlatformAccess) ListRoles(ctx context.Context, stmts AllStatements, projectID string, opts *database.ListOptions[domain.AuthzAssignmentField]) (*database.ListResult[*domain.AuthzAssignment], error) {
	return stmts.ListManagedGrants(ctx, projectID, opts)
}

// ListMembers pages the people who hold a role on the project, the holding
// team's admins included.
func (a PlatformAccess) ListMembers(ctx context.Context, stmts AllStatements, projectID, minRelation string, page database.Page[domain.ProjectMemberField]) (*database.ListResult[*domain.ProjectMemberRecord], error) {
	return stmts.ListProjectMembers(ctx, projectID, minRelation, page)
}

// RevokeEveryRoleOf revokes every role userID holds, on every project, as
// deleting the user does (ADR 024), and records role_assignment.deleted for
// each: in the platform's events for a platform user's roles on customer
// projects, else on the role's project.
func (a PlatformAccess) RevokeEveryRoleOf(ctx context.Context, stmts AllStatements, userID string) error {
	revoked, err := stmts.RevokeAuthzAssignmentsByPrincipal(ctx, domain.AuthzPrincipalTypeUser, userID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to revoke the user's grants")
	}
	for _, asgn := range revoked {
		if err := a.emit(ctx, stmts, domain.EventTypeRoleAssignmentDeleted, asgn, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// HoldingTeamFor is the team of the platform that a project userID claims
// or creates is held by: their personal team, which they must admin (ADR 099
// §2). It refuses as a claim does when they have none, or no longer admin
// it.
func (a PlatformAccess) HoldingTeamFor(ctx context.Context, stmts AllStatements, userID string) (*domain.Team, error) {
	team, err := stmts.GetPersonalTeamForUser(ctx, a.platformProjectID, userID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, personalTeamRefusal(ctx, stmts, a.platformProjectID, userID)
		}
		return nil, err
	}
	// Held active until the caller's transaction has granted it the project,
	// as TeamToHold holds a named team.
	if err := stmts.LockActiveTeam(ctx, a.platformProjectID, team.ID); err != nil {
		if isNoRowFound(err) {
			return nil, personalTeamRefusal(ctx, stmts, a.platformProjectID, userID)
		}
		return nil, err
	}
	if err := requirePersonalTeamAdmin(ctx, stmts, a.platformProjectID, team.ID, userID); err != nil {
		return nil, err
	}
	return team, nil
}

// TeamToHold is the team of the platform that a project userID creates or
// claims is held by (ADR 054 §7, ADR 103 §4): teamID, which must be an active
// team of the platform that userID admins, or, when teamID is empty, their
// personal team as HoldingTeamFor resolves it. A team userID cannot see
// (missing, of another project, deactivated, or one they neither belong to
// nor hold a role on) is domain.ErrTeamNotFound (TeamNotHoldableMessage), and one they see without
// admin is domain.ErrTeamAdminRequired (domain.ChooseTeamToHold).
//
// stmts are a transaction's, the one that then calls Hold: the team is held
// active until it ends, so deleting the team waits for the grant and is
// refused (domain.ErrTeamOwnsProject), or is waited for and refuses this.
func (a PlatformAccess) TeamToHold(ctx context.Context, stmts AllStatements, userID, teamID string) (*domain.Team, error) {
	if teamID == "" {
		return a.HoldingTeamFor(ctx, stmts, userID)
	}
	if err := stmts.LockActiveTeam(ctx, a.platformProjectID, teamID); err != nil {
		if isNoRowFound(err) {
			return nil, domain.ErrTeamNotFound().WithMessage(domain.TeamNotHoldableMessage)
		}
		return nil, err
	}
	team, err := stmts.GetTeamByID(ctx, a.platformProjectID, teamID)
	if err != nil {
		return nil, err
	}
	held, err := stmts.ListAuthzAssignments(ctx, a.platformProjectID, domain.AuthzPrincipalTypeUser, userID, false)
	if err != nil {
		return nil, err
	}
	role := heldTeamRole(held, team.ID, time.Now())
	member := role != ""
	if !member {
		membership, err := stmts.GetTeamMembership(ctx, a.platformProjectID, teamID, userID)
		switch {
		case err == nil:
			member = membership.Status == domain.MembershipStatusActive
		case !isNoRowFound(err):
			return nil, err
		}
	}
	var candidates []domain.HoldableTeam
	if member {
		candidates = append(candidates, domain.HoldableTeam{ID: team.ID, Admin: role == domain.ProjectRoleAdmin})
	}
	if _, err := domain.ChooseTeamToHold(candidates, teamID); err != nil {
		return nil, err
	}
	return team, nil
}

// holdableTeamsPage is how many teams one statement of HoldableTeams reads.
const holdableTeamsPage = 500

// HoldableTeams are the active teams of the platform userID sees, as
// TeamToHold sees them (an active membership or a role on the team), with
// whether they admin each: the teams a create of theirs may name to hold its
// project (ADR 054 §7). The platform answers a cell with them, so the cell
// refuses the team as TeamToHold would, before anything exists (ADR 103 §11).
// The cell waits for the answer, so it takes three statements for a person of
// up to holdableTeamsPage teams, and one more for each page beyond.
func (a PlatformAccess) HoldableTeams(ctx context.Context, stmts AllStatements, userID string) ([]domain.HoldableTeam, error) {
	memberships, err := stmts.ListTeamMemberships(ctx, &database.ListOptions[domain.TeamMembershipField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TeamMembershipFieldProjectID), a.platformProjectID),
			database.Equal(database.Col(domain.TeamMembershipFieldUserID), userID),
			database.Equal(database.Col(domain.TeamMembershipFieldStatus), domain.MembershipStatusActive.String()),
		),
		Pagination: database.Page[domain.TeamMembershipField]{
			OrderBy: database.OrderBy[domain.TeamMembershipField]{
				Columns:   []database.Column[domain.TeamMembershipField]{database.Col(domain.TeamMembershipFieldTeamID)},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	held, err := stmts.ListAuthzAssignments(ctx, a.platformProjectID, domain.AuthzPrincipalTypeUser, userID, false)
	if err != nil {
		return nil, err
	}
	// Every team the person sees, and whether they admin it.
	now := time.Now()
	admins := make(map[string]bool, len(memberships.Items))
	for _, membership := range memberships.Items {
		admins[membership.TeamID] = false
	}
	for _, asgn := range held {
		if asgn.ScopeTeamID == nil {
			continue
		}
		for _, role := range domain.ProjectRoles {
			if asgn.HoldsTeamRole(*asgn.ScopeTeamID, role, now) {
				admins[*asgn.ScopeTeamID] = admins[*asgn.ScopeTeamID] || role == domain.ProjectRoleAdmin
			}
		}
	}
	teams := make([]domain.HoldableTeam, 0, len(admins))
	// The person's own teams, not a list the caller reads.
	listCtx := WithAuthzListUnrestricted(ctx)
	for ids := range slices.Chunk(slices.Sorted(maps.Keys(admins)), holdableTeamsPage) {
		active, err := stmts.ListTeams(listCtx, &database.ListOptions[domain.TeamField]{
			Filter: database.And(
				database.Equal(database.Col(domain.TeamFieldProjectID), a.platformProjectID),
				database.Equal(database.Col(domain.TeamFieldStatus), domain.TeamStatusActive.String()),
				database.Or(equalIDFilters(domain.TeamFieldID, ids)...),
			),
			Pagination: database.Page[domain.TeamField]{
				OrderBy: database.OrderBy[domain.TeamField]{
					Columns:   []database.Column[domain.TeamField]{database.Col(domain.TeamFieldID)},
					Direction: database.OrderAsc,
				},
			},
		})
		if err != nil {
			return nil, err
		}
		for _, team := range active.Items {
			teams = append(teams, domain.HoldableTeam{ID: team.ID, Admin: admins[team.ID]})
		}
	}
	return teams, nil
}

// DropProject revokes every role a platform user, team or agent holds on
// projectID, the team holding it included, records role_assignment.deleted
// for each, and removes the project from the registry of projects: what the
// platform does when the project's cell deleted it (ADR 103 §4). A project
// it knows nothing of is left as it is.
func (a PlatformAccess) DropProject(ctx context.Context, stmts AllStatements, projectID string) error {
	relations := []string{domain.AuthzTuplesetTeam, domain.ProjectRoleAdmin, domain.ProjectRoleEditor, domain.ProjectRoleViewer}
	for _, relation := range relations {
		held, err := stmts.ListActiveAuthzAssignmentsByRelation(ctx, projectID, "project", relation)
		if err != nil {
			return err
		}
		for _, asgn := range held {
			switch asgn.PrincipalType {
			case domain.AuthzPrincipalTypeUser, domain.AuthzPrincipalTypeTeam, domain.AuthzPrincipalTypeAgent:
				if err := a.Revoke(ctx, stmts, asgn); err != nil {
					return err
				}
			}
		}
	}
	if _, err := stmts.DeleteProjectRegistryEntry(ctx, projectID); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to remove the project from the registry of projects")
	}
	return nil
}

// Hold records teamID as the team that holds projectID (ADR 054 §2, ADR 103
// §4): the owning-team grant, the registry's holding team, and
// role_assignment.created in the platform's events. actorID, when set, is
// the person who claimed or created it. The returned grant's CreatedAt is
// when the team came to hold it.
func (a PlatformAccess) Hold(ctx context.Context, stmts AllStatements, projectID, teamID string, actorID *string) (*domain.AuthzAssignment, error) {
	asgn := domain.NewClaimTeamAssignment(projectID, teamID)
	if err := stmts.CreatePlatformGrant(ctx, asgn); err != nil {
		return nil, err
	}
	// The registry of projects records the team that holds the project
	// now (ADR 103 §1), in the transaction that grants it.
	if err := stmts.ClaimProjectRegistryEntry(ctx, projectID, teamID, asgn.CreatedAt); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to record the claim in the registry of projects")
	}
	var actorType *domain.EventActorType
	if actorID != nil {
		human := domain.EventActorTypeHuman
		actorType = &human
	}
	if err := a.emit(ctx, stmts, domain.EventTypeRoleAssignmentCreated, asgn, actorID, actorType); err != nil {
		return nil, err
	}
	return asgn, nil
}

// HoldingTeam returns the project's active owning-team grant, the claim's
// source of truth (ADR 046 / ADR 054 §2), or a NoRowFoundError while no team
// holds it.
func (a PlatformAccess) HoldingTeam(ctx context.Context, stmts interface {
	GetActiveOwningTeamGrant(ctx context.Context, projectID string) (*domain.AuthzAssignment, error)
}, projectID string) (*domain.AuthzAssignment, error) {
	return stmts.GetActiveOwningTeamGrant(ctx, projectID)
}

// TeamHoldsAProject reports whether the team holds any project.
func (a PlatformAccess) TeamHoldsAProject(ctx context.Context, stmts AllStatements, teamID string) (bool, error) {
	return stmts.HasActiveOwningTeamGrant(ctx, teamID)
}

// ProjectsHeldBy returns the projects the team holds, from its unrevoked
// grants.
func (a PlatformAccess) ProjectsHeldBy(ctx context.Context, stmts AllStatements, teamID string) ([]string, error) {
	grants, err := stmts.ListActiveAuthzAssignmentsByPrincipal(ctx, domain.AuthzPrincipalTypeTeam, teamID)
	if err != nil {
		return nil, err
	}
	var held []string
	for _, grant := range grants {
		if grant.ObjectType == "project" && grant.Relation == domain.AuthzTuplesetTeam {
			held = append(held, grant.ProjectID)
		}
	}
	return held, nil
}

// MyProjects pages the registry entries of the projects userID, homed in
// homeProjectID, can act on (ADR 053 §6, ADR 103 §4).
func (a PlatformAccess) MyProjects(ctx context.Context, stmts AllStatements, homeProjectID, userID string, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.ProjectRegistryEntry], error) {
	return stmts.ListMyProjects(ctx, homeProjectID, userID, opts)
}

// EveryProject pages every registry entry: what a platform admin can act on
// (ADR 075 §6).
func (a PlatformAccess) EveryProject(ctx context.Context, stmts AllStatements, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.ProjectRegistryEntry], error) {
	return stmts.ListProjectRegistry(ctx, opts)
}

// personalTeamRefusal is the refusal for a person GetPersonalTeamForUser
// found no personal team for in platformProjectID. Creating a project for a
// person refuses the same way a claim does, since it attaches the project to
// the same team.
//
// personalTeamRefusal splits the resolver's single not-found into the two states
// behind it. GetPersonalTeamForUser collapses them because the claim is refused
// either way, but a caller has to tell them apart: "you hold no membership at
// all" resolves itself, since the next sign-in provisions one (#527), while a
// membership that exists but is not active will not be provisioned around.
//
// What clears the second depends on the status, which is why it travels with
// the error rather than being summarised in it: `removed` follows a team or
// user deactivation and needs someone to restore the user's access (a user
// deactivation cascades without touching their teams, so the team itself may
// still be active), while `pending` is an invitation the user can still accept.
//
// This refines a verdict already reached; it does not revisit it. The two reads
// take separate snapshots under read-committed, so provisioning or a
// reactivation committing in between can show an *active* membership here even
// though the resolver just refused the claim. Reporting "not active: active"
// would be self-contradictory, so an active membership falls back to the
// original verdict: the refusal is then transient and the next attempt sees the
// team. (The same fallback covers an active membership on a deactivated team,
// which DeactivateTeam's cascade to removed should already prevent.)
func personalTeamRefusal(ctx context.Context, stmts interface {
	GetPersonalTeamMembership(ctx context.Context, projectID, userID string) (*domain.TeamMembership, error)
}, platformProjectID, userID string) error {
	membership, err := stmts.GetPersonalTeamMembership(ctx, platformProjectID, userID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrClaimNoPersonalTeam()
		}
		return err
	}
	if membership.Status == domain.MembershipStatusActive {
		return domain.ErrClaimNoPersonalTeam()
	}
	return domain.ErrPersonalTeamNotActive(membership.Status.String())
}

// requirePersonalTeamAdmin refuses attaching a project to the team
// GetPersonalTeamForUser resolved unless userID is its admin (ADR 099 §2).
// The owner keeps admin on their personal team unless a platform admin takes
// it, and then the team's projects are its admins', not theirs to add to.
func requirePersonalTeamAdmin(ctx context.Context, stmts interface {
	ListAuthzAssignments(ctx context.Context, projectID string, principalType domain.AuthzPrincipalType, principalID string, includeRevoked bool) ([]*domain.AuthzAssignment, error)
}, platformProjectID, teamID, userID string) error {
	held, err := stmts.ListAuthzAssignments(ctx, platformProjectID, domain.AuthzPrincipalTypeUser, userID, false)
	if err != nil {
		return err
	}
	now := time.Now()
	if slices.ContainsFunc(held, func(a *domain.AuthzAssignment) bool {
		return a.HoldsTeamRole(teamID, domain.ProjectRoleAdmin, now)
	}) {
		return nil
	}
	return domain.ErrClaimNoPersonalTeam().WithMessage(
		"The user is not the admin of their first team in the platform project, which would hold the project. Ask one of its admins to make them an admin of it.")
}

// ensureProjectOwnerRemains refuses removing userID when they are the last
// active admin of a project's team (ADR 099 §2, after ADR 054 §8). Project
// admin grants stay freely revocable, and suspending or deactivating a user is
// never refused. A project whose team already has no active admin is left
// alone. The affected project
// rows are locked in project id order before the decisive read, so two such
// removals cannot both commit.
//
// teamID limits the check to the projects that team owns, for a removal from
// that one team; "" checks every team, for a removal of the user. Call it
// before the write that drops the membership. For a removal from one team,
// call it after the read that shows the membership, so it counts that member.
//
// The rule is the platform's (ADR 103 §4): teams and the projects they hold
// are its data.
func ensureProjectOwnerRemains(ctx context.Context, stmts AllStatements, userID, teamID string) error {
	owned, err := lockProjectsOwnedThroughMember(ctx, stmts, userID, teamID)
	if err != nil || owned == 0 {
		return err
	}
	losing, err := stmts.ListProjectsLosingLastOwner(ctx, userID, teamID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to check project owners")
	}
	if len(losing) == 0 {
		return nil
	}
	slices.Sort(losing)
	losing = slices.Compact(losing)
	return domain.ErrProjectLastOwner(losing).WithMessage(projectLastOwnerMessage(losing))
}

func projectLastOwnerMessage(projectIDs []string) string {
	return "This user is the last active admin of the team that holds " + strings.Join(projectIDs, ", ") + ". Make another member the team's admin, then try again."
}

// lockProjectsOwnedThroughMember locks, in project id order, the rows of the
// projects whose owning team (teamID, or any for "") has userID as an active
// member, and returns how many it found. A caller that takes a membership row
// lock calls it first, the order [ensureProjectOwnerRemains] gives a removal.
func lockProjectsOwnedThroughMember(ctx context.Context, stmts AllStatements, userID, teamID string) (int, error) {
	owned, err := stmts.ListProjectsOwnedThroughMember(ctx, userID, teamID)
	if err != nil {
		return 0, domain.ErrInternal(err).WithMessage("failed to check project owners")
	}
	slices.Sort(owned)
	owned = slices.Compact(owned)
	for _, projectID := range owned {
		if err := stmts.LockProject(ctx, projectID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				continue
			}
			return 0, domain.ErrInternal(err).WithMessage("failed to check project owners")
		}
	}
	return len(owned), nil
}
