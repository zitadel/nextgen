package session_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/session"
)

var lifetime = config.ZitadelLifetime{Idle: time.Hour, Max: 4 * time.Hour}

type world struct {
	now    time.Time
	answer func(w http.ResponseWriter)
}

func (w *world) clock() time.Time { return w.now }

func newWorld() *world { return &world{now: time.Unix(10_000, 0).UTC()} }

func sealer(t *testing.T) credential.ZitadelSealer {
	t.Helper()
	secret, _ := credential.NewSecret(strings.Repeat("s", 32))
	s, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func renewer(t *testing.T, w *world) *grant.ZitadelTokenRenewer {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		w.answer(rw)
	}))
	t.Cleanup(server.Close)
	address, _ := url.Parse(server.URL)
	services := port.ZitadelServices{HTTPClient: server.Client(), Clock: w.clock}.WithDefaults()
	source := func(context.Context) (metadata.ZitadelServerMetadata, error) {
		return metadata.ZitadelServerMetadata{TokenEndpoint: address}, nil
	}
	client := grant.NewTokenClient(services, source, credential.NewPublicCredential(), "app")
	return grant.NewTokenRenewer(client, sealer(t), services)
}

func login(w *world) session.ZitadelUserSession {
	s := session.ZitadelUserSession{ID: "s1", UserID: "ada", ServerSessionID: "z1", CreatedAt: w.now, LastUsed: w.now,
		Claims: jose.ZitadelClaims{"auth_time": float64(w.now.Unix())}}
	s.Tokens.AccessToken, _ = credential.NewAccessToken("access-old")
	s.Tokens.RefreshToken, _ = credential.NewRefreshToken("refresh-old")
	s.Tokens.ExpiresAt = w.now.Add(10 * time.Minute)
	return s
}

func request(cookies []*http.Cookie) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		if c.MaxAge >= 0 {
			r.AddCookie(c)
		}
	}
	return r
}

func cookieSource(t *testing.T, w *world) *session.ZitadelCookieSession {
	t.Helper()
	c, err := session.NewCookie(sealer(t), lifetime, w.clock)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRenewsAnExpiringTokenAndReturnsTheNewCookie(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	w.answer = func(rw http.ResponseWriter) {
		fmt.Fprint(rw, `{"access_token":"access-new","token_type":"Bearer","expires_in":600,"refresh_token":"refresh-new"}`)
	}
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	cookies, _ := c.Save(t.Context(), login(w))
	w.now = w.now.Add(10 * time.Minute)
	s, found, set, err := sessions.Fresh(request(cookies))
	if err != nil || !found || len(set) == 0 {
		t.Fatal(found, err)
	}
	token, err := s.AccessToken()
	if err != nil || token.Reveal() != "access-new" {
		t.Fatal(err)
	}
}

func TestAnAnswerWithoutScopeKeepsTheScopes(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	w.answer = func(rw http.ResponseWriter) {
		fmt.Fprint(rw, `{"access_token":"access-new","token_type":"Bearer","expires_in":600,"refresh_token":"refresh-new"}`)
	}
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	before := login(w)
	before.Tokens.Scopes = []identifier.ZitadelScope{"orders:read"}
	cookies, _ := c.Save(t.Context(), before)
	w.now = w.now.Add(10 * time.Minute)
	s, _, _, err := sessions.Fresh(request(cookies))
	if err != nil || len(s.Tokens.Scopes) != 1 || s.Tokens.Scopes[0] != "orders:read" {
		t.Fatal("an answer without scope keeps the scopes", s.Tokens.Scopes, err)
	}
}

func TestRefusedRenewalKeepsTheCookie(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	w.answer = func(rw http.ResponseWriter) {
		rw.WriteHeader(400)
		fmt.Fprint(rw, `{"error":"invalid_request"}`)
	}
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	cookies, _ := c.Save(t.Context(), login(w))
	at := w.now
	for offset, want := range map[time.Duration]struct {
		found bool
		err   error
	}{
		10*time.Minute - time.Second: {true, nil},
		10*time.Minute + time.Second: {true, failure.CodeTryAgain},
		12 * time.Minute:             {false, nil},
	} {
		w.now = at.Add(offset)
		s, found, set, err := sessions.Fresh(request(cookies))
		if err != nil || found != want.found || len(set) != 0 {
			t.Fatal(offset, found, set, err)
		}
		if found {
			if _, err := s.AccessToken(); !errors.Is(err, want.err) {
				t.Error(offset, err)
			}
		}
	}
}

func TestEndsALoginWithoutARefreshTokenWithItsToken(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	last := login(w)
	last.Tokens.RefreshToken = credential.ZitadelRefreshToken{}
	last.Tokens.ExpiresAt = w.now
	cookies, _ := c.Save(t.Context(), last)
	if _, found, _, err := sessions.Fresh(request(cookies)); found || err != nil {
		t.Fatal("an expired login without a refresh token", found, err)
	}
}

func TestNeverDeletesTheCookieAfterARefusalSLaterGives(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	w.answer = func(rw http.ResponseWriter) {
		rw.WriteHeader(400)
		fmt.Fprint(rw, `{"error":"invalid_request"}`)
	}
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	s := login(w)
	s.Tokens.ExpiresAt = w.now.Add(10 * time.Second)
	cookies, _ := c.Save(t.Context(), s)
	w.now = w.now.Add(20 * time.Second)
	opened, found, set, err := sessions.Fresh(request(cookies))
	if err != nil || !found || len(set) != 0 {
		t.Fatal(found, set, err)
	}
	if _, err := opened.AccessToken(); !errors.Is(err, failure.CodeTryAgain) {
		t.Fatal(err)
	}
}

func TestEndsAStoredSessionAfterARefusal(t *testing.T) {
	t.Parallel()
	w := newWorld()
	store := session.NewMemoryStore()
	c, _ := session.NewStored(store, sealer(t), lifetime, w.clock)
	w.answer = func(rw http.ResponseWriter) {
		rw.WriteHeader(400)
		fmt.Fprint(rw, `{"error":"invalid_grant"}`)
	}
	cookies, _ := c.Save(t.Context(), login(w))
	w.now = w.now.Add(10 * time.Minute)
	_, found, set, err := session.NewSessions(c, renewer(t, w), w.clock, nil).Fresh(request(cookies))
	if err != nil || found || len(set) != 1 || set[0].MaxAge >= 0 {
		t.Fatal(found, set, err)
	}
	if _, ok, _ := store.Read(t.Context(), "s1"); ok {
		t.Fatal("not deleted")
	}
}

func TestSwitchesOnlyToTheActiveTeamWithoutANewLogin(t *testing.T) {
	t.Parallel()
	w := newWorld()
	to, _ := url.Parse("/auth/login?team=b")
	sessions := session.NewSessions(cookieSource(t, w), nil, w.clock, func(identifier.ZitadelTeamID) *url.URL { return to })
	s := login(w)
	s.Team = "a"
	if _, err := sessions.SwitchTeam(t.Context(), s, "a"); err != nil {
		t.Fatal(err)
	}
	_, err := sessions.SwitchTeam(t.Context(), s, "b")
	e, ok := errors.AsType[*failure.ZitadelAuthError](err)
	if !ok || e.Code != failure.CodeLoginRequired || e.LoginURL != to {
		t.Fatal(err)
	}
}

func TestPrincipalAndContext(t *testing.T) {
	t.Parallel()
	w := newWorld()
	s := login(w)
	p, err := s.Principal(dialect.NewV4())
	if err != nil || p.Kind() != dialect.UserKind() || p.ID() != "ada" {
		t.Fatal(p, err)
	}
	got, ok := session.From(session.WithSession(t.Context(), s))
	if !ok || got.ID != "s1" {
		t.Fatal(got)
	}
	if _, ok := session.From(t.Context()); ok {
		t.Fatal("found")
	}
}

func TestDescribesTheCaller(t *testing.T) {
	t.Parallel()
	s := login(newWorld())
	s.Team, s.Actor, s.ACR, s.AMR = "acme", "support", "mfa", []string{"pwd", "mfa"}
	s.AuthTime = time.Unix(9_000, 0)
	p, err := s.Principal(dialect.NewV4())
	if err != nil {
		t.Fatal(err)
	}
	if p.ID() != "ada" || p.Claims().String("sid") != "z1" || p.Team() != "acme" || p.Actor() != "support" ||
		p.ACR() != "mfa" || len(p.AMR()) != 2 || p.AuthTime().Unix() != 9_000 {
		t.Error(p.ID(), p.Claims(), p.Team(), p.Actor(), p.ACR(), p.AMR(), p.AuthTime())
	}
}

func TestGivesTheTokenUntilItExpiresThenTryAgain(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	sessions := session.NewSessions(c, nil, w.clock, nil)
	cookies, _ := c.Save(t.Context(), login(w))
	s, found, err := sessions.Load(request(cookies))
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if token, err := s.AccessToken(); err != nil || token.Reveal() != "access-old" {
		t.Fatal(err)
	}
	w.now = w.now.Add(10 * time.Minute)
	if _, err := s.AccessToken(); !errors.Is(err, failure.CodeTryAgain) {
		t.Fatal(err)
	}
}

func TestNeedsALoginForAResourceThatItHasNoTokenFor(t *testing.T) {
	t.Parallel()
	if _, err := login(newWorld()).AccessTokenFor(identifier.ZitadelResourceURL("https://a")); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal(err)
	}
}

func TestGivesThePrincipalTheGrantedScopes(t *testing.T) {
	t.Parallel()
	s := login(newWorld())
	s.Tokens.Scopes = []identifier.ZitadelScope{"orders:read"}
	p, err := s.Principal(dialect.NewV4())
	if err != nil || !p.HasScope("orders:read") || p.HasScope("orders:write") {
		t.Fatal(p.Scopes(), err)
	}
}

func TestKeepsTheSessionWhenTheServerIsDown(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	w.answer = func(rw http.ResponseWriter) { rw.WriteHeader(503) }
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	at := w.now
	cookies, _ := c.Save(t.Context(), login(w))
	w.now = at.Add(10*time.Minute - time.Second)
	s, found, _, err := sessions.Fresh(request(cookies))
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if token, err := s.AccessToken(); err != nil || token.Reveal() != "access-old" {
		t.Fatal(token.Reveal(), err)
	}
	w.now = at.Add(10*time.Minute + 20*time.Second)
	s, found, _, err = sessions.Fresh(request(cookies))
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if _, err := s.AccessToken(); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Fatal(err)
	}
}

func TestATemporaryRenewalFailureSavesNothing(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	w.answer = func(rw http.ResponseWriter) { rw.WriteHeader(503) }
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	cookies, _ := c.Save(t.Context(), login(w))
	w.now = w.now.Add(10*time.Minute - time.Second)
	_, found, set, err := sessions.Fresh(request(cookies))
	if err != nil || !found || len(set) != 0 {
		t.Fatal(found, set, err)
	}
}

func TestRenewsAStoredSessionOnceForParallelRequestsAndSavesIt(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c, err := session.NewStored(session.NewMemoryStore(), sealer(t), lifetime, w.clock)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	calls := 0
	w.answer = func(rw http.ResponseWriter) {
		mu.Lock()
		calls++
		mu.Unlock()
		fmt.Fprint(rw, `{"access_token":"access-new","token_type":"Bearer","expires_in":600,"refresh_token":"refresh-new"}`)
	}
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	cookies, _ := c.Save(t.Context(), login(w))
	w.now = w.now.Add(10 * time.Minute)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			_, _, _, _ = sessions.Fresh(request(cookies))
		})
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatal(calls)
	}
	after, found, err := sessions.Load(request(cookies))
	if err != nil || !found || after.Tokens.RefreshToken.Reveal() != "refresh-new" {
		t.Fatal(found, err)
	}
}

func TestDoesNotRenewOnLoadSoThatNoCookieIsLost(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	w.answer = func(http.ResponseWriter) { t.Error("a load asked for a renewal") }
	sessions := session.NewSessions(c, renewer(t, w), w.clock, nil)
	cookies, _ := c.Save(t.Context(), login(w))
	w.now = w.now.Add(10*time.Minute + time.Second)
	if _, _, err := sessions.Load(request(cookies)); err != nil {
		t.Fatal(err)
	}
}
