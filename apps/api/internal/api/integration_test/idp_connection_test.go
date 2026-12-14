//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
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
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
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

func (f idpFixture) put(t *testing.T, idp api.IdpConnection) api.PublishIdpRes {
	t.Helper()
	resp, err := f.client.PublishIdp(t.Context(), &api.CreateIdpRequest{Idp: idp}, api.PublishIdpParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	return resp
}

func (f idpFixture) create(t *testing.T, idp api.IdpConnection) api.IdpResponse {
	t.Helper()
	resp := f.put(t, idp)
	require.IsType(t, &api.PublishIdpCreated{}, resp, helpers.MustMarshal(t, resp))
	return api.IdpResponse(*resp.(*api.PublishIdpCreated))
}

func (f idpFixture) revise(t *testing.T, idp api.IdpConnection) api.IdpResponse {
	t.Helper()
	resp := f.put(t, idp)
	require.IsType(t, &api.PublishIdpOK{}, resp, helpers.MustMarshal(t, resp))
	return api.IdpResponse(*resp.(*api.PublishIdpOK))
}

func (f idpFixture) get(t *testing.T, id string) api.GetIdpRes {
	t.Helper()
	resp, err := f.client.GetIdp(t.Context(), api.GetIdpParams{ProjectID: f.projectID(), IdpID: id})
	require.NoError(t, err)
	return resp
}

func (f idpFixture) getRevision(t *testing.T, revisionID string) api.GetIdpRevisionRes {
	t.Helper()
	resp, err := f.client.GetIdpRevision(t.Context(), api.GetIdpRevisionParams{ProjectID: f.projectID(), RevisionID: revisionID})
	require.NoError(t, err)
	return resp
}

func (f idpFixture) listRevisions(t *testing.T, params api.ListIdpRevisionsParams) api.ListIdpRevisionsRes {
	t.Helper()
	params.ProjectID = f.projectID()
	resp, err := f.client.ListIdpRevisions(t.Context(), params)
	require.NoError(t, err)
	return resp
}

func (f idpFixture) query(t *testing.T, req *api.QueryIdpsRequest) api.QueryIdpsRes {
	t.Helper()
	resp, err := f.client.QueryIdps(t.Context(), req, api.QueryIdpsParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	return resp
}

func (f idpFixture) queryOK(t *testing.T, req *api.QueryIdpsRequest) *api.QueryIdpsResponse {
	t.Helper()
	resp := f.query(t, req)
	require.IsType(t, &api.QueryIdpsResponse{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.QueryIdpsResponse)
}

// postRaw sends a hand-written body to POST /idps. The generated client
// validates the request itself and would never send the invalid documents
// these tests are about.
func (f idpFixture) postRaw(t *testing.T, body string) (int, api.ErrorDetails) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		harness.APIBaseURL(t)+"/idps?project_id="+url.QueryEscape(f.project.ID),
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

func slugFilter(op api.FilterOperation, value string) api.QueryIdpsRequestFilterItem {
	return api.QueryIdpsRequestFilterItem{
		Field:     api.IdpFilterFieldSlug,
		Operation: op,
		Value:     api.NewOptFilterValue(api.NewStringFilterValue(value)),
	}
}

func idpIDs(idps []api.IdpResponse) []string {
	ids := make([]string, 0, len(idps))
	for _, idp := range idps {
		ids = append(ids, idp.ID)
	}
	return ids
}

func revisionIDs(idps []api.IdpResponse) []string {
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
		require.IsType(t, &api.IdpResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.JSONEq(t, helpers.MustMarshal(t, revised), helpers.MustMarshal(t, resp))
	})

	t.Run("changing identity fields is rejected with every field named", func(t *testing.T) {
		changed := google
		oidc := changed.Oidc.Value
		oidc.Issuer = "https://login.example.com"
		changed.Oidc = api.NewOptIdpConnectionOidc(oidc)
		changed.SubjectClaim = api.NewOptString("oid")

		resp := f.put(t, changed)
		require.IsType(t, &api.ErrorDetails{}, resp, helpers.MustMarshal(t, resp))
		body := resp.(*api.ErrorDetails)
		assert.Equal(t, api.ErrorCode(domain.ErrIDPConnectionFieldImmutable(nil).Code), body.Code)
		assert.JSONEq(t, `{"fields":["subject_claim","oidc.issuer"]}`, string(body.Details.Value["details"]))

		after := f.get(t, created.ID)
		require.IsType(t, &api.IdpResponse{}, after, helpers.MustMarshal(t, after))
		assert.Equal(t, revised.RevisionID, after.(*api.IdpResponse).RevisionID, "nothing was stored")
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
			body:     `{"idp":{"slug":"literal","protocol":"oidc","display_name":"X","oidc":{` + oidcBlock + `,"client_secret":"hunter2"}}}`,
			property: "idp.oidc.client_secret",
		},
		{
			name:     "a cleartext endpoint",
			body:     `{"idp":{"slug":"cleartext","protocol":"oidc","display_name":"X","oidc":{"issuer":"http://accounts.example.com","client_id":"id","scopes":["openid"],"client_secret":"${{ S }}"}}}`,
			property: "idp.oidc.issuer",
		},
		{
			name:     "a protocol without its block",
			body:     `{"idp":{"slug":"blockless","protocol":"oidc","display_name":"X"}}`,
			property: "oidc",
		},
		{
			name: "an oauth2 connection",
			body: `{"idp":{"slug":"github","protocol":"oauth2","display_name":"GitHub","subject_claim":"id","oauth2":{` +
				`"authorization_endpoint":"https://github.com/login/oauth/authorize","token_endpoint":"https://github.com/login/oauth/access_token",` +
				`"userinfo_endpoint":"https://api.github.com/user","client_id":"id","client_secret":"${{ S }}"}}}`,
			// The request decoder refuses the unknown oauth2 block before the
			// schema runs, and an unknown field names no path.
		},
		{
			name:     "a strategy pointer",
			body:     `{"idp":{"slug":"pointer","protocol":"oidc","display_name":"X","verified_claims":{"email":"$supplementary_fetch"},"oidc":{` + oidcBlock + `,"client_secret":"${{ S }}"}}}`,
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

	listed := f.queryOK(t, &api.QueryIdpsRequest{})
	assert.Empty(t, listed.Idps, "no invalid document was stored")
}

// TestCreateIdpRefusesPartialEndpoints sends OIDC blocks that set an endpoint
// without the others (#1404). The schema accepts them, the engine could
// never start a sign-in with them, so create and revise refuse them with the
// engine's code and the missing endpoints, and store nothing.
func TestCreateIdpRefusesPartialEndpoints(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)

	existing := f.create(t, helpers.OIDCConnection("google"))
	partial := func(slug string) api.IdpConnection {
		idp := helpers.OIDCConnection(slug)
		oidc := idp.Oidc.Value
		oidc.AuthorizationEndpoint = api.NewOptString("https://accounts.google.com/o/oauth2/v2/auth")
		oidc.TokenEndpoint = api.NewOptString("https://oauth2.googleapis.com/token")
		idp.Oidc = api.NewOptIdpConnectionOidc(oidc)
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

	listed := f.queryOK(t, &api.QueryIdpsRequest{})
	require.Len(t, listed.Idps, 1, "the create stored nothing")
	assert.Equal(t, existing.RevisionID, listed.Idps[0].RevisionID, "the revise stored nothing")
}

// TestQueryIdps lists each connection once, at its newest revision.
func TestQueryIdps(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)

	alpha := f.create(t, helpers.OIDCConnection("alpha"))
	beta := f.create(t, helpers.OIDCConnection("beta"))
	gammaDoc := helpers.OIDCConnection("gamma")
	f.create(t, gammaDoc)
	gammaDoc.DisplayName = "Gamma"
	gamma := f.revise(t, gammaDoc)

	t.Run("one row per connection at its newest revision", func(t *testing.T) {
		listed := f.queryOK(t, &api.QueryIdpsRequest{})
		assert.Equal(t, []string{alpha.ID, beta.ID, gamma.ID}, idpIDs(listed.Idps))
		assert.Equal(t, gamma.RevisionID, listed.Idps[2].RevisionID)
		assert.Equal(t, "Gamma", listed.Idps[2].Definition.DisplayName)
	})

	t.Run("filter by slug", func(t *testing.T) {
		equals := f.queryOK(t, &api.QueryIdpsRequest{Filter: []api.QueryIdpsRequestFilterItem{slugFilter(api.FilterOperationEquals, "beta")}})
		assert.Equal(t, []string{beta.ID}, idpIDs(equals.Idps))

		contains := f.queryOK(t, &api.QueryIdpsRequest{Filter: []api.QueryIdpsRequestFilterItem{slugFilter(api.FilterOperationContains, "MM")}})
		assert.Equal(t, []string{gamma.ID}, idpIDs(contains.Idps), "contains folds case")
	})

	// The wire carries created_at in whole seconds and the three connections
	// were likely created within one, so the bounds sit an hour away.
	t.Run("filter by created_at range", func(t *testing.T) {
		createdAt := func(op api.FilterOperation, at time.Time) *api.QueryIdpsRequest {
			return &api.QueryIdpsRequest{Filter: []api.QueryIdpsRequestFilterItem{{
				Field:     api.IdpFilterFieldCreatedAt,
				Operation: op,
				Value:     api.NewOptFilterValue(api.NewStringFilterValue(at.Format(time.RFC3339))),
			}}}
		}
		later := gamma.CreatedAt.Add(time.Hour)
		before := f.queryOK(t, createdAt(api.FilterOperationLessThan, later))
		assert.Equal(t, []string{alpha.ID, beta.ID, gamma.ID}, idpIDs(before.Idps))
		after := f.queryOK(t, createdAt(api.FilterOperationGreaterThan, later))
		assert.Empty(t, after.Idps)
	})

	t.Run("sort by slug in both directions", func(t *testing.T) {
		desc := f.queryOK(t, &api.QueryIdpsRequest{Sorting: api.NewOptQueryIdpsRequestSorting(api.QueryIdpsRequestSorting{
			Field: api.IdpFilterFieldSlug, Direction: api.SortDirectionDesc,
		})})
		assert.Equal(t, []string{gamma.ID, beta.ID, alpha.ID}, idpIDs(desc.Idps))

		asc := f.queryOK(t, &api.QueryIdpsRequest{Sorting: api.NewOptQueryIdpsRequestSorting(api.QueryIdpsRequestSorting{
			Field: api.IdpFilterFieldSlug, Direction: api.SortDirectionAsc,
		})})
		assert.Equal(t, []string{alpha.ID, beta.ID, gamma.ID}, idpIDs(asc.Idps))
	})

	t.Run("pages follow the cursor", func(t *testing.T) {
		first := f.queryOK(t, &api.QueryIdpsRequest{Limit: api.NewOptLimit(2)})
		assert.Equal(t, []string{alpha.ID, beta.ID}, idpIDs(first.Idps))
		require.True(t, first.NextPageToken.IsSet())

		rest := f.queryOK(t, &api.QueryIdpsRequest{Limit: api.NewOptLimit(2), PageToken: api.NewOptNilPageToken(first.NextPageToken.Value)})
		assert.Equal(t, []string{gamma.ID}, idpIDs(rest.Idps))
		assert.False(t, rest.NextPageToken.IsSet())
	})

	t.Run("not_equals is not implemented", func(t *testing.T) {
		resp := f.query(t, &api.QueryIdpsRequest{Filter: []api.QueryIdpsRequestFilterItem{slugFilter(api.FilterOperationNotEquals, "beta")}})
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
		resp := f.listRevisions(t, api.ListIdpRevisionsParams{IdpID: first.ID, Limit: api.NewOptLimit(2)})
		require.IsType(t, &api.ListIdpRevisionsResponse{}, resp, helpers.MustMarshal(t, resp))
		page := resp.(*api.ListIdpRevisionsResponse)
		assert.Equal(t, []string{third.RevisionID, second.RevisionID}, revisionIDs(page.Revisions))
		require.True(t, page.NextPageToken.IsSet())

		resp = f.listRevisions(t, api.ListIdpRevisionsParams{
			IdpID: first.ID, Limit: api.NewOptLimit(2), PageToken: api.NewOptPageToken(page.NextPageToken.Value),
		})
		require.IsType(t, &api.ListIdpRevisionsResponse{}, resp, helpers.MustMarshal(t, resp))
		rest := resp.(*api.ListIdpRevisionsResponse)
		assert.Equal(t, []string{first.RevisionID}, revisionIDs(rest.Revisions))
		assert.False(t, rest.NextPageToken.IsSet())
	})

	t.Run("a revision id reads back that revision", func(t *testing.T) {
		resp := f.getRevision(t, first.RevisionID)
		require.IsType(t, &api.IdpResponse{}, resp, helpers.MustMarshal(t, resp))
		got := resp.(*api.IdpResponse)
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
		"an unknown id":                {"idp_does_not_exist", "idprev_does_not_exist"},
		"another project's connection": {foreign.ID, foreign.RevisionID},
	} {
		t.Run(name+" is not found", func(t *testing.T) {
			notFound := domain.ErrIDPConnectionNotFound().Code
			assertAuthzError(t, f.get(t, ids.id), notFound)
			assertAuthzError(t, f.listRevisions(t, api.ListIdpRevisionsParams{IdpID: ids.id}), notFound)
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

	t.Run("a caller without access to the project gets 404 everywhere", func(t *testing.T) {
		outsider := newIdpFixture(t)
		// The outsider's own secret, pointed at the owner's project.
		outsider.project = owner.project

		notFound := domain.ErrIDPConnectionNotFound().Code
		assertAuthzError(t, outsider.put(t, helpers.OIDCConnection("intruder")), notFound)
		assertAuthzError(t, outsider.get(t, connection.ID), notFound)
		assertAuthzError(t, outsider.getRevision(t, connection.RevisionID), notFound)
		assertAuthzError(t, outsider.listRevisions(t, api.ListIdpRevisionsParams{IdpID: connection.ID}), notFound)
		assertAuthzError(t, outsider.query(t, &api.QueryIdpsRequest{}), notFound)
	})

	t.Run("the owner's secret naming another project gets 404", func(t *testing.T) {
		// The secret may read the connection, but the route is scoped to the
		// project the caller names, and the connection is not in it.
		named := owner
		named.project = newIdpFixture(t).project

		notFound := domain.ErrIDPConnectionNotFound().Code
		assertAuthzError(t, named.get(t, connection.ID), notFound)
		assertAuthzError(t, named.listRevisions(t, api.ListIdpRevisionsParams{IdpID: connection.ID}), notFound)
	})

	t.Run("a viewer reads but cannot write", func(t *testing.T) {
		viewer := newIdpFixture(t)
		conn := viewer.create(t, helpers.OIDCConnection("google"))
		replaceSecretGrant(t, viewer.project, domain.NewProjectAssignmentScope())

		resp := viewer.get(t, conn.ID)
		require.IsType(t, &api.IdpResponse{}, resp, helpers.MustMarshal(t, resp))

		denied := viewer.put(t, helpers.OIDCConnection("another"))
		require.IsType(t, &api.PublishIdpForbidden{}, denied, helpers.MustMarshal(t, denied))
		assert.Equal(t, api.ErrorCode(domain.ErrIDPConnectionPermissionDenied().Code), api.ErrorCode(denied.(*api.PublishIdpForbidden).Type))
	})

	t.Run("unauthenticated calls are rejected", func(t *testing.T) {
		anonymous, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		f := idpFixture{project: owner.project, client: anonymous}

		unauthorized := domain.ErrAuthUnauthorized(nil).Code
		assertAuthzError(t, f.put(t, helpers.OIDCConnection("google")), unauthorized)
		assertAuthzError(t, f.get(t, connection.ID), unauthorized)
		assertAuthzError(t, f.getRevision(t, connection.RevisionID), unauthorized)
		assertAuthzError(t, f.listRevisions(t, api.ListIdpRevisionsParams{IdpID: connection.ID}), unauthorized)
		assertAuthzError(t, f.query(t, &api.QueryIdpsRequest{}), unauthorized)
	})
}

// TestQueryIdpsPartialGrant lists connections for a secret whose only grant
// is viewer on one connection: the list answers 200 with that connection only.
//
// No t.Parallel(), for the reason TestListAuthzTeamScopedOnlyPartialView gives:
// the authz list predicate is costly on the Spanner emulator in proportion to
// the rows other tests left behind.
func TestQueryIdpsPartialGrant(t *testing.T) {
	f := newIdpFixture(t)
	granted := f.create(t, helpers.OIDCConnection("granted"))
	hidden := f.create(t, helpers.OIDCConnection("hidden"))

	replaceSecretGrant(t, f.project, domain.NewResourceAssignmentScope(granted.ID))

	listed := f.queryOK(t, &api.QueryIdpsRequest{})
	assert.Equal(t, []string{granted.ID}, idpIDs(listed.Idps))

	// The by-id reads resolve the connection through the resource scope
	// index, so the grant reaches the granted connection and its history.
	got := f.get(t, granted.ID)
	require.IsType(t, &api.IdpResponse{}, got, helpers.MustMarshal(t, got))
	revisions := f.listRevisions(t, api.ListIdpRevisionsParams{IdpID: granted.ID})
	require.IsType(t, &api.ListIdpRevisionsResponse{}, revisions, helpers.MustMarshal(t, revisions))
	assert.Equal(t, []string{granted.RevisionID}, revisionIDs(revisions.(*api.ListIdpRevisionsResponse).Revisions))

	// Another connection of the same project is outside the grant's scope, so
	// it answers like a connection that does not exist (#2112).
	notFound := domain.ErrIDPConnectionNotFound().Code
	hiddenGet := f.get(t, hidden.ID)
	require.IsType(t, &api.GetIdpNotFound{}, hiddenGet, helpers.MustMarshal(t, hiddenGet))
	assertAuthzError(t, hiddenGet, notFound)
	hiddenRevisions := f.listRevisions(t, api.ListIdpRevisionsParams{IdpID: hidden.ID})
	require.IsType(t, &api.ListIdpRevisionsNotFound{}, hiddenRevisions, helpers.MustMarshal(t, hiddenRevisions))
	assertAuthzError(t, hiddenRevisions, notFound)

	// A revision is read through the connection it belongs to, so the grant
	// reaches the granted connection's revision and not the hidden one's; the
	// hidden one is outside the grant's scope and answers exactly as an
	// unknown revision does (#2112).
	revision := f.getRevision(t, granted.RevisionID)
	require.IsType(t, &api.IdpResponse{}, revision, helpers.MustMarshal(t, revision))
	assert.Equal(t, granted.RevisionID, revision.(*api.IdpResponse).RevisionID)
	hiddenRevision := f.getRevision(t, hidden.RevisionID)
	require.IsType(t, &api.GetIdpRevisionNotFound{}, hiddenRevision, helpers.MustMarshal(t, hiddenRevision))
	assertAuthzError(t, hiddenRevision, notFound)
	unknownRevision := f.getRevision(t, "idprev_01KX4SB9C8E1F0N9WD3P2E4YM5")
	require.IsType(t, &api.GetIdpRevisionNotFound{}, unknownRevision, helpers.MustMarshal(t, unknownRevision))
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

func TestUnlinkMyIdentity(t *testing.T) {
	t.Parallel()

	f := newIdpFixture(t)
	google := f.create(t, helpers.OIDCConnection("google"))
	github := helpers.OIDCConnection("github")
	github.DisplayName = "GitHub"
	githubConnection := f.create(t, github)

	userService := harness.EnsureUserService(t)
	newUser := func(t *testing.T, email string) *domain.User {
		t.Helper()
		user, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  f.project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, email),
		})
		require.NoError(t, err)
		return user
	}
	link := func(t *testing.T, connectionID string, user *domain.User, subject string) *domain.IDPIdentityLink {
		t.Helper()
		created := &domain.IDPIdentityLink{ProjectID: f.project.ID, ConnectionID: connectionID, Subject: subject, UserID: user.ID}
		require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateIDPIdentityLink(t.Context(), created))
		return created
	}
	signedIn := func(t *testing.T, user *domain.User) *helpers.ApiClient {
		t.Helper()
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		client.SetSessionToken(harness.SessionToken(t, harness.CreateActiveSession(t, f.project.ID, user.ID)))
		return client
	}
	unlink := func(t *testing.T, client *helpers.ApiClient, id string) api.DeleteMyIdentityLinkRes {
		t.Helper()
		resp, err := client.DeleteMyIdentityLink(t.Context(), api.DeleteMyIdentityLinkParams{IdentityLinkID: api.IdentityLinkID(id)})
		require.NoError(t, err)
		return resp
	}
	remaining := func(t *testing.T, client *helpers.ApiClient) []string {
		t.Helper()
		resp, err := client.ListMyIdentityLinks(t.Context(), api.ListMyIdentityLinksParams{})
		require.NoError(t, err)
		require.IsType(t, &api.ListUserIdentityLinksResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
		var ids []string
		for _, item := range resp.(*api.ListUserIdentityLinksResponseHeaders).Response.IdentityLinks {
			ids = append(ids, item.ID)
		}
		return ids
	}
	refusal := func(t *testing.T, resp api.DeleteMyIdentityLinkRes) (int, string) {
		t.Helper()
		switch refused := resp.(type) {
		case *api.DeleteMyIdentityLinkConflict:
			return http.StatusConflict, string(refused.Type)
		case *api.DeleteMyIdentityLinkNotFound:
			return http.StatusNotFound, string(refused.Type)
		}
		require.Fail(t, "not a refusal", helpers.MustMarshal(t, resp))
		return 0, ""
	}

	t.Run("a user with a password can drop their only link", func(t *testing.T) {
		user := newUser(t, "unlink.password@example.com")
		require.NoError(t, userService.SetPassword(releaseContext(t), service.SetPasswordInput{
			ProjectID: f.project.ID, UserID: user.ID, Password: "a-fine-long-password",
		}))
		only := link(t, google.ID, user, "subject-password")
		client := signedIn(t, user)

		assert.IsType(t, &api.DeleteMyIdentityLinkNoContent{}, unlink(t, client, only.ID))
		assert.Empty(t, remaining(t, client))
	})

	t.Run("the last way to sign in stays", func(t *testing.T) {
		user := newUser(t, "unlink.last@example.com")
		first := link(t, google.ID, user, "subject-last-1")
		second := link(t, githubConnection.ID, user, "subject-last-2")
		client := signedIn(t, user)

		assert.IsType(t, &api.DeleteMyIdentityLinkNoContent{}, unlink(t, client, first.ID))
		assert.Equal(t, []string{second.ID}, remaining(t, client))

		status, code := refusal(t, unlink(t, client, second.ID))
		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, domain.ErrUserLastSignInMethod().Code, code)
		assert.Equal(t, []string{second.ID}, remaining(t, client), "the refused unlink removed nothing")
	})

	t.Run("a session that signed in long ago cannot unlink", func(t *testing.T) {
		user := newUser(t, "unlink.stale@example.com")
		mine := link(t, google.ID, user, "subject-stale-1")
		link(t, githubConnection.ID, user, "subject-stale-2")
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		client.SetSessionToken(harness.SessionToken(t, exchangeAttempt(t, &domain.AuthAttempt{
			ProjectID: f.project.ID,
			Checks: []domain.AuthCheck{
				&domain.AuthFactorUser{UserID: user.ID},
				domain.SetAuthFactorPassword(time.Now().Add(-domain.PersonalAccessTokenSignInWindow - time.Minute)),
			},
		})))

		refused := unlink(t, client, mine.ID)

		require.IsType(t, &api.DeleteMyIdentityLinkForbidden{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.ErrorCode(domain.ErrUserSignInRequired().Code), api.ErrorCode(refused.(*api.DeleteMyIdentityLinkForbidden).Type))
		assert.Len(t, remaining(t, client), 2)
	})

	t.Run("a link the user does not have answers not found", func(t *testing.T) {
		user := newUser(t, "unlink.own@example.com")
		other := newUser(t, "unlink.other@example.com")
		mine := link(t, google.ID, user, "subject-own")
		theirs := link(t, githubConnection.ID, other, "subject-other")
		client := signedIn(t, user)

		status, code := refusal(t, unlink(t, client, "idplink_missing"))
		assert.Equal(t, http.StatusNotFound, status)
		assert.Equal(t, domain.ErrUserIdentityLinkNotFound().Code, code)

		status, _ = refusal(t, unlink(t, client, theirs.ID))
		assert.Equal(t, http.StatusNotFound, status, "another user's link is not reachable")
		assert.Equal(t, []string{mine.ID}, remaining(t, client))
	})

	t.Run("a request without a session or the CSRF header is refused", func(t *testing.T) {
		user := newUser(t, "unlink.refused@example.com")
		mine := link(t, google.ID, user, "subject-refused-1")
		client := signedIn(t, user)

		req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, harness.APIBaseURL(t)+"/users/me/identity_links/"+mine.ID, nil)
		require.NoError(t, err)
		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		noCSRF, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		noCSRF.SetSessionToken(harness.SessionToken(t, harness.CreateActiveSession(t, f.project.ID, user.ID)))
		noCSRF.SetOmitCSRF(true)
		refused := unlink(t, noCSRF, mine.ID)
		require.IsType(t, &api.DeleteMyIdentityLinkForbidden{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(refused.(*api.DeleteMyIdentityLinkForbidden).Type))
		assert.Equal(t, []string{mine.ID}, remaining(t, client), "the link stays")
	})

	releaseOnlyGoogle := func(t *testing.T, deployed idpFixture, google api.IdpResponse) {
		t.Helper()
		schema := authMethodsRevision(t, deployed.project, "sso-only-google", map[string]any{
			"password": map[string]any{"enabled": false},
			"sso":      map[string]any{"enabled": true, "providers": []string{"google"}},
		})
		deployPointers(t, deployed.project, []service.CreateReleasePointer{
			{Kind: domain.ReleasePointerKindSchema, RevisionID: schema},
			{Kind: domain.ReleasePointerKindIDP, RevisionID: google.RevisionID},
		})
	}
	deployedClient := func(t *testing.T, deployed idpFixture, userID string) *helpers.ApiClient {
		t.Helper()
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		client.SetSessionToken(harness.SessionToken(t, harness.CreateActiveSession(t, deployed.project.ID, userID)))
		return client
	}

	t.Run("the deployed schema decides whether a password is a way in", func(t *testing.T) {
		deployed := newIdpFixture(t)
		connection := deployed.create(t, helpers.OIDCConnection("google"))
		createdUnder := signInRevision(t, deployed.project, "password", true)

		user, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  deployed.project.ID,
			SchemaURL:  createdUnder,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "unlink.deployed@example.com"),
		})
		require.NoError(t, err)
		require.NoError(t, userService.SetPassword(releaseContext(t), service.SetPasswordInput{
			ProjectID: deployed.project.ID, UserID: user.ID, Password: "a-fine-long-password",
		}))
		only := &domain.IDPIdentityLink{ProjectID: deployed.project.ID, ConnectionID: connection.ID, Subject: "subject-deployed", UserID: user.ID}
		require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateIDPIdentityLink(t.Context(), only))
		releaseOnlyGoogle(t, deployed, connection)

		status, code := refusal(t, unlink(t, deployedClient(t, deployed, user.ID), only.ID))
		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, domain.ErrUserLastSignInMethod().Code, code)
	})

	t.Run("a linked account of a provider the deployed schema does not enable is refused when it is the last way in", func(t *testing.T) {
		deployed := newIdpFixture(t)
		connection := deployed.create(t, helpers.OIDCConnection("google"))
		other := helpers.OIDCConnection("github")
		other.DisplayName = "GitHub"
		githubConnection := deployed.create(t, other)
		createdUnder := signInRevision(t, deployed.project, "password", true)
		user, err := userService.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  deployed.project.ID,
			SchemaURL:  createdUnder,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "unlink.disabled@example.com"),
		})
		require.NoError(t, err)
		dropped := &domain.IDPIdentityLink{ProjectID: deployed.project.ID, ConnectionID: githubConnection.ID, Subject: "subject-dropped", UserID: user.ID}
		require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateIDPIdentityLink(t.Context(), dropped))
		releaseOnlyGoogle(t, deployed, connection)

		status, code := refusal(t, unlink(t, deployedClient(t, deployed, user.ID), dropped.ID))
		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, domain.ErrUserLastSignInMethod().Code, code)
	})

	t.Run("unlinking records the event", func(t *testing.T) {
		// A claimed project: its events are listed.
		team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
			ProjectID: f.project.ID,
			Name:      helpers.TeamName(),
		})
		require.NoError(t, err)
		harness.SeedOwningTeam(t, f.project.ID, team.ID)
		user := newUser(t, "unlink.event@example.com")
		gone := link(t, google.ID, user, "subject-event-1")
		link(t, githubConnection.ID, user, "subject-event-2")
		client := signedIn(t, user)

		require.IsType(t, &api.DeleteMyIdentityLinkNoContent{}, unlink(t, client, gone.ID))

		params := api.ListEventsParams{
			ProjectID: f.projectID(),
			EventType: []string{"idp.identity_link.deleted"},
			UserID:    api.NewOptString(user.ID),
			Limit:     api.NewOptLimit(5),
		}
		var raw []string
		for pages := 0; pages < 10; pages++ {
			events, err := f.client.ListEvents(t.Context(), params)
			require.NoError(t, err)
			page, ok := events.(*api.ListEventsResponse)
			require.True(t, ok, helpers.MustMarshal(t, events))
			for _, event := range page.Events {
				encoded, err := event.MarshalJSON()
				require.NoError(t, err)
				raw = append(raw, string(encoded))
			}
			token, more := page.NextPageToken.Get()
			if !more {
				break
			}
			params.PageToken = api.NewOptPageToken(token)
		}
		assert.Contains(t, strings.Join(raw, "\n"), "idp.identity_link.deleted")
	})
}
