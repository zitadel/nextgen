package api

import (
	"encoding/json"
	"strings"
	"sync"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
)

// bodyDiscriminators names, for each operation, the places in its JSON
// request body where a oneOf picks its variant by a discriminator: the dotted
// path of the object, as bodyFieldPaths spells it, and the property read
// there. ogen refuses an object whose discriminator is missing or unknown
// without naming the property ("unable to detect sum type variant"), so the
// document says which one it was. Read from the embedded document the first
// time a body fails that way; a document that will not read names nothing,
// and the refusal stays a 400 without the field.
var bodyDiscriminators = sync.OnceValue(func() map[string]map[string]string {
	var document struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]any `json:"schemas"`
		} `json:"components"`
	}
	if err := json.NewDecoder(openapibundled.Reader()).Decode(&document); err != nil {
		return nil
	}
	found := map[string]map[string]string{}
	for _, item := range document.Paths {
		for _, raw := range item {
			var operation struct {
				OperationID string `json:"operationId"`
				RequestBody struct {
					Content map[string]struct {
						Schema any `json:"schema"`
					} `json:"content"`
				} `json:"requestBody"`
			}
			if json.Unmarshal(raw, &operation) != nil || operation.OperationID == "" {
				continue
			}
			media, ok := operation.RequestBody.Content["application/json"]
			if !ok {
				continue
			}
			walker := discriminatorWalker{components: document.Components.Schemas, found: map[string]string{}, seen: map[string]bool{}}
			walker.walk(media.Schema, nil)
			if len(walker.found) > 0 {
				found[operation.OperationID] = walker.found
			}
		}
	}
	return found
})

// maxDiscriminatorDepth bounds how deep discriminatorWalker follows a body's
// properties: deeper than any body the spec declares nests.
const maxDiscriminatorDepth = 16

type discriminatorWalker struct {
	components map[string]any
	found      map[string]string
	// seen holds the component schemas met at a path, which is what ends a
	// schema that refers to itself.
	seen map[string]bool
}

// walk records the discriminator of node and of every schema below it. A
// list's items sit at the list's own path, as ogen names their fields; the
// branches of allOf, oneOf and anyOf at the path of the object they make.
func (w discriminatorWalker) walk(node any, path []string) {
	if len(path) > maxDiscriminatorDepth {
		return
	}
	schema, ok := node.(map[string]any)
	if !ok {
		return
	}
	at := strings.Join(path, ".")
	if ref, ok := schema["$ref"].(string); ok {
		name, ok := strings.CutPrefix(ref, "#/components/schemas/")
		if !ok || w.seen[name+"@"+at] {
			return
		}
		w.seen[name+"@"+at] = true
		w.walk(w.components[name], path)
		return
	}
	if discriminator, ok := schema["discriminator"].(map[string]any); ok {
		if property, ok := discriminator["propertyName"].(string); ok && property != "" {
			w.found[at] = property
		}
	}
	for _, keyword := range []string{"allOf", "oneOf", "anyOf"} {
		branches, _ := schema[keyword].([]any)
		for _, branch := range branches {
			w.walk(branch, path)
		}
	}
	if items, ok := schema["items"]; ok {
		w.walk(items, path)
	}
	properties, _ := schema["properties"].(map[string]any)
	for name, property := range properties {
		w.walk(property, append(path[:len(path):len(path)], name))
	}
}
