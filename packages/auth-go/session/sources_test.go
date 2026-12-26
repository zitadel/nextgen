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
	if len(cleared) != len(cookies) {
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

func TestHostedSession(t *testing.T) {
	t.Parallel()
	w := newWorld()
	var deleted bool
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("__Host-zitadel_session")
		if err != nil || c.Value != "tok" {
			rw.WriteHeader(401)
			return
		}
		switch {
		case r.Method == http.MethodDelete:
			deleted = r.Header.Get("X-Zitadel-CSRF") == "c"
		case strings.HasSuffix(r.URL.Path, "/csrf"):
			fmt.Fprint(rw, `{"csrf_token":"c"}`)
		case r.URL.Path == "/api/v1/projects/p/sessions/me":
			fmt.Fprint(rw, `{"session_id":"s","project_id":"p","user_id":"ada"}`)
		}
	}))
	defer server.Close()
	secret, _ := credential.NewSecret("x")
	h, err := session.NewHosted("p", secret, server.Client(), w.clock)
	if err != nil {
		t.Fatal(err)
	}
	address, _ := url.Parse(server.URL)
	h = h.ForServer(address, false)
	r := request([]*http.Cookie{{Name: "__Host-zitadel_session_p", Value: "tok"}})
	s, found, err := h.Load(r)
	if err != nil || !found || s.UserID != "ada" {
		t.Fatal(found, err)
	}
	if _, err := h.End(t.Context(), s); err != nil || !deleted {
		t.Fatal(deleted, err)
	}
	if _, found, _ := h.Load(request([]*http.Cookie{{Name: "__Host-zitadel_session_p", Value: "bad"}})); found {
		t.Fatal("accepted")
	}
	if _, err := session.NewHosted("", secret, server.Client(), w.clock); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

// The sealed session of the shared vectors opens with the shared secret.
func TestCookieVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		Secret   string
		Payloads []struct {
			Name, Sealed string
			Now          int64
		}
	}
	vectors.Load(t, "cookie.json", &v)
	secret, _ := credential.NewSecret(v.Secret)
	opener, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range v.Payloads {
		if p.Name != "session" {
			continue
		}
		c, err := session.NewCookie(opener, lifetime, func() time.Time { return time.Unix(p.Now, 0) })
		if err != nil {
			t.Fatal(err)
		}
		s, found, err := c.Load(request([]*http.Cookie{{Name: session.CookieName, Value: p.Sealed}}))
		if err != nil || !found || s.UserID != "ada" || s.Team != "acme" || s.Tokens.AccessToken.Reveal() != "access-1" ||
			s.ResourceTokens["https://api.example.com"].RefreshToken.Reveal() != "refresh-1" {
			t.Fatal(found, err, s.UserID, s.Team)
		}
		return
	}
	t.Fatal("no session payload")
}

// The clear form in the shared vectors is what the sealed value holds, and a
// large session is split as the vectors say.
func TestCookieVectorPayloadsAndChunks(t *testing.T) {
	t.Parallel()
	var v struct {
		Secret    string
		ChunkSize int
		MaxChunks int
		Payloads  []struct {
			Purpose, Sealed string
			JSON            any
		}
	}
	vectors.Load(t, "cookie.json", &v)
	secret, _ := credential.NewSecret(v.Secret)
	opener, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range v.Payloads {
		plain, err := opener.Open(p.Purpose, p.Sealed)
		var got any
		if err != nil || json.Unmarshal(plain, &got) != nil || !reflect.DeepEqual(got, p.JSON) {
			t.Error(p.Purpose, err, string(plain))
		}
	}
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
	var v struct {
		Secret   string
		Payloads []struct {
			Name, Sealed string
			Now          int64
			JSON         any
		}
	}
	vectors.Load(t, "resources.json", &v)
	secret, _ := credential.NewSecret(v.Secret)
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	p := v.Payloads[0]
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
}
