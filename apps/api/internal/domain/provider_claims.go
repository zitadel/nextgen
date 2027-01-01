package domain

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/ianlancetaylor/jsonschema"

	"github.com/zitadel/nextgen/internal/maputil"
)

// ProviderClaims is what an identity provider said about a person, read
// against the user schema an account for them would have. A connection can map
// properties of several schemas; only the ones this schema has count.
type ProviderClaims struct {
	schema SchemaReader
	// values are keyed by top-level property, and may hold objects.
	values   map[string]any
	verified map[string]bool
}

func NewProviderClaims(schema *jsonschema.Schema, result SSOCallbackResult) ProviderClaims {
	claims := ProviderClaims{schema: NewSchemaReader(schema), values: map[string]any{}, verified: result.Verified}
	for name, value := range result.Claims {
		if _, ok := claims.schema.Property(name); ok {
			claims.values[name] = value
		}
	}
	return claims
}

// Attributes are the claims as the attributes of a new user.
func (c ProviderClaims) Attributes() map[string]any { return maps.Clone(c.values) }

// Rejected reports a value the provider verified and the schema refuses, on a
// property that has to be unique. The person may not change it and no account
// can hold it.
func (c ProviderClaims) Rejected() bool {
	check := NewAttributeCheck()
	var rejected func(prop SchemaReader, value any) bool
	rejected = func(prop SchemaReader, value any) bool {
		object, ok := value.(map[string]any)
		if !ok {
			return DeriveUnique(prop) != AttributeUniquenessUnspecified && check.Validate(prop.Schema, value) != nil
		}
		for key, v := range object {
			if sub, ok := prop.Property(key); ok && rejected(sub, v) {
				return true
			}
		}
		return false
	}
	for name, value := range c.values {
		if prop, ok := c.schema.Property(name); ok && c.verified[name] && rejected(prop, value) {
			return true
		}
	}
	return false
}

// Complete reports whether the claims alone make an account: every required
// property is there, and every required one that has to be unique is verified,
// so an address the provider did not check claims nobody's account.
func (c ProviderClaims) Complete() bool {
	// Requiredness from a composition or a reference is not evaluated here, so
	// such a schema never makes an account unattended.
	if c.schema.ComposesRequiredness() {
		return false
	}
	present := make(map[string]struct{}, len(c.values))
	for name := range c.values {
		// Attribute keys use the dot as a path separator, so a property whose
		// name has one would be stored as a nested object.
		if strings.Contains(name, ".") {
			return false
		}
		present[name] = struct{}{}
	}
	for path := range c.schema.RequiredPaths(present) {
		nodes := AttributeKey(path).Nodes()
		if value, ok := maputil.GetNested[any](c.values, nodes); !ok || value == nil {
			return false
		}
		if prop, ok := c.property(nodes); ok && DeriveUnique(prop) != AttributeUniquenessUnspecified && !c.verified[nodes[0]] {
			return false
		}
	}
	return true
}

func (c ProviderClaims) property(path []string) (prop SchemaReader, ok bool) {
	prop = c.schema
	for _, name := range path {
		if prop, ok = prop.Property(name); !ok {
			return prop, false
		}
	}
	return prop, true
}

// Prefill fills in what the provider said. A unique value it verified is read
// only: the person is not asked whether they are who the provider says.
func (c ProviderClaims) Prefill(fields []SignInField) []SignInField {
	filled := slices.Clone(fields)
	for i, field := range filled {
		value, ok := maputil.GetNested[string](c.values, AttributeKey(field.Name).Nodes())
		if !ok || value == "" {
			continue
		}
		filled[i].Value = &value
		filled[i].ReadOnly = c.fixed(field)
	}
	return filled
}

// fixed reports a value the person may not change.
func (c ProviderClaims) fixed(field SignInField) bool {
	return field.Unique != AttributeUniquenessUnspecified && c.verified[AttributeKey(field.Name).Nodes()[0]]
}

// Merge adds what the provider said to what the person entered in fields. What
// they entered wins, except for the values they may not change: changed names
// the first of those they sent something else for. A claim the page did not
// show is taken when the schema accepts it, and left out otherwise, because
// the person could not correct it. An error reports claims that take too long
// to check, so nobody knows which of them to take.
func (c ProviderClaims) Merge(entered map[string]any, fields []SignInField) (attributes map[string]any, changed string, err error) {
	attributes = maps.Clone(entered)
	if attributes == nil {
		attributes = map[string]any{}
	}
	check := NewAttributeCheck()
	for name, value := range c.values {
		prop, _ := c.schema.Property(name)
		if kept, ok := hiddenClaim(check, prop, AttributeKey(name), value, fields); ok {
			attributes[name] = mergeClaim(attributes[name], kept)
		}
	}
	if err := check.Err(); err != nil {
		return nil, "", err
	}
	for _, field := range fields {
		path := AttributeKey(field.Name).Nodes()
		claim, claimed := maputil.GetNested[any](c.values, path)
		if !claimed || !c.fixed(field) {
			continue
		}
		value, sent := maputil.GetNested[any](attributes, path)
		if sent && !reflect.DeepEqual(value, claim) {
			return nil, field.Name, nil
		}
		if !sent {
			attributes[path[0]] = mergeClaim(attributes[path[0]], nestedValue(path[1:], claim))
		}
	}
	return attributes, "", nil
}

// Verified reports whether the provider verified the value it sent at path.
func (c ProviderClaims) Verified(path string, value any) bool {
	nodes := AttributeKey(path).Nodes()
	claim, ok := maputil.GetNested[any](c.values, nodes)
	return ok && c.verified[nodes[0]] && reflect.DeepEqual(claim, value)
}

// hiddenClaim is the part of a claim at path that no field shows and that the
// schema accepts. An object is checked key by key. An object with no shown
// field below it has to be valid as a whole, so an optional one the provider
// sent incomplete is left out instead of blocking the account.
func hiddenClaim(check *AttributeCheck, prop SchemaReader, path AttributeKey, value any, fields []SignInField) (any, bool) {
	var shown, below bool
	for _, f := range fields {
		shown = shown || f.Name == string(path)
		below = below || strings.HasPrefix(f.Name, string(path)+".")
	}
	if shown {
		return nil, false
	}
	object, ok := value.(map[string]any)
	if !ok || !prop.HasProperties() {
		if below || check.Validate(prop.Schema, value) != nil {
			return nil, false
		}
		return value, true
	}
	kept := map[string]any{}
	for key, v := range object {
		sub, ok := prop.Property(key)
		if !ok {
			continue
		}
		if v, ok := hiddenClaim(check, sub, path.AppendNode(key), v, fields); ok {
			kept[key] = v
		}
	}
	if len(kept) == 0 || (!below && check.Validate(prop.Schema, kept) != nil) {
		return nil, false
	}
	return kept, true
}

// mergeClaim puts a claim over what was entered, so the entered leaves of an
// object stay beside it. It changes neither.
func mergeClaim(entered, claim any) any {
	claimObject, ok := claim.(map[string]any)
	enteredObject, isObject := entered.(map[string]any)
	if !ok || !isObject {
		return claim
	}
	out := maps.Clone(enteredObject)
	for key, value := range claimObject {
		out[key] = mergeClaim(enteredObject[key], value)
	}
	return out
}

func nestedValue(path []string, value any) any {
	for _, name := range slices.Backward(path) {
		value = map[string]any{name: value}
	}
	return value
}

// UniquePaths are the paths in values that nobody else of the project may
// have, sorted: an object descends, and any other value is a leaf, as
// [CreateAttributes] flattens a user.
func UniquePaths(schema *jsonschema.Schema, values map[string]any) []string {
	var paths []string
	var walk func(parent SchemaReader, prefix AttributeKey, values map[string]any)
	walk = func(parent SchemaReader, prefix AttributeKey, values map[string]any) {
		for name, value := range values {
			prop, ok := parent.Property(name)
			if !ok {
				continue
			}
			path := prefix.AppendNode(name)
			if nested, ok := value.(map[string]any); ok {
				walk(prop, path, nested)
			} else if DeriveUnique(prop) != AttributeUniquenessUnspecified {
				paths = append(paths, string(path))
			}
		}
	}
	walk(NewSchemaReader(schema), "", values)
	slices.Sort(paths)
	return paths
}
