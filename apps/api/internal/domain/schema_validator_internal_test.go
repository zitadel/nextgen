package domain

import (
	"encoding/json"
	"testing"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReportEveryItem_StopsOnceTheFailuresAreTooMany(t *testing.T) {
	t.Parallel()
	var schema jsonschema.Schema
	require.NoError(t, json.Unmarshal([]byte(`{"items": {"type": "string"}}`), &schema))
	reportEveryItem(&schema, make(map[*jsonschema.Schema]bool))

	err := schema.Validate(make([]any, 5*maxAttributeFailures))
	assert.Len(t, ValidationFailures(err), maxAttributeFailures+1)
}
