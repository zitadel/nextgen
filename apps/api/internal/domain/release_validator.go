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

// validateReleaseMFA checks that mfa: true in the auth.attempt.hand_off
// policy can be met. The auth.factor.enroll policy must set first_enrollment,
// and every schema whose users sign in must enable passkey, the only factor
// that meets mfa so far. See §2 and §3 of the authentication requirements ADR
// (#3369).
func validateReleaseMFA(content ReleaseContent, documents map[string]*jsonschema.Schema) error {
	var handOff struct {
		MFA bool `json:"mfa"`
	}
	var enroll struct {
		FirstEnrollment string `json:"first_enrollment"`
	}
	for _, policy := range content.Policies {
		var config any
		switch policy.Operation {
		case PolicyOperationAttemptHandOff:
			config = &handOff
		case PolicyOperationFactorEnroll:
			config = &enroll
		default:
			continue
		}
		if err := json.Unmarshal(policy.Config, config); err != nil {
			return ErrInternal(err).WithMessage("failed to decode policy config")
		}
	}
	if !handOff.MFA {
		return nil
	}
	if enroll.FirstEnrollment == "" {
		return ErrReleaseInvalid("set first_enrollment in the auth.factor.enroll policy, or add that policy if the release has none, because mfa: true needs it", nil).
			WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindPolicy, PolicyOperationFactorEnroll))
	}
	for _, schema := range content.Schemas {
		objectType := *schema.ObjectType
		authMethods, err := NewSchemaReader(documents[objectType]).AuthMethods()
		if err != nil {
			return ErrInternal(err).WithMessage("failed to read user schema auth methods")
		}
		// A schema whose users cannot start a sign-in has nothing to meet.
		if !authMethods.IsEnabled("password") && !authMethods.IsEnabled("passkey") && !authMethods.IsEnabled("sso") {
			continue
		}
		if !authMethods.IsEnabled("passkey") {
			return ErrReleaseInvalid("enable passkey in x-auth-methods, because only a passkey meets mfa: true so far", nil).
				WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindSchema, objectType))
		}
		for _, flow := range content.FlowDefinitions {
			if flow.UserSchema != objectType {
				continue
			}
			if err := validateReleaseMFAFlow(flow); err != nil {
				return err
			}
		}
	}
	return nil
}

// mfaFlowNeeds is the passkey action each purpose needs under mfa: true, and
// the outcomes the walk does not follow under the purpose. Some change the
// purpose (applyOutcomeFlip in the flow engine). The engine never raises
// user_not_found under register (dispatchChallenges).
var mfaFlowNeeds = []struct {
	purpose FlowDefinitionPurpose
	kind    FlowActionKind
	skipped []string
}{
	{FlowDefinitionPurposeLogin, FlowActionKindPasskey, []string{FlowImplicitOutcomeUserNotFound, FlowImplicitOutcomeSSOUserNotFound}},
	{FlowDefinitionPurposeRegister, FlowActionKindPasskeyRegister, []string{FlowImplicitOutcomeUserAlreadyExists, FlowImplicitOutcomeUserNotFound}},
}

// validateReleaseMFAFlow requires, for each purpose in mfaFlowNeeds that the
// flow serves, a step with the purpose's passkey action that its entry step
// reaches without the transitions mfaFlowNeeds skips. One path is enough.
func validateReleaseMFAFlow(flow *FlowDefinition) error {
	for _, need := range mfaFlowNeeds {
		entry, ok := flow.Purposes[need.purpose]
		if !ok {
			continue
		}
		adj := make(map[string][]string, len(flow.Steps))
		for _, step := range flow.Steps {
			for key, t := range step.Transitions {
				// A transition with a purpose goes to that purpose's entry step:
				// out of this purpose, or back to its start.
				if !t.IsCurrentFlow() || t.Purpose != nil || slices.Contains(need.skipped, key) {
					continue
				}
				adj[step.Name] = append(adj[step.Name], flow.TransitionTarget(t))
			}
		}
		reachable := make(map[string]struct{})
		bfsReachable(entry, adj, reachable)
		found := slices.ContainsFunc(flow.Steps, func(step FlowDefinitionStep) bool {
			_, ok := reachable[step.Name]
			return ok && slices.ContainsFunc(step.Actions, func(a FlowStepAction) bool { return a.Kind == need.kind })
		})
		if !found {
			return ErrReleaseInvalid(fmt.Sprintf("add an action of kind %s to a step the %s purpose reaches, because mfa: true needs it", need.kind, need.purpose), nil).
				WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindFlowDefinition, flow.Name))
		}
	}
	return nil
}
