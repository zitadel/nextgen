package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

// A claim takes a value of its own type only, so none is null or empty, and
// it may come from a property at any depth. Which claims a scope releases
// is userinfo's test (internal/oauth/userinfo_test.go).
func TestStandardClaims(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		schema     string
		attributes map[string]any
		scopes     []string
		want       map[string]any
	}{
		{
			name:       "an empty string is no value",
			schema:     `{"properties": {"givenName": {"type": "string", "x-claim": "given_name"}}}`,
			attributes: map[string]any{"givenName": ""},
			scopes:     []string{"profile"},
			want:       map[string]any{},
		},
		{
			name:   "a property the user has no value for",
			schema: `{"properties": {"givenName": {"type": "string", "x-claim": "given_name"}}}`,
			scopes: []string{"profile"},
			want:   map[string]any{},
		},
		{
			name:       "a value of another type than the claim's",
			schema:     `{"properties": {"givenName": {"type": "number", "x-claim": "given_name"}, "seen": {"type": "string", "x-claim": "updated_at"}}}`,
			attributes: map[string]any{"givenName": float64(7), "seen": "2026-12-10T00:00:00Z"},
			scopes:     []string{"profile"},
			want:       map[string]any{},
		},
		{
			name:       "updated_at is a number",
			schema:     `{"properties": {"seen": {"type": "integer", "x-claim": "updated_at"}}}`,
			attributes: map[string]any{"seen": float64(1765324800)},
			scopes:     []string{"profile"},
			want:       map[string]any{"updated_at": float64(1765324800)},
		},
		{
			name:       "a nested property",
			schema:     `{"properties": {"name": {"type": "object", "properties": {"given": {"type": "string", "x-claim": "given_name"}}}}}`,
			attributes: map[string]any{"name": map[string]any{"given": "Ada"}},
			scopes:     []string{"profile"},
			want:       map[string]any{"given_name": "Ada"},
		},
		{
			name: "address holds the members OpenID Connect names",
			schema: `{"properties": {"home": {"type": "object", "x-claim": "address", "properties": {
				"street_address": {"type": "string"}, "postal_code": {"type": "string"}, "houseNumber": {"type": "string"}, "region": {"type": "string"}
			}}}}`,
			attributes: map[string]any{"home": map[string]any{"street_address": "1 Analytical Way", "postal_code": "N1", "houseNumber": "1", "region": ""}},
			scopes:     []string{"address"},
			want:       map[string]any{"address": map[string]any{"street_address": "1 Analytical Way", "postal_code": "N1"}},
		},
		{
			name:       "an address without such a member",
			schema:     `{"properties": {"home": {"type": "object", "x-claim": "address", "properties": {"street": {"type": "string"}}}}}`,
			attributes: map[string]any{"home": map[string]any{"street": "1 Analytical Way"}},
			scopes:     []string{"address"},
			want:       map[string]any{},
		},
		{
			name:       "an address that is a string",
			schema:     `{"properties": {"home": {"type": "string", "x-claim": "address"}}}`,
			attributes: map[string]any{"home": "1 Analytical Way, London"},
			scopes:     []string{"address"},
			want:       map[string]any{},
		},
		{
			// By name: "contact" before "email".
			name: "the first property that holds a value",
			schema: `{"properties": {
				"email":   {"type": "string", "x-claim": "email"},
				"contact": {"type": "string", "x-claim": "email"},
				"backup":  {"type": "string", "x-claim": "email"}
			}}`,
			attributes: map[string]any{"email": "ada@example.com", "contact": "lovelace@example.com"},
			scopes:     []string{"email"},
			want:       map[string]any{"email": "lovelace@example.com"},
		},
		{
			name:       "an x-claim of null",
			schema:     `{"properties": {"email": {"type": "string", "x-claim": null}}}`,
			attributes: map[string]any{"email": "ada@example.com"},
			scopes:     []string{"email"},
			want:       map[string]any{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := domain.StandardClaims([]byte(tt.schema), domain.AttributesFromMap(tt.attributes), tt.scopes)
			assert.Equal(t, tt.want, got)
		})
	}
}
