package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

const claimsSchema = `{
	"type": "object",
	"x-identifier": "email",
	"required": ["email", "given_name"],
	"properties": {
		"email": {"type": "string", "format": "email", "x-unique": "project"},
		"username": {"type": "string", "maxLength": 8, "x-unique": "project"},
		"given_name": {"type": "string", "minLength": 1},
		"homepage": {"type": "string", "format": "uri"},
		"bio": {"type": "string", "pattern": "[a-z]{0,1000}"},
		"age": {"type": "integer"},
		"account": {"type": "object", "properties": {"handle": {"type": "string", "x-unique": "project"}}},
		"address": {"type": "object", "required": ["country"], "properties": {
			"street": {"type": "string"}, "city": {"type": "string"}, "country": {"type": "string", "enum": ["DE", "CH"]}
		}}
	}
}`

func readSchema(t *testing.T, document string) *jsonschema.Schema {
	t.Helper()
	var schema jsonschema.Schema
	require.NoError(t, json.Unmarshal([]byte(document), &schema))
	return &schema
}

func providerClaims(t *testing.T, schema string, claims map[string]any, verified ...string) domain.ProviderClaims {
	t.Helper()
	result := domain.SSOCallbackResult{Claims: claims, Verified: map[string]bool{}}
	for _, name := range verified {
		result.Verified[name] = true
	}
	return domain.NewProviderClaims(readSchema(t, schema), result)
}

func TestProviderClaims_Rejected(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		claims   map[string]any
		verified []string
		want     bool
	}{
		"all fine":                          {map[string]any{"email": "a@example.com"}, []string{"email"}, false},
		"verified unique, wrong format":     {map[string]any{"email": "nobody"}, []string{"email"}, true},
		"verified unique, too long":         {map[string]any{"username": "far-too-long"}, []string{"username"}, true},
		"unverified, so it may be edited":   {map[string]any{"username": "far-too-long"}, nil, false},
		"not unique, so it may be edited":   {map[string]any{"address": map[string]any{"country": "Germany"}}, []string{"address"}, false},
		"unique part of a verified object":  {map[string]any{"account": map[string]any{"handle": 42}}, []string{"account"}, true},
		"part of an object without a place": {map[string]any{"account": map[string]any{"handle": "ali", "id": 1}}, []string{"account"}, false},
		"property of another schema":        {map[string]any{"badge": 1}, []string{"badge"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, providerClaims(t, claimsSchema, tt.claims, tt.verified...).Rejected())
		})
	}
}

func TestProviderClaims_Complete(t *testing.T) {
	t.Parallel()
	const (
		dotted = `{"type": "object", "required": ["email"], "properties": {
			"email": {"type": "string", "x-unique": "project"}, "first.name": {"type": "string"}}}`
		list = `{"type": "object", "required": ["aliases"], "properties": {
			"aliases": {"type": "array", "items": {"type": "string"}, "x-unique": "project"}}}`
		composed = `{"type": "object", "allOf": [{"required": ["given_name"]}], "properties": {
			"email": {"type": "string"}, "given_name": {"type": "string"}}}`
		nested = `{"type": "object", "properties": {"address": {"type": "object",
			"properties": {"email": {"type": "string"}}, "not": {"not": {"required": ["email"]}}}}}`
		handle = `{"type": "object", "required": ["account"], "properties": {"account": {"type": "object", "required": ["handle"],
			"properties": {"handle": {"type": "string", "x-unique": "project"}}}}}`
		reference = `{"type": "object", "$defs": {"address": {"type": "object"}}, "properties": {"address": {"$ref": "#/$defs/address"}}}`
	)
	alice := map[string]any{"email": "a@example.com", "given_name": "Alice"}
	for name, tt := range map[string]struct {
		schema   string
		claims   map[string]any
		verified []string
		want     bool
	}{
		"everything required, the email verified":    {claimsSchema, alice, []string{"email"}, true},
		"unverified email":                           {claimsSchema, alice, nil, false},
		"required one missing":                       {claimsSchema, map[string]any{"email": "a@example.com"}, []string{"email"}, false},
		"incomplete optional object":                 {claimsSchema, map[string]any{"email": "a@example.com", "given_name": "Alice", "address": map[string]any{"city": "Bern"}}, []string{"email"}, false},
		"complete optional object":                   {claimsSchema, map[string]any{"email": "a@example.com", "given_name": "Alice", "address": map[string]any{"country": "CH"}}, []string{"email"}, true},
		"property with a dot in its name":            {dotted, map[string]any{"email": "a", "first.name": "Alice"}, []string{"email"}, false},
		"unverified unique list":                     {list, map[string]any{"aliases": []any{"ali"}}, nil, false},
		"unverified unique part of an object":        {handle, map[string]any{"account": map[string]any{"handle": "ali"}}, nil, false},
		"verified unique part of an object":          {handle, map[string]any{"account": map[string]any{"handle": "ali"}}, []string{"account"}, true},
		"verified unique list":                       {list, map[string]any{"aliases": []any{"ali"}}, []string{"aliases"}, true},
		"required by a composition":                  {composed, alice, nil, false},
		"required by a composition inside an object": {nested, map[string]any{"address": map[string]any{"email": "a"}}, nil, false},
		"required by a reference":                    {reference, map[string]any{"address": map[string]any{}}, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, providerClaims(t, tt.schema, tt.claims, tt.verified...).Complete())
		})
	}
}

func TestProviderClaims_Prefill(t *testing.T) {
	t.Parallel()
	fields := []domain.SignInField{
		{Name: "email", Unique: domain.AttributeUniquenessProject},
		{Name: "username", Unique: domain.AttributeUniquenessProject},
		{Name: "given_name"},
		{Name: "account.handle", Unique: domain.AttributeUniquenessProject},
		{Name: "address.city"},
	}
	filled := providerClaims(t, claimsSchema, map[string]any{
		"email": "a@example.com", "username": "ali", "given_name": "Alice", "account": map[string]any{"handle": "ali"},
	}, "email", "given_name", "account").Prefill(fields)

	type shown struct {
		value    string
		readOnly bool
	}
	got := map[string]shown{}
	for _, field := range filled {
		if field.Value != nil {
			got[field.Name] = shown{*field.Value, field.ReadOnly}
		}
	}
	assert.Equal(t, map[string]shown{
		"email":          {"a@example.com", true},
		"username":       {"ali", false},
		"given_name":     {"Alice", false},
		"account.handle": {"ali", true},
	}, got)
	assert.Nil(t, fields[0].Value, "the given fields stay as they are")
}

func TestProviderClaims_Merge(t *testing.T) {
	t.Parallel()
	field := func(name string, unique bool) domain.SignInField {
		f := domain.SignInField{Name: name}
		if unique {
			f.Unique = domain.AttributeUniquenessProject
		}
		return f
	}
	shown := []domain.SignInField{field("email", true), field("given_name", false)}
	for name, tt := range map[string]struct {
		claims      map[string]any
		verified    []string
		fields      []domain.SignInField
		entered     map[string]any
		want        map[string]any
		wantChanged string
	}{
		"entered values, and claims the page did not show": {
			claims:   map[string]any{"email": "a@example.com", "username": "ali", "age": 42},
			verified: []string{"email"},
			fields:   shown,
			entered:  map[string]any{"email": "a@example.com", "given_name": "Alice"},
			want:     map[string]any{"email": "a@example.com", "given_name": "Alice", "username": "ali", "age": 42},
		},
		"verified value left out of the form": {
			claims:   map[string]any{"email": "a@example.com"},
			verified: []string{"email"},
			fields:   shown,
			entered:  map[string]any{"given_name": "Alice"},
			want:     map[string]any{"email": "a@example.com", "given_name": "Alice"},
		},
		"verified value changed": {
			claims:      map[string]any{"email": "a@example.com"},
			verified:    []string{"email"},
			fields:      shown,
			entered:     map[string]any{"email": "victim@example.com", "given_name": "Alice"},
			wantChanged: "email",
		},
		"unverified value changed": {
			claims:  map[string]any{"email": "a@example.com"},
			fields:  shown,
			entered: map[string]any{"email": "work@example.com", "given_name": "Alice"},
			want:    map[string]any{"email": "work@example.com", "given_name": "Alice"},
		},
		"hidden value the schema refuses": {
			claims:  map[string]any{"username": "far-too-long", "homepage": "no scheme"},
			fields:  shown,
			entered: map[string]any{"email": "a@example.com"},
			want:    map[string]any{"email": "a@example.com"},
		},
		"hidden parts beside an entered one": {
			claims:  map[string]any{"address": map[string]any{"street": "1 Main St", "city": "Bern", "country": "CH"}},
			fields:  append(shown, field("address.street", false)),
			entered: map[string]any{"email": "a@example.com", "address": map[string]any{"street": "2 Side St"}},
			want:    map[string]any{"email": "a@example.com", "address": map[string]any{"street": "2 Side St", "city": "Bern", "country": "CH"}},
		},
		"hidden object, without the key the schema lacks": {
			claims:  map[string]any{"address": map[string]any{"country": "CH", "planet": "Earth"}},
			fields:  shown,
			entered: map[string]any{"email": "a@example.com"},
			want:    map[string]any{"email": "a@example.com", "address": map[string]any{"country": "CH"}},
		},
		// Without its country the object is invalid, so none of it is kept.
		"hidden object that is invalid as a whole": {
			claims:  map[string]any{"address": map[string]any{"city": "Bern", "country": "Switzerland"}},
			fields:  shown,
			entered: map[string]any{"email": "a@example.com"},
			want:    map[string]any{"email": "a@example.com"},
		},
		"verified part of an object changed": {
			claims:      map[string]any{"account": map[string]any{"handle": "ali"}},
			verified:    []string{"account"},
			fields:      append(shown, field("account.handle", true)),
			entered:     map[string]any{"email": "a@example.com", "account": map[string]any{"handle": "root"}},
			wantChanged: "account.handle",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, changed, err := providerClaims(t, claimsSchema, tt.claims, tt.verified...).Merge(tt.entered, tt.fields)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantChanged, changed)
		})
	}
}

func TestProviderClaims_MergeRefusesClaimsThatTakeTooLongToCheck(t *testing.T) {
	t.Parallel()
	_, _, err := providerClaims(t, claimsSchema, map[string]any{"bio": strings.Repeat("a", 50_000)}).Merge(map[string]any{"email": "a@example.com"}, nil)
	require.Error(t, err)
}

func TestProviderClaims_Verified(t *testing.T) {
	t.Parallel()
	claims := providerClaims(t, claimsSchema, map[string]any{"email": "a@example.com", "username": "ali", "account": map[string]any{"handle": "ali"}}, "email", "account")
	assert.True(t, claims.Verified("email", "a@example.com"))
	assert.True(t, claims.Verified("account.handle", "ali"))
	assert.False(t, claims.Verified("email", "b@example.com"), "another value than the provider sent")
	assert.False(t, claims.Verified("username", "ali"), "not verified")
	assert.False(t, claims.Verified("given_name", nil), "not sent")
}

func TestUniquePaths(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"account.handle", "email"}, domain.UniquePaths(readSchema(t, claimsSchema), map[string]any{
		"email": "a@example.com", "given_name": "Alice", "account": map[string]any{"handle": "ali", "id": 1}, "unknown": "x",
	}))
}
