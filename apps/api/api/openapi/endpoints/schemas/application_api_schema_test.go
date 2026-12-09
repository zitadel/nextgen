package schemas_test

import (
	"encoding/json"
	"testing"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
)

// The contract's example application (docs/design/api/agent-authority.md
// §1, §3), less the grant types other lanes add.
const shopApplication = `{
  "slug": "shop",
  "name": "Shop",
  "clients": [
    {"slug": "web", "type": "confidential", "grant_types": ["authorization_code", "refresh_token"], "redirect_uris": ["https://shop.example/callback"]}
  ],
  "apis": [
    {
      "slug": "support",
      "identifier": "https://shop.example/mcp",
      "kind": "mcp",
      "name": "Shop support",
      "third_party": true,
      "access_token_lifetime": "5m",
      "clients": ["web"],
      "scopes": [
        {"name": "orders.read", "description": "See your orders"},
        {"name": "refunds.write", "description": "Refund your orders"}
      ],
      "actions": [
        {
          "name": "refund.create",
          "description": "Refund an order",
          "scope": "refunds.write",
          "context": {"amount": "number", "currency": "string", "order_id": "string"},
          "rules": [
            {"name": "small", "when": "context.amount <= 500", "decide": "allow"},
            {"name": "medium", "when": "context.amount <= 5000", "decide": "ask", "approvals": 1},
            {"name": "large", "decide": "deny"}
          ]
        }
      ]
    }
  ]
}`

func applicationSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := schemas.FS.ReadFile("application.json")
	require.NoError(t, err)
	var doc any
	require.NoError(t, json.Unmarshal(raw, &doc))
	schema, err := jsonschema.SchemaFromJSON("https://example.com/application.json", nil, doc)
	require.NoError(t, err)
	require.NoError(t, schema.Resolve(nil))
	return schema
}

func TestApplicationSchemaTakesAPIs(t *testing.T) {
	schema := applicationSchema(t)
	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(shopApplication), &doc))
	require.NoError(t, schema.Validate(doc))

	refused := map[string]func(api map[string]any){
		"an unknown kind":           func(api map[string]any) { api["kind"] = "grpc" },
		"a lifetime without a unit": func(api map[string]any) { api["access_token_lifetime"] = "300" },
		"an unknown key":            func(api map[string]any) { api["audience"] = "x" },
		"a context type": func(api map[string]any) {
			api["actions"].([]any)[0].(map[string]any)["context"].(map[string]any)["amount"] = "integer"
		},
		"an unknown decision": func(api map[string]any) {
			api["actions"].([]any)[0].(map[string]any)["rules"].([]any)[0].(map[string]any)["decide"] = "maybe"
		},
		"an action without rules": func(api map[string]any) { api["actions"].([]any)[0].(map[string]any)["rules"] = []any{} },
		"a scope without a description": func(api map[string]any) {
			delete(api["scopes"].([]any)[0].(map[string]any), "description")
		},
	}
	for name, change := range refused {
		t.Run(name, func(t *testing.T) {
			var doc map[string]any
			require.NoError(t, json.Unmarshal([]byte(shopApplication), &doc))
			change(doc["apis"].([]any)[0].(map[string]any))
			assert.Error(t, schema.Validate(doc))
		})
	}
}
