//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// ssoHumanUserSchemaURL is the id of the human-user revision enableSSO
// publishes.
const ssoHumanUserSchemaURL = helpers.BuiltinSchemaBaseURL + "/sso-human-user.json"

// idpFixture is a project and a client holding that project's secret.
type idpFixture struct {
	project *domain.Project
	client  *helpers.ApiClient
}

func newIdpFixture(t *testing.T) idpFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	// A deployment refuses a connection whose variables have no value.
	require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(),
		domain.VariableOwner{ProjectID: project.ID},
		nil,
		[]service.VariableToSet{{Name: "GOOGLE_CLIENT_SECRET", Value: "client-secret", IsSecret: true}}))
	return idpFixture{project: project, client: client}
}

// enableSSO republishes the project's human-user schema with sso enabled: a
// step may offer sso_providers only on such a schema.
func (f idpFixture) enableSSO(t *testing.T) {
	t.Helper()
	var doc map[string]any
	require.NoError(t, json.Unmarshal(apischemas.DefaultHumanUserSchema(helpers.BuiltinSchemaBaseURL), &doc))
	authMethods, ok := doc["x-auth-methods"].(map[string]any)
	require.True(t, ok, "the default human-user schema has no x-auth-methods object")
	authMethods["sso"] = map[string]any{"enabled": true, "providers": []string{"google"}}
	doc["$id"] = ssoHumanUserSchemaURL
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	harness.CreateUserSchema(t, f.project, string(raw))
}

func (f idpFixture) projectID() api.ProjectID { return api.ProjectID(f.project.ID) }

func (f idpFixture) put(t *testing.T, idp api.Connection) api.PublishConnectionRes {
	t.Helper()
	resp, err := f.client.PublishConnection(t.Context(), &api.PublishConnectionRequest{Connection: idp}, api.PublishConnectionParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	return resp
}

func (f idpFixture) create(t *testing.T, idp api.Connection) api.ConnectionResponse {
	t.Helper()
	resp := f.put(t, idp)
	require.IsType(t, &api.PublishConnectionCreated{}, resp, helpers.MustMarshal(t, resp))
	return api.ConnectionResponse(*resp.(*api.PublishConnectionCreated))
}

func (f idpFixture) revise(t *testing.T, idp api.Connection) api.ConnectionResponse {
	t.Helper()
	resp := f.put(t, idp)
	require.IsType(t, &api.PublishConnectionOK{}, resp, helpers.MustMarshal(t, resp))
	return api.ConnectionResponse(*resp.(*api.PublishConnectionOK))
}

func (f idpFixture) get(t *testing.T, id string) api.GetConnectionRes {
	t.Helper()
	resp, err := f.client.GetConnection(t.Context(), api.GetConnectionParams{ProjectID: f.projectID(), ConnectionID: id})
	require.NoError(t, err)
	return resp
}

func (f idpFixture) getRevision(t *testing.T, revisionID string) api.GetConnectionRevisionRes {
	t.Helper()
	resp, err := f.client.GetConnectionRevision(t.Context(), api.GetConnectionRevisionParams{ProjectID: f.projectID(), RevisionID: revisionID})
	require.NoError(t, err)
	return resp
}

func (f idpFixture) listRevisions(t *testing.T, params api.ListConnectionRevisionsParams) api.ListConnectionRevisionsRes {
	t.Helper()
	params.ProjectID = f.projectID()
	resp, err := f.client.ListConnectionRevisions(t.Context(), params)
	require.NoError(t, err)
	return resp
}

func (f idpFixture) query(t *testing.T, req *api.QueryConnectionsRequest) api.QueryConnectionsRes {
	t.Helper()
	resp, err := f.client.QueryConnections(t.Context(), req, api.QueryConnectionsParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	return resp
}

func (f idpFixture) queryOK(t *testing.T, req *api.QueryConnectionsRequest) *api.QueryConnectionsResponse {
	t.Helper()
	resp := f.query(t, req)
	require.IsType(t, &api.QueryConnectionsResponse{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.QueryConnectionsResponse)
}

// postRaw sends a hand-written body to POST /connections. The generated client
// validates the request itself and would never send the invalid documents
// these tests are about.
func (f idpFixture) postRaw(t *testing.T, body string) (int, api.ErrorDetails) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		harness.APIBaseURL(t)+"/projects/"+url.QueryEscape(f.project.ID)+"/connections",
		strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.client.Token())

	resp, err := harness.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, *helpers.MustUnmarshal[api.ErrorDetails](t, raw)
}

func slugFilter(op api.FilterOperation, value string) api.QueryConnectionsRequestFilterItem {
	return api.QueryConnectionsRequestFilterItem{
		Field:     api.ConnectionFilterFieldSlug,
		Operation: op,
		Value:     api.NewOptFilterValue(api.NewStringFilterValue(value)),
	}
}

func idpIDs(idps []api.ConnectionResponse) []string {
	ids := make([]string, 0, len(idps))
	for _, idp := range idps {
		ids = append(ids, idp.ID)
	}
	return ids
}

func revisionIDs(idps []api.ConnectionResponse) []string {
	ids := make([]string, 0, len(idps))
	for _, idp := range idps {
		ids = append(ids, idp.RevisionID)
	}
	return ids
}

// TestCreateIdp covers create-or-revise (#1003): a new slug creates the
// connection, the same slug appends a revision under the same id, and a
// revision may not change the fields that identify the provider.
func TestCreateIdp(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)

	google := helpers.OIDCConnection("google")
	created := f.create(t, google)
	assert.True(t, domain.PrefixIDPConnection.Matches(created.ID), created.ID)
	assert.True(t, domain.PrefixIDPConnectionRevision.Matches(created.RevisionID), created.RevisionID)
	assert.Equal(t, "google", created.Slug)

	google.Oidc.Value.Scopes = []string{"openid", "email"}
	revised := f.revise(t, google)

	t.Run("the same slug revises the connection under its id", func(t *testing.T) {
		assert.Equal(t, created.ID, revised.ID)
		assert.NotEqual(t, created.RevisionID, revised.RevisionID)
		assert.True(t, created.CreatedAt.Equal(revised.CreatedAt), "created_at is the connection's, not the revision's")
		assert.False(t, revised.UpdatedAt.Before(created.UpdatedAt))
		assert.Equal(t, []string{"openid", "email"}, revised.Definition.Oidc.Value.Scopes)
	})

	t.Run("get returns the newest revision as stored", func(t *testing.T) {
		resp := f.get(t, created.ID)
		require.IsType(t, &api.ConnectionResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.JSONEq(t, helpers.MustMarshal(t, revised), helpers.MustMarshal(t, resp))
	})

	t.Run("changing identity fields is rejected with every field named", func(t *testing.T) {
		changed := google
		oidc := changed.Oidc.Value
		oidc.Issuer = "https://login.example.com"
		changed.Oidc = api.NewOptConnectionOidc(oidc)
		changed.SubjectClaim = api.NewOptString("oid")

		resp := f.put(t, changed)
		require.IsType(t, &api.ErrorDetails{}, resp, helpers.MustMarshal(t, resp))
		body := resp.(*api.ErrorDetails)
		assert.Equal(t, api.ErrorCode(domain.ErrIDPConnectionFieldImmutable(nil).Code), body.Code)
		assert.JSONEq(t, `{"fields":["subject_claim","oidc.issuer"]}`, string(body.Details.Value["details"]))

		after := f.get(t, created.ID)
		require.IsType(t, &api.ConnectionResponse{}, after, helpers.MustMarshal(t, after))
		assert.Equal(t, revised.RevisionID, after.(*api.ConnectionResponse).RevisionID, "nothing was stored")
	})
}

// TestCreateIdpRejectsInvalidDocuments sends documents the idp-connection.json
// schema forbids. None of them may be stored.
func TestCreateIdpRejectsInvalidDocuments(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)

	const oidcBlock = `"issuer":"https://accounts.google.com","client_id":"id","scopes":["openid"]`
	tests := []struct {
		name string
		body string
		// property is the part of the document the error details name, if any.
		property string
	}{
		{
			name:     "a literal client secret",
			body:     `{"connection":{"slug":"literal","protocol":"oidc","display_name":"X","oidc":{` + oidcBlock + `,"client_secret":"hunter2"}}}`,
			property: "connection.oidc.client_secret",
		},
		{
			name:     "a cleartext endpoint",
			body:     `{"connection":{"slug":"cleartext","protocol":"oidc","display_name":"X","oidc":{"issuer":"http://accounts.example.com","client_id":"id","scopes":["openid"],"client_secret":"${{ S }}"}}}`,
			property: "connection.oidc.issuer",
		},
		{
			name:     "a protocol without its block",
			body:     `{"connection":{"slug":"blockless","protocol":"oidc","display_name":"X"}}`,
			property: "oidc",
		},
		{
			name: "an oauth2 connection",
			body: `{"connection":{"slug":"github","protocol":"oauth2","display_name":"GitHub","subject_claim":"id","oauth2":{` +
				`"authorization_endpoint":"https://github.com/login/oauth/authorize","token_endpoint":"https://github.com/login/oauth/access_token",` +
				`"userinfo_endpoint":"https://api.github.com/user","client_id":"id","client_secret":"${{ S }}"}}}`,
			// The request decoder refuses the unknown oauth2 block before the
			// schema runs, and an unknown field names no path.
		},
		{
			name:     "a strategy pointer",
			body:     `{"connection":{"slug":"pointer","protocol":"oidc","display_name":"X","verified_claims":{"email":"$supplementary_fetch"},"oidc":{` + oidcBlock + `,"client_secret":"${{ S }}"}}}`,
			property: "verified_claims",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, details := f.postRaw(t, tt.body)
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, api.ErrorCode(domain.ErrRequestInvalid().Code), details.Code)
			if tt.property != "" {
				assert.Contains(t, string(details.Details.Value["details"]), tt.property)
			}
		})
	}

	listed := f.queryOK(t, &api.QueryConnectionsRequest{})
	assert.Empty(t, listed.Connections, "no invalid document was stored")
}

// TestCreateIdpRefusesPartialEndpoints sends OIDC blocks that set an endpoint
// without the others (#1404). The schema accepts them, the engine could
// never start a sign-in with them, so create and revise refuse them with the
// engine's code and the missing endpoints, and store nothing.
func TestCreateIdpRefusesPartialEndpoints(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)

	existing := f.create(t, helpers.OIDCConnection("google"))
	partial := func(slug string) api.Connection {
		idp := helpers.OIDCConnection(slug)
		oidc := idp.Oidc.Value
		oidc.AuthorizationEndpoint = api.NewOptString("https://accounts.google.com/o/oauth2/v2/auth")
		oidc.TokenEndpoint = api.NewOptString("https://oauth2.googleapis.com/token")
		idp.Oidc = api.NewOptConnectionOidc(oidc)
		return idp
	}

	for name, slug := range map[string]string{"create": "fresh", "revise": existing.Slug} {
		t.Run(name, func(t *testing.T) {
			resp := f.put(t, partial(slug))
			require.IsType(t, &api.ErrorDetails{}, resp, helpers.MustMarshal(t, resp))
			body := resp.(*api.ErrorDetails)
			assert.Equal(t, api.ErrorCode(domain.ErrIDPEndpointsPartial(nil).Code), body.Code)
			assert.JSONEq(t, `{"missing":["jwks_uri","userinfo_endpoint"]}`, string(body.Details.Value["details"]))
		})
	}

	listed := f.queryOK(t, &api.QueryConnectionsRequest{})
	require.Len(t, listed.Connections, 1, "the create stored nothing")
	assert.Equal(t, existing.RevisionID, listed.Connections[0].RevisionID, "the revise stored nothing")
}

// TestQueryConnections lists each connection once, at its newest revision.
func TestQueryConnections(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)

	alpha := f.create(t, helpers.OIDCConnection("alpha"))
	beta := f.create(t, helpers.OIDCConnection("beta"))
	gammaDoc := helpers.OIDCConnection("gamma")
	f.create(t, gammaDoc)
	gammaDoc.DisplayName = "Gamma"
	gamma := f.revise(t, gammaDoc)

	t.Run("one row per connection at its newest revision", func(t *testing.T) {
		listed := f.queryOK(t, &api.QueryConnectionsRequest{})
		assert.Equal(t, []string{alpha.ID, beta.ID, gamma.ID}, idpIDs(listed.Connections))
		assert.Equal(t, gamma.RevisionID, listed.Connections[2].RevisionID)
		assert.Equal(t, "Gamma", listed.Connections[2].Definition.DisplayName)
	})

	t.Run("filter by slug", func(t *testing.T) {
		equals := f.queryOK(t, &api.QueryConnectionsRequest{Filter: []api.QueryConnectionsRequestFilterItem{slugFilter(api.FilterOperationEquals, "beta")}})
		assert.Equal(t, []string{beta.ID}, idpIDs(equals.Connections))

		contains := f.queryOK(t, &api.QueryConnectionsRequest{Filter: []api.QueryConnectionsRequestFilterItem{slugFilter(api.FilterOperationContains, "MM")}})
		assert.Equal(t, []string{gamma.ID}, idpIDs(contains.Connections), "contains folds case")
	})

	// The wire carries created_at in whole seconds and the three connections
	// were likely created within one, so the bounds sit an hour away.
	t.Run("filter by created_at range", func(t *testing.T) {
		createdAt := func(op api.FilterOperation, at time.Time) *api.QueryConnectionsRequest {
			return &api.QueryConnectionsRequest{Filter: []api.QueryConnectionsRequestFilterItem{{
				Field:     api.ConnectionFilterFieldCreatedAt,
				Operation: op,
				Value:     api.NewOptFilterValue(api.NewStringFilterValue(at.Format(time.RFC3339))),
			}}}
		}
		later := gamma.CreatedAt.Add(time.Hour)
		before := f.queryOK(t, createdAt(api.FilterOperationLessThan, later))
		assert.Equal(t, []string{alpha.ID, beta.ID, gamma.ID}, idpIDs(before.Connections))
		after := f.queryOK(t, createdAt(api.FilterOperationGreaterThan, later))
		assert.Empty(t, after.Connections)
	})

	t.Run("sort by slug in both directions", func(t *testing.T) {
		desc := f.queryOK(t, &api.QueryConnectionsRequest{Sorting: api.NewOptQueryConnectionsRequestSorting(api.QueryConnectionsRequestSorting{
			Field: api.ConnectionFilterFieldSlug, Direction: api.SortDirectionDesc,
		})})
		assert.Equal(t, []string{gamma.ID, beta.ID, alpha.ID}, idpIDs(desc.Connections))

		asc := f.queryOK(t, &api.QueryConnectionsRequest{Sorting: api.NewOptQueryConnectionsRequestSorting(api.QueryConnectionsRequestSorting{
			Field: api.ConnectionFilterFieldSlug, Direction: api.SortDirectionAsc,
		})})
		assert.Equal(t, []string{alpha.ID, beta.ID, gamma.ID}, idpIDs(asc.Connections))
	})

	t.Run("pages follow the cursor", func(t *testing.T) {
		first := f.queryOK(t, &api.QueryConnectionsRequest{Limit: api.NewOptLimit(2)})
		assert.Equal(t, []string{alpha.ID, beta.ID}, idpIDs(first.Connections))
		require.True(t, first.NextPageToken.IsSet())

		rest := f.queryOK(t, &api.QueryConnectionsRequest{Limit: api.NewOptLimit(2), PageToken: api.NewOptNilPageToken(first.NextPageToken.Value)})
		assert.Equal(t, []string{gamma.ID}, idpIDs(rest.Connections))
		assert.False(t, rest.NextPageToken.IsSet())
	})

	t.Run("not_equals is not implemented", func(t *testing.T) {
		resp := f.query(t, &api.QueryConnectionsRequest{Filter: []api.QueryConnectionsRequestFilterItem{slugFilter(api.FilterOperationNotEquals, "beta")}})
		status, code, _, ok := errorResponseParts(t, resp)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, http.StatusNotImplemented, status)
		assert.Equal(t, domain.ErrNotImplemented().Code, code)
	})
}

// TestIdpRevisions covers the history reads: the list is newest first and
// pages, and a revision id reads back that exact revision.
func TestIdpRevisions(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)

	doc := helpers.OIDCConnection("history")
	first := f.create(t, doc)
	doc.DisplayName = "Second"
	second := f.revise(t, doc)
	doc.DisplayName = "Third"
	third := f.revise(t, doc)

	t.Run("revisions list newest first with cursors", func(t *testing.T) {
		resp := f.listRevisions(t, api.ListConnectionRevisionsParams{ConnectionID: first.ID, Limit: api.NewOptLimit(2)})
		require.IsType(t, &api.ListConnectionRevisionsResponse{}, resp, helpers.MustMarshal(t, resp))
		page := resp.(*api.ListConnectionRevisionsResponse)
		assert.Equal(t, []string{third.RevisionID, second.RevisionID}, revisionIDs(page.Revisions))
		require.True(t, page.NextPageToken.IsSet())

		resp = f.listRevisions(t, api.ListConnectionRevisionsParams{
			ConnectionID: first.ID, Limit: api.NewOptLimit(2), PageToken: api.NewOptPageToken(page.NextPageToken.Value),
		})
		require.IsType(t, &api.ListConnectionRevisionsResponse{}, resp, helpers.MustMarshal(t, resp))
		rest := resp.(*api.ListConnectionRevisionsResponse)
		assert.Equal(t, []string{first.RevisionID}, revisionIDs(rest.Revisions))
		assert.False(t, rest.NextPageToken.IsSet())
	})

	t.Run("a revision id reads back that revision", func(t *testing.T) {
		resp := f.getRevision(t, first.RevisionID)
		require.IsType(t, &api.ConnectionResponse{}, resp, helpers.MustMarshal(t, resp))
		got := resp.(*api.ConnectionResponse)
		assert.Equal(t, first.RevisionID, got.RevisionID)
		assert.Equal(t, "Google", got.Definition.DisplayName)
		assert.JSONEq(t, helpers.MustMarshal(t, first.Definition), helpers.MustMarshal(t, got.Definition))
	})

	t.Run("a connection id is not a revision id", func(t *testing.T) {
		assertAuthzError(t, f.getRevision(t, first.ID), domain.ErrIDPConnectionNotFound().Code)
	})

	other := newIdpFixture(t)
	foreign := other.create(t, helpers.OIDCConnection("foreign"))
	for name, ids := range map[string]struct{ id, revisionID string }{
		"an unknown id":                {"idp_does_not_exist", "connrev_does_not_exist"},
		"another project's connection": {foreign.ID, foreign.RevisionID},
	} {
		t.Run(name+" is not found", func(t *testing.T) {
			notFound := domain.ErrIDPConnectionNotFound().Code
			assertAuthzError(t, f.get(t, ids.id), notFound)
			assertAuthzError(t, f.listRevisions(t, api.ListConnectionRevisionsParams{ConnectionID: ids.id}), notFound)
			assertAuthzError(t, f.getRevision(t, ids.revisionID), notFound)
		})
	}
}

// TestIdpAccess covers who may read and write connections. Every route names
// a project, so a caller without access to it gets the same 404 an unknown
// connection gets.
func TestIdpAccess(t *testing.T) {
	t.Parallel()
	owner := newIdpFixture(t)
	connection := owner.create(t, helpers.OIDCConnection("google"))

	t.Run("another project's secret on the project's path is refused before any lookup", func(t *testing.T) {
		outsider := newIdpFixture(t)
		// The outsider's own secret, pointed at the owner's project.
		outsider.project = owner.project

		assertProjectMismatch(t, outsider.put(t, helpers.OIDCConnection("intruder")))
		assertProjectMismatch(t, outsider.get(t, connection.ID))
		assertProjectMismatch(t, outsider.getRevision(t, connection.RevisionID))
		assertProjectMismatch(t, outsider.listRevisions(t, api.ListConnectionRevisionsParams{ConnectionID: connection.ID}))
		assertProjectMismatch(t, outsider.query(t, &api.QueryConnectionsRequest{}))
	})

	t.Run("the owner's secret naming another project is refused", func(t *testing.T) {
		// The secret may read the connection, but the path names another
		// project, which the secret is not for.
		named := owner
		named.project = newIdpFixture(t).project

		assertProjectMismatch(t, named.get(t, connection.ID))
		assertProjectMismatch(t, named.listRevisions(t, api.ListConnectionRevisionsParams{ConnectionID: connection.ID}))
	})

	t.Run("a viewer reads but cannot write", func(t *testing.T) {
		viewer := newIdpFixture(t)
		conn := viewer.create(t, helpers.OIDCConnection("google"))
		replaceSecretGrant(t, viewer.project, domain.NewProjectAssignmentScope())

		resp := viewer.get(t, conn.ID)
		require.IsType(t, &api.ConnectionResponse{}, resp, helpers.MustMarshal(t, resp))

		denied := viewer.put(t, helpers.OIDCConnection("another"))
		require.IsType(t, &api.PublishConnectionForbidden{}, denied, helpers.MustMarshal(t, denied))
		assert.Equal(t, api.ErrorCode(domain.ErrIDPConnectionPermissionDenied().Code), api.ErrorCode(denied.(*api.PublishConnectionForbidden).Type))
	})

	t.Run("unauthenticated calls are rejected", func(t *testing.T) {
		anonymous, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		f := idpFixture{project: owner.project, client: anonymous}

		unauthorized := domain.ErrAuthUnauthorized(nil).Code
		assertAuthzError(t, f.put(t, helpers.OIDCConnection("google")), unauthorized)
		assertAuthzError(t, f.get(t, connection.ID), unauthorized)
		assertAuthzError(t, f.getRevision(t, connection.RevisionID), unauthorized)
		assertAuthzError(t, f.listRevisions(t, api.ListConnectionRevisionsParams{ConnectionID: connection.ID}), unauthorized)
		assertAuthzError(t, f.query(t, &api.QueryConnectionsRequest{}), unauthorized)
	})
}

// TestQueryConnectionsPartialGrant lists connections for a secret whose only grant
// is viewer on one connection: the list answers 200 with that connection only.
//
// No t.Parallel(), for the reason TestListAuthzTeamScopedOnlyPartialView gives:
// the authz list predicate is costly on the Spanner emulator in proportion to
// the rows other tests left behind.
func TestQueryConnectionsPartialGrant(t *testing.T) {
	f := newIdpFixture(t)
	granted := f.create(t, helpers.OIDCConnection("granted"))
	hidden := f.create(t, helpers.OIDCConnection("hidden"))

	replaceSecretGrant(t, f.project, domain.NewResourceAssignmentScope(granted.ID))

	listed := f.queryOK(t, &api.QueryConnectionsRequest{})
	assert.Equal(t, []string{granted.ID}, idpIDs(listed.Connections))

	// The by-id reads resolve the connection through the resource scope
	// index, so the grant reaches the granted connection and its history.
	got := f.get(t, granted.ID)
	require.IsType(t, &api.ConnectionResponse{}, got, helpers.MustMarshal(t, got))
	revisions := f.listRevisions(t, api.ListConnectionRevisionsParams{ConnectionID: granted.ID})
	require.IsType(t, &api.ListConnectionRevisionsResponse{}, revisions, helpers.MustMarshal(t, revisions))
	assert.Equal(t, []string{granted.RevisionID}, revisionIDs(revisions.(*api.ListConnectionRevisionsResponse).Revisions))

	// Another connection of the same project is outside the grant's scope, so
	// it answers like a connection that does not exist (#2112).
	notFound := domain.ErrIDPConnectionNotFound().Code
	hiddenGet := f.get(t, hidden.ID)
	require.IsType(t, &api.GetConnectionNotFound{}, hiddenGet, helpers.MustMarshal(t, hiddenGet))
	assertAuthzError(t, hiddenGet, notFound)
	hiddenRevisions := f.listRevisions(t, api.ListConnectionRevisionsParams{ConnectionID: hidden.ID})
	require.IsType(t, &api.ListConnectionRevisionsNotFound{}, hiddenRevisions, helpers.MustMarshal(t, hiddenRevisions))
	assertAuthzError(t, hiddenRevisions, notFound)

	// A revision is read through the connection it belongs to, so the grant
	// reaches the granted connection's revision and not the hidden one's; the
	// hidden one is outside the grant's scope and answers exactly as an
	// unknown revision does (#2112).
	revision := f.getRevision(t, granted.RevisionID)
	require.IsType(t, &api.ConnectionResponse{}, revision, helpers.MustMarshal(t, revision))
	assert.Equal(t, granted.RevisionID, revision.(*api.ConnectionResponse).RevisionID)
	hiddenRevision := f.getRevision(t, hidden.RevisionID)
	require.IsType(t, &api.GetConnectionRevisionNotFound{}, hiddenRevision, helpers.MustMarshal(t, hiddenRevision))
	assertAuthzError(t, hiddenRevision, notFound)
	unknownRevision := f.getRevision(t, "connrev_01KX4SB9C8E1F0N9WD3P2E4YM5")
	require.IsType(t, &api.GetConnectionRevisionNotFound{}, unknownRevision, helpers.MustMarshal(t, unknownRevision))
	assert.Equal(t, helpers.MustMarshal(t, hiddenRevision), helpers.MustMarshal(t, unknownRevision))
}

// replaceSecretGrant swaps the project secret's seeded admin grant for a
// viewer grant at scope.
func replaceSecretGrant(t *testing.T, project *domain.Project, scope domain.AuthzAssignmentScope) {
	t.Helper()
	stmts := harness.EnsureServiceDB(t).Statements()
	asgns, err := stmts.ListAuthzAssignments(t.Context(), project.ID, domain.AuthzPrincipalTypeSKProj, project.ID, false)
	require.NoError(t, err)
	require.NotEmpty(t, asgns, "CreateProject seeds sk_proj as project admin")
	for _, a := range asgns {
		require.NoError(t, stmts.RevokeAuthzAssignment(t.Context(), project.ID, a.ID))
	}
	viewer := &domain.AuthzAssignment{
		ProjectID:     project.ID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   project.ID,
		ObjectType:    "project",
		Relation:      "viewer",
	}
	viewer.ApplyScope(scope)
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), viewer))
}

// TestConnectionTrustNeedsAdmin pins ADR 094 §4 on both writers of a
// connection: an editor adds one and changes its name and scopes, and only an
// admin or the project secret changes its endpoints, its client or its
// `id_jag` block.
func TestConnectionTrustNeedsAdmin(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)
	person := func(t *testing.T, seed func(testing.TB, string, string) *domain.AuthzAssignment) idpFixture {
		t.Helper()
		userID := platformUser(t)
		seed(t, f.project.ID, userID)
		session := harness.CreateActiveSession(t, harness.EnsurePlatformProject(t).ID, userID)
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		client.SetToken(harness.AccessToken(t, session, helpers.APIAudience, "connection.read", "connection.write", "release.write"))
		return idpFixture{project: f.project, client: client}
	}
	editor, admin := person(t, harness.SeedProjectEditor), person(t, harness.SeedProjectAdmin)
	build := func(t *testing.T, f idpFixture, connection api.Connection) api.BuildReleaseRes {
		t.Helper()
		resp, err := f.client.BuildRelease(t.Context(), &api.BuildReleaseRequest{
			Bundle: api.ConfigurationBundle{Connections: []api.Connection{connection}},
		}, api.BuildReleaseParams{ProjectID: f.projectID()})
		require.NoError(t, err)
		return resp
	}
	withOIDC := func(connection api.Connection, change func(*api.ConnectionOidc)) api.Connection {
		oidc := connection.Oidc.Value
		change(&oidc)
		connection.Oidc = api.NewOptConnectionOidc(oidc)
		return connection
	}
	ownEndpoints := func(oidc *api.ConnectionOidc) {
		oidc.AuthorizationEndpoint = api.NewOptString("https://idp.example.com/authorize")
		oidc.TokenEndpoint = api.NewOptString("https://idp.example.com/token")
		oidc.UserinfoEndpoint = api.NewOptString("https://idp.example.com/userinfo")
		oidc.JwksURI = api.NewOptString("https://idp.example.com/keys")
	}
	idjag := api.NewOptConnectionIDJag(api.ConnectionIDJag{Issuer: "https://idp.example.com", Domains: []string{"example.com"}})

	// The editor's everyday changes, through both writers.
	google := helpers.OIDCConnection("google")
	created := editor.create(t, google)
	google.DisplayName = "Google Workspace"
	editor.revise(t, google)
	google = withOIDC(google, func(oidc *api.ConnectionOidc) { oidc.Scopes = []string{"openid", "phone"} })
	require.IsType(t, &api.BuildReleaseCreated{}, build(t, editor, google))
	before := editor.revisionIDs(t, created.ID)
	require.Len(t, before, 3)

	trusting := google
	trusting.IDJag = idjag
	refused := map[string]api.Connection{
		"another client":           withOIDC(google, func(oidc *api.ConnectionOidc) { oidc.ClientID = "other-client" }),
		"its own endpoints":        withOIDC(google, ownEndpoints),
		"an added id_jag block":    trusting,
		"a new one with endpoints": withOIDC(helpers.OIDCConnection("okta"), ownEndpoints),
		"a new one with an id_jag": {Slug: "claude", DisplayName: "Claude", IDJag: idjag},
	}
	for name, connection := range refused {
		message := fmt.Sprintf(`"message":"connection \"%s\": the admin role on the project is needed`, connection.Slug)
		published := editor.put(t, connection)
		require.IsType(t, &api.PublishConnectionForbidden{}, published, "%s: %s", name, helpers.MustMarshal(t, published))
		assert.Contains(t, helpers.MustMarshal(t, published), message)
		built := build(t, editor, connection)
		require.IsType(t, &api.BuildReleaseForbidden{}, built, "%s: %s", name, helpers.MustMarshal(t, built))
		assert.Contains(t, helpers.MustMarshal(t, built), message)
	}
	assert.Equal(t, before, editor.revisionIDs(t, created.ID), "a refusal stores no revision")
	assert.Len(t, f.queryOK(t, &api.QueryConnectionsRequest{}).Connections, 1, "nor a connection")

	// An admin makes these changes with either writer.
	admin.revise(t, refused["another client"])
	require.IsType(t, &api.BuildReleaseCreated{}, build(t, admin, refused["its own endpoints"]))

	// The editor's build goes back to the revision its first one pinned, which
	// writes nothing.
	after := editor.revisionIDs(t, created.ID)
	require.Len(t, after, 5)
	require.IsType(t, &api.BuildReleaseOK{}, build(t, editor, google))
	assert.Equal(t, after, editor.revisionIDs(t, created.ID))

	// The project secret is an admin too.
	f.revise(t, refused["an added id_jag block"])
}

// revisionIDs are the ids of a connection's revisions, newest first.
func (f idpFixture) revisionIDs(t *testing.T, id string) []string {
	t.Helper()
	resp := f.listRevisions(t, api.ListConnectionRevisionsParams{ConnectionID: id})
	require.IsType(t, &api.ListConnectionRevisionsResponse{}, resp, helpers.MustMarshal(t, resp))
	var ids []string
	for _, revision := range resp.(*api.ListConnectionRevisionsResponse).Revisions {
		ids = append(ids, revision.RevisionID)
	}
	return ids
}
