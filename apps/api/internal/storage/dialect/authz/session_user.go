package authz

import (
	"github.com/zitadel/nextgen/internal/domain"
)

// WriteCheckSessionUser emits SELECT (the user is the session's own user,
// active in the session's project): the implied session.user tuple of ADR 094
// §2, read from the session's row. Both halves are primary-key reads, on
// sessions (project_id, id) and users (project_id, id).
func WriteCheckSessionUser(w ArgWriter, env Env, params domain.AuthzSessionUserParams) {
	w.WriteString(`SELECT EXISTS (
        SELECT 1
        FROM `)
	writeTable(w, env, "sessions")
	w.WriteString(` s
        WHERE s.project_id = `)
	w.WriteArg(params.ProjectID)
	w.WriteString(`
          AND s.id = `)
	w.WriteArg(params.SessionID)
	w.WriteString(`
          AND s.user_id = `)
	w.WriteArg(params.UserID)
	w.WriteString(`
    ) AND `)
	writeUserActiveExists(w, env, params.ProjectID, params.UserID)
}
