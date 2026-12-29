//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "go.zitadel.com/zitadel/v5/api"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/service"
)

// The clients of the sign-in fixture's application: the project's own, and
// one of a partner, which is what a registered client is unless it says
// otherwise (ADR 082 §3).
const (
	signInOwnClient     = "own"
	signInPartnerClient = "partner"
	// signInKeeperClient is a partner's client that may refresh.
	signInKeeperClient = "keeper"
)

// signInIssuerOrigin is the origin the requests' issuer is on, one of the
// project's own. signInOtherOrigin is another of the project's origins: a
// page there passes the project's origin check and is still not the page the
// authorization endpoint sent the browser to.
const (
	signInIssuerOrigin = primaryOriginForTests
	signInOtherOrigin  = "https://other.acme.test"
)

// signInFixture is a project with a password login flow deployed, one person
// who can sign in to it, and an application with the two clients.
type signInFixture struct {
	project *domain.Project
	// client holds the project's secret, as the app's backend does.
	client *helpers.ApiClient
	// secrets are the registered clients' secrets, by client_id.
	secrets map[string]string
	// applicationID is the application of the registered clients.
	applicationID string
	userID        string
	email         string
	password      string
}

func newSignInFixture(t *testing.T) signInFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
	f := signInFixture{
		project:  project,
		userID:   "user_" + helpers.RandString(10),
		email:    helpers.RandString(10) + "@example.com",
		password: "correct-horse-battery-staple",
	}
	email, err := domain.NewCreateAttribute("email", f.email, domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               schemaURL,
		ID:                      f.userID,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*email},
	}))
	hash, err := harness.EnsureHasher(t).Hash(t.Context(), f.password)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).SetPassword(t.Context(), &domain.SetUserPassword{
		ProjectID: project.ID, UserID: f.userID, EncodedHash: domaintest.Hashed(t, hash),
	}))

	f.client, err = helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, f.client, project)
	published, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passwordLoginFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, published, helpers.MustMarshal(t, published))

	own := webClient(signInOwnClient, signInOwnClient)
	own.FirstParty = api.NewOptBool(true)
	own.GrantTypes = append(own.GrantTypes, api.ApplicationClientGrantTypesItemRefreshToken)
	keeper := webClient(signInKeeperClient, signInKeeperClient)
	keeper.GrantTypes = append(keeper.GrantTypes, api.ApplicationClientGrantTypesItemRefreshToken)
	application, err := f.client.PublishApplication(t.Context(), &api.CreateApplicationRequest{Application: api.Application{
		Slug:    "reports",
		Name:    "Acme Reports",
		Clients: []api.ApplicationClient{own, webClient(signInPartnerClient, signInPartnerClient), keeper},
	}}, api.PublishApplicationParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.PublishApplicationCreated{}, application, helpers.MustMarshal(t, application))
	f.secrets = map[string]string{}
	f.applicationID = application.(*api.PublishApplicationCreated).ID
	for _, secret := range application.(*api.PublishApplicationCreated).ClientSecrets {
		f.secrets[secret.ClientID] = secret.Secret
	}

	for _, origin := range []string{signInIssuerOrigin, signInOtherOrigin} {
		_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: origin, Kind: domain.OriginKindPrimary})
		require.NoError(t, err)
	}
	deployWithOAuth(t, project.ID)
	return f
}

// deployWithOAuth deploys what the project holds now together with OAuth
// settings that turn its issuer on. A release build is the only writer of
// those settings, so one is built for them, and its pointer joins the
// project's others in the release that is deployed.
func deployWithOAuth(t *testing.T, projectID string) {
	t.Helper()
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID: projectID,
		OAuth:     &service.CreateOAuthSettingsInput{ProjectID: projectID, Enabled: true},
	})
	require.NoError(t, err)
	pointers, err := projectContent(t, service.WithAuthzListUnrestricted(t.Context()), projectID).Pointers()
	require.NoError(t, err)
	for _, pointer := range built.Release.Pointers {
		if pointer.Kind == domain.ReleasePointerKindOauth {
			pointers = append(pointers, pointer)
		}
	}
	created, err := harness.EnsureReleaseService(t).Create(t.Context(), service.CreateReleaseInput{
		ProjectID: projectID,
		Pointers:  releasePointers(pointers),
	})
	require.NoError(t, err)
	_, err = harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: projectID,
		ReleaseID: created.Release.ID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
}

// flowAnswer is what the tests read of a flow response.
type flowAnswer struct {
	ID   string `json:"id"`
	Step struct {
		Name     string `json:"name"`
		Purpose  string `json:"purpose"`
		Complete string `json:"complete"`
		Fields   []struct {
			Name     string  `json:"name"`
			Value    *string `json:"value"`
			ReadOnly bool    `json:"read_only"`
		} `json:"fields"`
		Actions []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"actions"`
		Consent *struct {
			Client struct {
				ClientID     string `json:"client_id"`
				Name         string `json:"name"`
				RedirectHost string `json:"redirect_host"`
				DocumentHost string `json:"document_host"`
				Loopback     bool   `json:"loopback"`
			} `json:"client"`
			Resource string `json:"resource"`
			Scopes   []struct {
				Name     string `json:"name"`
				TextKey  string `json:"text_key"`
				Group    string `json:"group"`
				Access   string `json:"access"`
				Selected bool   `json:"selected"`
			} `json:"scopes"`
		} `json:"consent"`
	} `json:"step"`
	Client       *flowClient `json:"client"`
	RedirectURI  string      `json:"redirect_uri"`
	HandoffToken string      `json:"handoff_token"`
}

// flowClient is the client a flow answers, as every response names it.
type flowClient struct {
	ClientID      string `json:"client_id"`
	ApplicationID string `json:"application_id"`
	Name          string `json:"name"`
	RedirectHost  string `json:"redirect_host"`
	DocumentHost  string `json:"document_host"`
	FirstParty    bool   `json:"first_party"`
}

// clientOf is how every response of a flow for a request of the fixture's
// clientID names it.
func (f signInFixture) clientOf(clientID string) *flowClient {
	return &flowClient{
		ClientID:      clientID,
		ApplicationID: f.applicationID,
		Name:          "Acme Reports",
		RedirectHost:  clientID + ".example.com",
		FirstParty:    clientID == signInOwnClient,
	}
}

// redirectOf is where a registered client of the fixture is sent back to.
func redirectOf(clientID string) string { return "https://" + clientID + ".example.com/callback" }

// authorize sends the browser to the authorization endpoint as clientID
// does, with set added to its request, and returns the handle the login page
// gets and the cookie that binds the request to the browser.
func (f signInFixture) authorize(t *testing.T, clientID string, set url.Values) (handle string, binding *http.Cookie) {
	t.Helper()
	query := url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {redirectOf(clientID)},
		"response_type": {"code"},
		"state":         {"state-of-the-client"},
	}
	for k, v := range set {
		query[k] = v
	}
	resp, raw := browser(t, http.MethodGet, "/oauth/"+f.project.ID+"/authorize?"+query.Encode(), nil)
	require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
	location, err := resp.Location()
	require.NoError(t, err)
	assert.Equal(t, signInIssuerOrigin+"/login", location.Scheme+"://"+location.Host+location.Path)
	handle = location.Query().Get("auth_request")
	require.NotEmpty(t, handle)
	require.Len(t, resp.Cookies(), 1)
	binding = resp.Cookies()[0]
	assert.Equal(t, "__Host-_zauth_"+handle, binding.Name)
	return handle, binding
}

// startFromTheClient sends the browser through the authorization endpoint
// for clientID's request, with set added to it, and opens the login page's
// flow with page added to its body and cookies beside the request's binding.
func (f signInFixture) startFromTheClient(t *testing.T, clientID string, set url.Values, page map[string]any, cookies ...*http.Cookie) (*http.Response, flowAnswer) {
	t.Helper()
	handle, binding := f.authorize(t, clientID, set)
	sent := map[string]any{"purpose": "login", "auth_request_id": handle}
	for k, v := range page {
		sent[k] = v
	}
	body, err := json.Marshal(sent)
	require.NoError(t, err)
	resp, raw := browser(t, http.MethodPost, "/api/v1/projects/"+f.project.ID+"/flows", body, append([]*http.Cookie{binding}, cookies...)...)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var flow flowAnswer
	require.NoError(t, json.Unmarshal(raw, &flow))
	return resp, flow
}

// token is clientID's backend buying a token for code at the token
// endpoint.
func (f signInFixture) token(t *testing.T, clientID, code string) (*http.Response, map[string]any) {
	t.Helper()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectOf(clientID)}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+f.project.ID+"/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(f.secrets[clientID]))
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var body map[string]any
	require.NoError(t, json.Unmarshal(raw, &body), string(raw))
	return resp, body
}

// authRequestFor stores an authorization request of clientID as the
// authorization endpoint does, and returns it with the cookie that binds it
// to a browser. The test server is plain http on loopback, where the cookie
// has no prefix.
func authRequestFor(t *testing.T, f signInFixture, clientID string) (*domain.AuthRequest, *http.Cookie) {
	t.Helper()
	request := &domain.AuthRequest{
		ProjectID:   f.project.ID,
		ClientID:    clientID,
		RedirectURI: redirectOf(clientID),
		State:       "state-of-the-client",
		Scopes:      []string{"user.read", "project.read"},
		Resource:    "https://api.acme.test/api/v1",
		Issuer:      signInIssuerOrigin + "/oauth/" + f.project.ID,
	}
	// The person answers the step in every test, which a consent another
	// test remembered would skip for this client. The project's own client
	// is asked none.
	if clientID != signInOwnClient {
		request.Prompt = []string{domain.AuthRequestPromptConsent}
	}
	nonce, err := service.NewAuthRequestService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t)).
		Create(middleware.WithCorrelation(t.Context()), request)
	require.NoError(t, err)
	return request, &http.Cookie{Name: "_zauth_" + request.ID, Value: nonce}
}

// startSignIn opens a login flow for the request from origin, with cookie.
func startSignIn(t *testing.T, f signInFixture, requestID, origin string, cookie *http.Cookie) (*http.Response, []byte) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"purpose": "login", "auth_request_id": requestID})
	require.NoError(t, err)
	return postFlow(t, "/projects/"+f.project.ID+"/flows", body, origin, cookie)
}

// signedIn is a flow after its last submission: the answer, and the cookie
// that continues it.
type signedIn struct {
	flowAnswer
	cookie *http.Cookie
	// project is the project the flow runs in, which its path names.
	project string
}

// submit sends action to the flow and returns what it answers.
func (s signedIn) submit(t *testing.T, action string, fields map[string]any) (*http.Response, []byte) {
	t.Helper()
	submission := map[string]any{"action": action}
	if fields != nil {
		submission["fields"] = fields
	}
	body, err := json.Marshal(submission)
	require.NoError(t, err)
	return postFlow(t, "/projects/"+s.project+"/flows/"+s.ID+"/submit", body, signInIssuerOrigin, s.cookie)
}

// next is submit for a step the flow takes.
func (s signedIn) next(t *testing.T, action string, fields map[string]any) signedIn {
	t.Helper()
	resp, raw := s.submit(t, action, fields)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	next := signedIn{cookie: s.cookie, project: s.project}
	require.NoError(t, json.Unmarshal(raw, &next.flowAnswer))
	// A terminal step clears the cookie; any other one replaces it.
	if next.Step.Complete == "" {
		next.cookie = flowCookieFrom(t, resp)
	}
	return next
}

// signIn runs the password login of a new flow for the request, and returns
// the flow after the password.
func signIn(t *testing.T, f signInFixture, request *domain.AuthRequest, cookie *http.Cookie) signedIn {
	t.Helper()
	resp, opened := startSignIn(t, f, request.ID, signInIssuerOrigin, cookie)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(opened))
	flow := signedIn{cookie: flowCookieFrom(t, resp), project: f.project.ID}
	require.NoError(t, json.Unmarshal(opened, &flow.flowAnswer))
	require.Equal(t, "identifier", flow.Step.Name)
	// Every response names the client the person signs in to (ADR 081 §8.6).
	assert.Equal(t, f.clientOf(request.ClientID), flow.Client)

	flow = flow.next(t, "submit", map[string]any{"email": f.email})
	require.Equal(t, "password", flow.Step.Name)
	assert.Equal(t, f.clientOf(request.ClientID), flow.Client)
	done := flow.next(t, "submit", map[string]any{"x-auth-methods#password": f.password})
	assert.Equal(t, f.clientOf(request.ClientID), done.Client)
	return done
}

// redirected checks the flow ended in a redirect to the request's client,
// and returns what the redirect carries beside the client's state and the
// issuer.
func redirected(t *testing.T, done signedIn, request *domain.AuthRequest) url.Values {
	t.Helper()
	assert.Equal(t, "redirect", done.Step.Complete, "whatever the definition's terminal step says")
	target, err := url.Parse(done.RedirectURI)
	require.NoError(t, err)
	assert.Equal(t, request.RedirectURI, target.Scheme+"://"+target.Host+target.Path)
	query := target.Query()
	assert.Equal(t, "state-of-the-client", query.Get("state"))
	assert.Equal(t, request.Issuer, query.Get("iss"))
	return query
}

func (f signInFixture) redeem(t *testing.T, request *domain.AuthRequest, code string) (string, error) {
	t.Helper()
	issued, err := service.NewAuthRequestService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t)).
		RedeemCode(middleware.WithCorrelation(t.Context()), service.RedeemCodeInput{
			ProjectID:   f.project.ID,
			ClientID:    request.ClientID,
			Code:        code,
			RedirectURI: request.RedirectURI,
		})
	return issued.AccessToken.Reveal(), err
}

// exchange signs the browser in with the flow's handoff, as the login
// component does before it follows the redirect.
func (f signInFixture) exchange(t *testing.T, done signedIn) {
	t.Helper()
	require.NotEmpty(t, done.HandoffToken)
	exchanged, err := f.client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: done.HandoffToken},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, "the exchange was refused")
}

// requireTokenFor checks token is the person's, for the API the request
// named.
func (f signInFixture) requireTokenFor(t *testing.T, request *domain.AuthRequest, token string) {
	t.Helper()
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		Subject  string   `json:"sub"`
		Audience []string `json:"aud"`
		Scope    string   `json:"scope"`
		ClientID string   `json:"client_id"`
	}
	require.NoError(t, json.Unmarshal(payload, &claims))
	assert.Equal(t, f.userID, claims.Subject)
	assert.Equal(t, []string{request.Resource}, claims.Audience)
	assert.Equal(t, "user.read project.read", claims.Scope)
	assert.Equal(t, request.ClientID, claims.ClientID)
}

// TestSignInAnswersAnAuthorizationRequest runs what the authorization
// endpoint starts to its end (ADR 081 §8 and §9): the flow a browser opens
// for the request signs the person in and ends in a redirect to the client
// with the code, and the code buys a token once the browser exchanged the
// flow's handoff for the session.
func TestSignInAnswersAnAuthorizationRequest(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)

	t.Run("the code buys a token once the browser has its session", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInOwnClient)
		done := signIn(t, f, request, cookie)
		query := redirected(t, done, request)
		require.NotEmpty(t, query.Get("code"))
		assert.Nil(t, done.Step.Consent, "the project's own client asks nothing")

		f.exchange(t, done)
		token, err := f.redeem(t, request, query.Get("code"))
		require.NoError(t, err)
		f.requireTokenFor(t, request, token)
	})

	t.Run("without that exchange the code buys nothing", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInOwnClient)
		query := redirected(t, signIn(t, f, request, cookie), request)
		_, err := f.redeem(t, request, query.Get("code"))
		require.ErrorIs(t, err, domain.ErrAuthCodeInvalid(), "the person is signed in nowhere yet")
	})

	t.Run("a request is answered once", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInOwnClient)
		signIn(t, f, request, cookie)

		again, body := startSignIn(t, f, request.ID, signInIssuerOrigin, cookie)
		require.Equal(t, http.StatusBadRequest, again.StatusCode, string(body))
		assert.Equal(t, domain.ErrFlowAuthRequestInvalid().Code, errorCode(body))
	})
}

// TestSignInAsksForConsent covers the step the server puts before the answer
// to a client that is not the project's own (ADR 081 §11): no definition
// holds it, and until the person accepts it the client gets no code and the
// browser no session.
func TestSignInAsksForConsent(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)

	requireConsent := func(t *testing.T, asked flowAnswer) {
		t.Helper()
		assert.Equal(t, "consent", asked.Step.Name)
		assert.Empty(t, asked.Step.Complete)
		assert.Empty(t, asked.RedirectURI)
		assert.Empty(t, asked.HandoffToken)
		require.NotNil(t, asked.Step.Consent)
		assert.Equal(t, signInPartnerClient, asked.Step.Consent.Client.ClientID)
		assert.Equal(t, "Acme Reports", asked.Step.Consent.Client.Name)
		assert.Equal(t, "partner.example.com", asked.Step.Consent.Client.RedirectHost)
		assert.Equal(t, "https://api.acme.test/api/v1", asked.Step.Consent.Resource)
		require.Len(t, asked.Step.Consent.Scopes, 2)
		assert.Equal(t, "user.read", asked.Step.Consent.Scopes[0].Name)
		assert.Equal(t, "consent.scope.user.read", asked.Step.Consent.Scopes[0].TextKey)
		require.Len(t, asked.Step.Actions, 2)
		assert.Equal(t, "accept", asked.Step.Actions[0].Name)
		assert.Equal(t, "deny", asked.Step.Actions[1].Name)
	}

	t.Run("accepting answers the request", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInPartnerClient)
		asked := signIn(t, f, request, cookie)
		requireConsent(t, asked.flowAnswer)

		// A reload shows the step again.
		reload, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.APIBaseURL(t)+"/projects/"+f.project.ID+"/flows/"+asked.ID, nil)
		require.NoError(t, err)
		reload.Header.Set("Origin", signInIssuerOrigin)
		reload.AddCookie(asked.cookie)
		resp, err := http.DefaultClient.Do(reload)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var reloaded flowAnswer
		require.NoError(t, json.Unmarshal(raw, &reloaded))
		requireConsent(t, reloaded)

		// Nothing but its two actions answers it.
		refused, body := asked.submit(t, "submit", nil)
		require.Equal(t, http.StatusBadRequest, refused.StatusCode, string(body))
		assert.Equal(t, domain.ErrFlowInvalidAction().Code, errorCode(body))

		// An accept that names no scopes is refused, since the request asks
		// for an API's: the person chooses those, and the step stays.
		unnamed, body := asked.submit(t, "accept", nil)
		require.Equal(t, http.StatusBadRequest, unnamed.StatusCode, string(body))
		assert.Equal(t, domain.ErrFlowConsentScopesInvalid().Code, errorCode(body))

		done := asked.next(t, "accept", map[string]any{"scopes": []string{"user.read", "project.read"}})
		query := redirected(t, done, request)
		require.NotEmpty(t, query.Get("code"))
		f.exchange(t, done)
		token, err := f.redeem(t, request, query.Get("code"))
		require.NoError(t, err)
		f.requireTokenFor(t, request, token)
	})

	t.Run("denying returns the refusal, signs nobody in and ends the request", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInPartnerClient)
		asked := signIn(t, f, request, cookie)
		requireConsent(t, asked.flowAnswer)

		done := asked.next(t, "deny", nil)
		query := redirected(t, done, request)
		assert.Equal(t, "access_denied", query.Get("error"))
		assert.False(t, query.Has("code"))
		assert.Empty(t, done.HandoffToken)

		again, body := startSignIn(t, f, request.ID, signInIssuerOrigin, cookie)
		require.Equal(t, http.StatusBadRequest, again.StatusCode, string(body))
		assert.Equal(t, domain.ErrFlowAuthRequestInvalid().Code, errorCode(body))
	})
}

// The request's handle is no capability (ADR 081 §8): a flow opens for it
// only from the browser that holds its binding cookie, on the issuer's
// origin. Every refusal reads the same.
func TestSignInRefusesARequestItIsNotBoundTo(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	request, cookie := authRequestFor(t, f, signInOwnClient)

	for name, tc := range map[string]struct {
		requestID string
		origin    string
		cookie    *http.Cookie
	}{
		"no binding cookie":        {requestID: request.ID, origin: signInIssuerOrigin},
		"another browser's nonce":  {requestID: request.ID, origin: signInIssuerOrigin, cookie: &http.Cookie{Name: cookie.Name, Value: "another-nonce"}},
		"a page on another origin": {requestID: request.ID, origin: signInOtherOrigin, cookie: cookie},
		"a request that does not exist": {
			requestID: "authreq_" + strings.Repeat("0", 26), origin: signInIssuerOrigin, cookie: cookie,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resp, body := startSignIn(t, f, tc.requestID, tc.origin, tc.cookie)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(body))
			assert.Equal(t, domain.ErrFlowAuthRequestInvalid().Code, errorCode(body))
		})
	}

	// The request is still open for the browser it is bound to.
	resp, opened := startSignIn(t, f, request.ID, signInIssuerOrigin, cookie)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(opened))
}

// browser sends what a browser on the issuer's origin sends through the proxy
// in front of the server: the origin it is on, as Origin and as the forwarded
// host and scheme, and its cookies.
func browser(t *testing.T, method, path string, body []byte, cookies ...*http.Cookie) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, harness.EnsureTestServer(t).URL+path, bytes.NewReader(body))
	require.NoError(t, err)
	for k, v := range forwarded(t, signInIssuerOrigin, "") {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", signInIssuerOrigin)
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	//egress:allow integration-test harness talking to the server under test
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, raw
}

// TestOAuthSignInFromTheAuthorizationEndpointToAToken is the authorization
// code flow as a client and a browser run it, over HTTP from end to end: the
// authorization endpoint stores the request and sends the browser to the
// login page with its handle and the cookie that binds it; the page's flow
// signs the person in, asks for their consent, and ends in the redirect that
// carries the code; the browser takes its session; and the client's backend
// buys the token at the token endpoint.
func TestOAuthSignInFromTheAuthorizationEndpointToAToken(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	issuer := signInIssuerOrigin + "/oauth/" + f.project.ID
	// The person answers the step in every run, which a remembered consent
	// of an earlier run would skip.
	answersEveryRun := url.Values{"prompt": {"consent"}}

	// step posts to the flow API as the login page does, and returns the
	// answer with the cookie that continues the flow.
	step := func(t *testing.T, path string, body map[string]any, cookies ...*http.Cookie) (flowAnswer, *http.Cookie) {
		t.Helper()
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		resp, answered := browser(t, http.MethodPost, "/api/v1/projects/"+f.project.ID+path, raw, cookies...)
		require.Contains(t, []int{http.StatusOK, http.StatusCreated}, resp.StatusCode, string(answered))
		var answer flowAnswer
		require.NoError(t, json.Unmarshal(answered, &answer))
		if answer.Step.Complete != "" {
			return answer, nil
		}
		return answer, flowCookieFrom(t, resp)
	}
	// consent runs the page's flow up to the consent step.
	consent := func(t *testing.T) (flowAnswer, *http.Cookie) {
		t.Helper()
		handle, binding := f.authorize(t, signInPartnerClient, answersEveryRun)
		flow, cookie := step(t, "/flows", map[string]any{"purpose": "login", "auth_request_id": handle}, binding)
		require.Equal(t, "identifier", flow.Step.Name)
		submit := "/flows/" + flow.ID + "/submit"
		flow, cookie = step(t, submit, map[string]any{"action": "submit", "fields": map[string]string{"email": f.email}}, cookie)
		require.Equal(t, "password", flow.Step.Name)
		flow, cookie = step(t, submit, map[string]any{"action": "submit", "fields": map[string]string{"x-auth-methods#password": f.password}}, cookie)
		require.Equal(t, "consent", flow.Step.Name)
		require.NotNil(t, flow.Step.Consent)
		assert.Equal(t, signInPartnerClient, flow.Step.Consent.Client.ClientID)
		return flow, cookie
	}
	// allowed is a flow the person accepted: its last answer and the code.
	allowed := func(t *testing.T) (flowAnswer, string) {
		t.Helper()
		asked, cookie := consent(t)
		done, _ := step(t, "/flows/"+asked.ID+"/submit", map[string]any{"action": "accept"}, cookie)

		require.Equal(t, "redirect", done.Step.Complete)
		answer, err := url.Parse(done.RedirectURI)
		require.NoError(t, err)
		assert.Equal(t, redirectOf(signInPartnerClient), answer.Scheme+"://"+answer.Host+answer.Path)
		assert.Equal(t, "state-of-the-client", answer.Query().Get("state"))
		assert.Equal(t, issuer, answer.Query().Get("iss"))
		code := answer.Query().Get("code")
		require.NotEmpty(t, code)
		return done, code
	}

	t.Run("the person allows it", func(t *testing.T) {
		t.Parallel()
		done, code := allowed(t)
		f.exchange(t, signedIn{flowAnswer: done})

		resp, body := f.token(t, signInPartnerClient, code)
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.Equal(t, "Bearer", body["token_type"])
		access, ok := body["access_token"].(string)
		require.True(t, ok, body)
		payload, err := base64.RawURLEncoding.DecodeString(strings.Split(access, ".")[1])
		require.NoError(t, err)
		var claims struct {
			Issuer   string   `json:"iss"`
			Subject  string   `json:"sub"`
			Audience []string `json:"aud"`
			ClientID string   `json:"client_id"`
		}
		require.NoError(t, json.Unmarshal(payload, &claims))
		assert.Equal(t, issuer, claims.Issuer)
		assert.Equal(t, f.userID, claims.Subject)
		assert.Equal(t, []string{signInPartnerClient}, claims.Audience)
		assert.Equal(t, signInPartnerClient, claims.ClientID)

		// A code is spent once.
		again, body := f.token(t, signInPartnerClient, code)
		require.Equal(t, http.StatusBadRequest, again.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"])
	})

	// The login page exchanges the handoff before it sends the browser to
	// the client, so a client never holds a code ahead of the session. A
	// code that reaches the token endpoint ahead of it anyway buys nothing,
	// and is spent like any code a client presents.
	t.Run("the code buys nothing before the browser has its session", func(t *testing.T) {
		t.Parallel()
		done, code := allowed(t)

		early, body := f.token(t, signInPartnerClient, code)
		require.Equal(t, http.StatusBadRequest, early.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"])

		f.exchange(t, signedIn{flowAnswer: done})
		late, body := f.token(t, signInPartnerClient, code)
		require.Equal(t, http.StatusBadRequest, late.StatusCode, body)
	})

	t.Run("the person refuses", func(t *testing.T) {
		t.Parallel()
		asked, cookie := consent(t)
		done, _ := step(t, "/flows/"+asked.ID+"/submit", map[string]any{"action": "deny"}, cookie)

		require.Equal(t, "redirect", done.Step.Complete)
		answer, err := url.Parse(done.RedirectURI)
		require.NoError(t, err)
		assert.Equal(t, redirectOf(signInPartnerClient), answer.Scheme+"://"+answer.Host+answer.Path)
		assert.Equal(t, "access_denied", answer.Query().Get("error"))
		assert.Equal(t, "state-of-the-client", answer.Query().Get("state"))
		assert.Equal(t, issuer, answer.Query().Get("iss"))
		assert.False(t, answer.Query().Has("code"))
		assert.Empty(t, done.HandoffToken)
	})

	t.Run("another browser cannot take the request over", func(t *testing.T) {
		t.Parallel()
		handle, _ := f.authorize(t, signInPartnerClient, answersEveryRun)
		_, other := f.authorize(t, signInPartnerClient, answersEveryRun)
		raw, err := json.Marshal(map[string]any{"purpose": "login", "auth_request_id": handle})
		require.NoError(t, err)
		// It holds a binding cookie, of its own request.
		resp, body := browser(t, http.MethodPost, "/api/v1/projects/"+f.project.ID+"/flows", raw, other)
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(body))
		assert.Equal(t, domain.ErrFlowAuthRequestInvalid().Code, errorCode(body))
	})
}

// TestOAuthSignInAsTheRequestAsks is a sign-in shaped by what the client's
// request asks (ADR 081 §8.5), from the authorization endpoint on: its
// login_hint pre-fills the identifier field, a first-party client's
// prompt=consent gets the consent step, and prompt=create starts at the
// project's registration, whatever the page's purpose.
func TestOAuthSignInAsTheRequestAsks(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)

	t.Run("login_hint pre-fills the identifier", func(t *testing.T) {
		t.Parallel()
		_, flow := f.startFromTheClient(t, signInPartnerClient, url.Values{"login_hint": {f.email}}, nil)
		require.Equal(t, "identifier", flow.Step.Name)
		require.Len(t, flow.Step.Fields, 1)
		require.NotNil(t, flow.Step.Fields[0].Value, "the field is pre-filled")
		assert.Equal(t, f.email, *flow.Step.Fields[0].Value)
		assert.False(t, flow.Step.Fields[0].ReadOnly, "the person may sign in as someone else")
	})

	t.Run("prompt=consent asks the project's own client's consent", func(t *testing.T) {
		t.Parallel()
		resp, flow := f.startFromTheClient(t, signInOwnClient, url.Values{"prompt": {"consent"}}, nil)
		require.Equal(t, "identifier", flow.Step.Name)
		in := signedIn{flowAnswer: flow, cookie: flowCookieFrom(t, resp), project: f.project.ID}
		in = in.next(t, "submit", map[string]any{"email": f.email})
		require.Equal(t, "password", in.Step.Name)
		in = in.next(t, "submit", map[string]any{"x-auth-methods#password": f.password})
		require.Equal(t, "consent", in.Step.Name)
		require.NotNil(t, in.Step.Consent)
		assert.Equal(t, signInOwnClient, in.Step.Consent.Client.ClientID)
	})

	t.Run("prompt=create starts at registration", func(t *testing.T) {
		t.Parallel()
		_, flow := f.startFromTheClient(t, signInPartnerClient, url.Values{"prompt": {"create"}}, nil)
		assert.Equal(t, "register", flow.Step.Purpose)
	})
}

// TestOAuthSignInFromALiveSession answers a request from the session the
// browser already holds (ADR 081 §8): someone signed in on the issuer's
// origin gets the client's code at once, without a page, and the code buys a
// token. It keeps what only the whole path shows: the session cookie read on
// POST /flows, the refusal at the client, and a login_hint matched against
// the session's user. The service's and the engine's tests hold the rules
// for prompt, max_age and consent.
func TestOAuthSignInFromALiveSession(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)

	// The person signs in once, for the project's own client, and the
	// browser keeps the session the handoff's exchange sets.
	request, binding := authRequestFor(t, f, signInOwnClient)
	done := signIn(t, f, request, binding)
	require.NotEmpty(t, redirected(t, done, request).Get("code"))
	exchanged, err := f.client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: done.HandoffToken},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, "the exchange was refused")
	set, err := http.ParseSetCookie(exchanged.(*api.SessionWithTokenResponseHeaders).SetCookie)
	require.NoError(t, err)
	// The name the SDK proxy forwards upstream (ADR 073).
	session := &http.Cookie{Name: "__Host-zitadel_session", Value: set.Value}

	// answered checks the flow ended at once in a redirect to clientID, with
	// no handoff and no flow left to continue, and returns what it carries.
	answered := func(t *testing.T, resp *http.Response, flow flowAnswer, clientID string) url.Values {
		t.Helper()
		assert.Equal(t, "redirect", flow.Step.Complete)
		assert.Equal(t, f.clientOf(clientID), flow.Client)
		assert.Empty(t, flow.HandoffToken, "the browser already holds the session")
		assert.Empty(t, resp.Cookies(), "no flow is left to continue")
		target, err := url.Parse(flow.RedirectURI)
		require.NoError(t, err)
		assert.Equal(t, redirectOf(clientID), target.Scheme+"://"+target.Host+target.Path)
		assert.Equal(t, "state-of-the-client", target.Query().Get("state"))
		return target.Query()
	}

	t.Run("a live session answers at once", func(t *testing.T) {
		t.Parallel()
		resp, flow := f.startFromTheClient(t, signInOwnClient, nil, nil, session)
		code := answered(t, resp, flow, signInOwnClient).Get("code")
		require.NotEmpty(t, code)
		redeemed, body := f.token(t, signInOwnClient, code)
		assert.Equal(t, http.StatusOK, redeemed.StatusCode, "the code is bound to the live session: %v", body)
	})
	t.Run("prompt=none without a session is login_required", func(t *testing.T) {
		t.Parallel()
		resp, flow := f.startFromTheClient(t, signInOwnClient, url.Values{"prompt": {"none"}}, nil)
		query := answered(t, resp, flow, signInOwnClient)
		assert.Equal(t, "login_required", query.Get("error"))
		assert.False(t, query.Has("code"))
	})
	t.Run("a login_hint of the session's user answers", func(t *testing.T) {
		t.Parallel()
		resp, flow := f.startFromTheClient(t, signInOwnClient, url.Values{"login_hint": {f.email}}, nil, session)
		assert.NotEmpty(t, answered(t, resp, flow, signInOwnClient).Get("code"))
	})
	t.Run("a login_hint of someone else signs in", func(t *testing.T) {
		t.Parallel()
		_, flow := f.startFromTheClient(t, signInOwnClient, url.Values{"login_hint": {"someone-else@example.com"}}, nil, session)
		assert.Equal(t, "identifier", flow.Step.Name)
	})
	t.Run("a page's hint too long for the flow's cookie is refused", func(t *testing.T) {
		t.Parallel()
		body, err := json.Marshal(map[string]any{"purpose": "login", "hint": map[string]any{"login_name": strings.Repeat("a", 255)}})
		require.NoError(t, err)
		resp, raw := browser(t, http.MethodPost, "/api/v1/projects/"+f.project.ID+"/flows", body)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
		assert.Empty(t, resp.Header.Values("Set-Cookie"))
	})
}

// TestOAuthSignInFromALiveSessionUnderMFA answers a request from a session
// only when the session's checks meet the authentication policy of the
// serving release (#3746, ADR 097 §4.1). The sessions are older than the
// release that sets mfa_enforced. It keeps what only the whole path shows:
// the factors a stored session holds, the release the request is served
// under, and the recorded denial.
func TestOAuthSignInFromALiveSessionUnderMFA(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)
	authenticator := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(f.userID)})
	credential := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	credential.ID = []byte("live-cred-" + helpers.RandString(10))
	authenticator.AddCredential(credential)
	require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
		ProjectID:    f.project.ID,
		UserID:       f.userID,
		CredentialID: base64.RawURLEncoding.EncodeToString(credential.ID),
		PublicKey:    credential.Key.AttestationData(),
		AAGUID:       authenticator.Aaguid[:],
		Transports:   []string{},
		UserVerified: true,
	}))
	// The fixture of the session API's reuse tests signs in, over this
	// project and its user, who has the same password.
	require.Equal(t, reusePassword, f.password)
	reuse := &reuseFixture{
		project: f.project, client: f.client, userID: f.userID, origin: origin,
		rp:            virtualwebauthn.RelyingParty{ID: origin.Hostname(), Name: origin.Hostname(), Origin: origin.String()},
		authenticator: &authenticator, credential: credential,
	}
	signInWith := func(method api.ChallengeMethod) (reusedSession, *http.Cookie) {
		attemptID := newAttempt(t, f.client, f.project)
		verifyAttemptProof(t, f.client, attemptID, api.ChallengeMethodIdentifier, identifierProof(f.email))
		reuse.verify(t, attemptID, method)
		exchanged := reuse.exchange(t, attemptID)
		return reusedSession{id: exchanged.Session.SessionID, token: exchanged.SessionToken},
			&http.Cookie{Name: "__Host-zitadel_session", Value: exchanged.SessionToken}
	}
	password, passwordCookie := signInWith(api.ChallengeMethodPassword)
	_, passkeyCookie := signInWith(api.ChallengeMethodPasskey)
	code := func(flow flowAnswer) string {
		target, err := url.Parse(flow.RedirectURI)
		require.NoError(t, err)
		return target.Query().Get("code")
	}

	published, err := f.client.PublishPolicy(t.Context(), api.NewAuthenticationPolicyInputPublishPolicyRequest(api.AuthenticationPolicyInput{
		Policy: api.AuthenticationPolicyNameAuthentication,
		Config: api.AuthenticationConfig{MfaEnforced: api.NewOptBool(false)},
	}), api.PublishPolicyParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.Policy{}, published, helpers.MustMarshal(t, published))
	deployWithOAuth(t, f.project.ID)
	_, flow := f.startFromTheClient(t, signInOwnClient, nil, nil, passwordCookie)
	assert.NotEmpty(t, code(flow), "mfa_enforced: false asks nothing of a password")

	// A release with mfa_enforced takes only login flows that offer a passkey,
	// so the fixture's flow gets a revision that does.
	withPasskey := passwordPasskeyFlow(t)
	withPasskey.Name = "password-login"
	revised, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{FlowDefinition: withPasskey}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, revised, helpers.MustMarshal(t, revised))
	publishMFAEnforced(t, f.project)
	deployWithOAuth(t, f.project.ID)
	_, flow = f.startFromTheClient(t, signInOwnClient, nil, nil, passkeyCookie)
	assert.Equal(t, "redirect", flow.Step.Complete)
	assert.True(t, strings.HasPrefix(flow.RedirectURI, redirectOf(signInOwnClient)+"?"), flow.RedirectURI)
	assert.NotEmpty(t, code(flow), "a passkey with user verification meets mfa_enforced")

	_, flow = f.startFromTheClient(t, signInOwnClient, nil, nil, passwordCookie)
	assert.Empty(t, flow.Step.Complete, "the person signs in")
	assert.Empty(t, flow.RedirectURI, "no code is issued")

	read, err := f.client.GetSession(t.Context(), api.GetSessionParams{ProjectID: api.ProjectID(f.project.ID), SessionID: password.id})
	require.NoError(t, err)
	require.IsType(t, &api.SessionResponse{}, read, helpers.MustMarshal(t, read))
	assert.Equal(t, api.SessionResponseStateActive, read.(*api.SessionResponse).State, "the person is not signed out")

	// A session that would not answer anyway leaves no denial: the hint
	// names someone else, so the policy is not evaluated.
	_, flow = f.startFromTheClient(t, signInOwnClient, url.Values{"login_hint": {"someone-else@example.com"}}, nil, passwordCookie)
	assert.Empty(t, flow.Step.Complete)

	denials := policyDenials(t, f.project.ID)
	require.Len(t, denials, 1, "one for the session the policy stopped, none for the hint")
	require.NotNil(t, denials[0].UserID)
	assert.Equal(t, f.userID, *denials[0].UserID)
	var decision domain.PolicyDecisionPayload
	require.NoError(t, json.Unmarshal(denials[0].Payload, &decision))
	assert.Equal(t, domain.OperationAuthAttemptHandOff, decision.Operation)
	assert.Equal(t, true, decision.Violations["mfa"])
}
