package domain

import "time"

// InvitationExpiration is how long an invitation's link can be redeemed.
const InvitationExpiration = 72 * time.Hour

// NewInvitationToken mints a link token: 16 random bytes, of which only the
// HashSecret is stored.
func NewInvitationToken() (plain string, hash Hashed, err error) {
	plain, err = randomSecret(16)
	if err != nil {
		return "", Hashed{}, err
	}
	return plain, HashOf(plain), nil
}

// PrefixInvitation is the dialect-minted ID prefix for invitations (inv_<opaque>)
// and the public error-code prefix (inv.not_found).
const PrefixInvitation ResourcePrefix = "inv"

func ErrInvitationInvalid() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("invalid"), "the invitation request is invalid", nil, nil)
}

func ErrInvitationNotFound() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("not_found"), "invitation not found", nil, nil)
}

func ErrInvitationPermissionDenied() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("permission_denied"), "insufficient permissions to manage invitations", nil, nil)
}

// ErrInvitationProjectUnclaimed refuses invitations on a project that has no
// owning team yet (ADR 086 §10 / ADR 054 §4 amendment).
func ErrInvitationProjectUnclaimed() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("project_unclaimed"), "claim the project before inviting into it", nil, nil)
}

// ErrInvitationNotPending is the internal finished-state signal. The HTTP
// layer maps it to ErrInvitationNotFound so cancel and token endpoints keep an
// opaque 404 (ADR 086).
func ErrInvitationNotPending() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("not_pending"), "the invitation is no longer pending", nil, nil)
}

func ErrInvitationSelfAccept() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("self_accept"), "the inviter cannot accept their own invitation", nil, nil)
}

func ErrInvitationSelfReject() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("self_reject"), "the inviter cannot decline their own invitation", nil, nil)
}

// ErrInvitationAlreadyMember refuses redeeming an invitation for a user who
// already holds role on its project, from any source.
func ErrInvitationAlreadyMember(role string) Error {
	return newError(PrefixInvitation.ErrorCodePrefix("already_member"), "you already have access to this project", InvitationAlreadyMemberDetails{Role: role}, nil)
}

// InvitationAlreadyMemberDetails names the role the user already holds.
type InvitationAlreadyMemberDetails struct {
	Role string `json:"role"`
}

// ErrInvitationInviterNotAdmin refuses an accept whose creator no longer
// administers the project (ADR 086 §10).
func ErrInvitationInviterNotAdmin() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("inviter_not_admin"), "the inviter no longer administers the project", nil, nil)
}

func ErrInvitationPendingLimit() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("pending_limit"), "the project has reached its pending invitation limit", nil, nil)
}

func ErrInvitationPlatformRequired() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("platform_required"), "invitations require a platform project", nil, nil)
}

// ErrInvitationLoginURLRequired refuses minting a user_activation link when
// the project has no invitation_login_url.
func ErrInvitationLoginURLRequired() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("login_url_required"), "set the project's invitation_login_url before inviting a user to activate", nil, nil)
}

// ErrInvitationLoginURLInvalid refuses an invitation_login_url that is not a
// safe redirect target or whose origin the project does not admit.
func ErrInvitationLoginURLInvalid() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("login_url_invalid"), "the invitation login URL is not allowed for this project", nil, nil)
}

// ErrInvitationUserAlreadyActive refuses inviting a user who already has a
// durable sign-in method (password, passkey or SSO).
func ErrInvitationUserAlreadyActive() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("user_already_active"), "the user already has a sign-in method", nil, nil)
}

// ErrInvitationUserNotActive refuses inviting a deactivated, suspended or
// pending-purge user to establish credentials.
func ErrInvitationUserNotActive() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("user_not_active"), "the user is not active", nil, nil)
}

// ErrInvitationPendingExists refuses a second live user_activation link for
// the same user (one pending, unexpired activation invite per user).
func ErrInvitationPendingExists() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("pending_exists"), "a pending user_activation invitation already exists for this user", nil, nil)
}

// ErrInvitationRedeemViaFlow refuses accept/reject for user_activation: those
// invitations are redeemed in the login flow, not on the accept page.
func ErrInvitationRedeemViaFlow() Error {
	return newError(PrefixInvitation.ErrorCodePrefix("redeem_via_flow"), "redeem this invitation in the login flow with purpose invite", nil, nil)
}

// InvitationType names what accepting an invitation grants. Each type keeps
// its own fields in the object named after it.
type InvitationType string

const (
	InvitationTypeProjectMember  InvitationType = "project_member"
	InvitationTypeUserActivation InvitationType = "user_activation"
)

// InvitationStatus is an invitation's lifecycle status. Storage keeps pending,
// accepted and rejected; expired is a pending invitation past its expiry.
type InvitationStatus string

const (
	InvitationStatusPending  InvitationStatus = "pending"
	InvitationStatusAccepted InvitationStatus = "accepted"
	InvitationStatusRejected InvitationStatus = "rejected"
	InvitationStatusExpired  InvitationStatus = "expired"
)

// InvitationProjectMember is the project_member type's object.
type InvitationProjectMember struct {
	// Relation is the project role the accepter receives: viewer, editor or
	// admin, as in POST /role_assignments. The stored payload keeps the
	// key relation.
	Relation string `json:"relation"`
}

// InvitationUserActivation is the user_activation type's object: the existing
// user who may redeem the link to establish a credential.
type InvitationUserActivation struct {
	UserID string `json:"user_id"`
}

// InvitationMetadata is what the administrator entered so other
// administrators know who the link is for. It is displayed, never matched.
type InvitationMetadata struct {
	Name string `json:"name"`
}

// Invitation is a link that grants its type's target to whoever redeems it
// (ADR 086). Only the hash of the link's token is stored.
type Invitation struct {
	ProjectID     string
	ID            string
	Type          InvitationType
	ProjectMember *InvitationProjectMember
	// UserActivation is set when Type is user_activation.
	UserActivation *InvitationUserActivation
	// EncryptedMetadata is the metadata JSON encrypted with the project's key,
	// opaque to storage, so validate it before encrypting. Nil once
	// accepted; a decline keeps it.
	EncryptedMetadata *string
	// Status is the stored status, never expired; StatusAt derives that.
	Status        InvitationStatus
	CreatedBy     *string
	CreatedByType *EventActorType
	CreatedAt     time.Time
	ExpiresAt     time.Time
	JourneyID     string
	// RespondedBy and RespondedAt say who accepted or declined and when;
	// Status says which. Nil while pending or expired.
	RespondedBy *string
	RespondedAt *time.Time
	// TokenHash is HashSecret of the link's token.
	TokenHash Hashed
}

// StatusAt is the invitation's status at now: pending past ExpiresAt is
// expired.
func (i *Invitation) StatusAt(now time.Time) InvitationStatus {
	if i.Status == InvitationStatusPending && !now.Before(i.ExpiresAt) {
		return InvitationStatusExpired
	}
	return i.Status
}

// InvitationField enumerates the fields of Invitation which can be used for
// filtering and ordering in list operations.
type InvitationField uint8

const (
	InvitationFieldUnspecified InvitationField = iota
	InvitationFieldProjectID
	InvitationFieldID
	InvitationFieldType
	InvitationFieldStatus
	InvitationFieldCreatedAt
	InvitationFieldExpiresAt
	// InvitationFieldUserID is payload.user_id for user_activation rows
	// (dialect JSON path; matches idx_invitations_project_type_user).
	InvitationFieldUserID
)
