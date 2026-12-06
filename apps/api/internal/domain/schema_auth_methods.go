package domain

import (
	"encoding/json"

	"github.com/zitadel/nextgen/internal/maputil"
)

// SchemaAuthMethodEnabled reports whether the user schema document turns the
// named sign-in method on under x-auth-methods. A schema that cannot be read,
// or does not mention the method, has it off.
func SchemaAuthMethodEnabled(schema []byte, method string) bool {
	var doc map[string]any
	if err := json.Unmarshal(schema, &doc); err != nil {
		return false
	}
	enabled, _ := maputil.GetNested[bool](doc, []string{SchemaAnnotationAuthMethods, method, "enabled"})
	return enabled
}
