// Package policy holds the policy of each tool, prompt and resource of an MCP
// server made with the official Go SDK. A policy is written into the _meta of
// the entry, and the endpoint reads it.
package policy

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/internal/fail"
)

// AccessKey is the _meta key of an access policy.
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

// ZitadelPolicy is the policy of one entry. All fields are optional.
type ZitadelPolicy struct {
	// Public entries need no token. No other field can be set with it.
	Public bool
	// VisibleToEveryone decides who sees the entry in a list: true shows it to
	// every caller who can list, false only to callers that the policy of kind,
	// role and team allows. Nil takes the setting of the endpoint, which is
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
	// Callers narrows the callers of the endpoint.
	Callers []dialect.ZitadelPrincipalKind
	// Coaz asks the policy decision point about each question of the entry.
	Coaz []ZitadelCoazEvaluation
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

// Create returns the _meta of an entry. Only the fields that are set are
// written.
func Create(p ZitadelPolicy) mcp.Meta {
	meta := mcp.Meta{}
	w := wireAccess{Public: p.Public, Visible: p.VisibleToEveryone, Scopes: p.Scopes, Roles: p.Roles, Proof: p.Proof.name}
	if p.Team != (ZitadelTeamRule{}) {
		w.Team = &p.Team
	}
	if p.Login.MFA || p.Login.MaxAgeSeconds != 0 || len(p.Login.Acr) > 0 {
		w.Login = &p.Login
	}
	for _, kind := range p.Callers {
		w.Callers = append(w.Callers, string(kind))
	}
	if !reflect.ValueOf(w).IsZero() {
		meta[AccessKey] = w
	}
	if evaluations := coazOf(p.Coaz); evaluations != nil {
		meta[CoazKey] = evaluations
	}
	return meta
}

// Roles returns the _meta of an entry that needs one of the roles in the active
// team.
func Roles(names ...string) mcp.Meta { return Create(ZitadelPolicy{Roles: names}) }

// Scopes returns the _meta of an entry that needs all the scopes.
func Scopes(names ...string) mcp.Meta { return Create(ZitadelPolicy{Scopes: names}) }

// Arg is the expression of a tool or prompt argument, for a COAZ resource ID.
func Arg(name string) string { return "$params.arguments." + name }

var (
	accessFields = []string{"public", "visibleToEveryone", "scopes", "roles", "team", "login", "callers", "proof"}
	teamFields   = []string{"required", "argument"}
	loginFields  = []string{"mfa", "maxAgeSeconds", "acr"}
)

// exactKeys reports a policy without a null and with the keys of the wire form
// only, in their letter case. The decoder of Go would accept both.
func exactKeys(raw []byte) bool {
	var top map[string]any
	if json.Unmarshal(raw, &top) != nil {
		return false
	}
	known := func(object any, fields []string) bool {
		entries, ok := object.(map[string]any)
		for key, value := range entries {
			if !slices.Contains(fields, key) || value == nil {
				return false
			}
			if list, is := value.([]any); is && slices.Contains(list, nil) {
				return false
			}
		}
		return ok
	}
	for key, fields := range map[string][]string{"team": teamFields, "login": loginFields} {
		if value, set := top[key]; set && !known(value, fields) {
			return false
		}
	}
	return known(top, accessFields)
}

// parseRule reads a policy strictly: a mistake must never open an entry. It
// returns false without a policy.
func parseRule(meta map[string]any) (ZitadelPolicy, bool, error) {
	value, ok := meta[AccessKey]
	if !ok {
		return ZitadelPolicy{}, false, nil
	}
	malformed := fail.ConfigInvalid(AccessKey)
	raw, err := json.Marshal(value)
	if err != nil {
		return ZitadelPolicy{}, true, malformed
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil || keys == nil {
		return ZitadelPolicy{}, true, malformed
	}
	if !exactKeys(raw) {
		return ZitadelPolicy{}, true, malformed
	}
	var w wireAccess
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&w) != nil {
		return ZitadelPolicy{}, true, malformed
	}
	a := ZitadelPolicy{Public: w.Public, VisibleToEveryone: w.Visible, Scopes: w.Scopes, Roles: w.Roles}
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
	if _, set := keys["team"]; set {
		var team map[string]any
		_ = json.Unmarshal(keys["team"], &team)
		if _, named := team["argument"]; named && a.Team.Argument == "" {
			return a, true, malformed
		}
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
