// Package mcpauth protects an MCP server made with the official Go SDK: it
// publishes where to log in, checks every token and applies the access rule of
// each tool, prompt and resource.
package mcpauth

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/internal/fail"
)

// AccessKey is the _meta key of an access rule.
const AccessKey = "com.zitadel/access"

// ZitadelTeamRule asks for an active team.
type ZitadelTeamRule struct {
	Required bool `json:"required,omitempty"`
	// Argument is the tool or prompt argument that must name the active team.
	Argument string `json:"argument,omitempty"`
}

// ZitadelLoginRule asks for a strong or recent login.
type ZitadelLoginRule struct {
	MFA           bool     `json:"mfa,omitempty"`
	MaxAgeSeconds int      `json:"maxAgeSeconds,omitempty"`
	Acr           []string `json:"acr,omitempty"`
}

// ZitadelProof is the proof that an entry needs.
type ZitadelProof struct{ name string }

// ProofDPoP accepts only DPoP-bound tokens with a valid proof (RFC 9449).
func ProofDPoP() ZitadelProof { return ZitadelProof{"dpop"} }

// ZitadelAccess is the rule of one entry. All fields are optional.
type ZitadelAccess struct {
	// Public entries need no token. No other field can be set with it.
	Public bool
	// VisibleToEveryone decides who sees the entry in a list: true shows it to
	// every caller who can list, false only to callers that the rule of kind,
	// role and team allows. Nil takes the setting of the gate, which is
	// WithVisibleToEveryone. It never allows a call.
	VisibleToEveryone *bool
	// Scopes are all needed.
	Scopes []string
	// Roles needs one of them in the active team.
	Roles []string
	Team  ZitadelTeamRule
	Login ZitadelLoginRule
	// Proof is the proof of possession that the entry needs.
	Proof ZitadelProof
	// Callers narrows the callers of the gate.
	Callers []dialect.ZitadelPrincipalKind
}

type wireAccess struct {
	Public  bool              `json:"public,omitempty"`
	Visible *bool             `json:"visibleToEveryone,omitempty"`
	Scopes  []string          `json:"scopes,omitempty"`
	Roles   []string          `json:"roles,omitempty"`
	Team    *ZitadelTeamRule  `json:"team,omitempty"`
	Login   *ZitadelLoginRule `json:"login,omitempty"`
	Callers []string          `json:"callers,omitempty"`
	Proof   string            `json:"proof,omitempty"`
}

// Rule returns the _meta of an entry.
func Rule(a ZitadelAccess) mcp.Meta {
	w := wireAccess{Public: a.Public, Visible: a.VisibleToEveryone, Scopes: a.Scopes, Roles: a.Roles, Proof: a.Proof.name}
	if a.Team != (ZitadelTeamRule{}) {
		w.Team = &a.Team
	}
	if a.Login.MFA || a.Login.MaxAgeSeconds != 0 || len(a.Login.Acr) > 0 {
		w.Login = &a.Login
	}
	for _, kind := range a.Callers {
		w.Callers = append(w.Callers, string(kind))
	}
	return mcp.Meta{AccessKey: w}
}

// parseRule reads a rule strictly: a mistake must never open an entry. It
// returns false without a rule.
func parseRule(meta map[string]any) (ZitadelAccess, bool, error) {
	value, ok := meta[AccessKey]
	if !ok {
		return ZitadelAccess{}, false, nil
	}
	malformed := fail.ConfigInvalid(AccessKey)
	raw, err := json.Marshal(value)
	if err != nil {
		return ZitadelAccess{}, true, malformed
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil || keys == nil {
		return ZitadelAccess{}, true, malformed
	}
	var w wireAccess
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&w) != nil {
		return ZitadelAccess{}, true, malformed
	}
	a := ZitadelAccess{Public: w.Public, VisibleToEveryone: w.Visible, Scopes: w.Scopes, Roles: w.Roles}
	if w.Team != nil {
		a.Team = *w.Team
	}
	if w.Login != nil {
		a.Login = *w.Login
		var login map[string]any
		_ = json.Unmarshal(keys["login"], &login)
		if _, set := login["maxAgeSeconds"]; set && a.Login.MaxAgeSeconds <= 0 {
			return a, true, malformed
		}
	}
	if _, set := keys["visibleToEveryone"]; set && w.Visible == nil {
		return a, true, malformed
	}
	if _, set := keys["proof"]; set {
		if w.Proof != ProofDPoP().name {
			return a, true, malformed
		}
		a.Proof = ProofDPoP()
	}
	if a.Public && len(keys) > 1 {
		return a, true, malformed
	}
	if slices.Contains(a.Scopes, "") || slices.Contains(a.Roles, "") || slices.Contains(a.Login.Acr, "") {
		return a, true, malformed
	}
	if _, set := keys["callers"]; set && len(w.Callers) == 0 {
		return a, true, malformed
	}
	for _, name := range w.Callers {
		switch kind := dialect.ZitadelPrincipalKind(name); kind {
		case dialect.UserKind(), dialect.ServiceKind():
			a.Callers = append(a.Callers, kind)
		default:
			return a, true, malformed
		}
	}
	return a, true, nil
}
