package authz

import (
	"github.com/zitadel/nextgen/internal/domain"
)

// A platform principal's grant set (ADR 103 §3) stands in for every arm of a
// check that reads the platform's rows: the principal's status in its home
// project, its team memberships there, its team roles and the team holding
// the project, the platform admin path. The arms written here read only the
// grants, bound as a VALUES list, and the catalog's closure, so a server
// that holds none of the platform's rows answers as one that holds them.
//
// The VALUES list's columns are column1 (the relation), column2 (the
// path's rank, domain.AuthzGrantPath.Rank) and, for grants narrowed to a team
// or a resource, column3 (its id): the names PostgreSQL and SQLite both give
// an unaliased VALUES list.

// GrantSetActiveRow is the path column of the row WriteAuthzGrantSet adds
// for an active user: no grant, the user's status.
const GrantSetActiveRow domain.AuthzGrantPath = "active"

// writeGrantValues emits (VALUES (relation, rank[, scope id]), …) AS g for
// grants, which must not be empty.
func writeGrantValues(w ArgWriter, grants []domain.AuthzGrant, withScope bool) {
	w.WriteString("(VALUES ")
	for i, g := range grants {
		if i > 0 {
			w.WriteString(", ")
		}
		w.WriteString("(CAST(")
		w.WriteArg(g.Relation)
		w.WriteString(" AS TEXT), CAST(")
		w.WriteArg(g.Path.Rank())
		w.WriteString(" AS INTEGER)")
		if withScope {
			w.WriteString(", CAST(")
			w.WriteArg(g.ScopeID)
			w.WriteString(" AS TEXT)")
		}
		w.WriteString(")")
	}
	w.WriteString(") AS g")
}

// writeGrantClosureFrom emits FROM the grants JOIN the closure rows that
// turn a grant's project relation into params' ObjectType.Relation: the
// project-scoped closure arm of a check (writeProjectScopedClosureExists),
// with the grants in place of the assignment rows.
func writeGrantClosureFrom(w ArgWriter, env Env, params domain.AuthzCheckParams, grants []domain.AuthzGrant, withScope bool) {
	w.WriteString(`
        FROM `)
	writeGrantValues(w, grants, withScope)
	w.WriteString(`
        JOIN `)
	writeTable(w, env, "authz_relation_closure")
	w.WriteString(` c
          ON  c.catalog_id       = `)
	writeCatalogID(w, env, params.CatalogID)
	w.WriteString(`
          AND c.from_object_type = 'project'
          AND c.from_relation    = g.column1
          AND c.to_object_type   = `)
	w.WriteArg(params.ObjectType)
	w.WriteString(`
          AND c.to_relation      = `)
	w.WriteArg(params.Relation)
}

// writeGrantClosureExists emits EXISTS (…) for "a grant of grants closes to
// params' ObjectType.Relation", or FALSE for no grants.
func writeGrantClosureExists(w ArgWriter, env Env, params domain.AuthzCheckParams, grants []domain.AuthzGrant) {
	if len(grants) == 0 {
		w.WriteString("FALSE")
		return
	}
	w.WriteString(`EXISTS (
        SELECT 1`)
	writeGrantClosureFrom(w, env, params, grants, false)
	w.WriteString(`
    )`)
}

// writeScopedGrantClosureExists is writeGrantClosureExists for grants
// narrowed to one team or resource each, matched against scopeIDExpr, a
// column of the listed row (r.team_id, r.resource_id): the correlated arms
// of a list (writeCorrelatedVisibilityArms). FALSE for no grants.
func writeScopedGrantClosureExists(w ArgWriter, env Env, params domain.AuthzCheckParams, grants []domain.AuthzGrant, scopeIDExpr string) {
	if len(grants) == 0 {
		w.WriteString("FALSE")
		return
	}
	w.WriteString(`EXISTS (
        SELECT 1`)
	writeGrantClosureFrom(w, env, params, grants, true)
	w.WriteString(`
        WHERE g.column3 = ` + scopeIDExpr + `
    )`)
}

// writeCorrelatedGrantArms is writeCorrelatedVisibilityArms for a grant set:
// the grants narrowed to the listed row's team or to the row itself (FALSE
// for none). A platform principal's team roles open no team of another
// project, so the team-role arm has no counterpart.
func writeCorrelatedGrantArms(w ArgWriter, env Env, params domain.AuthzCheckParams, grants []domain.AuthzGrant) {
	w.WriteString(`(r.team_id IS NOT NULL AND `)
	writeScopedGrantClosureExists(w, env, params, domain.GrantsScoped(grants, domain.AuthzScopeKindTeam), "r.team_id")
	w.WriteString(`)
    OR `)
	writeScopedGrantClosureExists(w, env, params, domain.GrantsScoped(grants, domain.AuthzScopeKindResource), "r.resource_id")
}

// WriteCheckAuthzGrants emits SELECT the smallest path rank among grants
// that close to params' ObjectType.Relation, NULL when none does: which path
// allows, in ADR 075 §3's order. grants are those the check reads
// (AuthzCheckParams.CheckGrants) and must not be empty.
func WriteCheckAuthzGrants(w ArgWriter, env Env, params domain.AuthzCheckParams, grants []domain.AuthzGrant) {
	w.WriteString(`SELECT MIN(g.column2)`)
	writeGrantClosureFrom(w, env, params, grants, false)
}

// splitGrants is grants without and with the platform admin path.
func splitGrants(grants []domain.AuthzGrant) (project, platform []domain.AuthzGrant) {
	for _, g := range grants {
		if g.Path == domain.AuthzGrantPathPlatformAdmin {
			platform = append(platform, g)
		} else {
			project = append(project, g)
		}
	}
	return project, platform
}

// writeBool emits a constant truth value.
func writeBool(w ArgWriter, b bool) {
	if b {
		w.WriteString("TRUE")
		return
	}
	w.WriteString("FALSE")
}

// writeCheckAuthzFromGrants is WriteCheckAuthz's (allowed), (foothold),
// (platform_admin) for a check that answers from a grant set: allowed by a
// grant on the project, the foothold the grants give
// (AuthzCheckParams.GrantFoothold), and allowed by the platform admin path's
// grants where the others do not allow.
func writeCheckAuthzFromGrants(w ArgWriter, env Env, params domain.AuthzCheckParams, grants []domain.AuthzGrant) {
	project, platform := splitGrants(params.CheckGrants(grants))
	w.WriteString("SELECT ")
	writeGrantClosureExists(w, env, params, project)
	w.WriteString(", ")
	writeBool(w, params.GrantFoothold(grants))
	// As WriteCheckAuthz has it: the platform admin path only where the
	// project's own grants do not allow.
	w.WriteString(", NOT ")
	writeGrantClosureExists(w, env, params, project)
	w.WriteString(" AND ")
	writeGrantClosureExists(w, env, params, platform)
}

// WriteAuthzGrantSet emits the rows (relation, path, expires_at) of what
// params.UserID holds on params.ProjectID, each reduced to a relation of the
// project type (ADR 103 §3), and one more row (”, GrantSetActiveRow, NULL) when the
// user is active in its home project. An inactive user gets no row at all:
// every path of a check reads that status first (writePrincipalActiveAnd).
//
// Each arm is the platform-reading arm of a check, read from the other end:
//
//   - direct, team: the project-scoped assignments on the project
//     (writeScopedClosureExists' project arm), held by the user or by a team
//     the user is a member of in its home project. The team holding the
//     project ('project#team') is one of them for its members: it allows
//     nothing, but it is a foothold, as writeFoothold has it.
//   - the tuple-to-userset arms through a tupleset row on the project
//     (writeFullTTUExists): a role on the team holding the project
//     (owning_team), a membership of that team where the catalog makes one a
//     role (team), and an assignment on the project that closes to the
//     edge's source (direct, team).
//   - platform_admin: the platform admin path (writePlatformAdminExists),
//     for a user homed in the platform project.
//
// Roles of platform principals on a project are project-wide, so the
// team- and resource-scoped arms have nothing to reduce. An expiry is the
// earliest of the rows a grant stands on.
func WriteAuthzGrantSet(w ArgWriter, env Env, params domain.AuthzGrantSetParams) {
	w.WriteString(`SELECT g.relation, g.path, g.expires_at, g.scope_kind, g.scope_id FROM (`)
	writeDirectAndTeamGrants(w, env, params)
	w.WriteString(`
    UNION ALL`)
	writeTTUGrants(w, env, params)
	if params.PlatformProjectID != "" && params.HomeProjectID == params.PlatformProjectID {
		w.WriteString(`
    UNION ALL`)
		writePlatformAdminGrants(w, env, params)
	}
	w.WriteString(`
) g
WHERE `)
	writeUserActiveExists(w, env, params.HomeProjectID, params.UserID)
	w.WriteString(`
UNION ALL
SELECT '', `)
	writeGrantPath(w, GrantSetActiveRow)
	w.WriteString(`, NULL, '', ''
WHERE `)
	writeUserActiveExists(w, env, params.HomeProjectID, params.UserID)
}

// writeGrantAssignmentLive emits the conditions on alias for an assignment
// that counts now: the catalog's, not revoked, not expired.
func writeGrantAssignmentLive(w ArgWriter, env Env, alias, catalogID string) {
	w.WriteString(alias + `.catalog_id = `)
	writeCatalogID(w, env, catalogID)
	w.WriteString(`
          AND ` + alias + `.revoked_at IS NULL
          AND `)
	writeExpiresActive(w, env, alias)
}

// writeGrantPrincipal emits the principal test of path on an assignment
// alias: the user itself (direct), or a team the user is a member of in its
// home project (team).
func writeGrantPrincipal(w ArgWriter, env Env, alias string, path domain.AuthzGrantPath, params domain.AuthzGrantSetParams) {
	if path == domain.AuthzGrantPathDirect {
		writeDirectPrincipal(w, alias, domain.AuthzPrincipalTypeUser.String(), params.UserID)
		return
	}
	w.WriteString(alias + `.principal_type = 'team'
          AND `)
	writeUserMembershipInTeam(w, env, params.HomeProjectID, alias+".principal_id", "", "", params.UserID)
}

func writeDirectAndTeamGrants(w ArgWriter, env Env, params domain.AuthzGrantSetParams) {
	for i, path := range []domain.AuthzGrantPath{domain.AuthzGrantPathDirect, domain.AuthzGrantPathTeam} {
		if i > 0 {
			w.WriteString(`
    UNION ALL`)
		}
		w.WriteString(`
    SELECT a.relation AS relation, `)
		writeGrantPath(w, path)
		w.WriteString(` AS path, a.expires_at AS expires_at,
           a.scope_kind AS scope_kind, COALESCE(a.scope_team_id, a.scope_resource_id, '') AS scope_id
        FROM `)
		writeTable(w, env, "authz_assignments")
		w.WriteString(` a
        WHERE a.project_id = `)
		w.WriteArg(params.ProjectID)
		w.WriteString(`
          AND `)
		writeGrantAssignmentLive(w, env, "a", params.CatalogID)
		w.WriteString(`
          AND a.object_type = 'project'
          AND `)
		writeGrantPrincipal(w, env, "a", path, params)
	}
}

// projectWideGrant is the scope columns of a grant on the whole project.
const projectWideGrant = `, 'project', ''`

// writeEarliest emits the earlier of two nullable expiries, NULL meaning
// never.
func writeEarliest(w ArgWriter, a, b string) {
	w.WriteString(`CASE WHEN ` + a + ` IS NULL THEN ` + b + ` WHEN ` + b + ` IS NULL THEN ` + a +
		` WHEN ` + a + ` < ` + b + ` THEN ` + a + ` ELSE ` + b + ` END`)
}

// writeTTUGrantFrom emits FROM the project's tuple-to-userset edges JOIN
// their tupleset rows on params.ProjectID, as writeFullTTUExists joins them.
func writeTTUGrantFrom(w ArgWriter, env Env, params domain.AuthzGrantSetParams) {
	w.WriteString(`
        FROM `)
	writeTable(w, env, "authz_expression_edges")
	w.WriteString(` edge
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
}

// writeTTUGrantEdge emits the edge conditions every tuple-to-userset arm
// starts its WHERE with.
func writeTTUGrantEdge(w ArgWriter, env Env, params domain.AuthzGrantSetParams) {
	w.WriteString(`
        WHERE edge.catalog_id = `)
	writeCatalogID(w, env, params.CatalogID)
	w.WriteString(`
          AND edge.object_type = 'project'
          AND edge.kind = 'tuple_to_userset'`)
}

func writeTTUGrants(w ArgWriter, env Env, params domain.AuthzGrantSetParams) {
	// A role on the team holding the project (writeTeamRoleExists).
	w.WriteString(`
    SELECT edge.relation, `)
	writeGrantPath(w, domain.AuthzGrantPathOwningTeam)
	w.WriteString(`, `)
	writeEarliest(w, "ts.expires_at", "tr.expires_at")
	w.WriteString(projectWideGrant)
	writeTTUGrantFrom(w, env, params)
	w.WriteString(`
        JOIN `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` tr
          ON  tr.project_id = `)
	w.WriteArg(params.HomeProjectID)
	w.WriteString(`
          AND `)
	writeGrantAssignmentLive(w, env, "tr", params.CatalogID)
	w.WriteString(`
          AND tr.object_type = 'team'
          AND tr.scope_kind = 'team'
          AND tr.scope_team_id = ts.principal_id
          AND tr.principal_type = 'user'
          AND tr.principal_id = `)
	w.WriteArg(params.UserID)
	w.WriteString(`
        JOIN `)
	writeTable(w, env, "authz_relation_closure")
	w.WriteString(` trc
          ON  trc.catalog_id       = tr.catalog_id
          AND trc.from_object_type = tr.object_type
          AND trc.from_relation    = tr.relation
          AND trc.to_object_type   = edge.source_object_type
          AND trc.to_relation      = edge.source_relation`)
	writeTTUGrantEdge(w, env, params)
	w.WriteString(`
          AND edge.source_object_type = 'team'
          AND ts.principal_type = 'team'`)

	// A membership of the tupleset's team, where the catalog makes one a
	// role ('member from team').
	w.WriteString(`
    UNION ALL
    SELECT edge.relation, `)
	writeGrantPath(w, domain.AuthzGrantPathTeam)
	w.WriteString(`, ts.expires_at` + projectWideGrant)
	writeTTUGrantFrom(w, env, params)
	writeTTUGrantEdge(w, env, params)
	w.WriteString(`
          AND edge.source_object_type = 'team'
          AND edge.source_relation = 'member'
          AND ts.principal_type = 'team'
          AND `)
	writeUserMembershipInTeam(w, env, params.HomeProjectID, "ts.principal_id", "", "", params.UserID)

	// An assignment on the project that closes to the edge's source, scoped
	// to the tupleset's object or project-wide on its type.
	for _, path := range []domain.AuthzGrantPath{domain.AuthzGrantPathDirect, domain.AuthzGrantPathTeam} {
		w.WriteString(`
    UNION ALL
    SELECT edge.relation, `)
		writeGrantPath(w, path)
		w.WriteString(`, `)
		writeEarliest(w, "ts.expires_at", "a.expires_at")
		w.WriteString(projectWideGrant)
		writeTTUGrantFrom(w, env, params)
		w.WriteString(`
        JOIN `)
		writeTable(w, env, "authz_assignments")
		w.WriteString(` a
          ON  a.project_id = `)
		w.WriteArg(params.ProjectID)
		w.WriteString(`
          AND `)
		writeGrantAssignmentLive(w, env, "a", params.CatalogID)
		w.WriteString(`
        JOIN `)
		writeTable(w, env, "authz_relation_closure")
		w.WriteString(` c
          ON  c.catalog_id       = a.catalog_id
          AND c.from_object_type = a.object_type
          AND c.from_relation    = a.relation
          AND c.to_object_type   = edge.source_object_type
          AND c.to_relation      = edge.source_relation`)
		writeTTUGrantEdge(w, env, params)
		w.WriteString(`
          AND `)
		writeTTUScopeMatch(w, "a", "ts", "edge")
		w.WriteString(`
          AND `)
		writeGrantPrincipal(w, env, "a", path, params)
	}
}

// writePlatformAdminGrants is writePlatformAdminExists for the project type:
// each project relation a platform role of the user's reaches.
func writePlatformAdminGrants(w ArgWriter, env Env, params domain.AuthzGrantSetParams) {
	w.WriteString(`
    SELECT edge.relation, `)
	writeGrantPath(w, domain.AuthzGrantPathPlatformAdmin)
	w.WriteString(`, a.expires_at` + projectWideGrant + `
        FROM `)
	writeTable(w, env, "authz_expression_edges")
	w.WriteString(` edge
        JOIN `)
	writeTable(w, env, "authz_relation_closure")
	w.WriteString(` c
          ON  c.catalog_id     = edge.catalog_id
          AND c.to_object_type = edge.source_object_type
          AND c.to_relation    = edge.source_relation
        JOIN `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` a
          ON  a.catalog_id  = c.catalog_id
          AND a.object_type = c.from_object_type
          AND a.relation    = c.from_relation
        WHERE edge.catalog_id = `)
	writeCatalogID(w, env, params.CatalogID)
	w.WriteString(`
          AND edge.object_type = 'project'
          AND edge.kind = 'tuple_to_userset'
          AND edge.tupleset_object_type = edge.object_type
          AND edge.tupleset_relation = `)
	w.WriteArg(domain.AuthzTuplesetPlatform)
	w.WriteString(`
          AND edge.source_object_type = `)
	w.WriteArg(domain.AuthzObjectTypePlatform)
	w.WriteString(`
          AND a.project_id = `)
	w.WriteArg(params.PlatformProjectID)
	w.WriteString(`
          AND a.scope_kind = 'project'
          AND a.revoked_at IS NULL
          AND `)
	writeExpiresActive(w, env, "a")
	w.WriteString(`
          AND `)
	writeDirectPrincipal(w, "a", domain.AuthzPrincipalTypeUser.String(), params.UserID)
}

// writeGrantPath emits path as a text value: a bare parameter in a UNION
// has no type PostgreSQL can infer.
func writeGrantPath(w ArgWriter, path domain.AuthzGrantPath) {
	w.WriteString("CAST(")
	w.WriteArg(string(path))
	w.WriteString(" AS TEXT)")
}
