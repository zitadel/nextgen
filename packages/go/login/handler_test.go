package login

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// browser is a client with a cookie jar that stops at every redirect, so a
// test sees each hop of the 303 chain.
func browser(t *testing.T) *http.Client {
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

// app mounts the login at /login on a test server over cfg and gives a
// browser for it, with get and post helpers that read each answer whole.
type app struct {
	*httptest.Server
	client *http.Client
	t      *testing.T
}

func newApp(t *testing.T, cfg Config) *app {
	mux := http.NewServeMux()
	require.NoError(t, Mount(mux, "/login", cfg))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return &app{Server: server, client: browser(t), t: t}
}

func (a *app) get(path string) (*http.Response, string) {
	res, err := a.client.Get(a.URL + path)
	require.NoError(a.t, err)
	body, err := io.ReadAll(res.Body)
	require.NoError(a.t, err)
	require.NoError(a.t, res.Body.Close())
	return res, string(body)
}

func (a *app) post(path string, form url.Values) *http.Response {
	res, err := a.client.PostForm(a.URL+path, form)
	require.NoError(a.t, err)
	require.NoError(a.t, res.Body.Close())
	return res
}

func cookiesByName(res *http.Response) map[string]*http.Cookie {
	out := map[string]*http.Cookie{}
	for _, c := range res.Cookies() {
		out[c.Name] = c
	}
	return out
}

func TestHandlerPasswordLogin(t *testing.T) {
	api := newFakeAPI(t)
	cfg := testConfig(api.URL)
	cfg.PostSignInURL = "/app"
	app := newApp(t, cfg)

	// A first visit starts a flow and renders its identifier step.
	res, body := app.get("/login/")
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "text/html; charset=utf-8", res.Header.Get("Content-Type"))
	assert.Equal(t, "frame-ancestors 'none'", res.Header.Get("Content-Security-Policy"))
	assert.Contains(t, body, "<h1>Sign in</h1>")
	assert.Contains(t, body, `<form method="post" action="?flow=flow_1" class="step" data-step="identifier" novalidate>`)
	assert.Contains(t, body, `<input type="email" value="" autocomplete="username" data-testid="zitadel-input-email" name="email" required>`)
	assert.Contains(t, body, `<style>`)
	flowCookie := res.Cookies()[0]
	assert.Equal(t, FlowCookieName("flow_1"), flowCookie.Name, "named after its flow")
	assert.Equal(t, "sealed-1", flowCookie.Value)
	assert.Equal(t, "/login/", flowCookie.Path)
	assert.Equal(t, 600, flowCookie.MaxAge, "expires with the API's copy")
	assert.True(t, flowCookie.HttpOnly)
	assert.False(t, flowCookie.Secure, "plain http origin")

	// Submitting the identifier redirects back to the (next) step.
	res = app.post("/login/?flow=flow_1", url.Values{"action": {"submit"}, "email": {"a@example.com"}})
	assert.Equal(t, http.StatusSeeOther, res.StatusCode)
	assert.Equal(t, "/login/?flow=flow_1", res.Header.Get("Location"))
	assert.Equal(t, map[string]any{"email": "a@example.com"}, api.submits[0]["fields"])
	res, body = app.get("/login/?flow=flow_1")
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Contains(t, body, `data-step="password"`)
	assert.Contains(t, body, `<input type="password"`)

	// A refused password carries its error key to the re-rendered step.
	res = app.post("/login/?flow=flow_1", url.Values{"action": {"submit"}, "password": {"wrong"}})
	assert.Equal(t, "/login/?error=error.invalid_credentials&flow=flow_1", res.Header.Get("Location"))
	_, body = app.get(res.Header.Get("Location"))
	// The sentence is generated from the components catalogs and is reworded
	// upstream; assert that the key resolved to its copy, not the wording.
	invalid, ok := Texts{}.lookup("error.invalid_credentials")
	assert.True(t, ok, "the catalog has the key")
	assert.Contains(t, body, `<p class="error" role="alert">`+invalid+`</p>`)

	// The right one completes the flow: session cookie set, flow cookie
	// cleared, and off to the app.
	res = app.post("/login/?flow=flow_1", url.Values{"action": {"submit"}, "password": {"right"}})
	assert.Equal(t, http.StatusSeeOther, res.StatusCode)
	assert.Equal(t, "/app", res.Header.Get("Location"))
	assert.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
	cookies := cookiesByName(res)
	session := cookies["zitadel_session_proj_1"]
	require.NotNil(t, session, "session cookie under the SDKs' loopback name")
	assert.Equal(t, "zst_1", session.Value)
	assert.Equal(t, "/", session.Path)
	assert.Equal(t, 3600, session.MaxAge, "the API's session lifetime")
	assert.True(t, session.HttpOnly)
	assert.False(t, session.Secure)
	assert.Equal(t, http.SameSiteLaxMode, session.SameSite)
	assert.Less(t, cookies[FlowCookieName("flow_1")].MaxAge, 0, "the flow cookie is cleared")
	loginURL, err := url.Parse(app.URL + "/login/")
	require.NoError(t, err)
	left := app.client.Jar.Cookies(loginURL)
	require.Len(t, left, 1, "only the session is left in the browser")
	assert.Equal(t, "zitadel_session_proj_1", left[0].Name)
}

func TestHandlerSecureOrigin(t *testing.T) {
	api := newFakeAPI(t)
	cfg := testConfig(api.URL)
	cfg.PublicOrigin = "https://app.example"
	app := newApp(t, cfg)

	res, _ := app.get("/login/")
	flowCookie := res.Cookies()[0]
	assert.Equal(t, "__Host-"+FlowCookieName("flow_1"), flowCookie.Name)
	assert.Equal(t, "/", flowCookie.Path, "__Host- requires the root path")
	assert.True(t, flowCookie.Secure)
	// The jar is loopback http, so the Secure cookie must be carried by hand.
	req, err := http.NewRequest(http.MethodPost, app.URL+"/login/?flow=flow_1", strings.NewReader("action=submit&email=a%40example.com&password=right"))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "__Host-" + FlowCookieName("flow_1"), Value: flowCookie.Value})
	res, err = app.client.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusSeeOther, res.StatusCode)
	session := cookiesByName(res)["__Host-zitadel_session_proj_1"]
	require.NotNil(t, session)
	assert.True(t, session.Secure)
	assert.Equal(t, "/", session.Path)
}

func TestHandlerSSO(t *testing.T) {
	api := newFakeAPI(t)
	handler, err := Handler(testConfig(api.URL))
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := browser(t)

	res, err := client.Get(server.URL + "/")
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	res, err = client.PostForm(server.URL+"/?flow=flow_1", url.Values{"action": {"sso"}, "sso_provider_id": {"idp_1"}})
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusSeeOther, res.StatusCode)
	assert.Equal(t, "https://idp.example/authorize", res.Header.Get("Location"))
	assert.Equal(t, "http://localhost:3000/?flow=flow_1", api.submits[0]["return_target"], "the return target is on the public origin")
}

func TestHandlerErrorQuery(t *testing.T) {
	api := newFakeAPI(t)
	app := newApp(t, testConfig(api.URL))
	app.get("/login/")

	// Free text, or a key the API could not have sent, never reaches the page.
	_, body := app.get("/login/?flow=flow_1&error=Your+account+is+locked.+Call+%2B1-555-0100")
	assert.NotContains(t, body, "locked")
	assert.NotContains(t, body, `role="alert"`)
	_, body = app.get("/login/?flow=flow_1&error=error.phone_required")
	assert.NotContains(t, body, `role="alert"`, "a rule on a field the step does not render")
	// A rule on one of the step's fields and a catalog key both do.
	_, body = app.get("/login/?flow=flow_1&error=error.password_required%3B+error.outcome_unhandled")
	assert.Contains(t, body, `<p class="error" role="alert">Please enter a password</p>`)
	assert.Contains(t, body, `<p class="error" role="alert">This step could not continue. Please try again.</p>`)
}

func TestHandlerStepFailure(t *testing.T) {
	api := newFakeAPI(t)
	var logged strings.Builder
	cfg := testConfig(api.URL)
	cfg.Logger = slog.New(slog.NewTextHandler(&logged, nil))
	app := newApp(t, cfg)
	app.get("/login/")

	// A flow the API will not continue starts over: cookie cleared, back to
	// the bare route.
	api.getStatus = http.StatusUnauthorized
	res, _ := app.get("/login/?flow=flow_1")
	assert.Equal(t, http.StatusSeeOther, res.StatusCode)
	assert.Equal(t, "/login/", res.Header.Get("Location"))
	assert.Less(t, cookiesByName(res)[FlowCookieName("flow_1")].MaxAge, 0)
	assert.Empty(t, logged.String(), "an expired flow is not a failure")

	// Any other failure keeps the flow, tells the browser only generically
	// and the log everything.
	app.get("/login/")
	api.getStatus = http.StatusInternalServerError
	res, body := app.get("/login/?flow=flow_1")
	assert.Equal(t, http.StatusBadGateway, res.StatusCode)
	assert.Equal(t, "We couldn't complete your sign in. Please try again in a few minutes\n", body)
	assert.Empty(t, res.Cookies(), "the flow is kept")
	assert.Contains(t, logged.String(), "enc_key.decrypt_failed")
	assert.NotContains(t, body, "enc_key")

	// A refusal the request itself caused is answered in kind and stays out
	// of the error log: otherwise one malformed POST per line fills it.
	logged.Reset()
	app.get("/login/")
	api.getStatus = http.StatusBadRequest
	res, body = app.get("/login/?flow=flow_1")
	assert.Equal(t, http.StatusBadRequest, res.StatusCode, "the browser's mistake, not this server's")
	assert.NotContains(t, body, "try again in a few minutes", "that message is for a failure that may pass")
	assert.Equal(t, Texts{}.Text("error.outcome_unhandled")+"\n", body, "an API code is not copy, so the browser gets a sentence")
	assert.NotContains(t, body, "flow.invalid_action", "and never the code itself")
	assert.NotContains(t, logged.String(), "level=ERROR")
	assert.Contains(t, logged.String(), "flow.invalid_action", "still logged, just not as a failure")
	api.getStatus = 0

	// A POST without the flow cookie starts over.
	res, err := browser(t).PostForm(app.URL+"/login/?flow=flow_1", url.Values{"action": {"submit"}})
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusSeeOther, res.StatusCode)
	assert.Equal(t, "/login/", res.Header.Get("Location"))
}

func TestHandlerTerminalWithoutHandoff(t *testing.T) {
	api := newFakeAPI(t)
	api.noHandoff = true
	app := newApp(t, testConfig(api.URL))
	app.get("/login/")

	// Nobody to sign in: the terminal step is shown from the POST, since the
	// API answers a later read of it with 410, and the flow cookie goes.
	res, err := app.client.PostForm(app.URL+"/login/?flow=flow_1", url.Values{"action": {"submit"}, "password": {"x"}})
	require.NoError(t, err)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Contains(t, string(body), `data-step="no-account"`)
	assert.Less(t, cookiesByName(res)[FlowCookieName("flow_1")].MaxAge, 0)
	assert.Nil(t, cookiesByName(res)["zitadel_session_proj_1"])
}

func TestHandlerCapsTheFlowCookiesABrowserHolds(t *testing.T) {
	app := newApp(t, testConfig(newFakeAPI(t).URL))

	// The browser arrives holding the cap already, oldest first, and starts
	// one more flow. The API cannot cap them from here, so the host does.
	req, err := http.NewRequest(http.MethodGet, app.URL+"/login/", nil)
	require.NoError(t, err)
	for _, id := range []string{"old_1", "old_2", "old_3"} {
		req.AddCookie(&http.Cookie{Name: FlowCookieName(id), Value: "sealed"})
	}
	res, err := app.client.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	set := cookiesByName(res)
	assert.Equal(t, "sealed-1", set[FlowCookieName("flow_1")].Value, "the new flow's cookie is set")
	require.Contains(t, set, FlowCookieName("old_1"), "the oldest is expired to make room")
	assert.Negative(t, set[FlowCookieName("old_1")].MaxAge)
	assert.NotContains(t, set, FlowCookieName("old_2"), "the rest are left alone")
	assert.NotContains(t, set, FlowCookieName("old_3"))
}

func TestHandlerCarriesTheNoticeAcrossTheRedirect(t *testing.T) {
	api := newFakeAPI(t)
	api.notice = true
	app := newApp(t, testConfig(api.URL))
	app.get("/login/")

	// The API says once, on the submission that moved the flow, that this
	// identifier has no account; the step read after the redirect does not
	// carry it, so the redirect has to.
	res := app.post("/login/?flow=flow_1", url.Values{"action": {"submit"}, "email": {"nobody@example.com"}})
	require.Equal(t, http.StatusSeeOther, res.StatusCode)
	assert.Contains(t, res.Header.Get("Location"), "notice=notice.user_not_found")

	_, body := app.get("/login/?flow=flow_1&notice=notice.user_not_found")
	// templ escapes the copy, so match a fragment without an apostrophe.
	assert.Contains(t, body, "find an account for that email", "and the page shows it")
	assert.Contains(t, body, `<p class="notice" role="status">`)

	// Only a notice the API could have sent, never free text off a URL.
	_, body = app.get("/login/?flow=flow_1&notice=Your+account+is+suspended")
	assert.NotContains(t, body, "suspended")
	_, body = app.get("/login/?flow=flow_1&notice=notice.no_such_key")
	assert.NotContains(t, body, "notice.no_such_key")
}

func TestExpireSurplusFlowCookies(t *testing.T) {
	h := &handler{cookie: &http.Cookie{Path: "/login/", HttpOnly: true}}
	expired := func(req *http.Request, id string) map[string]*http.Cookie {
		w := httptest.NewRecorder()
		h.expireSurplusFlowCookies(w, req, h.flowCookieName(id), h.replacedFlowCookie(req, id))
		return cookiesByName(w.Result())
	}
	hold := func(target string, ids ...string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		for _, id := range ids {
			req.AddCookie(&http.Cookie{Name: FlowCookieName(id), Value: "sealed"})
		}
		return req
	}

	// Under the cap, nothing is taken away.
	assert.Empty(t, expired(hold("/login/", "a", "b"), "flow_1"))

	// At the cap, the oldest goes to make room. A browser sends its cookies
	// oldest first (RFC 6265 §5.4).
	set := expired(hold("/login/", "a", "b", "c"), "flow_1")
	require.Contains(t, set, FlowCookieName("a"))
	assert.Negative(t, set[FlowCookieName("a")].MaxAge)
	assert.NotContains(t, set, FlowCookieName("b"))
	assert.NotContains(t, set, FlowCookieName("c"))

	// The flow the request named answers under another id, so the cookie it
	// stood under is spent: it goes, and no live flow is evicted for it.
	set = expired(hold("/login/?flow=a", "a", "b", "c"), "flow_1")
	require.Contains(t, set, FlowCookieName("a"))
	assert.Negative(t, set[FlowCookieName("a")].MaxAge)
	assert.NotContains(t, set, FlowCookieName("b"), "which is now only the third live flow")
	assert.NotContains(t, set, FlowCookieName("c"))

	// A flow that kept its id is not spent, so the cap still applies.
	set = expired(hold("/login/?flow=flow_1", "a", "b", "c"), "flow_1")
	assert.Contains(t, set, FlowCookieName("a"))
}

func TestHandlerStartsCleanWhateverTheURLSays(t *testing.T) {
	app := newApp(t, testConfig(newFakeAPI(t).URL))

	// A link naming a flow this browser holds no cookie for starts a fresh
	// one, which cannot have been refused yet: the error and notice in the
	// URL belong to a submission that never happened here.
	_, body := app.get("/login/?flow=flow_1&error=error.invalid_credentials&notice=notice.user_not_found")
	assert.NotContains(t, body, Texts{}.Text("error.invalid_credentials"))
	assert.NotContains(t, body, `class="error"`)
	assert.NotContains(t, body, `class="notice"`)
	assert.Contains(t, body, "<h1>Sign in</h1>", "it is the first step, shown plainly")
}

func TestHandlerPasskey(t *testing.T) {
	api := newFakeAPI(t)
	cfg := testConfig(api.URL)
	cfg.PostSignInURL = "/app"
	app := newApp(t, cfg)
	app.get("/login/")

	// The passkey button posts like any other; the step comes back with the
	// challenge and so renders the atom, its input and the script.
	res := app.post("/login/?flow=flow_1", url.Values{"action": {"passkey"}})
	assert.Equal(t, "/login/?flow=flow_1", res.Header.Get("Location"))
	assert.Nil(t, api.submits[0]["challenge_response"])
	_, body := app.get("/login/?flow=flow_1")
	assert.Contains(t, body, `<zl-passkey ceremony="authenticate" method="passkey" challenge-id="ch_1" options="{&#34;challenge&#34;:&#34;Y2hhbGxlbmdl&#34;}"`)
	assert.Contains(t, body, `<input type="hidden" name="challenge_response">`)
	assert.Contains(t, body, `<script type="module" src="passkey.js"></script>`)

	// The script is the glue and the atom, in that order, as one module.
	res, js := app.get("/login/passkey.js")
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "text/javascript; charset=utf-8", res.Header.Get("Content-Type"))
	assert.Equal(t, "no-cache", res.Header.Get("Cache-Control"))
	assert.Less(t, strings.Index(js, `addEventListener("zl-passkey-result"`), strings.Index(js, `customElements.define`))
	assert.NotContains(t, js, "liquidjs", "the atom alone, not the widget")
	req, err := http.NewRequest(http.MethodGet, app.URL+"/login/passkey.js", nil)
	require.NoError(t, err)
	req.Header.Set("If-None-Match", res.Header.Get("ETag"))
	res, err = app.client.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusNotModified, res.StatusCode)

	// A proof that is not the atom's result is refused, not forwarded.
	res = app.post("/login/?flow=flow_1", url.Values{"action": {"passkey"}, "challenge_response": {"{"}})
	assert.Equal(t, http.StatusBadRequest, res.StatusCode)
	assert.Len(t, api.submits, 1)

	// The glue posts the atom's result whole, which goes to the API as the
	// challenge response, apart from the fields.
	proof := `{"challenge_id":"ch_1","method":"passkey","proof":{"id":"cred_1","rawId":"Y3JlZF8x","type":"public-key","response":{"clientDataJSON":"e30","authenticatorData":"AA","signature":"BB"}}}`
	res = app.post("/login/?flow=flow_1", url.Values{"action": {"passkey"}, "challenge_response": {proof}})
	assert.Equal(t, http.StatusSeeOther, res.StatusCode)
	assert.Equal(t, "/app", res.Header.Get("Location"))
	var want map[string]any
	require.NoError(t, json.Unmarshal([]byte(proof), &want))
	assert.Equal(t, want, api.submits[1]["challenge_response"])
	assert.Equal(t, map[string]any{}, api.submits[1]["fields"], "the proof is not a field")
}

func TestHandlerSignupPowScript(t *testing.T) {
	api := newFakeAPI(t)
	app := newApp(t, testConfig(api.URL))

	// The bundle comes first: the glue calls the solver it leaves on the
	// window, the reverse of passkey.js, where the glue has to listen first.
	res, js := app.get("/login/signup-pow.js")
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "text/javascript; charset=utf-8", res.Header.Get("Content-Type"))
	assert.Equal(t, "no-cache", res.Header.Get("Cache-Control"))
	assert.Less(t, strings.Index(js, "zitadelSolveSignupPow ="), strings.Index(js, "data-signup-pow"),
		"the solver is defined before the glue calls it")
	assert.NotContains(t, js, "liquidjs", "the solver alone, not the widget")
	assert.NotContains(t, js, "customElements.define", "and no atoms")

	// Its own ETag, not the passkey script's.
	_, passkeyJS := app.get("/login/passkey.js")
	assert.NotEqual(t, passkeyJS, js)
	req, err := http.NewRequest(http.MethodGet, app.URL+"/login/signup-pow.js", nil)
	require.NoError(t, err)
	req.Header.Set("If-None-Match", res.Header.Get("ETag"))
	res, err = app.client.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusNotModified, res.StatusCode)
}

func TestHandlerForwardsGateProof(t *testing.T) {
	api := newFakeAPI(t)
	app := newApp(t, testConfig(api.URL))
	app.get("/login/")

	app.post("/login/?flow=flow_1", url.Values{
		"action":                {"submit"},
		"email":                 {"a@example.com"},
		"gate_proof.signup_pow": {`{"protocol":"zitadel_pow_poc_v1"}`},
	})

	body := api.submits[len(api.submits)-1]
	assert.Equal(t, map[string]any{"signup_pow": `{"protocol":"zitadel_pow_poc_v1"}`}, body["gate_proofs"],
		"the browser's answer reaches the API as a gate proof")
	fields, _ := body["fields"].(map[string]any)
	assert.NotContains(t, fields, "gate_proof.signup_pow", "and not as a field as well")
}

func TestHandlerRefusedProofAsksForAFreshPuzzle(t *testing.T) {
	api := newFakeAPI(t)
	api.refuseProof = true
	app := newApp(t, testConfig(api.URL))
	app.get("/login/")

	// A stale or spent gate answer is not a dead end: the browser is sent
	// back to the step, which hands it a new puzzle to answer. A plain 403
	// page would take the form away and leave nothing to retry with.
	res := app.post("/login/?flow=flow_1", url.Values{"action": {"submit-proof"}})
	assert.Equal(t, http.StatusSeeOther, res.StatusCode)
	assert.Equal(t, "/login/?error=error.signup_check_failed&flow=flow_1", res.Header.Get("Location"))

	_, body := app.get("/login/?flow=flow_1&error=error.signup_check_failed")
	assert.Contains(t, body, `<form method="post"`, "the step is back, not an error page")
	assert.Contains(t, body, "create your account", "and says the attempt did not go through")
}
