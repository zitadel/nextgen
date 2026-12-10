//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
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

// TestDeclaredApplication follows an application the login config declares
// to the deployment that serves it: the config is its one writer, it goes
// live only once the variable its secret names holds a value, and the client
// lookup reads the revision each deployment pins.
func TestDeclaredApplication(t *testing.T) {
	t.Parallel()
	f := newAppConfigFixture(t)

	shop := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"))
	t.Run("the change is refused while the secret's variable has no value", func(t *testing.T) {
		names := refusedNames(t, f.apply(t, shop), domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, nil).Code)
		assert.JSONEq(t, `["SHOP_WEB_SECRET"]`, names)
	})

	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"SHOP_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("s3cr3t"),
			Secret: true,
		}),
	})
	v1, deploymentID := f.applied(t, f.apply(t, shop), "shop")
	assert.True(t, domain.PrefixApplicationRevision.Matches(v1), v1)

	stored, err := harness.EnsureServiceDB(t).Statements().GetApplicationClientByClientID(t.Context(), f.project, "shop-web")
	require.NoError(t, err)

	t.Run("the application reads back as declared, its client_id as written", func(t *testing.T) {
		resp, err := f.client.GetApplication(t.Context(), api.GetApplicationParams{ProjectID: api.ProjectID(f.project), ApplicationID: stored.ApplicationID})
		require.NoError(t, err)
		require.IsType(t, &api.ApplicationResponse{}, resp, helpers.MustMarshal(t, resp))
		app := resp.(*api.ApplicationResponse)
		assert.True(t, app.Declared)
		assert.Equal(t, v1, app.RevisionID)
		assert.Equal(t, "shop-web", app.Definition.Clients[0].ClientID.Value)
		assert.Equal(t, api.NewOptBool(true), app.Definition.Clients[0].FirstParty, "a declared client is first-party by default")
	})

	t.Run("the live revision reads back by its id", func(t *testing.T) {
		resp, err := f.client.GetApplicationRevision(t.Context(), api.GetApplicationRevisionParams{ProjectID: api.ProjectID(f.project), RevisionID: api.ApplicationRevisionID(v1)})
		require.NoError(t, err)
		require.IsType(t, &api.ApplicationResponse{}, resp, helpers.MustMarshal(t, resp))
		app := resp.(*api.ApplicationResponse)
		assert.Equal(t, stored.ApplicationID, app.ID)
		assert.True(t, app.Declared)
		assert.Equal(t, "${{ SHOP_WEB_SECRET }}", app.Definition.Clients[0].Secret.Value)

		missing, err := f.client.GetApplicationRevision(t.Context(), api.GetApplicationRevisionParams{ProjectID: api.ProjectID(f.project), RevisionID: "apprev_unknown"})
		require.NoError(t, err)
		require.IsType(t, &api.GetApplicationRevisionNotFound{}, missing, helpers.MustMarshal(t, missing))
		assert.Equal(t, api.ErrorCode(domain.ErrApplicationNotFound().Code), missing.(*api.GetApplicationRevisionNotFound).Code)
	})

	servedByV1 := f.servedBy(t, deploymentID)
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
	})

	moved := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"))
	moved.Clients[0].RedirectUris = []string{"https://shop.example.com/auth/callback"}
	v2, deployedV2 := f.applied(t, f.apply(t, moved), "shop")

	t.Run("each deployment serves the revision it pins", func(t *testing.T) {
		assert.NotEqual(t, v1, v2)
		served, err := applications.ServedClient(servedByV1, f.project, "shop-web")
		require.NoError(t, err)
		assert.Equal(t, v1, served.Application.RevisionID)
		assert.Equal(t, []string{"https://web.example.com/callback"}, served.Document.RedirectURIs)

		served, err = applications.ServedClient(f.servedBy(t, deployedV2), f.project, "shop-web")
		require.NoError(t, err)
		assert.Equal(t, []string{"https://shop.example.com/auth/callback"}, served.Document.RedirectURIs)
	})

	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"SHOP_API_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("s3cr3t-api"),
			Secret: true,
		}),
	})
	withAPI := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"), declaredClient("api", "shop-api", "SHOP_API_SECRET"))
	f.applied(t, f.apply(t, withAPI), "shop")

	t.Run("a change may drop a client an earlier one added", func(t *testing.T) {
		dropped, _ := f.applied(t, f.apply(t, moved), "shop")
		assert.Equal(t, v2, dropped, "the revision without the client is reused")
	})

	t.Run("a dropped client keeps its client_id and its variable", func(t *testing.T) {
		renamed := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"), declaredClient("api", "shop-api-2", "SHOP_API_SECRET"))
		blog := api.Application{Slug: "blog", Name: "Blog", Clients: []api.ApplicationClient{declaredClient("web", "blog-web", "SHOP_API_SECRET")}}
		refused := f.apply(t, renamed, blog)
		require.IsType(t, &api.LoginConfigBadRequest{}, refused, helpers.MustMarshal(t, refused))
		resources := refused.(*api.LoginConfigBadRequest).Details.Value.Resources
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

		alone := f.apply(t, blog)
		require.IsType(t, &api.LoginConfigBadRequest{}, alone, helpers.MustMarshal(t, alone))
		resources = alone.(*api.LoginConfigBadRequest).Details.Value.Resources
		require.Len(t, resources, 1, helpers.MustMarshal(t, alone))
		assert.Equal(t, api.ErrorCode(domain.ErrApplicationInvalid(nil, nil).Code), resources[0].Code)
		assert.JSONEq(t, `{"/clients/0/secret":"another client in the project names this variable"}`, string(resources[0].Details.Value["details"]),
			"a variable stays the client's that first named it, though no config serves that client")
	})
}

// TestDeclaredApplicationSecretIsReadLive: a client secret is the variable's
// value now, not the one its login config version froze. setVariables
// rotates it at once, and an undo never brings the replaced secret back.
func TestDeclaredApplicationSecretIsReadLive(t *testing.T) {
	t.Parallel()
	f := newAppConfigFixture(t)
	applications := harness.EnsureApplicationService(t)
	setSecret := func(t *testing.T, value string) {
		t.Helper()
		f.setPrimaryVariables(t, api.UpdateVariablesRequest{
			"SHOP_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
				Value:  api.NewStringVariableScalar(value),
				Secret: true,
			}),
		})
	}
	authenticates := func(t *testing.T, deploymentID, secret string) error {
		t.Helper()
		_, err := applications.AuthenticateClient(f.servedBy(t, deploymentID), f.project, "", "shop-web", secret)
		return err
	}

	setSecret(t, "old-secret")
	_, first := f.applied(t, f.apply(t, shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"))), "shop")
	require.NoError(t, authenticates(t, first, "old-secret"))

	setSecret(t, "new-secret")
	t.Run("a rotation applies to the running version at once", func(t *testing.T) {
		require.NoError(t, authenticates(t, first, "new-secret"))
		assert.ErrorIs(t, authenticates(t, first, "old-secret"), domain.ErrApplicationClientSecretInvalid())
	})

	moved := shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"))
	moved.Clients[0].RedirectUris = []string{"https://shop.example.com/auth/callback"}
	f.applied(t, f.apply(t, moved), "shop")

	t.Run("an undo keeps the current secret", func(t *testing.T) {
		resp, err := f.client.UndoLoginConfig(t.Context(), api.OptUndoLoginConfigReq{}, api.UndoLoginConfigParams{ProjectID: api.ProjectID(f.project)})
		require.NoError(t, err)
		require.IsType(t, &api.LoginConfig{}, resp, helpers.MustMarshal(t, resp))
		live, err := harness.EnsureLiveConfigService(t).Live(t.Context(), f.project)
		require.NoError(t, err)
		require.NotNil(t, live.Deployment)
		served, err := applications.ServedClient(f.servedBy(t, live.Deployment.ID), f.project, "shop-web")
		require.NoError(t, err)
		assert.Equal(t, []string{"https://web.example.com/callback"}, served.Document.RedirectURIs, "the undo went back to the first version")

		require.NoError(t, authenticates(t, live.Deployment.ID, "new-secret"))
		assert.ErrorIs(t, authenticates(t, live.Deployment.ID, "old-secret"), domain.ErrApplicationClientSecretInvalid())
	})
}

// TestSecretTheLiveConfigNamesIsKept: the live config reads a secret on
// every use, so removing it, emptying it or making it plain while a client
// names it is refused with the clients that name it. Rotating it is not, and
// once a config without the reference is applied the secret can go.
func TestSecretTheLiveConfigNamesIsKept(t *testing.T) {
	t.Parallel()
	f := newAppConfigFixture(t)
	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"SHOP_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("s3cr3t"),
			Secret: true,
		}),
	})
	f.applied(t, f.apply(t, shopApplication(declaredClient("web", "shop-web", "SHOP_WEB_SECRET"))), "shop")

	inUse := func(t *testing.T, resp any) {
		t.Helper()
		var body struct {
			Code    string `json:"code"`
			Details struct {
				Details struct {
					Names   []string         `json:"names"`
					Clients []map[string]any `json:"clients"`
				} `json:"details"`
			} `json:"details"`
		}
		require.NoError(t, json.Unmarshal([]byte(helpers.MustMarshal(t, resp)), &body), helpers.MustMarshal(t, resp))
		assert.Equal(t, domain.ErrVariableInUse().Code, body.Code, helpers.MustMarshal(t, resp))
		assert.Equal(t, []string{"SHOP_WEB_SECRET"}, body.Details.Details.Names)
		assert.Equal(t, []map[string]any{{"variable": "SHOP_WEB_SECRET", "application": "shop", "client_id": "shop-web"}}, body.Details.Details.Clients)
	}
	set := func(t *testing.T, body api.UpdateVariablesRequest) api.SetVariablesRes {
		t.Helper()
		res, err := f.client.SetVariables(t.Context(), body, api.SetVariablesParams{ProjectID: api.ProjectID(f.project)})
		require.NoError(t, err)
		return res
	}
	remove := func(t *testing.T) api.DeleteVariableRes {
		t.Helper()
		res, err := f.client.DeleteVariable(t.Context(), api.DeleteVariableParams{ProjectID: api.ProjectID(f.project), VariableName: "SHOP_WEB_SECRET"})
		require.NoError(t, err)
		return res
	}

	t.Run("deleteVariable is refused", func(t *testing.T) {
		res := remove(t)
		require.IsType(t, &api.DeleteVariableErrorResponseStatusCode{}, res, helpers.MustMarshal(t, res))
		assert.Equal(t, http.StatusConflict, res.(*api.DeleteVariableErrorResponseStatusCode).StatusCode)
		inUse(t, res.(*api.DeleteVariableErrorResponseStatusCode).Response)
	})
	t.Run("setVariables may not remove it or make it plain", func(t *testing.T) {
		for name, body := range map[string]api.UpdateVariablesRequest{
			"removed": {"SHOP_WEB_SECRET": api.NewNullVariableInput(struct{}{})},
			"plain":   {"SHOP_WEB_SECRET": api.NewVariableScalarVariableInput(api.NewStringVariableScalar("visible"))},
		} {
			res := set(t, body)
			require.IsType(t, &api.SetVariablesErrorResponseStatusCode{}, res, "%s: %s", name, helpers.MustMarshal(t, res))
			assert.Equal(t, http.StatusConflict, res.(*api.SetVariablesErrorResponseStatusCode).StatusCode, name)
			inUse(t, res.(*api.SetVariablesErrorResponseStatusCode).Response)
		}
	})
	t.Run("a rotation is not refused", func(t *testing.T) {
		res := set(t, api.UpdateVariablesRequest{
			"SHOP_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
				Value:  api.NewStringVariableScalar("rotated"),
				Secret: true,
			}),
		})
		require.IsType(t, &api.VariablesByKind{}, res, helpers.MustMarshal(t, res))
	})
	t.Run("without the reference in the live config it can go", func(t *testing.T) {
		f.setPrimaryVariables(t, api.UpdateVariablesRequest{
			"BLOG_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
				Value:  api.NewStringVariableScalar("blog"),
				Secret: true,
			}),
		})
		// A login config never holds nothing, so the shop goes as the blog comes.
		resp, err := f.client.ApplyLoginConfig(t.Context(), &api.ApplyLoginConfigRequest{
			Set: api.NewOptConfigurationBundle(api.ConfigurationBundle{Applications: []api.Application{
				{Slug: "blog", Name: "Blog", Clients: []api.ApplicationClient{declaredClient("web", "blog-web", "BLOG_WEB_SECRET")}},
			}}),
			Remove: []api.ApplyLoginConfigRequestRemoveItem{{Kind: api.ReleasePointerKindApplication, Handle: "shop"}},
		}, api.ApplyLoginConfigParams{ProjectID: api.ProjectID(f.project)})
		require.NoError(t, err)
		require.IsType(t, &api.LoginConfig{}, resp, helpers.MustMarshal(t, resp))
		res := remove(t)
		require.IsType(t, &api.DeleteVariableNoContent{}, res, helpers.MustMarshal(t, res))
	})
}

// TestDeclaredApplicationDeployVariables covers which variables a declared
// application needs to go live: only its clients' secrets, each stored as a
// secret holding a non-empty string.
func TestDeclaredApplicationDeployVariables(t *testing.T) {
	t.Parallel()
	f := newAppConfigFixture(t)

	blog := api.Application{Slug: "blog", Name: "Blog ${{ BRAND }}", Clients: []api.ApplicationClient{declaredClient("web", "blog-web", "BLOG_WEB_SECRET")}}

	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"BLOG_WEB_SECRET": api.NewVariableScalarVariableInput(api.NewStringVariableScalar("s3cr3t")),
	})
	plain := refusedNames(t, f.apply(t, blog), domain.ErrDeploymentVariablesNotSecret(domain.DeploymentOriginKindPrimary, nil).Code)
	assert.JSONEq(t, `["BLOG_WEB_SECRET"]`, plain)

	for name, value := range map[string]api.VariableScalar{
		"an empty secret":     api.NewStringVariableScalar(""),
		"a non-string secret": api.NewFloat64VariableScalar(42),
	} {
		f.setPrimaryVariables(t, api.UpdateVariablesRequest{
			"BLOG_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{Value: value, Secret: true}),
		})
		unusable := refusedNames(t, f.apply(t, blog), domain.ErrDeploymentVariablesNotSecret(domain.DeploymentOriginKindPrimary, nil).Code)
		assert.JSONEq(t, `["BLOG_WEB_SECRET"]`, unusable, name)
	}

	f.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"BLOG_WEB_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("s3cr3t"),
			Secret: true,
		}),
	})
	require.IsType(t, &api.LoginConfig{}, f.apply(t, blog),
		"a ${{ NAME }} outside a client's secret is served as written and needs no variable")
}

// TestRegisteredApplicationClient finds a registered client at its
// application's newest revision, whatever config the request resolved, and
// authenticates it against the secret registering returned once.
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

// TestDeclaredApplicationRefusals covers what a login config change refuses
// of the applications it declares, each named by its entry in the bundle.
func TestDeclaredApplicationRefusals(t *testing.T) {
	t.Parallel()
	f := newAppConfigFixture(t)
	registered := applicationFixture{project: &domain.Project{ID: f.project}, client: f.client}
	registered.create(t, api.Application{Slug: "crm", Name: "CRM", Clients: []api.ApplicationClient{webClient("web", "crm-web")}})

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
			refused := f.apply(t, tt.applications...)
			require.IsType(t, &api.LoginConfigBadRequest{}, refused, helpers.MustMarshal(t, refused))
			resources := refused.(*api.LoginConfigBadRequest).Details.Value.Resources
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

// appConfigFixture is a project serving its login config on one primary
// origin, and a client holding the project's secret.
type appConfigFixture struct {
	project string
	client  *helpers.ApiClient
}

func newAppConfigFixture(t *testing.T) appConfigFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(),
		[]domain.Origin{{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary}}, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	return appConfigFixture{project: project.ID, client: client}
}

// apply sets applications in the login config.
func (f appConfigFixture) apply(t *testing.T, applications ...api.Application) api.ApplyLoginConfigRes {
	t.Helper()
	resp, err := f.client.ApplyLoginConfig(t.Context(), &api.ApplyLoginConfigRequest{
		Set: api.NewOptConfigurationBundle(api.ConfigurationBundle{Applications: applications}),
	}, api.ApplyLoginConfigParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	return resp
}

// applied asserts the change went live and answers the application's
// revision and the deployment that serves it.
func (f appConfigFixture) applied(t *testing.T, resp api.ApplyLoginConfigRes, slug string) (revisionID, deploymentID string) {
	t.Helper()
	require.IsType(t, &api.LoginConfig{}, resp, helpers.MustMarshal(t, resp))
	revisionID = helpers.LiveRevision(t, resp.(*api.LoginConfig), api.ReleasePointerKindApplication, slug)
	live, err := harness.EnsureLiveConfigService(t).Live(t.Context(), f.project)
	require.NoError(t, err)
	require.NotNil(t, live.Deployment)
	return revisionID, live.Deployment.ID
}

// refusedNames asserts the change was refused with code and answers the
// variable names its details list.
func refusedNames(t *testing.T, resp api.ApplyLoginConfigRes, code string) string {
	t.Helper()
	require.IsType(t, &api.LoginConfigBadRequest{}, resp, helpers.MustMarshal(t, resp))
	refused := resp.(*api.LoginConfigBadRequest)
	require.Equal(t, api.ErrorCode(code), refused.Code)
	var details struct {
		Names json.RawMessage `json:"names"`
	}
	require.NoError(t, json.Unmarshal(refused.Details.Value.AdditionalProps["details"], &details))
	return string(details.Names)
}

func (f appConfigFixture) setPrimaryVariables(t *testing.T, body api.UpdateVariablesRequest) {
	t.Helper()
	res, err := f.client.SetVariables(t.Context(), body, api.SetVariablesParams{
		ProjectID: api.ProjectID(f.project),
		Kind:      api.NewOptVariableKind(api.VariableKindPrimary),
	})
	require.NoError(t, err)
	require.IsType(t, &api.VariablesByKind{}, res, helpers.MustMarshal(t, res))
}

// servedBy is a context resolved to deploymentID, as a request to its origin
// would be.
func (f appConfigFixture) servedBy(t *testing.T, deploymentID string) context.Context {
	t.Helper()
	stmts := harness.EnsureServiceDB(t).Statements()
	deployment, err := stmts.GetDeploymentByID(t.Context(), f.project, deploymentID)
	require.NoError(t, err)
	release, err := stmts.GetReleaseByID(t.Context(), f.project, deployment.ReleaseID)
	require.NoError(t, err)
	return service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{Deployment: deployment, Release: release})
}

// declaredClient is webClient as a login config declares it: with its client_id
// and the variable holding its secret.
func declaredClient(slug, clientID, variable string) api.ApplicationClient {
	client := webClient(slug, clientID)
	client.Secret = api.NewOptString("${{ " + variable + " }}")
	return client
}
