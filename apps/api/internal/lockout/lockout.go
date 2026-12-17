// Package lockout finds the users a configuration leaves unable to sign in.
//
// The rules live in lockout.rego and are compiled once. The caller builds an
// [Input] from a release and from the users the project holds, and [Check]
// answers what is wrong.
package lockout

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/open-policy-agent/opa/v1/rego"
)

//go:embed lockout.rego
var module string

// Input is everything the rules read.
type Input struct {
	// MFAEnabled is mfa_enabled from the authentication policy.
	MFAEnabled bool `json:"mfa_enabled"`
	// Flows are the login paths, one per flow definition.
	Flows []Flow `json:"flows"`
	// Schemas are keyed by object type.
	Schemas map[string]Schema `json:"schemas"`
	// IDPClaims are the claims each provider was seen to send, by slug.
	IDPClaims map[string][]string `json:"idp_claims"`
	// UserKinds are the project's active users, grouped.
	UserKinds []UserKind `json:"user_kinds"`
}

// Flow is one flow definition's login path.
type Flow struct {
	Name   string          `json:"name"`
	Schema string          `json:"schema"`
	Entry  string          `json:"entry"`
	Steps  map[string]Step `json:"steps"`
}

// Step is one step: a finishing step, or one with moves.
type Step struct {
	Complete bool   `json:"complete,omitempty"`
	Moves    []Move `json:"moves,omitempty"`
}

// Move is one way out of a step.
type Move struct {
	Kind string `json:"kind"`
	// Needs is the credential the move takes: nothing, password, passkey or
	// sso:<connection slug>.
	Needs string `json:"needs"`
	// NeedsFields are the attributes the move looks the user up by.
	NeedsFields []string `json:"needs_fields,omitempty"`
	To          string   `json:"to"`
}

// Schema is what the rules need of a user schema.
type Schema struct {
	// Methods are the enabled ways in: password, passkey, sso.
	Methods []string `json:"methods"`
	// Required are the attributes a new user must have.
	Required []string `json:"required,omitempty"`
	// Asked are the attributes some step asks for.
	Asked []string `json:"asked,omitempty"`
}

// UserKind is a group of users who look the same to the login.
type UserKind struct {
	Schema string `json:"schema"`
	// Has are the credentials the users hold: password, passkey, and one
	// sso:<connection slug> for each connection they are linked to.
	Has     []string `json:"has"`
	Missing []string `json:"missing,omitempty"`
	Count   int64    `json:"count"`
}

// Finding is one problem the rules found.
type Finding struct {
	// Schema is the object type it concerns.
	Schema string `json:"schema"`
	// Has and Missing describe the locked-out users; Users counts them.
	Has     []string `json:"has,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Users   int64    `json:"users,omitempty"`
	// StuckAt are the steps those users can still reach.
	StuckAt []string `json:"stuck_at,omitempty"`
	// Conditional is set when the users sign in only if a condition holds the
	// release cannot check: "passkey_user_verification" means their passkey
	// must verify the user, which no stored fact records.
	Conditional string `json:"conditional,omitempty"`
	// Provider and NeverSent describe a sign-up that cannot finish.
	Provider  string `json:"provider,omitempty"`
	NeverSent string `json:"never_sent,omitempty"`
}

// String is the finding as one sentence.
func (f Finding) String() string {
	if f.Provider != "" {
		return fmt.Sprintf("signing up to %q with %q cannot finish: it never sends %q and no step asks for it", f.Schema, f.Provider, f.NeverSent)
	}
	if len(f.StuckAt) == 0 {
		return fmt.Sprintf("%d users of %q holding %v can no longer sign in: no login flow in this release serves their schema", f.Users, f.Schema, f.Has)
	}
	if f.Conditional == ConditionalPasskeyUserVerification {
		return fmt.Sprintf("%d users of %q holding %v can sign in only if their passkey verifies the user, which is not recorded; they reach only %v", f.Users, f.Schema, f.Has, f.StuckAt)
	}
	return fmt.Sprintf("%d users of %q holding %v (missing %v) can no longer sign in; they reach only %v", f.Users, f.Schema, f.Has, f.Missing, f.StuckAt)
}

var prepared = sync.OnceValues(func() (rego.PreparedEvalQuery, error) {
	return rego.New(
		rego.Query("data.zitadel.lockout.deny"),
		rego.Module("lockout.rego", module),
	).PrepareForEval(context.Background())
})

// credentials are the only values Needs and Has may hold besides "nothing",
// and sso:<connection slug>.
var credentials = map[string]bool{"password": true, "passkey": true}

// isCredential reports whether value is a credential a move can need or a
// user can hold: password, passkey, or sso:<connection slug> with a slug.
func isCredential(value string) bool {
	if slug, ok := strings.CutPrefix(value, ssoPrefix); ok {
		return slug != ""
	}
	return credentials[value]
}

// validate refuses an input the rules would misread. In Rego a missing or
// misspelled value does not fail a rule, it only stops it from firing, so a
// broken input would pass silently. Every reference is checked here instead.
func validate(input Input) error {
	for _, flow := range input.Flows {
		if flow.Schema == "" {
			return fmt.Errorf("lockout: flow %q names no schema", flow.Name)
		}
		if _, ok := flow.Steps[flow.Entry]; !ok {
			return fmt.Errorf("lockout: flow %q starts at %q, which it does not have", flow.Name, flow.Entry)
		}
		finishes := false
		for name, step := range flow.Steps {
			finishes = finishes || step.Complete
			for _, move := range step.Moves {
				if _, ok := flow.Steps[move.To]; !ok {
					return fmt.Errorf("lockout: flow %q step %q moves to %q, which it does not have", flow.Name, name, move.To)
				}
				if move.Needs != "nothing" && !isCredential(move.Needs) {
					return fmt.Errorf("lockout: flow %q step %q has a move that needs %q", flow.Name, name, move.Needs)
				}
				if move.Kind == "" {
					return fmt.Errorf("lockout: flow %q step %q has a move with no kind", flow.Name, name)
				}
			}
		}
		if !finishes {
			return fmt.Errorf("lockout: flow %q has no finishing step", flow.Name)
		}
	}
	for objectType, schema := range input.Schemas {
		for _, method := range schema.Methods {
			if !credentials[method] && method != CredentialSSO {
				return fmt.Errorf("lockout: schema %q enables %q", objectType, method)
			}
		}
	}
	for _, kind := range input.UserKinds {
		if kind.Schema == "" || kind.Count <= 0 {
			return fmt.Errorf("lockout: a user kind has no schema or no users: %+v", kind)
		}
		for _, held := range kind.Has {
			if !isCredential(held) {
				return fmt.Errorf("lockout: users of %q hold %q", kind.Schema, held)
			}
		}
	}
	return nil
}

// Check runs the rules over input and returns every finding. It fails,
// rather than finding nothing, when the input is not complete.
func Check(ctx context.Context, input Input) ([]Finding, error) {
	if err := validate(input); err != nil {
		return nil, err
	}
	query, err := prepared()
	if err != nil {
		return nil, fmt.Errorf("lockout: compile rules: %w", err)
	}
	// Round-trip through JSON so the rules see exactly the tagged shape.
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("lockout: encode input: %w", err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("lockout: decode input: %w", err)
	}
	results, err := query.Eval(ctx, rego.EvalInput(doc))
	if err != nil {
		return nil, fmt.Errorf("lockout: evaluate: %w", err)
	}
	if len(results) == 0 || len(results[0].Expressions) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(results[0].Expressions[0].Value)
	if err != nil {
		return nil, fmt.Errorf("lockout: encode findings: %w", err)
	}
	var findings []Finding
	if err := json.Unmarshal(encoded, &findings); err != nil {
		return nil, fmt.Errorf("lockout: decode findings: %w", err)
	}
	// Rego answers an empty set where Go means none.
	for i := range findings {
		if len(findings[i].Missing) == 0 {
			findings[i].Missing = nil
		}
		if len(findings[i].StuckAt) == 0 {
			findings[i].StuckAt = nil
		}
	}
	return findings, nil
}
