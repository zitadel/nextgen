//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

func TestApplicationAccess(t *testing.T) {
	t.Parallel()
	owner := newApplicationFixture(t)
	app := owner.create(t, shopApplication(webClient("web", "")))

	t.Run("a caller without access to the project gets 404", func(t *testing.T) {
		outsider := newApplicationFixture(t)
		// The outsider's own secret, pointed at the owner's project.
		outsider.project = owner.project

		notFound := domain.ErrApplicationNotFound().Code
		assertAuthzError(t, outsider.get(t, app.ID), notFound)
		assertAuthzError(t, outsider.query(t, &api.QueryApplicationsRequest{}), notFound)
	})

	t.Run("a viewer reads but cannot write", func(t *testing.T) {
		viewer := newApplicationFixture(t)
		own := viewer.create(t, shopApplication(webClient("web", "")))
		replaceSecretGrant(t, viewer.project, domain.NewProjectAssignmentScope())

		resp := viewer.get(t, own.ID)
		require.IsType(t, &api.ApplicationResponse{}, resp, helpers.MustMarshal(t, resp))
		listed := viewer.query(t, &api.QueryApplicationsRequest{})
		require.IsType(t, &api.QueryApplicationsResponse{}, listed, helpers.MustMarshal(t, listed))
	})

	// The Console holds only its session cookie: the grant on the project is
	// what admits it, and a session without one learns nothing.
	t.Run("a signed-in project admin reads with their session", func(t *testing.T) {
		adminID, _ := harness.CreateUserOwnedByTeam(t, harness.EnsurePlatformProject(t).ID)
		harness.SeedProjectAdmin(t, owner.project.ID, adminID)
		admin := applicationFixture{project: owner.project, client: sessionClientForUser(t, adminID)}

		resp := admin.get(t, app.ID)
		require.IsType(t, &api.ApplicationResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, app.ID, resp.(*api.ApplicationResponse).ID)

		listed := admin.query(t, &api.QueryApplicationsRequest{})
		require.IsType(t, &api.QueryApplicationsResponse{}, listed, helpers.MustMarshal(t, listed))
		require.Len(t, listed.(*api.QueryApplicationsResponse).Applications, 1)
		assert.Equal(t, app.ID, listed.(*api.QueryApplicationsResponse).Applications[0].ID)
	})

	t.Run("a session without access to the project gets 404", func(t *testing.T) {
		strangerID, _ := harness.CreateUserOwnedByTeam(t, harness.EnsurePlatformProject(t).ID)
		stranger := applicationFixture{project: owner.project, client: sessionClientForUser(t, strangerID)}

		assertAuthzError(t, stranger.get(t, app.ID), domain.ErrApplicationNotFound().Code)
		assertAuthzError(t, stranger.query(t, &api.QueryApplicationsRequest{}), domain.ErrApplicationNotFound().Code)
	})

	t.Run("unauthenticated calls are rejected", func(t *testing.T) {
		anonymous, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		f := applicationFixture{project: owner.project, client: anonymous}

		unauthorized := domain.ErrAuthUnauthorized(nil).Code
		assertAuthzError(t, f.get(t, app.ID), unauthorized)
		assertAuthzError(t, f.query(t, &api.QueryApplicationsRequest{}), unauthorized)
	})
}

// TestQueryApplications lists a project holding one application its login
// config declares and one registered through the service.
func TestQueryApplications(t *testing.T) {
	t.Parallel()
	f := newApplicationFixture(t)
	helpers.ApplyLoginConfig(t, f.client, api.ProjectID(f.project.ID), api.ConfigurationBundle{
		Applications: []api.Application{shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"))},
	})
	registered := f.create(t, api.Application{Slug: "crm", Name: "CRM", Clients: []api.ApplicationClient{webClient("web", "")}})
	require.Len(t, registered.ClientSecrets, 1)

	queryOK := func(t *testing.T, req *api.QueryApplicationsRequest) *api.QueryApplicationsResponse {
		t.Helper()
		resp := f.query(t, req)
		require.IsType(t, &api.QueryApplicationsResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.QueryApplicationsResponse)
	}

	t.Run("declared and registered applications both appear, marked as such", func(t *testing.T) {
		listed := queryOK(t, &api.QueryApplicationsRequest{})
		require.Len(t, listed.Applications, 2)
		// The default order is created_at ascending.
		assert.Equal(t, "shop", listed.Applications[0].Slug)
		assert.True(t, listed.Applications[0].Declared)
		assert.Equal(t, registered.ID, listed.Applications[1].ID)
		assert.False(t, listed.Applications[1].Declared)
		assert.False(t, listed.NextPageToken.Set)
	})

	t.Run("no client secret is returned", func(t *testing.T) {
		body := helpers.MustMarshal(t, queryOK(t, &api.QueryApplicationsRequest{}))
		assert.NotContains(t, body, registered.ClientSecrets[0].Secret)
		assert.NotContains(t, body, "client_secrets")
	})

	t.Run("a limit pages through the applications", func(t *testing.T) {
		first := queryOK(t, &api.QueryApplicationsRequest{Limit: api.NewOptLimit(1)})
		require.Len(t, first.Applications, 1)
		assert.Equal(t, "shop", first.Applications[0].Slug)
		require.True(t, first.NextPageToken.Set)

		second := queryOK(t, &api.QueryApplicationsRequest{Limit: api.NewOptLimit(1), PageToken: first.NextPageToken})
		require.Len(t, second.Applications, 1)
		assert.Equal(t, registered.ID, second.Applications[0].ID)
		assert.False(t, second.NextPageToken.Set)
	})

	t.Run("a slug filter selects one application", func(t *testing.T) {
		listed := queryOK(t, &api.QueryApplicationsRequest{Filter: []api.QueryApplicationsRequestFilterItem{{
			Field:     api.ApplicationFilterFieldSlug,
			Operation: api.FilterOperationEquals,
			Value:     api.NewOptFilterValue(api.NewStringFilterValue("crm")),
		}}})
		require.Len(t, listed.Applications, 1)
		assert.Equal(t, registered.ID, listed.Applications[0].ID)
	})

	t.Run("descending by slug reverses the order", func(t *testing.T) {
		listed := queryOK(t, &api.QueryApplicationsRequest{Sorting: api.NewOptQueryApplicationsRequestSorting(api.QueryApplicationsRequestSorting{
			Field:     api.ApplicationSortFieldSlug,
			Direction: api.SortDirectionDesc,
		})})
		require.Len(t, listed.Applications, 2)
		assert.Equal(t, "shop", listed.Applications[0].Slug)
		assert.Equal(t, "crm", listed.Applications[1].Slug)
	})
}

// applicationFixture is a project, removed when the test ends, and a client
// holding that project's secret.
type applicationFixture struct {
	project *domain.Project
	client  *helpers.ApiClient
}

func newApplicationFixture(t *testing.T) applicationFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	return applicationFixture{project: project, client: client}
}

// registeredApplication is what registering an application answers: its
// ids, and each new client's secret, once.
type registeredApplication struct {
	ID            string
	RevisionID    string
	ClientSecrets []service.ApplicationClientSecret
}

// create registers app in the project through the application service: no
// operation registers one any more, the login config declares them.
func (f applicationFixture) create(t *testing.T, app api.Application) registeredApplication {
	t.Helper()
	document, err := app.MarshalJSON()
	require.NoError(t, err)
	out, err := harness.EnsureApplicationService(t).CreateOrReviseRegistered(t.Context(), f.project.ID, document, "")
	require.NoError(t, err)
	return registeredApplication{ID: out.Application.ID, RevisionID: out.Application.RevisionID, ClientSecrets: out.Secrets}
}

func (f applicationFixture) get(t *testing.T, id string) api.GetApplicationRes {
	t.Helper()
	resp, err := f.client.GetApplication(t.Context(), api.GetApplicationParams{ProjectID: api.ProjectID(f.project.ID), ApplicationID: id})
	require.NoError(t, err)
	return resp
}

func (f applicationFixture) query(t *testing.T, req *api.QueryApplicationsRequest) api.QueryApplicationsRes {
	t.Helper()
	resp, err := f.client.QueryApplications(t.Context(), req, api.QueryApplicationsParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	return resp
}

func shopApplication(clients ...api.ApplicationClient) api.Application {
	return api.Application{Slug: "shop", Name: "Shop", Clients: clients}
}

// webClient is a confidential authorization_code client; an empty clientID
// leaves the id to the server.
func webClient(slug, clientID string) api.ApplicationClient {
	client := api.ApplicationClient{
		Slug:         slug,
		Type:         api.ApplicationClientTypeConfidential,
		GrantTypes:   []api.ApplicationClientGrantTypesItem{api.ApplicationClientGrantTypesItemAuthorizationCode},
		RedirectUris: []string{"https://" + slug + ".example.com/callback"},
	}
	if clientID != "" {
		client.ClientID = api.NewOptString(clientID)
	}
	return client
}
