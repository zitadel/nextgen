package login_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

type app struct {
	sent   *forms
	issuer *testkit.ZitadelFakeIssuer
	clock  *testkit.ZitadelFixedClock
	login  *login.ZitadelLogin
	parts  login.ZitadelLoginParts
}

// forms keeps the last form that was sent to the server.
type forms struct {
	last   url.Values
	answer func([]byte) []byte
}

func (f *forms) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPost {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if f.last, err = url.ParseQuery(string(body)); err != nil {
			return nil, err
		}
	}
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil || f.answer == nil || r.Method != http.MethodPost {
		return res, err
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	changed := f.answer(body)
	res.Body, res.ContentLength = io.NopCloser(bytes.NewReader(changed)), int64(len(changed))
	res.Header.Del("Content-Length")
	return res, nil
}

func newApp(t *testing.T, change func(*login.ZitadelLoginParts)) app {
	t.Helper()
	clock := testkit.NewFixedClock(time.Unix(1_700_000_000, 0))
	issuer := testkit.NewFakeIssuer(t, clock)
	cfg, err := issuer.Config().WithDefaults()
	if err != nil {
		t.Fatal(err)
	}
	sent := &forms{}
	services := port.ZitadelServices{Clock: clock.Now, HTTPClient: &http.Client{Transport: sent}}.WithDefaults()
	discovery := metadata.NewDiscovery(services.HTTPClient, services.Cache, clock.Now)
	source := func(ctx context.Context) (metadata.ZitadelServerMetadata, error) {
		return discovery.Discover(ctx, cfg.Issuer)
	}
	sealer, err := credential.NewSealer(cfg.Secrets)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := session.NewCookie(sealer, cfg.Lifetime, clock.Now, session.Insecure())
	if err != nil {
		t.Fatal(err)
	}
	client, err := credential.NewSecretCredential("", cfg.ClientSecret)
	if err != nil {
		t.Fatal(err)
	}
	parts := login.ZitadelLoginParts{
		Config: cfg, Services: services,
		Tokens: grant.NewTokenClient(services, source, client, cfg.ClientID),
		Keys: func(ctx context.Context) (*jose.ZitadelKeySet, error) {
			m, err := source(ctx)
			if err != nil {
				return nil, err
			}
			return jose.NewKeySet(services.HTTPClient, m.KeysURL, services.Cache, clock.Now), nil
		},
		Algorithms: jose.StandardAlgorithms(), Dialect: dialect.NewV4(), Sealer: sealer, Insecure: true, Sessions: sessions,
	}
	if change != nil {
		change(&parts)
	}
	return app{sent: sent, issuer: issuer, clock: clock, login: login.NewLogin(parts), parts: parts}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// browse opens the login page and returns the callback request with the cookies.
func browse(t *testing.T, r login.ZitadelRedirect) *http.Request {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(r.Location.String())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	callback := httptest.NewRequest(http.MethodGet, res.Header.Get("Location"), nil)
	for _, c := range r.Cookies {
		callback.AddCookie(c)
	}
	return callback
}

func TestLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t, nil)
	a.issuer.LogIn(testkit.NewFakeUser("ada", testkit.WithTeam("acme")))
	redirect, err := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{ReturnTo: "/orders", Scopes: []identifier.ZitadelScope{"orders:read"}})
	if err != nil {
		t.Fatal(err)
	}
	q := redirect.Location.Query()
	for name, want := range map[string]string{"response_type": "code", "code_challenge_method": "S256"} {
		if q.Get(name) != want {
			t.Error(name, q.Get(name))
		}
	}
	result, err := a.login.Finish(browse(t, redirect))
	if err != nil {
		t.Fatal(err)
	}
	s := result.Session
	if s.UserID != "ada" || s.Team != "acme" || s.ServerSessionID != "sid-ada" || result.ReturnTo.String() != "/orders" {
		t.Fatal(s.UserID, s.Team, s.ServerSessionID, result.ReturnTo)
	}
	if s.Claims.String("nonce") != "" || s.Tokens.RefreshToken.IsZero() {
		t.Fatal("claims or tokens")
	}
	// The server names no scope in its answer, so the asked ones are granted.
	if !slices.Contains(s.Tokens.Scopes, "orders:read") {
		t.Fatal(s.Tokens.Scopes)
	}
}

func TestFinishRefusals(t *testing.T) {
	t.Parallel()
	a := newApp(t, nil)
	redirect, err := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	callback := browse(t, redirect)
	change := func(edit func(url.Values)) *http.Request {
		r := callback.Clone(t.Context())
		q := r.URL.Query()
		edit(q)
		r.URL.RawQuery = q.Encode()
		return r
	}
	for name, c := range map[string]struct {
		request *http.Request
		code    failure.ZitadelErrorCode
	}{
		"other state":  {change(func(q url.Values) { q.Set("state", "x") }), failure.CodeCallbackInvalid},
		"other issuer": {change(func(q url.Values) { q.Set("iss", "https://evil") }), failure.CodeIssuerMismatch},
		"refused":      {change(func(q url.Values) { q.Set("error", "access_denied") }), failure.CodeLoginRefused},
		"no cookie":    {httptest.NewRequest(http.MethodGet, callback.URL.String(), nil), failure.CodeCallbackInvalid},
	} {
		if _, err := a.login.Finish(c.request); !errors.Is(err, c.code) {
			t.Error(name, err)
		}
	}
	// A code that the server refuses leaves no entry that lasts, or anybody
	// could fill the cache of the replay checks with logins.
	if _, err := a.login.Finish(change(func(q url.Values) { q.Set("code", "junk") })); err == nil {
		t.Fatal("a junk code")
	}
	a.clock.Advance(2 * time.Second)
	if _, err := a.login.Finish(callback); err != nil {
		t.Fatal(err)
	}
	a.clock.Advance(2 * time.Second)
	if _, err := a.login.Finish(callback); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Fatal("replay", err)
	}
}

func TestAnIDTokenForAnotherPartyIsRefused(t *testing.T) {
	t.Parallel()
	for name, party := range map[string]any{"empty azp": "", "azp that is null": nil, "azp that is a number": 123} {
		a := newApp(t, nil)
		a.sent.answer = func(body []byte) []byte {
			var answer map[string]any
			if err := json.Unmarshal(body, &answer); err != nil {
				t.Error(err)
			}
			parsed, err := jose.Parse(answer["id_token"].(string))
			if err != nil {
				t.Error(err)
			}
			parsed.Claims["azp"] = party
			answer["id_token"] = a.issuer.Sign("JWT", parsed.Claims)
			changed, err := json.Marshal(answer)
			if err != nil {
				t.Error(err)
			}
			return changed
		}
		redirect, err := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.login.Finish(browse(t, redirect)); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Error(name, err)
		}
	}
}

type hook struct{ err error }

func (h hook) AfterLogin(_ context.Context, s session.ZitadelUserSession) (session.ZitadelUserSession, error) {
	return s, h.err
}

type changing func(*session.ZitadelUserSession)

func (c changing) AfterLogin(_ context.Context, s session.ZitadelUserSession) (session.ZitadelUserSession, error) {
	c(&s)
	return s, nil
}

func TestHookRefuses(t *testing.T) {
	t.Parallel()
	a := newApp(t, func(p *login.ZitadelLoginParts) {
		p.Hooks = []login.ZitadelLoginHook{hook{errors.New("no")}}
	})
	redirect, _ := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{})
	if _, err := a.login.Finish(browse(t, redirect)); !errors.Is(err, failure.CodeLoginRefused) {
		t.Fatal(err)
	}
	t.Run("a hook cannot change the login", func(t *testing.T) {
		t.Parallel()
		for name, change := range map[string]func(*session.ZitadelUserSession){
			"user":           func(s *session.ZitadelUserSession) { s.UserID = "eve" },
			"server session": func(s *session.ZitadelUserSession) { s.ServerSessionID = "other" },
			"tokens":         func(s *session.ZitadelUserSession) { s.Tokens.Scopes = []identifier.ZitadelScope{"all"} },
		} {
			a := newApp(t, func(p *login.ZitadelLoginParts) {
				p.Hooks = []login.ZitadelLoginHook{changing(change)}
			})
			redirect, _ := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{})
			if _, err := a.login.Finish(browse(t, redirect)); !errors.Is(err, failure.CodeConfigInvalid) {
				t.Error(name, err)
			}
		}
	})
	t.Run("another team than the asked one is refused", func(t *testing.T) {
		t.Parallel()
		a := newApp(t, nil)
		a.issuer.LogIn(testkit.NewFakeUser("ada", testkit.WithTeam("acme")))
		redirect, _ := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{Team: "other"})
		if _, err := a.login.Finish(browse(t, redirect)); !errors.Is(err, failure.CodeLoginRefused) {
			t.Error(err)
		}
	})
}

func TestAssuranceRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t, nil)
	redirect, _ := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{Assurance: authorize.ZitadelAssurance{MFA: true}})
	if _, err := a.login.Finish(browse(t, redirect)); !errors.Is(err, failure.CodeAssuranceRequired) {
		t.Fatal(err)
	}
}

type replacing struct{ authorize.ZitadelIssuerStep }

func (replacing) Prepare(_ context.Context, r authorize.ZitadelAuthorizeRequest) (authorize.ZitadelAuthorizeRequest, error) {
	r.Params.Set(r.Params.Get("ui_locales"), "mine")
	return r, nil
}

func TestOwnStepCannotReplaceSecurityValues(t *testing.T) {
	t.Parallel()
	a := newApp(t, func(p *login.ZitadelLoginParts) {
		p.Steps = []authorize.ZitadelAuthorizeStep{replacing{}}
	})
	// The step replaces the parameter that ui_locales names.
	for _, name := range []string{"state", "scope", "request"} {
		if _, err := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{UILocales: []string{name}}); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
}

func TestSecondTabStaysValid(t *testing.T) {
	t.Parallel()
	a := newApp(t, nil)
	first, _ := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{})
	second, _ := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{Previous: first.Cookies})
	first.Cookies = second.Cookies
	if _, err := a.login.Finish(browse(t, first)); err != nil {
		t.Fatal(err)
	}
}

func TestLoopback(t *testing.T) {
	t.Parallel()
	a := newApp(t, nil)
	set, err := login.NewLoopbackLogin(a.login).Login(t.Context(), func(address string) error {
		go func() {
			res, err := http.Get(address)
			if err == nil {
				_ = res.Body.Close()
			}
		}()
		return nil
	}, login.WithTimeout(10*time.Second))
	if err != nil || set.AccessToken.IsZero() {
		t.Fatal(err)
	}
	_, err = login.NewLoopbackLogin(a.login).Login(t.Context(), func(string) error { return nil }, login.WithTimeout(10*time.Millisecond))
	if !errors.Is(err, failure.CodeTryAgain) {
		t.Fatal(err)
	}
}

func TestTheSessionKeepsTheResourcesOfTheLogin(t *testing.T) {
	t.Parallel()
	const payroll = "https://payroll.example.com"
	a := newApp(t, nil)
	a.issuer.LogIn(testkit.NewFakeUser("ada"))
	redirect, err := a.login.Start(t.Context(), login.ZitadelLoginStartOptions{
		Resources: []identifier.ZitadelResourceURL{payroll, "https://calendar.example.com"},
		Projects:  map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID{payroll: "287456"},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.login.Finish(browse(t, redirect))
	if err != nil {
		t.Fatal(err)
	}
	if got := a.sent.last["resource"]; !slices.Equal(got, []string{payroll, "https://calendar.example.com"}) {
		t.Fatal("code exchange", got)
	}
	set, asked := result.Session.ResourceTokens[payroll]
	if !asked || !set.AccessToken.IsZero() || result.Session.ResourceProjects[payroll] != "287456" {
		t.Fatal(asked, result.Session.ResourceProjects)
	}
}
