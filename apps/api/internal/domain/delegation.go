package domain

import (
	"slices"
	"time"
)

// PrefixDelegation prefixes the id of a delegation (ADR 047): one client's
// authority to act for a user, which every token issued under it and every
// event about it names (agent-authority contracts §2).
const PrefixDelegation ResourcePrefix = "dlg"

// DelegationType says how a delegation came about.
type DelegationType string

const (
	// DelegationTypeConsent is a person's consent to a client: the client
	// acts for them with the scopes they granted.
	DelegationTypeConsent DelegationType = "consent"
	// DelegationTypeExchange is a token exchange (RFC 8693): a client of the
	// subject token's application acts for the subject token's user.
	DelegationTypeExchange DelegationType = "exchange"
	// DelegationTypeIDJAG is an identity assertion (ID-JAG) a trusted issuer
	// signed for the user, exchanged with the JWT bearer grant (RFC 7523).
	DelegationTypeIDJAG DelegationType = "id_jag"
)

// DelegationTypes are the types a delegation may have, in the order the API
// lists them.
func DelegationTypes() []DelegationType {
	return []DelegationType{DelegationTypeConsent, DelegationTypeExchange}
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
	// DelegationRevokedReasonParent: a delegation its parent chain leads to
	// was revoked.
	DelegationRevokedReasonParent = "parent_revoked"
	// DelegationRevokedReasonConsent: the person revoked the consent it is.
	DelegationRevokedReasonConsent = "consent_revoked"
	// DelegationRevokedReasonConfigUndone: the login config version it was
	// given under was undone (agent-authority contracts §7).
	DelegationRevokedReasonConfigUndone = "config_undone"
	// DelegationRevokedReasonIssuerDisabled: the trusted issuer or team
	// connection whose assertion it was granted on was turned off.
	DelegationRevokedReasonIssuerDisabled = "issuer_disabled"
)

// DelegationExchangeMaxTTL bounds an exchange's delegation when the
// subject's session never expires: the tokens it issues still end with that
// session, which they name.
const DelegationExchangeMaxTTL = 24 * time.Hour

// ErrDelegationNotFound is a delegation the project does not have.
func ErrDelegationNotFound() Error {
	return newError(PrefixDelegation.ErrorCodePrefix("not_found"), "delegation: not found", nil, nil)
}

// ErrDelegationNotActive is a token or a request whose delegation was
// revoked or has expired: the client no longer acts for the user.
func ErrDelegationNotActive() Error {
	return newError(PrefixDelegation.ErrorCodePrefix("not_active"), "delegation: revoked or expired", nil, nil)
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

// ErrDelegationSubjectInvalid refuses a token exchange whose subject token
// is no live access token of a user of the project: not one the project
// signed, expired, without a session, or whose session, grant or
// delegation ended.
func ErrDelegationSubjectInvalid() Error {
	return newError(PrefixDelegation.ErrorCodePrefix("subject_invalid"), "delegation: the subject token is invalid, expired or revoked", nil, nil)
}

// ErrDelegationOtherApplication refuses a token exchange whose subject
// token a client of another application holds: in the MVP a client acts
// only for the users of its own application.
func ErrDelegationOtherApplication() Error {
	return newError(PrefixDelegation.ErrorCodePrefix("other_application"), "delegation: the subject token belongs to a client of another application", nil, nil)
}

// ErrDelegationScopeNotHeld refuses a token exchange that asks for a scope
// the subject token does not hold.
func ErrDelegationScopeNotHeld() Error {
	return newError(PrefixDelegation.ErrorCodePrefix("scope_not_held"), "delegation: a requested scope is not held by the subject token", nil, nil)
}

// Delegation is one client's authority to act for one user: a consent, or a
// token exchange (agent-authority contracts §2). Tokens issued under it
// carry its id as `delegation_id`, and end when it is revoked.
type Delegation struct {
	ProjectID string
	ID        string
	Type      DelegationType
	// UserID is the user the client acts for.
	UserID string
	// ClientID is who acts: the client that was consented to, or that
	// exchanged the token.
	ClientID string
	// Grantor is the user who allowed it: the user who consented, or for an
	// exchange the user of the subject token.
	Grantor string
	// ParentID is the delegation of an exchange's subject token, empty when
	// it had none.
	ParentID string
	// Resource is the API, by its identifier; empty for a consent to a
	// request that named none.
	Resource string
	Scopes   []string
	// SessionID is the session the delegation was given in: the one a
	// consent was last answered in, or an exchange's subject token's.
	SessionID string
	CreatedAt time.Time
	ExpiresAt time.Time
	// RevokedAt is when it was revoked; nil while it is not.
	RevokedAt *time.Time
	// RevokedReason is why it was revoked, empty while it is not.
	RevokedReason string
	// LoginConfigVersion is the login config version (release) it was given
	// under, which an undo of that version ends; empty for none.
	LoginConfigVersion string
	// Issuer is the issuer of the identity assertion an ID-JAG delegation
	// was given on, and IDPID its team connection when it has one; both
	// empty for the other types.
	Issuer string
	IDPID  string
}

// Active reports whether the delegation stands at now: not revoked, not
// expired.
func (d *Delegation) Active(now time.Time) bool {
	return d != nil && d.RevokedAt == nil && now.Before(d.ExpiresAt)
}

// Actor is who acts for a token's subject, as the token's `act` claim names
// it (RFC 8693 §4.1): the client, and the actor that client in turn acted
// for, when the token it exchanged had one.
type Actor struct {
	Subject string `json:"sub"`
	Actor   *Actor `json:"act,omitempty"`
}

// ActingFor nests actor under the token's own `act`: actor is who acts now,
// and the subject token's actors act through it.
func ActingFor(clientID string, subject *Actor) *Actor {
	return &Actor{Subject: clientID, Actor: subject}
}

// DelegationFilter narrows a project's delegations. An empty field matches
// every delegation.
type DelegationFilter struct {
	ProjectID string
	UserID    string
	ClientID  string
	Resource  string
	Type      DelegationType
	// Active, when set, keeps the delegations that are (true) or are no
	// longer (false) active at Now.
	Active *bool
	Now    time.Time
}

// EventDelegationType is the `delegation_type` an event about a delegation
// of this type carries (ADR 048 §5): `delegated` for a consent, `exchanged`
// for a token exchange.
func (t DelegationType) EventDelegationType() string {
	if t == DelegationTypeExchange {
		return "exchanged"
	}
	return "delegated"
}
