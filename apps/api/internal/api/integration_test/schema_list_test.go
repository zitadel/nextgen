//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// GET /schemas pages with a cursor (#924): a page-token walk covers every
// schema exactly once, each page but the last carries a token, the final
// page carries none even when it is full (#849), and a malformed token is
// rejected rather than silently ignored.
func TestListSchemasPagination(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	const objectType = "list-schemas-pagination"
	for i := range 3 {
		doc := fmt.Sprintf(`{
			"title": "schema %d",
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"objectType": %q,
			"metaSchema": "%s/user-schema.json",
			"kind": "user-schema",
			"type": "object",
			"x-auth-methods": {
				"passkey": { "enabled": true }
			},
			"properties": {
				"prop%d": { "type": "string" }
			}
		}`, i, fmt.Sprintf("%s-%d", objectType, i), helpers.BuiltinSchemaBaseURL, i)
		sch := api.UserSchema{}
		require.NoError(t, sch.UnmarshalJSON([]byte(doc)))
		resp, err := client.PublishSchema(
			t.Context(),
			api.PublishSchemaReq{Type: api.UserSchemaPublishSchemaReq, UserSchema: sch},
			api.PublishSchemaParams{ProjectID: api.ProjectID(project.ID)},
		)
		require.NoError(t, err)
		require.IsType(t, &api.Schema{}, resp, helpers.MustMarshal(t, resp))
	}

	listSchemas := func(t *testing.T, params api.ListSchemasParams) *api.ListSchemasResponse {
		t.Helper()
		params.ProjectID = api.ProjectID(project.ID)
		res, err := client.ListSchemas(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.ListSchemasResponse{}, res, helpers.MustMarshal(t, res))
		return res.(*api.ListSchemasResponse)
	}

	// The whole result fits in one page, so no cursor is emitted.
	full := listSchemas(t, api.ListSchemasParams{ProjectID: api.ProjectID(project.ID)})
	require.GreaterOrEqual(t, len(full.Schemas), 3)
	assert.False(t, full.NextPageToken.IsSet(), "the whole result fits in one page")
	wantIDs := make([]string, 0, len(full.Schemas))
	for _, item := range full.Schemas {
		wantIDs = append(wantIDs, item.ID)
	}

	// A limit-1 walk visits the same rows in the same order, exactly once. Each
	// page but the last carries a cursor; the final page has none, because
	// look-ahead sees no further row (#849) — there is no trailing empty page.
	var gotIDs []string
	var pageToken api.OptPageToken
	for range len(wantIDs) {
		page := listSchemas(t, api.ListSchemasParams{
			ProjectID: api.ProjectID(project.ID),
			Limit:     api.NewOptLimit(1),
			PageToken: pageToken,
		})
		require.Len(t, page.Schemas, 1)
		gotIDs = append(gotIDs, page.Schemas[0].ID)
		token, ok := page.NextPageToken.Get()
		if len(gotIDs) == len(wantIDs) {
			assert.False(t, ok, "the final page carries no cursor")
			break
		}
		require.True(t, ok, "a non-final full page carries a cursor")
		pageToken = api.NewOptPageToken(token)
	}
	assert.Equal(t, wantIDs, gotIDs, "paging must cover the list in order, each row exactly once")

	// A token the server never minted is rejected, not ignored.
	t.Run("malformed page token", func(t *testing.T) {
		res, err := client.ListSchemas(t.Context(), api.ListSchemasParams{
			ProjectID: api.ProjectID(project.ID),
			PageToken: api.NewOptPageToken("not-a-cursor"),
		})
		require.NoError(t, err)
		require.IsType(t, &api.BadRequestResponse{}, res, helpers.MustMarshal(t, res))
		errRes := res.(*api.BadRequestResponse)
		assert.Equal(t, api.BadRequestResponseType(domain.ErrRequestInvalid().Code), errRes.Type)
	})
}

// A schema keeps its id across revisions: the list answers it once at its
// newest revision, and its revisions are listed and read on their own routes.
func TestSchemaRevisionRoutes(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	projectID := api.ProjectID(project.ID)

	publish := func(t *testing.T, title, objectType string) *api.Schema {
		t.Helper()
		doc := fmt.Sprintf(`{
			"title": %q,
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"objectType": %q,
			"metaSchema": "%s/user-schema.json",
			"kind": "user-schema",
			"type": "object",
			"x-auth-methods": {
				"passkey": { "enabled": true }
			},
			"properties": {
				"givenName": { "type": "string" }
			}
		}`, title, objectType, helpers.BuiltinSchemaBaseURL)
		sch := api.UserSchema{}
		require.NoError(t, sch.UnmarshalJSON([]byte(doc)))
		resp, err := client.PublishSchema(
			t.Context(),
			api.PublishSchemaReq{Type: api.UserSchemaPublishSchemaReq, UserSchema: sch},
			api.PublishSchemaParams{ProjectID: projectID},
		)
		require.NoError(t, err)
		require.IsType(t, &api.Schema{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.Schema)
	}

	const (
		consumer = "schema-revisions-consumer"
		business = "schema-revisions-business"
	)
	consumerV1 := publish(t, "consumer v1", consumer)
	consumerV2 := publish(t, "consumer v2", consumer)
	businessV1 := publish(t, "business v1", business)
	// A document fetched by URL is stored unparsed (#812), so its row carries
	// no object type whatever the document declares: a schema of its own.
	orphanRow := &domain.JSONSchema{
		ProjectID: project.ID,
		Kind:      domain.JSONSchemaKindUnknown,
		Schema: []byte(fmt.Sprintf(`{
			"title": "no object type",
			"objectType": "schema-revisions-orphan",
			"metaSchema": "%s/user-schema.json",
			"kind": "user-schema",
			"x-auth-methods": {"passkey": {"enabled": true}}
		}`, helpers.BuiltinSchemaBaseURL)),
	}
	require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateJSONSchema(t.Context(), orphanRow))

	t.Run("a revision keeps the id of its schema", func(t *testing.T) {
		assert.Equal(t, consumerV1.ID, consumerV2.ID)
		assert.NotEqual(t, consumerV1.RevisionID, consumerV2.RevisionID)
		assert.NotEqual(t, consumerV1.ID, businessV1.ID)
	})

	t.Run("get answers the newest revision", func(t *testing.T) {
		res, err := client.GetSchema(t.Context(), api.GetSchemaParams{ProjectID: projectID, SchemaID: consumerV1.ID})
		require.NoError(t, err)
		require.IsType(t, &api.Schema{}, res, helpers.MustMarshal(t, res))
		assert.Equal(t, consumerV2.RevisionID, res.(*api.Schema).RevisionID)
	})

	t.Run("an older revision is read by its revision id", func(t *testing.T) {
		res, err := client.GetSchemaRevision(t.Context(), api.GetSchemaRevisionParams{ProjectID: projectID, RevisionID: consumerV1.RevisionID})
		require.NoError(t, err)
		require.IsType(t, &api.Schema{}, res, helpers.MustMarshal(t, res))
		assert.Equal(t, consumerV1.ID, res.(*api.Schema).ID)
	})

	t.Run("an unknown revision is not found", func(t *testing.T) {
		res, err := client.GetSchemaRevision(t.Context(), api.GetSchemaRevisionParams{ProjectID: projectID, RevisionID: "schrev_unknown"})
		require.NoError(t, err)
		require.IsType(t, &api.SchNotFound{}, res, helpers.MustMarshal(t, res))
	})

	t.Run("the list answers each schema once, a page at a time", func(t *testing.T) {
		revisions := map[string]string{}
		var pageToken api.OptPageToken
		for pages := 0; ; pages++ {
			require.Less(t, pages, 20, "paging did not terminate")
			res, err := client.ListSchemas(t.Context(), api.ListSchemasParams{ProjectID: projectID, Limit: api.NewOptLimit(1), PageToken: pageToken})
			require.NoError(t, err)
			require.IsType(t, &api.ListSchemasResponse{}, res, helpers.MustMarshal(t, res))
			page := res.(*api.ListSchemasResponse)
			for _, item := range page.Schemas {
				assert.NotContains(t, revisions, item.ID, "listed twice")
				revisions[item.ID] = item.RevisionID
			}
			token, ok := page.NextPageToken.Get()
			if !ok {
				break
			}
			pageToken = api.NewOptPageToken(token)
		}
		assert.Equal(t, consumerV2.RevisionID, revisions[consumerV1.ID])
		assert.Equal(t, businessV1.RevisionID, revisions[businessV1.ID])
		assert.Equal(t, orphanRow.RevisionID, revisions[orphanRow.ID])
	})

	t.Run("an object type narrows the list to its schema", func(t *testing.T) {
		res, err := client.ListSchemas(t.Context(), api.ListSchemasParams{ProjectID: projectID, ObjectType: api.NewOptString(consumer)})
		require.NoError(t, err)
		require.IsType(t, &api.ListSchemasResponse{}, res, helpers.MustMarshal(t, res))
		page := res.(*api.ListSchemasResponse)
		require.Len(t, page.Schemas, 1)
		assert.Equal(t, consumerV2.RevisionID, page.Schemas[0].RevisionID)
	})

	t.Run("the revisions are listed newest first", func(t *testing.T) {
		res, err := client.ListSchemaRevisions(t.Context(), api.ListSchemaRevisionsParams{ProjectID: projectID, SchemaID: consumerV1.ID})
		require.NoError(t, err)
		require.IsType(t, &api.ListSchemaRevisionsResponse{}, res, helpers.MustMarshal(t, res))
		var got []string
		for _, item := range res.(*api.ListSchemaRevisionsResponse).Revisions {
			got = append(got, item.RevisionID)
		}
		assert.Equal(t, []string{consumerV2.RevisionID, consumerV1.RevisionID}, got)
	})

	t.Run("the revisions say whether a user is on them", func(t *testing.T) {
		businessV2 := publish(t, "business v2", business)
		email, err := domain.NewCreateAttribute("email", helpers.RandString(8)+"@example.com", domain.AttributeUniquenessProject)
		require.NoError(t, err)
		require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
			ProjectID:  project.ID,
			SchemaURL:  businessV1.RevisionID,
			ID:         "user_" + helpers.RandString(8),
			Attributes: domain.CreateAttributes{*email},
		}))

		res, err := client.ListSchemaRevisions(t.Context(), api.ListSchemaRevisionsParams{
			ProjectID: projectID,
			SchemaID:  businessV1.ID,
			Expand:    []api.SchemaExpand{api.SchemaExpandInUse},
		})
		require.NoError(t, err)
		require.IsType(t, &api.ListSchemaRevisionsResponse{}, res, helpers.MustMarshal(t, res))
		inUse := map[string]api.OptBool{}
		for _, revision := range res.(*api.ListSchemaRevisionsResponse).Revisions {
			inUse[revision.RevisionID] = revision.Metadata.InUse
		}
		assert.Equal(t, map[string]api.OptBool{
			businessV1.RevisionID: api.NewOptBool(true),
			businessV2.RevisionID: api.NewOptBool(false),
		}, inUse)
	})

	t.Run("the revisions of an unknown schema are not found", func(t *testing.T) {
		res, err := client.ListSchemaRevisions(t.Context(), api.ListSchemaRevisionsParams{ProjectID: projectID, SchemaID: "sch_unknown"})
		require.NoError(t, err)
		require.IsType(t, &api.SchNotFound{}, res, helpers.MustMarshal(t, res))
	})
}
