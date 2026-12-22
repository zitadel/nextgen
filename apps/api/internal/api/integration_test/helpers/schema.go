//go:build postgres_integration || sqlite_integration

package helpers

import (
	"net/url"
	"testing"

	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

const BuiltinSchemaBaseURL = "https://test.example.schemas.com/schemas"

func (h *Harness) EnsureSchemaService(t testing.TB) *service.SchemaService {
	t.Helper()
	h.schemaService.mutex.Lock()
	defer h.schemaService.mutex.Unlock()

	if h.schemaService.value == nil {
		h.schemaService.value = service.NewSchemaService(
			h.EnsureServiceDB(t),
			h.EnsureSchemaResolver(t),
			h.EnsureSchemaValidator(t),
			BuiltinSchemaBases(),
		)
	}
	return h.schemaService.value
}

// BuiltinSchemaBases is the built-in schema namespace the harness serves:
// BuiltinSchemaBaseURL, aliased by the bases a real deployment knows.
func BuiltinSchemaBases() domain.BuiltinSchemaBases {
	return domain.BuiltinSchemaBasesFor(BuiltinSchemaBaseURL)
}

func (h *Harness) EnsureSchemaStore(t testing.TB) domain.JSONSchemaStore {
	t.Helper()
	h.schemaStore.mutex.Lock()
	defer h.schemaStore.mutex.Unlock()

	if h.schemaStore.value == nil {
		h.schemaStore.value = h.EnsureServiceDB(t).Statements()
	}
	return h.schemaStore.value
}

func (h *Harness) EnsureSchemaResolver(t testing.TB) *domain.JSONSchemaResolver {
	t.Helper()
	h.schemaResolver.mutex.Lock()
	defer h.schemaResolver.mutex.Unlock()

	if h.schemaResolver.value == nil {
		cache, err := lru.New2Q[string, *jsonschema.Schema](100)
		require.NoError(t, err)

		h.schemaResolver.value = domain.NewJSONSchemaResolver(
			cache,
			0,
			0,
			h.EnsureHttpClient(t),
			mustParseURL(t, BuiltinSchemaBaseURL),
		)
	}
	return h.schemaResolver.value
}

func (h *Harness) EnsureSchemaValidator(t testing.TB) *domain.SchemaValidator {
	t.Helper()
	h.schemaValidator.mutex.Lock()
	defer h.schemaValidator.mutex.Unlock()

	if h.schemaValidator.value == nil {
		schemaValidator, err := domain.NewSchemaValidator(BuiltinSchemaBaseURL)
		require.NoError(t, err)

		h.schemaValidator.value = schemaValidator
	}
	return h.schemaValidator.value
}

// CreateUserSchema publishes schema and returns the revision id, which a user
// is created under.
func (h *Harness) CreateUserSchema(t testing.TB, project *domain.Project, schema string) string {
	t.Helper()
	return h.PublishUserSchema(t, project, schema).RevisionID
}

// PublishUserSchema publishes schema and returns the stored revision.
func (h *Harness) PublishUserSchema(t testing.TB, project *domain.Project, schema string) *api.Schema {
	t.Helper()
	client, err := NewApiClient(h.EnsureTestServer(t).URL)
	require.NoError(t, err)
	h.SetProjectSecretOnApiClient(t, client, project)

	apiSchema := api.UserSchema{}
	err = apiSchema.UnmarshalJSON([]byte(schema))
	require.NoError(t, err)

	req := api.PublishSchemaReq{
		Type:       api.UserSchemaPublishSchemaReq,
		UserSchema: apiSchema,
	}
	params := api.PublishSchemaParams{
		ProjectID: api.ProjectID(project.ID),
	}

	resp, err := client.PublishSchema(t.Context(), req, params)
	require.NoError(t, err)
	require.IsType(t, &api.Schema{}, resp, MustMarshal(t, resp))
	return resp.(*api.Schema)
}

func mustParseURL(t testing.TB, s string) *url.URL {
	u, err := url.Parse(s)
	require.NoError(t, err)
	return u
}
