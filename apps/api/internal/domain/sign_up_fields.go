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
func SignUpFields(schema *jsonschema.Schema) ([]SignInField, error) {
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

	var fields []SignInField
	for _, path := range append(paths, missing...) {
		field, err := newSignInField(root, path, identifier)
		if errors.Is(err, errFieldNotScalar) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("sign-up field: %w", err)
		}
		field.Required = field.Required || slices.Contains(missing, path)
		fields = append(fields, field)
	}
	return fields, nil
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
