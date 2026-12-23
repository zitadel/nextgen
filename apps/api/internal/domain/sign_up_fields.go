package domain

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/ianlancetaylor/jsonschema/types"
)

// SignUpFields are the attributes a sign-up asks for: the ones the user schema
// lists under [SchemaAnnotationSignUp], in that order, then every required one
// the list leaves out, the identifier first.
//
// A required attribute that is a list or an object has no input to draw, so it
// is no field; a sign-up that sends it still creates the account.
func SignUpFields(schema *jsonschema.Schema) ([]FlowField, error) {
	root := NewSchemaReader(schema)
	identifier := root.String(SchemaAnnotationIdentifier)
	paths := root.signUpPaths()

	// Asking for one part of an optional object creates the object, and with it
	// whatever else the object requires.
	created := map[string]struct{}{}
	for _, path := range paths {
		var node AttributeKey
		for _, name := range AttributeKey(path).Nodes() {
			node = node.AppendNode(name)
			created[string(node)] = struct{}{}
		}
	}
	var missing []string
	for path := range root.RequiredPaths(created) {
		if !slices.Contains(paths, path) {
			missing = append(missing, path)
		}
	}
	slices.SortFunc(missing, func(a, b string) int {
		if a == identifier {
			return -1
		}
		if b == identifier {
			return 1
		}
		return cmp.Compare(a, b)
	})

	var fields []FlowField
	for _, path := range append(paths, missing...) {
		field, err := resolveUserPropertyField(root, Field(path), "sign_up", identifier)
		if errors.Is(err, ErrFlowFieldNotScalar) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("sign-up field %q: %w", path, err)
		}
		field.Required = field.Required || slices.Contains(missing, path)
		field.Autocomplete = AutocompleteForField(field, FlowDefinitionPurposeRegister)
		fields = append(fields, field)
	}
	return fields, nil
}

// IdentifierField is the attribute a person of this schema signs in with. ok is
// false when the schema designates none.
func IdentifierField(schema *jsonschema.Schema) (field FlowField, ok bool, err error) {
	root := NewSchemaReader(schema)
	identifier := root.String(SchemaAnnotationIdentifier)
	if identifier == "" {
		return FlowField{}, false, nil
	}
	field, err = resolveUserPropertyField(root, Field(identifier), "sign_in", identifier)
	if err != nil {
		return FlowField{}, false, fmt.Errorf("identifier field %q: %w", identifier, err)
	}
	field.Required = true
	field.Autocomplete = AutocompleteForField(field, FlowDefinitionPurposeLogin)
	return field, true, nil
}

// signUpPaths reads [SchemaAnnotationSignUp].
func (r SchemaReader) signUpPaths() []string {
	v, ok := r.Schema.LookupKeyword(SchemaAnnotationSignUp)
	if !ok {
		return nil
	}
	part, ok := v.(types.PartAny)
	if !ok {
		return nil
	}
	entries, _ := part.V.([]any)
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if path, ok := entry.(string); ok {
			paths = append(paths, path)
		}
	}
	return paths
}
