//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestDeclaredApplication follows an application a configuration declares
// from its apply to the deployment that serves it: the apply is its one
// writer, it needs the variable its secret names, and the client lookup reads
// the revision each deployment pins.
func TestDeclaredApplication(t *testing.T) {
	t.Parallel()
	f := newDeploymentFixture(t)

	shop := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"))
	t.Run("an apply is refused while the secret's variable has no value", func(t *testing.T) {
		refused := f.applyApplications(t, shop)
		require.IsType(t, &api.SetConfigurationBadRequest{}, refused, helpers.MustMarshal(t, refused))
		missing := refused.(*api.SetConfigurationBadRequest)
		assert.Equal(t, api.ErrorCode(domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, nil).Code), missing.Code)
		assert.Equal(t, []string{"SHOP_WEB_SECRET"}, missing.Details.Value.Names)
		_, err := harness.EnsureServiceDB(t).Statements().GetApplicationClientByClientID(t.Context(), f.project, "shop-web")
		require.Error(t, err, "a refused apply stores no application")
	})

	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"SHOP_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("s3cr3t"),
			Secret: true,
		}),
	})
	requireApplied(t, f.applyApplications(t, shop), true)
	v1 := served(t, f.client, f.project)
	require.Len(t, v1.Pointers, 1)
	assert.Equal(t, api.ReleasePointerKindApplication, v1.Pointers[0].Kind)
	assert.Equal(t, "shop", v1.Pointers[0].Handle)
	assert.True(t, domain.PrefixApplicationRevision.Matches(v1.Pointers[0].RevisionID), v1.Pointers[0].RevisionID)
	deployedV1 := f.live(t)

	stored, err := harness.EnsureServiceDB(t).Statements().GetApplicationClientByClientID(t.Context(), f.project, "shop-web")
	require.NoError(t, err)

	t.Run("the application reads back as declared, its client_id as written", func(t *testing.T) {
		resp, err := f.client.GetApplication(t.Context(), api.GetApplicationParams{ProjectID: api.ProjectID(f.project), ApplicationID: stored.ApplicationID})
		require.NoError(t, err)
		require.IsType(t, &api.ApplicationResponse{}, resp, helpers.MustMarshal(t, resp))
		app := resp.(*api.ApplicationResponse)
		assert.True(t, app.Declared)
		assert.Equal(t, v1.Pointers[0].RevisionID, app.RevisionID)
		assert.Equal(t, "shop-web", app.Definition.Clients[0].ClientID.Value)
		assert.Equal(t, api.NewOptBool(true), app.Definition.Clients[0].FirstParty, "a declared client is first-party by default")
	})

	t.Run("the revision the configuration pins reads back by its id", func(t *testing.T) {
		resp, err := f.client.GetApplicationRevision(t.Context(), api.GetApplicationRevisionParams{ProjectID: api.ProjectID(f.project), RevisionID: api.ApplicationRevisionID(v1.Pointers[0].RevisionID)})
		require.NoError(t, err)
		require.IsType(t, &api.ApplicationResponse{}, resp, helpers.MustMarshal(t, resp))
		app := resp.(*api.ApplicationResponse)
		assert.Equal(t, stored.ApplicationID, app.ID)
		assert.True(t, app.Declared)
		assert.Equal(t, "${{ SHOP_WEB_SECRET }}", app.Definition.Clients[0].Secret.Value)

		missing, err := f.client.GetApplicationRevision(t.Context(), api.GetApplicationRevisionParams{ProjectID: api.ProjectID(f.project), RevisionID: "apprev_unknown"})
		require.NoError(t, err)
		require.IsType(t, &api.GetApplicationRevisionNotFound{}, missing, helpers.MustMarshal(t, missing))
		assert.Equal(t, api.ErrorCode(domain.ErrApplicationNotFound().Code), api.ErrorCode(missing.(*api.GetApplicationRevisionNotFound).Type))
	})

	t.Run("the same files change nothing", func(t *testing.T) {
		requireApplied(t, f.applyApplications(t, shop), false)
		assert.Equal(t, v1.ID, served(t, f.client, f.project).ID)
		assert.Equal(t, deployedV1.ID, f.live(t).ID)
	})

	t.Run("the API may not revise a declared application", func(t *testing.T) {
		resp, err := f.client.PublishApplication(t.Context(), &api.CreateApplicationRequest{Application: shopApplication(webClient("web", ""))},
			api.PublishApplicationParams{ProjectID: api.ProjectID(f.project)})
		require.NoError(t, err)
		require.IsType(t, &api.PublishApplicationConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrApplicationDeclared().Code), api.ErrorCode(resp.(*api.PublishApplicationConflict).Type))
	})

	servedByV1 := f.servedBy(t, deployedV1.ID)
	applications := harness.EnsureApplicationService(t)

	t.Run("the deployment authenticates the client against the variable", func(t *testing.T) {
		served, err := applications.AuthenticateClient(servedByV1, f.project, "", "shop-web", "s3cr3t")
		require.NoError(t, err)
		assert.Equal(t, "web", served.Document.Slug)

		_, err = applications.AuthenticateClient(servedByV1, f.project, "", "shop-web", "guess")
		assert.ErrorIs(t, err, domain.ErrApplicationClientSecretInvalid())
	})

	// The code names the deployment that served its authorization request,
	// and the token endpoint checks the client's secret against that
	// deployment's variable.
	t.Run("the token endpoint authenticates the client against its code's deployment", func(t *testing.T) {
		deploymentID := deployedV1.ID
		requests := service.NewAuthRequestService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t))
		issueAt := func(t *testing.T, deploymentID string) string {
			t.Helper()
			userID := harness.CreateUserWithTeam(t, f.project)
			session := harness.CreateActiveSession(t, f.project, userID)
			request := &domain.AuthRequest{
				ProjectID:    f.project,
				ClientID:     "shop-web",
				RedirectURI:  "https://web.example.com/callback",
				State:        "xyz",
				Issuer:       "https://web.example.com/oauth/" + f.project,
				DeploymentID: deploymentID,
				ReleaseID:    deployedV1.ReleaseID,
			}
			_, err := requests.Create(t.Context(), request)
			require.NoError(t, err)
			code, err := requests.IssueCode(t.Context(), f.project, request.ID, userID, session.ID, nil)
			require.NoError(t, err)
			return code
		}
		issue := func(t *testing.T) string { return issueAt(t, deploymentID) }
		exchange := func(t *testing.T, code, secret string) (*http.Response, map[string]any) {
			t.Helper()
			form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {"https://web.example.com/callback"}}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+f.project+"/token", strings.NewReader(form.Encode()))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.SetBasicAuth("shop-web", url.QueryEscape(secret))
			//egress:allow integration-test harness talking to the server under test
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()
			var body map[string]any
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
			return resp, body
		}

		code := issue(t)
		assert.Equal(t, deploymentID, domain.AuthCodeDeploymentID(code))

		resp, body := exchange(t, code, "guess")
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, body)
		assert.Equal(t, "invalid_client", body["error"])
		assert.Equal(t, `Basic realm="oauth"`, resp.Header.Get("WWW-Authenticate"))

		resp, body = exchange(t, code, "s3cr3t")
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.NotEmpty(t, body["access_token"])

		// The right secret with a code that names another deployment, or none,
		// gets the answer of a wrong secret: no deployment serves the client.
		_, random, _ := strings.Cut(issue(t), ".")
		for _, changed := range []string{"dep_other." + random, random} {
			resp, body := exchange(t, changed, "s3cr3t")
			assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "code %q: %v", changed, body)
			assert.Equal(t, map[string]any{"error": "invalid_client", "error_description": "client authentication failed"}, body)
			assert.Equal(t, `Basic realm="oauth"`, resp.Header.Get("WWW-Authenticate"))
		}

		// The same files applied after the variable changed froze its new
		// value in a second deployment. Each code is checked against its own
		// deployment's value only.
		f.setPrimaryVariables(t, api.UpdateVariablesRequest{
			"SHOP_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
				Value:  api.NewStringVariableScalar("s3cr3t-2"),
				Secret: true,
			}),
		})
		again := f.applyApplications(t, shop)
		requireApplied(t, again, true)
		assert.Equal(t, v1.ID, again.(*api.SetConfigurationResult).Revision.Value, "the files did not change")
		secondID := f.live(t).ID
		require.NotEqual(t, deploymentID, secondID)
		for _, tc := range []struct {
			deploymentID, secret string
			wantStatus           int
		}{
			{deploymentID: deploymentID, secret: "s3cr3t-2", wantStatus: http.StatusUnauthorized},
			{deploymentID: secondID, secret: "s3cr3t", wantStatus: http.StatusUnauthorized},
			{deploymentID: deploymentID, secret: "s3cr3t", wantStatus: http.StatusOK},
			{deploymentID: secondID, secret: "s3cr3t-2", wantStatus: http.StatusOK},
		} {
			resp, body := exchange(t, issueAt(t, tc.deploymentID), tc.secret)
			assert.Equal(t, tc.wantStatus, resp.StatusCode, "deployment %s, secret %s: %v", tc.deploymentID, tc.secret, body)
		}
	})

	moved := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"))
	moved.Clients[0].RedirectUris = []string{"https://shop.example.com/auth/callback"}
	requireApplied(t, f.applyApplications(t, moved), true)
	v2 := served(t, f.client, f.project)

	t.Run("each deployment serves the revision its configuration pins", func(t *testing.T) {
		assert.NotEqual(t, v1.Pointers[0].RevisionID, v2.Pointers[0].RevisionID)
		served, err := applications.ServedClient(servedByV1, f.project, "shop-web")
		require.NoError(t, err)
		assert.Equal(t, v1.Pointers[0].RevisionID, served.Application.RevisionID)
		assert.Equal(t, []string{"https://web.example.com/callback"}, served.Document.RedirectURIs)

		served, err = applications.ServedClient(f.servedBy(t, f.live(t).ID), f.project, "shop-web")
		require.NoError(t, err)
		assert.Equal(t, []string{"https://shop.example.com/auth/callback"}, served.Document.RedirectURIs)
	})

	t.Run("applying an older bundle again reuses its revision", func(t *testing.T) {
		requireApplied(t, f.applyApplications(t, shop), true)
		again := served(t, f.client, f.project)
		assert.Equal(t, v1.ID, again.ID)
		assert.Equal(t, v1.Pointers[0].RevisionID, again.Pointers[0].RevisionID)
	})

	t.Run("a deployment whose release does not pin the application does not serve its client", func(t *testing.T) {
		deployed := f.deploy(t, f.releaseID)
		_, err := applications.ServedClient(f.servedBy(t, deployed.ID), f.project, "shop-web")
		assert.ErrorIs(t, err, domain.ErrApplicationClientNotFound())
	})

	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"SHOP_API_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("api-s3cr3t"),
			Secret: true,
		}),
	})
	withAPI := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"), declaredClient("api", "shop-api", "SHOP_API_SECRET"))
	requireApplied(t, f.applyApplications(t, withAPI), true)

	t.Run("a configuration may drop a client an earlier apply added", func(t *testing.T) {
		requireApplied(t, f.applyApplications(t, moved), true)
		assert.Equal(t, v2.ID, served(t, f.client, f.project).ID, "the revision without the client is reused")
	})

	t.Run("a dropped client keeps its client_id and its variable", func(t *testing.T) {
		renamed := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"), declaredClient("api", "shop-api-2", "SHOP_API_SECRET"))
		blog := api.Application{Slug: "blog", Name: "Blog", Clients: []api.ApplicationClient{declaredClient("web", "blog-web", "SHOP_API_SECRET")}}
		refused := f.applyApplications(t, renamed, blog)
		require.IsType(t, &api.SetConfigurationBadRequest{}, refused, helpers.MustMarshal(t, refused))
		resources := refused.(*api.SetConfigurationBadRequest).Details.Value.Resources
		require.Len(t, resources, 4, helpers.MustMarshal(t, refused))
		// The bundle's two clients naming one variable are both refused.
		assert.Equal(t, api.ErrorCode(domain.ErrApplicationInvalid(nil, nil).Code), resources[0].Code)
		assert.Equal(t, 0, resources[0].Index)
		assert.JSONEq(t, `{"/clients/1/secret":"another client in the release names this variable"}`, string(resources[0].Details.Value["details"]))
		assert.Equal(t, 1, resources[1].Index)
		assert.JSONEq(t, `{"/clients/0/secret":"another client in the release names this variable"}`, string(resources[1].Details.Value["details"]))
		assert.Equal(t, 0, resources[2].Index)
		assert.Equal(t, api.ErrorCode(domain.ErrApplicationFieldImmutable(nil).Code), resources[2].Code)
		assert.Equal(t, 1, resources[3].Index)
		assert.JSONEq(t, `{"/clients/0/secret":"another client in the project names this variable"}`, string(resources[3].Details.Value["details"]))

		alone := f.applyApplications(t, blog)
		require.IsType(t, &api.SetConfigurationBadRequest{}, alone, helpers.MustMarshal(t, alone))
		resources = alone.(*api.SetConfigurationBadRequest).Details.Value.Resources
		require.Len(t, resources, 1, helpers.MustMarshal(t, alone))
		assert.Equal(t, api.ErrorCode(domain.ErrApplicationInvalid(nil, nil).Code), resources[0].Code)
		assert.JSONEq(t, `{"/clients/0/secret":"another client in the project names this variable"}`, string(resources[0].Details.Value["details"]),
			"a variable stays the client's that first named it, though no deployment serves that client")
	})
}

// TestDeclaredApplicationDeployVariables covers which variables an apply
// needs of a declared application: only its clients' secrets, each stored as
// a secret holding a non-empty string.
func TestDeclaredApplicationDeployVariables(t *testing.T) {
	t.Parallel()
	f := newDeploymentFixture(t)

	blog := api.Application{Slug: "blog", Name: "Blog ${{ BRAND }}", Clients: []api.ApplicationClient{declaredClient("web", "blog-web", "BLOG_WEB_SECRET")}}
	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"BLOG_WEB_SECRET": api.NewVariableScalarVariableInput(api.NewStringVariableScalar("s3cr3t")),
	})
	refused := f.applyApplications(t, blog)
	require.IsType(t, &api.SetConfigurationBadRequest{}, refused, helpers.MustMarshal(t, refused))
	plain := refused.(*api.SetConfigurationBadRequest)
	assert.Equal(t, api.ErrorCode(domain.ErrDeploymentVariablesNotSecret(domain.DeploymentOriginKindPrimary, nil).Code), plain.Code)
	assert.Equal(t, []string{"BLOG_WEB_SECRET"}, plain.Details.Value.Names)

	for name, value := range map[string]api.VariableScalar{
		"an empty secret":     api.NewStringVariableScalar(""),
		"a non-string secret": api.NewFloat64VariableScalar(42),
	} {
		f.setPrimaryVariables(t, api.UpdateVariablesRequest{
			"BLOG_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{Value: value, Secret: true}),
		})
		refused := f.applyApplications(t, blog)
		require.IsType(t, &api.SetConfigurationBadRequest{}, refused, name+": "+helpers.MustMarshal(t, refused))
		unusable := refused.(*api.SetConfigurationBadRequest)
		assert.Equal(t, api.ErrorCode(domain.ErrDeploymentVariablesNotSecret(domain.DeploymentOriginKindPrimary, nil).Code), unusable.Code, name)
		assert.Equal(t, []string{"BLOG_WEB_SECRET"}, unusable.Details.Value.Names, name)
	}

	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"BLOG_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("s3cr3t"),
			Secret: true,
		}),
	})
	requireApplied(t, f.applyApplications(t, blog), true)
}

// TestRegisteredApplicationClient finds a registered client at its
// application's newest revision, whatever release the request resolved, and
// authenticates it against the secret the API returned once.
func TestRegisteredApplicationClient(t *testing.T) {
	t.Parallel()
	f := newApplicationFixture(t)
	created := f.create(t, shopApplication(webClient("web", "")))
	require.Len(t, created.ClientSecrets, 1)
	web := created.ClientSecrets[0]
	applications := harness.EnsureApplicationService(t)

	served, err := applications.AuthenticateClient(t.Context(), f.project.ID, "", web.ClientID, web.Secret)
	require.NoError(t, err)
	assert.Equal(t, created.RevisionID, served.Application.RevisionID)

	_, err = applications.AuthenticateClient(t.Context(), f.project.ID, "", web.ClientID, "guess")
	assert.ErrorIs(t, err, domain.ErrApplicationClientSecretInvalid())
	_, err = applications.ServedClient(t.Context(), f.project.ID, "unknown")
	assert.ErrorIs(t, err, domain.ErrApplicationClientNotFound())
}

// TestDeclaredApplicationRefusals covers what an apply refuses of the
// applications a configuration declares, each named by its entry in the
// bundle.
func TestDeclaredApplicationRefusals(t *testing.T) {
	t.Parallel()
	f := newDeploymentFixture(t)

	registered, err := f.client.PublishApplication(t.Context(), &api.CreateApplicationRequest{
		Application: api.Application{Slug: "crm", Name: "CRM", Clients: []api.ApplicationClient{webClient("web", "crm-web")}},
	}, api.PublishApplicationParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	require.IsType(t, &api.PublishApplicationCreated{}, registered, helpers.MustMarshal(t, registered))

	type refusal struct {
		index   int
		code    string
		details string
	}
	tests := []struct {
		name         string
		applications []api.Application
		want         []refusal
	}{
		{
			name:         "a slug the API registered",
			applications: []api.Application{{Slug: "crm", Name: "CRM", Clients: []api.ApplicationClient{declaredClient("web", "crm-web", "CRM_WEB_SECRET")}}},
			want:         []refusal{{code: domain.ErrApplicationRegistered().Code}},
		},
		{
			name:         "a client without its client_id or the variable holding its secret",
			applications: []api.Application{shopApplication(webClient("web", ""))},
			want: []refusal{{
				code:    domain.ErrApplicationInvalid(nil, nil).Code,
				details: `{"/clients/0/client_id":"a client declared in a release sets its client_id","/clients/0/secret":"a confidential client declared in a release names the variable holding its secret"}`,
			}},
		},
		{
			name:         "a client_id a registered client holds",
			applications: []api.Application{shopApplication(declaredClient("web", "crm-web", "SHOP_WEB_SECRET"))},
			want:         []refusal{{code: domain.ErrApplicationClientIDTaken().Code, details: `{"client_id":"crm-web"}`}},
		},
		{
			name: "a client_id and a variable another application in the release has, on both sides",
			applications: []api.Application{
				shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET")),
				{Slug: "blog", Name: "Blog", Clients: []api.ApplicationClient{declaredClient("web", "shop-web", "SHOP_WEB_SECRET")}},
			},
			want: []refusal{
				{index: 0, code: domain.ErrApplicationInvalid(nil, nil).Code, details: `{"/clients/0/client_id":"another client in the release has this client_id","/clients/0/secret":"another client in the release names this variable"}`},
				{index: 1, code: domain.ErrApplicationInvalid(nil, nil).Code, details: `{"/clients/0/client_id":"another client in the release has this client_id","/clients/0/secret":"another client in the release names this variable"}`},
			},
		},
		{
			name: "every refusal of an application at once",
			applications: []api.Application{
				shopApplication(declaredClient("web", "crm-web", "SHARED_SECRET")),
				{Slug: "blog", Name: "Blog", Clients: []api.ApplicationClient{declaredClient("web", "blog-web", "SHARED_SECRET")}},
			},
			want: []refusal{
				{index: 0, code: domain.ErrApplicationInvalid(nil, nil).Code, details: `{"/clients/0/secret":"another client in the release names this variable"}`},
				{index: 1, code: domain.ErrApplicationInvalid(nil, nil).Code, details: `{"/clients/0/secret":"another client in the release names this variable"}`},
				{index: 0, code: domain.ErrApplicationClientIDTaken().Code, details: `{"client_id":"crm-web"}`},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refused := f.applyApplications(t, tt.applications...)
			require.IsType(t, &api.SetConfigurationBadRequest{}, refused, helpers.MustMarshal(t, refused))
			resources := refused.(*api.SetConfigurationBadRequest).Details.Value.Resources
			require.Len(t, resources, len(tt.want), helpers.MustMarshal(t, refused))
			for i, want := range tt.want {
				assert.Equal(t, api.ReleasePointerKindApplication, resources[i].Kind)
				assert.Equal(t, want.index, resources[i].Index)
				assert.Equal(t, tt.applications[want.index].Slug, resources[i].Handle.Value)
				assert.Equal(t, api.ErrorCode(want.code), resources[i].Code)
				if want.details != "" {
					assert.JSONEq(t, want.details, string(resources[i].Details.Value["details"]))
				}
			}
		})
	}
}

// applyApplications applies a configuration of applications alone.
func (f deploymentFixture) applyApplications(t *testing.T, applications ...api.Application) api.SetConfigurationRes {
	t.Helper()
	return f.apply(t, api.ConfigurationBundle{Applications: applications})
}

// declaredClient is webClient as a configuration declares it: with its client_id
// and the variable holding its secret.
func declaredClient(slug, clientID, variable string) api.ApplicationClient {
	client := webClient(slug, clientID)
	client.Secret = api.NewOptString("${{ " + variable + " }}")
	return client
}
