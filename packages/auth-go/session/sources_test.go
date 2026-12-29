package session_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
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

func TestMemoryStoreDropsOldestRecordOfFullUser(t *testing.T) {
	t.Parallel()
	store := session.NewMemoryStore()
	for i := range 101 {
		record := session.ZitadelUserSessionRecord{
			ID:        identifier.ZitadelSessionID("s" + strconv.Itoa(i)),
			UserID:    "ada",
			ExpiresAt: time.Now().Add(time.Hour),
		}
		if err := store.Create(t.Context(), record); err != nil {
			t.Fatal(err)
		}
	}
	if _, found, _ := store.Read(t.Context(), "s0"); found {
		t.Fatal("oldest record kept")
	}
	for i := 1; i < 101; i++ {
		if _, found, _ := store.Read(t.Context(), identifier.ZitadelSessionID("s"+strconv.Itoa(i))); !found {
			t.Fatal("newer record removed", i)
		}
	}
}

func TestMemoryStoreDropsOldestRecordAtTotalLimit(t *testing.T) {
	t.Parallel()
	store := session.NewMemoryStore()
	expires := time.Now().Add(time.Hour)
	for i := range 100000 {
		record := session.ZitadelUserSessionRecord{
			ID:        identifier.ZitadelSessionID("s" + strconv.Itoa(i)),
			UserID:    identifier.ZitadelUserID("user" + strconv.Itoa(i)),
			ExpiresAt: expires,
		}
		if err := store.Create(t.Context(), record); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := store.Create(t.Context(), session.ZitadelUserSessionRecord{ID: "extra", UserID: "extra", ExpiresAt: expires}); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Read(t.Context(), "s0"); found {
		t.Fatal("oldest record kept")
	}
	if _, found, _ := store.Read(t.Context(), "s99999"); !found {
		t.Fatal("newest record removed")
	}
	if _, found, _ := store.Read(t.Context(), "extra"); !found {
		t.Fatal("new record refused")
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
	for _, c := range []probeCase{
		{
			Name:   "live",
			Status: 200,
			Body: map[string]any{
				"session_id": "s",
				"project_id": "abc",
				"user_id":    "ada",
				"user": map[string]any{
					"identifier":          "ada@example.com",
					"identifier_property": "email",
					"display":             "Ada",
				},
			},
			Verdict: "live",
		},
		{
			Name:   "unauthorized",
			Status: 401,
			Body: map[string]any{
				"code": "auth.unauthorized",
			},
			Verdict: "refused",
		},
		{
			Name:   "session not found",
			Status: 404,
			Body: map[string]any{
				"code": "sess.not_found",
			},
			Verdict: "refused",
		},
		{
			Name:   "route not found",
			Status: 404,
			Body: map[string]any{
				"code": "req.not_found",
			},
			Verdict: "undecided",
		},
		{
			Name:    "bare not found",
			Status:  404,
			Body:    map[string]any{},
			Verdict: "undecided",
		},
		{
			Name:   "another project",
			Status: 403,
			Body: map[string]any{
				"code": "sess.project_mismatch",
			},
			Verdict: "anonymous",
		},
		{
			Name:   "forbidden",
			Status: 403,
			Body: map[string]any{
				"code": "auth.forbidden",
			},
			Verdict: "undecided",
		},
		{
			Name:   "answer of another project",
			Status: 200,
			Body: map[string]any{
				"session_id": "s",
				"project_id": "abcd",
				"user_id":    "ada",
			},
			Verdict: "anonymous",
		},
		{
			Name:   "no user",
			Status: 200,
			Body: map[string]any{
				"session_id": "s",
				"project_id": "abc",
			},
			Verdict: "anonymous",
		},
		{
			Name:    "not JSON",
			Status:  200,
			Body:    "<html>",
			Verdict: "undecided",
		},
		{
			Name:    "server error",
			Status:  500,
			Body:    map[string]any{},
			Verdict: "undecided",
		},
		{
			Name:    "rate limit",
			Status:  429,
			Body:    map[string]any{},
			Verdict: "undecided",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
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
	for _, c := range []nameCase{
		{
			Project: "abc",
			Secure:  true,
			Name:    "__Host-zitadel_session_abc",
			Shared:  "__Host-zitadel_session",
		},
		{
			Project: "abc",
			Secure:  false,
			Name:    "zitadel_session_abc",
			Shared:  "zitadel_session",
		},
		{
			Project: "a b;c",
			Secure:  true,
			Name:    "__Host-zitadel_session_a%20b%3Bc",
			Shared:  "__Host-zitadel_session",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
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
	v := struct{ Secret string }{
		Secret: "0123456789abcdef0123456789abcdef",
	}
	secret, _ := credential.NewSecret(v.Secret)
	opener, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	type payload struct {
		Sealed string
		Now    int64
	}
	for _, p := range []payload{
		{
			Now:    1700000000,
			Sealed: "AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV",
		},
	} {
		t.Run("session", func(t *testing.T) {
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
}

// The clear form in the shared vectors is what the sealed value holds, and a
// large session is split as the vectors say.
func TestCookieVectorPayloadsAndChunks(t *testing.T) {
	t.Parallel()
	v := struct {
		Secret    string
		ChunkSize int
		MaxChunks int
	}{
		Secret:    "0123456789abcdef0123456789abcdef",
		ChunkSize: 4000,
		MaxChunks: 9,
	}
	secret, _ := credential.NewSecret(v.Secret)
	opener, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	type payload struct {
		Purpose, Sealed string
		JSON            any
	}
	for i, p := range []payload{
		{
			Purpose: "session",
			Sealed:  "AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV",
			JSON: map[string]any{
				"id":                "s1",
				"user_id":           "ada",
				"server_session_id": "z1",
				"team":              "acme",
				"auth_time":         1700000000,
				"acr":               "mfa",
				"amr": []any{
					"pwd",
					"mfa",
				},
				"claims": map[string]any{
					"sub": "ada",
				},
				"tokens": map[string]any{
					"access_token":  "access-1",
					"expires_at":    1700003600,
					"refresh_token": "refresh-1",
					"id_token":      "id-1",
				},
				"resources": map[string]any{
					"https://api.example.com": map[string]any{
						"access_token":  "access-1",
						"expires_at":    1700003600,
						"refresh_token": "refresh-1",
						"id_token":      "id-1",
					},
				},
				"created_at": 1700000000,
				"last_used":  1700000000,
			},
		},
		{
			Purpose: "attempt",
			Sealed:  "ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX",
			JSON: []any{
				map[string]any{
					"state":     "state-1",
					"nonce":     "nonce-1",
					"verifier":  "verifier-1",
					"return_to": "/home",
					"scopes": []any{
						"openid",
						"offline_access",
					},
					"created_at": 1700000000,
					"team":       "acme",
					"assurance": map[string]any{
						"mfa":           true,
						"maxAgeSeconds": 300,
						"acrValues": []any{
							"mfa",
						},
					},
				},
			},
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			plain, err := opener.Open(p.Purpose, p.Sealed)
			var got any
			if err != nil || json.Unmarshal(plain, &got) != nil || !reflect.DeepEqual(got, jsonValue(t, p.JSON)) {
				t.Error(p.Purpose, err, string(plain))
			}
		})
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
	v := struct{ Secret string }{
		Secret: "0123456789abcdef0123456789abcdef",
	}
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
	for _, p := range []payload{
		{
			JSON: map[string]any{
				"id":      "s1",
				"user_id": "ada",
				"tokens": map[string]any{
					"access_token":  "access-1",
					"expires_at":    1700003600,
					"refresh_token": "refresh-1",
				},
				"resources": map[string]any{
					"https://api.example.com": map[string]any{
						"access_token": "access-2",
						"expires_at":   1700003600,
					},
					"https://calendar.example.com": map[string]any{},
					"https://payroll.example.com": map[string]any{
						"project": "287456",
					},
				},
				"created_at": 1700000000,
				"last_used":  1700000000,
			},
			Name:   "session",
			Now:    1700000000,
			Sealed: "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ",
		},
	} {
		t.Run("session", func(t *testing.T) {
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
			if err != nil || json.Unmarshal(plain, &got) != nil || !reflect.DeepEqual(got.(map[string]any)["resources"], jsonValue(t, p.JSON.(map[string]any)["resources"])) {
				t.Fatal(err, string(plain))
			}
		})
	}
}

func jsonValue(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCookieHasNoPrefixOverHTTP(t *testing.T) {
	t.Parallel()
	w := newWorld()
	c, err := session.NewCookie(sealer(t), lifetime, w.clock, session.Insecure())
	if err != nil {
		t.Fatal(err)
	}
	cookies, err := c.Save(t.Context(), login(w))
	if err != nil {
		t.Fatal(err)
	}
	if cookies[0].Name != "zitadel-session" || cookies[0].Secure {
		t.Fatal(cookies[0])
	}
}

func TestStoredSessionEndDeletesTheRecord(t *testing.T) {
	t.Parallel()
	w := newWorld()
	store := session.NewMemoryStore()
	c, err := session.NewStored(store, sealer(t), lifetime, w.clock)
	if err != nil {
		t.Fatal(err)
	}
	s := login(w)
	if _, err := c.Save(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	if _, err := c.End(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Read(t.Context(), s.ID); found {
		t.Fatal("the record of an ended session is still there")
	}
}

func TestStoredSessionOffersItsIndex(t *testing.T) {
	t.Parallel()
	c, err := session.NewStored(session.NewMemoryStore(), sealer(t), lifetime, newWorld().clock)
	if err != nil {
		t.Fatal(err)
	}
	if c.Index() == nil {
		t.Fatal("no index")
	}
}
