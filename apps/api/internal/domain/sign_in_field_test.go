package domain_test

import (
	"testing"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestSignUpFieldsDescribeTheProperty(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, schema string
		want         []domain.SignInField
	}{
		{
			name: "a text property with its rules",
			schema: `{"required": ["given_name"], "properties": {
				"given_name": {"type": "string", "minLength": 1, "maxLength": 200}
			}}`,
			want: []domain.SignInField{{
				Name: "given_name", Type: domain.SignInFieldTypeText, Required: true,
				Validation: &domain.SignInFieldValidation{MinLength: 1, MaxLength: 200},
			}},
		},
		{
			name:   "a property without rules",
			schema: `{"x-sign-up": ["nickname"], "properties": {"nickname": {"type": "string"}}}`,
			want:   []domain.SignInField{{Name: "nickname", Type: domain.SignInFieldTypeText}},
		},
		{
			name: "the identifier is the username for a password manager, whatever its type",
			schema: `{"x-identifier": "email", "x-sign-up": ["email"], "properties": {
				"email": {"type": "string", "format": "email", "x-unique": "team"}
			}}`,
			want: []domain.SignInField{{
				Name: "email", Type: domain.SignInFieldTypeEmail, Unique: domain.AttributeUniquenessTeam,
				Validation: &domain.SignInFieldValidation{Format: "email"}, Autocomplete: domain.AutocompleteUsername,
			}},
		},
		{
			name:   "a unique property that is not the identifier",
			schema: `{"x-sign-up": ["handle"], "properties": {"handle": {"type": "string", "x-unique": "project"}}}`,
			want:   []domain.SignInField{{Name: "handle", Type: domain.SignInFieldTypeText, Unique: domain.AttributeUniquenessProject}},
		},
		{
			name: "each format and type has its input",
			schema: `{"x-sign-up": ["website", "birthday", "created", "gender", "newsletter", "age", "height"], "properties": {
				"website":    {"type": "string", "format": "uri"},
				"birthday":   {"type": "string", "format": "date"},
				"created":    {"type": "string", "format": "date-time"},
				"gender":     {"type": "string", "enum": ["female", "male", "non_binary"]},
				"newsletter": {"type": "boolean"},
				"age":        {"type": "integer", "minimum": 18},
				"height":     {"type": "number"}
			}}`,
			want: []domain.SignInField{
				{Name: "website", Type: domain.SignInFieldTypeURL, Validation: &domain.SignInFieldValidation{Format: "uri"}},
				{Name: "birthday", Type: domain.SignInFieldTypeDate, Validation: &domain.SignInFieldValidation{Format: "date"}},
				{Name: "created", Type: domain.SignInFieldTypeDateTime, Validation: &domain.SignInFieldValidation{Format: "date-time"}},
				{Name: "gender", Type: domain.SignInFieldTypeSelect, Validation: &domain.SignInFieldValidation{Enum: []string{"female", "male", "non_binary"}}},
				{Name: "newsletter", Type: domain.SignInFieldTypeCheckbox},
				{Name: "age", Type: domain.SignInFieldTypeNumber},
				{Name: "height", Type: domain.SignInFieldTypeNumber},
			},
		},
		{
			name: "a fixed value",
			schema: `{"x-sign-up": ["terms", "tier"], "properties": {
				"terms": {"type": "boolean", "const": true},
				"tier":  {"type": "string", "const": "free"}
			}}`,
			want: []domain.SignInField{
				{Name: "terms", Type: domain.SignInFieldTypeCheckbox, Validation: &domain.SignInFieldValidation{Const: true}},
				{Name: "tier", Type: domain.SignInFieldTypeText, Validation: &domain.SignInFieldValidation{Const: "free"}},
			},
		},
		{
			name: "a nullable type is the type, in either order",
			schema: `{"x-sign-up": ["first", "second"], "properties": {
				"first":  {"type": ["null", "boolean"]},
				"second": {"type": ["boolean", "null"]}
			}}`,
			want: []domain.SignInField{
				{Name: "first", Type: domain.SignInFieldTypeCheckbox},
				{Name: "second", Type: domain.SignInFieldTypeCheckbox},
			},
		},
		{
			name: "a nested property that every level requires",
			schema: `{"required": ["address"], "properties": {
				"address": {"type": "object", "required": ["street"], "properties": {"street": {"type": "string", "minLength": 1}}}
			}}`,
			want: []domain.SignInField{{
				Name: "address.street", Type: domain.SignInFieldTypeText, Required: true,
				Validation: &domain.SignInFieldValidation{MinLength: 1},
			}},
		},
		{
			name: "a nested identifier",
			schema: `{"x-identifier": "account.email", "x-sign-up": ["account.email"], "properties": {
				"account": {"type": "object", "properties": {"email": {"type": "string", "format": "email", "x-unique": "project"}}}
			}}`,
			want: []domain.SignInField{{
				Name: "account.email", Type: domain.SignInFieldTypeEmail, Unique: domain.AttributeUniquenessProject,
				Validation: &domain.SignInFieldValidation{Format: "email"}, Autocomplete: domain.AutocompleteUsername,
			}},
		},
		{
			name: "a list or an object has no input, with or without its type",
			schema: `{"x-sign-up": ["address", "place", "tags", "labels"], "properties": {
				"address": {"type": "object"},
				"place":   {"properties": {"street": {"type": "string"}}},
				"tags":    {"type": "array"},
				"labels":  {"items": {"type": "string"}}
			}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fields, err := domain.SignUpFields(mustUnmarshal[jsonschema.Schema](t, tt.schema))
			require.NoError(t, err)
			assert.Equal(t, tt.want, fields)
		})
	}
}

func TestSignUpFieldsRefuseWhatNobodyCanFillIn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, path, properties string
	}{
		{"a property the schema does not have", "phone", `{"email": {"type": "string"}}`},
		{"a nested property its object does not have", "address.country", `{"address": {"type": "object", "properties": {"street": {"type": "string"}}}}`},
		{"a path through a property that is no object", "email.domain", `{"email": {"type": "string"}}`},
		{"a property of two types", "either", `{"either": {"type": ["string", "boolean"]}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			schema := mustUnmarshal[jsonschema.Schema](t, `{"x-sign-up": ["`+tt.path+`"], "properties": `+tt.properties+`}`)
			_, err := domain.SignUpFields(schema)
			assert.ErrorContains(t, err, tt.path)
		})
	}
}

func TestIdentifierField(t *testing.T) {
	t.Parallel()
	t.Run("always required to sign in", func(t *testing.T) {
		t.Parallel()
		field, ok, err := domain.IdentifierField(mustUnmarshal[jsonschema.Schema](t, `{
			"x-identifier": "username",
			"properties": {"username": {"type": "string", "x-unique": "project"}}
		}`))
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, domain.SignInField{
			Name: "username", Type: domain.SignInFieldTypeText, Required: true,
			Unique: domain.AttributeUniquenessProject, Autocomplete: domain.AutocompleteUsername,
		}, field)
	})

	t.Run("a schema that designates none has none", func(t *testing.T) {
		t.Parallel()
		_, ok, err := domain.IdentifierField(mustUnmarshal[jsonschema.Schema](t, `{"properties": {"email": {"type": "string"}}}`))
		require.NoError(t, err)
		assert.False(t, ok)
	})
}
