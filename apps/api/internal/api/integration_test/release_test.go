//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// releaseFixture is a project plus one pinnable revision of each kind. A
// seeded project already holds the default human-user schema and the default
// login flow definitions, so only branding has to be published.
type releaseFixture struct {
	project    string
	client     *helpers.ApiClient
	schemaURL  string
	flowdefID  string
	brandingID string
	// flowID is the flow definition flowdefID is a revision of.
	flowID string
}

func newReleaseFixture(t *testing.T) releaseFixture {
	t.Helper()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	listResp, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
		ProjectID: api.ProjectID(project.ID),
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionListResponse{}, listResp, helpers.MustMarshal(t, listResp))
	definitions := listResp.(*api.FlowDefinitionListResponse).FlowDefinitions
	require.NotEmpty(t, definitions, "a seeded project should hold at least one flow definition")

	return releaseFixture{
		project:    project.ID,
		client:     client,
		schemaURL:  apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
		flowdefID:  definitions[0].RevisionID,
		flowID:     definitions[0].ID,
		brandingID: publishBranding(t, client, project.ID, `<zl-page-shell>{% mandatory_gates %}</zl-page-shell>`),
	}
}

func publishBranding(t *testing.T, client *helpers.ApiClient, projectID, template string) string {
	t.Helper()
	resp, err := client.PublishBranding(t.Context(), &api.Branding{
		Layout:         api.NewOptBrandingLayout(api.BrandingLayoutSplit),
		LiquidTemplate: api.NewOptString(template),
	}, api.PublishBrandingParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	require.IsType(t, &api.BrandingRevisionResponse{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.BrandingRevisionResponse).RevisionID
}

// oauthRevision stores an OAuth settings revision of projectID the only way
// one is written, by building a release, and returns its id.
func oauthRevision(t *testing.T, projectID string, enabled bool) string {
	t.Helper()
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID: projectID,
		OAuth:     &service.CreateOAuthSettingsInput{ProjectID: projectID, Enabled: enabled},
	})
	require.NoError(t, err)
	pin, ok := built.Release.Pins(domain.ReleasePointerKindOauth)[domain.ReleaseOAuthHandle]
	require.True(t, ok, "the build pins the OAuth settings")
	return pin.RevisionID
}

// withoutResourceIDs drops the resource id each pointer records, for a
// comparison of what was pinned.
func withoutResourceIDs(pointers []api.ReleasePointer) []api.ReleasePointer {
	out := make([]api.ReleasePointer, len(pointers))
	for i, pointer := range pointers {
		pointer.ID = api.OptString{}
		out[i] = pointer
	}
	return out
}

func (f releaseFixture) pointers() []api.CreateReleasePointer {
	return []api.CreateReleasePointer{
		{Kind: api.ReleasePointerKindSchema, RevisionID: f.schemaURL},
		{Kind: api.ReleasePointerKindFlowDefinition, RevisionID: f.flowdefID},
		{Kind: api.ReleasePointerKindBranding, RevisionID: f.brandingID},
	}
}

func (f releaseFixture) create(t *testing.T, req *api.CreateReleaseRequest) api.CreateReleaseRes {
	t.Helper()
	resp, err := f.client.CreateRelease(t.Context(), req, api.CreateReleaseParams{
		ProjectID: api.ProjectID(f.project),
	})
	require.NoError(t, err)
	return resp
}

// TestCreateRelease covers assembling a release (#531): it pins revisions that
// already exist, records the handle each one declares, and is idempotent on
// the pinned set.
func TestCreateRelease(t *testing.T) {
	t.Parallel()

	fixture := newReleaseFixture(t)

	resp := fixture.create(t, &api.CreateReleaseRequest{
		Pointers: fixture.pointers(),
		Message:  api.NewOptString("initial import"),
		GitSha:   api.NewOptString("4a5b6c7d8e9f0a1b2c3d4e5f60718293a4b5c6d7"),
	})
	require.IsType(t, &api.CreateReleaseCreated{}, resp, "create release: %s", helpers.MustMarshal(t, resp))
	created := api.Release(*resp.(*api.CreateReleaseCreated))

	t.Run("the release records the handle each revision declares", func(t *testing.T) {
		assert.True(t, domain.PrefixRelease.Matches(string(created.ID)), "id %q is not rel_-prefixed", created.ID)
		assert.Equal(t, fixture.project, string(created.ProjectID))

		// Sorted by (kind, handle), so the order is the server's, not the
		// order the pointers were submitted in.
		assert.Equal(t, fixture.flowID, created.Pointers[1].ID.Value, "a pointer records the resource of its revision")
		assert.Equal(t, []api.ReleasePointer{
			{Kind: api.ReleasePointerKindBranding, Handle: "default", RevisionID: fixture.brandingID},
			{Kind: api.ReleasePointerKindFlowDefinition, Handle: created.Pointers[1].Handle, RevisionID: fixture.flowdefID},
			{Kind: api.ReleasePointerKindSchema, Handle: "human-user", RevisionID: fixture.schemaURL},
		}, withoutResourceIDs(created.Pointers))
		assert.NotEmpty(t, created.Pointers[1].Handle, "a flow definition's handle is its name")
	})

	t.Run("metadata carries what the caller supplied and who they were", func(t *testing.T) {
		assert.Equal(t, "initial import", created.Metadata.Message.Value)
		assert.Equal(t, "4a5b6c7d8e9f0a1b2c3d4e5f60718293a4b5c6d7", created.Metadata.GitSha.Value)
		assert.False(t, created.Metadata.GitDirty)
		assert.False(t, created.Metadata.CreatedAt.IsZero())

		// The caller is a project secret: it names no user, so created_by is
		// null, but created_by_type still says a machine assembled this.
		assert.True(t, created.Metadata.CreatedBy.Null, "a project secret names no user")
		assert.Equal(t, api.ReleaseMetadataCreatedByTypeService, created.Metadata.CreatedByType.Value)
	})

	// Metadata is excluded from the content hash, so a re-deploy of unchanged
	// content under a new message resolves to the release that already pins it
	// rather than creating a second one.
	t.Run("re-submitting the same set returns the existing release", func(t *testing.T) {
		resp := fixture.create(t, &api.CreateReleaseRequest{
			Pointers: fixture.pointers(),
			Message:  api.NewOptString("a different message entirely"),
		})
		require.IsType(t, &api.CreateReleaseOK{}, resp, "recreate release: %s", helpers.MustMarshal(t, resp))
		reused := api.Release(*resp.(*api.CreateReleaseOK))

		assert.Equal(t, created.ID, reused.ID)
		assert.Equal(t, "initial import", reused.Metadata.Message.Value,
			"the stored release keeps the message it was created with")

		// The 200 body is built from the release the content-hash lookup
		// found, which is a different path from the 201 body built off the
		// entity the insert returned. Without this the reuse response is the
		// one shape the endpoint answers with that nothing checks.
		assert.Equal(t, created.Pointers, reused.Pointers)
	})

	// Changing any pinned revision changes the set, so this is a new release
	// rather than a reuse of the one above.
	t.Run("changing a pinned revision assembles a new release", func(t *testing.T) {
		next := publishBranding(t, fixture.client, fixture.project,
			`<zl-page-shell data-rev="2">{% mandatory_gates %}</zl-page-shell>`)

		resp := fixture.create(t, &api.CreateReleaseRequest{
			Pointers: []api.CreateReleasePointer{
				{Kind: api.ReleasePointerKindSchema, RevisionID: fixture.schemaURL},
				{Kind: api.ReleasePointerKindFlowDefinition, RevisionID: fixture.flowdefID},
				{Kind: api.ReleasePointerKindBranding, RevisionID: next},
			},
		})
		require.IsType(t, &api.CreateReleaseCreated{}, resp, "create release: %s", helpers.MustMarshal(t, resp))
		assert.NotEqual(t, created.ID, api.Release(*resp.(*api.CreateReleaseCreated)).ID)
	})

	// The endpoint pins revisions, it does not create them, so a revision the
	// project does not hold is the caller's mistake about their own project.
	t.Run("pinning a revision that does not exist is rejected", func(t *testing.T) {
		resp := fixture.create(t, &api.CreateReleaseRequest{
			Pointers: []api.CreateReleasePointer{
				{Kind: api.ReleasePointerKindFlowDefinition, RevisionID: "flowdef_does_not_exist"},
			},
		})
		status, code, message, ok := errorResponseParts(t, resp)
		require.True(t, ok, "unexpected response shape: %s", helpers.MustMarshal(t, resp))
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, domain.ErrReleaseRevisionNotFound(nil).Code, code)
		assert.NotEmpty(t, message)
	})

	t.Run("referencing a flow without its user schema is rejected", func(t *testing.T) {
		resp := fixture.create(t, &api.CreateReleaseRequest{
			Pointers: []api.CreateReleasePointer{
				{Kind: api.ReleasePointerKindFlowDefinition, RevisionID: fixture.flowdefID},
				{Kind: api.ReleasePointerKindBranding, RevisionID: fixture.brandingID},
			},
		})
		status, code, message, ok := errorResponseParts(t, resp)
		require.True(t, ok, "unexpected response shape: %s", helpers.MustMarshal(t, resp))
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, domain.ErrReleaseUnresolvedReference().Code, code)
		assert.Contains(t, message, "user_schema human-user not found")
	})

	// A release describes one state of the project, so it cannot hold two
	// revisions of the same resource. Both pointers below name the branding of
	// this project, which has a single handle.
	t.Run("pinning one resource twice is rejected", func(t *testing.T) {
		second := publishBranding(t, fixture.client, fixture.project,
			`<zl-page-shell data-rev="3">{% mandatory_gates %}</zl-page-shell>`)

		resp := fixture.create(t, &api.CreateReleaseRequest{
			Pointers: []api.CreateReleasePointer{
				{Kind: api.ReleasePointerKindBranding, RevisionID: fixture.brandingID},
				{Kind: api.ReleasePointerKindBranding, RevisionID: second},
			},
		})
		status, code, _, ok := errorResponseParts(t, resp)
		require.True(t, ok, "unexpected response shape: %s", helpers.MustMarshal(t, resp))
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, domain.ErrReleaseInvalid(nil, nil).Code, code)
	})

	// OAuth settings have no endpoint of their own, so pinning an existing
	// revision is how a release reuses one; it is a singleton like branding.
	t.Run("pinning OAuth settings", func(t *testing.T) {
		on := oauthRevision(t, fixture.project, true)

		// With branding, so the set is new: the build already made a release of
		// the OAuth settings alone.
		resp := fixture.create(t, &api.CreateReleaseRequest{
			Pointers: []api.CreateReleasePointer{
				{Kind: api.ReleasePointerKindOAuth, RevisionID: on},
				{Kind: api.ReleasePointerKindBranding, RevisionID: fixture.brandingID},
			},
		})
		require.IsType(t, &api.CreateReleaseCreated{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, []api.ReleasePointer{
			{Kind: api.ReleasePointerKindBranding, Handle: "default", RevisionID: fixture.brandingID},
			{Kind: api.ReleasePointerKindOAuth, Handle: domain.ReleaseOAuthHandle, RevisionID: on},
		}, withoutResourceIDs(resp.(*api.CreateReleaseCreated).Pointers))

		t.Run("twice is rejected", func(t *testing.T) {
			resp := fixture.create(t, &api.CreateReleaseRequest{
				Pointers: []api.CreateReleasePointer{
					{Kind: api.ReleasePointerKindOAuth, RevisionID: on},
					{Kind: api.ReleasePointerKindOAuth, RevisionID: oauthRevision(t, fixture.project, false)},
				},
			})
			status, code, _, ok := errorResponseParts(t, resp)
			require.True(t, ok, "unexpected response shape: %s", helpers.MustMarshal(t, resp))
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, domain.ErrReleaseInvalid(nil, nil).Code, code)
		})

		t.Run("another project's revision is not found", func(t *testing.T) {
			other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
			require.NoError(t, err)

			resp := fixture.create(t, &api.CreateReleaseRequest{
				Pointers: []api.CreateReleasePointer{{Kind: api.ReleasePointerKindOAuth, RevisionID: oauthRevision(t, other.ID, true)}},
			})
			status, code, _, ok := errorResponseParts(t, resp)
			require.True(t, ok, "unexpected response shape: %s", helpers.MustMarshal(t, resp))
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, domain.ErrReleaseRevisionNotFound(nil).Code, code)
		})
	})

	// Both size bounds are sent raw rather than through the generated client,
	// which enforces them client-side and would never put the request on the
	// wire. A caller using curl or a hand-rolled SDK reaches the server, and
	// the server has to reject it too.
	t.Run("an empty pinned set is rejected by the contract", func(t *testing.T) {
		status, details := fixture.postRaw(t, `{"pointers":[]}`)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, api.ErrorCode(domain.ErrRequestInvalid().Code), details.Code)
	})

	// The revision ids are synthetic: the decoder rejects the set on its size
	// before the handler resolves any of them, which is the point of bounding
	// it in the contract rather than in the service.
	t.Run("a pinned set over the cap is rejected by the contract", func(t *testing.T) {
		pointers := make([]string, 0, 51)
		for i := range 51 {
			pointers = append(pointers, `{"kind":"branding","revision_id":"brnd_`+strconv.Itoa(i)+`"}`)
		}

		status, details := fixture.postRaw(t, `{"pointers":[`+strings.Join(pointers, ",")+`]}`)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, api.ErrorCode(domain.ErrRequestInvalid().Code), details.Code)
	})
}

// postRaw posts a hand-written body to POST /releases, bypassing the generated
// client so requests it would reject client-side still reach the server.
func (f releaseFixture) postRaw(t *testing.T, body string) (int, *api.ErrorDetails) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		harness.APIBaseURL(t)+"/projects/"+url.QueryEscape(f.project)+"/releases",
		strings.NewReader(body),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.client.Token())

	resp, err := harness.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, helpers.MustUnmarshal[api.ErrorDetails](t, raw)
}

// Revisions are project-scoped, so a release can only pin what its own project
// holds: another project's revision id reads as one that does not exist, and
// is no existence oracle.
func TestCreateReleaseCannotPinAnotherProjectsRevision(t *testing.T) {
	t.Parallel()

	mine := newReleaseFixture(t)
	theirs := newReleaseFixture(t)

	resp := mine.create(t, &api.CreateReleaseRequest{
		Pointers: []api.CreateReleasePointer{
			{Kind: api.ReleasePointerKindBranding, RevisionID: theirs.brandingID},
		},
	})
	status, code, _, ok := errorResponseParts(t, resp)
	require.True(t, ok, "unexpected response shape: %s", helpers.MustMarshal(t, resp))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, domain.ErrReleaseRevisionNotFound(nil).Code, code)
}

func TestCreateReleaseUnauthenticated(t *testing.T) {
	t.Parallel()

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)

	resp, err := client.CreateRelease(t.Context(), &api.CreateReleaseRequest{
		Pointers: []api.CreateReleasePointer{
			{Kind: api.ReleasePointerKindBranding, RevisionID: "brnd_1234"},
		},
	}, api.CreateReleaseParams{ProjectID: "proj_1234"})
	require.NoError(t, err)
	status, code, _, ok := errorResponseParts(t, resp)
	require.True(t, ok, "unexpected response shape: %s", helpers.MustMarshal(t, resp))
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, domain.ErrAuthUnauthorized(nil).Code, code)
}

// v2 drops firstName, which the flow collects.
func TestCreateReleaseChecksFlowAgainstItsSchemaRevision(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	base := harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema
	v1 := harness.CreateUserSchema(t, project, base)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	definition := newFlowDefinitionFixture("release-fit-flow", "example-user")
	definition.Steps[0].Fields = []string{"email", "firstName"}
	created, err := client.PublishFlowDefinition(t.Context(),
		newCreateFlowDefinitionRequest(definition), api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, created, helpers.MustMarshal(t, created))
	flowID := created.(*api.FlowDefinitionResponse).RevisionID

	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(base), &doc))
	doc["$id"] = "https://example.com/schemas/example-user-v2.json"
	delete(doc["properties"].(map[string]any), "firstName")
	v2doc, err := json.Marshal(doc)
	require.NoError(t, err)
	v2 := harness.CreateUserSchema(t, project, string(v2doc))

	fixture := releaseFixture{project: project.ID, client: client}
	release := func(schemaID string) api.CreateReleaseRes {
		return fixture.create(t, &api.CreateReleaseRequest{Pointers: []api.CreateReleasePointer{
			{Kind: api.ReleasePointerKindFlowDefinition, RevisionID: flowID},
			{Kind: api.ReleasePointerKindSchema, RevisionID: schemaID},
		}})
	}

	resp := release(v2)
	status, code, message, ok := errorResponseParts(t, resp)
	require.True(t, ok, "unexpected response shape: %s", helpers.MustMarshal(t, resp))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, domain.ErrReleaseInvalid(nil, nil).Code, code)
	assert.Contains(t, message, "flow_definition release-fit-flow: invalid")

	resp = release(v1)
	require.IsType(t, &api.CreateReleaseCreated{}, resp, "create release: %s", helpers.MustMarshal(t, resp))
}
