//go:build postgres_integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	v2database "github.com/zitadel/nextgen/internal/storage/database"
)

func uniqueJSONSchemaIDs(t *testing.T) (projectID, schemaURL string) {
	t.Helper()
	suffix := uniqueSuffix(t)
	return "proj-schema-" + suffix, "https://example.test/schemas/" + suffix + ".json"
}

func ensureJSONSchemaProject(t *testing.T, projectID string) {
	t.Helper()
	project := newTestProject(projectID)
	require.NoError(t, testPool.CreateProject(t.Context(), project))
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })
}

func TestJSONSchemaStatements_CRUD(t *testing.T) {
	projectID, schemaURL := uniqueJSONSchemaIDs(t)
	ensureJSONSchemaProject(t, projectID)

	objectType := "user"
	schema := &domain.JSONSchema{
		ProjectID:  projectID,
		RevisionID: schemaURL,
		ObjectType: &objectType,
		Schema:     []byte(`{"type":"object","properties":{"name":{"type":"string"}},"objectType":"user"}`),
	}
	require.NoError(t, testPool.CreateJSONSchema(t.Context(), schema))
	assert.False(t, schema.CreatedAt.IsZero())
	assert.WithinDuration(t, time.Now(), schema.CreatedAt, 5*time.Second)
	t.Cleanup(func() { _ = testPool.DeleteJSONSchemaRevision(context.Background(), projectID, schemaURL) })

	got, err := testPool.GetJSONSchemaRevision(t.Context(), projectID, schemaURL)
	require.NoError(t, err)
	assert.Equal(t, projectID, got.ProjectID)
	assert.Equal(t, schemaURL, got.RevisionID)
	require.NotNil(t, got.ObjectType)
	assert.Equal(t, objectType, *got.ObjectType)
	assert.Contains(t, string(got.Schema), `"type":"object"`)
	assert.False(t, got.CreatedAt.IsZero())

	listed, err := testPool.ListJSONSchemas(service.WithAuthzListUnrestricted(t.Context()), &v2database.ListOptions[domain.JSONSchemaField]{
		Filter: v2database.Equal(v2database.Col(domain.JSONSchemaFieldProjectID), projectID),
		Pagination: v2database.Page[domain.JSONSchemaField]{
			OrderBy: v2database.OrderBy[domain.JSONSchemaField]{
				Columns:   []v2database.Column[domain.JSONSchemaField]{v2database.Col(domain.JSONSchemaFieldCreatedAt)},
				Direction: v2database.OrderDesc,
			},
		},
	}, service.JSONSchemaQueryOptions{})
	require.NoError(t, err)
	require.Len(t, listed.Items, 1)
	assert.Equal(t, schemaURL, listed.Items[0].RevisionID)

	require.NoError(t, testPool.DeleteJSONSchemaRevision(t.Context(), projectID, schemaURL))

	_, err = testPool.GetJSONSchemaRevision(t.Context(), projectID, schemaURL)
	assert.ErrorIs(t, err, new(v2database.NoRowFoundError))
}

func TestJSONSchemaStatements_Create_EmptyURLAssigned(t *testing.T) {
	projectID, _ := uniqueJSONSchemaIDs(t)
	ensureJSONSchemaProject(t, projectID)

	schema := &domain.JSONSchema{
		ProjectID: projectID,
		Schema:    []byte(`{"type":"object"}`),
	}
	require.NoError(t, testPool.CreateJSONSchema(t.Context(), schema))
	t.Cleanup(func() { _ = testPool.DeleteJSONSchemaRevision(context.Background(), projectID, schema.RevisionID) })

	require.NotEmpty(t, schema.RevisionID)
	assert.True(t, domain.PrefixJSONSchemaRevision.Matches(schema.RevisionID), schema.RevisionID)
	assert.True(t, domain.PrefixJSONSchema.Matches(schema.ID), schema.ID)

	got, err := testPool.GetJSONSchemaRevision(t.Context(), projectID, schema.RevisionID)
	require.NoError(t, err)
	assert.Equal(t, schema.RevisionID, got.RevisionID)
}

func TestJSONSchemaStatements_Get_NotFound(t *testing.T) {
	projectID, schemaURL := uniqueJSONSchemaIDs(t)
	ensureJSONSchemaProject(t, projectID)

	_, err := testPool.GetJSONSchemaRevision(t.Context(), projectID, schemaURL)
	assert.ErrorIs(t, err, new(v2database.NoRowFoundError))
}

func TestJSONSchemaStatements_Create_Duplicate(t *testing.T) {
	projectID, schemaURL := uniqueJSONSchemaIDs(t)
	ensureJSONSchemaProject(t, projectID)

	schema := &domain.JSONSchema{
		ProjectID:  projectID,
		RevisionID: schemaURL,
		Schema:     []byte(`{"type":"object"}`),
	}
	require.NoError(t, testPool.CreateJSONSchema(t.Context(), schema))
	t.Cleanup(func() { _ = testPool.DeleteJSONSchemaRevision(context.Background(), projectID, schemaURL) })

	err := testPool.CreateJSONSchema(t.Context(), &domain.JSONSchema{
		ProjectID:  projectID,
		RevisionID: schemaURL,
		Schema:     []byte(`{"type":"object"}`),
	})
	assert.Error(t, err)
}
