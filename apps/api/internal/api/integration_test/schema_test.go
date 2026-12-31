//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	api "go.zitadel.com/zitadel/v5/api"
)

func TestCreateSchema(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name   string
			schema string
		}{
			{
				name:   "user-schema in body",
				schema: harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema,
			},
			{
				name: "password schema with a designated identifier",
				schema: fmt.Sprintf(`{
                  "title": "password with identifier",
                  "$schema": "https://json-schema.org/draft/2020-12/schema",
                  "$id": "https://example.com/schemas/pw-with-identifier.json",
                  "objectType": "pw-with-identifier",
                  "metaSchema": "%s/user-schema.json",
                  "kind": "user-schema",
                  "type": "object",
                  "x-identifier": "email",
                  "x-auth-methods": {
                    "password": { "enabled": true }
                  },
                  "properties": {
                    "email": { "type": "string", "format": "email", "x-unique": "project" }
                  }
                }`, helpers.BuiltinSchemaBaseURL),
			},
			// TODO: add this test case once we have a public github-repo from which to get a schema
			//{
			//	name: "user-schema by url",
			//	req:  harness.Schemas.CreateSchemaRequestUserSchemaByUrl,
			//},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				apiSchema := api.UserSchema{}
				err := apiSchema.UnmarshalJSON([]byte(tc.schema))
				require.NoError(t, err)

				req := api.PublishSchemaReq{
					Type:       api.UserSchemaPublishSchemaReq,
					UserSchema: apiSchema,
				}
				params := api.PublishSchemaParams{
					ProjectID: api.ProjectID(project.ID),
				}

				resp, err := client.PublishSchema(t.Context(), req, params)
				assert.NoError(t, err)

				assert.IsType(t, &api.Schema{}, resp, helpers.MustMarshal(t, resp))
			})
		}
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()

		t.Run("schema without known kind", func(t *testing.T) {
			t.Parallel()

			body, err := json.Marshal(map[string]any{
				"metaSchema": "https://json-schema.org/draft/2020-12/schema",
				"$id":        "https://example.com/my-invalid-schema.json",
				"kind":       "does not exist",
				"objectType": "invalid-kind",
				"title":      "an invalid user schema",
				"x-auth-methods": map[string]any{
					"passkey": map[string]any{
						"enabled": true,
					},
				},
			})
			require.NoError(t, err)

			apiSchema := api.UserSchema{}
			err = apiSchema.UnmarshalJSON(body)
			require.NoError(t, err)

			req := api.PublishSchemaReq{
				Type:       api.UserSchemaPublishSchemaReq,
				UserSchema: apiSchema,
			}
			params := api.PublishSchemaParams{
				ProjectID: api.ProjectID(project.ID),
			}

			resp, err := client.PublishSchema(t.Context(), req, params)
			assert.NoError(t, err)
			require.IsType(t, &api.PublishSchemaBadRequest{}, resp, helpers.MustMarshal(t, resp))
		})

		t.Run("duplicates are not allowed", func(t *testing.T) {
			t.Parallel()

			schema := fmt.Sprintf(
				`{
                  "title": "without id",
                  "$schema": "https://json-schema.org/draft/2020-12/schema",
                  "$id": "duplicate-id",
                  "objectType": "duplicate-id",
                  "metaSchema": "%s/user-schema.json",
                  "kind": "user-schema",
                  "type": "object",
                  "x-auth-methods": {
                    "passkey": { "enabled": true }
                  },
                  "properties": {
                    "givenName": { "type": "string" }
                  }
                }
                `, helpers.BuiltinSchemaBaseURL)

			project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
			require.NoError(t, err)
			harness.CreateUserSchema(t, project, schema)

			apiSchema := api.UserSchema{}
			err = apiSchema.UnmarshalJSON([]byte(schema))
			require.NoError(t, err)

			client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, client, project)

			req := api.PublishSchemaReq{
				Type:       api.UserSchemaPublishSchemaReq,
				UserSchema: apiSchema,
			}
			params := api.PublishSchemaParams{
				ProjectID: api.ProjectID(project.ID),
			}

			resp, err := client.PublishSchema(t.Context(), req, params)
			assert.NoError(t, err)

			require.IsType(t, &api.PublishSchemaConflict{}, resp, helpers.MustMarshal(t, resp))
		})

		t.Run("password without a designated identifier is rejected with the rule named", func(t *testing.T) {
			t.Parallel()

			schema := fmt.Sprintf(`{
                  "title": "password without identifier",
                  "$schema": "https://json-schema.org/draft/2020-12/schema",
                  "$id": "https://example.com/schemas/pw-no-identifier.json",
                  "objectType": "pw-no-identifier",
                  "metaSchema": "%s/user-schema.json",
                  "kind": "user-schema",
                  "type": "object",
                  "x-auth-methods": {
                    "password": { "enabled": true }
                  },
                  "properties": {
                    "email": { "type": "string", "x-unique": "project" }
                  }
                }`, helpers.BuiltinSchemaBaseURL)

			apiSchema := api.UserSchema{}
			require.NoError(t, apiSchema.UnmarshalJSON([]byte(schema)))

			resp, err := client.PublishSchema(t.Context(), api.PublishSchemaReq{
				Type:       api.UserSchemaPublishSchemaReq,
				UserSchema: apiSchema,
			}, api.PublishSchemaParams{ProjectID: api.ProjectID(project.ID)})
			assert.NoError(t, err)
			require.IsType(t, &api.PublishSchemaBadRequest{}, resp, helpers.MustMarshal(t, resp))
			// The rule text must reach the client, not vanish into an
			// unserialized Parent.
			assert.Contains(t, helpers.MustMarshal(t, resp), "x-identifier")
		})

	})
}

func TestGetSchema(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		t.Run("simple", func(t *testing.T) {
			t.Parallel()

			// Omit $id so Create mints a unique sch_* id. The shared fixture's
			// URL-shaped $id contains '/' segments that ogen rejects as a leaf
			// path param; composite RSI PK (#809) scopes URL reuse per project.
			schemaJSON := []byte(harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)
			var schemaObj map[string]any
			require.NoError(t, json.Unmarshal(schemaJSON, &schemaObj))
			delete(schemaObj, "$id")
			schemaJSON, err := json.Marshal(schemaObj)
			require.NoError(t, err)

			schemaID := harness.CreateUserSchema(t, project, string(schemaJSON))
			require.True(t, strings.HasPrefix(schemaID, "sch_"), "want managed sch_* id, got %q", schemaID)

			resp, err := client.GetSchema(t.Context(), api.GetSchemaParams{ProjectID: client.ProjectID(t),
				SchemaID: schemaID,
			})
			assert.NoError(t, err)

			if assert.IsType(t, &api.Schema{}, resp, helpers.MustMarshal(t, resp)) {
				schema := resp.(*api.Schema)
				assert.Equal(t, schemaID, schema.ID)
				assert.False(t, schema.Metadata.CreatedAt.IsZero())
				_, ok := schema.Schema.GetUserSchema()
				assert.True(t, ok, "envelope should carry the user-schema document")
			}
		})
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()

		t.Run("a schema read naming another project", func(t *testing.T) {
			t.Parallel()

			// A project of its own: "ok/simple" creates the same object type in
			// the shared one, and two revisions created in the same microsecond
			// conflict (idx_json_schemas_object_type_revision).
			owner, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
			require.NoError(t, err)
			ownerClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, ownerClient, owner)

			schemaJSON := []byte(harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)
			var schemaObj map[string]any
			require.NoError(t, json.Unmarshal(schemaJSON, &schemaObj))
			delete(schemaObj, "$id")
			schemaJSON, err = json.Marshal(schemaObj)
			require.NoError(t, err)
			schemaID := harness.CreateUserSchema(t, owner, string(schemaJSON))

			other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
			require.NoError(t, err)

			// The project's own secret may read the schema, but not on another
			// project's path.
			resp, err := ownerClient.GetSchema(t.Context(), api.GetSchemaParams{
				SchemaID:  schemaID,
				ProjectID: api.ProjectID(other.ID),
			})
			assert.NoError(t, err)
			assertProjectMismatch(t, resp)
		})

		t.Run("schema not found", func(t *testing.T) {
			t.Parallel()

			resp, err := client.GetSchema(t.Context(), api.GetSchemaParams{
				ProjectID: api.ProjectID(project.ID),
				SchemaID:  "does-not-exist",
			})
			assert.NoError(t, err)

			require.IsType(t, &api.GetSchemaNotFound{}, resp, helpers.MustMarshal(t, resp))
		})
	})
}

func TestSchemaRevisions(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	testCases := []struct {
		name            string
		objectType      string
		schemaRevisions []string
	}{
		{
			name:       "client does not provision ID",
			objectType: "client-does-not-provision-id",
			schemaRevisions: []string{
				fmt.Sprintf(
					`{
                  "title": "without id",
                  "$schema": "https://json-schema.org/draft/2020-12/schema",
                  "objectType": "client-does-not-provision-id",
                  "metaSchema": "%s/user-schema.json",
                  "kind": "user-schema",
                  "type": "object",
                  "x-auth-methods": {
                    "passkey": { "enabled": true }
                  },
                  "properties": {
                    "givenName": { "type": "string" }
                  }
                }
                `, helpers.BuiltinSchemaBaseURL),
				fmt.Sprintf(
					`{
                  "title": "without id",
                  "$schema": "https://json-schema.org/draft/2020-12/schema",
                  "objectType": "client-does-not-provision-id",
                  "metaSchema": "%s/user-schema.json",
                  "kind": "user-schema",
                  "type": "object",
                  "x-auth-methods": {
                    "passkey": { "enabled": true }
                  },
                  "properties": {
                    "firstName": { "type": "string" }
                  }
                }
                `, helpers.BuiltinSchemaBaseURL),
				fmt.Sprintf(
					`{
                  "title": "without id",
                  "$schema": "https://json-schema.org/draft/2020-12/schema",
                  "objectType": "client-does-not-provision-id",
                  "metaSchema": "%s/user-schema.json",
                  "kind": "user-schema",
                  "type": "object",
                  "x-auth-methods": {
                    "passkey": { "enabled": true }
                  },
                  "properties": {
                    "givenName": { "type": "string" }
                  }
                }
                `, helpers.BuiltinSchemaBaseURL),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var lastCreatedID string
			for _, rev := range tc.schemaRevisions {
				sch := api.UserSchema{}
				err := sch.UnmarshalJSON([]byte(rev))
				require.NoError(t, err)

				resp, err := client.PublishSchema(
					t.Context(),
					api.PublishSchemaReq{Type: api.UserSchemaPublishSchemaReq, UserSchema: sch},
					api.PublishSchemaParams{ProjectID: api.ProjectID(project.ID)},
				)
				require.NoError(t, err)
				if assert.IsType(t, &api.Schema{}, resp, helpers.MustMarshal(t, resp)) {
					lastCreatedID = resp.(*api.Schema).ID
				}
			}

			resp, err := client.ListSchemas(
				t.Context(),
				api.ListSchemasParams{
					ProjectID:  api.ProjectID(project.ID),
					ObjectType: api.OptString{Value: tc.objectType, Set: true},
				},
			)
			require.NoError(t, err)
			if assert.IsType(t, &api.ListSchemasResponse{}, resp, helpers.MustMarshal(t, resp)) {
				list := resp.(*api.ListSchemasResponse).Schemas
				// ensure all revisions are present
				assert.Len(t, list, len(tc.schemaRevisions))

				// ensure list endpoint is LIFO and latest items match
				assert.Equal(t, list[0].ID, lastCreatedID)

				// every row carries the full document alongside the envelope
				for _, item := range list {
					doc, ok := item.Schema.GetUserSchema()
					if assert.True(t, ok, "list row should carry the user-schema document") {
						assert.Equal(t, tc.objectType, doc.ObjectType)
					}
					assert.False(t, item.Metadata.CreatedAt.IsZero())
				}
			}
		})
	}
}

// A schema created through the posted-body path records the `kind` its document
// declares, and listing by that kind returns it. The exclusion half of the
// contract — a different kind, and an unparsed schema stored as `unknown` — is
// proven in stmttest, where a schema can be written directly; the API cannot
// produce either, because `kind` is an enum of one and the create path always
// populates it.
func TestSchemaKindFilter(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	objectType := "kind-filter-" + strings.ToLower(helpers.ProjectName())
	sch := api.UserSchema{}
	require.NoError(t, sch.UnmarshalJSON([]byte(fmt.Sprintf(
		`{
          "title": "kind filter",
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
        }`, objectType, helpers.BuiltinSchemaBaseURL))))

	created, err := client.PublishSchema(
		t.Context(),
		api.PublishSchemaReq{Type: api.UserSchemaPublishSchemaReq, UserSchema: sch},
		api.PublishSchemaParams{ProjectID: api.ProjectID(project.ID)},
	)
	require.NoError(t, err)
	require.IsType(t, &api.Schema{}, created, helpers.MustMarshal(t, created))
	createdID := created.(*api.Schema).ID

	list := func(t *testing.T, params api.ListSchemasParams) []api.Schema {
		t.Helper()
		resp, err := client.ListSchemas(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.ListSchemasResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.ListSchemasResponse).Schemas
	}

	base := api.ListSchemasParams{
		ProjectID:  api.ProjectID(project.ID),
		ObjectType: api.OptString{Value: objectType, Set: true},
	}

	withKind := base
	withKind.Kind = api.OptListSchemasKind{Value: api.ListSchemasKindUserSchema, Set: true}

	filtered := list(t, withKind)
	require.Len(t, filtered, 1)
	assert.Equal(t, createdID, filtered[0].ID)

	// The kind filter neither drops the schema nor adds anything to it: the same
	// query without a kind returns the same single row.
	assert.Len(t, list(t, base), 1)
}

// Publishing answers with the stored schema, so a caller needs no second read
// to learn what the server kept: the answer is what getSchema returns.
func TestPublishSchemaReturnsTheStoredSchema(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	sch := api.UserSchema{}
	require.NoError(t, sch.UnmarshalJSON([]byte(fmt.Sprintf(
		`{
          "title": "published",
          "$schema": "https://json-schema.org/draft/2020-12/schema",
          "objectType": %q,
          "metaSchema": "%s/user-schema.json",
          "kind": "user-schema",
          "type": "object",
          "x-auth-methods": {
            "passkey": { "enabled": true },
            "sso": { "enabled": true, "team_connections": true }
          },
          "properties": {
            "givenName": { "type": "string" }
          }
        }`, "published-"+strings.ToLower(helpers.ProjectName()), helpers.BuiltinSchemaBaseURL))))

	published, err := client.PublishSchema(
		t.Context(),
		api.PublishSchemaReq{Type: api.UserSchemaPublishSchemaReq, UserSchema: sch},
		api.PublishSchemaParams{ProjectID: api.ProjectID(project.ID)},
	)
	require.NoError(t, err)
	require.IsType(t, &api.Schema{}, published, helpers.MustMarshal(t, published))
	created := published.(*api.Schema)
	assert.NotEmpty(t, created.ID)
	assert.False(t, created.Metadata.CreatedAt.IsZero(), "the answer carries when the schema was created")

	read, err := client.GetSchema(t.Context(), api.GetSchemaParams{ProjectID: api.ProjectID(project.ID), SchemaID: created.ID})
	require.NoError(t, err)
	require.IsType(t, &api.Schema{}, read, helpers.MustMarshal(t, read))
	assert.JSONEq(t, helpers.MustMarshal(t, read), helpers.MustMarshal(t, created))
	assert.Contains(t, helpers.MustMarshal(t, read), `"sso":{"enabled":true,"team_connections":true}`, "the sso slot keeps its switch")
}

// A schema's documents are fetched before the transaction that stores them, so
// the database answers meanwhile, on SQLite too.
func TestSchemaDocumentsAreFetchedFirst(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	statements := harness.EnsureServiceDB(t).Statements()

	document := func(objectType, property string) string {
		return fmt.Sprintf(`{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"kind": "user-schema",
			"metaSchema": "%s/user-schema.json",
			"objectType": %q,
			"type": "object",
			"x-auth-methods": {"passkey": {"enabled": true}},
			"properties": {"nickname": %s}
		}`, helpers.BuiltinSchemaBaseURL, objectType, property)
	}
	remote := document("remote", `{"type": "string"}`)
	var requests atomic.Int64
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := statements.GetProjectByID(ctx, project.ID)
		assert.NoError(t, err, "a read while %s is fetched", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(remote))
	}))
	t.Cleanup(origin.Close)
	schemaURL := func(path string) api.SchemaURL {
		parsed, err := url.Parse(origin.URL + path)
		require.NoError(t, err)
		return api.SchemaURL{Kind: "schema-url", URL: *parsed}
	}
	publish := func(t *testing.T, req api.PublishSchemaReq) {
		t.Helper()
		resp, err := client.PublishSchema(t.Context(), req, api.PublishSchemaParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.Schema{}, resp, helpers.MustMarshal(t, resp))
	}

	t.Run("a schema published by its URL", func(t *testing.T) {
		publish(t, api.PublishSchemaReq{Type: api.SchemaURLPublishSchemaReq, SchemaURL: schemaURL("/by-url.json")})
		stored, err := statements.GetJSONSchemaByID(t.Context(), project.ID, origin.URL+"/by-url.json")
		require.NoError(t, err)
		assert.JSONEq(t, remote, string(stored.Schema))
	})

	t.Run("the documents that a published schema refers to", func(t *testing.T) {
		requests.Store(0)
		for _, objectType := range []string{"fetched-member", "fetched-guest"} {
			var schema api.UserSchema
			require.NoError(t, schema.UnmarshalJSON([]byte(document(objectType, fmt.Sprintf(`{"$ref": "%s/nickname.json"}`, origin.URL)))))
			publish(t, api.PublishSchemaReq{Type: api.UserSchemaPublishSchemaReq, UserSchema: schema})
		}
		assert.EqualValues(t, 1, requests.Load(), "a document that the project holds is not fetched again")
		stored, err := statements.GetJSONSchemaByID(t.Context(), project.ID, origin.URL+"/nickname.json")
		require.NoError(t, err)
		assert.JSONEq(t, remote, string(stored.Schema))
	})

	t.Run("a schema that a release names by its URL", func(t *testing.T) {
		resp, err := client.BuildRelease(t.Context(), &api.BuildReleaseRequest{Bundle: api.ConfigurationBundle{
			Schemas: []api.ConfigurationBundleSchemasItem{{
				Type:      api.SchemaURLConfigurationBundleSchemasItem,
				SchemaURL: schemaURL("/released.json"),
			}},
		}}, api.BuildReleaseParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		// A fetched document is stored without its objectType (#812).
		require.IsType(t, &api.BuildReleaseBadRequest{}, resp, helpers.MustMarshal(t, resp))
		resources := resp.(*api.BuildReleaseBadRequest).Details.Value.Resources
		require.Len(t, resources, 1)
		assert.Contains(t, helpers.MustMarshal(t, resources[0]), "declares no objectType")
	})
}
