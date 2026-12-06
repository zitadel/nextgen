package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestSchemaAuthMethodEnabled(t *testing.T) {
	t.Parallel()

	schema := []byte(`{"x-auth-methods":{"password":{"enabled":true},"passkey":{"enabled":false}}}`)

	assert.True(t, domain.SchemaAuthMethodEnabled(schema, "password"))
	assert.False(t, domain.SchemaAuthMethodEnabled(schema, "passkey"), "a method turned off")
	assert.False(t, domain.SchemaAuthMethodEnabled(schema, "magic_link"), "a method the schema does not mention")
	assert.False(t, domain.SchemaAuthMethodEnabled([]byte(`{}`), "password"), "a schema with no x-auth-methods")
	assert.False(t, domain.SchemaAuthMethodEnabled([]byte(`not json`), "password"), "a schema that cannot be read")
}
