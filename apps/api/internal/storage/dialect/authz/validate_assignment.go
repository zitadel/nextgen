package authz

import (
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
)

// ErrSKTeamProjectScope is returned when an sk_team_ grant for a team-bound
// permission is minted with project scope.
var ErrSKTeamProjectScope = errors.New("authz: sk_team grants for team-bound permissions must be team-scoped")

// ErrPlatformAssignmentShape is returned when a platform assignment names
// anything but a user at project scope (ADR 075 §2): a team holding it would
// make whoever manages that team's roster an operator issuer.
var ErrPlatformAssignmentShape = errors.New("authz: platform assignments must name a user at project scope")

// ErrTeamAssignmentShape is returned when a team role names anything but a
// user scoped to one team (ADR 099 §1: team.admin, editor and viewer are
// [user], and a team's roles hold on that team).
var ErrTeamAssignmentShape = errors.New("authz: team roles must name a user scoped to one team")

// ErrPlatformProjectAssignment is returned for a role on the platform project
// itself (ADR 099 §3): its admins are exactly the platform admins, through
// admin from platform, so nobody is given a role there, a team holds it
// neither, and no stand-in admins it where the deployment names no
// platform admin.
var ErrPlatformProjectAssignment = errors.New("authz: the platform project has no roles of its own: give a platform role instead")

// ErrImpliedAssignment is returned for an assignment that names a session, or
// an implied tupleset (ADR 094 §2): a relation that only the object's own row
// decides cannot be granted around the row.
var ErrImpliedAssignment = errors.New("authz: sessions and implied tuplesets are read from their rows and cannot be assigned")

// ValidateAssignment rejects sk_team_ + project-scope grants for team-bound
// object types (user, team, team_membership, event), platform grants to
// anything but a user at project scope, any grant naming a session or an
// implied tupleset, and any role on the platform project itself. Call from every dialect's CreateAuthzAssignment before
// INSERT.
func ValidateAssignment(a *domain.AuthzAssignment) error {
	if a == nil {
		return nil
	}
	if a.ObjectType == domain.AuthzObjectTypeSession || domain.AuthzImpliedTupleset(a.ObjectType, a.Relation) {
		return ErrImpliedAssignment
	}
	if a.CatalogID == domain.SystemCatalogID && a.ObjectType == "project" && a.ProjectID == domain.PlatformProjectID {
		return ErrPlatformProjectAssignment
	}
	if a.ObjectType == domain.AuthzObjectTypePlatform &&
		(a.PrincipalType != domain.AuthzPrincipalTypeUser || a.ScopeKind != domain.AuthzScopeKindProject) {
		return ErrPlatformAssignmentShape
	}
	// Only the system catalog's team: an app-group catalog may define a team
	// type of its own.
	if a.CatalogID == domain.SystemCatalogID && a.ObjectType == domain.AuthzObjectTypeTeam && a.Relation != "member" &&
		(a.PrincipalType != domain.AuthzPrincipalTypeUser || a.ScopeKind != domain.AuthzScopeKindTeam ||
			a.ScopeTeamID == nil || *a.ScopeTeamID == "") {
		return ErrTeamAssignmentShape
	}
	if a.PrincipalType != domain.AuthzPrincipalTypeSKTeam {
		return nil
	}
	if !domain.TeamBoundObjectType(a.ObjectType) {
		return nil
	}
	if a.ScopeKind == domain.AuthzScopeKindProject {
		return ErrSKTeamProjectScope
	}
	if a.ScopeKind == domain.AuthzScopeKindTeam && (a.ScopeTeamID == nil || *a.ScopeTeamID == "") {
		return ErrSKTeamProjectScope
	}
	return nil
}
