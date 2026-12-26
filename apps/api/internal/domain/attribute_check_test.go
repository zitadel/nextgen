package domain_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
)

// deepSchema is a schema of so many levels, with leaf at the end.
func deepSchema(levels int, leaf map[string]any) map[string]any {
	defs := map[string]any{fmt.Sprintf("a%d", levels): leaf}
	for i := range levels {
		next := map[string]any{"$ref": fmt.Sprintf("#/$defs/a%d", i+1)}
		defs[fmt.Sprintf("a%d", i)] = map[string]any{"allOf": []any{next, next}}
	}
	return map[string]any{"$ref": "#/$defs/a0", "$defs": defs}
}

func createUserWithSchema(t *testing.T, schema, attributes map[string]any) error {
	t.Helper()
	schema["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	document, err := json.Marshal(schema)
	require.NoError(t, err)
	_, err = domain.NewCreateUser(domain.CreateUserParams{
		ProjectID:  "proj_1",
		SchemaURL:  "https://example.test/schema.json",
		Schema:     document,
		Attributes: attributes,
	})
	return err
}

func listOf(length int, item func(i int) any) []any {
	list := make([]any, length)
	for i := range list {
		list[i] = item(i)
	}
	return list
}

// numbers is an object of so many properties, each a number.
func numbers(count int) map[string]any {
	object := make(map[string]any, count)
	for i := range count {
		object[fmt.Sprintf("a%d", i)] = i
	}
	return object
}

func TestNewCreateUser_EndsACheckThatTakesTooLong(t *testing.T) {
	t.Parallel()
	object := map[string]any{"type": "object"}
	text := map[string]any{"type": "string"}
	property := func(schema map[string]any) map[string]any {
		return map[string]any{"properties": map[string]any{"a": schema}}
	}
	for _, tt := range []struct {
		name       string
		schema     map[string]any
		attributes map[string]any
	}{
		{"a deep schema", deepSchema(40, object), map[string]any{"a": 1}},
		{"a deep schema that fails", deepSchema(40, text), map[string]any{"a": 1}},
		{"a long pattern", property(map[string]any{
			"pattern": "(?:" + strings.Repeat("[a-z]", 100) + "){1000}",
		}), map[string]any{"a": "aaaa"}},
		{"a long pattern of property names", map[string]any{
			"patternProperties": map[string]any{"(?:" + strings.Repeat("[a-z]", 100) + "){1000}": object},
		}, map[string]any{"a": 1}},
		{"a long list", property(map[string]any{
			"contains": map[string]any{}, "unevaluatedItems": false,
		}), map[string]any{"a": listOf(100_000, func(i int) any { return i })}},
		{"many failures of two keywords", map[string]any{
			"additionalProperties": text,
			"required":             listOf(600, func(i int) any { return fmt.Sprintf("b%d", i) }),
		}, numbers(600)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := createUserWithSchema(t, tt.schema, tt.attributes)
			require.ErrorIs(t, err, domain.ErrUserInvalid())
			require.ErrorContains(t, err, "too long")
		})
	}
}

func TestAttributeCheck_FailsEveryValueOnceItEnded(t *testing.T) {
	t.Parallel()
	parse := func(document string) *jsonschema.Schema {
		var schema jsonschema.Schema
		require.NoError(t, json.Unmarshal([]byte(document), &schema))
		return &schema
	}
	text, long := parse(`{"type": "string"}`), parse(`{"pattern": "[a-z]{0,1000}"}`)
	check := domain.NewAttributeCheck()

	require.NoError(t, check.Validate(text, "a"))
	require.NoError(t, check.Validate(long, strings.Repeat("a", 1_000)))
	require.NoError(t, check.Err())

	require.Error(t, check.Validate(long, strings.Repeat("a", 50_000)))
	require.Error(t, check.Err())
	require.Error(t, check.Validate(text, "a"))
}

func TestNewCreateUser_AcceptsALongListWhoseItemsAreCovered(t *testing.T) {
	t.Parallel()
	const length = 10_000
	list := listOf(length, func(i int) any { return i })
	for keyword, covering := range map[string]any{
		"items":       map[string]any{},
		"prefixItems": listOf(length, func(int) any { return map[string]any{} }),
	} {
		t.Run(keyword, func(t *testing.T) {
			t.Parallel()
			schema := map[string]any{"properties": map[string]any{"a": map[string]any{
				keyword: covering, "contains": map[string]any{}, "unevaluatedItems": false,
			}}}
			require.NoError(t, createUserWithSchema(t, schema, map[string]any{"a": list}))
		})
	}
}

func TestNewCreateUser_NamesTheListWhenTooManyOfItsItemsAreWrong(t *testing.T) {
	t.Parallel()
	schema := map[string]any{"properties": map[string]any{"a": map[string]any{
		"items": map[string]any{"type": "string"},
	}}}
	err := createUserWithSchema(t, schema, map[string]any{"a": listOf(1_001, func(i int) any { return i })})
	invalid, ok := errors.AsType[domain.Error](err)
	require.True(t, ok)
	require.Equal(t, domain.UserAttributesDetails{Keys: []domain.AttributeKey{"a"}}, invalid.Details)
}

func TestNewCreateUser_UniqueItems(t *testing.T) {
	t.Parallel()
	schema := func() map[string]any {
		return map[string]any{"properties": map[string]any{"a": map[string]any{"uniqueItems": true}}}
	}
	different := listOf(5_000, func(i int) any { return map[string]any{"id": i, "kind": "x"} })
	require.NoError(t, createUserWithSchema(t, schema(), map[string]any{"a": different}))

	twice := append(different, map[string]any{"kind": "x", "id": 7})
	require.ErrorIs(t, createUserWithSchema(t, schema(), map[string]any{"a": twice}), domain.ErrUserAttributesInvalid(nil))
	require.ErrorIs(t, createUserWithSchema(t, schema(), map[string]any{"a": []any{"x", "y", "x"}}), domain.ErrUserAttributesInvalid(nil))
}
