//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func createJSONSchemaWithKind(t *testing.T, stmts service.AllStatements, projectID, url string, kind domain.JSONSchemaKind) {
	t.Helper()
	require.NoError(t, stmts.CreateJSONSchema(t.Context(), &domain.JSONSchema{
		ProjectID:  projectID,
		RevisionID: url,
		Kind:       kind,
		Schema:     []byte(`{"type":"object"}`),
	}))
	t.Cleanup(func() { _ = stmts.DeleteJSONSchemaRevision(context.Background(), projectID, url) })
}

// createJSONSchemaRevision writes one revision of objectType and returns it with
// the created_at the dialect assigned.
func createJSONSchemaRevision(t *testing.T, stmts service.AllStatements, projectID, url string, objectType *string) *domain.JSONSchema {
	t.Helper()
	schema := &domain.JSONSchema{
		ProjectID:  projectID,
		RevisionID: url,
		ObjectType: objectType,
		Kind:       domain.JSONSchemaKindUserSchema,
		Schema:     []byte(`{"type":"object"}`),
	}
	require.NoError(t, stmts.CreateJSONSchema(t.Context(), schema))
	t.Cleanup(func() { _ = stmts.DeleteJSONSchemaRevision(context.Background(), projectID, schema.RevisionID) })
	return schema
}

func listJSONSchemaURLs(t *testing.T, stmts service.AllStatements, projectID string, opts service.JSONSchemaQueryOptions) []string {
	t.Helper()
	result, err := stmts.ListJSONSchemas(unfilteredListCtx(t), &database.ListOptions[domain.JSONSchemaField]{
		Filter: database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
	}, opts)
	require.NoError(t, err)
	urls := make([]string, 0, len(result.Items))
	for _, item := range result.Items {
		urls = append(urls, item.RevisionID)
	}
	slices.Sort(urls)
	return urls
}

func TestJSONSchemaStatements_KindRoundTrips(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		suffix := uniqueSuffix(t)

		url := "https://example.com/schemas/kind-" + suffix
		createJSONSchemaWithKind(t, d.stmts, projectID, url, domain.JSONSchemaKindUserSchema)

		got, err := d.stmts.GetJSONSchemaRevision(t.Context(), projectID, url)
		require.NoError(t, err)
		assert.Equal(t, domain.JSONSchemaKindUserSchema, got.Kind)
	})
}

func TestJSONSchemaStatements_ListFilterByKind(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		suffix := uniqueSuffix(t)

		wanted := "https://example.com/schemas/wanted-" + suffix
		createJSONSchemaWithKind(t, d.stmts, projectID, wanted, domain.JSONSchemaKindUserSchema)
		// Schemas persisted without their document being parsed (#812) land here.
		createJSONSchemaWithKind(t, d.stmts, projectID, "https://example.com/schemas/unknown-"+suffix, domain.JSONSchemaKindUnknown)

		result, err := d.stmts.ListJSONSchemas(unfilteredListCtx(t), &database.ListOptions[domain.JSONSchemaField]{
			Filter: database.And(
				database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
				database.Equal(database.Col(domain.JSONSchemaFieldKind), domain.JSONSchemaKindUserSchema.String()),
			),
		}, service.JSONSchemaQueryOptions{})
		require.NoError(t, err)

		urls := make([]string, 0, len(result.Items))
		for _, item := range result.Items {
			urls = append(urls, item.RevisionID)
		}
		// An unparsed schema is excluded.
		assert.Equal(t, []string{wanted}, urls)
	})
}

func TestJSONSchemaStatements_ListLatestRevisionPerObjectType(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		base := "https://example.com/schemas/" + suffix + "-"

		consumer := "consumer-" + suffix
		business := "business-" + suffix

		// Written in order, so each revision is newer than the one before it.
		consumerV1 := createJSONSchemaRevision(t, d.stmts, projectID, base+"consumer-v1", &consumer)
		consumerV2 := createJSONSchemaRevision(t, d.stmts, projectID, base+"consumer-v2", &consumer)
		businessV1 := createJSONSchemaRevision(t, d.stmts, projectID, base+"business-v1", &business)
		// #812 keeps producing rows without an object type. They are revisions of
		// nothing, so latest mode must pass them through rather than group them.
		orphan := createJSONSchemaRevision(t, d.stmts, projectID, base+"orphan", nil)

		require.True(t, consumerV1.CreatedAt.Before(consumerV2.CreatedAt),
			"revisions of one object type must not share a created_at")

		all := listJSONSchemaURLs(t, d.stmts, projectID, service.JSONSchemaQueryOptions{})
		assert.Equal(t, []string{businessV1.RevisionID, consumerV1.RevisionID, consumerV2.RevisionID, orphan.RevisionID}, all)

		latest := listJSONSchemaURLs(t, d.stmts, projectID, service.JSONSchemaQueryOptions{
			LatestRevision: true,
		})
		assert.Equal(t, []string{businessV1.RevisionID, consumerV2.RevisionID, orphan.RevisionID}, latest)
	})
}

// A row with no object_type is a revision of nothing, so any number of them may
// coexist. Spanner needs NULL_FILTERED on the unique index to agree; Postgres
// and SQLite treat NULLs as distinct on their own.
func TestJSONSchemaStatements_NullObjectTypesDoNotCollide(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		suffix := uniqueSuffix(t)

		for i := range 3 {
			createJSONSchemaRevision(t, d.stmts, projectID,
				"https://example.com/schemas/"+suffix+"-null-"+string(rune('a'+i)), nil)
		}

		assert.Len(t, listJSONSchemaURLs(t, d.stmts, projectID, service.JSONSchemaQueryOptions{}), 3)
	})
}

// Latest mode reads created_at as a total order within an object type, so two
// revisions sharing one has no determinate answer. The unique index rejects the
// second write instead of letting the ambiguity reach a reader.
func TestJSONSchemaStatements_RejectsTiedRevisionTimestamps(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		objectType := "tied-" + suffix
		tiedAt := time.Now().UTC().Truncate(time.Microsecond)

		first := "https://example.com/schemas/" + suffix + "-first"
		require.NoError(t, d.insertJSONSchemaAt(t.Context(), projectID, first, &objectType, tiedAt))
		t.Cleanup(func() { _ = d.stmts.DeleteJSONSchemaRevision(context.Background(), projectID, first) })

		second := "https://example.com/schemas/" + suffix + "-second"
		err := d.insertJSONSchemaAt(t.Context(), projectID, second, &objectType, tiedAt)
		assert.ErrorIs(t, err, new(database.UniqueError))

		// A different object type at the same instant is a different schema and
		// stays allowed.
		otherType := "untied-" + suffix
		other := "https://example.com/schemas/" + suffix + "-other"
		require.NoError(t, d.insertJSONSchemaAt(t.Context(), projectID, other, &otherType, tiedAt))
		t.Cleanup(func() { _ = d.stmts.DeleteJSONSchemaRevision(context.Background(), projectID, other) })
	})
}

// A revision is in use while any user of its project is on it. Another
// project's users never count, even on a schema with the same url, and the
// flag stays unset unless asked for.
func TestJSONSchemaStatements_ListInUse(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		otherProjectID := ensureProject(t, d.stmts)
		base := "https://example.com/schemas/" + uniqueSuffix(t) + "-"
		used, unused := base+"used", base+"unused"

		createJSONSchemaRevision(t, d.stmts, projectID, used, nil)
		createJSONSchemaRevision(t, d.stmts, projectID, unused, nil)
		createJSONSchemaRevision(t, d.stmts, otherProjectID, unused, nil)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, used, "user_in_use", "in-use@example.com", "In Use")))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, otherProjectID, unused, "user_other_project", "other@example.com", "Other")))

		inUse := func(t *testing.T, opts service.JSONSchemaQueryOptions) map[string]*bool {
			t.Helper()
			result, err := d.stmts.ListJSONSchemas(unfilteredListCtx(t), &database.ListOptions[domain.JSONSchemaField]{
				Filter: database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
			}, opts)
			require.NoError(t, err)
			byURL := make(map[string]*bool, len(result.Items))
			for _, item := range result.Items {
				byURL[item.RevisionID] = item.InUse
			}
			return byURL
		}

		assert.Equal(t, map[string]*bool{used: new(true), unused: new(false)},
			inUse(t, service.JSONSchemaQueryOptions{IncludeInUse: true}))
		assert.Equal(t, map[string]*bool{used: nil, unused: nil},
			inUse(t, service.JSONSchemaQueryOptions{}))
	})
}

func TestJSONSchemaStatements_ListUserSchemaRevisionIDs(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureProject(t, d.stmts)
		base := "https://example.com/schemas/" + uniqueSuffix(t) + "-"

		v1 := base + "human-v1"
		v2 := base + "human-v2"
		staff := base + "staff-v1"
		untyped := base + "untyped"

		createJSONSchemaRevision(t, d.stmts, projectID, v1, new("human-user"))
		createJSONSchemaRevision(t, d.stmts, projectID, v2, new("human-user"))
		createJSONSchemaRevision(t, d.stmts, projectID, staff, new("staff-user"))
		createJSONSchemaRevision(t, d.stmts, projectID, untyped, nil)

		urls, err := d.stmts.ListUserSchemaRevisionIDs(ctx, projectID, v2)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{v1, v2}, urls)

		urls, err = d.stmts.ListUserSchemaRevisionIDs(ctx, projectID, staff)
		require.NoError(t, err)
		assert.Equal(t, []string{staff}, urls)

		// A schema without an object type is a schema of its own.
		urls, err = d.stmts.ListUserSchemaRevisionIDs(ctx, projectID, untyped)
		require.NoError(t, err)
		assert.Equal(t, []string{untyped}, urls)

		_, err = d.stmts.ListUserSchemaRevisionIDs(ctx, projectID, base+"missing")
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}
