package domain

import (
	"slices"
	"time"
)

// AuthzGrantPath says how a platform principal holds a relation on a project
// (ADR 053 §8, ADR 102 §3). The values are those of the events'
// metadata.authorization.path.
type AuthzGrantPath string

const (
	// AuthzGrantPathDirect: the principal holds the role on the project itself.
	AuthzGrantPathDirect AuthzGrantPath = "direct"
	// AuthzGrantPathTeam: a team the principal is a member of holds the role.
	AuthzGrantPathTeam AuthzGrantPath = "team"
	// AuthzGrantPathOwningTeam: the principal holds a role on the team that
	// holds the project (ADR 099 §1).
	AuthzGrantPathOwningTeam AuthzGrantPath = "owning_team"
	// AuthzGrantPathPlatformAdmin: the principal holds a platform role, which
	// reaches every project (ADR 075 §3).
	AuthzGrantPathPlatformAdmin AuthzGrantPath = AuthzGrantPath(EventAuthorizationPathPlatformAdmin)
)

// AuthzGrantPaths are the paths in the order a check prefers them: a path
// on the project wins over the platform admin path (ADR 075 §3), and of
// those the one closest to the principal wins.
var AuthzGrantPaths = []AuthzGrantPath{
	AuthzGrantPathDirect,
	AuthzGrantPathTeam,
	AuthzGrantPathOwningTeam,
	AuthzGrantPathPlatformAdmin,
}

// Rank is the path's place in [AuthzGrantPaths], counted from 1; 0 for a
// path that is none of them. A check asks for the smallest rank among the
// grants that allow.
func (p AuthzGrantPath) Rank() int {
	return slices.Index(AuthzGrantPaths, p) + 1
}

// AuthzGrantPathOfRank is the path of rank (see Rank), or "" for none.
func AuthzGrantPathOfRank(rank int) AuthzGrantPath {
	if rank < 1 || rank > len(AuthzGrantPaths) {
		return ""
	}
	return AuthzGrantPaths[rank-1]
}

// AuthzGrant is one relation a platform principal holds on a project, already
// reduced to a relation of the project type: the catalog turns it into what
// it allows on the project's resources.
type AuthzGrant struct {
	Relation  string
	Path      AuthzGrantPath
	ExpiresAt *time.Time
	// ScopeKind narrows the grant as an assignment's scope does: empty or
	// AuthzScopeKindProject for the whole project, AuthzScopeKindTeam for
	// the resources of the team ScopeID, AuthzScopeKindResource for the
	// resource ScopeID.
	ScopeKind AuthzScopeKind
	ScopeID   string
}

// scoped reports whether the grant is narrowed to kind (project-wide for
// AuthzScopeKindProject).
func (g AuthzGrant) scoped(kind AuthzScopeKind) bool {
	if g.ScopeKind == "" {
		return kind == AuthzScopeKindProject
	}
	return g.ScopeKind == kind
}

// GrantsScoped is those of grants narrowed to kind: the project-wide ones
// for AuthzScopeKindProject.
func GrantsScoped(grants []AuthzGrant, kind AuthzScopeKind) []AuthzGrant {
	var out []AuthzGrant
	for _, g := range grants {
		if g.scoped(kind) {
			out = append(out, g)
		}
	}
	return out
}

// liveAt reports whether the grant still holds at now.
func (g AuthzGrant) liveAt(now time.Time) bool {
	return g.ExpiresAt == nil || g.ExpiresAt.After(now)
}

// AuthzGrantSet is what a platform principal holds on one project (ADR 102
// §3): whether the principal is active, and its grants there. It replaces the
// arms of a check that read the platform's rows (the principal's status in
// its home project, its team memberships and team roles, the team holding the
// project, the platform admin path): a check given one runs only the
// project-scoped closure over the grants.
type AuthzGrantSet struct {
	// ProjectID is the project the grants are on. A check of any other
	// project ignores the set.
	ProjectID string
	// Active is false for a principal that holds nothing: a deactivated user,
	// or one with no user row in its home project.
	Active bool
	Grants []AuthzGrant
}

// Live is the set's grants that still hold at now, nil for an inactive
// principal.
func (s *AuthzGrantSet) Live(now time.Time) []AuthzGrant {
	if s == nil || !s.Active {
		return nil
	}
	live := make([]AuthzGrant, 0, len(s.Grants))
	for _, g := range s.Grants {
		if g.liveAt(now) {
			live = append(live, g)
		}
	}
	return live
}

// HasFoothold reports whether a grant of grants is a foothold on the
// project: one on the project itself, through any path but the platform
// admin path, which allows outright and never turns a denial into 403, as
// the check without a grant set reads it.
func HasFoothold(grants []AuthzGrant) bool {
	return slices.ContainsFunc(grants, func(g AuthzGrant) bool { return g.Path != AuthzGrantPathPlatformAdmin })
}

// GrantSet is the grant set a check of p's project answers from, or nil when
// p carries none for that project: the check then reads the platform's rows
// itself, as on a server that holds them.
func (p AuthzCheckParams) GrantSet() *AuthzGrantSet {
	if p.Grants == nil || p.Grants.ProjectID == "" || p.Grants.ProjectID != p.ProjectID {
		return nil
	}
	return p.Grants
}

// CheckGrants is those of grants (the live grants of p's grant set) a check
// of p reads, as its grant arms read assignments (writeCheckAllowed): the
// project-wide ones, those on the team ResourceTeamID names and those on the
// resource ResourceID names.
func (p AuthzCheckParams) CheckGrants(grants []AuthzGrant) []AuthzGrant {
	var out []AuthzGrant
	for _, g := range grants {
		switch {
		case g.scoped(AuthzScopeKindProject),
			p.ResourceTeamID != "" && g.scoped(AuthzScopeKindTeam) && g.ScopeID == p.ResourceTeamID,
			p.ResourceID != "" && g.scoped(AuthzScopeKindResource) && g.ScopeID == p.ResourceID:
			out = append(out, g)
		}
	}
	return out
}

// GrantFoothold is the foothold a check answering from grants (the live
// grants of p's grant set) has, as the check without a grant set reads it
// (writeFoothold, writeTargetFoothold): any grant on the project
// ([HasFoothold]); for a check of one target, a grant that covers the target
// (CheckGrants), or the principal's own record.
func (p AuthzCheckParams) GrantFoothold(grants []AuthzGrant) bool {
	if p.Grants == nil || !p.Grants.Active {
		return false
	}
	if p.ResourceID == "" {
		return HasFoothold(grants)
	}
	if HasFoothold(p.CheckGrants(grants)) {
		return true
	}
	return p.PrincipalType == AuthzPrincipalTypeUser && p.ResourceID == p.PrincipalID
}

// AuthzGrantSetParams asks for what UserID, homed in HomeProjectID, holds on
// ProjectID (ADR 102 §3). PlatformProjectID, when it is the user's home,
// adds the platform admin path. CatalogID empty reads the active system
// catalog.
type AuthzGrantSetParams struct {
	CatalogID         string
	ProjectID         string
	HomeProjectID     string
	UserID            string
	PlatformProjectID string
}
