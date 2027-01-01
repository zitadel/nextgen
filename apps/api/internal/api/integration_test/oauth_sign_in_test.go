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

// signInFixture is a project with one person who can sign in to it, and an
// application with the clients above.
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
		SchemaURL:               defaultSchemaURL(),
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

// requestPage is the login page of one authorization request, in the browser
// the client sent there, with its last answer.
type requestPage struct {
	*visitor
	*api.SignInResponse
	attempt api.AttemptID
}

// open opens the login page for the request with that handle, in a browser
// that holds cookies.
func (f signInFixture) open(t *testing.T, handle string, cookies ...*http.Cookie) requestPage {
	t.Helper()
	person := f.loginOf().visitor(cookies...)
	answer := person.start(t, map[string]any{"auth_request_id": handle, "can": everyScreen})
	return requestPage{visitor: person, SignInResponse: answer, attempt: answer.AttemptID.Value}
}

// next is the page after body.
func (p requestPage) next(t *testing.T, body map[string]any) requestPage {
	t.Helper()
	p.SignInResponse = p.verify(t, p.attempt, body)
	return p
}

// signIn is the page after the person's password: the question whether the
// client may, or the way back to it.
func (p requestPage) signIn(t *testing.T, f signInFixture) requestPage {
	t.Helper()
	return p.next(t, map[string]any{"identifier": f.email, "password": f.password})
}

// asksConsent checks that the page asks whether the client may.
func (p requestPage) asksConsent(t *testing.T) {
	t.Helper()
	require.Equal(t, []api.SignInActionType{api.SignInActionTypeConsent}, actionTypes(p.SignInResponse), helpers.MustMarshal(t, p.SignInResponse))
	assert.False(t, p.HandoffToken.Set, "nobody is signed in yet")
	assert.False(t, p.RedirectTo.Set)
}

// allow answers the question with scopes ticked, or without a word about them
// when they are nil.
func (p requestPage) allow(t *testing.T, scopes []string) requestPage {
	t.Helper()
	return p.next(t, map[string]any{"consent": allowing(scopes)})
}

func allowing(scopes []string) map[string]any {
	consent := map[string]any{"decision": "accept"}
	if scopes != nil {
		consent["scopes"] = scopes
	}
	return consent
}

// backTo is what the browser brings back to redirectURI.
func (p requestPage) backTo(t *testing.T, redirectURI string) url.Values {
	t.Helper()
	require.Equal(t, api.SignInResponseStateDone, p.State, helpers.MustMarshal(t, p.SignInResponse))
	target, err := url.Parse(p.RedirectTo.Value)
	require.NoError(t, err)
	assert.Equal(t, redirectURI, target.Scheme+"://"+target.Host+target.Path)
	assert.Equal(t, "state-of-the-client", target.Query().Get("state"))
	assert.Equal(t, signInIssuerOrigin+"/oauth/"+p.project, target.Query().Get("iss"))
	return target.Query()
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

// exchange signs the browser in, as the login page's server does before the
// browser follows the way back.
func (f signInFixture) exchange(t *testing.T, done requestPage) *http.Cookie {
	t.Helper()
	_, session := f.loginOf().signedIn(t, done.SignInResponse)
	return session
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
// login page with its handle and the cookie that binds it; the person signs in
// there, agrees, and goes back with the code; the browser takes its session;
// and the client's backend buys the token at the token endpoint.
func TestOAuthSignInFromTheAuthorizationEndpointToAToken(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	issuer := signInIssuerOrigin + "/oauth/" + f.project.ID
	// consent is the login page after the password. The person answers in
	// every run, which a remembered consent of an earlier run would skip.
	consent := func(t *testing.T) requestPage {
		t.Helper()
		handle, binding := f.authorize(t, signInPartnerClient, url.Values{"prompt": {"consent"}})
		page := f.open(t, handle, binding)
		assert.Equal(t, "Acme Reports", page.RequestedBy.Value.Name, "the page says who asks from the start")
		asked := page.signIn(t, f)
		asked.asksConsent(t)
		assert.Equal(t, signInPartnerClient, asked.RequestedBy.Value.ClientID)
		return asked
	}

	t.Run("the person allows it", func(t *testing.T) {
		t.Parallel()
		done := consent(t).allow(t, nil)
		code := done.backTo(t, redirectOf(signInPartnerClient)).Get("code")
		f.exchange(t, done)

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
		done := consent(t).allow(t, nil)
		code := done.backTo(t, redirectOf(signInPartnerClient)).Get("code")

		early, body := f.token(t, signInPartnerClient, code)
		require.Equal(t, http.StatusBadRequest, early.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"])

		f.exchange(t, done)
		late, body := f.token(t, signInPartnerClient, code)
		require.Equal(t, http.StatusBadRequest, late.StatusCode, body)
	})

	t.Run("the person refuses", func(t *testing.T) {
		t.Parallel()
		done := consent(t).next(t, map[string]any{"consent": map[string]any{"decision": "deny"}})
		answer := done.backTo(t, redirectOf(signInPartnerClient))
		assert.Equal(t, "access_denied", answer.Get("error"))
		assert.False(t, answer.Has("code"))
		assert.False(t, done.HandoffToken.Set, "nobody is signed in")
	})

	t.Run("prompt=consent asks for the project's own client too", func(t *testing.T) {
		t.Parallel()
		handle, binding := f.authorize(t, signInOwnClient, url.Values{"prompt": {"consent"}})
		asked := f.open(t, handle, binding).signIn(t, f)
		asked.asksConsent(t)
		assert.Equal(t, signInOwnClient, asked.RequestedBy.Value.ClientID)
	})

	// The request's handle is no capability (ADR 081 §8): the login page opens
	// for it only in the browser that holds its cookie, on the issuer's
	// origin. Every refusal reads the same.
	t.Run("only the browser that was sent can answer", func(t *testing.T) {
		t.Parallel()
		handle, binding := f.authorize(t, signInOwnClient, nil)
		_, other := f.authorize(t, signInOwnClient, nil)
		for name, tc := range map[string]struct {
			handle, origin string
			cookies        []*http.Cookie
		}{
			"no cookie":                        {handle: handle, origin: signInIssuerOrigin},
			"the cookie of another request":    {handle: handle, origin: signInIssuerOrigin, cookies: []*http.Cookie{other}},
			"that cookie under the right name": {handle: handle, origin: signInIssuerOrigin, cookies: []*http.Cookie{{Name: binding.Name, Value: other.Value}}},
			"a page on another origin":         {handle: handle, origin: signInOtherOrigin, cookies: []*http.Cookie{binding}},
			"a request that does not exist":    {handle: "authreq_" + strings.Repeat("0", 26), origin: signInIssuerOrigin, cookies: []*http.Cookie{binding}},
		} {
			person := f.loginOf().visitor(tc.cookies...)
			person.origin, person.host = tc.origin, tc.origin
			resp, body := person.post(t, "/projects/"+f.project.ID+"/sign_ins", map[string]any{"auth_request_id": tc.handle})
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s: %s", name, body)
			assert.Equal(t, "sign_in.auth_request_invalid", errorCode(body), name)
		}

		done := f.open(t, handle, binding).signIn(t, f)
		assert.NotEmpty(t, done.backTo(t, redirectOf(signInOwnClient)).Get("code"), "the request is still open for the browser it belongs to")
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
	open := func(session *http.Cookie, set url.Values) requestPage {
		handle, binding := f.authorize(t, signInOwnClient, set)
		return f.open(t, handle, binding, session)
	}

	published, err := f.client.PublishPolicy(t.Context(), api.NewAuthenticationPolicyInputPublishPolicyRequest(api.AuthenticationPolicyInput{
		Policy: api.AuthenticationPolicyNameAuthentication,
		Config: api.AuthenticationConfig{MfaEnforced: api.NewOptBool(false)},
	}), api.PublishPolicyParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.Policy{}, published, helpers.MustMarshal(t, published))
	deployWithOAuth(t, f.project.ID)
	assert.NotEmpty(t, open(passwordCookie, nil).backTo(t, redirectOf(signInOwnClient)).Get("code"), "mfa_enforced: false asks nothing of a password")

	publishMFAPolicies(t, f.project)
	deployWithOAuth(t, f.project.ID)
	assert.NotEmpty(t, open(passkeyCookie, nil).backTo(t, redirectOf(signInOwnClient)).Get("code"), "a passkey with user verification meets mfa_enforced")

	page := open(passwordCookie, nil)
	assert.Equal(t, api.SignInResponseStateInProgress, page.State, "the person signs in")
	assert.False(t, page.RedirectTo.Set, "no code is issued")

	read, err := f.client.GetSession(t.Context(), api.GetSessionParams{ProjectID: api.ProjectID(f.project.ID), SessionID: password.id})
	require.NoError(t, err)
	require.IsType(t, &api.SessionResponse{}, read, helpers.MustMarshal(t, read))
	assert.Equal(t, api.SessionResponseStateActive, read.(*api.SessionResponse).State, "the person is not signed out")

	// A session that would not answer anyway leaves no denial: the hint
	// names someone else, so the policy is not evaluated.
	assert.Equal(t, api.SignInResponseStateInProgress, open(passwordCookie, url.Values{"login_hint": {"someone-else@example.com"}}).State)

	denials := policyDenials(t, f.project.ID)
	require.Len(t, denials, 1, "one for the session the policy stopped, none for the hint")
	require.NotNil(t, denials[0].UserID)
	assert.Equal(t, f.userID, *denials[0].UserID)
	var decision domain.PolicyDecisionPayload
	require.NoError(t, json.Unmarshal(denials[0].Payload, &decision))
	assert.Equal(t, domain.OperationAuthAttemptHandOff, decision.Operation)
	assert.Equal(t, true, decision.Violations["mfa"])
}
