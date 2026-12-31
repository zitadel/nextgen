package authz

import (
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// ArgWriter is satisfied by each dialect's statementCompiler.
type ArgWriter interface {
	WriteString(string)
	WriteArg(any)
}

// Env adapts shared resolver SQL to one dialect (schema prefix + clock).
type Env struct {
	// Schema is table qualifier including trailing dot, or empty (e.g. "zitadel_nextgen.").
	Schema string
	// Now emits the dialect clock compared to expires_at.
	Now func(ArgWriter)
}

func writeTable(w ArgWriter, env Env, name string) {
	w.WriteString(env.Schema)
	w.WriteString(name)
}

func writeExpiresActive(w ArgWriter, env Env, alias string) {
	w.WriteString("(")
	w.WriteString(alias)
	w.WriteString(".expires_at IS NULL OR ")
	w.WriteString(alias)
	w.WriteString(".expires_at > ")
	env.Now(w)
	w.WriteString(")")
}

// WriteActiveSystemCatalogID emits SELECT id for the active system catalog.
func WriteActiveSystemCatalogID(w ArgWriter, env Env) {
	w.WriteString(`
SELECT id
FROM `)
	writeTable(w, env, "authz_catalogs")
	w.WriteString(`
WHERE catalog_kind = `)
	w.WriteArg(domain.AuthzCatalogKindSystem.String())
	w.WriteString(` AND owner_id = `)
	w.WriteArg(domain.SystemCatalogOwnerID)
	w.WriteString(` AND status = `)
	w.WriteArg(domain.AuthzCatalogStatusActive.String())
}

// writeCatalogID emits the catalog a check evaluates: catalogID when the
// caller pinned one, else the active system catalog as a scalar subquery. The
// resolver leaves it empty, so a check reads the catalog in its own statement
// instead of a separate round trip first. authz_catalogs_one_active keeps the
// subquery to at most one row; with none active it is NULL and nothing matches.
func writeCatalogID(w ArgWriter, env Env, catalogID string) {
	if catalogID != "" {
		w.WriteArg(catalogID)
		return
	}
	w.WriteString("(")
	WriteActiveSystemCatalogID(w, env)
	w.WriteString(")")
}

// WriteHasAuthzProjectFoothold emits SELECT (foothold).
// homeProjectID is the membership-edge project (empty falls back to projectID).
func WriteHasAuthzProjectFoothold(w ArgWriter, env Env, projectID, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) {
	w.WriteString("SELECT (")
	writePrincipalActiveAnd(w, env, domain.AuthzHomeProjectID(homeProjectID, projectID), principalType, principalID)
	writeFoothold(w, env, projectID, homeProjectID, principalType, principalID)
	w.WriteString(")")
}

// WriteCheckAuthz emits SELECT (allowed), (foothold), (platform_admin) in
// one round-trip.
//
// A Check that names a target (ResourceID, a by-id route after its RSI lookup)
// gets the target's foothold: only a path that could cover that resource turns
// a denial into 403, so a resource outside every authorized scope answers like
// an unknown id (ADR 053 §7). Without a target (creates, project operations,
// lists) the foothold stays project-wide; the list partial view depends on it.
//
// Both grant columns require the principal to be active (writePrincipalActiveAnd),
// so an inactive user answers like an unknown one.
//
// When params.PlatformAdminEligible() is true, the third column evaluates
// the platform operator path in the same round-trip only when direct grants did
// not allow (CASE WHEN allowed THEN FALSE ELSE … END), keeping PathGrant ahead
// of PathPlatformAdmin without extra work when grants already allow.
//
// _check is MATERIALIZED: the outer SELECT reads allowed twice, and an inlined
// CTE (Postgres 12+ inlines one referenced once) would copy the grant probes
// into both places and may run them twice.
func WriteCheckAuthz(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	if params.PlatformAdminEligible() {
		w.WriteString("WITH _check AS MATERIALIZED (SELECT (")
		writePrincipalActiveAnd(w, env, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
		writeCheckAllowed(w, env, params)
		w.WriteString(") AS allowed, (")
		writePrincipalActiveAnd(w, env, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
		if params.ResourceID != "" {
			writeTargetFoothold(w, env, params)
		} else {
			writeFoothold(w, env, params.ProjectID, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
		}
		w.WriteString(") AS foothold) SELECT allowed, foothold, CASE WHEN allowed THEN FALSE ELSE ")
		writePlatformAdminExists(w, env, params.PlatformCheckParams())
		w.WriteString(" END FROM _check")
		return
	}
	w.WriteString("SELECT (")
	writePrincipalActiveAnd(w, env, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
	writeCheckAllowed(w, env, params)
	w.WriteString("), (")
	writePrincipalActiveAnd(w, env, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
	if params.ResourceID != "" {
		writeTargetFoothold(w, env, params)
	} else {
		writeFoothold(w, env, params.ProjectID, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
	}
	w.WriteString("), FALSE")
}

// writePrincipalActiveAnd opens every read that decides what a principal may
// do: a user principal holds nothing unless they are active in their home
// project (ADR 053 §3 and §4, #1234). Deactivation deletes the user's
// membership edges, which closes the team paths, but leaves their direct
// assignments in place, and the sessions minted for the user survive it
// (#553). Only this read stops those assignments from counting. A user with no
// row in the home project fails it too: an identifier is not proof that the
// principal exists.
//
// Other principal types have no user row and emit nothing. For a user it emits
// writeUserActiveExists followed by " AND ", so the caller writes the condition
// it guards next. The read names no outer row, so a planner evaluates it once
// per statement, not once per listed row.
func writePrincipalActiveAnd(w ArgWriter, env Env, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) {
	if principalType != domain.AuthzPrincipalTypeUser {
		return
	}
	writeUserActiveExists(w, env, homeProjectID, principalID)
	w.WriteString(`
    AND `)
}

// writeUserActiveExists emits EXISTS (…) for "userID is active in projectID":
// one primary-key read on users (project_id, id). The platform admin path
// asks it of the platform project (ADR 075 §3), every other path of the
// principal's home project (writePrincipalActiveAnd).
func writeUserActiveExists(w ArgWriter, env Env, projectID, userID string) {
	w.WriteString(`EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "users")
	w.WriteString(` u
        WHERE u.project_id = `)
	w.WriteArg(projectID)
	w.WriteString(`
          AND u.id = `)
	w.WriteArg(userID)
	w.WriteString(`
          AND u.status = `)
	w.WriteArg(domain.UserStatusActive.String())
	w.WriteString(`
    )`)
}

// writeTeamActiveExists emits EXISTS (…) for "the team is active in its
// project": one primary-key read on teams (project_id, id). A team gives a user
// something only while it is active (ADR 053 §4), whether through a membership
// edge or a role held on it. Deactivating a team also deletes its edges and
// revokes its roles; this read keeps the rule true for rows that survive.
// Both arguments are raw SQL column references.
func writeTeamActiveExists(w ArgWriter, env Env, projectIDExpr, teamIDExpr string) {
	w.WriteString(`EXISTS (
            SELECT 1
            FROM `)
	writeTable(w, env, "teams")
	w.WriteString(` active_team
            WHERE active_team.project_id = ` + projectIDExpr + `
              AND active_team.id = ` + teamIDExpr + `
              AND active_team.status = '` + domain.TeamStatusActive.String() + `'
          )`)
}

func writeCheckAllowed(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	w.WriteString("(")
	writeProjectScopedClosureExists(w, env, params)
	w.WriteString(" OR ")
	writeFullTTUExists(w, env, params)
	if params.ResourceTeamID != "" {
		w.WriteString(" OR ")
		writeScopedClosureExists(w, env, params, "team", "")
		// writeScopedClosureExists for team expects a SQL expr; bind ResourceTeamID.
	}
	if params.ResourceID != "" {
		w.WriteString(" OR ")
		writeScopedClosureExists(w, env, params, "resource", "")
	}
	w.WriteString(")")
	if params.ConstraintTeamID != "" && params.ResourceID != "" {
		w.WriteString(" AND ")
		writeCheckedObjectInConstraintTeam(w, env, params)
	}
}

// WriteListAuthzObjectIDs emits SELECT resource_id … ORDER BY resource_id.
func WriteListAuthzObjectIDs(w ArgWriter, env Env, params domain.AuthzListObjectsParams) {
	w.WriteString(`
SELECT r.resource_id
FROM `)
	writeTable(w, env, "resource_scope_index")
	w.WriteString(` r
WHERE `)
	writePrincipalActiveAnd(w, env, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
	writeListAuthzRSIBase(w, env, params, "", func() {
		writeConstantVisibilityArms(w, env, params.AuthzCheckParams)
		w.WriteString(`
    OR `)
		writeCorrelatedVisibilityArms(w, env, params.AuthzCheckParams)
	})
	w.WriteString(`
ORDER BY r.resource_id`)
}

// WriteListAuthzExistsPredicate emits the per-row visibility test for a
// management list. outerResourceIDExpr is a raw SQL column reference
// (e.g. "zitadel_nextgen.teams.id").
//
// The constant arms are lifted out of the correlated subquery by the
// distributive law, so a planner evaluates them once rather than per listed row:
//
//	EXISTS(base AND (C OR Q))  ==  (C AND EXISTS(base)) OR EXISTS(base AND Q)
//
// `C AND EXISTS(base)` is required, not cosmetic: an object with no RSI row must
// stay invisible even when C is true, so C alone can never grant it.
//
// The principal's status test (writePrincipalActiveAnd) is constant too, so it
// leads the whole predicate rather than repeating inside either half.
func WriteListAuthzExistsPredicate(w ArgWriter, env Env, outerResourceIDExpr string, params domain.AuthzListObjectsParams) {
	w.WriteString(`(`)
	writePrincipalActiveAnd(w, env, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
	w.WriteString(`((`)
	writeConstantVisibilityArms(w, env, params.AuthzCheckParams)
	w.WriteString(`)
  AND `)
	writeListAuthzRSIExists(w, env, params, outerResourceIDExpr, nil)
	w.WriteString(`
  OR `)
	writeListAuthzRSIExists(w, env, params, outerResourceIDExpr, func() {
		writeCorrelatedVisibilityArms(w, env, params.AuthzCheckParams)
	})
	w.WriteString(`))`)
}

// writeListAuthzRSIExists wraps one half of the lifted predicate in
// EXISTS (SELECT 1 FROM RSI r WHERE …). Pass nil arms for the existence-only
// half. outerResourceIDExpr must not be empty here: dropping the correlation
// would collapse the half to "does any RSI row exist for this project and
// kind", which admits every row.
func writeListAuthzRSIExists(w ArgWriter, env Env, params domain.AuthzListObjectsParams, outerResourceIDExpr string, arms func()) {
	w.WriteString(`EXISTS (
SELECT 1
FROM `)
	writeTable(w, env, "resource_scope_index")
	w.WriteString(` r
WHERE `)
	writeListAuthzRSIBase(w, env, params, outerResourceIDExpr, arms)
	w.WriteString(`
)`)
}

// writeListAuthzRSIBase writes the RSI row filter every caller starts from, plus
// the constraint-team clause every caller ends with. Both decide who can see
// what, on the materialising path and the EXISTS path alike, so they have one
// definition rather than a copy per caller. When outerResourceIDExpr is
// non-empty, r.resource_id is correlated to that outer column.
func writeListAuthzRSIBase(w ArgWriter, env Env, params domain.AuthzListObjectsParams, outerResourceIDExpr string, arms func()) {
	if outerResourceIDExpr != "" {
		w.WriteString(`r.resource_id = `)
		w.WriteString(outerResourceIDExpr)
		w.WriteString(`
  AND `)
	}
	w.WriteString(`r.project_id = `)
	w.WriteArg(params.ProjectID)
	w.WriteString(`
  AND r.resource_kind = `)
	w.WriteArg(params.ResourceKind.String())
	if arms != nil {
		w.WriteString(`
  AND (
    `)
		arms()
		w.WriteString(`
  )`)
	}
	// Correlated to r, so it belongs to whichever RSI subquery is being written
	// and cannot be distributed out of either half of the lift.
	if params.ConstraintTeamID != "" {
		w.WriteString(`
  AND `)
		writeListedObjectInConstraintTeam(w, env, params)
	}
}

// writeConstantVisibilityArms writes the arms that cannot reference r: their
// truth value is fixed once the bind arguments are bound. The platform admin
// arm joins them for a user homed in the platform project, so a materialized
// list agrees with the resolver's Check, which asks it second (ADR 075 §3).
func writeConstantVisibilityArms(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	writeProjectScopedClosureExists(w, env, params)
	w.WriteString(`
    OR `)
	writeFullTTUExists(w, env, params)
	if params.PlatformAdminEligible() {
		w.WriteString(`
    OR `)
		writePlatformAdminExists(w, env, params.PlatformCheckParams())
	}
}

// writeCorrelatedVisibilityArms writes the arms that do reference r, and so must
// be evaluated against each candidate row.
func writeCorrelatedVisibilityArms(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	w.WriteString(`(
        r.team_id IS NOT NULL
        AND `)
	writeScopedClosureExists(w, env, params, "team", "r.team_id")
	w.WriteString(`
    )
    OR `)
	writeScopedClosureExists(w, env, params, "resource", "r.resource_id")
	// A team's own roles open the team (ADR 099 §1), as the by-id team gate's
	// second Check does. Team relations carry the project roles' names.
	if params.PrincipalType == domain.AuthzPrincipalTypeUser && params.ObjectType == "project" &&
		slices.Contains(domain.ProjectRoles, params.Relation) {
		w.WriteString(`
    OR (
        r.resource_kind = 'team'
        AND `)
		writeTeamRoleExists(w, env, params.CatalogID, params.HomeProjectID(), "r.resource_id", params.PrincipalID, "'team'", "'"+params.Relation+"'")
		w.WriteString(`
    )`)
	}
}

// writeCheckedObjectInConstraintTeam is the per-object sk_team_ compensating
// constraint for Check: the ResourceID is a member of ConstraintTeamID, is
// the team itself, or (non-user kinds) ResourceTeamID matches RSI.team_id.
func writeCheckedObjectInConstraintTeam(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	w.WriteString("(")
	writeUserMembershipInTeam(w, env, params.ProjectID, "", params.ConstraintTeamID, "", params.ResourceID)
	w.WriteString(" OR ")
	w.WriteArg(params.ResourceID)
	w.WriteString(" = ")
	w.WriteArg(params.ConstraintTeamID)
	if params.ResourceTeamID != "" {
		w.WriteString(" OR ")
		w.WriteArg(params.ResourceTeamID)
		w.WriteString(" = ")
		w.WriteArg(params.ConstraintTeamID)
	}
	w.WriteString(")")
}

// writeListedObjectInConstraintTeam filters list/EXISTS rows to the token team.
// Users are not team-keyed in RSI — membership edges are the source of truth.
// The RSI.team_id disjunct is gated off user and team kinds so a stray
// team_id on a user row cannot skip the membership edge.
func writeListedObjectInConstraintTeam(w ArgWriter, env Env, params domain.AuthzListObjectsParams) {
	w.WriteString("(")
	w.WriteString("(r.resource_kind = ")
	w.WriteArg(domain.ResourceKindUser.String())
	w.WriteString(" AND ")
	writeUserMembershipInTeam(w, env, params.ProjectID, "", params.ConstraintTeamID, "r.resource_id", "")
	w.WriteString(") OR (r.resource_kind = ")
	w.WriteArg(domain.ResourceKindTeam.String())
	w.WriteString(" AND r.resource_id = ")
	w.WriteArg(params.ConstraintTeamID)
	w.WriteString(") OR (r.resource_kind <> ")
	w.WriteArg(domain.ResourceKindUser.String())
	w.WriteString(" AND r.resource_kind <> ")
	w.WriteArg(domain.ResourceKindTeam.String())
	w.WriteString(" AND r.team_id IS NOT NULL AND r.team_id = ")
	w.WriteArg(params.ConstraintTeamID)
	w.WriteString("))")
}

// writeUserMembershipInTeam emits EXISTS on authz_membership_edges: user is a
// member of a team. setIDExpr / memberIDExpr are raw SQL column refs; when
// empty, setID / memberID are bound arguments. Check, List, TTU, and
// principal-match all use this helper so ADR 053's home-project switch is one edit.
//
// The correlated EXISTS is the shape that performs, not a style choice.
// Rewriting it as `set IN (SELECT e.set_id …)` sends the Spanner emulator's
// planner pathological on the management-list predicate:
// TestListAuthzTeamScopedOnlyPartialView ran 9m26s and timed out the lane, the
// same class of planner blowup recorded in the #1007 / #1008 / #1009 history.
// This shape is the one CI has proven; do not change it without a green Spanner
// lane.
//
// Be aware that this test no longer catches it as sharply. It accounted for 94%
// of the internal/api/integration_test package, so it was made serial, and
// tests now delete their own projects when they finish. It therefore meets an
// almost empty database instead of everything the package accumulated. The
// blowup needs rows to show, so what is left is the Spanner lane's overall
// duration. The other tests still run list predicates while the parallel phase
// fills the tables, so a rewrite of this shape should still show up as the lane
// getting dramatically slower rather than as one named test failing.
//
// Authorized-project discovery has no outer row to correlate to, so it writes
// the IN form itself over writeMembershipEdgeMatch. The edge conditions live in
// that one emitter, so the two read paths still cannot answer "whose grant is
// this" differently.
func writeUserMembershipInTeam(w ArgWriter, env Env, projectID, setIDExpr, setID, memberIDExpr, memberID string) {
	w.WriteString(`EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "authz_membership_edges")
	w.WriteString(` e
        WHERE `)
	writeMembershipEdgeMatch(w, env, projectID, setIDExpr, setID, memberIDExpr, memberID)
	w.WriteString(`
    )`)
}

// writeMembershipEdgeMatch emits the authz_membership_edges row conditions that
// decide team membership, on the fixed alias e, the team being active among
// them (writeTeamActiveExists). Membership is read in one
// project only: ADR 053 §3 makes that the principal's home project, never the
// project being authorized.
//
// An empty setIDExpr and setID pair omits the set filter. That is the discovery
// arm, which selects e.set_id instead of testing it; every other caller passes a
// set and gets the full match.
func writeMembershipEdgeMatch(w ArgWriter, env Env, projectID, setIDExpr, setID, memberIDExpr, memberID string) {
	writeMembershipEdgeMatchIn(w, env, "", projectID, setIDExpr, setID, memberIDExpr, memberID)
}

// writeMembershipEdgeMatchIn is writeMembershipEdgeMatch with the home project
// as an expression or an argument, like the set. An empty member pair omits
// the member filter, for a caller that ranges over members itself.
func writeMembershipEdgeMatchIn(w ArgWriter, env Env, projectIDExpr, projectID, setIDExpr, setID, memberIDExpr, memberID string) {
	w.WriteString(`e.project_id = `)
	writeExprOrArg(w, projectIDExpr, projectID)
	w.WriteString(`
          AND e.set_type = 'team'`)
	if setIDExpr != "" || setID != "" {
		w.WriteString(`
          AND e.set_id = `)
		writeExprOrArg(w, setIDExpr, setID)
	}
	w.WriteString(`
          AND e.member_type = 'user'`)
	if memberIDExpr != "" || memberID != "" {
		w.WriteString(`
          AND e.member_id = `)
		writeExprOrArg(w, memberIDExpr, memberID)
	}
	w.WriteString(`
          AND `)
	writeTeamActiveExists(w, env, "e.project_id", "e.set_id")
}

// writeDirectPrincipal emits the principal identity test on an assignment row:
// the grant is held by this principal itself, with no set expansion.
func writeDirectPrincipal(w ArgWriter, alias, principalType, principalID string) {
	w.WriteString(alias)
	w.WriteString(`.principal_type = `)
	w.WriteArg(principalType)
	w.WriteString(` AND `)
	w.WriteString(alias)
	w.WriteString(`.principal_id = `)
	w.WriteArg(principalID)
}

func writeExprOrArg(w ArgWriter, expr, arg string) {
	if expr != "" {
		w.WriteString(expr)
		return
	}
	w.WriteArg(arg)
}

func writeFoothold(w ArgWriter, env Env, projectID, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) {
	ptype := principalType.String()
	home := domain.AuthzHomeProjectID(homeProjectID, projectID)
	w.WriteString(`(
    EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` a
        WHERE a.project_id = `)
	w.WriteArg(projectID)
	w.WriteString(`
          AND a.revoked_at IS NULL
          AND `)
	writeExpiresActive(w, env, "a")
	w.WriteString(`
          AND `)
	// Assignments stay on the protected project. Team expand reads
	// authz_membership_edges in the principal's home project (ADR 053).
	writePrincipalMatch(w, env, "a", ptype, principalID, home)
	w.WriteString(`
    )
    OR EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "authz_membership_edges")
	w.WriteString(` e
        WHERE e.project_id = `)
	w.WriteArg(projectID)
	w.WriteString(`
          AND e.member_type = 'user'
          AND e.member_id = `)
	w.WriteArg(principalID)
	w.WriteString(`
          AND `)
	w.WriteArg(ptype)
	w.WriteString(` = 'user'
          AND `)
	writeTeamActiveExists(w, env, "e.project_id", "e.set_id")
	w.WriteString(`
    )
    OR `)
	writeTeamRoleFoothold(w, env, projectID, home, ptype, principalID)
	w.WriteString(`
)`)
}

// writeTeamRoleFoothold emits EXISTS (…) for "the user holds a role on the
// project's team" (ADR 099 §1): the role reaches the whole project, so it is a
// foothold there as a project-wide assignment is.
func writeTeamRoleFoothold(w ArgWriter, env Env, projectID, homeProjectID, principalType, principalID string) {
	w.WriteString(`(`)
	w.WriteArg(principalType)
	w.WriteString(` = 'user' AND EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` ts
        JOIN `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` tr
          ON  tr.project_id = `)
	w.WriteArg(homeProjectID)
	w.WriteString(`
          AND tr.object_type = 'team'
          AND tr.scope_kind = 'team'
          AND tr.scope_team_id = ts.principal_id
          AND tr.principal_type = 'user'
          AND tr.principal_id = `)
	w.WriteArg(principalID)
	w.WriteString(`
          AND tr.revoked_at IS NULL
          AND `)
	writeExpiresActive(w, env, "tr")
	w.WriteString(`
        WHERE ts.project_id = `)
	w.WriteArg(projectID)
	w.WriteString(`
          AND ts.object_type = 'project'
          AND ts.relation = 'team'
          AND ts.principal_type = 'team'
          AND ts.revoked_at IS NULL
          AND `)
	writeTeamActiveExists(w, env, "tr.project_id", "tr.scope_team_id")
	w.WriteString(`
    ))`)
}

// writeTargetFoothold is writeFoothold narrowed to one target: an active
// assignment whose scope covers it (project-wide, its team, or the resource
// itself), a membership of the user in the target team or the target's team,
// or the user's own record.
func writeTargetFoothold(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	ptype := params.PrincipalType.String()
	w.WriteString(`(
    EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` a
        WHERE a.project_id = `)
	w.WriteArg(params.ProjectID)
	w.WriteString(`
          AND a.revoked_at IS NULL
          AND `)
	writeExpiresActive(w, env, "a")
	w.WriteString(`
          AND (a.scope_kind = 'project'`)
	if params.ResourceTeamID != "" {
		w.WriteString(`
               OR (a.scope_kind = 'team' AND a.scope_team_id = `)
		w.WriteArg(params.ResourceTeamID)
		w.WriteString(`)`)
	}
	w.WriteString(`
               OR (a.scope_kind = 'resource' AND a.scope_resource_id = `)
	w.WriteArg(params.ResourceID)
	w.WriteString(`))
          AND `)
	writePrincipalMatch(w, env, "a", ptype, params.PrincipalID, params.HomeProjectID())
	w.WriteString(`
    )
    OR EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "authz_membership_edges")
	w.WriteString(` e
        WHERE e.project_id = `)
	w.WriteArg(params.ProjectID)
	w.WriteString(`
          AND e.member_type = 'user'
          AND e.member_id = `)
	w.WriteArg(params.PrincipalID)
	w.WriteString(`
          AND `)
	w.WriteArg(ptype)
	w.WriteString(` = 'user'
          AND e.set_type = 'team'
          AND (e.set_id = `)
	w.WriteArg(params.ResourceID)
	if params.ResourceTeamID != "" {
		w.WriteString(` OR e.set_id = `)
		w.WriteArg(params.ResourceTeamID)
	}
	w.WriteString(`)
          AND `)
	writeTeamActiveExists(w, env, "e.project_id", "e.set_id")
	w.WriteString(`
    )
    OR (`)
	w.WriteArg(ptype)
	w.WriteString(` = 'user' AND `)
	w.WriteArg(params.ResourceID)
	w.WriteString(` = `)
	w.WriteArg(params.PrincipalID)
	w.WriteString(`)
    OR `)
	writeTeamRoleFoothold(w, env, params.ProjectID, params.HomeProjectID(), ptype, params.PrincipalID)
	w.WriteString(`
)`)
}

func writeProjectScopedClosureExists(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	writeScopedClosureExists(w, env, params, "project", "")
}

func writeScopedClosureExists(w ArgWriter, env Env, params domain.AuthzCheckParams, scopeKind, scopeIDExpr string) {
	home := params.HomeProjectID()
	ptype := params.PrincipalType.String()

	w.WriteString(`EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` a
        JOIN `)
	writeTable(w, env, "authz_relation_closure")
	w.WriteString(` c
          ON  c.catalog_id       = a.catalog_id
          AND c.from_object_type = a.object_type
          AND c.from_relation    = a.relation
          AND c.to_object_type   = `)
	w.WriteArg(params.ObjectType)
	w.WriteString(`
          AND c.to_relation      = `)
	w.WriteArg(params.Relation)
	w.WriteString(`
        WHERE a.project_id = `)
	w.WriteArg(params.ProjectID)
	w.WriteString(`
          AND a.catalog_id = `)
	writeCatalogID(w, env, params.CatalogID)
	w.WriteString(`
          AND a.revoked_at IS NULL
          AND `)
	writeExpiresActive(w, env, "a")
	w.WriteString(`
          AND `)
	switch scopeKind {
	case "project":
		w.WriteString("a.scope_kind = 'project'")
	case "team":
		w.WriteString("a.scope_kind = 'team' AND a.scope_team_id = ")
		if scopeIDExpr != "" {
			w.WriteString(scopeIDExpr)
		} else {
			w.WriteArg(params.ResourceTeamID)
		}
	case "resource":
		w.WriteString("a.scope_kind = 'resource' AND a.scope_resource_id = ")
		if scopeIDExpr != "" {
			w.WriteString(scopeIDExpr)
		} else {
			w.WriteArg(params.ResourceID)
		}
	default:
		panic("unknown scope kind " + scopeKind)
	}
	w.WriteString(`
          AND `)
	writePrincipalMatch(w, env, "a", ptype, params.PrincipalID, home)
	w.WriteString(`
    )`)
}

// writeFullTTUExists is the tuple-to-userset arm of a Check. The edge is
// matched through the relation closure rather than by name: a TTU written on
// `admin` also answers `editor` and `viewer` checks when the catalog closes
// admin to those, exactly as a direct `admin` assignment does through
// writeScopedClosureExists. The compiler records computed usersets only in the
// closure (compiler.go: "TTU and userset references … remain in the query
// plan"), so without this join an inherited relation would never see the edge.
func writeFullTTUExists(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	home := params.HomeProjectID()
	ptype := params.PrincipalType.String()

	w.WriteString(`EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "authz_expression_edges")
	w.WriteString(` edge
        JOIN `)
	writeTable(w, env, "authz_relation_closure")
	w.WriteString(` ec
          ON  ec.catalog_id       = edge.catalog_id
          AND ec.from_object_type = edge.object_type
          AND ec.from_relation    = edge.relation
          AND ec.to_object_type   = `)
	w.WriteArg(params.ObjectType)
	w.WriteString(`
          AND ec.to_relation      = `)
	w.WriteArg(params.Relation)
	w.WriteString(`
        JOIN `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` ts
          ON  ts.catalog_id  = edge.catalog_id
          AND ts.object_type = edge.tupleset_object_type
          AND ts.relation    = edge.tupleset_relation
          AND ts.principal_type = edge.source_object_type
          AND ts.project_id  = `)
	w.WriteArg(params.ProjectID)
	w.WriteString(`
          AND ts.revoked_at IS NULL
          AND `)
	writeExpiresActive(w, env, "ts")
	w.WriteString(`
        WHERE edge.catalog_id = `)
	writeCatalogID(w, env, params.CatalogID)
	w.WriteString(`
          AND edge.object_type = `)
	w.WriteArg(params.ObjectType)
	w.WriteString(`
          AND edge.kind = 'tuple_to_userset'
          AND (
                (
                    edge.source_object_type = 'team'
                AND edge.source_relation = 'member'
                AND ts.principal_type = 'team'
                AND `)
	w.WriteArg(ptype)
	w.WriteString(` = 'user'
                AND `)
	writeUserMembershipInTeam(w, env, home, "ts.principal_id", "", "", params.PrincipalID)
	w.WriteString(`
                )
             OR EXISTS (
                    SELECT 1
                    FROM `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` a
                    JOIN `)
	writeTable(w, env, "authz_relation_closure")
	w.WriteString(` c
                      ON  c.catalog_id       = a.catalog_id
                      AND c.from_object_type = a.object_type
                      AND c.from_relation    = a.relation
                      AND c.to_object_type   = edge.source_object_type
                      AND c.to_relation      = edge.source_relation
                    WHERE a.project_id = `)
	w.WriteArg(params.ProjectID)
	w.WriteString(`
                      AND a.catalog_id = `)
	writeCatalogID(w, env, params.CatalogID)
	w.WriteString(`
                      AND a.revoked_at IS NULL
                      AND `)
	writeExpiresActive(w, env, "a")
	w.WriteString(`
                      AND `)
	writePrincipalMatch(w, env, "a", ptype, params.PrincipalID, home)
	w.WriteString(`
                      AND `)
	writeTTUScopeMatch(w, "a", "ts", "edge")
	w.WriteString(`
                )
             OR (
                    edge.source_object_type = 'team'
                AND ts.principal_type = 'team'
                AND `)
	w.WriteArg(ptype)
	w.WriteString(` = 'user'
                AND `)
	writeTeamRoleExists(w, env, params.CatalogID, home, "ts.principal_id", params.PrincipalID, "edge.source_object_type", "edge.source_relation")
	w.WriteString(`
                )
          )
    )`)
}

// writeTeamRoleExists emits EXISTS (…) for "userID holds a team role that
// closes to toTypeExpr.toRelationExpr on the team teamIDExpr" (ADR 099 §1): a
// direct, unrevoked, unexpired user assignment on object type team, scoped to
// that team, in the team's own project, which is the principal's home project
// as for membership edges (ADR 053 §3), while that team is active.
func writeTeamRoleExists(w ArgWriter, env Env, catalogID, homeProjectID, teamIDExpr, userID, toTypeExpr, toRelationExpr string) {
	w.WriteString(`EXISTS (
                    SELECT 1
                    FROM `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` tr
                    JOIN `)
	writeTable(w, env, "authz_relation_closure")
	w.WriteString(` trc
                      ON  trc.catalog_id       = tr.catalog_id
                      AND trc.from_object_type = tr.object_type
                      AND trc.from_relation    = tr.relation
                      AND trc.to_object_type   = ` + toTypeExpr + `
                      AND trc.to_relation      = ` + toRelationExpr + `
                    WHERE tr.project_id = `)
	w.WriteArg(homeProjectID)
	w.WriteString(`
                      AND tr.catalog_id = `)
	writeCatalogID(w, env, catalogID)
	w.WriteString(`
                      AND tr.object_type = 'team'
                      AND tr.scope_kind = 'team'
                      AND tr.scope_team_id = ` + teamIDExpr + `
                      AND tr.principal_type = 'user'
                      AND tr.principal_id = `)
	w.WriteArg(userID)
	w.WriteString(`
                      AND tr.revoked_at IS NULL
                      AND `)
	writeExpiresActive(w, env, "tr")
	w.WriteString(`
                      AND `)
	writeTeamActiveExists(w, env, "tr.project_id", "tr.scope_team_id")
	w.WriteString(`
                )`)
}

// writeTTUScopeMatch emits the rule tying a user-side assignment to the tupleset
// row it borrows from: the assignment is scoped at that exact team, at that
// exact resource, or project-wide on the edge's source object type.
//
// Shared with authorized-project discovery, which walks the same bounded
// tuple-to-userset path from the other end (ADR 053 §6). aAlias is the user-side
// assignment, tsAlias the tupleset assignment, edgeAlias the expression edge.
// The indentation is the resolver's; discovery inherits it, which costs nothing.
func writeTTUScopeMatch(w ArgWriter, aAlias, tsAlias, edgeAlias string) {
	w.WriteString(`(
                            (` + aAlias + `.scope_kind = 'team' AND ` + aAlias + `.scope_team_id = ` + tsAlias + `.principal_id)
                         OR (` + aAlias + `.scope_kind = 'resource' AND ` + aAlias + `.scope_resource_id = ` + tsAlias + `.principal_id)
                         OR (` + aAlias + `.scope_kind = 'project' AND ` + aAlias + `.object_type = ` + edgeAlias + `.source_object_type)
                      )`)
}

func writePrincipalMatch(w ArgWriter, env Env, alias, principalType, principalID, homeProjectID string) {
	w.WriteString(`(
                (`)
	writeDirectPrincipal(w, alias, principalType, principalID)
	// A role held on a team is a direct assignment too, and counts only while
	// that team is active (ADR 053 §4). It lives in the team's own project.
	w.WriteString(`
                AND (` + alias + `.object_type <> 'team' OR ` + alias + `.scope_kind <> 'team' OR `)
	writeTeamActiveExists(w, env, alias+".project_id", alias+".scope_team_id")
	w.WriteString(`)`)
	w.WriteString(`)
             OR (
                    `)
	w.WriteArg(principalType)
	w.WriteString(` = 'user'
                AND `)
	w.WriteString(alias)
	w.WriteString(`.principal_type = 'team'
                AND `)
	writeUserMembershipInTeam(w, env, homeProjectID, alias+".principal_id", "", "", principalID)
	w.WriteString(`
             )
          )`)
}
