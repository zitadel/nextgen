package domain

// IntegrityMode is how a project keeps its sign-in configuration consistent.
type IntegrityMode string

const (
	// IntegrityModeOff leaves releases and deployments to the caller.
	IntegrityModeOff IntegrityMode = "off"
	// IntegrityModeValidateOnSave makes every accepted save the live version.
	IntegrityModeValidateOnSave IntegrityMode = "validate_on_save"
	// IntegrityModePinnedLogins moves a Login to newer revisions only on request.
	IntegrityModePinnedLogins IntegrityMode = "pinned_logins"
)

// PrefixIntegrity is the error code prefix of the integrity modes' refusals.
const PrefixIntegrity ResourcePrefix = "integrity"

// ParseIntegrityMode reads a stored or sent mode; the empty string is off.
func ParseIntegrityMode(value string) (IntegrityMode, error) {
	switch mode := IntegrityMode(value); mode {
	case "":
		return IntegrityModeOff, nil
	case IntegrityModeOff, IntegrityModeValidateOnSave, IntegrityModePinnedLogins:
		return mode, nil
	}
	return "", ErrIntegrityModeInvalid()
}

func ErrIntegrityModeInvalid() Error {
	return newError(PrefixIntegrity.ErrorCodePrefix("mode_invalid"), "integrity_mode is one of off, validate_on_save, pinned_logins", nil, nil)
}

// Rule slugs an IntegrityFailure names.
const (
	IntegrityRuleRequiredFieldNotCollected = "required_field_not_collected"
	IntegrityRuleUnknownField              = "unknown_field"
	IntegrityRuleSecondFactorMissing       = "second_factor_missing"
	IntegrityRuleUnresolvedReference       = "unresolved_reference"
	IntegrityRuleInvalid                   = "invalid"
	// The Login an application names does not exist, or serves nothing yet.
	IntegrityRuleLoginNotFound = "login_not_found"
	IntegrityRuleLoginNotLive  = "login_has_no_version"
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

// ErrIntegrityModeMismatch refuses an operation the project's mode does not offer.
func ErrIntegrityModeMismatch(mode IntegrityMode) Error {
	return newError(PrefixIntegrity.ErrorCodePrefix("mode_mismatch"), "The project's integrity_mode does not offer this operation.", map[string]string{"integrity_mode": string(mode)}, nil)
}
