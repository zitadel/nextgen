package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ianlancetaylor/jsonschema"
)

// mfaFlowNeeds is the passkey action each purpose needs under mfa_enforced,
// and the outcomes the walk does not follow under the purpose. Some change
// the purpose (applyOutcomeFlip in the flow engine). Under login, only an SSO
// collision or a passkey registration raises user_already_exists, so a typed
// sign-in never takes it. The engine never raises user_not_found under
// register (dispatchChallenges). sso_authenticated also changes register to
// login, but the register walk follows it: a user the provider's sign-in just
// created can still add a passkey behind it.
//
// entered are the outcomes that change the other purpose to this one. The
// engine changes the purpose whether or not the flow has an entry step for
// it. The two entries are each other's other purpose.
var mfaFlowNeeds = []struct {
	purpose FlowDefinitionPurpose
	kind    FlowActionKind
	skipped []string
	entered []string
}{
	{
		FlowDefinitionPurposeLogin, FlowActionKindPasskey,
		[]string{FlowImplicitOutcomeUserNotFound, FlowImplicitOutcomeSSOUserNotFound, FlowImplicitOutcomeUserAlreadyExists},
		[]string{FlowImplicitOutcomeUserAlreadyExists},
	},
	{
		FlowDefinitionPurposeRegister, FlowActionKindPasskeyRegister,
		[]string{FlowImplicitOutcomeUserAlreadyExists, FlowImplicitOutcomeUserNotFound},
		[]string{FlowImplicitOutcomeUserNotFound, FlowImplicitOutcomeSSOUserNotFound},
	},
}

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
	if err := validateReleaseSignUpChallenge(content); err != nil {
		return err
	}
	return validateReleaseMFA(content, documents)
}

// validateReleaseSignUpChallenge refuses a flow that signs people up beside a
// sign_up policy with the application's own captcha. Only a sign-up page the
// application draws can show that one, so the flow's sign-up would fail for
// every visitor.
func validateReleaseSignUpChallenge(content ReleaseContent) error {
	for _, policy := range content.Policies {
		if policy.Name != PolicySignUp {
			continue
		}
		var config struct {
			Challenge string `json:"challenge"`
		}
		if err := json.Unmarshal(policy.Config, &config); err != nil {
			return ErrInternal(err).WithMessage("failed to decode policy config")
		}
		if config.Challenge == "" || config.Challenge == SignupGateProvider {
			continue
		}
		for _, flow := range content.FlowDefinitions {
			if flowSignsUp(flow) {
				return ErrReleaseInvalid(fmt.Sprintf("remove the flow definition, or set challenge to %s in the sign_up policy, because a flow cannot show the %s captcha", SignupGateProvider, config.Challenge), nil).
					WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindFlowDefinition, flow.Name))
			}
		}
	}
	return nil
}

// flowSignsUp reports whether a step of the flow creates a user that has to
// spend the sign-up proof: with its fields, or with a passkey.
func flowSignsUp(flow *FlowDefinition) bool {
	registers := flowServesRegister(flow)
	return slices.ContainsFunc(flow.Steps, func(step FlowDefinitionStep) bool {
		return step.OnSuccessSpec().SpendsSignupProof || registers && slices.ContainsFunc(step.Actions, func(action FlowStepAction) bool {
			return action.Kind == FlowActionKindPasskeyRegister
		})
	})
}

// flowServesRegister reports whether the flow has an entry step for register, or
// routes an outcome of a sign-in that changes to it.
func flowServesRegister(flow *FlowDefinition) bool {
	if _, ok := flow.Purposes[FlowDefinitionPurposeRegister]; ok {
		return true
	}
	return slices.ContainsFunc(flow.Steps, func(step FlowDefinitionStep) bool {
		return slices.ContainsFunc([]string{FlowImplicitOutcomeUserNotFound, FlowImplicitOutcomeSSOUserNotFound}, func(outcome string) bool {
			t, ok := step.Transitions[outcome]
			return ok && t.IsCurrentFlow() && t.Purpose == nil
		})
	})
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
	// A connection without a sign-in protocol, one that only trusts an
	// issuer for Cross App Access, may travel with a release, but nothing in
	// it signs users in with one.
	notSignIn := make(map[string]bool)
	for _, connection := range content.IDPConnections {
		doc, err := ParseIDPConnectionDocument(connection.Document)
		if err != nil {
			return ErrInternal(err).WithMessage("failed to read identity provider connection document")
		}
		if doc.Protocol == nil {
			notSignIn[connection.Slug] = true
		}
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
				if notSignIn[slug] {
					return errReleaseNotSignIn(ReleasePointerKindFlowDefinition, flow.Name, "step "+step.Name+" sso_providers", slug)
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
			if notSignIn[slug] {
				return errReleaseNotSignIn(ReleasePointerKindSchema, objectType, "x-auth-methods.sso.providers", slug)
			}
		}
	}
	return nil
}

func errReleaseUnresolved(kind ReleasePointerKind, handle, field, ref string) error {
	return ErrReleaseUnresolvedReference().WithMessage(fmt.Sprintf("%s %s: %s %s not found", kind, handle, field, ref))
}

// errReleaseNotSignIn refuses a sign-in provider that has no sign-in
// protocol: it only trusts an issuer for Cross App Access.
func errReleaseNotSignIn(kind ReleasePointerKind, handle, field, ref string) error {
	return ErrReleaseUnresolvedReference().WithMessage(fmt.Sprintf("%s %s: %s %s has no sign-in protocol and signs nobody in", kind, handle, field, ref))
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
// mfa_enforced in its authentication policy (ADR 097 §2). The
// factor_enrollment policy must set first_enrollment, and every schema whose
// users sign in must pass validateReleaseMFASchema.
func validateReleaseMFA(content ReleaseContent, documents map[string]*jsonschema.Schema) error {
	mfaEnforced, firstEnrollment, err := releaseMFASettings(content.Policies)
	if err != nil || !mfaEnforced {
		return err
	}
	if firstEnrollment == "" {
		return ErrReleaseInvalid("set first_enrollment in the factor_enrollment policy, or add that policy if the release has none, because mfa_enforced: true needs it", nil).
			WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindPolicy, PolicyFactorEnrollment))
	}
	for _, schema := range content.Schemas {
		objectType := *schema.ObjectType
		var flows []*FlowDefinition
		for _, flow := range content.FlowDefinitions {
			if flow.UserSchema == objectType {
				flows = append(flows, flow)
			}
		}
		if err := validateReleaseMFASchema(objectType, documents[objectType], flows); err != nil {
			return err
		}
	}
	return nil
}

// PolicyMFAEnforced reads mfa_enforced from an authentication policy revision.
func PolicyMFAEnforced(authentication *Policy) (bool, error) {
	mfaEnforced, _, err := releaseMFASettings([]*Policy{authentication})
	return mfaEnforced, err
}

// releaseMFASettings reads mfa_enforced from the authentication policy and
// first_enrollment from the factor_enrollment policy. A release without the
// policy leaves the setting at its zero value.
func releaseMFASettings(policies []*Policy) (mfaEnforced bool, firstEnrollment string, err error) {
	var authentication struct {
		MFAEnforced bool `json:"mfa_enforced"`
	}
	var enrollment struct {
		FirstEnrollment string `json:"first_enrollment"`
	}
	for _, policy := range policies {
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
			return false, "", ErrInternal(err).WithMessage("failed to decode policy config")
		}
	}
	return authentication.MFAEnforced, enrollment.FirstEnrollment, nil
}

// validateReleaseMFASchema requires a schema whose users sign in to enable
// passkey, the only method that meets mfa_enforced so far, and each of its
// flow definitions to offer one.
func validateReleaseMFASchema(objectType string, document *jsonschema.Schema, flows []*FlowDefinition) error {
	authMethods, err := NewSchemaReader(document).AuthMethods()
	if err != nil {
		return ErrInternal(err).WithMessage("failed to read user schema auth methods")
	}
	// A schema whose users cannot start a sign-in has no requirement to meet.
	if !authMethods.IsEnabled("password") && !authMethods.IsEnabled("passkey") && !authMethods.IsEnabled("sso") {
		return nil
	}
	if !authMethods.IsEnabled("passkey") {
		return ErrReleaseInvalid("enable passkey in x-auth-methods, because only a passkey meets mfa_enforced: true so far", nil).
			WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindSchema, objectType))
	}
	for _, flow := range flows {
		if err := validateReleaseMFAFlow(flow); err != nil {
			return err
		}
	}
	return nil
}

// validateReleaseMFAFlow requires each purpose in mfaFlowNeeds that the flow
// serves to reach a step with the purpose's passkey action. One path is
// enough. A flow without an entry step for the purpose still serves it when
// a step routes an outcome that changes to the purpose.
//
// TODO(#3757): the refusal holds while the flow definition has to provide the
// passkey step. Narrow or remove it if the engine provides the step.
func validateReleaseMFAFlow(flow *FlowDefinition) error {
	for i, need := range mfaFlowNeeds {
		var entries []string
		other := mfaFlowNeeds[1-i]
		if entry, ok := flow.Purposes[need.purpose]; ok {
			entries = []string{entry}
		} else if otherEntry, ok := flow.Purposes[other.purpose]; ok {
			// Only a step under the other purpose changes to this one, and
			// a purpose on the transition wins over the change.
			under := flowStepsWithinPurpose(flow, []string{otherEntry}, other.skipped)
			for _, step := range flow.Steps {
				if _, ok := under[step.Name]; !ok {
					continue
				}
				for _, outcome := range need.entered {
					if t, ok := step.Transitions[outcome]; ok && t.IsCurrentFlow() && t.Purpose == nil {
						entries = append(entries, flow.TransitionTarget(t))
					}
				}
			}
		}
		if len(entries) == 0 {
			continue
		}
		reachable := flowStepsWithinPurpose(flow, entries, need.skipped)
		// The error lists the steps that count, because the walk skips
		// transitions that a flow author sees as part of the purpose.
		var counted []string
		found := false
		for _, step := range flow.Steps {
			if _, ok := reachable[step.Name]; !ok || step.Complete != nil {
				continue
			}
			counted = append(counted, step.Name)
			found = found || slices.ContainsFunc(step.Actions, func(a FlowStepAction) bool { return a.Kind == need.kind })
		}
		// A purpose that reaches only end steps lets nobody in.
		if !found && len(counted) > 0 {
			return ErrReleaseInvalid(fmt.Sprintf("add an action of kind %s to a step the %s purpose reaches (%s), because mfa_enforced: true needs it, or remove the flow definition if your application draws its own login",
				need.kind, need.purpose, strings.Join(counted, ", ")), nil).
				WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindFlowDefinition, flow.Name))
		}
	}
	return nil
}

// flowStepsWithinPurpose returns the steps that entries reach without the
// skipped outcomes and without leaving the purpose or the flow.
func flowStepsWithinPurpose(flow *FlowDefinition, entries []string, skipped []string) map[string]struct{} {
	adj := make(map[string][]string, len(flow.Steps))
	for _, step := range flow.Steps {
		for key, t := range step.Transitions {
			// A transition with a purpose goes to that purpose's entry step:
			// out of this purpose, or back to its start.
			if !t.IsCurrentFlow() || t.Purpose != nil || slices.Contains(skipped, key) {
				continue
			}
			adj[step.Name] = append(adj[step.Name], flow.TransitionTarget(t))
		}
	}
	reachable := make(map[string]struct{})
	for _, entry := range entries {
		bfsReachable(entry, adj, reachable)
	}
	return reachable
}
