package logout_test

import (
	"context"
	"errors"
	"go.zitadel.com/auth/config"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"encoding/json"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/vectors"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

type app struct {
	issuer   *testkit.ZitadelFakeIssuer
	clock    *testkit.ZitadelFixedClock
	store    *session.ZitadelMemoryStore
	sessions *session.ZitadelStoredSession
	logout   *logout.ZitadelLogout
}

// failing is a session store whose first deletion fails.
type failing struct {
	*session.ZitadelMemoryStore
	failed bool
}

func (f *failing) DeleteByServerSession(ctx context.Context, id identifier.ZitadelServerSessionID) error {
	if !f.failed {
		f.failed = true
		return errors.New("the store is down")
	}
	return f.ZitadelMemoryStore.DeleteByServerSession(ctx, id)
}

func newApp(t *testing.T, stored bool, wrap ...func(*session.ZitadelMemoryStore) session.ZitadelUserSessionStore) app {
	t.Helper()
	clock := testkit.NewFixedClock(time.Unix(1_700_000_000, 0))
	issuer := testkit.NewFakeIssuer(t, clock)
	cfg, err := issuer.Config().WithDefaults()
	if err != nil {
		t.Fatal(err)
	}
	services := port.ZitadelServices{Clock: clock.Now}.WithDefaults()
	discovery := metadata.NewDiscovery(services.HTTPClient, services.Cache, clock.Now)
	source := func(ctx context.Context) (metadata.ZitadelServerMetadata, error) {
		return discovery.Discover(ctx, cfg.Issuer)
	}
	sealer, err := credential.NewSealer(cfg.Secrets)
	if err != nil {
		t.Fatal(err)
	}
	a := app{issuer: issuer, clock: clock, store: session.NewMemoryStore()}
	var store session.ZitadelUserSessionStore = a.store
	for _, w := range wrap {
		store = w(a.store)
	}
	a.sessions, err = session.NewStored(store, sealer, cfg.Lifetime, clock.Now, session.Insecure())
	if err != nil {
		t.Fatal(err)
	}
	var sessions session.ZitadelUserSessionSource = a.sessions
	if !stored {
		sessions, _ = session.NewCookie(sealer, cfg.Lifetime, clock.Now, session.Insecure())
	}
	a.logout = logout.NewLogout(logout.ZitadelLogoutParts{
		Services: services, Sessions: sessions, ClientID: cfg.ClientID, DefaultReturnTo: "/", Sealer: sealer,
		Tokens:    grant.NewTokenClient(services, source, credential.NewPublicCredential(), cfg.ClientID),
		ReturnURL: "http://127.0.0.1:8080/auth/logout/callback", Insecure: true,
		Keys: func(ctx context.Context) (*jose.ZitadelKeySet, error) {
			m, err := source(ctx)
			if err != nil {
				return nil, err
			}
			return jose.NewKeySet(services.HTTPClient, m.KeysURL, services.Cache, clock.Now), nil
		},
		Algorithms: jose.StandardAlgorithms(), Leeway: time.Minute,
	})
	return a
}

func (a app) logIn(t *testing.T) []*http.Cookie {
	t.Helper()
	s := testkit.NewFakeUser("ada").Session()
	s.CreatedAt, s.LastUsed, s.ServerSessionID = a.clock.Now(), a.clock.Now(), "sid-ada"
	s.Tokens.IDToken, _ = credential.NewIDToken("id")
	s.Tokens.RefreshToken, _ = credential.NewRefreshToken("refresh")
	cookies, err := a.sessions.Save(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	return cookies
}

func request(target string, cookies []*http.Cookie) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	for _, c := range cookies {
		if c.MaxAge >= 0 {
			r.AddCookie(c)
		}
	}
	return r
}

func TestStartAndFinish(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	redirect, err := a.logout.Start(request("/", a.logIn(t)), logout.ZitadelLogoutStartOptions{ReturnTo: "/goodbye", RevokeTokens: true})
	if err != nil {
		t.Fatal(err)
	}
	q := redirect.Location.Query()
	if redirect.Location.Path != "/end_session" || q.Get("id_token_hint") != "id" || q.Get("state") == "" {
		t.Fatal(redirect.Location)
	}
	if _, found, _ := a.store.Read(t.Context(), "session-ada"); found {
		t.Fatal("session kept")
	}
	if got := a.issuer.Revoked(); len(got) != 1 || got[0] != "refresh" {
		t.Fatal(got)
	}
	back, err := a.logout.Finish(request("/auth/logout/callback?state="+url.QueryEscape(q.Get("state")), redirect.Cookies))
	if err != nil || back.Location.String() != "/goodbye" {
		t.Fatal(back.Location, err)
	}
	if _, err := a.logout.Finish(request("/auth/logout/callback?state=x", redirect.Cookies)); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Fatal(err)
	}
}

func TestRevocationSkipsAResourceWithoutAToken(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	cookies := a.logIn(t)
	s, found, err := a.sessions.Load(request("/", cookies))
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if _, err := a.sessions.Save(t.Context(), s.WithResourceTokens("https://payroll.example.com", grant.ZitadelTokenSet{})); err != nil {
		t.Fatal(err)
	}
	if s, _, _ = a.sessions.Load(request("/", cookies)); len(s.ResourceTokens) != 1 {
		t.Fatal("not stored", s.ResourceTokens)
	}
	if _, err := a.logout.Start(request("/", cookies), logout.ZitadelLogoutStartOptions{RevokeTokens: true}); err != nil {
		t.Fatal(err)
	}
	if got := a.issuer.Revoked(); len(got) != 1 || got[0] != "refresh" {
		t.Fatal(got)
	}
}

func TestStartWithoutSessionAndForeignReturn(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	redirect, err := a.logout.Start(request("/", nil), logout.ZitadelLogoutStartOptions{ReturnTo: "https://evil.example.com"})
	if err != nil || redirect.Location.String() != "/" {
		t.Fatal(redirect.Location, err)
	}
}

func post(token string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/auth/backchannel-logout", strings.NewReader(url.Values{"logout_token": {token}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestBackChannel(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	receiver, err := a.logout.BackChannel()
	if err != nil {
		t.Fatal(err)
	}
	a.logIn(t)
	token := a.issuer.LogoutToken("", "sid-ada")
	for i, c := range []struct {
		token string
		want  int
	}{
		{a.issuer.Token(testkit.NewFakeUser("ada"), "https://api"), 400},
		{"nonsense", 400},
		{token, 200},
		{token, 400},
	} {
		w := httptest.NewRecorder()
		receiver.ServeHTTP(w, post(c.token))
		if w.Code != c.want {
			t.Error(i, w.Code)
		}
	}
	if _, found, _ := a.store.Read(t.Context(), "session-ada"); found {
		t.Fatal("session kept")
	}
	w := httptest.NewRecorder()
	receiver.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal(w.Code)
	}
	t.Run("a message can come again after a failure of the store", func(t *testing.T) {
		b := newApp(t, true, func(s *session.ZitadelMemoryStore) session.ZitadelUserSessionStore {
			return &failing{ZitadelMemoryStore: s}
		})
		again, err := b.logout.BackChannel()
		if err != nil {
			t.Fatal(err)
		}
		b.logIn(t)
		message := b.issuer.LogoutToken("", "sid-ada")
		for i, want := range []int{http.StatusServiceUnavailable, http.StatusOK, http.StatusBadRequest} {
			w := httptest.NewRecorder()
			again.ServeHTTP(w, post(message))
			if w.Code != want {
				t.Error(i, w.Code)
			}
		}
		if _, found, _ := b.store.Read(t.Context(), "session-ada"); found {
			t.Fatal("session kept")
		}
	})
	w = httptest.NewRecorder()
	receiver.ServeHTTP(w, post("nonsense"))
	if w.Body.Len() != 0 {
		t.Error("the server reads only the status", w.Body.String())
	}
}

func TestBackChannelNeedsAnIndex(t *testing.T) {
	t.Parallel()
	if _, err := newApp(t, false).logout.BackChannel(); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestLogoutVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		Now      int64
		Issuer   identifier.ZitadelIssuer
		ClientID identifier.ZitadelClientID
		JWKS     json.RawMessage
	}
	vectors.Load(t, "logout.json", &v)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(v.JWKS) }))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return time.Unix(v.Now, 0) }
	services := port.ZitadelServices{Clock: clock, HTTPClient: server.Client()}.WithDefaults()
	source := func(context.Context) (metadata.ZitadelServerMetadata, error) {
		return metadata.ZitadelServerMetadata{Issuer: v.Issuer}, nil
	}
	secret, _ := credential.NewSecret(strings.Repeat("s", 32))
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := session.NewStored(session.NewMemoryStore(), sealer, config.ZitadelLifetime{Idle: time.Hour, Max: time.Hour}, clock)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := logout.NewLogout(logout.ZitadelLogoutParts{
		Services: services, Sessions: sessions, ClientID: v.ClientID,
		Tokens: grant.NewTokenClient(services, source, credential.NewPublicCredential(), v.ClientID),
		Keys: func(context.Context) (*jose.ZitadelKeySet, error) {
			return jose.NewKeySet(server.Client(), address, services.Cache, clock), nil
		},
		Algorithms: jose.StandardAlgorithms(), Leeway: time.Minute,
	}).BackChannel()
	if err != nil {
		t.Fatal(err)
	}
	type logoutCase struct {
		Name, Token string
		Accepted    bool
	}
	vectors.Each(t, "logout.json", "cases", func(t *testing.T, c logoutCase) {
		w := httptest.NewRecorder()
		receiver.ServeHTTP(w, post(c.Token))
		if (w.Code == http.StatusOK) != c.Accepted {
			t.Error(c.Name, w.Code)
		}
	})
}

func TestAHostedLogoutClearsTheCookieWhenTheServerIsDown(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("x")
	source, err := session.NewHosted("abc", secret, http.DefaultClient, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	address, _ := url.Parse("http://127.0.0.1:1")
	l := logout.NewLogout(logout.ZitadelLogoutParts{Sessions: source.ForServer(address, false),
		Services: port.ZitadelServices{}.WithDefaults(), DefaultReturnTo: "/bye"})
	r := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-zitadel_session_abc", Value: "tok"})
	redirect, err := l.Start(r, logout.ZitadelLogoutStartOptions{})
	if err != nil || redirect.Location.String() != "/bye" || len(redirect.Cookies) != 1 || redirect.Cookies[0].MaxAge >= 0 {
		t.Fatal(redirect, err)
	}
}

func TestLogoutOnlyReturnsToThisSite(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	for value, want := range map[string]string{
		"/orders?page=2": "/orders?page=2", "/": "/",
		"//evil.example.com": "/", `/\evil.example.com`: "/", "/%2F%2Fevil.example.com": "/",
		"/%5Cevil.example.com": "/", "https://evil.example.com/a": "/", "javascript:alert(1)": "/", "orders": "/",
	} {
		redirect, err := a.logout.Start(request("/", nil), logout.ZitadelLogoutStartOptions{ReturnTo: value})
		if err != nil || redirect.Location.String() != want {
			t.Error(value, redirect.Location, err)
		}
	}
	t.Run("an address of the application is this site", func(t *testing.T) {
		redirect, err := a.logout.Start(request("/", nil), logout.ZitadelLogoutStartOptions{ReturnTo: "http://127.0.0.1:8080/bye"})
		if err != nil || redirect.Location.String() != "/bye" {
			t.Error(redirect.Location, err)
		}
	})
}
