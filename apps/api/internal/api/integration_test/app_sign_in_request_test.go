//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// everyScreen is what a login page can show that has a screen for everything.
var everyScreen = append(api.SignInCan{api.SignInActionTypeConsent}, everyAction...)

// loginOf is the login page at the project's issuer, which the fixture's
// clients send people to.
func (f signInFixture) loginOf() *loginApp {
	return &loginApp{client: f.client, project: f.project, origin: signInIssuerOrigin}
}

// forRequest opens the login page for a request, from the browser that holds
// its cookie.
func (a *loginApp) forRequest(t *testing.T, id string, cookie *http.Cookie, change ...func(*api.CreateSignInRequest)) *api.SignInResponse {
	t.Helper()
	req := &api.CreateSignInRequest{Can: everyScreen, AuthRequestID: api.NewOptString(id), AuthRequestBinding: api.NewOptString(cookie.Value)}
	for _, c := range change {
		c(req)
	}
	res := a.createSignIn(t, req)
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	return res.(*api.SignInResponse)
}

func (a *loginApp) consent(t *testing.T, attempt api.AttemptID, decision api.VerifySignInRequestConsentDecision, scopes ...string) any {
	t.Helper()
	return a.verifySignIn(t, attempt, &api.VerifySignInRequest{Consent: api.NewOptVerifySignInRequestConsent(api.VerifySignInRequestConsent{Decision: decision, Scopes: scopes})})
}

// sentBack is what the browser brings back to clientID.
func sentBack(t *testing.T, res any, clientID string) url.Values {
	t.Helper()
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	step := res.(*api.SignInResponse)
	require.Equal(t, api.SignInResponseStateDone, step.State, helpers.MustMarshal(t, res))
	target, err := url.Parse(step.RedirectTo.Value)
	require.NoError(t, err)
	assert.Equal(t, redirectOf(clientID), target.Scheme+"://"+target.Host+target.Path)
	assert.Equal(t, "state-of-the-client", target.Query().Get("state"))
	return target.Query()
}

// TestAppSignInForAnotherApplication is the sign-in on the login page an app
// draws itself, for an application that asked for it with OAuth.
func TestAppSignInForAnotherApplication(t *testing.T) {
	t.Parallel()
	const accept, deny = api.VerifySignInRequestConsentDecisionAccept, api.VerifySignInRequestConsentDecisionDeny
	f := newSignInFixture(t)
	app := f.loginOf()

	t.Run("the project's own application gets its code without asking the person", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInOwnClient)
		page := app.forRequest(t, request.ID, cookie)
		assert.Equal(t, api.SignInRequester{
			ClientID: signInOwnClient, ApplicationID: api.NewOptString(f.applicationID), Name: "Acme Reports", RedirectHost: "own.example.com", FirstParty: true,
		}, page.RequestedBy.Value)
		app.refused(t, app.prove(t, page.AttemptID.Value, f.email, "a guess"), "sign_in.refused")
		again := app.verify(t, page.AttemptID.Value, "").(*api.SignInResponse)
		assert.Equal(t, page.RequestedBy, again.RequestedBy, "a page that was loaded again still says who asks")

		res := app.prove(t, page.AttemptID.Value, f.email, f.password)
		app.done(t, res)
		token, err := f.redeem(t, request, sentBack(t, res, signInOwnClient).Get("code"))
		require.NoError(t, err)
		f.requireTokenFor(t, request, token)

		app.refused(t, app.createSignIn(t, &api.CreateSignInRequest{AuthRequestID: api.NewOptString(request.ID), AuthRequestBinding: api.NewOptString(cookie.Value)}), "flow.auth_request_invalid")
	})

	t.Run("a person who mistyped their login name can type another", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInOwnClient)
		page := app.forRequest(t, request.ID, cookie)
		app.refused(t, app.prove(t, page.AttemptID.Value, "typo@example.com", f.password), "sign_in.refused")
		app.done(t, app.prove(t, page.AttemptID.Value, f.email, f.password))
	})

	t.Run("a partner gets the scopes the person ticked", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInPartnerClient)
		page := app.forRequest(t, request.ID, cookie)
		app.refused(t, app.consent(t, page.AttemptID.Value, accept, "user.read"), "att.invalid_state")

		step := app.asks(t, app.prove(t, page.AttemptID.Value, f.email, f.password), api.SignInActionTypeConsent)
		assert.Equal(t, "Acme Reports", step.RequestedBy.Value.Name)
		assert.Equal(t, api.SignInAction{Type: api.SignInActionTypeConsent, Resource: api.NewOptString(request.Resource), Scopes: []api.SignInScope{
			{Name: "user.read", Group: api.NewOptString("user"), Access: api.SignInScopeAccessRead, Selected: true},
			{Name: "project.read", Group: api.NewOptString("project"), Access: api.SignInScopeAccessRead, Selected: true},
		}}, step.Actions[0])
		app.asks(t, app.verify(t, page.AttemptID.Value, ""), api.SignInActionTypeConsent)

		app.refused(t, app.consent(t, page.AttemptID.Value, accept), "flow.consent_scopes_invalid")
		app.refused(t, app.consent(t, page.AttemptID.Value, accept, "user.delete"), "flow.consent_scopes_invalid")
		res := app.consent(t, page.AttemptID.Value, accept, "user.read")
		app.done(t, res)
		token, body := f.token(t, signInPartnerClient, sentBack(t, res, signInPartnerClient).Get("code"))
		require.Equal(t, http.StatusOK, token.StatusCode, body)
		assert.Equal(t, "user.read", body["scope"])
	})

	t.Run("a person who refuses is signed in nowhere", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInPartnerClient)
		page := app.forRequest(t, request.ID, cookie, func(req *api.CreateSignInRequest) {
			req.Identifier, req.Password = api.NewOptString(f.email), api.NewOptString(f.password)
		})
		app.asks(t, page, api.SignInActionTypeConsent)
		res := app.consent(t, page.AttemptID.Value, deny)
		assert.Equal(t, "access_denied", sentBack(t, res, signInPartnerClient).Get("error"))
		assert.False(t, res.(*api.SignInResponse).SessionToken.Set)
		app.refused(t, app.consent(t, page.AttemptID.Value, accept, "user.read"), "flow.auth_request_invalid")
	})

	t.Run("a page without a screen for it signs nobody in", func(t *testing.T) {
		t.Parallel()
		request, cookie := authRequestFor(t, f, signInPartnerClient)
		page := app.forRequest(t, request.ID, cookie, func(req *api.CreateSignInRequest) { req.Can = nil })
		app.refused(t, app.prove(t, page.AttemptID.Value, f.email, f.password), "sign_in.action_not_supported")
		app.refused(t, app.consent(t, page.AttemptID.Value, accept, "user.read"), "att.invalid_state")
	})

	t.Run("only the browser the application sent can answer", func(t *testing.T) {
		t.Parallel()
		request, _ := authRequestFor(t, f, signInOwnClient)
		_, other := authRequestFor(t, f, signInOwnClient)
		for name, req := range map[string]*api.CreateSignInRequest{
			"no cookie":        {AuthRequestID: api.NewOptString(request.ID)},
			"another's cookie": {AuthRequestID: api.NewOptString(request.ID), AuthRequestBinding: api.NewOptString(other.Value)},
			"no such request":  {AuthRequestID: api.NewOptString("authreq_unknown"), AuthRequestBinding: api.NewOptString(other.Value)},
		} {
			t.Run(name, func(t *testing.T) {
				app.refused(t, app.createSignIn(t, req), "flow.auth_request_invalid")
			})
		}
	})

	t.Run("the page opens the way the application asks", func(t *testing.T) {
		t.Parallel()
		handle, cookie := f.authorize(t, signInOwnClient, url.Values{"login_hint": {"maya@acme.com"}, "prompt": {"create"}})
		page := app.forRequest(t, handle, cookie)
		assert.Equal(t, "maya@acme.com", page.Actions[0].Identifier.Value.Value.Value)
		assert.True(t, page.StartWith.Value.SignUp.Value)

		handle, cookie = f.authorize(t, signInOwnClient, url.Values{"login_hint": {"maya@acme.com"}})
		res := app.createSignUp(t, &api.CreateSignUpRequest{Can: everyScreen, AuthRequestID: api.NewOptString(handle), AuthRequestBinding: api.NewOptString(cookie.Value)})
		require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
		signUp := res.(*api.SignInResponse)
		assert.Equal(t, "maya@acme.com", signUp.Fields[0].Value.Value)
		assert.False(t, signUp.StartWith.Set)

		email := helpers.RandString(8) + "@example.com"
		create := &api.CreateSignUpRequest{
			AttemptID: signUp.AttemptID, AuthRequestID: api.NewOptString("authreq_other"),
			Attributes: signUpEmail(email), Password: api.NewOptString("a brand new secret"), Captcha: api.NewOptString(solveCaptcha(t, signUp)),
		}
		app.refused(t, app.createSignUp(t, create), "req.invalid")
		create.AuthRequestID = api.OptString{}
		done := app.createSignUp(t, create)
		app.done(t, done)
		token, body := f.token(t, signInOwnClient, sentBack(t, done, signInOwnClient).Get("code"))
		assert.Equal(t, http.StatusOK, token.StatusCode, body)
	})
}

// TestAppSignInFromASession is a person who is signed in already.
func TestAppSignInFromASession(t *testing.T) {
	t.Parallel()
	const accept = api.VerifySignInRequestConsentDecisionAccept
	f := newSignInFixture(t)
	app := f.loginOf()
	signIn := func(t *testing.T) *api.SignInResponse {
		t.Helper()
		res := app.createSignIn(t, &api.CreateSignInRequest{
			Identifier: api.NewOptString(f.email), Password: api.NewOptString(f.password),
			Client: api.NewOptSignInClient(api.SignInClient{IP: api.NewOptString("203.0.113.9"), UserAgent: api.NewOptString("Maya's phone")}),
		})
		app.done(t, res)
		return res.(*api.SignInResponse)
	}
	with := func(session *api.SignInResponse) func(*api.CreateSignInRequest) {
		return func(req *api.CreateSignInRequest) { req.SessionToken = session.SessionToken }
	}

	t.Run("the session says which device it is on", func(t *testing.T) {
		t.Parallel()
		session, err := harness.EnsureSessionService(t).Get(t.Context(), service.GetSessionInput{ProjectID: f.project.ID, SessionID: string(signIn(t).Session.Value.SessionID)})
		require.NoError(t, err)
		require.NotNil(t, session.UserAgent)
		assert.Equal(t, "203.0.113.9", session.UserAgent.IP)
		assert.Equal(t, "Maya's phone", session.UserAgent.Info["user_agent"])
	})

	t.Run("it answers the project's own application at once", func(t *testing.T) {
		t.Parallel()
		session := signIn(t)
		handle, cookie := f.authorize(t, signInOwnClient, nil)
		page := app.forRequest(t, handle, cookie, with(session))
		assert.False(t, page.AttemptID.Set)
		assert.False(t, page.SessionToken.Set, "the person keeps the session they have")
		token, body := f.token(t, signInOwnClient, sentBack(t, page, signInOwnClient).Get("code"))
		assert.Equal(t, http.StatusOK, token.StatusCode, body)

		handle, cookie = f.authorize(t, signInOwnClient, url.Values{"prompt": {"login"}})
		assert.Equal(t, api.SignInResponseStateInProgress, app.forRequest(t, handle, cookie, with(session)).State, "the application wants a fresh sign-in")
		handle, cookie = f.authorize(t, signInOwnClient, url.Values{"prompt": {"select_account"}})
		assert.Equal(t, api.SignInResponseStateInProgress, app.forRequest(t, handle, cookie, with(session)).State)
	})

	t.Run("a partner is answered once the person agreed before", func(t *testing.T) {
		t.Parallel()
		session := signIn(t)
		silent := url.Values{"prompt": {"none"}}
		handle, cookie := f.authorize(t, signInPartnerClient, silent)
		assert.Equal(t, "consent_required", sentBack(t, app.forRequest(t, handle, cookie, with(session)), signInPartnerClient).Get("error"))

		handle, cookie = f.authorize(t, signInPartnerClient, nil)
		page := app.forRequest(t, handle, cookie, with(session))
		require.Equal(t, api.SignInResponseStateInProgress, page.State)
		app.asks(t, app.prove(t, page.AttemptID.Value, f.email, f.password), api.SignInActionTypeConsent)
		app.done(t, app.consent(t, page.AttemptID.Value, accept))

		handle, cookie = f.authorize(t, signInPartnerClient, silent)
		assert.NotEmpty(t, sentBack(t, app.forRequest(t, handle, cookie, with(session)), signInPartnerClient).Get("code"))
	})

	t.Run("an application that forbids a page gets its answer without one", func(t *testing.T) {
		t.Parallel()
		silent := url.Values{"prompt": {"none"}}
		handle, cookie := f.authorize(t, signInOwnClient, silent)
		page := app.forRequest(t, handle, cookie, func(req *api.CreateSignInRequest) { req.SessionToken = api.NewOptString("a dead token") })
		assert.Equal(t, "login_required", sentBack(t, page, signInOwnClient).Get("error"))
		handle, cookie = f.authorize(t, signInOwnClient, silent)
		res := app.createSignUp(t, &api.CreateSignUpRequest{AuthRequestID: api.NewOptString(handle), AuthRequestBinding: api.NewOptString(cookie.Value)})
		assert.Equal(t, "login_required", sentBack(t, res, signInOwnClient).Get("error"))
	})

	t.Run("max_age asks the same person again", func(t *testing.T) {
		t.Parallel()
		session := signIn(t)
		again := func(session any, maxAge int) any {
			return app.createSignIn(t, &api.CreateSignInRequest{SessionToken: session.(*api.SignInResponse).SessionToken, MaxAge: api.NewOptInt(maxAge)})
		}
		renewed := again(session, 3600)
		app.done(t, renewed)
		app.refused(t, again(session, 3600), "req.invalid")
		app.refused(t, app.createSignIn(t, &api.CreateSignInRequest{SessionToken: api.NewOptString("a dead token")}), "req.invalid")
		app.refused(t, app.createSignIn(t, &api.CreateSignInRequest{MaxAge: api.NewOptInt(0)}), "req.invalid")

		page := app.asks(t, again(renewed, 0), api.SignInActionTypePassword)
		assert.Equal(t, api.SignInResponseReasonProofAgain, page.Reason.Value)
		assert.Equal(t, f.email, page.Actions[0].Identifier.Value.Value.Value)
		assert.True(t, page.Actions[0].Identifier.Value.ReadOnly.Value)
		app.refused(t, app.prove(t, page.AttemptID.Value, "", "a guess"), "sign_in.refused")
		signUp, other := app.askSignUp(t), helpers.RandString(8)+"@example.com"
		app.done(t, app.createSignUp(t, &api.CreateSignUpRequest{
			AttemptID: signUp.AttemptID, Attributes: signUpEmail(other), Password: api.NewOptString("another person's secret"), Captcha: api.NewOptString(solveCaptcha(t, signUp)),
		}))
		app.refused(t, app.prove(t, page.AttemptID.Value, other, "another person's secret"), "sign_in.refused")
		app.asks(t, app.verify(t, page.AttemptID.Value, ""), api.SignInActionTypePassword)
		res := app.prove(t, page.AttemptID.Value, f.email, f.password)
		app.done(t, res)
		assert.Equal(t, session.Session.Value.SessionID, res.(*api.SignInResponse).Session.Value.SessionID, "it is the session the person had")
	})
}

// TestAppSignInContinuesASessionUnderMFA is a session from before the project
// asked for a second factor.
func TestAppSignInContinuesASessionUnderMFA(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	app := f.loginOf()
	res := app.signIn(t, f.email, f.password)
	app.done(t, res)
	session := res.(*api.SignInResponse)
	publishMFAEnforced(t, f.project)
	// The release check wants a passkey in every stored flow then.
	flow := passwordPasskeyFlow(t)
	flow.Name = passwordLoginFlowDefinition(defaultSchemaURL()).Name
	published, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{FlowDefinition: flow}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, published, helpers.MustMarshal(t, published))
	deployWithOAuth(t, f.project.ID)

	handle, cookie := f.authorize(t, signInOwnClient, nil)
	page := app.forRequest(t, handle, cookie, func(req *api.CreateSignInRequest) { req.SessionToken = session.SessionToken })
	assert.Equal(t, api.SignInResponseStateInProgress, page.State, "a password alone is not enough any more")

	page = app.asks(t, app.createSignIn(t, &api.CreateSignInRequest{SessionToken: session.SessionToken}), api.SignInActionTypePassword)
	assert.True(t, page.Actions[0].Identifier.Value.ReadOnly.Value, "whoever holds the browser proves who they are before they add a passkey")
	step := app.asks(t, app.prove(t, page.AttemptID.Value, "", f.password), api.SignInActionTypePasskeyRegister)
	creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
	require.NoError(t, err)
	origin, err := url.Parse(app.origin)
	require.NoError(t, err)
	rp := virtualwebauthn.RelyingParty{ID: origin.Hostname(), Name: "Acme", Origin: app.origin}
	continued := app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *creation))
	app.done(t, continued)
	assert.Equal(t, session.Session.Value.SessionID, continued.(*api.SignInResponse).Session.Value.SessionID)

	handle, cookie = f.authorize(t, signInOwnClient, url.Values{"prompt": {domain.AuthRequestPromptNone}})
	page = app.forRequest(t, handle, cookie, func(req *api.CreateSignInRequest) { req.SessionToken = continued.(*api.SignInResponse).SessionToken })
	assert.NotEmpty(t, sentBack(t, page, signInOwnClient).Get("code"))
}
