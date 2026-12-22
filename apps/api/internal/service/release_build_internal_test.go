package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A resource's own refusal goes into the bag, even one that is a server fault
// elsewhere; a failure of the server bubbles, so a Spanner abort, reported as
// unavailable, is retried.
func TestIsBundleResourceFailure(t *testing.T) {
	t.Parallel()

	assert.True(t, isBundleResourceFailure(domain.ErrApplicationInvalid(nil, nil)))
	assert.True(t, isBundleResourceFailure(domain.ErrSchemaFetchFailed("failed to fetch user schema", nil)),
		"a flow whose schema cannot be fetched is the bundle's entry, not a 500")
	assert.False(t, isBundleResourceFailure(domain.ErrInternal(nil)))
	assert.False(t, isBundleResourceFailure(domain.ErrUnavailable()))
	assert.False(t, isBundleResourceFailure(errors.New("raw storage error")))
}

// ValidateRelease reports the first failing schema, so the pin order decides
// which schema a refused build names.
func TestAutoPinReferences_PinsSchemasInHandleOrder(t *testing.T) {
	t.Parallel()

	handles := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	content := domain.ReleaseContent{}
	for _, handle := range handles {
		content.FlowDefinitions = append(content.FlowDefinitions, &domain.FlowDefinition{RevisionID: "flow_" + handle, Name: handle, UserSchema: handle})
	}

	err := new(releaseService).autoPinReferences(t.Context(), latestSchemaStatements{}, "proj_1", &content)
	require.NoError(t, err)

	var pinned []string
	for _, schema := range content.Schemas {
		pinned = append(pinned, *schema.ObjectType)
	}
	assert.Equal(t, handles, pinned)
}

// latestSchemaStatements holds a schema for every object type asked for. Any
// other statement panics on the nil interface.
type latestSchemaStatements struct{ AllStatements }

func (latestSchemaStatements) ListJSONSchemas(_ context.Context, opts *database.ListOptions[domain.JSONSchemaField], _ JSONSchemaQueryOptions) (*database.ListResult[*domain.JSONSchema], error) {
	objectType := opts.Filter.(database.AndFilter[domain.JSONSchemaField]).Filters[1].(*database.CompareFilter[domain.JSONSchemaField]).Terms[0].Value.(string)
	return &database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{{
		RevisionID: "https://example.com/" + objectType,
		ObjectType: &objectType,
		Schema:     []byte(`{}`),
	}}}, nil
}
