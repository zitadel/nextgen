package domain

import "time"

// PrefixPolicy namespaces policy ids ("pol_01KX..."), the id a policy keeps
// across its revisions (ADR 063, ADR 066).
const PrefixPolicy ResourcePrefix = "pol"

// PrefixPolicyRevision namespaces policy revision ids ("polrev_01KX..."), the
// id of one immutable revision.
const PrefixPolicyRevision ResourcePrefix = "polrev"

func ErrPolicyNotFound() Error {
	return newError(PrefixPolicy.ErrorCodePrefix("not_found"), "policy: not found", nil, nil)
}

// ErrPolicyInvalid rejects an instance that does not fit its operation's
// template: an unknown operation or setting, a value of the wrong type or out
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
// the operation won. Retrying publishes on top of it.
func ErrPolicyRevisionConflict() Error {
	return newError(PrefixPolicy.ErrorCodePrefix("revision_conflict"), "policy: another revision of the same policy was published at the same instant; retry", nil, nil)
}

// PolicyDenialDetails is the client-facing detail of an operation its policy
// refused: the operation, and every failed rule keyed by name with the value
// of the setting it is named after, e.g. {"min_length": 12}.
type PolicyDenialDetails struct {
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

// Policy is one revision of a project's policy instance for one operation
// (ADR 066). ID is shared by every revision of the operation's policy in the
// project; RevisionID names this revision. Config is the instance's settings
// as published, a JSON object the operation's template validates.
type Policy struct {
	ProjectID  string
	ID         string
	RevisionID string
	Operation  string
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
	PolicyFieldOperation
	PolicyFieldRevisionID
	PolicyFieldCreatedAt
	PolicyFieldUpdatedAt
)
