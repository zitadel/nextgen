package domain

import "time"

// MembershipStatus is the roster participation state for a user on a team.
type MembershipStatus string

const (
	MembershipStatusPending  MembershipStatus = "pending"
	MembershipStatusActive   MembershipStatus = "active"
	MembershipStatusInactive MembershipStatus = "inactive"
	MembershipStatusRemoved  MembershipStatus = "removed"
)

func (s MembershipStatus) String() string { return string(s) }

// IsAuthzActive reports whether the roster status should project an authz membership edge.
func (s MembershipStatus) IsAuthzActive() bool {
	return s == MembershipStatusActive
}

// RosterMembershipStatuses are the participation states that keep a user on a
// team's roster. [MembershipStatusRemoved] is deliberately absent: a removed
// membership is history, not roster, and roster reads must not serve it.
var RosterMembershipStatuses = []MembershipStatus{
	MembershipStatusPending,
	MembershipStatusActive,
	MembershipStatusInactive,
}

// TeamMembership is the canonical N:N roster between users and teams.
type TeamMembership struct {
	ProjectID string
	TeamID    string
	UserID    string
	Status    MembershipStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TeamDeactivation is what deactivating a team changed: the memberships the
// cascade removed, the team's own and those of the users whose lifecycle it
// owns, and the users it deactivated. Only TeamID and UserID are set on a
// membership.
type TeamDeactivation struct {
	RemovedMemberships []TeamMembership
	DeactivatedUserIDs []string
	// RevokedRoles are the roles held on the team (ADR 099 §1), and what the
	// users it owns held on other teams, revoked with it.
	RevokedRoles []*AuthzAssignment
}

// UserAccess is what a user's delete removes with them: their sessions, and
// the teams whose membership of theirs is not removed already.
type UserAccess struct {
	SessionIDs []string
	TeamIDs    []string
}

// TeamMembershipField enumerates the fields of TeamMembership which can be used for filtering and ordering in list operations.
type TeamMembershipField uint8

const (
	TeamMembershipFieldUnspecified TeamMembershipField = iota
	TeamMembershipFieldProjectID
	TeamMembershipFieldTeamID
	TeamMembershipFieldUserID
	TeamMembershipFieldStatus
	TeamMembershipFieldCreatedAt
	TeamMembershipFieldUpdatedAt
)
