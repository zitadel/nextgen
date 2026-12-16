// Package resolver evaluates single-resource permission checks and list
// authorization against relational authz storage (ADR 032–033 / issue #423).
package resolver

import (
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
)

// Decision is the library-level outcome of a permission check (not an HTTP code).
type Decision uint8

const (
	DecisionUnspecified Decision = iota
	DecisionAllow
	DecisionNotFound
	DecisionForbidden
)

func (d Decision) String() string {
	switch d {
	case DecisionAllow:
		return "allow"
	case DecisionNotFound:
		return "not_found"
	case DecisionForbidden:
		return "forbidden"
	case DecisionUnspecified:
		return "unspecified"
	default:
		return fmt.Sprintf("Decision(%d)", uint8(d))
	}
}

// Path names what allowed a Check (ADR 053 §8). The API stamps it on the
// request's audit events when it is not an ordinary grant.
type Path uint8

const (
	// PathNone: the Check did not allow.
	PathNone Path = iota
	// PathGrant: an assignment on the protected project allowed it.
	PathGrant
	// PathPlatformAdmin: the platform admin role allowed it
	// (ADR 075 §3).
	PathPlatformAdmin
	// PathSessionUser: the caller is the session's own user (ADR 094 §2).
	PathSessionUser
	// PathDirect, PathTeam and PathOwningTeam: a platform principal's grant
	// set allowed it (ADR 102 §3), through a role on the project, a role a
	// team of the principal holds there, or a role on the team holding the
	// project (ADR 053 §8). A check without a grant set answers PathGrant for
	// each.
	PathDirect
	PathTeam
	PathOwningTeam
)

// PathOfGrant is the Path a grant of path allowed through.
func PathOfGrant(path domain.AuthzGrantPath) Path {
	switch path {
	case domain.AuthzGrantPathDirect:
		return PathDirect
	case domain.AuthzGrantPathTeam:
		return PathTeam
	case domain.AuthzGrantPathOwningTeam:
		return PathOwningTeam
	case domain.AuthzGrantPathPlatformAdmin:
		return PathPlatformAdmin
	default:
		return PathNone
	}
}

// Recorded reports whether the request's events record p as what
// authorized it (metadata.authorization.path): the platform admin path, and
// the paths of a grant set. A grant on the project a check read itself is
// not recorded.
func (p Path) Recorded() bool {
	switch p {
	case PathPlatformAdmin, PathDirect, PathTeam, PathOwningTeam:
		return true
	default:
		return false
	}
}

func (p Path) String() string {
	switch p {
	case PathNone:
		return "none"
	case PathGrant:
		return "grant"
	case PathPlatformAdmin:
		return domain.EventAuthorizationPathPlatformAdmin
	case PathSessionUser:
		return "session_user"
	case PathDirect:
		return string(domain.AuthzGrantPathDirect)
	case PathTeam:
		return string(domain.AuthzGrantPathTeam)
	case PathOwningTeam:
		return string(domain.AuthzGrantPathOwningTeam)
	default:
		return fmt.Sprintf("Path(%d)", uint8(p))
	}
}
