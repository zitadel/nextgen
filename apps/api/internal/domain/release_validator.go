package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ianlancetaylor/jsonschema"
)

// mfaFlowNeeds is the passkey action each purpose needs under mfa_enabled,
// and the outcomes the walk does not follow under the purpose. Some change
// the purpose (applyOutcomeFlip in the flow engine). Under login, only an SSO
// collision or a passkey registration raises user_already_exists, so a typed
// sign-in never takes it. The engine never raises user_not_found under
// register (dispatchChallenges).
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

// ValidateRelease checks the rules that hold between a release's revisions
// and refuses the release on the first one it breaks.
func ValidateRelease(content ReleaseContent) error {
	findings, err := ReleaseFindings(content)
	if err != nil {
		return err
	}
	if len(findings) > 0 {
		return findings[0].Err
	}
	return nil
}

// ReleaseFinding is one rule a release's revisions break, on the resource the
// rule is about.
type ReleaseFinding struct {
	Kind   ReleasePointerKind
	Handle string
	Err    Error
}

// releaseFindings collects what the release rules find. A rule's own fault
// stops the walk.
type releaseFindings struct {
	found []ReleaseFinding
}

func (f *releaseFindings) add(kind ReleasePointerKind, handle string, err error) error {
	reason, ok := errors.AsType[Error](err)
	if !ok || IsServerFault(err) {
		return err
	}
	f.found = append(f.found, ReleaseFinding{Kind: kind, Handle: handle, Err: reason})
	return nil
}

// ReleaseFindings checks the rules ValidateRelease checks and reports every
// rule each resource breaks, in the order ValidateRelease finds them. err is
// a fault of the check itself, not a finding. Rules are called directly: the
// spec's error sets are inferred from static calls only.
func ReleaseFindings(content ReleaseContent) (_ []ReleaseFinding, err error) {
	pointers, err := content.pointers()
	if err != nil {
		return nil, err
	}
	documents := make(map[string]*jsonschema.Schema, len(content.Schemas))
	for _, schema := range content.Schemas {
		document, err := schema.Document()
		if err != nil {
			return nil, ErrInternal(err).WithMessage("failed to unmarshal user schema")
		}
		documents[*schema.ObjectType] = document
	}
	findings := &releaseFindings{}
	if err := validateReleaseReferencesClosed(content, pointers, documents, findings); err != nil {
		return nil, err
	}
	if err := validateReleaseFlowDefinitions(content, documents, findings); err != nil {
		return nil, err
	}
	if err := validateReleaseMFA(content, documents, findings); err != nil {
		return nil, err
	}
	return findings.found, nil
}

// validateReleaseReferencesClosed requires every handle a revision names to
// be in the release.
//
// Flow-to-flow transitions are not checked: cross-flow navigation is not
// implemented end to end yet.
func validateReleaseReferencesClosed(content ReleaseContent, pointers []ReleasePointer, documents map[string]*jsonschema.Schema, findings *releaseFindings) error {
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
			if err := findings.add(ReleasePointerKindFlowDefinition, flow.Name,
				errReleaseUnresolved(ReleasePointerKindFlowDefinition, flow.Name, "user_schema", flow.UserSchema)); err != nil {
				return err
			}
		}
		for _, step := range flow.Steps {
			for _, slug := range step.SSOProviders {
				var err error
				if !included[key{ReleasePointerKindIDP, slug}] {
					err = findings.add(ReleasePointerKindFlowDefinition, flow.Name,
						errReleaseUnresolved(ReleasePointerKindFlowDefinition, flow.Name, "step "+step.Name+" sso_providers", slug))
				} else if notSignIn[slug] {
					err = findings.add(ReleasePointerKindFlowDefinition, flow.Name,
						errReleaseNotSignIn(ReleasePointerKindFlowDefinition, flow.Name, "step "+step.Name+" sso_providers", slug))
				}
				if err != nil {
					return err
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
				err = findings.add(ReleasePointerKindSchema, objectType,
					errReleaseUnresolved(ReleasePointerKindSchema, objectType, "x-auth-methods.sso.providers", slug))
			} else if notSignIn[slug] {
				err = findings.add(ReleasePointerKindSchema, objectType,
					errReleaseNotSignIn(ReleasePointerKindSchema, objectType, "x-auth-methods.sso.providers", slug))
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func errReleaseUnresolved(kind ReleasePointerKind, handle, field, ref string) Error {
	return ErrReleaseUnresolvedReference().WithMessage(fmt.Sprintf("%s %s: %s %s not found", kind, handle, field, ref))
}

// errReleaseNotSignIn refuses a sign-in provider that has no sign-in
// protocol: it only trusts an issuer for Cross App Access.
func errReleaseNotSignIn(kind ReleasePointerKind, handle, field, ref string) Error {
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
// the schema revision in the release instead of the newest one. A flow whose
// schema is not in the release is left to validateReleaseReferencesClosed.
func validateReleaseFlowDefinitions(content ReleaseContent, documents map[string]*jsonschema.Schema, findings *releaseFindings) error {
	for _, flow := range content.FlowDefinitions {
		document, ok := documents[flow.UserSchema]
		if !ok {
			continue
		}
		if _, err := ValidateFlowDefinition(document, *flow); err != nil {
			reason, ok := errors.AsType[Error](err)
			if !ok {
				return ErrInternal(err).WithMessage("failed to validate flow definition")
			}
			details := reason.Details
			if details == nil {
				details = reason.Message
			}
			if err := findings.add(ReleasePointerKindFlowDefinition, flow.Name,
				ErrReleaseInvalid(details, err).WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindFlowDefinition, flow.Name))); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateReleaseMFA refuses a release whose users could never meet
// mfa_enabled in its authentication policy (ADR 097 §2). The
// factor_enrollment policy must set first_enrollment, and every schema whose
// users sign in must pass validateReleaseMFASchema.
func validateReleaseMFA(content ReleaseContent, documents map[string]*jsonschema.Schema, findings *releaseFindings) error {
	mfaEnabled, firstEnrollment, err := releaseMFASettings(content.Policies)
	if err != nil || !mfaEnabled {
		return err
	}
	if firstEnrollment == "" {
		if err := findings.add(ReleasePointerKindPolicy, PolicyFactorEnrollment,
			ErrReleaseInvalid("set first_enrollment in the factor_enrollment policy, or add that policy if the release has none, because mfa_enabled: true needs it", nil).
				WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindPolicy, PolicyFactorEnrollment))); err != nil {
			return err
		}
	}
	for _, schema := range content.Schemas {
		objectType := *schema.ObjectType
		var flows []*FlowDefinition
		for _, flow := range content.FlowDefinitions {
			if flow.UserSchema == objectType {
				flows = append(flows, flow)
			}
		}
		if err := validateReleaseMFASchema(objectType, documents[objectType], flows, findings); err != nil {
			return err
		}
	}
	return nil
}

// PolicyMFAEnabled reads mfa_enabled from an authentication policy revision.
func PolicyMFAEnabled(authentication *Policy) (bool, error) {
	mfaEnabled, _, err := releaseMFASettings([]*Policy{authentication})
	return mfaEnabled, err
}

// releaseMFASettings reads mfa_enabled from the authentication policy and
// first_enrollment from the factor_enrollment policy. A release without the
// policy leaves the setting at its zero value.
func releaseMFASettings(policies []*Policy) (mfaEnabled bool, firstEnrollment string, err error) {
	var authentication struct {
		MFAEnabled bool `json:"mfa_enabled"`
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
	return authentication.MFAEnabled, enrollment.FirstEnrollment, nil
}

// validateReleaseMFASchema requires a schema whose users sign in to enable
// passkey, the only method that meets mfa_enabled so far, and each of its
// flow definitions to offer one.
func validateReleaseMFASchema(objectType string, document *jsonschema.Schema, flows []*FlowDefinition, findings *releaseFindings) error {
	authMethods, err := NewSchemaReader(document).AuthMethods()
	if err != nil {
		return ErrInternal(err).WithMessage("failed to read user schema auth methods")
	}
	// A schema whose users cannot start a sign-in has no requirement to meet.
	if !authMethods.IsEnabled("password") && !authMethods.IsEnabled("passkey") && !authMethods.IsEnabled("sso") {
		return nil
	}
	if !authMethods.IsEnabled("passkey") {
		return findings.add(ReleasePointerKindSchema, objectType,
			ErrReleaseInvalid("enable passkey in x-auth-methods, because only a passkey meets mfa_enabled: true so far", nil).
				WithMessage(fmt.Sprintf("%s %s: invalid", ReleasePointerKindSchema, objectType)))
	}
	for _, flow := range flows {
		if err := validateReleaseMFAFlow(flow); err != nil {
			if err := findings.add(ReleasePointerKindFlowDefinition, flow.Name, err); err != nil {
				return err
			}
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
			return ErrReleaseInvalid(fmt.Sprintf("add an action of kind %s to a step the %s purpose reaches (%s), because mfa_enabled: true needs it",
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
