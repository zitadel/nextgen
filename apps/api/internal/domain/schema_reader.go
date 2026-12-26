package domain

import (
	"errors"
	"fmt"
	"slices"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/ianlancetaylor/jsonschema/types"
)

// ErrSchemaTypeUnsupported is returned by [SchemaReader.JSONType] for a JSON
// `type` that cannot be reduced to a single type, and by
// [SchemaReader.AuthMethods] for a malformed `x-auth-methods`. The nullable
// idiom `["null", X]` is reduced to X and does not trigger this error; any
// other multi-entry union does.
var ErrSchemaTypeUnsupported = errors.New("user schema: unsupported JSON type")

// SchemaReader is a thin reader over a [*jsonschema.Schema] that
// centralizes the keyword-shape quirks (PartString vs PartAny,
// nullable type unions, x-* extensions) so callers stay focused on
// translation. Used both at root level (Properties, RequiredSet,
// AuthMethods) and at property level (JSONType, String, Int,
// StringEnum).
type SchemaReader struct {
	// Schema is the schema or subschema the reader reads.
	Schema *jsonschema.Schema
}

// NewSchemaReader returns a [SchemaReader] over the given schema.
func NewSchemaReader(s *jsonschema.Schema) SchemaReader {
	return SchemaReader{Schema: s}
}

// JSONType returns the property's single JSON `type` keyword. JSON
// Schema allows `type` to be either a string or an array of strings;
// the nullable idiom `["null", X]` (in either order) is reduced to X.
// Any other multi-entry union yields [ErrSchemaTypeUnsupported],
// since nothing says which input kind to pick over the other.
func (r SchemaReader) JSONType() (string, error) {
	v, ok := r.Schema.LookupKeyword("type")
	if !ok {
		return "", nil
	}
	s, ok := v.(types.PartStringOrStrings)
	if !ok {
		return "", nil
	}
	if s.String != "" {
		return s.String, nil
	}
	var nonNull []string
	for _, t := range s.Strings {
		if t != "null" {
			nonNull = append(nonNull, t)
		}
	}
	switch len(nonNull) {
	case 0:
		return "", nil
	case 1:
		return nonNull[0], nil
	default:
		return "", fmt.Errorf("%w: %v", ErrSchemaTypeUnsupported, s.Strings)
	}
}

// StringEnum returns the property's `enum` keyword, restricted to
// string entries. Non-string entries are skipped: the user meta-schema
// surfaces enums only for closed text choices today; numeric/boolean
// enums (if ever added) would need a richer wire type.
func (r SchemaReader) StringEnum() []string {
	v, ok := r.Schema.LookupKeyword("enum")
	if !ok {
		return nil
	}
	part, ok := v.(types.PartAny)
	if !ok {
		return nil
	}
	raw, ok := part.V.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// String returns the string value of the given keyword, or "" when
// absent or shaped differently.
func (r SchemaReader) String(keyword string) string {
	v, ok := r.Schema.LookupKeyword(keyword)
	if !ok {
		return ""
	}
	if s, ok := v.(types.PartString); ok {
		return string(s)
	}
	if part, ok := v.(types.PartAny); ok {
		if s, ok := part.V.(string); ok {
			return s
		}
	}
	return ""
}

// Const returns the property's `const` value and true when present. The
// value keeps its JSON-decoded type (bool, string, float64, ...).
func (r SchemaReader) Const() (any, bool) {
	v, ok := r.Schema.LookupKeyword("const")
	if !ok {
		return nil, false
	}
	part, ok := v.(types.PartAny)
	if !ok {
		return nil, false
	}
	return part.V, true
}

// Int returns the int value of the given keyword, or 0 when absent.
func (r SchemaReader) Int(keyword string) int {
	v, ok := r.Schema.LookupKeyword(keyword)
	if !ok {
		return 0
	}
	if n, ok := v.(types.PartInt); ok {
		return int(n)
	}
	return 0
}

// Properties returns each property listed in this level's `properties`
// keyword as its own [SchemaReader], or nil when the keyword is absent
// or malformed.
func (r SchemaReader) Properties() map[string]SchemaReader {
	m, ok := r.propertyMap()
	if !ok {
		return nil
	}
	out := make(map[string]SchemaReader, len(m))
	for name, prop := range m {
		out[name] = NewSchemaReader(prop)
	}
	return out
}

// Property answers for one name what [SchemaReader.Properties] answers
// for every name, without materializing a reader per sibling.
func (r SchemaReader) Property(name string) (SchemaReader, bool) {
	m, ok := r.propertyMap()
	if !ok {
		return SchemaReader{}, false
	}
	prop, ok := m[name]
	if !ok {
		return SchemaReader{}, false
	}
	return NewSchemaReader(prop), true
}

// Requires reports whether name is listed in this level's `required`
// keyword — the single-name counterpart of [SchemaReader.RequiredSet].
func (r SchemaReader) Requires(name string) bool {
	v, ok := r.Schema.LookupKeyword("required")
	if !ok {
		return false
	}
	names, ok := v.(types.PartStrings)
	if !ok {
		return false
	}
	return slices.Contains(names, name)
}

// HasProperties reports whether this level carries a well-formed
// `properties` keyword, which marks it an object even when the `type`
// keyword is absent.
func (r SchemaReader) HasProperties() bool {
	_, ok := r.propertyMap()
	return ok
}

// HasItems reports whether this level carries an `items` keyword, the
// array counterpart of [SchemaReader.HasProperties].
func (r SchemaReader) HasItems() bool {
	_, ok := r.Schema.LookupKeyword("items")
	return ok
}

func (r SchemaReader) propertyMap() (types.PartMapSchema, bool) {
	v, ok := r.Schema.LookupKeyword("properties")
	if !ok {
		return nil, false
	}
	m, ok := v.(types.PartMapSchema)
	return m, ok
}

// RequiredSet returns the names listed in this level's `required`
// keyword as a set.
func (r SchemaReader) RequiredSet() map[string]struct{} {
	out := map[string]struct{}{}
	v, ok := r.Schema.LookupKeyword("required")
	if !ok {
		return out
	}
	names, ok := v.(types.PartStrings)
	if !ok {
		return out
	}
	for _, n := range names {
		out[n] = struct{}{}
	}
	return out
}

// RequiredPaths returns the dotted paths a document must carry once the
// objects named in materialized exist: every name in `required`,
// recursed through the nested `required` of each required object. A
// required object that declares no `required` of its own ends the
// descent at the object itself — any leaf beneath it satisfies the
// coverage check.
//
// An optional object contributes its own `required` too once it appears
// in materialized. It only exists in the document because something
// beneath it was collected, and from that point document validation
// enforces the rest of its `required` list.
func (r SchemaReader) RequiredPaths(materialized map[string]struct{}) map[string]struct{} {
	out := map[string]struct{}{}
	r.collectRequiredPaths("", materialized, out)
	return out
}

func (r SchemaReader) collectRequiredPaths(prefix AttributeKey, materialized, out map[string]struct{}) {
	properties := r.Properties()
	required := r.RequiredSet()

	for name := range required {
		path := prefix.AppendNode(name)
		prop, ok := properties[name]
		if !ok || len(prop.RequiredSet()) == 0 {
			out[string(path)] = struct{}{}
			continue
		}
		prop.collectRequiredPaths(path, materialized, out)
	}

	// An optional object is invisible to the loop above, so descend into
	// the ones a collected field materializes.
	for name, prop := range properties {
		if _, isRequired := required[name]; isRequired {
			continue
		}
		path := prefix.AppendNode(name)
		if _, ok := materialized[string(path)]; !ok {
			continue
		}
		prop.collectRequiredPaths(path, materialized, out)
	}
}

// AuthMethods returns a reader over the root schema's `x-auth-methods`
// keyword. An empty (no-op) reader is returned when the keyword is
// absent. An error is returned only when the keyword is present but
// shaped differently than expected.
func (r SchemaReader) AuthMethods() (xAuthMethodsReader, error) {
	v, ok := r.Schema.LookupKeyword(SchemaAnnotationAuthMethods)
	if !ok {
		return xAuthMethodsReader{}, nil
	}
	raw, ok := v.(types.PartAny)
	if !ok {
		return xAuthMethodsReader{}, fmt.Errorf("%w: %v", ErrSchemaTypeUnsupported, v)
	}
	return xAuthMethodsReader{raw: raw}, nil
}

type xAuthMethodsReader struct {
	raw types.PartAny
}

func (x xAuthMethodsReader) IsEnabled(method string) bool {
	methods, ok := x.raw.V.(map[string]any)
	if !ok {
		return false
	}
	entry, ok := methods[method].(map[string]any)
	if !ok {
		return false
	}
	enabled, _ := entry["enabled"].(bool)
	return enabled
}

// SSOProviders returns the IDP connection slugs under `sso.providers`, or
// none when SSO is not enabled.
func (x xAuthMethodsReader) SSOProviders() []string {
	if !x.IsEnabled("sso") {
		return nil
	}
	methods, _ := x.raw.V.(map[string]any)
	sso, _ := methods["sso"].(map[string]any)
	providers, _ := sso["providers"].([]any)
	slugs := make([]string, 0, len(providers))
	for _, provider := range providers {
		if slug, ok := provider.(string); ok {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}

// requirednessKeywords can make a property required outside a `required`
// list, or (a reference) hide what a subschema requires.
var requirednessKeywords = map[string]bool{
	"allOf": true, "anyOf": true, "oneOf": true, "not": true,
	"if": true, "then": true, "else": true,
	"dependentRequired": true, "dependentSchemas": true, "dependencies": true,
	"$ref": true, "$dynamicRef": true,
}

// ComposesRequiredness reports whether this level or any subschema below it
// carries a keyword in [requirednessKeywords], so [SchemaReader.RequiredPaths]
// would not see every requirement.
func (r SchemaReader) ComposesRequiredness() bool {
	return composesRequiredness(r.Schema)
}

func composesRequiredness(s *jsonschema.Schema) bool {
	if s == nil {
		return false
	}
	for _, part := range s.Parts {
		if part.Keyword.Generated {
			continue
		}
		if requirednessKeywords[part.Keyword.Name] {
			return true
		}
		var subs []*jsonschema.Schema
		switch v := part.Value.(type) {
		case types.PartSchema:
			subs = []*jsonschema.Schema{v.S}
		case *types.PartSchema:
			subs = []*jsonschema.Schema{v.S}
		case types.PartSchemas:
			subs = v
		case types.PartMapSchema:
			for _, sub := range v {
				subs = append(subs, sub)
			}
		case types.PartSchemaOrSchemas:
			subs = append(v.Schemas, v.Schema)
		case types.PartMapArrayOrSchema:
			for _, sub := range v {
				subs = append(subs, sub.Schema)
			}
		}
		if slices.ContainsFunc(subs, composesRequiredness) {
			return true
		}
	}
	return false
}
