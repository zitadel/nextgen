package domain

import (
	"encoding/json"
	"time"
)

// DecisionAction is one action an API wants Zitadel to decide, declared in
// the API's `actions` in the application document (contracts
// docs/design/api/agent-authority.md §3). The API passes Context with each
// call to requestDecision; Rules decide it, first match wins, and no match
// denies.
type DecisionAction struct {
	// Name is unique in the API: [a-z][a-z0-9_.-]*.
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Scope is the scope of the API the caller's token must hold.
	Scope string `json:"scope,omitempty"`
	// Context maps each key the API passes to its type: string, number or
	// boolean.
	Context map[string]string `json:"context,omitempty"`
	Rules   []DecisionRule    `json:"rules"`
}

// DecisionRule is one rule of an action. A rule without When always
// matches.
type DecisionRule struct {
	Name string `json:"name"`
	// When is a CEL expression over context, caller and action.
	When string `json:"when,omitempty"`
	// Decide is allow, deny or ask.
	Decide string `json:"decide"`
	// Approvals is how many people must approve an ask; nil means one.
	Approvals *int `json:"approvals,omitempty"`
}

// The answers a rule gives.
const (
	DecideAllow = "allow"
	DecideDeny  = "deny"
	DecideAsk   = "ask"
)

// The types a context key may have.
const (
	DecisionContextString  = "string"
	DecisionContextNumber  = "number"
	DecisionContextBoolean = "boolean"
)

// RequiredApprovals is how many people must approve an ask of the rule.
func (r DecisionRule) RequiredApprovals() int {
	if r.Approvals == nil {
		return 1
	}
	return *r.Approvals
}

const (
	// PrefixDecision prefixes the id of a decision (ADR 047), and the
	// public error codes of the decision operations (dec.not_found).
	PrefixDecision ResourcePrefix = "dec"
	// PrefixApproval prefixes the id of a decision's approval, and the
	// public error codes of the approval operations (apv.not_found).
	PrefixApproval ResourcePrefix = "apv"
)

const (
	// DecisionAllowTTL is how long an allowed decision may be acted on,
	// once: the API runs the action and reports its outcome before then.
	DecisionAllowTTL = 5 * time.Minute
	// DecisionAskTTL is how long an approval stays open.
	DecisionAskTTL = 24 * time.Hour
	// MaxDecisionOutcomeDetail caps the detail of a reported outcome.
	MaxDecisionOutcomeDetail = 2 << 10
	// MaxDecisionResource caps the opaque resource a decision records.
	MaxDecisionResource = 512
)

// DecisionStatus is where a decision stands.
type DecisionStatus string

const (
	DecisionStatusPending   DecisionStatus = "pending"
	DecisionStatusAllowed   DecisionStatus = "allowed"
	DecisionStatusDenied    DecisionStatus = "denied"
	DecisionStatusDeclined  DecisionStatus = "declined"
	DecisionStatusExpired   DecisionStatus = "expired"
	DecisionStatusSucceeded DecisionStatus = "succeeded"
	DecisionStatusFailed    DecisionStatus = "failed"
	DecisionStatusUnknown   DecisionStatus = "unknown"
)

// DecisionReason says why a decision was given.
type DecisionReason string

const (
	// DecisionReasonRule: a rule matched.
	DecisionReasonRule DecisionReason = "rule"
	// DecisionReasonScope: the caller's token lacks the action's scope.
	DecisionReasonScope DecisionReason = "scope"
	// DecisionReasonDelegation: the delegation the caller acts under is
	// revoked or expired.
	DecisionReasonDelegation DecisionReason = "delegation"
	// DecisionReasonNoRule: no rule matched.
	DecisionReasonNoRule DecisionReason = "no_rule"
)

// ApprovalStatus is where a decision's approval stands.
type ApprovalStatus string

const (
	ApprovalStatusPending  ApprovalStatus = "pending"
	ApprovalStatusGranted  ApprovalStatus = "granted"
	ApprovalStatusDeclined ApprovalStatus = "declined"
	ApprovalStatusExpired  ApprovalStatus = "expired"
)

// The answers an approver gives, and how they signed in to give it.
const (
	ApprovalAnswerApprove = "approve"
	ApprovalAnswerDecline = "decline"

	ApprovalMethodPasskey = "passkey"
	ApprovalMethodSSO     = "sso"
)

// DecisionCallerChain is who a decision was asked for, as Zitadel verified
// it from the token.
type DecisionCallerChain struct {
	// UserID is the user acted for; for an agent acting as itself, empty.
	UserID string `json:"user_id,omitempty"`
	// ClientID is who acts.
	ClientID string `json:"client_id"`
	// Act is the token's act claim, nested as issued; nil when nobody acts
	// for the user.
	Act          json.RawMessage `json:"act,omitempty"`
	DelegationID string          `json:"delegation_id,omitempty"`
	// Grantor is the user who let the delegation happen.
	Grantor string   `json:"-"`
	Scopes  []string `json:"-"`
}

// Delegated reports whether someone acts for the user.
func (c DecisionCallerChain) Delegated() bool {
	return c.DelegationID != "" || len(c.Act) > 0
}

// EventDelegationType is the `delegation_type` the decision's events carry,
// the same the caller's token was issued with: `exchanged` when the token
// came from a token exchange (only an exchange writes act), `delegated` for a
// consent or an identity assertion, `direct` when nobody acts for anyone. It
// is derived from what the decision keeps, so a decision read back later
// (an approval answered, its outcome) names the same type.
func (c DecisionCallerChain) EventDelegationType() string {
	switch {
	case len(c.Act) > 0:
		return DelegationTypeExchange.EventDelegationType()
	case c.DelegationID != "":
		return DelegationTypeConsent.EventDelegationType()
	default:
		return "direct"
	}
}

// Decision is one answer to requestDecision and what became of it. Its
// approval, when the rule asked, shares the row: an approval belongs to one
// decision and is bound to what it asked.
type Decision struct {
	ProjectID string
	ID        string
	// ApplicationID and ApplicationRevisionID name the document whose rules
	// decided.
	ApplicationID         string
	ApplicationRevisionID string
	// API is the API's identifier.
	API string
	// AskedBy is the API client that asked.
	AskedBy  string
	Action   string
	Rule     string
	Decision string
	Reason   DecisionReason
	Status   DecisionStatus
	// Context holds only the keys the action declares.
	Context  map[string]any
	Resource string
	Caller   DecisionCallerChain
	// Relations are the relations the rules checked with allowed(); they
	// are recorded in the decision's event, not stored with it.
	Relations []AuthzRelationCheck
	// ApprovalID is set when the rule asked.
	ApprovalID        string
	ApprovalStatus    ApprovalStatus
	ApprovalsRequired int
	ApprovalsGiven    int
	// Outcome is succeeded or failed once reported, with its detail.
	OutcomeDetail json.RawMessage
	// Receipt is the decision's signed receipt once it is answered, signed
	// when read and never stored.
	Receipt   string
	CreatedAt time.Time
	UpdatedAt time.Time
	// ExpiresAt is when an allowed decision may no longer be acted on, or
	// when a pending approval ends.
	ExpiresAt time.Time
}

// ApprovalAnswer is one person's answer to an approval.
type ApprovalAnswer struct {
	ProjectID  string
	ApprovalID string
	DecisionID string
	ApproverID string
	Answer     string
	Method     string
	CreatedAt  time.Time
}

// ErrDecisionNotFound answers a decision id the caller may not read, or
// that does not exist.
func ErrDecisionNotFound() Error {
	return newError(PrefixDecision.ErrorCodePrefix("not_found"), "decision: not found", nil, nil)
}

// ErrDecisionInvalid refuses a decision request that does not fit the API or
// the action: an unknown API or action, a token issued for another API, a
// context that does not match what the action declares. Details name the
// reason.
func ErrDecisionInvalid(reason string) Error {
	return newError(PrefixDecision.ErrorCodePrefix("invalid"), "decision: the request does not fit the API or the action", map[string]any{"reason": reason}, nil)
}

// ErrDecisionClientUnauthorized refuses a caller that is no client of the
// API, or whose secret is wrong.
func ErrDecisionClientUnauthorized() Error {
	return newError(PrefixDecision.ErrorCodePrefix("client_unauthorized"), "decision: authenticate as one of the API's clients with HTTP Basic", nil, nil)
}

// ErrDecisionTokenInvalid refuses a token Zitadel did not issue, that
// expired, or whose session or grant ended.
func ErrDecisionTokenInvalid() Error {
	return newError(PrefixDecision.ErrorCodePrefix("token_invalid"), "decision: the token is not valid", nil, nil)
}

// ErrDecisionConflict refuses an outcome for a decision that is not allowed,
// or that already has one. Details name the decision's status.
func ErrDecisionConflict(status DecisionStatus) Error {
	return newError(PrefixDecision.ErrorCodePrefix("conflict"), "decision: an outcome is accepted once, for an allowed decision", map[string]any{"status": string(status)}, nil)
}

// ErrApprovalNotFound answers an approval the caller may not read.
func ErrApprovalNotFound() Error {
	return newError(PrefixApproval.ErrorCodePrefix("not_found"), "approval: not found", nil, nil)
}

// ApprovalStepUpMaxAge is how long ago an approver may have signed in with
// a passkey or the company's identity provider (ADR 097 sensitive action).
const ApprovalStepUpMaxAge = 5 * time.Minute

// ErrApprovalUnauthorized refuses an answer without a valid sign-in of the
// approval's project.
func ErrApprovalUnauthorized() Error {
	return newError(PrefixApproval.ErrorCodePrefix("unauthorized"), "approval: sign in to the project to answer", nil, nil)
}

// ErrApprovalStepUpRequired refuses an approver who did not sign in with a
// passkey or the company's identity provider in the last five minutes.
func ErrApprovalStepUpRequired() Error {
	return newError(PrefixApproval.ErrorCodePrefix("step_up_required"), "approval: sign in again with a passkey or your company's identity provider, then answer within five minutes", nil, nil)
}

// ErrApprovalForbidden refuses a person who holds no approver relation on
// the API.
func ErrApprovalForbidden() Error {
	return newError(PrefixApproval.ErrorCodePrefix("forbidden"), "approval: you are not an approver of this API, so you cannot answer this approval", nil, nil)
}

// ErrApprovalSelf refuses the person a decision acts for, the one who
// granted its delegation, or anyone in the chain that acts: approving their
// own agent's request would make the approval no check at all. It is a
// 403 as [ErrApprovalForbidden] is, under a code of its own so the page can
// say why.
func ErrApprovalSelf() Error {
	return newError(PrefixApproval.ErrorCodePrefix("self"), "approval: the agent acts for you, so another approver must answer this approval", nil, nil)
}

// ErrApprovalConflict refuses an answer to an approval that is no longer
// pending, or a second answer from the same person.
func ErrApprovalConflict(reason string) Error {
	return newError(PrefixApproval.ErrorCodePrefix("conflict"), "approval: this approval cannot take the answer", map[string]any{"reason": reason}, nil)
}
