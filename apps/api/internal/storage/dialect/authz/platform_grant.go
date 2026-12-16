package authz

import (
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
)

// ErrPlatformGrantOutsidePlatformAccess is returned by CreateAuthzAssignment
// for a user or team of the platform project on another project: who of the
// platform may act on a project is the platform's data (ADR 102 §2, §4), and
// only the platform's access store writes it, through CreatePlatformGrant.
var ErrPlatformGrantOutsidePlatformAccess = errors.New("authz: a platform user's or team's role on a project is written through the platform's access store (CreatePlatformGrant), never CreateAuthzAssignment")

// NeedsPlatformPrincipalCheck reports whether CreateAuthzAssignment must ask
// [WritePlatformPrincipalExists] before writing a: a user or team principal
// on a project other than the platform project. Other principals (project
// secrets, the platform's own rows) never are the platform's on a project.
func NeedsPlatformPrincipalCheck(a *domain.AuthzAssignment) bool {
	if a == nil || a.ProjectID == domain.PlatformProjectID {
		return false
	}
	return a.PrincipalType == domain.AuthzPrincipalTypeUser || a.PrincipalType == domain.AuthzPrincipalTypeTeam
}

// WritePlatformPrincipalExists emits a one-row, one-column SELECT that is
// true when a's principal is a user or team of the platform project, read
// from the resource scope index its create wrote.
func WritePlatformPrincipalExists(w ArgWriter, env Env, a *domain.AuthzAssignment) {
	kind := domain.ResourceKindUser
	if a.PrincipalType == domain.AuthzPrincipalTypeTeam {
		kind = domain.ResourceKindTeam
	}
	w.WriteString(`SELECT EXISTS (SELECT 1 FROM `)
	writeTable(w, env, "resource_scope_index")
	w.WriteString(` WHERE resource_id = `)
	w.WriteArg(a.PrincipalID)
	w.WriteString(` AND resource_kind = `)
	w.WriteArg(string(kind))
	w.WriteString(` AND project_id = `)
	w.WriteArg(domain.PlatformProjectID)
	w.WriteString(`)`)
}
