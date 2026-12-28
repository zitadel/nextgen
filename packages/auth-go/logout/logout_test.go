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

func TestLogoutVectors(t *testing.T) {
	t.Parallel()
	v := struct {
		Now      int64
		Issuer   identifier.ZitadelIssuer
		ClientID identifier.ZitadelClientID
		JWKS     json.RawMessage
	}{
		ClientID: "app",
		Issuer:   "https://zitadel.example.com",
		JWKS:     json.RawMessage(`{"keys":[{"use":"sig","kty":"RSA","kid":"rsa-1","alg":"RS256","n":"nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q","e":"AQAB"}]}`),
		Now:      1800000000,
	}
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
	for _, c := range []logoutCase{
		{
			Name:     "by session",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCvmjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpciQSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWCNSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw",
			Accepted: true,
		},
		{
			Name:     "by user, type JWT",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3LrcymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUebre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A",
			Accepted: true,
		},
		{
			Name:     "no event",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQeoCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSiAeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGBY3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ",
			Accepted: false,
		},
		{
			Name:     "with nonce",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupMqiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPEBberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ",
			Accepted: false,
		},
		{
			Name:     "wrong audience",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZo5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqdnCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ",
			Accepted: false,
		},
		{
			Name:     "wrong issuer",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQdboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB458MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGlc3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw",
			Accepted: false,
		},
		{
			Name:     "expired",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCMrqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGlZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg",
			Accepted: false,
		},
		{
			Name:     "no token ID",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOGT0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwPD6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNHBGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ",
			Accepted: false,
		},
		{
			Name:     "no user and no session",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJqCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wODcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A",
			Accepted: false,
		},
		{
			Name:     "access token type",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydWeytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Qrh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg",
			Accepted: false,
		},
		{
			Name:     "wrong key",
			Token:    "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiLCJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMAwfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOofwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ",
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
