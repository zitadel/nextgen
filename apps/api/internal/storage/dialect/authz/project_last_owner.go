package authz

import "github.com/zitadel/nextgen/internal/domain"

// WriteProjectsOwnedThroughMember emits the projects, ordered by project id,
// whose team (project.team) has userID as an active admin (ADR 099 §2),
// limited to the projects teamID holds when teamID is set.
// WriteProjectsLosingLastOwner is the same query restricted to projects where
// userID is that team's only active admin.
//
// An active admin holds an unrevoked, unexpired team.admin assignment on the
// team in the team's home project and is an active user there. The active
// owning-team assignment (relation team, not revoked) names the team. Project
// admin grants, platform admins and the project secret are not owners. A
// project whose team has no active admin is not returned.
func WriteProjectsOwnedThroughMember(w ArgWriter, env Env, userID, teamID string) {
	writeOwnerProjects(w, env, userID, teamID, false)
}

// WriteProjectsLosingLastOwner emits the projects WriteProjectsOwnedThroughMember
// would return where no other active member of the owning team remains.
func WriteProjectsLosingLastOwner(w ArgWriter, env Env, userID, teamID string) {
	writeOwnerProjects(w, env, userID, teamID, true)
}

func writeOwnerProjects(w ArgWriter, env Env, userID, teamID string, losing bool) {
	w.WriteString(`
WITH owners AS (
  SELECT o.project_id, e.principal_id AS user_id
  FROM `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` o
  JOIN `)
	writeTable(w, env, "resource_scope_index")
	w.WriteString(` r ON r.resource_id = o.principal_id AND r.resource_kind = `)
	w.WriteArg(string(domain.ResourceKindTeam))
	w.WriteString(`
  JOIN `)
	writeTable(w, env, "authz_assignments")
	w.WriteString(` e ON e.project_id = r.project_id AND e.object_type = 'team' AND e.relation = 'admin'
    AND e.scope_kind = 'team' AND e.scope_team_id = o.principal_id AND e.principal_type = 'user'
    AND e.revoked_at IS NULL AND `)
	writeExpiresActive(w, env, "e")
	w.WriteString(`
  JOIN `)
	writeTable(w, env, "users")
	w.WriteString(` u ON u.project_id = e.project_id AND u.id = e.principal_id AND u.status = `)
	w.WriteArg(domain.UserStatusActive.String())
	w.WriteString(`
  WHERE o.object_type = 'project' AND o.relation = 'team' AND o.revoked_at IS NULL`)
	if teamID != "" {
		w.WriteString(` AND o.principal_id = `)
		w.WriteArg(teamID)
	}
	w.WriteString(`
)
SELECT s.project_id
FROM owners s
WHERE s.user_id = `)
	w.WriteArg(userID)
	if losing {
		w.WriteString(`
  AND NOT EXISTS (
    SELECT 1 FROM owners kept
    WHERE kept.project_id = s.project_id AND kept.user_id <> `)
		w.WriteArg(userID)
		w.WriteString(`
  )`)
	}
	w.WriteString(`
GROUP BY s.project_id
ORDER BY s.project_id`)
}
