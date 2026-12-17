package lockout

import (
	"fmt"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// Credentials a move can need, and a schema can enable.
const (
	CredentialPassword = "password"
	CredentialPasskey  = "passkey"
	// CredentialSSO is the schema method that enables signing in through
	// connections. A user holds, and a move needs, one SSOCredential of a
	// connection.
	CredentialSSO = "sso"
	needsNothing  = "nothing"
	ssoPrefix     = CredentialSSO + ":"

	// ConditionalPasskeyUserVerification marks a finding whose users sign in
	// only if their passkey verifies the user.
	ConditionalPasskeyUserVerification = "passkey_user_verification"
)

// SSOCredential is the credential of signing in through the connection with
// slug, which a step names in its sso_providers.
func SSOCredential(slug string) string { return ssoPrefix + slug }

// FromRelease reads what the rules need of a release's content: its login
// flows, its schemas and whether its authentication policy asks for MFA.
// UserKinds and IDPClaims are left for the caller.
func FromRelease(content domain.ReleaseContent) (Input, error) {
	input := Input{
		Flows:     []Flow{},
		Schemas:   map[string]Schema{},
		IDPClaims: map[string][]string{},
	}
	identifiers := map[string]string{}
	for _, schema := range content.Schemas {
		if schema.ObjectType == nil {
			continue
		}
		document, err := schema.Document()
		if err != nil {
			return Input{}, fmt.Errorf("lockout: read schema %q: %w", *schema.ObjectType, err)
		}
		reader := domain.NewSchemaReader(document)
		methods, err := reader.AuthMethods()
		if err != nil {
			return Input{}, fmt.Errorf("lockout: read auth methods of %q: %w", *schema.ObjectType, err)
		}
		entry := Schema{Methods: []string{}}
		for _, method := range []string{CredentialPassword, CredentialPasskey, CredentialSSO} {
			if methods.IsEnabled(method) {
				entry.Methods = append(entry.Methods, method)
			}
		}
		for name := range reader.RequiredSet() {
			entry.Required = append(entry.Required, name)
		}
		slices.Sort(entry.Required)
		input.Schemas[*schema.ObjectType] = entry
		identifiers[*schema.ObjectType] = reader.String(domain.SchemaAnnotationIdentifier)
	}
	for _, flow := range content.FlowDefinitions {
		entry, ok := flow.InitialStepFor(domain.FlowDefinitionPurposeLogin)
		if !ok {
			continue
		}
		input.Flows = append(input.Flows, translateFlow(flow, entry, identifiers[flow.UserSchema]))
		schema, ok := input.Schemas[flow.UserSchema]
		if !ok {
			continue
		}
		for _, step := range flow.Steps {
			for _, field := range step.Fields {
				if field.IsUserProperty() && !slices.Contains(schema.Asked, field.String()) {
					schema.Asked = append(schema.Asked, field.String())
				}
			}
		}
		slices.Sort(schema.Asked)
		input.Schemas[flow.UserSchema] = schema
	}
	for _, policy := range content.Policies {
		if policy.Name != domain.PolicyAuthentication {
			continue
		}
		enabled, err := domain.PolicyMFAEnabled(policy)
		if err != nil {
			return Input{}, fmt.Errorf("lockout: read authentication policy: %w", err)
		}
		input.MFAEnabled = enabled
	}
	return input, nil
}

// translateFlow is one flow definition as steps and moves. Outcomes the engine
// raises for people who are not signing in as themselves (user_not_found,
// user_already_exists, sso_user_not_found) are not moves: an existing user
// never takes them.
func translateFlow(flow *domain.FlowDefinition, entry, identifier string) Flow {
	out := Flow{Name: flow.Name, Schema: flow.UserSchema, Entry: entry, Steps: map[string]Step{}}
	for _, step := range flow.Steps {
		translated := Step{Complete: step.Complete != nil}
		hasPassword := slices.Contains(step.Fields, domain.Field(domain.AuthMethodPrefix+domain.AuthMethodPassword))
		var lookup []string
		if identifier != "" && slices.Contains(step.Fields, domain.Field(identifier)) {
			lookup = []string{identifier}
		}
		for _, action := range step.Actions {
			transition, ok := step.Transitions[action.Name]
			if !ok || !transition.IsCurrentFlow() {
				continue
			}
			// A move into another purpose (register, recovery) makes a new
			// account or resets one: it is not this user signing in.
			if transition.Purpose != nil && *transition.Purpose != domain.FlowDefinitionPurposeLogin {
				continue
			}
			to := flow.TransitionTarget(transition)
			if to == "" {
				continue
			}
			move := Move{Kind: action.Kind.String(), Needs: needsNothing, To: to}
			switch action.Kind {
			case domain.FlowActionKindPasskey:
				move.Needs = CredentialPasskey
			case domain.FlowActionKindSubmit:
				if hasPassword {
					move.Needs = CredentialPassword
				}
				move.NeedsFields = lookup
			}
			translated.Moves = append(translated.Moves, move)
		}
		// A step offers only the connections it names, and a user holds a link
		// to a connection, so there is one move per connection.
		if to, ok := ssoTarget(flow, step); ok {
			for _, slug := range step.SSOProviders {
				translated.Moves = append(translated.Moves, Move{Kind: domain.FlowActionSSO, Needs: SSOCredential(slug), To: to})
			}
		}
		out.Steps[step.Name] = translated
	}
	return out
}

// ssoTarget is where a step that offers providers goes once one signs the
// user in.
func ssoTarget(flow *domain.FlowDefinition, step domain.FlowDefinitionStep) (string, bool) {
	if len(step.SSOProviders) == 0 {
		return "", false
	}
	transition, ok := step.Transitions[domain.FlowImplicitOutcomeSSOAuthenticated]
	if !ok || !transition.IsCurrentFlow() {
		return "", false
	}
	to := flow.TransitionTarget(transition)
	return to, to != ""
}
