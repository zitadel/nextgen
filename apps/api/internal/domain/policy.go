package domain

import "time"

// PrefixPolicy namespaces policy ids ("pol_01KX..."), the id a policy keeps
// across its revisions (ADR 063, ADR 066).
const PrefixPolicy ResourcePrefix = "pol"

// PrefixPolicyRevision namespaces policy revision ids ("polrev_01KX..."), the
// id of one immutable revision.
const PrefixPolicyRevision ResourcePrefix = "polrev"

// PolicyPassword is the policy every password set is evaluated against.
const PolicyPassword = "password"

// OperationPasswordSet is the operation a password set is, which a recorded
// decision has (ADR 066). It is named after the event the set emits.
const OperationPasswordSet = string(EventTypeAuthFactorPasswordSet)

// PolicySignUp is the policy a sign-up is evaluated against.
const PolicySignUp = "sign_up"

// OperationUserCreate is the operation a sign-up is, which a recorded decision
// has (ADR 088). It is named after `user.created`, the event it precedes.
const OperationUserCreate = "user.create"

// PolicyClientAdmission is the policy a client nobody registered is
// evaluated against before it is served: one that presents a client ID
// metadata document (ADR 082 §9).
const PolicyClientAdmission = "client_admission"

// OperationClientAdmit is the operation that admits a client by its document.
const OperationClientAdmit = "auth.client.admit"

// PolicyAuthentication is the policy that sets what every session in the
// project has to prove (ADR 097).
const PolicyAuthentication = "authentication"

// OperationAuthAttemptHandOff is the operation the handoff of an auth attempt
// is: the one the authentication policy refuses at sign-in.
const OperationAuthAttemptHandOff = "auth.attempt.hand_off"

// PolicyFactorEnrollment is the policy a method enrollment is evaluated
// against (ADR 097). Enrollment does not read it yet.
const PolicyFactorEnrollment = "factor_enrollment"

func ErrPolicyNotFound() Error {
	return newError(PrefixPolicy.ErrorCodePrefix("not_found"), "policy: not found", nil, nil)
}

// ErrPolicyInvalid rejects an instance that does not fit its policy's
// template: an unknown policy name or setting, a value of the wrong type or out
// of bounds, or a failed config rule. details names what failed, as
// [PolicyInvalidDetails] when the template found it.
func ErrPolicyInvalid(details any, parent error) Error {
	return newError(PrefixPolicy.ErrorCodePrefix("invalid"), "policy: invalid", details, parent)
}

func ErrPolicyPermissionDenied() Error {
	return newError(PrefixPolicy.ErrorCodePrefix("permission_denied"), "policy: the caller's project role does not allow this operation", nil, nil)
}

// ErrPolicyRevisionConflict reports that another revision of the same policy
// was published at the same instant, or that a concurrent first publish of
// the policy won. Retrying publishes on top of it.
func ErrPolicyRevisionConflict() Error {
	return newError(PrefixPolicy.ErrorCodePrefix("revision_conflict"), "policy: another revision of the same policy was published at the same instant; retry", nil, nil)
}

// PolicyDenialDetails is the client-facing detail of a policy denial: the
// policy, the operation that evaluated it, and each failed rule with the
// value of the setting it reads, e.g. {"min_length": 12}.
type PolicyDenialDetails struct {
	Policy     string         `json:"policy"`
	Operation  string         `json:"operation"`
	Violations map[string]any `json:"violations"`
}

// PolicyInvalidDetails lists every way a published instance does not fit
// its template, the settings first, then the config rules. It names settings
// and rules only, never a value.
type PolicyInvalidDetails struct {
	Violations []PolicyViolation `json:"violations"`
}

// PolicyViolation is one setting that is unknown, of the wrong type or out of
// bounds, or one config rule that does not hold, with the settings it reads.
type PolicyViolation struct {
	Setting    string   `json:"setting,omitempty"`
	ConfigRule string   `json:"config_rule,omitempty"`
	Settings   []string `json:"settings,omitempty"`
}

// Policy is one revision of a project's policy instance, Name being the policy's name
// (ADR 066). ID is shared by every revision of the policy in the
// project; RevisionID names this revision. Config is the instance's settings
// as published, a JSON object the policy's template validates.
type Policy struct {
	ProjectID  string
	ID         string
	RevisionID string
	Name       string
	Config     []byte
	// CreatedAt is when the policy was first published; UpdatedAt when this
	// revision was.
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PolicyField enumerates the fields of Policy that reads filter and order on.
type PolicyField uint8

const (
	PolicyFieldUnspecified PolicyField = iota
	PolicyFieldProjectID
	PolicyFieldID
	PolicyFieldName
	PolicyFieldRevisionID
	PolicyFieldCreatedAt
	PolicyFieldUpdatedAt
)
