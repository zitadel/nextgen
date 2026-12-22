//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func revisionIDsOf[T any](items []T, revisionID func(T) string) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, revisionID(item))
	}
	return ids
}

// A first publish starts a flow definition; a later one of the same name is
// a revision of it. Get answers the newest revision, a revision read answers
// that one, the list answers each flow definition once, and its revisions
// list newest first.
func TestFlowDefinitionStatements_Revisions(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureProject(t, d.stmts)
		suffix := uniqueSuffix(t)

		v1 := createFlowDefinitionRevision(t, d.stmts, projectID, "", "login-"+suffix)
		v2 := createFlowDefinitionRevision(t, d.stmts, projectID, "", "login-"+suffix)
		other := createFlowDefinitionRevision(t, d.stmts, projectID, "", "register-"+suffix)

		assert.True(t, domain.PrefixFlowDefinition.Matches(v1.ID), v1.ID)
		assert.True(t, domain.PrefixFlowDefinitionRevision.Matches(v1.RevisionID), v1.RevisionID)
		assert.Equal(t, v1.ID, v2.ID, "a revision of the same name joins its flow definition")
		assert.NotEqual(t, v1.RevisionID, v2.RevisionID)
		assert.NotEqual(t, v1.ID, other.ID)

		newest, err := d.stmts.GetFlowDefinition(ctx, projectID, v1.ID)
		require.NoError(t, err)
		assert.Equal(t, v2.RevisionID, newest.RevisionID)
		assert.Equal(t, v1.ID, newest.ID)

		revision, err := d.stmts.GetFlowDefinitionRevision(ctx, projectID, v1.RevisionID)
		require.NoError(t, err)
		assert.Equal(t, v1.ID, revision.ID)

		_, err = d.stmts.GetFlowDefinition(ctx, projectID, v1.RevisionID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "a revision id names no flow definition")

		assert.ElementsMatch(t, []string{v2.RevisionID, other.RevisionID},
			listFlowDefinitionIDs(t, d.stmts, projectID, service.FlowDefinitionQueryOptions{LatestRevision: true}))

		revisions, err := d.stmts.ListFlowDefinitions(unfilteredListCtx(t), &database.ListOptions[domain.FlowDefinitionField]{
			Filter: database.And(
				database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
				database.Equal(database.Col(domain.FlowDefinitionFieldID), v1.ID),
			),
		}, service.FlowDefinitionQueryOptions{})
		require.NoError(t, err)
		assert.Equal(t, []string{v2.RevisionID, v1.RevisionID},
			revisionIDsOf(revisions.Items, func(def *domain.FlowDefinition) string { return def.RevisionID }))
	})
}

func TestJSONSchemaStatements_Revisions(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureProject(t, d.stmts)
		objectType := "human-" + uniqueSuffix(t)

		v1 := createJSONSchemaRevision(t, d.stmts, projectID, "", &objectType)
		v2 := createJSONSchemaRevision(t, d.stmts, projectID, "https://example.com/schemas/"+objectType+"-v2", &objectType)
		lone := createJSONSchemaRevision(t, d.stmts, projectID, "", nil)
		lone2 := createJSONSchemaRevision(t, d.stmts, projectID, "", nil)

		assert.True(t, domain.PrefixJSONSchema.Matches(v1.ID), v1.ID)
		assert.True(t, domain.PrefixJSONSchemaRevision.Matches(v1.RevisionID), v1.RevisionID)
		assert.Equal(t, v1.ID, v2.ID, "a revision of the same object type joins its schema")
		assert.NotEqual(t, lone.ID, lone2.ID, "a schema without an object type is a schema of its own")

		newest, err := d.stmts.GetJSONSchema(ctx, projectID, v1.ID)
		require.NoError(t, err)
		assert.Equal(t, v2.RevisionID, newest.RevisionID)

		revision, err := d.stmts.GetJSONSchemaRevision(ctx, projectID, v1.RevisionID)
		require.NoError(t, err)
		assert.Equal(t, v1.ID, revision.ID)

		latest, err := d.stmts.ListJSONSchemas(unfilteredListCtx(t), &database.ListOptions[domain.JSONSchemaField]{
			Filter: database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
		}, service.JSONSchemaQueryOptions{LatestRevision: true})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{v2.RevisionID, lone.RevisionID, lone2.RevisionID},
			revisionIDsOf(latest.Items, func(schema *domain.JSONSchema) string { return schema.RevisionID }))

		revisions, err := d.stmts.ListJSONSchemas(unfilteredListCtx(t), &database.ListOptions[domain.JSONSchemaField]{
			Filter: database.And(
				database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
				database.Equal(database.Col(domain.JSONSchemaFieldID), v1.ID),
			),
			Pagination: database.Page[domain.JSONSchemaField]{OrderBy: database.OrderBy[domain.JSONSchemaField]{
				Columns:   []database.Column[domain.JSONSchemaField]{database.Col(domain.JSONSchemaFieldCreatedAt)},
				Direction: database.OrderDesc,
			}},
		}, service.JSONSchemaQueryOptions{})
		require.NoError(t, err)
		assert.Equal(t, []string{v2.RevisionID, v1.RevisionID},
			revisionIDsOf(revisions.Items, func(schema *domain.JSONSchema) string { return schema.RevisionID }))
	})
}

func TestBrandingStatements_Revisions(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureProject(t, d.stmts)
		otherProjectID := ensureProject(t, d.stmts)

		v1 := sampleBranding(projectID, "")
		require.NoError(t, d.stmts.CreateBranding(ctx, v1))
		v2 := sampleBranding(projectID, "")
		require.NoError(t, d.stmts.CreateBranding(ctx, v2))
		other := sampleBranding(otherProjectID, "")
		require.NoError(t, d.stmts.CreateBranding(ctx, other))

		assert.True(t, domain.PrefixBranding.Matches(v1.ID), v1.ID)
		assert.Equal(t, v1.ID, v2.ID, "a project has one branding")
		assert.NotEqual(t, v1.ID, other.ID)

		newest, err := d.stmts.GetBranding(ctx, projectID, v1.ID)
		require.NoError(t, err)
		assert.Equal(t, v2.RevisionID, newest.RevisionID)

		revision, err := d.stmts.GetBrandingRevision(ctx, projectID, v1.RevisionID)
		require.NoError(t, err)
		assert.Equal(t, v1.ID, revision.ID)

		_, err = d.stmts.GetBranding(ctx, otherProjectID, v1.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))

		revisions, err := d.stmts.ListBrandings(unfilteredListCtx(t), &database.ListOptions[domain.BrandingField]{
			Filter: database.And(
				database.Equal(database.Col(domain.BrandingFieldProjectID), projectID),
				database.Equal(database.Col(domain.BrandingFieldID), v1.ID),
			),
			Pagination: database.Page[domain.BrandingField]{OrderBy: branding.NewestFirst()},
		})
		require.NoError(t, err)
		assert.Equal(t, []string{v2.RevisionID, v1.RevisionID},
			revisionIDsOf(revisions.Items, func(b *domain.Branding) string { return b.RevisionID }))
	})
}

// Revisions of one branding are ordered by created_at, so two sharing one
// have no determinate newest. The unique index rejects the second write.
func TestBrandingStatements_RejectsTiedRevisionTimestamps(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		otherProjectID := ensureProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		tiedAt := time.Now().UTC().Truncate(time.Microsecond)

		require.NoError(t, d.insertBrandingAt(t.Context(), projectID, "brndrev_"+suffix+"_first", tiedAt))
		err := d.insertBrandingAt(t.Context(), projectID, "brndrev_"+suffix+"_second", tiedAt)
		assert.ErrorIs(t, err, new(database.UniqueError))

		// Another project's branding at the same instant is another history.
		require.NoError(t, d.insertBrandingAt(t.Context(), otherProjectID, "brndrev_"+suffix+"_other", tiedAt))
	})
}

// Deleting one of two revisions keeps the resource; deleting the last frees
// its handle, so the next publish starts another resource.
func TestRevisionStatements_DeletingTheLastRevisionFreesTheHandle(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureProject(t, d.stmts)
		handle := "freed-" + uniqueSuffix(t)

		t.Run("flow definition", func(t *testing.T) {
			v1 := createFlowDefinitionRevision(t, d.stmts, projectID, "", handle)
			v2 := createFlowDefinitionRevision(t, d.stmts, projectID, "", handle)
			require.NoError(t, d.stmts.DeleteFlowDefinitionRevision(ctx, projectID, v2.RevisionID))
			v3 := createFlowDefinitionRevision(t, d.stmts, projectID, "", handle)
			assert.Equal(t, v1.ID, v3.ID)

			require.NoError(t, d.stmts.DeleteFlowDefinitionRevision(ctx, projectID, v1.RevisionID))
			require.NoError(t, d.stmts.DeleteFlowDefinitionRevision(ctx, projectID, v3.RevisionID))
			assert.NotEqual(t, v1.ID, createFlowDefinitionRevision(t, d.stmts, projectID, "", handle).ID)
		})
		t.Run("schema", func(t *testing.T) {
			v1 := createJSONSchemaRevision(t, d.stmts, projectID, "", &handle)
			v2 := createJSONSchemaRevision(t, d.stmts, projectID, "", &handle)
			require.NoError(t, d.stmts.DeleteJSONSchemaRevision(ctx, projectID, v2.RevisionID))
			v3 := createJSONSchemaRevision(t, d.stmts, projectID, "", &handle)
			assert.Equal(t, v1.ID, v3.ID)

			require.NoError(t, d.stmts.DeleteJSONSchemaRevision(ctx, projectID, v1.RevisionID))
			require.NoError(t, d.stmts.DeleteJSONSchemaRevision(ctx, projectID, v3.RevisionID))
			assert.NotEqual(t, v1.ID, createJSONSchemaRevision(t, d.stmts, projectID, "", &handle).ID)
		})
	})
}

// TestRevisionStatements_ConcurrentFirstPublishJoinsOneResource holds the
// first publish of a handle open while a second one runs: the second must
// join the first's resource, not mint one of its own.
func TestRevisionStatements_ConcurrentFirstPublishJoinsOneResource(t *testing.T) {
	type publish func(ctx context.Context, stmts service.AllStatements) (resourceID func() string, err error)
	cases := map[string]func(projectID string) (first, second publish){
		"flow definition": func(projectID string) (publish, publish) {
			name := "concurrent-" + uniqueSuffix(t)
			create := func() publish {
				def := sampleFlowDefinition(projectID, "", name)
				return func(ctx context.Context, stmts service.AllStatements) (func() string, error) {
					return func() string { return def.ID }, stmts.CreateFlowDefinition(ctx, def)
				}
			}
			return create(), create()
		},
		"schema": func(projectID string) (publish, publish) {
			objectType := "concurrent-" + uniqueSuffix(t)
			create := func() publish {
				schema := &domain.JSONSchema{
					ProjectID:  projectID,
					ObjectType: &objectType,
					Kind:       domain.JSONSchemaKindUserSchema,
					Schema:     []byte(`{"type":"object"}`),
				}
				return func(ctx context.Context, stmts service.AllStatements) (func() string, error) {
					return func() string { return schema.ID }, stmts.CreateJSONSchema(ctx, schema)
				}
			}
			return create(), create()
		},
		"branding": func(projectID string) (publish, publish) {
			create := func() publish {
				entity := sampleBranding(projectID, "")
				return func(ctx context.Context, stmts service.AllStatements) (func() string, error) {
					return func() string { return entity.ID }, stmts.CreateBranding(ctx, entity)
				}
			}
			return create(), create()
		},
	}
	for name, kind := range cases {
		t.Run(name, func(t *testing.T) {
			forEachDialect(t, func(t *testing.T, d dialect) {
				first, second := kind(ensureProject(t, d.stmts))

				var once sync.Once
				written := make(chan struct{})
				commit := make(chan struct{})
				release := sync.OnceFunc(func() { close(commit) })
				t.Cleanup(release)
				var firstID func() string
				firstErr := make(chan error, 1)
				go func() {
					firstErr <- d.pool.Transaction(context.Background(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
						id, err := first(ctx, tx.Statements())
						if err != nil {
							return err
						}
						firstID = id
						once.Do(func() { close(written) })
						<-commit
						return nil
					})
				}()
				select {
				case <-written:
				case err := <-firstErr:
					t.Fatalf("the first publish ended before it wrote: %v", err)
				}

				var secondID func() string
				secondErr := make(chan error, 1)
				go func() {
					id, err := second(context.Background(), d.stmts)
					secondID = id
					secondErr <- err
				}()
				time.Sleep(200 * time.Millisecond)
				release()
				require.NoError(t, <-firstErr)
				require.NoError(t, <-secondErr)

				assert.Equal(t, firstID(), secondID())
			})
		})
	}
}
