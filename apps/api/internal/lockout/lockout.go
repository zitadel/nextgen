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
	// Needs is the credential the move takes: nothing, password, passkey or sso.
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
	Schema  string   `json:"schema"`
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
	// Provider and NeverSent describe a sign-up that cannot finish.
	Provider  string `json:"provider,omitempty"`
	NeverSent string `json:"never_sent,omitempty"`
}

// String is the finding as one sentence.
func (f Finding) String() string {
	if f.Provider != "" {
		return fmt.Sprintf("signing up to %q with %q cannot finish: it never sends %q and no step asks for it", f.Schema, f.Provider, f.NeverSent)
	}
	return fmt.Sprintf("%d users of %q holding %v (missing %v) can no longer sign in; they reach only %v", f.Users, f.Schema, f.Has, f.Missing, f.StuckAt)
}

var prepared = sync.OnceValues(func() (rego.PreparedEvalQuery, error) {
	return rego.New(
		rego.Query("data.zitadel.lockout.deny"),
		rego.Module("lockout.rego", module),
	).PrepareForEval(context.Background())
})

// Check runs the rules over input and returns every finding.
func Check(ctx context.Context, input Input) ([]Finding, error) {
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
