//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// signInCookiePrefix is what the name of a sign-in's cookie starts with on an
// https origin, before the sign-in's id.
const signInCookiePrefix = "__Host-_zsignin_"

// visitor is a person's browser on the login page, behind the proxy in front of
// the server: it sends the page's origin and its cookies, oldest first, and
// holds no secret.
type visitor struct {
	project, origin, host string
	cookies               []*http.Cookie
	headers               http.Header
}

func (a *loginApp) visitor(cookies ...*http.Cookie) *visitor {
	return &visitor{project: a.project.ID, origin: a.origin, host: a.origin, cookies: cookies, headers: http.Header{"User-Agent": {"Maya's phone"}}}
}

func (v *visitor) post(t *testing.T, path string, body any) (*http.Response, []byte) {
	t.Helper()
	sent, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.APIBaseURL(t)+path, bytes.NewReader(sent))
	require.NoError(t, err)
	req.Header = v.headers.Clone()
	req.Header.Set("Content-Type", "application/json")
	for name, value := range forwarded(t, v.host, "") {
		req.Header.Set(name, value)
	}
	if v.origin != "" {
		req.Header.Set("Origin", v.origin)
	}
	for _, cookie := range v.cookies {
		req.AddCookie(cookie)
	}
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	for _, set := range resp.Cookies() {
		v.cookies = slices.DeleteFunc(v.cookies, func(c *http.Cookie) bool { return c.Name == set.Name })
		if set.MaxAge >= 0 {
			v.cookies = append(v.cookies, set)
		}
	}
	return resp, raw
}

// answered reads what every answer to a browser has in common: it is not
// stored, and holds no session.
func answered(t *testing.T, resp *http.Response, raw []byte) *api.SignInResponse {
	t.Helper()
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Equal(t, "private, no-store", resp.Header.Get("Cache-Control"))
	var answer api.SignInResponse
	require.NoError(t, answer.UnmarshalJSON(raw), string(raw))
	assert.False(t, answer.SessionToken.Set, "a browser never gets the session's token")
	assert.False(t, answer.Session.Set)
	return &answer
}

func (v *visitor) start(t *testing.T, body map[string]any) *api.SignInResponse {
	t.Helper()
	resp, raw := v.post(t, "/projects/"+v.project+"/sign_ins", body)
	return answered(t, resp, raw)
}

func (v *visitor) verify(t *testing.T, attempt api.AttemptID, body map[string]any) *api.SignInResponse {
	t.Helper()
	resp, raw := v.post(t, v.verifyPath(attempt), body)
	return answered(t, resp, raw)
}

func (v *visitor) verifyPath(attempt api.AttemptID) string {
	return "/projects/" + v.project + "/sign_ins/" + string(attempt) + "/verify"
}

// refused checks that the server takes the call no further.
func (v *visitor) refused(t *testing.T, path string, body map[string]any, status int, code string) {
	t.Helper()
	resp, raw := v.post(t, path, body)
	assert.Equal(t, status, resp.StatusCode, string(raw))
	assert.Equal(t, code, errorCode(raw), string(raw))
	assert.Empty(t, resp.Cookies())
}

// signInCookies are the names of the sign-ins the browser has open.
func (v *visitor) signInCookies() []string {
	var names []string
	for _, c := range v.cookies {
		if strings.HasPrefix(c.Name, signInCookiePrefix) {
			names = append(names, c.Name)
		}
	}
	return names
}

// signedIn is the login page's server exchanging what the browser brought it:
// the session, and its cookie as the browser holds it from now on.
func (a *loginApp) signedIn(t *testing.T, answer *api.SignInResponse) (api.SessionResponse, *http.Cookie) {
	t.Helper()
	require.Equal(t, api.SignInResponseStateDone, answer.State, helpers.MustMarshal(t, answer))
	require.NotEmpty(t, answer.HandoffToken.Value)
	assert.True(t, answer.HandoffTokenExpiresAt.Set)
	exchanged, err := a.client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: answer.HandoffToken.Value},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, helpers.MustMarshal(t, exchanged))
	session := exchanged.(*api.SessionWithTokenResponseHeaders).Response
	return session.Session, &http.Cookie{Name: "__Host-zitadel_session", Value: session.SessionToken}
}

// chainOf returns the types of all events in the chain that led to a session.
func chainOf(t *testing.T, projectID, sessionID string) []domain.EventType {
	t.Helper()
	list := func(where database.Filter[domain.EventField]) []*domain.Event {
		opts := events.ListOptions(projectID, 100)
		opts.Filter = database.And(opts.Filter, where)
		page, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), opts)
		require.NoError(t, err)
		return page.Items
	}
	established := list(database.And[domain.EventField](
		database.Equal(database.Col(domain.EventFieldEventType), domain.EventTypeSessionEstablished),
		database.Equal(database.Col(domain.EventFieldEntityID), sessionID),
	))
	require.Len(t, established, 1)
	require.NotNil(t, established[0].CorrelationID)
	var types []domain.EventType
	for _, event := range list(database.Equal(database.Col(domain.EventFieldCorrelationID), *established[0].CorrelationID)) {
		types = append(types, event.EventType)
	}
	return types
}

// TestBrowserSignIn is the sign-in from the page itself, with no server of the
// application in between until the session is exchanged (ADR 104).
func TestBrowserSignIn(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	app := f.loginOf()
	proof := map[string]any{"identifier": f.email, "password": f.password}
	signIns := "/projects/" + f.project.ID + "/sign_ins"

	t.Run("a password opens a session for the page's server to fetch", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		page := person.start(t, map[string]any{})
		assert.Equal(t, []api.SignInActionType{api.SignInActionTypePassword, api.SignInActionTypePasskey}, actionTypes(page))
		require.Equal(t, []string{signInCookiePrefix + string(page.AttemptID.Value)}, person.signInCookies())
		cookie := person.cookies[0]
		assert.True(t, cookie.HttpOnly && cookie.Secure, cookie)
		assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
		assert.Equal(t, "/", cookie.Path)
		assert.NotContains(t, cookie.Value, page.AttemptID.Value)

		person.refused(t, person.verifyPath(page.AttemptID.Value), map[string]any{"identifier": f.email, "password": "a guess"}, http.StatusForbidden, "sign_in.refused")
		done := person.verify(t, page.AttemptID.Value, proof)
		assert.Empty(t, person.signInCookies(), "the sign-in is over")
		assert.False(t, done.Branding.Set)

		session, _ := app.signedIn(t, done)
		assert.Equal(t, f.userID, string(session.UserID.Value))
		stored, err := harness.EnsureSessionService(t).Get(t.Context(), service.GetSessionInput{ProjectID: f.project.ID, SessionID: string(session.SessionID)})
		require.NoError(t, err)
		require.NotNil(t, stored.UserAgent)
		assert.Equal(t, "127.0.0.1", stored.UserAgent.IP)
		assert.Equal(t, "Maya's phone", stored.UserAgent.Info["user_agent"])
		person.refused(t, person.verifyPath(page.AttemptID.Value), proof, http.StatusNotFound, "att.not_found")

		// The browser's three calls and the exchange of the page's server read
		// as one sign-in.
		assert.ElementsMatch(t, []domain.EventType{
			domain.EventTypeAuthAttemptCreated,
			domain.EventTypeAuthCheckSucceeded, // the address, beside the guess
			domain.EventTypeAuthCheckFailed,
			domain.EventTypeAuthCheckSucceeded, // the address again
			domain.EventTypeAuthCheckSucceeded, // the password
			domain.EventTypeAuthAttemptHandedOff,
			domain.EventTypeSessionEstablished,
			domain.EventTypeAuthTokenIssued,
		}, chainOf(t, f.project.ID, string(session.SessionID)))
	})

	t.Run("one call is enough", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		app.signedIn(t, person.start(t, proof))
		assert.Empty(t, person.cookies)
	})

	t.Run("a page that opens is told how it looks", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		page := person.start(t, map[string]any{"can": []string{"password", "passkey_register", "skip"}})
		assert.True(t, page.Branding.Set)
		assert.Equal(t, page.Branding, person.verify(t, page.AttemptID.Value, map[string]any{}).Branding, "it was loaded again")
		assert.False(t, person.verify(t, page.AttemptID.Value, proof).Branding.Set)
		assert.False(t, app.startSignIn(t).Branding.Set, "a server draws its own pages")
	})

	t.Run("a sign-in belongs to the browser that started it", func(t *testing.T) {
		t.Parallel()
		person, thief := app.visitor(), app.visitor()
		mine := person.start(t, map[string]any{}).AttemptID.Value
		thief.start(t, map[string]any{})
		thief.refused(t, thief.verifyPath(mine), proof, http.StatusNotFound, "att.not_found")

		// The cookie of their own sign-in under the other one's name.
		thief.cookies[0].Name = signInCookiePrefix + string(mine)
		thief.refused(t, thief.verifyPath(mine), proof, http.StatusNotFound, "att.not_found")
		thief.cookies[0].Value = "made up"
		thief.refused(t, thief.verifyPath(mine), proof, http.StatusNotFound, "att.not_found")

		// A sign-in the application's server started is no browser's.
		thief.refused(t, thief.verifyPath(app.startSignIn(t).AttemptID.Value), proof, http.StatusNotFound, "att.not_found")

		app.signedIn(t, person.verify(t, mine, proof))
	})

	t.Run("a cookie of another project opens nothing", func(t *testing.T) {
		t.Parallel()
		other := newSignInFixture(t).loginOf()
		person := app.visitor()
		mine := person.start(t, map[string]any{}).AttemptID.Value
		person.project = other.project.ID
		person.refused(t, person.verifyPath(mine), proof, http.StatusNotFound, "att.not_found")
	})

	t.Run("a browser holds three sign-ins", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		var attempts []api.AttemptID
		for range 4 {
			attempts = append(attempts, person.start(t, map[string]any{}).AttemptID.Value)
		}
		assert.Equal(t, []string{
			signInCookiePrefix + string(attempts[1]), signInCookiePrefix + string(attempts[2]), signInCookiePrefix + string(attempts[3]),
		}, person.signInCookies())
		person.refused(t, person.verifyPath(attempts[0]), proof, http.StatusNotFound, "att.not_found")
		person.verify(t, attempts[1], proof)
	})

	t.Run("only a page of the project may call", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		attempt := person.start(t, map[string]any{}).AttemptID.Value
		for origin, refusal := range map[string]struct {
			status int
			code   string
		}{
			"":                         {http.StatusUnauthorized, "auth.unauthorized"},
			"null":                     {http.StatusForbidden, "proj.origin_not_allowed"},
			"https://evil.example.com": {http.StatusForbidden, "proj.origin_not_allowed"},
		} {
			person.origin = origin
			person.refused(t, signIns, map[string]any{}, refusal.status, refusal.code)
			person.refused(t, person.verifyPath(attempt), proof, refusal.status, refusal.code)
			person.refused(t, "/projects/"+f.project.ID+"/sign_ups", map[string]any{}, refusal.status, refusal.code)
		}
	})

	t.Run("a wrong secret is not a browser", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		person.headers.Set("Authorization", "Bearer wrong")
		person.refused(t, signIns, map[string]any{}, http.StatusUnauthorized, "auth.unauthorized")
		person.headers.Set("Authorization", "Bearer "+newSignInFixture(t).client.Token())
		person.refused(t, signIns, map[string]any{}, http.StatusForbidden, "auth.project_mismatch")
	})

	t.Run("the publishable key adds nothing to what a browser may", func(t *testing.T) {
		t.Parallel()
		key, err := harness.EnsureTokenService(t).GenerateJWE(t.Context(), f.project.PreviewToken())
		require.NoError(t, err)
		person := app.visitor()
		person.headers.Set("Authorization", "Bearer "+key)
		app.signedIn(t, person.verify(t, person.start(t, map[string]any{}).AttemptID.Value, proof))
		person.refused(t, signIns, map[string]any{"origin": app.origin}, http.StatusBadRequest, "req.invalid")
		person.origin = ""
		person.refused(t, signIns, map[string]any{}, http.StatusUnauthorized, "auth.unauthorized")
	})

	t.Run("what the connection says is not for the body", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		for name, value := range map[string]any{
			"origin":               app.origin,
			"client":               map[string]any{"ip": "203.0.113.9"},
			"auth_request_binding": "a value",
			"session_token":        "a token",
		} {
			person.refused(t, signIns, map[string]any{name: value}, http.StatusBadRequest, "req.invalid")
		}
		person.refused(t, signIns, map[string]any{"max_age": 0}, http.StatusBadRequest, "req.invalid")

		// And of a server, the body has to say it.
		app.refused(t, app.createSignIn(t, &api.CreateSignInRequest{ContinueSession: api.NewOptBool(true)}), "req.invalid")
		server := app.visitor()
		server.headers.Set("Authorization", "Bearer "+f.client.Token())
		server.refused(t, signIns, map[string]any{}, http.StatusBadRequest, "req.invalid")
	})

	t.Run("the platform's login page has a path of its own", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		// The first of the app's origins is what TestClaimHappyPath
		// deploys the platform project to, which every test shares.
		person.origin = signInOtherOrigin
		resp, raw := person.post(t, "/platform/sign_ins", map[string]any{})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, string(raw))
		assert.Equal(t, "proj.origin_not_allowed", errorCode(raw), "it is answered for the platform project, where this origin is a stranger")
	})
}

// TestBrowserSignInFromASession is a browser that has a session already.
func TestBrowserSignInFromASession(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	app := f.loginOf()
	proof := map[string]any{"identifier": f.email, "password": f.password}
	signIn := func(t *testing.T) (api.SessionResponse, *http.Cookie) {
		t.Helper()
		return app.signedIn(t, app.visitor().start(t, proof))
	}

	t.Run("it signs in anew unless the page continues it", func(t *testing.T) {
		t.Parallel()
		session, cookie := signIn(t)
		person := app.visitor(cookie)
		require.Equal(t, api.SignInResponseStateInProgress, person.start(t, map[string]any{}).State)

		renewed, cookie := app.signedIn(t, person.start(t, map[string]any{"continue_session": true, "max_age": 3600}))
		assert.Equal(t, session.SessionID, renewed.SessionID)
		person.refused(t, "/projects/"+f.project.ID+"/sign_ins", map[string]any{"continue_session": true}, http.StatusBadRequest, "req.invalid")

		person = app.visitor(cookie)
		page := person.start(t, map[string]any{"continue_session": true, "max_age": 0})
		assert.Equal(t, f.email, page.Actions[0].Identifier.Value.Value.Value)
		again, _ := app.signedIn(t, person.verify(t, page.AttemptID.Value, map[string]any{"password": f.password}))
		assert.Equal(t, session.SessionID, again.SessionID)
	})

	t.Run("without one there is nothing to continue", func(t *testing.T) {
		t.Parallel()
		app.visitor().refused(t, "/projects/"+f.project.ID+"/sign_ins", map[string]any{"continue_session": true}, http.StatusBadRequest, "req.invalid")
	})

	t.Run("it answers an application at once", func(t *testing.T) {
		t.Parallel()
		_, session := signIn(t)
		handle, binding := f.authorize(t, signInOwnClient, nil)
		answer := app.visitor(binding, session).start(t, map[string]any{"auth_request_id": handle})
		assert.False(t, answer.AttemptID.Set)
		assert.False(t, answer.HandoffToken.Set, "the person keeps the session they have")
		token, body := f.token(t, signInOwnClient, sentBack(t, answer, signInOwnClient).Get("code"))
		assert.Equal(t, http.StatusOK, token.StatusCode, body)
	})
}

// TestBrowserSignInForAnotherApplication is the login page an OAuth client sent
// the browser to.
func TestBrowserSignInForAnotherApplication(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	app := f.loginOf()
	proof := map[string]any{"identifier": f.email, "password": f.password}

	t.Run("the person signs in, agrees, and goes back", func(t *testing.T) {
		t.Parallel()
		handle, binding := f.authorize(t, signInPartnerClient, url.Values{"scope": {"user.read"}, "prompt": {"consent"}})
		person := app.visitor(binding)
		page := person.start(t, map[string]any{"auth_request_id": handle, "can": everyScreen})
		assert.Equal(t, "Acme Reports", page.RequestedBy.Value.Name)
		step := person.verify(t, page.AttemptID.Value, proof)
		require.Equal(t, []api.SignInActionType{api.SignInActionTypeConsent}, actionTypes(step))
		assert.False(t, step.HandoffToken.Set)
		done := person.verify(t, page.AttemptID.Value, map[string]any{"consent": map[string]any{"decision": "accept"}})
		code := sentBack(t, done, signInPartnerClient).Get("code")
		app.signedIn(t, done)
		token, body := f.token(t, signInPartnerClient, code)
		assert.Equal(t, http.StatusOK, token.StatusCode, body)
	})

	t.Run("a request sent to another browser is not this one's", func(t *testing.T) {
		t.Parallel()
		handle, binding := f.authorize(t, signInOwnClient, nil)
		signIns := "/projects/" + f.project.ID + "/sign_ins"
		app.visitor().refused(t, signIns, map[string]any{"auth_request_id": handle}, http.StatusBadRequest, "flow.auth_request_invalid")
		_, other := f.authorize(t, signInOwnClient, nil)
		other.Name = binding.Name
		app.visitor(other).refused(t, signIns, map[string]any{"auth_request_id": handle}, http.StatusBadRequest, "flow.auth_request_invalid")
	})
}

// TestBrowserSignUp is an account made from the page itself.
func TestBrowserSignUp(t *testing.T) {
	t.Parallel()
	open := api.UserCreateConfig{Open: api.NewOptBool(true)}
	app := newProviderApp(t, open, nil)
	signUps := "/projects/" + app.project.ID + "/sign_ups"

	t.Run("with a password", func(t *testing.T) {
		t.Parallel()
		email := helpers.RandString(8) + "@example.com"
		person := app.visitor()
		resp, raw := person.post(t, signUps, map[string]any{})
		page := answered(t, resp, raw)
		assert.True(t, page.Branding.Set)
		require.Len(t, person.signInCookies(), 1)
		create := map[string]any{
			"attempt_id": page.AttemptID.Value, "attributes": map[string]string{"email": email},
			"password": "a brand new secret", "captcha": solveCaptcha(t, page),
		}
		app.visitor().refused(t, signUps, create, http.StatusNotFound, "att.not_found")
		assert.Empty(t, app.users(t, email))

		resp, raw = person.post(t, signUps, create)
		session, _ := app.signedIn(t, answered(t, resp, raw))
		assert.Equal(t, app.users(t, email), []string{string(session.UserID.Value)})
		assert.Empty(t, person.signInCookies())
	})

	t.Run("with a provider, whose cookie the browser gets itself", func(t *testing.T) {
		t.Parallel()
		person := app.visitor()
		attempt := person.start(t, map[string]any{"can": everyAction}).AttemptID.Value
		step := person.verify(t, attempt, map[string]any{"redirect": map[string]any{"connection": "google", "return_to": app.origin + "/login"}})
		require.Equal(t, []api.SignInActionType{api.SignInActionTypeRedirect}, actionTypes(step))
		assert.NotEmpty(t, step.Actions[0].URL.Value)
		assert.False(t, step.Actions[0].SetCookie.Set, "it is on the answer already")
		assert.Len(t, person.cookies, 2)
	})
}
