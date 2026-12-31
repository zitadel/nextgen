//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// updatePasskeyDomain sends the passkey domain as a PATCH, null when it is
// empty.
func updatePasskeyDomain(t *testing.T, client *helpers.ApiClient, projectID, passkeyDomain string) api.UpdateProjectRes {
	t.Helper()
	value := api.NewOptNilString(passkeyDomain)
	if passkeyDomain == "" {
		value.SetToNull()
	}
	resp, err := client.UpdateProject(t.Context(), &api.PatchProjectRequest{PasskeyDomain: value}, api.UpdateProjectParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	return resp
}

func TestUpdateProject_PasskeyDomain(t *testing.T) {
	t.Parallel()
	project, _ := attemptProject(t)
	client := attemptClient(t, project)
	stored := func(t *testing.T) api.OptNilString {
		t.Helper()
		resp, err := client.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ProjectDetailResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.ProjectDetailResponse).PasskeyDomain
	}
	none := api.OptNilString{Set: true, Null: true}
	refused := func(t *testing.T, passkeyDomain string) {
		t.Helper()
		status, code, _, ok := errorResponseParts(t, updatePasskeyDomain(t, client, project.ID, passkeyDomain))
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, domain.ErrProjectPasskeyDomainInvalid().Code, code)
	}

	assert.Equal(t, none, stored(t))

	// The project's origin is https://deployed.acme.test.
	resp := updatePasskeyDomain(t, client, project.ID, "Acme.test")
	require.IsType(t, &api.ProjectDetailResponse{}, resp, helpers.MustMarshal(t, resp))
	assert.Equal(t, api.NewOptNilString("acme.test"), resp.(*api.ProjectDetailResponse).PasskeyDomain)

	refused(t, "https://acme.test")
	refused(t, "vercel.app")

	// A domain of the project counts once it is verified.
	parent := strings.ToLower(helpers.RandString(12)) + ".example.com"
	refused(t, parent)
	res, err := client.AddProjectDomain(t.Context(), &api.AddProjectDomainRequest{Hostname: api.NewOptString("auth." + parent)}, api.AddProjectDomainParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.ProjectDomain{}, res, helpers.MustMarshal(t, res))
	added := res.(*api.ProjectDomain)
	refused(t, parent)
	assert.Equal(t, api.NewOptNilString("acme.test"), stored(t), "a refused update changes nothing")
	harness.DNS.SetTXT(added.DNSRecords[0].Name, added.DNSRecords[0].Value)
	_, err = client.VerifyProjectDomain(t.Context(), api.VerifyProjectDomainParams{ProjectID: api.ProjectID(project.ID), DomainID: added.ID})
	require.NoError(t, err)
	require.IsType(t, &api.ProjectDetailResponse{}, updatePasskeyDomain(t, client, project.ID, parent))
	assert.Equal(t, api.NewOptNilString(parent), stored(t))

	require.IsType(t, &api.ProjectDetailResponse{}, updatePasskeyDomain(t, client, project.ID, ""))
	assert.Equal(t, none, stored(t))
}

// With a passkey domain, a passkey made on one page of the project signs its
// owner in on another page under that domain. A page elsewhere keeps to its
// own hostname.
func TestPasskeyDomain_OnePasskeyForEverySubdomain(t *testing.T) {
	t.Parallel()
	project, team := attemptProject(t)
	client := attemptClient(t, project)
	account := &url.URL{Scheme: "https", Host: "account.acme.test"}
	login := &url.URL{Scheme: "https", Host: "auth.acme.test"}
	elsewhere := &url.URL{Scheme: "https", Host: "acme.example.org"}
	for _, origin := range []*url.URL{account, login, elsewhere} {
		_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: origin.String(), Kind: domain.OriginKindPrimary})
		require.NoError(t, err)
	}
	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passkeyAfterIdentifierFlowDefinition(defaultSchemaURL()),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, helpers.MustMarshal(t, defResp))
	deployPrimary(t, project.ID)
	require.IsType(t, &api.ProjectDetailResponse{}, updatePasskeyDomain(t, client, project.ID, "acme.test"))

	person := passkeyHolder{id: "user_" + helpers.RandString(10), email: helpers.RandString(10) + "@example.com"}
	createAttemptUser(t, project, team, defaultSchemaURL(), person.id, map[string]string{"email": person.email})
	setAttemptPassword(t, project, person.id, enumPassword)
	person.auth = virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(person.id)})
	person.cred = virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	person.auth.AddCredential(person.cred)

	// The passkey is made on the account page.
	session := harness.CreateActiveSession(t, project.ID, person.id)
	attempt := &domain.AuthAttempt{
		ProjectID:  project.ID,
		SessionID:  &session.ID,
		TimeToLive: new(domain.AuthAttemptTTL),
		Checks: []domain.AuthCheck{
			&domain.AuthFactorUser{UserID: person.id},
			domain.SetAuthFactorPassword(time.Now().Add(5 * time.Second)),
		},
	}
	require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateAuthAttempt(t.Context(), attempt))
	signedIn, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	signedIn.SetSessionToken(harness.SessionToken(t, session))
	signedIn.SetSameOrigin(true)
	begun, err := signedIn.CreateMyPasskeyRegistration(t.Context(),
		&api.CreateMyPasskeyRegistrationRequest{AuthAttemptID: api.AttemptID(attempt.ID)},
		api.CreateMyPasskeyRegistrationParams{ProjectID: api.ProjectID(project.ID), Origin: *account})
	require.NoError(t, err)
	require.IsType(t, &api.CreateMyPasskeyRegistrationResponse{}, begun, helpers.MustMarshal(t, begun))
	registration := begun.(*api.CreateMyPasskeyRegistrationResponse)
	options, err := json.Marshal(registration.Options)
	require.NoError(t, err)
	parsed, err := virtualwebauthn.ParseAttestationOptions(string(options))
	require.NoError(t, err)
	assert.Equal(t, "acme.test", parsed.RelyingPartyID)
	rp := virtualwebauthn.RelyingParty{ID: "acme.test", Name: "acme.test", Origin: account.String()}
	var attestation api.CompleteMyPasskeyRegistrationRequestAttestation
	require.NoError(t, json.Unmarshal([]byte(virtualwebauthn.CreateAttestationResponse(rp, person.auth, person.cred, *parsed)), &attestation))
	completed, err := signedIn.CompleteMyPasskeyRegistration(t.Context(),
		&api.CompleteMyPasskeyRegistrationRequest{AuthAttemptID: api.AttemptID(attempt.ID), Attestation: attestation},
		api.CompleteMyPasskeyRegistrationParams{ProjectID: api.ProjectID(project.ID), RegistrationID: registration.RegistrationID})
	require.NoError(t, err)
	require.IsType(t, &api.FinishUserPasskeyRegistrationResponse{}, completed, helpers.MustMarshal(t, completed))

	// It signs in on the login page.
	flow := startEnumFlow(t, client, project, login)
	flow.rpID = "acme.test"
	flow.identify(t, person.email)
	challengeID, requestOptions := flow.issuePasskey(t)
	assert.Equal(t, "acme.test", requestOptions["rpId"])
	resp := flow.assertWith(t, challengeID, requestOptions, person)
	_, ok := resp.HandoffToken.Get()
	assert.True(t, ok, "expected a handoff token: %s", helpers.MustMarshal(t, resp))

	flow = startEnumFlow(t, client, project, elsewhere)
	flow.identify(t, person.email)
	_, requestOptions = flow.issuePasskey(t)
	assert.Equal(t, elsewhere.Hostname(), requestOptions["rpId"])
}

// The sign-in calls of an app that draws its own login follow the passkey
// domain as a flow does.
func TestPasskeyDomain_AppDrawnLogin(t *testing.T) {
	t.Parallel()
	const (
		email         = "ada@example.com"
		password      = "correct-horse-battery-staple"
		passkeyDomain = "example.com"
	)
	turnstile := api.UserCreateConfig{Challenge: api.NewOptUserCreateConfigChallenge(api.UserCreateConfigChallengeTurnstile)}
	newApp := func(t *testing.T, publish func(*testing.T, *domain.Project)) *loginApp {
		t.Helper()
		app := newLoginApp(t, turnstile, publish)
		app.setCaptchaSecret(t)
		require.IsType(t, &api.ProjectDetailResponse{}, updatePasskeyDomain(t, app.client, app.project.ID, passkeyDomain))
		return app
	}
	register := func(t *testing.T, app *loginApp, res any) (virtualwebauthn.Authenticator, virtualwebauthn.Credential) {
		t.Helper()
		step := app.asksPasskey(t, res, api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		assert.Equal(t, passkeyDomain, creation.RelyingPartyID)
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		rp := virtualwebauthn.RelyingParty{ID: passkeyDomain, Name: "Shop", Origin: app.origin}
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)
		return authenticator, credential
	}

	t.Run("a second factor made on one subdomain works on another", func(t *testing.T) {
		t.Parallel()
		app := newApp(t, publishMFAPolicies)
		authenticator, credential := register(t, app, app.signUp(t, email, password, helpers.TurnstileToken+"-factor"))

		app.moveTo(t, "https://auth.example.com")
		step := app.asksPasskey(t, app.signIn(t, email, password), api.SignInActionTypePasskey)
		request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		assert.Equal(t, passkeyDomain, request.RelyingPartyID)
		rp := virtualwebauthn.RelyingParty{ID: passkeyDomain, Name: "Shop", Origin: app.origin}
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)))
	})

	t.Run("an account with only a passkey", func(t *testing.T) {
		t.Parallel()
		app := newApp(t, publishPasskeyOnly)
		register(t, app, app.createSignUp(t, &api.CreateSignUpRequest{
			Attributes: signUpEmail(email),
			Captcha:    api.NewOptString(helpers.TurnstileToken + "-alone"),
		}))
	})
}
