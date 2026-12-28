package session_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"go.zitadel.com/auth/internal/vectors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/session"
)

func TestCookieRoundTrip(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	stored := login(w).WithResourceTokens("https://api", login(w).Tokens)
	stored.ResourceProjects = map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID{"https://api": "287456"}
	cookies, err := c.Save(t.Context(), stored)
	if err != nil {
		t.Fatal(err)
	}
	if got := cookies[0]; got.Name != "__Host-zitadel-session" || !got.Secure || !got.HttpOnly || got.Path != "/" || strings.Contains(got.Value, "access-old") {
		t.Fatal(got)
	}
	s, found, err := c.Load(request(cookies))
	if err != nil || !found || s.UserID != "ada" {
		t.Fatal(found, err)
	}
	if s.ResourceProjects["https://api"] != "287456" {
		t.Fatal(s.ResourceProjects)
	}
	token, err := s.AccessTokenFor("https://api")
	if err != nil || token.Reveal() != "access-old" {
		t.Fatal(err)
	}
	if _, err := s.AccessTokenFor("https://other"); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal(err)
	}
	if strings.Contains(fmt.Sprintf("%v %#v", s, s), "access-old") {
		t.Fatal("printed a token")
	}
}

func TestCookieChunksAndLimit(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	big := login(w)
	big.Claims = jose.ZitadelClaims{"x": strings.Repeat("a", 9000)}
	cookies, err := c.Save(t.Context(), big)
	if err != nil || cookies[0].Name != "__Host-zitadel-session.1" {
		t.Fatal(err)
	}
	s, found, _ := c.Load(request(cookies))
	if !found || len(s.Claims.String("x")) != 9000 {
		t.Fatal("chunks not joined")
	}
	cleared, _ := c.End(t.Context(), s)
	// The cookie and every part, also parts of an earlier login.
	if len(cleared) != 10 {
		t.Fatal(len(cleared))
	}
	big.Claims["x"] = strings.Repeat("a", 40_000)
	if _, err := c.Save(t.Context(), big); !errors.Is(err, failure.CodeSessionTooLarge) {
		t.Fatal(err)
	}
}

func TestCookieEnds(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c := cookieSource(t, w)
	cookies, _ := c.Save(t.Context(), login(w))
	for name, after := range map[string]time.Duration{"idle": time.Hour, "max": 5 * time.Hour} {
		later := &world{now: w.now.Add(after)}
		if _, found, _ := cookieSource(t, later).Load(request(cookies)); found {
			t.Error(name)
		}
	}
	cookies[0].Value = "AQAB" + cookies[0].Value[4:]
	if _, found, err := c.Load(request(cookies)); found || err != nil {
		t.Error("tampered", err)
	}
}

func TestStoredSession(t *testing.T) {
	t.Parallel()
	w := newWorld()
	store := session.NewMemoryStore()
	c, err := session.NewStored(store, sealer(t), lifetime, w.clock)
	if err != nil {
		t.Fatal(err)
	}
	cookies, err := c.Save(t.Context(), login(w))
	if err != nil {
		t.Fatal(err)
	}
	record, _, _ := store.Read(t.Context(), "s1")
	if strings.Contains(record.Data, "access-old") {
		t.Fatal("store sees the token")
	}
	s, found, err := c.Load(request(cookies))
	if err != nil || !found {
		t.Fatal(err)
	}
	if err := store.DeleteByServerSession(t.Context(), "z1"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := c.Load(request(cookies)); found {
		t.Fatal("still there")
	}
	if _, err := c.Save(t.Context(), s); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal("resurrected", err)
	}
}

// zitadel stands for the session server. The answer is that of GET
// sessions/me.
type zitadel struct {
	status int
	body   any
	calls  []string
}

const liveAnswer = `{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z",` +
	`"user":{"identifier":"ada@example.com","identifier_property":"email","display":"Ada"}}`

func hostedWorld(t *testing.T, z *zitadel, opts ...session.ZitadelHostedOption) *session.ZitadelHostedSession {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		z.calls = append(z.calls, r.Method+" "+r.URL.RequestURI())
		switch {
		case strings.HasSuffix(r.URL.Path, "/csrf"):
			fmt.Fprint(rw, `{"csrf_token":"c"}`)
		case r.Method == http.MethodDelete:
			if r.Header.Get("X-Zitadel-CSRF") != "c" {
				rw.WriteHeader(http.StatusForbidden)
				return
			}
			rw.WriteHeader(http.StatusNoContent)
		default:
			if z.status != 0 {
				rw.WriteHeader(z.status)
			}
			switch body := z.body.(type) {
			case nil:
				fmt.Fprint(rw, liveAnswer)
			case string:
				fmt.Fprint(rw, body)
			default:
				_ = json.NewEncoder(rw).Encode(body)
			}
		}
	}))
	t.Cleanup(server.Close)
	secret, _ := credential.NewSecret("x")
	h, err := session.NewHosted("abc", secret, server.Client(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	address, _ := url.Parse(server.URL)
	return h.ForServer(address, false).With(opts...)
}

const (
	ownCookie    = "__Host-zitadel_session_abc"
	sharedCookie = "__Host-zitadel_session"
)

func fresh(h *session.ZitadelHostedSession, name, token string) (session.ZitadelUserSession, bool, []*http.Cookie, error) {
	return session.NewSessions(h, nil, time.Now, nil).Fresh(request([]*http.Cookie{{Name: name, Value: token}}))
}

func TestAHostedSessionNamesItsUser(t *testing.T) {
	t.Parallel()
	s, found, cookies, err := fresh(hostedWorld(t, &zitadel{}), ownCookie, "tok")
	if err != nil || !found || len(cookies) != 0 || s.UserID != "ada" || s.Identifier != "ada@example.com" ||
		s.IdentifierProperty != "email" || s.Display != "Ada" {
		t.Fatal(found, err, cookies, s.Identifier)
	}
}

func TestProbeVectors(t *testing.T) {
	t.Parallel()
	type probeCase struct {
		Name, Verdict string
		Status        int
		Body          any
	}
	vectors.Each(t, "hosted.json", "probe", func(t *testing.T, c probeCase) {
		s, found, cookies, err := fresh(hostedWorld(t, &zitadel{status: c.Status, body: c.Body}), ownCookie, "tok")
		var got string
		switch {
		case err != nil && errors.Is(err, failure.CodeServerUnavailable) && len(cookies) == 0:
			got = "undecided"
		case err == nil && found && s.UserID == "ada":
			got = "live"
		case err == nil && !found && len(cookies) == 1 && cookies[0].Name == ownCookie && cookies[0].MaxAge < 0:
			got = "refused"
		case err == nil && !found && len(cookies) == 0:
			got = "anonymous"
		default:
			t.Fatal("no known verdict", c.Name, found, err, cookies)
		}
		if got != c.Verdict {
			t.Error(c.Name, got, err, cookies)
		}
	})
}

func TestAServerThatIsNotReachedDecidesNothing(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("x")
	h, _ := session.NewHosted("abc", secret, http.DefaultClient, time.Now)
	address, _ := url.Parse("http://127.0.0.1:1")
	_, found, cookies, err := fresh(h.ForServer(address, false), ownCookie, "tok")
	if found || len(cookies) != 0 || !errors.Is(err, failure.CodeServerUnavailable) {
		t.Fatal(found, cookies, err)
	}
}

func TestASessionOfAnotherProjectIsAskedOnce(t *testing.T) {
	t.Parallel()
	z := &zitadel{status: http.StatusForbidden, body: map[string]string{"code": "sess.project_mismatch"}}
	h := hostedWorld(t, z)
	for range 3 {
		if _, found, cookies, err := fresh(h, sharedCookie, "console"); found || err != nil || len(cookies) != 0 {
			t.Fatal(found, err, cookies)
		}
	}
	if len(z.calls) != 1 {
		t.Fatal(z.calls)
	}
}

func TestASharedSessionIsCopiedToTheCookieOfTheApplication(t *testing.T) {
	t.Parallel()
	_, found, cookies, err := fresh(hostedWorld(t, &zitadel{}), sharedCookie, "tok")
	if err != nil || !found || len(cookies) != 1 {
		t.Fatal(found, err, cookies)
	}
	c := cookies[0]
	if c.Name != ownCookie || c.Value != "tok" || c.MaxAge <= 0 || !c.HttpOnly || !c.Secure || c.Path != "/" ||
		c.SameSite != http.SameSiteLaxMode || c.Domain != "" {
		t.Fatal(c)
	}
}

func TestOnlyARefusedSharedCookieIsCleared(t *testing.T) {
	t.Parallel()
	_, _, cookies, err := fresh(hostedWorld(t, &zitadel{status: http.StatusUnauthorized}), sharedCookie, "dead")
	if err != nil || len(cookies) != 1 || cookies[0].Name != sharedCookie || cookies[0].MaxAge >= 0 {
		t.Fatal(cookies, err)
	}
}

func TestCookieNameVectors(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("x")
	type nameCase struct {
		Project, Name, Shared string
		Secure                bool
	}
	vectors.Each(t, "hosted.json", "cookieNames", func(t *testing.T, c nameCase) {
		h, err := session.NewHosted(identifier.ZitadelProjectID(c.Project), secret, http.DefaultClient, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		own, shared := h.ForServer(&url.URL{}, !c.Secure).Cookies(nil)
		if own != c.Name || shared != c.Shared {
			t.Error(own, shared)
		}
	})
}

func TestTheCookieNameFollowsTheRequest(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		host, proto string
		trust       bool
		want        string
	}{
		"loopback http":         {"localhost:3000", "", false, "zitadel_session_abc"},
		"public host":           {"app.example.com", "", false, ownCookie},
		"forwarded not trusted": {"localhost:3000", "https", false, "zitadel_session_abc"},
		"forwarded trusted":     {"localhost:3000", "https", true, ownCookie},
	} {
		opts := []session.ZitadelHostedOption{session.PerRequestOrigin()}
		if c.trust {
			opts = append(opts, session.TrustForwardedHeaders())
		}
		r := httptest.NewRequest(http.MethodGet, "http://"+c.host+"/", nil)
		if c.proto != "" {
			r.Header.Set("X-Forwarded-Proto", c.proto)
		}
		if own, _ := hostedWorld(t, &zitadel{}, opts...).Cookies(r); own != c.want {
			t.Error(name, own)
		}
	}
}

func TestSignOutEndsTheSessionWithItsCSRFToken(t *testing.T) {
	t.Parallel()
	z := &zitadel{}
	cookies := hostedWorld(t, z).SignOut(request([]*http.Cookie{{Name: ownCookie, Value: "tok"}}))
	if len(cookies) != 1 || cookies[0].Name != ownCookie || cookies[0].MaxAge >= 0 ||
		!slices.Contains(z.calls, "DELETE /api/v1/projects/abc/sessions/me") {
		t.Fatal(cookies, z.calls)
	}
}

func TestSignOutRetiresTheSharedSessionOfTheProject(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer *zitadel
		want   int
	}{
		"this project":    {&zitadel{}, 2},
		"dead":            {&zitadel{status: http.StatusUnauthorized}, 2},
		"another project": {&zitadel{status: http.StatusForbidden, body: map[string]string{"code": "sess.project_mismatch"}}, 1},
		"no verdict":      {&zitadel{status: http.StatusInternalServerError}, 1},
		// A JWT is not the server's to judge, so it stays.
		"a JWT": {&zitadel{status: http.StatusUnauthorized}, 1},
	} {
		shared := "other"
		if name == "a JWT" {
			shared = "eyJhbGciOiJSUzI1NiJ9.e30.sig"
		}
		cookies := hostedWorld(t, c.answer).SignOut(request([]*http.Cookie{
			{Name: ownCookie, Value: "tok"}, {Name: sharedCookie, Value: shared},
		}))
		if len(cookies) != c.want {
			t.Error(name, cookies)
		}
	}
}

func TestAHostedSessionNeedsItsSettings(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("x")
	if _, err := session.NewHosted("", secret, http.DefaultClient, time.Now); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

// The sealed session of the shared vectors opens with the shared secret.
func TestCookieVectors(t *testing.T) {
	t.Parallel()
	var v struct{ Secret string }
	vectors.Load(t, "cookie.json", &v)
	secret, _ := credential.NewSecret(v.Secret)
	opener, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	type payload struct {
		Sealed string
		Now    int64
	}
	vectors.One(t, "cookie.json", "payloads", "session", func(t *testing.T, p payload) {
		c, err := session.NewCookie(opener, lifetime, func() time.Time { return time.Unix(p.Now, 0) })
		if err != nil {
			t.Fatal(err)
		}
		s, found, err := c.Load(request([]*http.Cookie{{Name: session.CookieName, Value: p.Sealed}}))
		if err != nil || !found || s.UserID != "ada" || s.Team != "acme" || s.Tokens.AccessToken.Reveal() != "access-1" ||
			s.ResourceTokens["https://api.example.com"].RefreshToken.Reveal() != "refresh-1" {
			t.Fatal(found, err, s.UserID, s.Team)
		}
	})
}

// The clear form in the shared vectors is what the sealed value holds, and a
// large session is split as the vectors say.
func TestCookieVectorPayloadsAndChunks(t *testing.T) {
	t.Parallel()
	var v struct {
		Secret    string
		ChunkSize int
		MaxChunks int
	}
	vectors.Load(t, "cookie.json", &v)
	secret, _ := credential.NewSecret(v.Secret)
	opener, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	type payload struct {
		Purpose, Sealed string
		JSON            any
	}
	vectors.Each(t, "cookie.json", "payloads", func(t *testing.T, p payload) {
		plain, err := opener.Open(p.Purpose, p.Sealed)
		var got any
		if err != nil || json.Unmarshal(plain, &got) != nil || !reflect.DeepEqual(got, p.JSON) {
			t.Error(p.Purpose, err, string(plain))
		}
	})
	w := newWorld()
	big := login(w)
	big.Claims = jose.ZitadelClaims{"large": strings.Repeat("x", 2*v.ChunkSize)}
	cookies, err := cookieSource(t, w).Save(t.Context(), big)
	if err != nil || len(cookies) < 3 || len(cookies[0].Value) != v.ChunkSize || cookies[0].Name != session.CookieName+".1" {
		t.Fatal(len(cookies), err)
	}
	big.Claims["large"] = strings.Repeat("x", v.ChunkSize*v.MaxChunks)
	if _, err := cookieSource(t, w).Save(t.Context(), big); !errors.Is(err, failure.CodeSessionTooLarge) {
		t.Fatal(err)
	}
}

// A session lists each resource of its login, with or without a token.
func TestResourceVectorSession(t *testing.T) {
	t.Parallel()
	var v struct{ Secret string }
	vectors.Load(t, "resources.json", &v)
	secret, _ := credential.NewSecret(v.Secret)
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	type payload struct {
		Name, Sealed string
		Now          int64
		JSON         any
	}
	vectors.One(t, "resources.json", "payloads", "session", func(t *testing.T, p payload) {
		c, err := session.NewCookie(sealer, lifetime, func() time.Time { return time.Unix(p.Now, 0) })
		if err != nil {
			t.Fatal(err)
		}
		s, found, err := c.Load(request([]*http.Cookie{{Name: session.CookieName, Value: p.Sealed}}))
		if err != nil || !found || len(s.ResourceTokens) != 3 || s.ResourceProjects["https://payroll.example.com"] != "287456" ||
			!s.ResourceTokens["https://calendar.example.com"].AccessToken.IsZero() {
			t.Fatal(found, err, s.ResourceProjects)
		}
		saved, err := c.Save(t.Context(), s)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := sealer.Open(p.Name, saved[0].Value)
		var got any
		if err != nil || json.Unmarshal(plain, &got) != nil || !reflect.DeepEqual(got.(map[string]any)["resources"], p.JSON.(map[string]any)["resources"]) {
			t.Fatal(err, string(plain))
		}
	})
}
