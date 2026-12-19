package domain

// PrefixIntegrity is the error code prefix of a save's refusals.
const PrefixIntegrity ResourcePrefix = "integrity"

// Rule slugs an IntegrityFailure names.
const (
	IntegrityRuleRequiredFieldNotCollected = "required_field_not_collected"
	IntegrityRuleUnknownField              = "unknown_field"
	IntegrityRuleSecondFactorMissing       = "second_factor_missing"
	IntegrityRuleUnresolvedReference       = "unresolved_reference"
	IntegrityRuleInvalid                   = "invalid"
	// IntegrityRuleChangedOutsideApply names a live resource an apply would
	// overwrite although it was last changed through the API or the console.
	IntegrityRuleChangedOutsideApply = "changed_outside_apply"
	// IntegrityRuleNoPrimaryOrigin warns that a save was kept but nothing
	// serves it: the project has no primary origin.
	IntegrityRuleNoPrimaryOrigin = "no_primary_origin"
)

// IntegrityFailure is one resource a change would break, or one that is
// itself refused.
type IntegrityFailure struct {
	Resource string `json:"resource"`
	Rule     string `json:"rule"`
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
}

type IntegrityRefusalDetails struct {
	Failures []IntegrityFailure `json:"failures"`
}

// ErrIntegrityWouldBreak refuses a change that would leave the project's
// configuration inconsistent. Nothing was written.
func ErrIntegrityWouldBreak(failures []IntegrityFailure) Error {
	return newError(PrefixIntegrity.ErrorCodePrefix("would_break"), "The change was not saved.", IntegrityRefusalDetails{Failures: failures}, nil)
}

// IntegrityVersionDetails names the version a stale write should have sent.
type IntegrityVersionDetails struct {
	Version string `json:"version"`
}

// ErrIntegrityVersionConflict reports a failed expected_version check.
func ErrIntegrityVersionConflict(current string) Error {
	return newError(PrefixIntegrity.ErrorCodePrefix("version_conflict"), "The configuration changed since expected_version.", IntegrityVersionDetails{Version: current}, nil)
}

// ErrIntegrityWouldOverwrite refuses an apply that would overwrite what was
// changed through the API or the console since the last apply. Nothing was
// written; the apply's force overwrites it.
func ErrIntegrityWouldOverwrite(failures []IntegrityFailure) Error {
	return newError(PrefixIntegrity.ErrorCodePrefix("would_overwrite"), "The change was not saved: it would overwrite changes made outside an apply.", IntegrityRefusalDetails{Failures: failures}, nil)
}
