package authz

import (
	"strconv"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// WriteCheckAuthzProjects emits WriteCheckAuthz for each of projectIDs in one
// statement: a row of (arm, allowed, foothold) per project, arm its index in
// projectIDs, each the same bounded check WriteCheckAuthz writes for that
// project alone. params.ProjectID is ignored; a grant set (params.Grants)
// answers for its own project only. It is
// what lets a search over several projects decide them all in one round trip.
func WriteCheckAuthzProjects(w ArgWriter, env Env, params domain.AuthzCheckParams, projectIDs []string) {
	for i, projectID := range projectIDs {
		if i > 0 {
			w.WriteString("\nUNION ALL\n")
		}
		p := params
		p.ProjectID = projectID
		if set := p.GrantSet(); set != nil {
			// The grant set's project answers from the grants on it; the
			// platform admin path stays the separate question it is without
			// one (CheckPlatformAdmin, or the platform admin grants).
			grants := set.Live(time.Now())
			project, _ := splitGrants(p.CheckGrants(grants))
			w.WriteString("SELECT " + strconv.Itoa(i) + ", ")
			writeGrantClosureExists(w, env, p, project)
			w.WriteString(", ")
			writeBool(w, p.GrantFoothold(grants))
			continue
		}
		w.WriteString("SELECT " + strconv.Itoa(i) + ", (")
		writePrincipalActiveAnd(w, env, p.HomeProjectID(), p.PrincipalType, p.PrincipalID)
		writeCheckAllowed(w, env, p)
		w.WriteString("), (")
		writePrincipalActiveAnd(w, env, p.HomeProjectID(), p.PrincipalType, p.PrincipalID)
		writeFoothold(w, env, p.ProjectID, p.HomeProjectID(), p.PrincipalType, p.PrincipalID)
		w.WriteString(")")
	}
}
