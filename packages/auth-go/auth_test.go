package auth_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"go.zitadel.com/auth/failure"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

// serve starts an application whose redirect address is its own.
func serve(t *testing.T, opts ...auth.ZitadelOption) (*httptest.Server, *testkit.ZitadelFakeIssuer, *auth.ZitadelAuth) {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	cfg := issuer.Config()
	cfg.RedirectURL = server.URL + "/auth/callback"
	a, err := auth.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/auth/", a.Routes())
	mux.Handle("/orders", guard.Middleware(a.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		_, _ = io.WriteString(w, "orders of "+string(s.UserID))
	})))
	return server, issuer, a
}

type pageLoad struct{ next http.RoundTripper }

func (p pageLoad) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Accept", "text/html")
	return p.next.RoundTrip(r)
}

func browser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Transport: pageLoad{next: http.DefaultTransport}}
}

func read(t *testing.T, res *http.Response, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return string(body)
}

func TestLoginAndLogoutThroughTheRoutes(t *testing.T) {
	t.Parallel()
	server, issuer, _ := serve(t)
	client := browser(t)
	res, err := client.Get(server.URL + "/orders")
	if got := read(t, res, err); got != "orders of ada" {
		t.Fatal(res.StatusCode, got)
	}
	// The issuer of the test has no end_session page, so stop at the redirect.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err = client.PostForm(server.URL+"/auth/logout", url.Values{})
	read(t, res, err)
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil || location.Path != "/end_session" || len(issuer.Revoked()) == 0 {
		t.Fatal(res.StatusCode, location, err)
	}
	res, err = client.Get(server.URL + "/auth/logout/callback?state=" + url.QueryEscape(location.Query().Get("state")))
	read(t, res, err)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatal(res.StatusCode)
	}
	res, err = client.Get(server.URL + "/orders")
	read(t, res, err)
	if res.StatusCode != http.StatusFound {
		t.Fatal("still logged in", res.StatusCode)
	}
}

func TestCrossSiteLogoutIsRefused(t *testing.T) {
	t.Parallel()
	server, _, _ := serve(t)
	r, _ := http.NewRequest(http.MethodPost, server.URL+"/auth/logout", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := http.DefaultClient.Do(r)
	read(t, res, err)
	if res.StatusCode != http.StatusForbidden {
		t.Fatal(res.StatusCode)
	}
	t.Run("routes answer as those of the other libraries", func(t *testing.T) {
		t.Parallel()
		for name, c := range map[string]struct {
			method, path, origin, body string
			status                     int
		}{
			"wrong method of the login":  {http.MethodPost, "/auth/login", "", "", http.StatusNotFound},
			"wrong method of the logout": {http.MethodGet, "/auth/logout", "", "", http.StatusNotFound},
			"head of the callback":       {http.MethodHead, "/auth/callback", "", "", http.StatusNotFound},
			"an answer without a login":  {http.MethodGet, "/auth/callback", "", "callback_invalid", http.StatusBadRequest},
			"a resource that is no API":  {http.MethodGet, "/auth/login?resource=nonsense&resource=https://a.example.com", "", "config_invalid", http.StatusBadRequest},
			"logout from another origin": {http.MethodPost, "/auth/logout", "https://evil.example", "", http.StatusForbidden},
		} {
			r, _ := http.NewRequest(c.method, server.URL+c.path, nil)
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			res, err := http.DefaultClient.Do(r)
			if got := read(t, res, err); res.StatusCode != c.status || got != c.body {
				t.Error(name, res.StatusCode, got)
			}
		}
	})
	t.Run("receivers are next to the callback", func(t *testing.T) {
		t.Parallel()
		issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
		cfg := issuer.Config()
		cfg.RedirectURL = "https://app.example.com/account/callback"
		own := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })
		a, err := auth.New(cfg, auth.WithLogoutReceiver("messages", own))
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		a.Routes().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/account/messages", nil))
		if w.Code != http.StatusAccepted {
			t.Error(w.Code)
		}
		if _, err := auth.New(cfg, auth.WithLogoutReceiver("/auth/logout", own)); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error("a receiver on the logout route", err)
		}
	})
}

func TestARefusedRequestIsLoggedWithoutItsToken(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	_, _, a := serve(t, auth.WithLogger(slog.New(slog.NewTextHandler(&logs, nil))))
	api, err := a.Resource("https://orders.example.com")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer secret-token-value")
	if api.Guard().Decide(r).Allowed() {
		t.Fatal("allowed")
	}
	if n := strings.Count(logs.String(), "a request was refused"); n != 1 {
		t.Error(n, logs.String())
	}
	if strings.Contains(logs.String(), "secret-token-value") {
		t.Error(logs.String())
	}
}

func TestAnAPINeedsNoClientID(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	cfg := issuer.Config()
	cfg.ClientID = ""
	a, err := auth.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	api, err := a.Resource("https://orders.example.com")
	if err != nil {
		t.Fatal(err)
	}
	user := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	token, _ := credential.NewAccessToken(issuer.Token(user, "https://orders.example.com"))
	if _, err := api.Verify(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	_, loginErr := a.Login().Start(t.Context(), login.ZitadelLoginStartOptions{})
	_, logoutErr := a.Logout().Start(r, logout.ZitadelLogoutStartOptions{})
	_, sendErr := a.TokenClient().Send(t.Context(), grant.ZitadelServiceGrant{})
	for _, err := range []error{loginErr, logoutErr, sendErr} {
		var refused *failure.ZitadelAuthError
		if !errors.As(err, &refused) || refused.Field != "clientId" {
			t.Error(err)
		}
	}
}

func TestProtectedAPI(t *testing.T) {
	t.Parallel()
	_, issuer, a := serve(t)
	if err := a.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	api, err := a.Resource("https://orders.example.com")
	if err != nil {
		t.Fatal(err)
	}
	user := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	token, _ := credential.NewAccessToken(issuer.Token(user, "https://orders.example.com"))
	p, err := api.Verify(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := a.Decide(t.Context(), p, permission.Role("admin")); err != nil || !got.Allowed {
		t.Fatal(got, err)
	}
	if got, err := a.DecideAll(t.Context(), p, permission.Action("view"), []permission.ZitadelObjectRef{{Type: "d", ID: "1"}}); err == nil || got[0].Allowed {
		t.Fatal("no decider", got)
	}
	stepUp, err := a.Guards().StepUp(authorize.ZitadelAssurance{MFA: true})
	if err != nil || stepUp == nil {
		t.Fatal(err)
	}
	if err := a.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// caller is an admin of acme, as a protected API sees one.
func caller(t *testing.T, issuer *testkit.ZitadelFakeIssuer, a *auth.ZitadelAuth) dialect.ZitadelPrincipal {
	t.Helper()
	api, err := a.Resource("https://orders.example.com")
	if err != nil {
		t.Fatal(err)
	}
	user := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	token, _ := credential.NewAccessToken(issuer.Token(user, "https://orders.example.com"))
	p, err := api.Verify(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// firstObject allows the object with the ID 1 only.
type firstObject struct{}

func (firstObject) Decide(_ context.Context, questions []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	answers := make([]permission.ZitadelAnswer, len(questions))
	for i, q := range questions {
		answers[i].Allowed = q.Object != nil && q.Object.ID == "1"
	}
	return answers, nil
}

func TestCanAnswersABoolean(t *testing.T) {
	t.Parallel()
	_, issuer, a := serve(t)
	p := caller(t, issuer, a)
	if ok, err := a.Can(t.Context(), p, permission.Role("admin")); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if ok, err := a.Can(t.Context(), p, permission.Role("owner")); err != nil || ok {
		t.Fatal(ok, err)
	}
	if ok, err := a.Can(t.Context(), p, permission.Action("view")); err == nil || ok {
		t.Fatal("no decider", ok, err)
	}
}

func TestCanAllIsTrueOnlyWhenEveryObjectIsAllowed(t *testing.T) {
	t.Parallel()
	_, issuer, a := serve(t, auth.WithDecider(firstObject{}))
	p := caller(t, issuer, a)
	one := permission.ZitadelObjectRef{Type: "d", ID: "1"}
	two := permission.ZitadelObjectRef{Type: "d", ID: "2"}
	for _, c := range []struct {
		objects []permission.ZitadelObjectRef
		want    bool
	}{
		{[]permission.ZitadelObjectRef{one}, true},
		{[]permission.ZitadelObjectRef{one, two}, false},
		{nil, true},
	} {
		if ok, err := a.CanAll(t.Context(), p, permission.Action("view"), c.objects); err != nil || ok != c.want {
			t.Fatal(c.objects, ok, err)
		}
	}
}

func TestConfiguration(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("x")
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	with := func(change func(*config.ZitadelAuthConfig)) config.ZitadelAuthConfig {
		c := base
		change(&c)
		return c
	}
	for name, c := range map[string]struct {
		cfg  config.ZitadelAuthConfig
		opts []auth.ZitadelOption
	}{
		"issuer": {config.ZitadelAuthConfig{ClientID: "app"}, nil},
		"two credentials": {with(func(c *config.ZitadelAuthConfig) { c.ClientSecret = secret }),
			[]auth.ZitadelOption{auth.WithCredential(credential.NewPublicCredential())}},
		"redirect": {with(func(c *config.ZitadelAuthConfig) { c.RedirectURL = "http://app.example.com/cb" }), nil},
	} {
		if _, err := auth.New(c.cfg, c.opts...); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(name, err)
		}
	}
	// New makes no network call, and web login is not needed for an API.
	a, err := auth.New(base)
	if err != nil || a.Sessions() != nil || a.DefaultGuard() == nil {
		t.Fatal(err)
	}
	if _, err := a.SessionMiddleware(); !errors.Is(err, auth.ErrConfigInvalid) {
		t.Fatal(err)
	}
}

func TestDecoratorRunsAfterAllOptions(t *testing.T) {
	t.Parallel()
	var seen auth.ZitadelParts
	_, _, _ = serve(t, auth.WithDecorator(func(p auth.ZitadelParts) auth.ZitadelParts {
		seen = p
		return p
	}), auth.WithDecider(nil))
	if seen.SessionSource == nil || seen.Credential == nil || seen.Dialect == nil {
		t.Fatal("parts not resolved")
	}
}

func TestTheHostedModeReadsTheNextVersion(t *testing.T) {
	t.Parallel()
	_, hosted := hostedApp(t)
	if _, ok := hosted.Dialect().(dialect.ZitadelV5Dialect); !ok {
		t.Fatalf("%T", hosted.Dialect())
	}
	env := map[string]string{"ZITADEL_URL": "https://issuer.test", "ZITADEL_PROJECT_ID": "abc", "ZITADEL_PROJECT_SECRET": "s"}
	cfg, err := config.FromEnv(func(name string) (string, bool) { v, ok := env[name]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	chosen, err := auth.New(cfg, auth.WithDialect(dialect.NewV4()))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := chosen.Dialect().(dialect.ZitadelV4Dialect); !ok {
		t.Fatalf("%T", chosen.Dialect())
	}
}

func TestTheDefaultReadsNextgen(t *testing.T) {
	t.Parallel()
	_, _, application := serve(t)
	if _, ok := application.Dialect().(dialect.ZitadelV5Dialect); !ok {
		t.Fatalf("%T", application.Dialect())
	}
}

// hostedApp starts an application of the hosted mode from the environment, with
// a server that signs ada in.
func hostedApp(t *testing.T) (*httptest.Server, *auth.ZitadelAuth) {
	t.Helper()
	var ended atomic.Bool
	zitadel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("__Host-zitadel_session"); err != nil || c.Value != "tok" || ended.Load() {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodDelete:
			ended.Store(r.Header.Get("X-Zitadel-CSRF") == "c")
			w.WriteHeader(http.StatusNoContent)
			return
		case strings.HasSuffix(r.URL.Path, "/csrf"):
			_, _ = io.WriteString(w, `{"csrf_token":"c"}`)
			return
		}
		_, _ = io.WriteString(w, `{"session_id":"s","project_id":"abc","user_id":"ada"}`)
	}))
	t.Cleanup(zitadel.Close)
	env := map[string]string{"ZITADEL_URL": zitadel.URL, "ZITADEL_PROJECT_ID": "abc", "ZITADEL_PROJECT_SECRET": "s"}
	cfg, err := config.FromEnv(func(name string) (string, bool) { v, ok := env[name]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	for _, pattern := range a.RoutePatterns() {
		mux.Handle(pattern, a.Routes())
	}
	mux.Handle("/orders", guard.Middleware(a.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		me, ok := a.Me(r.Context())
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		document, err := me.Profile(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write(document)
	})))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server, a
}

func TestHostedModeFromTheEnvironment(t *testing.T) {
	t.Parallel()
	server, a := hostedApp(t)
	if err := a.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, c := range []struct {
		cookie, location string
		status           int
	}{{"", "/login?next=%2Forders", http.StatusFound}, {"tok", "", http.StatusOK}} {
		r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/orders", nil)
		r.Header.Set("Accept", "text/html")
		if c.cookie != "" {
			r.AddCookie(&http.Cookie{Name: "zitadel_session_abc", Value: c.cookie})
		}
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != c.status || res.Header.Get("Location") != c.location {
			t.Error(res.StatusCode, res.Header)
		}
	}
}

func TestHostedModeHasNoOIDCRoutes(t *testing.T) {
	t.Parallel()
	_, a := hostedApp(t)
	want := []string{"POST /auth/logout", "/__nextgen/", "/.well-known/oauth-authorization-server/__nextgen/oauth/"}
	if !slices.Equal(a.RoutePatterns(), want) {
		t.Fatal(a.RoutePatterns())
	}
}

func TestMeNeedsTheSessionOfTheRequest(t *testing.T) {
	t.Parallel()
	_, a := hostedApp(t)
	if _, ok := a.Me(t.Context()); ok {
		t.Fatal("reads without a session")
	}
}

func TestAHostedLogoutEndsTheSessionThroughTheRoute(t *testing.T) {
	t.Parallel()
	server, _ := hostedApp(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(method, path string) *http.Response {
		r, _ := http.NewRequestWithContext(t.Context(), method, server.URL+path, nil)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Accept", "text/html")
		r.AddCookie(&http.Cookie{Name: "zitadel_session_abc", Value: "tok"})
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res
	}
	res := send(http.MethodPost, "/auth/logout")
	cookies := res.Cookies()
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" || len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Fatal(res.StatusCode, res.Header)
	}
	// ZITADEL no longer holds the session.
	if again := send(http.MethodGet, "/orders"); again.StatusCode != http.StatusFound {
		t.Fatal(again.StatusCode)
	}
}

func TestAHostedStepUpRefuses(t *testing.T) {
	t.Parallel()
	_, a := hostedApp(t)
	g, err := a.Guards().StepUp(authorize.ZitadelAssurance{MFA: true})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/a", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-zitadel_session_abc", Value: "tok"})
	w := httptest.NewRecorder()
	g.Decide(r).Write(w, r)
	if w.Code != http.StatusUnauthorized || w.Header().Get("Location") != "" {
		t.Fatal(w.Code, w.Header())
	}
}

func TestAHostedTeamSwitchGoesToTheLoginPage(t *testing.T) {
	t.Parallel()
	_, a := hostedApp(t)
	_, err := a.Sessions().SwitchTeam(t.Context(), session.ZitadelUserSession{Team: "a"}, "acme")
	e, ok := errors.AsType[*failure.ZitadelAuthError](err)
	if !ok || e.LoginURL == nil || e.LoginURL.String() != "/login?next=%2F&team_id=acme" {
		t.Fatal(err)
	}
}

// movedKeys serves new metadata and new keys in the place of the fake issuer.
type movedKeys struct{ answers map[string]string }

func (m *movedKeys) RoundTrip(r *http.Request) (*http.Response, error) {
	body, found := m.answers[r.URL.Path]
	if !found {
		return http.DefaultTransport.RoundTrip(r)
	}
	status := http.StatusOK
	if body == "" {
		status = http.StatusInternalServerError
	}
	return &http.Response{
		StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: r,
	}, nil
}

func TestAChangedKeysAddressIsFollowed(t *testing.T) {
	t.Parallel()
	var seconds atomic.Int64
	seconds.Store(time.Now().Unix())
	clock := func() time.Time { return time.Unix(seconds.Load(), 0) }
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(clock()))
	moved := &movedKeys{answers: map[string]string{}}
	a, err := auth.New(issuer.Config(), auth.WithClock(clock), auth.WithHTTPClient(&http.Client{Transport: moved}))
	if err != nil {
		t.Fatal(err)
	}
	api, err := a.Resource("https://orders.example.com")
	if err != nil {
		t.Fatal(err)
	}
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, err := jose.FromCryptoSigner(private, jose.ES256, "b")
	if err != nil {
		t.Fatal(err)
	}
	claims := func() jose.ZitadelClaims {
		now := float64(seconds.Load())
		return jose.ZitadelClaims{
			"iss": issuer.URL, "sub": "ada", "client_id": "c", "jti": strconv.FormatInt(seconds.Load(), 10),
			"aud": []any{"https://orders.example.com"}, "iat": now, "exp": now + 300,
		}
	}
	verify := func(raw string) error {
		token, err := credential.NewAccessToken(raw)
		if err != nil {
			return err
		}
		_, err = api.Verify(t.Context(), token)
		return err
	}
	issued := func() string { return issuer.Sign("at+jwt", claims()) }
	rotated := func() string {
		raw, err := jose.Sign(t.Context(), other, map[string]any{"typ": "at+jwt"}, claims())
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if err := verify(issued()); err != nil {
		t.Fatal(err)
	}
	jwk, err := jose.MarshalJWK(other.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	moved.answers["/.well-known/openid-configuration"] = `{"issuer":"` + issuer.URL + `","token_endpoint":"` +
		issuer.URL + `/token","jwks_uri":"` + issuer.URL + `/moved"}`
	moved.answers["/moved"] = ""
	seconds.Add(3601)
	if err := verify(rotated()); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Fatal(err)
	}
	if err := verify(issued()); err != nil {
		t.Fatal(err)
	}
	moved.answers["/moved"] = `{"keys":[` + string(jwk) + `]}`
	seconds.Add(31)
	if err := verify(rotated()); err != nil {
		t.Fatal(err)
	}
	if err := verify(issued()); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

func TestNoPublicSignatureNamesAnInternalPackage(t *testing.T) {
	t.Parallel()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"internal", "spec", "examples", "testdata", "dist"}, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		internal := map[string]bool{}
		for _, spec := range file.Imports {
			if name := strings.Trim(spec.Path.Value, `"`); strings.Contains(name, "/internal/") {
				internal[name[strings.LastIndex(name, "/")+1:]] = true
			}
		}
		check := func(name string, node ast.Node) {
			ast.Inspect(node, func(n ast.Node) bool {
				switch found := n.(type) {
				case *ast.Field:
					// An unexported field of a struct is not part of the surface.
					if len(found.Names) > 0 && !slices.ContainsFunc(found.Names, (*ast.Ident).IsExported) {
						return false
					}
				case *ast.SelectorExpr:
					if pkg, ok := found.X.(*ast.Ident); ok && internal[pkg.Name] {
						t.Error(path, name, "names", pkg.Name+"."+found.Sel.Name)
					}
				}
				return true
			})
		}
		for _, declaration := range file.Decls {
			switch d := declaration.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() {
					if d.Type.Results != nil {
						check(d.Name.Name, d.Type.Results)
					}
					for _, param := range d.Type.Params.List {
						check(d.Name.Name, param.Type)
					}
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if s, ok := spec.(*ast.TypeSpec); ok && s.Name.IsExported() {
						check(s.Name.Name, s.Type)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestThePlumbingIsNotExported(t *testing.T) {
	t.Parallel()
	for value, methods := range map[any][]string{
		&grant.ZitadelTokenClient{}: {"Post"},
		&session.ZitadelHostedSession{}: {"ProjectID", "ProjectSecret", "Timeout", "TrustsForwardedHeaders", "Origin",
			"Cookies", "Cookie", "CookieName", "Copy", "Retire", "SignOut", "Me"},
		&auth.ZitadelAuth{}: {"Services", "Parts", "AllowedPrivateHosts"},
	} {
		for _, method := range methods {
			if _, found := reflect.TypeOf(value).MethodByName(method); found {
				t.Errorf("%T.%s is exported", value, method)
			}
		}
	}
}

func TestTheCacheAndClockAreTheOnesGiven(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	cache := port.NewMemoryCache(time.Now, 0)
	now := time.Date(2031, 5, 6, 7, 8, 9, 0, time.UTC)
	a, err := auth.New(issuer.Config(), auth.WithCache(cache), auth.WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	if a.Cache() != cache {
		t.Fatal("the cache is not the one given")
	}
	if got := a.Clock()(); !got.Equal(now) {
		t.Fatal(got)
	}
}

func TestNewMakesNoCallToTheIssuer(t *testing.T) {
	t.Parallel()
	gone := httptest.NewServer(http.NotFoundHandler())
	address := gone.URL
	gone.Close()
	if _, err := auth.New(config.ZitadelAuthConfig{Issuer: identifier.ZitadelIssuer(address), ClientID: "app"}); err != nil {
		t.Fatal(err)
	}
}

func TestReadyNeedsTheIssuer(t *testing.T) {
	t.Parallel()
	gone := httptest.NewServer(http.NotFoundHandler())
	address := gone.URL
	gone.Close()
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: identifier.ZitadelIssuer(address), ClientID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Ready(t.Context()); err == nil {
		t.Fatal("ready without an issuer")
	}
}

func TestTheDefaultGuardProtectsWithoutWebSettings(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: identifier.ZitadelIssuer(issuer.URL), ClientID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	page := guard.Middleware(a.DefaultGuard())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	w := httptest.NewRecorder()
	page.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://app.example.com/orders", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code)
	}
}

func TestLogoutReturnsToTheNamedPageLoggedOut(t *testing.T) {
	t.Parallel()
	server, _, _ := serve(t)
	client := browser(t)
	res, err := client.Get(server.URL + "/orders")
	read(t, res, err)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err = client.PostForm(server.URL+"/auth/logout", url.Values{"return_to": {"/bye"}})
	read(t, res, err)
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	res, err = client.Get(server.URL + "/auth/logout/callback?state=" + url.QueryEscape(location.Query().Get("state")))
	read(t, res, err)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/bye" {
		t.Fatal(res.StatusCode, res.Header.Get("Location"))
	}
	res, err = client.Get(server.URL + "/orders")
	read(t, res, err)
	if res.StatusCode != http.StatusFound {
		t.Fatal("still logged in", res.StatusCode)
	}
}

func TestTheRoutesAreAtTheSharedPaths(t *testing.T) {
	t.Parallel()
	seal, err := credential.NewSecret("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{seal})
	if err != nil {
		t.Fatal(err)
	}
	lifetime := config.ZitadelLifetime{Idle: time.Hour, Max: 2 * time.Hour}
	source, err := session.NewStored(session.NewMemoryStore(), sealer, lifetime, time.Now, session.Insecure())
	if err != nil {
		t.Fatal(err)
	}
	server, _, _ := serve(t, auth.WithSessionSource(source))
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for name, c := range map[string]struct {
		method, path string
		status       int
	}{
		"login":             {http.MethodGet, "/auth/login", http.StatusFound},
		"callback":          {http.MethodGet, "/auth/callback", http.StatusBadRequest},
		"logout":            {http.MethodPost, "/auth/logout", http.StatusSeeOther},
		"logoutReturn":      {http.MethodGet, "/auth/logout/callback", http.StatusBadRequest},
		"backChannelLogout": {http.MethodPost, "/auth/backchannel-logout", http.StatusBadRequest},
	} {
		r, _ := http.NewRequestWithContext(t.Context(), c.method, server.URL+c.path, nil)
		res, err := client.Do(r)
		read(t, res, err)
		if res.StatusCode != c.status {
			t.Error(name, res.StatusCode)
		}
	}
}

func TestDecideAllKeepsTheOrder(t *testing.T) {
	t.Parallel()
	_, issuer, a := serve(t, auth.WithDecider(firstObject{}))
	p := caller(t, issuer, a)
	one := permission.ZitadelObjectRef{Type: "d", ID: "1"}
	two := permission.ZitadelObjectRef{Type: "d", ID: "2"}
	answers, err := a.DecideAll(t.Context(), p, permission.Action("view"), []permission.ZitadelObjectRef{one, two})
	if err != nil {
		t.Fatal(err)
	}
	if len(answers) != 2 || !answers[0].Allowed || answers[1].Allowed {
		t.Fatal(answers)
	}
}

func TestHostedReadyNeedsNoCall(t *testing.T) {
	t.Parallel()
	_, a := hostedApp(t)
	if err := a.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestExportedTypesStartWithZitadel(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				name := spec.(*ast.TypeSpec).Name.Name
				if ast.IsExported(name) && !strings.HasPrefix(name, "Zitadel") {
					t.Error(file, name)
				}
			}
		}
	}
}
