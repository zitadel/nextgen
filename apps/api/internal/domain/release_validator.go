package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ianlancetaylor/jsonschema"
)

// ValidateRelease checks the rules that hold between a release's revisions.
// Rules are called directly: the spec's error sets are inferred from static
// calls only.
func ValidateRelease(content ReleaseContent) error {
	pointers, err := content.pointers()
	if err != nil {
		return err
	}
	documents := make(map[string]*jsonschema.Schema, len(content.Schemas))
	for _, schema := range content.Schemas {
		document, err := schema.Document()
		if err != nil {
			return ErrInternal(err).WithMessage("failed to unmarshal user schema")
		}
		documents[*schema.ObjectType] = document
	}
	if err := validateReleaseReferencesClosed(content, pointers, documents); err != nil {
		return err
	}
	if err := validateReleaseFlowDefinitions(content, documents); err != nil {
		return err
	}
	return validateReleaseMFA(content, documents)
}

// validateReleaseReferencesClosed requires every handle a revision names to
// be in the release.
//
// Flow-to-flow transitions are not checked: cross-flow navigation is not
// implemented end to end yet.
func validateReleaseReferencesClosed(content ReleaseContent, pointers []ReleasePointer, documents map[string]*jsonschema.Schema) error {
	type key struct {
		kind   ReleasePointerKind
		handle string
	}
	included := make(map[key]bool)
	for _, pointer := range pointers {
		included[key{pointer.Kind, pointer.Handle}] = true
	}

	for _, flow := range content.FlowDefinitions {
		if !included[key{ReleasePointerKindSchema, flow.UserSchema}] {
			return errReleaseUnresolved(ReleasePointerKindFlowDefinition, flow.Name, "user_schema", flow.UserSchema)
		}
		for _, step := range flow.Steps {
			for _, slug := range step.SSOProviders {
				if !included[key{ReleasePointerKindIDP, slug}] {
					return errReleaseUnresolved(ReleasePointerKindFlowDefinition, flow.Name, "step "+step.Name+" sso_providers", slug)
				}
			}
		}
	}
	for _, schema := range content.Schemas {
		objectType := *schema.ObjectType
		authMethods, err := NewSchemaReader(documents[objectType]).AuthMethods()
		if err != nil {
			return ErrInternal(err).WithMessage("failed to read user schema auth methods")
		}
		for _, slug := range authMethods.SSOProviders() {
			if !included[key{ReleasePointerKindIDP, slug}] {
				return errReleaseUnresolved(ReleasePointerKindSchema, objectType, "x-auth-methods.sso.providers", slug)
			}
		}
	}
	return nil
}

func errReleaseUnresolved(kind ReleasePointerKind, handle, field, ref string) error {
	return ErrReleaseUnresolvedReference().WithMessage(fmt.Sprintf("%s %s: %s %s not found", kind, handle, field, ref))
}

// SchemaSSOProviderSlugs returns the IDP slugs named by a user schema's
// x-auth-methods.sso.providers. Used when assembling a release to auto-pin
// connections the schema references.
func SchemaSSOProviderSlugs(document *jsonschema.Schema) ([]string, error) {
	authMethods, err := NewSchemaReader(document).AuthMethods()
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to read user schema auth methods")
	}
	return authMethods.SSOProviders(), nil
}

// validateReleaseFlowDefinitions validates each flow as a save does, against
// the schema revision in the release instead of the newest one. Runs after
// closure, so the schema is there.
func validateReleaseFlowDefinitions(content ReleaseContent, documents map[string]*jsonschema.Schema) error {
	for _, flow := range content.FlowDefinitions {
		if _, err := ValidateFlowDefinition(documents[flow.UserSchema], *flow); err != nil {
			reason, ok := errors.AsType[Error](err)
			if !ok {
				return ErrInternal(err).WithMessage("failed to validate flow definition")
			}
			details := reason.Details
			if details == nil {
				details = reason.Message
			}
			return ErrReleaseInvalid(details, err).WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindFlowDefinition, flow.Name))
		}
	}
	return nil
}

// validateReleaseMFA refuses a release whose users could never meet
// mfa_enabled in its authentication policy (ADR 097 §2): the
// factor_enrollment policy must set first_enrollment, and every schema whose
// users sign in must enable passkey, the only method that meets mfa_enabled
// so far. Users also sign in when a flow definition of the schema offers an
// SSO provider: the flow engine does not read x-auth-methods.sso.
func validateReleaseMFA(content ReleaseContent, documents map[string]*jsonschema.Schema) error {
	var authentication struct {
		MFAEnabled bool `json:"mfa_enabled"`
	}
	var enrollment struct {
		FirstEnrollment string `json:"first_enrollment"`
	}
	for _, policy := range content.Policies {
		var config any
		switch policy.Name {
		case PolicyAuthentication:
			config = &authentication
		case PolicyFactorEnrollment:
			config = &enrollment
		default:
			continue
		}
		if err := json.Unmarshal(policy.Config, config); err != nil {
			return ErrInternal(err).WithMessage("failed to decode policy config")
		}
	}
	if !authentication.MFAEnabled {
		return nil
	}
	if enrollment.FirstEnrollment == "" {
		return ErrReleaseInvalid("set first_enrollment in the factor_enrollment policy, or add that policy if the release has none, because mfa_enabled: true needs it", nil).
			WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindPolicy, PolicyFactorEnrollment))
	}
	for _, schema := range content.Schemas {
		objectType := *schema.ObjectType
		authMethods, err := NewSchemaReader(documents[objectType]).AuthMethods()
		if err != nil {
			return ErrInternal(err).WithMessage("failed to read user schema auth methods")
		}
		offersSSO := slices.ContainsFunc(content.FlowDefinitions, func(flow *FlowDefinition) bool {
			return flow.UserSchema == objectType &&
				slices.ContainsFunc(flow.Steps, func(step FlowDefinitionStep) bool { return len(step.SSOProviders) > 0 })
		})
		// A schema whose users cannot start a sign-in has no requirement to meet.
		if !authMethods.IsEnabled("password") && !authMethods.IsEnabled("passkey") && !authMethods.IsEnabled("sso") && !offersSSO {
			continue
		}
		if !authMethods.IsEnabled("passkey") {
			return ErrReleaseInvalid("enable passkey in x-auth-methods, because only a passkey meets mfa_enabled: true so far", nil).
				WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindSchema, objectType))
		}
	}
	return nil
}
