package authz

import (
	"github.com/zitadel/nextgen/internal/domain"
)

// writeIndexedCheckAuthz is WriteCheckAuthz for a catalog the caller has
// indexed (Env.Catalog). It answers the same two columns, allowed and
// foothold, but reads each table once:
//
//   - teams: the user's teams in their home project (one membership read),
//   - mine: the principal's active assignments in the checked project, held
//     directly or through one of those teams (one assignments read),
//   - the user's status (one users read, shared by both columns),
//   - the tupleset assignments of the checked object type (one read, every
//     tuple-to-userset edge as one OR arm).
//
// Every arm is then a filter over these, with the granting relations and
// edges written in from the index. On CockroachDB the optimizer's time grows
// with the number of table reads in a statement; the joined form has a dozen
// and spends most of the check planning them.
func writeIndexedCheckAuthz(w ArgWriter, env Env, params domain.AuthzCheckParams) {
	home := params.HomeProjectID()
	isUser := params.PrincipalType == domain.AuthzPrincipalTypeUser

	w.WriteString("WITH ")
	if isUser {
		w.WriteString(`teams AS MATERIALIZED (
    SELECT e.set_id
    FROM `)
		writeTable(w, env, "authz_membership_edges")
		w.WriteString(` e
    WHERE `)
		writeMembershipEdgeMatch(w, home, "", "", "", params.PrincipalID)
		w.WriteString(`
),
`)
	}
	w.WriteString(`mine AS MATERIALIZED (
    SELECT a.catalog_id, a.object_type, a.relation, a.scope_kind, a.scope_team_id, a.scope_resource_id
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
      AND ((`)
	writeDirectPrincipal(w, "a", params.PrincipalType.String(), params.PrincipalID)
	w.WriteString(`)`)
	if isUser {
		w.WriteString(`
           OR (a.principal_type = 'team' AND a.principal_id IN (SELECT set_id FROM teams))`)
	}
	w.WriteString(`)
)
SELECT u.active AND (`)
	writeIndexedAllowed(w, env, params, isUser)
	w.WriteString(`), u.active AND (`)
	writeIndexedFoothold(w, env, params, isUser)
	w.WriteString(`)
FROM (SELECT `)
	if isUser {
		writeUserActiveExists(w, env, home, params.PrincipalID)
	} else {
		w.WriteString("TRUE")
	}
	w.WriteString(` AS active) u`)
}

func writeIndexedAllowed(w ArgWriter, env Env, params domain.AuthzCheckParams, isUser bool) {
	granting := env.Catalog.grantingRelations(params.ObjectType, params.Relation)
	writeMineExists(w, params, granting, func() { writeScopeMatch(w, params, "project", "") })
	w.WriteString(" OR ")
	writeIndexedTTU(w, env, params, isUser)
	if params.ResourceTeamID != "" {
		w.WriteString(" OR ")
		writeMineExists(w, params, granting, func() { writeScopeMatch(w, params, "team", "") })
	}
	if params.ResourceID != "" {
		w.WriteString(" OR ")
		writeMineExists(w, params, granting, func() { writeScopeMatch(w, params, "resource", "") })
	}
	if params.ConstraintTeamID != "" && params.ResourceID != "" {
		w.WriteString(") AND (")
		writeCheckedObjectInConstraintTeam(w, env, params)
	}
}

// writeMineExists emits EXISTS over mine (alias a) for an assignment of one
// of relations in the checked catalog whose scope passes scope; no relation
// is FALSE.
func writeMineExists(w ArgWriter, params domain.AuthzCheckParams, relations []relationKey, scope func()) {
	if len(relations) == 0 {
		w.WriteString("FALSE")
		return
	}
	w.WriteString(`EXISTS (
    SELECT 1 FROM mine a
    WHERE a.catalog_id = `)
	w.WriteArg(params.CatalogID)
	w.WriteString(`
      AND (`)
	writeRelationIn(w, "a", relations)
	w.WriteString(`)
      AND `)
	scope()
	w.WriteString(`
)`)
}

// writeIndexedTTU is writeFullTTUExists over the index: one read of the
// tupleset assignments, an arm per edge. A tupleset row lends its source
// relation when the user is in the team it names (team/member edges) or
// when one of the principal's assignments grants the source relation on
// that principal (writeTTUScopeMatch).
func writeIndexedTTU(w ArgWriter, env Env, params domain.AuthzCheckParams, isUser bool) {
	edges := env.Catalog.ttuEdges(params.ObjectType, params.Relation)
	if len(edges) == 0 {
		w.WriteString("FALSE")
		return
	}
	w.WriteString(`EXISTS (
    SELECT 1
    FROM `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` ts
    WHERE ts.project_id = `)
	w.WriteArg(params.ProjectID)
	w.WriteString(`
      AND ts.catalog_id = `)
	w.WriteArg(params.CatalogID)
	w.WriteString(`
      AND ts.revoked_at IS NULL
      AND `)
	writeExpiresActive(w, env, "ts")
	w.WriteString(`
      AND (`)
	for i, edge := range edges {
		if i > 0 {
			w.WriteString(`
        OR `)
		}
		w.WriteString(`(ts.object_type = `)
		w.WriteArg(edge.tupleset.objectType)
		w.WriteString(` AND ts.relation = `)
		w.WriteArg(edge.tupleset.relation)
		w.WriteString(` AND ts.principal_type = `)
		w.WriteArg(edge.source.objectType)
		w.WriteString(` AND (`)
		if isUser && edge.source == (relationKey{"team", "member"}) {
			w.WriteString(`ts.principal_id IN (SELECT set_id FROM teams) OR `)
		}
		writeMineExists(w, params, env.Catalog.grantingRelations(edge.source.objectType, edge.source.relation), func() {
			w.WriteString(`((a.scope_kind = 'team' AND a.scope_team_id = ts.principal_id)
        OR (a.scope_kind = 'resource' AND a.scope_resource_id = ts.principal_id)
        OR (a.scope_kind = 'project' AND a.object_type = `)
			w.WriteArg(edge.source.objectType)
			w.WriteString(`))`)
		})
		w.WriteString(`))`)
	}
	w.WriteString(`)
)`)
}

// writeIndexedFoothold is writeFoothold, or writeTargetFoothold for a
// resource check, with the principal's assignments read from mine.
func writeIndexedFoothold(w ArgWriter, env Env, params domain.AuthzCheckParams, isUser bool) {
	w.WriteString(`EXISTS (SELECT 1 FROM mine a`)
	if params.ResourceID != "" {
		w.WriteString(` WHERE a.scope_kind = 'project'`)
		if params.ResourceTeamID != "" {
			w.WriteString(` OR (a.scope_kind = 'team' AND a.scope_team_id = `)
			w.WriteArg(params.ResourceTeamID)
			w.WriteString(`)`)
		}
		w.WriteString(` OR (a.scope_kind = 'resource' AND a.scope_resource_id = `)
		w.WriteArg(params.ResourceID)
		w.WriteString(`)`)
	}
	w.WriteString(`)`)
	if !isUser {
		return
	}
	w.WriteString(`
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
	if params.ResourceID != "" {
		w.WriteString(`
          AND e.set_type = 'team'
          AND (e.set_id = `)
		w.WriteArg(params.ResourceID)
		if params.ResourceTeamID != "" {
			w.WriteString(` OR e.set_id = `)
			w.WriteArg(params.ResourceTeamID)
		}
		w.WriteString(`)`)
	}
	w.WriteString(`
    )`)
	if params.ResourceID != "" {
		w.WriteString(` OR `)
		writeTextArg(w, env, params.ResourceID)
		w.WriteString(` = `)
		writeTextArg(w, env, params.PrincipalID)
	}
}
