package logout_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"go.zitadel.com/auth/config"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"encoding/json"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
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
	return newAppWithCache(t, nil, stored, wrap...)
}

func newAppWithCache(t *testing.T, cache port.ZitadelCache, stored bool, wrap ...func(*session.ZitadelMemoryStore) session.ZitadelUserSessionStore) app {
	t.Helper()
	clock := testkit.NewFixedClock(time.Unix(1_700_000_000, 0))
	issuer := testkit.NewFakeIssuer(t, clock)
	cfg, err := issuer.Config().WithDefaults()
	if err != nil {
		t.Fatal(err)
	}
	services := port.ZitadelServices{Clock: clock.Now}.WithDefaults()
	if cache != nil {
		services.Cache = cache
	}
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
	if got := a.issuer.Revoked(); len(got) != 2 || got[0] != "refresh" {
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
	if got := a.issuer.Revoked(); len(got) != 2 || got[0] != "refresh" {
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

func TestTheSameMessageOfAnotherIssuerIsAccepted(t *testing.T) {
	t.Parallel()
	cache := port.NewMemoryCache(time.Now, 0)
	a := newAppWithCache(t, cache, true)
	b := newAppWithCache(t, cache, true)
	first, err := a.logout.BackChannel()
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.logout.BackChannel()
	if err != nil {
		t.Fatal(err)
	}
	a.logIn(t)
	b.logIn(t)
	message := func(x app) string {
		now := x.clock.Now()
		return x.issuer.Sign("logout+jwt", jose.ZitadelClaims{
			"iss": x.issuer.URL, "aud": []any{string(x.issuer.Config().ClientID)}, "jti": "shared-message",
			"iat": float64(now.Unix()), "exp": float64(now.Add(time.Minute).Unix()), "sid": "sid-ada",
			"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
		})
	}
	w := httptest.NewRecorder()
	first.ServeHTTP(w, post(message(a)))
	if w.Code != http.StatusOK {
		t.Fatal("the first issuer", w.Code)
	}
	w = httptest.NewRecorder()
	second.ServeHTTP(w, post(message(b)))
	if w.Code != http.StatusOK {
		t.Fatal("the second issuer", w.Code)
	}
	w = httptest.NewRecorder()
	first.ServeHTTP(w, post(message(a)))
	if w.Code != http.StatusBadRequest {
		t.Fatal("the first issuer again", w.Code)
	}
}

type vectorKeys struct {
	rsa, other *rsa.PrivateKey
}

func newVectorKeys(t *testing.T) vectorKeys {
	t.Helper()
	var k vectorKeys
	var err error
	if k.rsa, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	if k.other, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	return k
}

func (k vectorKeys) jwks(t *testing.T) json.RawMessage {
	t.Helper()
	encode := base64.RawURLEncoding.EncodeToString
	rsaKey := func(kid, alg string, key *rsa.PrivateKey) map[string]any {
		return map[string]any{
			"use": "sig", "kty": "RSA", "kid": kid, "alg": alg,
			"n": encode(key.N.Bytes()), "e": encode(big.NewInt(int64(key.E)).Bytes()),
		}
	}
	raw, err := json.Marshal(map[string]any{"keys": []any{
		rsaKey("rsa-1", "RS256", k.rsa),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func unsigned(header, claims string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(header)) + "." + base64.RawURLEncoding.EncodeToString([]byte(claims))
}

func (k vectorKeys) sign(t *testing.T, header, claims string) string {
	t.Helper()
	return signedWith(t, k.rsa, header, claims)
}

func signedWith(t *testing.T, key *rsa.PrivateKey, header, claims string) string {
	t.Helper()
	input := unsigned(header, claims)
	sum := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func TestLogoutVectors(t *testing.T) {
	t.Parallel()
	keys := newVectorKeys(t)
	v := struct {
		Now      int64
		Issuer   identifier.ZitadelIssuer
		ClientID identifier.ZitadelClientID
		JWKS     json.RawMessage
	}{
		ClientID: "app",
		Issuer:   "https://zitadel.example.com",
		Now:      1800000000,

		JWKS: keys.jwks(t)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(v.JWKS) }))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return time.Unix(v.Now, 0) }
	var logs bytes.Buffer
	services := port.ZitadelServices{Clock: clock, HTTPClient: server.Client(), Logger: slog.New(slog.NewTextHandler(&logs, nil))}.WithDefaults()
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
	for _, c := range []logoutCase{
		{
			Name:     "by session",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"a","sid":"s1"}`),
			Accepted: true,
		},
		{
			Name:     "by user, type JWT",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"JWT"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"b","sub":"ada"}`),
			Accepted: true,
		},
		{
			Name:     "no event",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"c","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "with nonce",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"d","nonce":"n","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "wrong audience",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"other","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"e","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "wrong issuer",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://evil.example.com","jti":"f","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "expired",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1799996400,"iat":1799996300,"iss":"https://zitadel.example.com","jti":"g","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "no token ID",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "no user and no session",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"h"}`),
			Accepted: false,
		},
		{
			Name:     "access token type",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"i","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "wrong key",
			Token:    signedWith(t, keys.other, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"k","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "type with the application prefix",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"application/logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"l","sid":"s1"}`),
			Accepted: true,
		},
		{
			Name:     "empty type",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":""}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"m","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "type that is a number",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":5}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"n","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "type that is null",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":null}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"o","sid":"s1"}`),
			Accepted: false,
		},
		{
			Name:     "empty token ID",
			Token:    keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"","sid":"s1"}`),
			Accepted: false,
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			w := httptest.NewRecorder()
			receiver.ServeHTTP(w, post(c.Token))
			if (w.Code == http.StatusOK) != c.Accepted {
				t.Error(c.Name, w.Code)
			}
		})
	}
	t.Run("a repeated message is proof_repeated", func(t *testing.T) {
		message := keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"r","sid":"s1"}`)
		receiver.ServeHTTP(httptest.NewRecorder(), post(message))
		logs.Reset()
		receiver.ServeHTTP(httptest.NewRecorder(), post(message))
		if !strings.Contains(logs.String(), string(failure.CodeProofRepeated)) {
			t.Error(logs.String())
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

func TestLogoutKeepsADotInTheReturnAddress(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	redirect, err := a.logout.Start(request("/", a.logIn(t)), logout.ZitadelLogoutStartOptions{ReturnTo: "/bye.html"})
	if err != nil {
		t.Fatal(err)
	}
	state := redirect.Location.Query().Get("state")
	back, err := a.logout.Finish(request("/auth/logout/callback?state="+url.QueryEscape(state), redirect.Cookies))
	if err != nil || back.Location.String() != "/bye.html" {
		t.Fatal(back.Location, err)
	}
}

func TestLogoutRefusesAChangedState(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(string) string{
		"shorter":         func(state string) string { return state[1:] },
		"longer":          func(state string) string { return state + "x" },
		"in another case": strings.ToUpper,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t, true)
			redirect, err := a.logout.Start(request("/", a.logIn(t)), logout.ZitadelLogoutStartOptions{})
			if err != nil {
				t.Fatal(err)
			}
			state := redirect.Location.Query().Get("state")
			_, err = a.logout.Finish(request("/auth/logout/callback?state="+url.QueryEscape(change(state)), redirect.Cookies))
			if !errors.Is(err, failure.CodeCallbackInvalid) {
				t.Fatal(err)
			}
		})
	}
}

func TestLogoutRefusesAStateThatTheApplicationDidNotSeal(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	redirect, err := a.logout.Start(request("/", a.logIn(t)), logout.ZitadelLogoutStartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cookie := *redirect.Cookies[len(redirect.Cookies)-1]
	cookie.Value = "x./bye"
	_, err = a.logout.Finish(request("/auth/logout/callback?state=x", []*http.Cookie{&cookie}))
	if !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Fatal(err)
	}
}

func TestLogoutGoesToTheReturnPageWithoutASession(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	redirect, err := a.logout.Start(request("/", nil), logout.ZitadelLogoutStartOptions{ReturnTo: "/bye"})
	if err != nil || redirect.Location.String() != "/bye" || len(redirect.Cookies) != 0 {
		t.Fatal(redirect.Location, redirect.Cookies, err)
	}
}

func logoutClaims(a app) jose.ZitadelClaims {
	now := a.clock.Now()
	return jose.ZitadelClaims{
		"iss": a.issuer.URL, "aud": []any{string(a.issuer.Config().ClientID)}, "jti": "message",
		"iat": float64(now.Unix()), "exp": float64(now.Add(time.Minute).Unix()), "sid": "sid-ada",
		"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
	}
}

func TestBackChannelEndsTheSessionsForEachTokenType(t *testing.T) {
	t.Parallel()
	for _, typ := range []string{"JWT", "logout+jwt"} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			a := newApp(t, true)
			receiver, err := a.logout.BackChannel()
			if err != nil {
				t.Fatal(err)
			}
			a.logIn(t)
			w := httptest.NewRecorder()
			receiver.ServeHTTP(w, post(a.issuer.Sign(typ, logoutClaims(a))))
			if w.Code != http.StatusOK {
				t.Error(typ, w.Code)
			}
			if _, found, _ := a.store.Read(t.Context(), "session-ada"); found {
				t.Error("session kept")
			}
		})
	}
}

func TestBackChannelRefusesATokenThatIsNoLogoutToken(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(jose.ZitadelClaims){
		"a nonce":                    func(c jose.ZitadelClaims) { c["nonce"] = "n" },
		"no event":                   func(c jose.ZitadelClaims) { delete(c, "events") },
		"an event that is no object": func(c jose.ZitadelClaims) { c["events"] = map[string]any{"http://schemas.openid.net/event/backchannel-logout": "yes"} },
		"an event that is a list":    func(c jose.ZitadelClaims) { c["events"] = map[string]any{"http://schemas.openid.net/event/backchannel-logout": []any{}} },
		"no jti":                     func(c jose.ZitadelClaims) { delete(c, "jti") },
		"no subject or session":      func(c jose.ZitadelClaims) { delete(c, "sid") },
		"another audience":           func(c jose.ZitadelClaims) { c["aud"] = []any{"x"} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t, true)
			receiver, err := a.logout.BackChannel()
			if err != nil {
				t.Fatal(err)
			}
			a.logIn(t)
			c := logoutClaims(a)
			edit(c)
			w := httptest.NewRecorder()
			receiver.ServeHTTP(w, post(a.issuer.Sign("logout+jwt", c)))
			if w.Code != http.StatusBadRequest {
				t.Error(name, w.Code)
			}
			if _, found, _ := a.store.Read(t.Context(), "session-ada"); !found {
				t.Error("session ended")
			}
		})
	}
}

func TestBackChannelAnswersTheTypeOfTheToken(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		typ  string
		want int
	}{
		"a type in another case": {typ: "Logout+JWT", want: http.StatusOK},
		"another type":           {typ: "at+jwt", want: http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t, true)
			receiver, err := a.logout.BackChannel()
			if err != nil {
				t.Fatal(err)
			}
			a.logIn(t)
			w := httptest.NewRecorder()
			receiver.ServeHTTP(w, post(a.issuer.Sign(c.typ, logoutClaims(a))))
			if w.Code != c.want {
				t.Error(name, w.Code)
			}
		})
	}
}

func TestBackChannelAcceptsOnlyOneOfTwoEqualMessagesAtTheSameMoment(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	receiver, err := a.logout.BackChannel()
	if err != nil {
		t.Fatal(err)
	}
	a.logIn(t)
	message := a.issuer.Sign("logout+jwt", logoutClaims(a))
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			receiver.ServeHTTP(w, post(message))
			codes[i] = w.Code
		}()
	}
	wg.Wait()
	if !(codes[0] == http.StatusOK && codes[1] == http.StatusBadRequest || codes[0] == http.StatusBadRequest && codes[1] == http.StatusOK) {
		t.Fatal(codes)
	}
}

func TestBackChannelRefusesABodyOfMoreThanAMiB(t *testing.T) {
	t.Parallel()
	a := newApp(t, true)
	receiver, err := a.logout.BackChannel()
	if err != nil {
		t.Fatal(err)
	}
	a.logIn(t)
	r := httptest.NewRequest(http.MethodPost, "/auth/backchannel-logout", strings.NewReader("logout_token="+strings.Repeat("a", 1<<20)))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	receiver.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Error(w.Code)
	}
	if _, found, _ := a.store.Read(t.Context(), "session-ada"); !found {
		t.Error("session ended")
	}
}
