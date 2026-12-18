package domain

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/ianlancetaylor/jsonschema"
)

// FlowFieldResolver maps property names referenced by a flow step to
// fully-resolved [FlowField] payloads, surfaces the implicit transition
// outcomes the schema implies (the designated `x-identifier` property
// implies a `user_not_found` outcome), and validates submitted values against the
// schema-derived rules.
//
// The contract is shaped to the user meta-schema at
// api/openapi/endpoints/schemas/user-schema.yaml.
type FlowFieldResolver interface {
	// Resolve returns the per-field metadata for fields against the
	// provided user schema. stepName is the flow step the fields are
	// being resolved for; it prefixes each field's text_key
	// (`<stepName>.field.<name>`). Schema loading is the caller's
	// responsibility — see [SchemaResolver].
	Resolve(schema *jsonschema.Schema, stepName string, fields []Field) (FlowResolvedFields, error)

	// Validate checks submitted values against the rules carried by a
	// previously resolved field set.
	Validate(fields FlowResolvedFields, values map[string]any) error

	// MissingRequired reports the required fields absent from values.
	// Applied only on field-collecting actions (the submit action and the
	// passkey-register issue leg); other actions legitimately submit a
	// subset of fields or none.
	MissingRequired(fields FlowResolvedFields, values map[string]any) FlowFieldValidationErrors
}

// FlowResolvedFields is the output of [FlowFieldResolver.Resolve].
type FlowResolvedFields struct {
	// Fields holds the resolved per-field metadata in the same order as
	// the property names passed to Resolve.
	Fields []FlowField

	// ImplicitOutcomes lists the reserved transition outcomes each
	// field contributes, keyed by field name. The state machine uses it
	// to validate flow definitions and route schema-derived transitions.
	ImplicitOutcomes map[string][]string

	// IdentifierName is the property the schema designates as the
	// identifier (`x-identifier`), whether or not this step collects it.
	// Empty when the schema designates nothing.
	IdentifierName string
}

// FlowField is the resolved per-field metadata.
type FlowField struct {
	// Name is the user-schema property this field collects, as a dotted
	// path for a nested property (`address.street`).
	Name string

	// Type is the UI input kind the client should render. It is
	// derived from the property's JSON `type` and `format` in the user
	// meta-schema. The reserved `x-auth-methods#<method>` field name
	// forces the input kind matching that credential method
	// (e.g. `x-auth-methods#password` → password).
	Type FlowFieldType

	// TextKey is a localization key for the field label (e.g.
	// `field.email`). Resolved client-side via the `| t` filter.
	TextKey string

	// Required reflects membership in the schema's `required` array at
	// every level of the field's path: a nested leaf is required only
	// when each of its ancestors is required too, matching what schema
	// validation accepts for the document as a whole.
	Required bool

	// Value is an optional pre-fill (e.g. an identifier carried over
	// from a pivot). Nil when no pre-fill applies.
	Value *string

	// ReadOnly marks a Value the submit refuses to change: a verified unique
	// provider claim on a step that creates the user from an SSO identity.
	ReadOnly bool

	// Validation carries the schema-derived validation rules. Nil when
	// the property has no rules beyond its JSON type.
	Validation *FlowFieldValidation

	// Unique mirrors the property's `x-unique` annotation: the scope at
	// which the value must be unique, or [AttributeUniquenessUnspecified]
	// when absent. The user-creation path consults it to set the
	// per-attribute uniqueness scope on storage.
	Unique AttributeUniqueness

	// Autocomplete is the HTML autofill token for this field's input, or
	// empty when none applies. See [AutocompleteForField].
	Autocomplete string

	// Challenge names the auth-attempt challenge the field maps to, or
	// [FlowFieldChallengeNone] when the field carries neither an
	// identifier nor a credential proof. Derivation paths: the field
	// naming the schema's designated identifier (the schema-root
	// `x-identifier` path, ADR 058) surfaces as
	// [FlowFieldChallengeIdentifier]; the reserved `x-auth-methods#password` field
	// name combined with `x-auth-methods.password.enabled = true` at
	// the schema root surfaces as [FlowFieldChallengePassword]. Other
	// credential kinds (passkey, magic_link, sso, otp) do not have
	// field-shaped proofs and are produced by the state machine as
	// challenge steps, not by the resolver. The state machine consults
	// Challenge on submit to route the value — identifier fields drive
	// identifier resolution (and the `user_not_found` implicit outcome),
	// password fields drive the password challenge.
	Challenge FlowFieldChallenge
}

// FlowFieldChallenge names the auth-attempt challenge a field maps
// to. Values mirror the keys of `x-auth-methods` in the user
// meta-schema (api/openapi/endpoints/schemas/user-schema.yaml).
// `identifier` is sourced from the schema-root `x-identifier`
// designation; `password` is sourced from the reserved
// `x-auth-methods#password` field name combined with
// `x-auth-methods.password.enabled` at the schema root. The remaining
// credential values (passkey, magic_link, sso, otp) have no
// field-shaped proof and are produced by the state machine as
// challenge steps rather than by the resolver. Empty means the field
// maps to no challenge.
type FlowFieldChallenge string

const (
	FlowFieldChallengeNone       FlowFieldChallenge = ""
	FlowFieldChallengeIdentifier FlowFieldChallenge = "identifier"
	FlowFieldChallengePassword   FlowFieldChallenge = "password"
	FlowFieldChallengePasskey    FlowFieldChallenge = "passkey"
	FlowFieldChallengeMagicLink  FlowFieldChallenge = "magic_link"
	FlowFieldChallengeSSO        FlowFieldChallenge = "sso"
	FlowFieldChallengeOTP        FlowFieldChallenge = "otp"
	FlowFieldChallengeInvitation FlowFieldChallenge = "invitation"
)

// HTML autofill tokens the engine puts on [FlowField.Autocomplete].
const (
	AutocompleteUsername        = "username"
	AutocompleteCurrentPassword = "current-password"
	AutocompleteNewPassword     = "new-password"
)

// passwordPurpose is what a password field means under one purpose: the
// autofill token the form carries, and whether the user chooses the password
// there or enters one they have. The two are kept apart on purpose. The token
// describes what the form asks for, for password managers; choosing decides
// whether the project's password policy bounds the field
// ([flowengine.Runtime.applyPasswordPolicy]). Neither follows the other,
// and dispatch decides what the engine does with the value on its own terms.
type passwordPurpose struct {
	autocomplete string
	chooses      bool
}

// passwordPurposes maps the purposes that collect a password, one at a time,
// deliberately. An unlisted purpose yields no token and no choosing rather
// than inheriting a default, so reauth cannot tell a password manager to
// generate a replacement for the password it is asking the user to confirm,
// nor hold that password to a policy it may predate. A journey that collects
// a password adds its entry here.
var passwordPurposes = map[FlowDefinitionPurpose]passwordPurpose{
	FlowDefinitionPurposeLogin:    {autocomplete: AutocompleteCurrentPassword},
	FlowDefinitionPurposeRegister: {autocomplete: AutocompleteNewPassword, chooses: true},
	FlowDefinitionPurposeRecovery: {autocomplete: AutocompleteNewPassword, chooses: true},
	FlowDefinitionPurposeInvite:   {autocomplete: AutocompleteNewPassword, chooses: true},
}

// AutocompleteForField returns the autofill token for a resolved field under
// the given purpose, or "" when none applies.
//
// The identifier always takes [AutocompleteUsername], whatever its type. That
// is the token a password manager pairs with a password; `email` means contact
// information, so an email-typed identifier tagged with it would describe the
// same value two different ways across an identifier step and a password step
// and weaken the pairing the tokens exist to establish.
func AutocompleteForField(f FlowField, purpose FlowDefinitionPurpose) string {
	switch f.Challenge {
	case FlowFieldChallengeIdentifier:
		return AutocompleteUsername
	case FlowFieldChallengePassword:
		return passwordPurposes[purpose].autocomplete
	}
	return ""
}

// FlowFieldValidation carries the validation rules the resolver
// surfaces to the client and enforces on submit. Each field maps to a
// user meta-schema keyword on [user-property.yaml]:
//
//   - Format    ↔ `format`, asserted as on a user write ([AttributeFormatValid])
//   - MinLength ↔ `minLength`
//   - MaxLength ↔ `maxLength`
//   - Enum      ↔ `enum` (closed set of allowed string values)
//   - Const     ↔ `const` (property pinned to a fixed value)
//
// Zero values mean "no rule". JSON Schema's `pattern` keyword is not
// part of the user meta-schema and is intentionally not surfaced.
type FlowFieldValidation struct {
	Format    string
	MinLength int
	MaxLength int
	Enum      []string

	// Const, when non-nil, pins the property to a fixed value (JSON
	// Schema `const`) of any type — e.g. a must-accept checkbox uses
	// `const: true`. A differing submission is reported as
	// [FlowFieldValidationRuleFormat], or [FlowFieldValidationRuleRequired]
	// for an unticked must-accept checkbox.
	Const any
}

// FlowFieldType names the input kind the client should render. Mirrors
// the `type` enum in the OpenAPI flow-field component.
type FlowFieldType string

const (
	// FlowFieldTypeUnknown is a reserved field type that is only used in case of errors
	FlowFieldTypeUnknown  FlowFieldType = "unknown"
	FlowFieldTypeText     FlowFieldType = "text"
	FlowFieldTypeEmail    FlowFieldType = "email"
	FlowFieldTypePassword FlowFieldType = "password"
	FlowFieldTypeTel      FlowFieldType = "tel"
	FlowFieldTypeNumber   FlowFieldType = "number"
	FlowFieldTypeURL      FlowFieldType = "url"
	FlowFieldTypeDate     FlowFieldType = "date"
	FlowFieldTypeDateTime FlowFieldType = "date_time"
	FlowFieldTypeHidden   FlowFieldType = "hidden"
	FlowFieldTypeCheckbox FlowFieldType = "checkbox"
	FlowFieldTypeSelect   FlowFieldType = "select"
)

// FlowFieldValidationRule names a schema-derived validation rule the
// resolver enforces. Each rule doubles as the key suffix of the wire
// dialect (see [FlowFieldValidationError.TextKey]), so a new rule also
// needs a generic `error.field_<rule>` catalog entry and a suffix
// mapping in the client's `localiseFlowErrorKeys`
// (packages/components/src/orchestrator/liquid.ts).
type FlowFieldValidationRule string

const (
	FlowFieldValidationRuleRequired  FlowFieldValidationRule = "required"
	FlowFieldValidationRuleFormat    FlowFieldValidationRule = "format"
	FlowFieldValidationRuleMinLength FlowFieldValidationRule = "min_length"
	FlowFieldValidationRuleMaxLength FlowFieldValidationRule = "max_length"
	FlowFieldValidationRuleUnknown   FlowFieldValidationRule = "unknown_field"
)

// FlowFieldValidationError is a single rule violation reported by
// [FlowFieldResolver.Validate].
type FlowFieldValidationError struct {
	Field string
	Rule  FlowFieldValidationRule
}

func (e FlowFieldValidationError) Error() string {
	return "flow field " + e.Field + ": " + string(e.Rule)
}

// TextKey returns the client-facing localisation key for the violation:
// `error.<field>_<rule>`, with the format rule aliased to `_invalid` —
// the text catalog's existing spelling (`error.email_invalid`). Field
// names are used verbatim, credential shape included
// (`error.x-auth-methods#password_required`): tenant schemas keep field
// naming open, so clients resolve unknown keys through generic
// `error.field_<rule>` fallbacks instead of a closed catalog — see
// `localiseFlowErrorKeys` in
// packages/components/src/orchestrator/liquid.ts.
func (e FlowFieldValidationError) TextKey() string {
	suffix := string(e.Rule)
	if e.Rule == FlowFieldValidationRuleFormat {
		suffix = "invalid"
	}
	return "error." + e.Field + "_" + suffix
}

// FlowFieldValidationErrors collects rule violations. Returned as
// `error` by [FlowFieldResolver.Validate].
type FlowFieldValidationErrors []FlowFieldValidationError

func (e FlowFieldValidationErrors) Error() string {
	parts := make([]string, len(e))
	for i, err := range e {
		parts[i] = err.Error()
	}
	return strings.Join(parts, "; ")
}

// StepError renders the violations for the wire `step.error` field: one
// [FlowFieldValidationError.TextKey] per violation, joined with "; ".
// Clients split on the joiner and localise each key. Error() stays the
// Go-side diagnostic ("flow field email: required") for logs and
// wrapped errors.
func (e FlowFieldValidationErrors) StepError() string {
	parts := make([]string, len(e))
	for i, err := range e {
		parts[i] = err.TextKey()
	}
	return strings.Join(parts, "; ")
}

// FlowFieldPassword is the reserved field a flow collects a password in.
const FlowFieldPassword = AuthMethodPrefix + AuthMethodPassword

// FlowFieldInvitation is the reserved field a flow collects an invitation
// redeem token in. The login widget fills it from the URL fragment.
const FlowFieldInvitation = AuthMethodPrefix + AuthMethodInvitation

// PasswordPolicyStepError renders a password policy violation for a flow
// step: one field-validation key per failed rule on the password field
// (`error.x-auth-methods#password_min_length`), in rule-name order, so the
// form shows it next to the field like any other validation error.
func PasswordPolicyStepError(violations map[string]any) string {
	errs := make(FlowFieldValidationErrors, 0, len(violations))
	for _, rule := range slices.Sorted(maps.Keys(violations)) {
		errs = append(errs, FlowFieldValidationError{Field: FlowFieldPassword, Rule: FlowFieldValidationRule(rule)})
	}
	return errs.StepError()
}

// FlowImplicitOutcomeUserNotFound drives the login → register flip.
const FlowImplicitOutcomeUserNotFound = "user_not_found"

// FlowImplicitOutcomeUserAlreadyExists drives the register → login flip.
const FlowImplicitOutcomeUserAlreadyExists = "user_already_exists"

// FlowImplicitOutcomeSSOUserNotFound drives the login → register flip when
// SSO resolution finds no user for the provider's subject. Raised only by
// SSO resolution, never by a typed identifier, so a shared entry step can
// route the two apart.
const FlowImplicitOutcomeSSOUserNotFound = "sso_user_not_found"

// FlowImplicitOutcomeSSOAuthenticated is raised when SSO resolution binds the
// attempt to a user. A step offering sso_providers must route it.
const FlowImplicitOutcomeSSOAuthenticated = "sso_authenticated"

// implicitOutcomesByChallenge lists the transition outcomes a field
// contributes by virtue of its [FlowFieldChallenge]. New mappings
// (e.g. a future challenge that also implies an outcome) land here as
// additional entries.
var implicitOutcomesByChallenge = map[FlowFieldChallenge][]string{
	FlowFieldChallengeIdentifier: {FlowImplicitOutcomeUserNotFound, FlowImplicitOutcomeUserAlreadyExists},
}

// ImplicitOutcomesForChallenge returns the transition outcomes a field
// contributes by virtue of its challenge. Returns nil when the
// challenge implies no outcomes. Resolvers call it to populate
// [FlowResolvedFields.ImplicitOutcomes]; the state machine calls it to
// validate flow definitions against schema-implied outcomes.
func ImplicitOutcomesForChallenge(c FlowFieldChallenge) []string {
	return implicitOutcomesByChallenge[c]
}

// ErrFlowFieldUnknown is returned by [FlowFieldResolver.Resolve] when a
// requested field name is not a property in the user schema. The
// offending field name is appended via `fmt.Errorf("%w: %q", ...)`.
var ErrFlowFieldUnknown = errors.New("flow field: not a property in the user schema")

// ErrFlowFieldUnsupportedType is returned by [FlowFieldResolver.Resolve]
// when a property declares a JSON `type` set the resolver cannot
// reduce to a single input kind. The nullable idiom `["null", X]` is
// reduced to X and does not trigger this error; any other multi-entry
// union does.
var ErrFlowFieldUnsupportedType = errors.New("flow field: unsupported JSON type")

// ErrFlowFieldNotScalar is returned by [FlowFieldResolver.Resolve] when a
// field names an object- or array-typed property. An object is collected
// one leaf at a time through its dotted path (`address.street`); an array
// has no field-shaped input.
var ErrFlowFieldNotScalar = errors.New("flow field: not a scalar property, name a nested leaf instead")
