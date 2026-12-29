package policy

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.zitadel.com/auth/dialect"
)

func TestParseRule(t *testing.T) {
	t.Parallel()
	a, ok, err := parseRule(Create(ZitadelPolicy{Roles: []string{"admin"}, Callers: []dialect.ZitadelPrincipalKind{dialect.ServiceKind()}}))
	if err != nil || !ok || a.Roles[0] != "admin" || a.Callers[0] != dialect.ServiceKind() {
		t.Fatal(a, ok, err)
	}
	if _, ok, err := parseRule(nil); ok || err != nil {
		t.Fatal("no rule")
	}
}

func TestRefusesTheMalformedRule(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]any{
		"unknown key":     map[string]any{"rols": []string{"a"}},
		"wrong type":      map[string]any{"public": "false"},
		"empty string":    map[string]any{"roles": []string{""}},
		"empty scope":     map[string]any{"scopes": []string{""}},
		"zero age":        map[string]any{"login": map[string]any{"maxAgeSeconds": 0}},
		"empty callers":   map[string]any{"callers": []string{}},
		"other caller":    map[string]any{"callers": []string{"robot"}},
		"public and more": map[string]any{"public": true, "roles": []string{"a"}},
		"not an object":   "public",
		"null":            nil,
		"null roles":      map[string]any{"roles": nil},
		"null scopes":     map[string]any{"scopes": nil},
		"null login":      map[string]any{"login": nil},
		"empty argument":  map[string]any{"team": map[string]any{"argument": ""}},
		"other case":      map[string]any{"Roles": []string{"a"}},
		"inner case":      map[string]any{"login": map[string]any{"MFA": true}},
		"visible text":    map[string]any{"visibleToEveryone": "yes"},
		"public and seen": map[string]any{"public": true, "visibleToEveryone": true},
		"other key":       map[string]any{"other": 1},
		"public scopes":   map[string]any{"public": true, "scopes": []string{"a"}},
		"team name":       map[string]any{"team": map[string]any{"name": "x"}},
	} {
		if _, _, err := parseRule(map[string]any{AccessKey: value}); err == nil {
			t.Error(name)
		}
	}
}

func TestWritesTheWireForm(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(Create(ZitadelPolicy{Roles: []string{"admin"}, Team: ZitadelTeamRule{Argument: "team_id"}}))
	if want := `{"com.zitadel/access":{"roles":["admin"],"team":{"argument":"team_id"}}}`; err != nil || string(raw) != want {
		t.Fatal(string(raw), err)
	}
}

func TestRuleWritesTheVisibility(t *testing.T) {
	t.Parallel()
	for _, everyone := range []bool{true, false} {
		raw, err := json.Marshal(Create(ZitadelPolicy{VisibleToEveryone: &everyone}))
		if want := fmt.Sprintf(`{"com.zitadel/access":{"visibleToEveryone":%t}}`, everyone); err != nil || string(raw) != want {
			t.Error(string(raw), err)
		}
	}
}

func TestWritesAndReadsIt(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(Create(ZitadelPolicy{Proof: ProofDPoP()}))
	if err != nil || string(raw) != `{"com.zitadel/access":{"proof":"dpop"}}` {
		t.Fatal(string(raw), err)
	}
	if a, ok, err := parseRule(Create(ZitadelPolicy{Proof: ProofDPoP()})); !ok || err != nil || a.Proof != ProofDPoP() {
		t.Fatal(a, ok, err)
	}
}

func TestRefusesTheProof(t *testing.T) {
	t.Parallel()
	for _, bad := range []any{"mtls", "", "DPoP", true, nil} {
		if _, _, err := parseRule(map[string]any{AccessKey: map[string]any{"proof": bad}}); err == nil {
			t.Error(bad)
		}
	}
}

func TestRefusesAPublicRuleWithAProof(t *testing.T) {
	t.Parallel()
	if _, _, err := parseRule(map[string]any{AccessKey: map[string]any{"public": true, "proof": "dpop"}}); err == nil {
		t.Error("public with a proof")
	}
}

// vectorCase is one of the shared vectors of the helpers and of Create.
type vectorCase struct {
	Name   string                     `json:"name"`
	Helper map[string]json.RawMessage `json:"helper"`
	Create json.RawMessage            `json:"create"`
	Meta   map[string]any             `json:"meta"`
}

// vectorPolicy is the create part of a case, in JSON.
type vectorPolicy struct {
	Public            bool     `json:"public"`
	VisibleToEveryone *bool    `json:"visibleToEveryone"`
	Scopes            []string `json:"scopes"`
	Roles             []string `json:"roles"`
	Callers           []string `json:"callers"`
	Coaz              []struct {
		Action   string `json:"action"`
		Resource struct {
			Type string          `json:"type"`
			ID   json.RawMessage `json:"id"`
		} `json:"resource"`
		Context map[string]any `json:"context"`
	} `json:"coaz"`
}

// vectorID is a literal ID, or {"arg": name} for Arg.
func vectorID(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var literal string
	if json.Unmarshal(raw, &literal) == nil {
		return literal
	}
	var arg struct {
		Arg string `json:"arg"`
	}
	if err := json.Unmarshal(raw, &arg); err != nil || arg.Arg == "" {
		t.Fatal("an ID is a string or an arg", string(raw))
	}
	return Arg(arg.Arg)
}

func (v vectorPolicy) policy(t *testing.T) ZitadelPolicy {
	t.Helper()
	p := ZitadelPolicy{Public: v.Public, VisibleToEveryone: v.VisibleToEveryone, Scopes: v.Scopes, Roles: v.Roles}
	for _, name := range v.Callers {
		p.Callers = append(p.Callers, dialect.ZitadelPrincipalKind(name))
	}
	for _, c := range v.Coaz {
		p.Coaz = append(p.Coaz, ZitadelCoazEvaluation{Action: c.Action, Resource: ZitadelCoazResource{Type: c.Resource.Type, ID: vectorID(t, c.Resource.ID)}, Context: c.Context})
	}
	return p
}

// helperCall calls the helper of a case, and returns its _meta with the fields
// that the same helper gives to Create.
func helperCall(t *testing.T, helper map[string]json.RawMessage) (mcp.Meta, ZitadelPolicy) {
	t.Helper()
	for key, raw := range helper {
		switch key {
		case "roles", "scopes":
			var names []string
			if err := json.Unmarshal(raw, &names); err != nil {
				t.Fatal(err)
			}
			if key == "roles" {
				return Roles(names...), ZitadelPolicy{Roles: names}
			}
			return Scopes(names...), ZitadelPolicy{Scopes: names}
		case "coaz":
			var parts []json.RawMessage
			if err := json.Unmarshal(raw, &parts); err != nil || len(parts) != 3 {
				t.Fatal("coaz is action, type and ID", string(raw))
			}
			var action, kind string
			if err := json.Unmarshal(parts[0], &action); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(parts[1], &kind); err != nil {
				t.Fatal(err)
			}
			id := vectorID(t, parts[2])
			return Coaz(action, kind, id), ZitadelPolicy{Coaz: []ZitadelCoazEvaluation{{Action: action, Resource: ZitadelCoazResource{Type: kind, ID: id}}}}
		default:
			t.Fatal("unknown helper", key)
		}
	}
	t.Fatal("a helper case has no helper")
	return nil, ZitadelPolicy{}
}

func TestPolicyVectors(t *testing.T) {
	t.Parallel()
	for _, c := range []vectorCase{
		{
			Name: "roles",
			Helper: map[string]json.RawMessage{
				"roles": json.RawMessage(`["admin"]`),
			},
			Meta: map[string]any{
				"com.zitadel/access": map[string]any{
					"roles": []any{
						"admin",
					},
				},
			},
		},
		{
			Name: "scopes",
			Helper: map[string]json.RawMessage{
				"scopes": json.RawMessage(`["todos:read","todos:write"]`),
			},
			Meta: map[string]any{
				"com.zitadel/access": map[string]any{
					"scopes": []any{
						"todos:read",
						"todos:write",
					},
				},
			},
		},
		{
			Name: "coaz with arg",
			Helper: map[string]json.RawMessage{
				"coaz": json.RawMessage(`["can_delete","list",{"arg":"listId"}]`),
			},
			Meta: map[string]any{
				"net.openid.authzen/coaz-mcp": map[string]any{
					"evaluation": map[string]any{
						"subject": map[string]any{
							"type": "identity",
							"id":   "$token.sub",
						},
						"action": map[string]any{
							"name": "can_delete",
						},
						"resource": map[string]any{
							"type": "list",
							"id":   "$params.arguments.listId",
						},
					},
				},
			},
		},
		{
			Name: "coaz with a literal ID",
			Helper: map[string]json.RawMessage{
				"coaz": json.RawMessage(`["can_read","list","groceries"]`),
			},
			Meta: map[string]any{
				"net.openid.authzen/coaz-mcp": map[string]any{
					"evaluation": map[string]any{
						"subject": map[string]any{
							"type": "identity",
							"id":   "$token.sub",
						},
						"action": map[string]any{
							"name": "can_read",
						},
						"resource": map[string]any{
							"type": "list",
							"id":   "groceries",
						},
					},
				},
			},
		},
		{
			Name:   "create with roles and coaz",
			Create: json.RawMessage(`{"roles":["admin"],"coaz":[{"action":"can_delete","resource":{"type":"list","id":{"arg":"listId"}}}]}`),
			Meta: map[string]any{
				"com.zitadel/access": map[string]any{
					"roles": []any{
						"admin",
					},
				},
				"net.openid.authzen/coaz-mcp": map[string]any{
					"evaluation": map[string]any{
						"subject": map[string]any{
							"type": "identity",
							"id":   "$token.sub",
						},
						"action": map[string]any{
							"name": "can_delete",
						},
						"resource": map[string]any{
							"type": "list",
							"id":   "$params.arguments.listId",
						},
					},
				},
			},
		},
		{
			Name:   "create with context",
			Create: json.RawMessage(`{"coaz":[{"action":"can_delete","resource":{"type":"list","id":{"arg":"listId"}},"context":{"reason":"cleanup"}}]}`),
			Meta: map[string]any{
				"net.openid.authzen/coaz-mcp": map[string]any{
					"evaluation": map[string]any{
						"subject": map[string]any{
							"type": "identity",
							"id":   "$token.sub",
						},
						"action": map[string]any{
							"name": "can_delete",
						},
						"resource": map[string]any{
							"type": "list",
							"id":   "$params.arguments.listId",
						},
						"context": map[string]any{
							"reason": "cleanup",
						},
					},
				},
			},
		},
		{
			Name:   "create public",
			Create: json.RawMessage(`{"public":true}`),
			Meta: map[string]any{
				"com.zitadel/access": map[string]any{
					"public": true,
				},
			},
		},
		{
			Name:   "create with callers and visibility",
			Create: json.RawMessage(`{"scopes":["a"],"callers":["user"],"visibleToEveryone":true}`),
			Meta: map[string]any{
				"com.zitadel/access": map[string]any{
					"scopes": []any{
						"a",
					},
					"callers": []any{
						"user",
					},
					"visibleToEveryone": true,
				},
			},
		},
		{
			Name:   "create with two questions",
			Create: json.RawMessage(`{"coaz":[{"action":"can_read","resource":{"type":"list","id":{"arg":"listId"}}},{"action":"can_delete","resource":{"type":"list","id":{"arg":"listId"}}}]}`),
			Meta: map[string]any{
				"net.openid.authzen/coaz-mcp": map[string]any{
					"subject": map[string]any{
						"type": "identity",
						"id":   "$token.sub",
					},
					"evaluations": []any{
						map[string]any{
							"action": map[string]any{
								"name": "can_read",
							},
							"resource": map[string]any{
								"type": "list",
								"id":   "$params.arguments.listId",
							},
						},
						map[string]any{
							"action": map[string]any{
								"name": "can_delete",
							},
							"resource": map[string]any{
								"type": "list",
								"id":   "$params.arguments.listId",
							},
						},
					},
				},
			},
		},
		{
			Name:   "create with nothing",
			Create: json.RawMessage(`{}`),
			Meta:   map[string]any{},
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			var got mcp.Meta
			var fields ZitadelPolicy
			if c.Helper != nil {
				got, fields = helperCall(t, c.Helper)
			} else {
				var v vectorPolicy
				if err := json.Unmarshal(c.Create, &v); err != nil {
					t.Fatal(err)
				}
				fields = v.policy(t)
				got = Create(fields)
			}
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var decoded map[string]any
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decoded, c.Meta) {
				t.Errorf("got %s, want %v", raw, c.Meta)
			}
			if c.Helper != nil {
				again, err := json.Marshal(Create(fields))
				if err != nil || string(again) != string(raw) {
					t.Errorf("create gives %s, the helper gives %s", again, raw)
				}
			}
		})
	}
}
