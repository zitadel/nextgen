package domain

import (
	"errors"
	"fmt"

	"github.com/ianlancetaylor/jsonschema"
)

// SignInField is one input a login page draws: the identifier a person signs in
// with, or an attribute a sign-up asks for.
type SignInField struct {
	// Name is the user-schema property this field collects, as a dotted
	// path for a nested property (`address.street`).
	Name string

	// Type is the input kind the page should draw, derived from the
	// property's JSON `type`, `enum` and `format`.
	Type SignInFieldType

	// Required is whether the call fails without the field. A nested leaf is
	// required only when each of its ancestors is, matching what schema
	// validation accepts for the document as a whole.
	Required bool

	// Value is what the page fills in, nil for nothing.
	Value *string

	// ReadOnly marks a Value the server refuses to change: a verified unique
	// provider claim on a sign-up through that provider.
	ReadOnly bool

	// Unique is the scope the value must be unique in.
	Unique AttributeUniqueness

	// Validation carries the schema's rules for the value. Nil when the
	// property has none beyond its JSON type.
	Validation *SignInFieldValidation

	// Autocomplete is the HTML autofill token for this field's input, or
	// empty when none applies.
	Autocomplete string
}

// AutocompleteUsername is the autofill token of the identifier, whatever its
// type. It is the token a password manager pairs with a password; `email` means
// contact information, so an email identifier tagged with it would weaken the
// pairing.
const AutocompleteUsername = "username"

// SignInFieldValidation carries the rules a page can check while the person
// types. Each one maps to a user meta-schema keyword on [user-property.yaml]:
//
//   - Format    ↔ `format`
//   - MinLength ↔ `minLength`
//   - MaxLength ↔ `maxLength`
//   - Enum      ↔ `enum` (closed set of allowed string values)
//   - Const     ↔ `const` (property pinned to a fixed value of any type, such
//     as `const: true` for a must-accept checkbox)
//
// Zero values mean "no rule". JSON Schema's `pattern` keyword is not
// part of the user meta-schema and is intentionally not surfaced.
type SignInFieldValidation struct {
	Format    string
	MinLength int
	MaxLength int
	Enum      []string
	Const     any
}

// SignInFieldType names the input kind a login page should draw. Mirrors the
// `type` enum of the OpenAPI component SignInField.
type SignInFieldType string

const (
	SignInFieldTypeText     SignInFieldType = "text"
	SignInFieldTypeEmail    SignInFieldType = "email"
	SignInFieldTypeNumber   SignInFieldType = "number"
	SignInFieldTypeURL      SignInFieldType = "url"
	SignInFieldTypeDate     SignInFieldType = "date"
	SignInFieldTypeDateTime SignInFieldType = "date_time"
	SignInFieldTypeCheckbox SignInFieldType = "checkbox"
	SignInFieldTypeSelect   SignInFieldType = "select"
)

var (
	// errFieldUnknown is a path that is no property of the user schema.
	errFieldUnknown = errors.New("not a property in the user schema")
	// errFieldNotScalar is a path to an object or an array. An object is
	// collected one leaf at a time through its dotted path
	// (`address.street`); an array has no input to draw.
	errFieldNotScalar = errors.New("not a scalar property, name a nested leaf instead")
)

// newSignInField builds the field for the property at path. Returns
// [errFieldUnknown] when the path does not resolve, [errFieldNotScalar] when it
// lands on an object or array, and [ErrSchemaTypeUnsupported] when the JSON
// `type` keyword is an ambiguous union.
func newSignInField(root SchemaReader, path, identifier string) (SignInField, error) {
	prop, required, err := walkUserProperty(root, path)
	if err != nil {
		return SignInField{}, err
	}
	fieldType, err := fieldTypeOf(prop)
	if err != nil {
		return SignInField{}, fmt.Errorf("%q: %w", path, err)
	}
	field := SignInField{Name: path, Type: fieldType, Required: required, Unique: DeriveUnique(prop), Validation: fieldRulesOf(prop)}
	if path == identifier {
		field.Autocomplete = AutocompleteUsername
	}
	return field, nil
}

// walkUserProperty resolves a dotted path against the user schema, descending
// one `properties` level per segment, and reports whether every segment is
// listed in its own level's `required`. A missing segment, or an intermediate
// one that holds no `properties`, yields [errFieldUnknown].
func walkUserProperty(root SchemaReader, path string) (SchemaReader, bool, error) {
	parent, required := root, true
	for _, segment := range AttributeKey(path).Nodes() {
		prop, ok := parent.Property(segment)
		if !ok {
			return SchemaReader{}, false, fmt.Errorf("%q: %w", path, errFieldUnknown)
		}
		if !parent.Requires(segment) {
			required = false
		}
		parent = prop
	}
	return parent, required, nil
}

// fieldTypeOf maps a property's `enum`, `format` and JSON `type` keywords to an
// input kind. A closed `enum` surfaces as `select`, `type: boolean` as
// `checkbox`, `type: integer` as `number`.
func fieldTypeOf(prop SchemaReader) (SignInFieldType, error) {
	jsonType, err := prop.JSONType()
	if err != nil {
		return "", err
	}
	// A property carrying `properties` is an object, and one carrying
	// `items` is an array, even when it omits the `type` keyword, which
	// would otherwise fall through to text and store a string where the
	// author declared a composite.
	if jsonType == "object" || jsonType == "array" || prop.HasProperties() || prop.HasItems() {
		return "", errFieldNotScalar
	}
	if len(prop.StringEnum()) > 0 {
		return SignInFieldTypeSelect, nil
	}
	switch prop.String("format") {
	case "email":
		return SignInFieldTypeEmail, nil
	case "uri":
		return SignInFieldTypeURL, nil
	case "date":
		return SignInFieldTypeDate, nil
	case "date-time":
		return SignInFieldTypeDateTime, nil
	}
	switch jsonType {
	case "boolean":
		return SignInFieldTypeCheckbox, nil
	case "integer", "number":
		return SignInFieldTypeNumber, nil
	}
	return SignInFieldTypeText, nil
}

// DeriveUnique returns the uniqueness scope the property's x-unique
// annotation declares.
func DeriveUnique(prop SchemaReader) AttributeUniqueness {
	return UniqueScopeOf(prop.String(SchemaAnnotationUnique))
}

func fieldRulesOf(prop SchemaReader) *SignInFieldValidation {
	v := SignInFieldValidation{
		Format:    prop.String("format"),
		MinLength: prop.Int("minLength"),
		MaxLength: prop.Int("maxLength"),
		Enum:      prop.StringEnum(),
	}
	if c, ok := prop.Const(); ok {
		v.Const = c
	}
	if v.Format == "" && v.MinLength == 0 && v.MaxLength == 0 && len(v.Enum) == 0 && v.Const == nil {
		return nil
	}
	return &v
}

// IdentifierField is the attribute a person of this schema signs in with. ok is
// false when the schema designates none.
func IdentifierField(schema *jsonschema.Schema) (field SignInField, ok bool, err error) {
	root := NewSchemaReader(schema)
	identifier := root.String(SchemaAnnotationIdentifier)
	if identifier == "" {
		return SignInField{}, false, nil
	}
	field, err = newSignInField(root, identifier, identifier)
	if err != nil {
		return SignInField{}, false, fmt.Errorf("identifier field: %w", err)
	}
	field.Required = true
	return field, true, nil
}
