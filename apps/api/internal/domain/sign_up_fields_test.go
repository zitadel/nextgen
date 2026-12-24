package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func mustUnmarshal[T any](t *testing.T, content string) *T {
	t.Helper()
	value := new(T)
	require.NoError(t, json.Unmarshal([]byte(content), value))
	return value
}

func TestSignUpFields(t *testing.T) {
	t.Parallel()
	const properties = `"properties": {
		"terms": {"type": "boolean", "const": true},
		"email": {"type": "string", "format": "email"},
		"tags": {"type": "array", "items": {"type": "string"}},
		"plan": {"type": "string", "enum": ["free", "paid"]},
		"address": {"type": "object", "required": ["city"], "properties": {"city": {"type": "string", "maxLength": 80}, "zip": {"type": "string"}}}
	}`
	tests := []struct {
		name, schema string
		want         []string
	}{
		{"required ones, the identifier first", `{"x-identifier": "email", "required": ["address", "email", "tags"], ` + properties + `}`, []string{"email", "address.city"}},
		{"the list decides the order", `{"x-identifier": "email", "x-sign-up": ["plan", "email", "terms"], "required": ["email"], ` + properties + `}`, []string{"plan", "email", "terms"}},
		{"a required one the list left out comes last", `{"x-identifier": "email", "x-sign-up": ["terms"], "required": ["email"], ` + properties + `}`, []string{"terms", "email"}},
		{"an optional object brings what it requires", `{"x-sign-up": ["address.zip"], ` + properties + `}`, []string{"address.zip", "address.city"}},
		{"nothing required", `{` + properties + `}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fields, err := domain.SignUpFields(mustUnmarshal[jsonschema.Schema](t, tt.schema))
			require.NoError(t, err)
			var names []string
			for _, field := range fields {
				names = append(names, field.Name)
				switch field.Name {
				case "email":
					assert.Equal(t, domain.SignInFieldTypeEmail, field.Type)
				case "terms":
					assert.Equal(t, true, field.Validation.Const)
				case "address.city":
					assert.True(t, field.Required)
				case "address.zip":
					assert.False(t, field.Required)
				}
			}
			assert.Equal(t, tt.want, names)
		})
	}
}
