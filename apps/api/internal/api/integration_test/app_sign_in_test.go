//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestAppSignIn covers the calls an application's own server makes for a login
// it draws itself: one call signs up, one call signs in, the rules hold
// whatever the page does, and a second factor adds one call.
func TestAppSignIn(t *testing.T) {
	t.Parallel()
	const (
		email    = "ada@example.com"
		password = "correct-horse-battery-staple"
	)

	t.Run("sign up and in, with the application's captcha", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{
			Open:      api.NewOptBool(true),
			Challenge: api.NewOptUserCreateConfigChallenge(api.UserCreateConfigChallengeTurnstile),
		})
		app.refused(t, app.signUp(t, email, password, helpers.TurnstileToken+"1"), "sign_up.captcha_not_configured")
		app.setCaptchaSecret(t)
		app.refused(t, app.signUp(t, email, password, ""), "sign_up.captcha_refused")
		app.refused(t, app.signUp(t, email, password, "a bot"), "sign_up.captcha_refused")

		app.done(t, app.signUp(t, email, password, helpers.TurnstileToken+"2"))
		app.refused(t, app.signUp(t, "eve@example.com", password, helpers.TurnstileToken+"2"), "sign_up.captcha_refused")

		app.done(t, app.signIn(t, email, password))
		app.refused(t, app.signIn(t, email, "not the password"), "sign_in.refused")
		app.refused(t, app.signIn(t, "nobody@example.com", password), "sign_in.refused")

		app.origin = "https://elsewhere.example.com"
		app.refused(t, app.signIn(t, email, password), "proj.origin_not_allowed")
	})

	t.Run("a closed sign-up refuses whatever the page shows", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(false)})
		app.refused(t, app.signUp(t, email, password, ""), "sign_up.closed")
	})

	t.Run("a second factor is set up at sign-up and asked for at sign-in", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{
			Challenge: api.NewOptUserCreateConfigChallenge(api.UserCreateConfigChallengeTurnstile),
		}, publishMFAEnabled)
		app.setCaptchaSecret(t)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)

		step := app.missingPasskey(t, app.signUp(t, email, password, helpers.TurnstileToken+"3"), api.SignInResponsePasskeyActionCreate)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Passkey.Value.Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)

		step = app.missingPasskey(t, app.signIn(t, email, password), api.SignInResponsePasskeyActionGet)
		request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, step.Passkey.Value.Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)))
	})
}

// loginApp is the server of an application that draws its own login.
type loginApp struct {
	client  *helpers.ApiClient
	project *domain.Project
	origin  string
}

func newLoginApp(t *testing.T, signUp api.UserCreateConfig, publish ...func(*testing.T, *domain.Project)) *loginApp {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	app := &loginApp{project: project, origin: "https://shop.example.com"}
	_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: app.origin, Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	app.client, err = helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, app.client, project)
	for _, p := range publish {
		p(t, project)
	}
	published, err := app.client.PublishPolicy(t.Context(), api.NewUserCreatePolicyInputPublishPolicyRequest(api.UserCreatePolicyInput{
		Policy: api.SignUpPolicyNameSignUp,
		Config: signUp,
	}), api.PublishPolicyParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.Equal(t, signUp, userCreatePolicy(t, published).Config)
	deployPrimary(t, project.ID)
	return app
}

// setCaptchaSecret also deploys, because a deployment freezes the variables.
func (a *loginApp) setCaptchaSecret(t *testing.T) {
	t.Helper()
	res, err := a.client.SetVariables(t.Context(), api.UpdateVariablesRequest{
		"TURNSTILE_SECRET_KEY": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value: api.NewStringVariableScalar(helpers.TurnstileSecret), Secret: true,
		}),
	}, api.SetVariablesParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.VariablesByKind{}, res, helpers.MustMarshal(t, res))
	deployPrimary(t, a.project.ID)
}

func (a *loginApp) signUp(t *testing.T, email, password, captcha string) any {
	t.Helper()
	req := &api.CreateSignUpRequest{
		Origin:     api.AppOrigin(a.origin),
		Attributes: api.CreateSignUpRequestAttributes{"email": jx.Raw(`"` + email + `"`)},
		Password:   password,
	}
	if captcha != "" {
		req.Captcha = api.NewOptString(captcha)
	}
	res, err := a.client.CreateSignUp(t.Context(), req, api.CreateSignUpParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	return res
}

func (a *loginApp) signIn(t *testing.T, email, password string) any {
	t.Helper()
	res, err := a.client.CreateSignIn(t.Context(), &api.CreateSignInRequest{
		Origin: api.AppOrigin(a.origin), Identifier: api.NewOptString(email), Password: api.NewOptString(password),
	}, api.CreateSignInParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	return res
}

func (a *loginApp) verify(t *testing.T, attempt api.AttemptID, credential string) any {
	t.Helper()
	req := &api.VerifySignInRequest{Origin: api.AppOrigin(a.origin)}
	req.Passkey.Set = true
	require.NoError(t, json.Unmarshal([]byte(credential), &req.Passkey.Value))
	res, err := a.client.VerifySignIn(t.Context(), req, api.VerifySignInParams{ProjectID: api.ProjectID(a.project.ID), AttemptID: attempt})
	require.NoError(t, err)
	return res
}

func (a *loginApp) done(t *testing.T, res any) {
	t.Helper()
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	step := res.(*api.SignInResponse)
	assert.Equal(t, api.SignInResponseStateDone, step.State)
	assert.NotEmpty(t, step.SessionToken.Value)
	assert.Empty(t, step.Missing)
}

func (a *loginApp) missingPasskey(t *testing.T, res any, action api.SignInResponsePasskeyAction) *api.SignInResponse {
	t.Helper()
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	step := res.(*api.SignInResponse)
	assert.Equal(t, api.SignInResponseStateInProgress, step.State)
	assert.False(t, step.SessionToken.Set)
	assert.Equal(t, []api.SignInMethod{api.SignInMethodPasskey}, step.Missing)
	require.Equal(t, action, step.Passkey.Value.Action)
	return step
}

func (a *loginApp) refused(t *testing.T, res any, code string) {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	body := helpers.MustMarshal(t, res)
	require.NoError(t, json.Unmarshal([]byte(body), &problem), body)
	assert.Equal(t, code, problem.Code, body)
}
