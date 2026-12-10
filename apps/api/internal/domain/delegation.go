package domain

import (
	"slices"
	"time"
)

// PrefixDelegation prefixes the id of a delegation (ADR 047): one client's
// authority to act for a user, which every token issued under it and every
// event about it names.
const PrefixDelegation ResourcePrefix = "dlg"

// DelegationType says how a delegation came about.
type DelegationType string

const (
	// DelegationTypeIDJAG is an identity assertion (ID-JAG) a trusted issuer
	// signed for the user, exchanged with the JWT bearer grant (RFC 7523).
	DelegationTypeIDJAG DelegationType = "id_jag"
)

// DelegationTypes are the types a delegation may have, in the order the API
// lists them.
func DelegationTypes() []DelegationType {
	return []DelegationType{DelegationTypeIDJAG}
}

// Valid reports whether t is a known delegation type.
func (t DelegationType) Valid() bool {
	return slices.Contains(DelegationTypes(), t)
}

// Reasons a delegation is revoked, as authz.delegation.revoked records them.
const (
	// DelegationRevokedReasonAdmin: a project admin revoked it
	// (revokeDelegation).
	DelegationRevokedReasonAdmin = "admin_revoked"
	// DelegationRevokedReasonIssuerDisabled: the trusted issuer whose
	// assertion it was granted on was turned off or replaced.
	DelegationRevokedReasonIssuerDisabled = "issuer_disabled"
	// DelegationRevokedReasonTeamDeactivated: the team that trusts the
	// issuer was deactivated.
	DelegationRevokedReasonTeamDeactivated = "team_deactivated"
	// DelegationRevokedReasonMemberRemoved: the user was removed from the
	// team that trusts the issuer.
	DelegationRevokedReasonMemberRemoved = "member_removed"
)

// ErrDelegationNotFound is a delegation the project does not have.
func ErrDelegationNotFound() Error {
	return newError(PrefixDelegation.ErrorCodePrefix("not_found"), "delegation: not found", nil, nil)
}

// ErrDelegationPermissionDenied is a caller that may not read or revoke the
// project's delegations.
func ErrDelegationPermissionDenied() Error {
	return newError(PrefixDelegation.ErrorCodePrefix("permission_denied"), "delegation: permission denied", nil, nil)
}

// ErrDelegationInvalid is a query of delegations the server cannot answer.
func ErrDelegationInvalid() Error {
	return newError(PrefixDelegation.ErrorCodePrefix("invalid"), "delegation: invalid request", nil, nil)
}

// Delegation is one client's authority to act for one user, given by an
// identity assertion of an issuer the project trusts. Tokens issued under it
// carry its id as `delegation_id`, and end when it is revoked.
type Delegation struct {
	ProjectID string
	ID        string
	Type      DelegationType
	// UserID is the user the client acts for.
	UserID string
	// ClientID is who acts: the client that presented the assertion.
	ClientID string
	// Grantor is the user who allowed it: for an identity assertion, the
	// user it names.
	Grantor string
	// Resource is the API, by its identifier.
	Resource string
	Scopes   []string
	// TeamID is the team whose trusted issuer signed the assertion: the
	// delegation ends with the team, and with the user's membership of it.
	TeamID string
	// Issuer is the issuer of the identity assertion it was given on.
	Issuer    string
	CreatedAt time.Time
	ExpiresAt time.Time
	// RevokedAt is when it was revoked; nil while it is not.
	RevokedAt *time.Time
	// RevokedReason is why it was revoked, empty while it is not.
	RevokedReason string
}

// Active reports whether the delegation stands at now: not revoked, not
// expired.
func (d *Delegation) Active(now time.Time) bool {
	return d != nil && d.RevokedAt == nil && now.Before(d.ExpiresAt)
}

// DelegationField enumerates the delegation columns a list filters and
// orders by.
type DelegationField uint8

const (
	DelegationFieldUnspecified DelegationField = iota
	DelegationFieldProjectID
	DelegationFieldID
	DelegationFieldType
	DelegationFieldUserID
	DelegationFieldClientID
	DelegationFieldTeamID
	DelegationFieldResource
	DelegationFieldIssuer
	DelegationFieldCreatedAt
	DelegationFieldExpiresAt
	DelegationFieldRevokedAt
)
