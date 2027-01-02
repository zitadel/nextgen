package proxy_test

import (
	"bufio"
	"encoding/json"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/proxy"
	"go.zitadel.com/auth/session"
)

const (
	exchange = "/__nextgen/api/v1/projects/abc/sessions/exchange"
	probe    = "/__nextgen/api/v1/projects/abc/sessions/me"
	own      = "__Host-zitadel_session_abc"
	shared   = "__Host-zitadel_session"
	answer   = `{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z"}`
)

// world is a ZITADEL behind a proxy. reply writes the answer of ZITADEL.
type world struct {
	proxy http.Handler
	mu    sync.Mutex
	got   []*http.Request
	reply func(w http.ResponseWriter, r *http.Request)
}

// record keeps a request that ZITADEL received. The server goroutine calls it, so
// the tests read the requests through seen.
func (w *world) record(r *http.Request) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.got = append(w.got, r)
}

// seen returns the requests that ZITADEL received so far.
func (w *world) seen() []*http.Request {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.got)
}

// reset forgets the requests that ZITADEL received so far.
func (w *world) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.got = nil
}

type setup struct {
	app     string
	project string
	options []session.ZitadelHostedOption
	proxy   []proxy.ZitadelProxyOption
}

func newWorld(t *testing.T, s setup) *world {
	t.Helper()
	w := &world{}
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.record(r.Clone(r.Context()))
		if w.reply != nil {
			w.reply(rw, r)
		}
	}))
	t.Cleanup(server.Close)
	secret, _ := credential.NewSecret("project-secret")
	project := s.project
	if project == "" {
		project = "abc"
	}
	hosted, err := session.NewHosted(identifier.ZitadelProjectID(project), secret, server.Client(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	address, _ := url.Parse(server.URL)
	var app *url.URL
	if s.app != "" {
		app, _ = url.Parse(s.app)
	}
	hosted = hosted.ForServer(address, false).With(s.options...)
	p, err := proxy.NewHostedProxy(hosted, address, app, server.Client().Transport, s.proxy...)
	if err != nil {
		t.Fatal(err)
	}
	w.proxy = p
	return w
}

func pinned(t *testing.T) *world { return newWorld(t, setup{app: "https://app.example.com"}) }

// call sends a request. The headers are pairs, and Cookie can be one of them.
func (w *world) call(method, target string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://app.internal"+target, strings.NewReader("{}"))
	for i := 0; i < len(header); i += 2 {
		r.Header.Add(header[i], header[i+1])
	}
	rw := httptest.NewRecorder()
	w.reset()
	w.proxy.ServeHTTP(rw, r)
	return rw
}

func TestPassesAPathOn(t *testing.T) {
	t.Parallel()
	for _, target := range []string{
		"/__nextgen/api/v1/projects/abc/sessions/me",
		"/__nextgen/idp/google/callback",
		"/__nextgen/oauth/abc",
		"/__nextgen/oauth/abc/token",
		"/__nextgen/oauth/abc/.well-known/openid-configuration",
		"/__nextgen/.well-known/oauth-authorization-server/oauth/abc",
		"/__nextgen/.well-known/openid-configuration/oauth/abc",
		"/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
	} {
		t.Run(target, func(t *testing.T) {
			w := pinned(t)
			if res := w.call(http.MethodGet, target); res.Code != http.StatusOK || len(w.seen()) != 1 {
				t.Error(target, res.Code)
			}
		})
	}
}

func TestAnswersAPathWith404AndCallsNothing(t *testing.T) {
	t.Parallel()
	for _, target := range []string{
		"/__nextgen/oauth",
		"/__nextgen/oauth/abcd",
		"/__nextgen/oauth/abcd/token",
		"/__nextgen/oauth/ab",
		"/__nextgen/.well-known/oauth-authorization-server/oauth/abcd",
		"/__nextgen/.well-known/openid-configuration/oauth/abcd",
		"/__nextgen/.well-known/oauth-authorization-server/oauth",
		"/.well-known/oauth-authorization-server/__nextgen/oauth/abcd",
		"/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x",
		"/.well-known/oauth-authorization-server/__nextgen/oauth",
		"/__nextgen/%6Fauth/abc/token",
		"/__nextgen/oauth/abc/../abcd/token",
		"/__nextgen/oauth/abc%2F..%2Fabcd",
		"/__nextgen/admin",
	} {
		t.Run(target, func(t *testing.T) {
			w := pinned(t)
			if res := w.call(http.MethodGet, target); res.Code != http.StatusNotFound || len(w.seen()) != 0 {
				t.Error(target, res.Code)
			}
		})
	}
}

func TestABackslashIsRefused(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	if res := w.call(http.MethodGet, "/__nextgen/api/v1/a%5c..%5cb"); res.Code != http.StatusNotFound || len(w.seen()) != 0 {
		t.Error("backslash", res.Code)
	}
}

func TestAnswersAPathWith404(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"/other", "/__nextgen", "/__nextgen/api%2fv1/x"} {
		t.Run(target, func(t *testing.T) {
			w := pinned(t)
			if res := w.call(http.MethodGet, target); res.Code != http.StatusNotFound || len(w.seen()) != 0 {
				t.Error(target, res.Code)
			}
		})
	}
}

func TestAnswersAsZITADELDoes(t *testing.T) {
	t.Parallel()
	res := pinned(t).call(http.MethodGet, "/__nextgen/oauth/abcd/token")
	var body map[string]string
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"error": "invalid_request", "error_description": "no authorization server at this issuer"}
	if res.Header().Get("Cache-Control") != "no-store" || !maps.Equal(body, want) {
		t.Fatal(res.Header(), res.Body)
	}
}

func TestAsksForTheMetadataOfTheProject(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.call(http.MethodGet, "/.well-known/oauth-authorization-server/__nextgen/oauth/abc")
	if w.seen()[0].URL.Path != "/.well-known/oauth-authorization-server/oauth/abc" {
		t.Fatal(w.seen()[0].URL)
	}
}

func TestReplacesWhatTheCallerSays(t *testing.T) {
	t.Parallel()
	w := newWorld(t, setup{app: "https://app.example.com", proxy: []proxy.ZitadelProxyOption{proxy.WithLoginPath("/sign-in?lang=de")}})
	w.call(http.MethodGet, probe, "X-Zitadel-Login-Path", "/evil", "X-Zitadel-User", "admin", "X-Forwarded-Host", "evil.example", "X-Zitadel-CSRF", "c")
	h := w.seen()[0].Header
	if h.Get("X-Zitadel-Login-Path") != "/sign-in" || h.Get("X-Zitadel-User") != "" || h.Get("X-Zitadel-CSRF") != "c" ||
		h.Get("X-Forwarded-Prefix") != "/__nextgen" || h.Get("X-Forwarded-Host") != "app.example.com" || h.Get("X-Forwarded-Proto") != "https" {
		t.Fatal(h)
	}
}

func TestTellsZITADELLogin(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.call(http.MethodGet, probe)
	if got := w.seen()[0].Header.Get("X-Zitadel-Login-Path"); got != "/login" {
		t.Fatal(got)
	}
}

func TestReadsHeadersThatAreNotTrustedOrTrusted(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		trust       bool
		host, proto string
	}{
		"not trusted": {false, "app.internal", "http"},
		"trusted":     {true, "app.example.com", "https"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			options := []session.ZitadelHostedOption{session.PerRequestOrigin()}
			if c.trust {
				options = append(options, session.TrustForwardedHeaders())
			}
			w := newWorld(t, setup{options: options})
			w.call(http.MethodGet, probe, "X-Forwarded-Host", "app.example.com", "X-Forwarded-Proto", "https")
			if h := w.seen()[0].Header; h.Get("X-Forwarded-Host") != c.host || h.Get("X-Forwarded-Proto") != c.proto {
				t.Error(name, h)
			}
		})
	}
}

func TestSendsTheChain(t *testing.T) {
	t.Parallel()
	type forwardedCase struct {
		Name, Peer, Sent, Forwarded string
		Trust                       bool
	}
	for _, c := range []forwardedCase{
		{
			Name:      "not trusted",
			Trust:     false,
			Peer:      "192.0.2.1",
			Sent:      "203.0.113.9",
			Forwarded: "192.0.2.1",
		},
		{
			Name:      "trusted",
			Trust:     true,
			Peer:      "192.0.2.1",
			Sent:      "203.0.113.9",
			Forwarded: "203.0.113.9, 192.0.2.1",
		},
		{
			Name:      "trusted without a chain",
			Trust:     true,
			Peer:      "192.0.2.1",
			Sent:      "",
			Forwarded: "192.0.2.1",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			s := setup{app: "https://app.example.com"}
			if c.Trust {
				s.options = []session.ZitadelHostedOption{session.TrustForwardedHeaders()}
			}
			w := newWorld(t, s)
			r := httptest.NewRequest(http.MethodGet, probe, nil)
			r.RemoteAddr = c.Peer + ":1234"
			if c.Sent != "" {
				r.Header.Set("X-Forwarded-For", c.Sent)
			}
			w.proxy.ServeHTTP(httptest.NewRecorder(), r)
			if got := w.seen()[0].Header.Get("X-Forwarded-For"); got != c.Forwarded {
				t.Error(c.Name, got)
			}
		})
	}
}

func TestAddsItFor(t *testing.T) {
	t.Parallel()
	for name, header := range map[string][]string{
		"same origin fetch": {"Sec-Fetch-Site", "same-origin"},
		"same origin":       {"Origin", "https://app.example.com"},
		"no browser":        nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := pinned(t)
			w.call(http.MethodPost, exchange, header...)
			if len(w.seen()) != 1 || w.seen()[0].Header.Get("Authorization") != "Bearer project-secret" {
				t.Error(name, w.seen())
			}
		})
	}
}

func TestAddsItForAProjectIDThatAPathEscapes(t *testing.T) {
	t.Parallel()
	w := newWorld(t, setup{app: "https://app.example.com", project: "a b"})
	w.call(http.MethodPost, "/__nextgen/api/v1/projects/a%20b/sessions/exchange")
	if len(w.seen()) != 1 || w.seen()[0].Header.Get("Authorization") != "Bearer project-secret" {
		t.Fatal(w.seen())
	}
}

func TestGivesNoneFor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		method, path string
		header       []string
	}{
		"cross site":      {http.MethodPost, exchange, []string{"Sec-Fetch-Site", "cross-site"}},
		"another origin":  {http.MethodPost, exchange, []string{"Origin", "https://evil.example"}},
		"not a post":      {http.MethodGet, exchange, nil},
		"another path":    {http.MethodPost, probe, nil},
		"another project": {http.MethodPost, "/__nextgen/api/v1/projects/abcd/sessions/exchange", []string{"Sec-Fetch-Site", "same-origin"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := pinned(t)
			w.call(c.method, c.path, c.header...)
			if len(w.seen()) != 1 {
				t.Fatal(name, len(w.seen()))
			}
			if got := w.seen()[0].Header.Get("Authorization"); got != "" {
				t.Error(name, got)
			}
		})
	}
}

func TestKeepsItOn(t *testing.T) {
	t.Parallel()
	for _, path := range []string{exchange, "/__nextgen/oauth/abc/token"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			w := pinned(t)
			w.call(http.MethodPost, path, "Authorization", "Bearer mine", "Proxy-Authorization", "Basic eA==")
			if h := w.seen()[0].Header; h.Get("Authorization") != "Bearer mine" || h.Get("Proxy-Authorization") != "" {
				t.Error(path, h)
			}
		})
	}
}

func TestPassesNoCookieOrHeaderThatMustNotReachZITADEL(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.call(http.MethodPost, exchange, "Connection", "X-Foo", "X-Foo", "hop",
		"Cookie", own+"=tok; "+shared+"=planted; __Host-zitadel-session=lib; zitadel_session_x=1; app=1; __Host-_zsso=s")
	if h := w.seen()[0].Header; h.Get("X-Foo") != "" {
		t.Fatal(h)
	}
	if got := w.seen()[0].Header.Get("Cookie"); got != "__Host-_zsso=s; "+shared+"=tok" {
		t.Fatal(got)
	}
}

func TestHandlesTheSharedCookie(t *testing.T) {
	t.Parallel()
	for target, want := range map[string]string{probe: shared + "=console", "/__nextgen/api/v1/projects/abc/users/me": ""} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			w := pinned(t)
			w.call(http.MethodGet, target, "Cookie", shared+"=console")
			if got := w.seen()[0].Header.Get("Cookie"); got != want {
				t.Error(target, got)
			}
		})
	}
}

func cookies(res *httptest.ResponseRecorder) map[string]*http.Cookie {
	out := map[string]*http.Cookie{}
	for _, c := range res.Result().Cookies() {
		out[c.Name] = c
	}
	return out
}

func TestRenamesItAndKeepsItOutOfCaches(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.reply = func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Add("Set-Cookie", shared+"=new; Path=/x; Domain=id.example.com")
		rw.Header().Add("Set-Cookie", "zitadel_session_other=x")
	}
	res := w.call(http.MethodPost, exchange)
	got := cookies(res)
	c := got[own]
	if len(got) != 1 || c == nil || c.Value != "new" || c.Domain != "" || c.Path != "/" || !c.HttpOnly || !c.Secure ||
		res.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(res.Header())
	}
}

func TestLeavesTheAnswerCacheable(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.reply = func(rw http.ResponseWriter, _ *http.Request) { rw.Header().Set("Cache-Control", "public, max-age=60") }
	if got := w.call(http.MethodGet, "/__nextgen/api/v1/x").Header().Get("Cache-Control"); got != "public, max-age=60" {
		t.Fatal(got)
	}
}

func TestCopiesTheSessionAndPassesTheAnswerOn(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.reply = func(rw http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(rw, answer) }
	res := w.call(http.MethodGet, probe, "Cookie", shared+"=tok")
	c := cookies(res)[own]
	if c == nil || c.Value != "tok" || c.MaxAge <= 0 || res.Body.String() != answer ||
		res.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(res.Header(), res.Body)
	}
}

func TestAnswers502AndCopiesNothing(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.reply = func(rw http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(rw, strings.Repeat("x", 1<<20+1)) }
	res := w.call(http.MethodGet, probe, "Cookie", shared+"=tok")
	if res.Code != http.StatusBadGateway || len(cookies(res)) != 0 {
		t.Fatal(res.Code, res.Header())
	}
}

func TestHandlesSignInAndSignOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		method, path, project string
		cleared, revoked      bool
	}{
		"sign in":                 {http.MethodPost, exchange, "abc", true, false},
		"sign out":                {http.MethodDelete, probe, "abc", true, true},
		"sign out, other project": {http.MethodDelete, probe, "abcd", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := pinned(t)
			w.reply = func(rw http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost:
					rw.Header().Set("Set-Cookie", shared+"=new")
				case r.Method == http.MethodDelete:
					rw.WriteHeader(http.StatusNoContent)
				case strings.HasSuffix(r.URL.Path, "/csrf"):
					_, _ = io.WriteString(rw, `{"csrf_token":"c"}`)
				default:
					_, _ = io.WriteString(rw, `{"project_id":"`+c.project+`","user_id":"ada"}`)
				}
			}
			res := w.call(c.method, c.path, "Cookie", shared+"=old")
			got := cookies(res)[shared]
			revoked := false
			for _, r := range w.seen()[1:] {
				revoked = revoked || r.Method == http.MethodDelete
			}
			if (got != nil && got.MaxAge < 0) != c.cleared || revoked != c.revoked {
				t.Error(name, res.Header(), revoked)
			}
		})
	}
}

func TestMovesTheRedirect(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.reply = func(rw http.ResponseWriter, r *http.Request) { rw.Header().Set("Location", r.URL.Query().Get("to")) }
	for to, want := range map[string]string{
		"https://evil.example.com//x?a=1": "/x?a=1",
		"next?flow=1":                     "/__nextgen/idp/google/next?flow=1",
		"javascript:alert(1)":             "",
		"":                                "",
	} {
		res := w.call(http.MethodGet, "/__nextgen/idp/google/callback?to="+url.QueryEscape(to))
		if got := res.Header().Get("Location"); got != want {
			t.Errorf("%q: %q, want %q", to, got, want)
		}
	}
}

func TestMovesARedirectOfTheHeadersAlone(t *testing.T) {
	t.Parallel()
	app, err := url.Parse("https://a.example")
	if err != nil {
		t.Fatal(err)
	}
	request, err := url.Parse("https://a.example/__nextgen/api/v1/x")
	if err != nil {
		t.Fatal(err)
	}
	headers := proxy.ZitadelProxyHeaders{AppCookie: own, App: app}
	header := http.Header{}
	header.Set("Location", "https://evil.example/ui/login?a=1")
	headers.Response(header, request)
	if got := header.Get("Location"); got != "/ui/login?a=1" {
		t.Fatal(got)
	}
}

func TestAnswers502AfterTheTimeLimit(t *testing.T) {
	t.Parallel()
	w := newWorld(t, setup{app: "https://app.example.com",
		options: []session.ZitadelHostedOption{session.CallTimeout(10 * time.Millisecond)}})
	w.reply = func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}
	if res := w.call(http.MethodGet, probe); res.Code != http.StatusBadGateway {
		t.Fatal(res.Code)
	}
}

func TestAnswers408WhenTheBodyIsNotSentInTime(t *testing.T) {
	t.Parallel()
	w := newWorld(t, setup{options: []session.ZitadelHostedOption{session.CallTimeout(100 * time.Millisecond)}})
	server := httptest.NewServer(w.proxy)
	t.Cleanup(server.Close)
	connection, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if err := connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(connection, "POST /__nextgen/api/v1/a HTTP/1.1\r\nHost: app\r\nContent-Length: 10\r\n\r\nx"); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(connection), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusRequestTimeout || len(w.seen()) != 0 {
		t.Fatal(res.Status, len(w.seen()))
	}
}

func TestAnswers502WhenZITADELCannotBeReachedAnd413ForALargeBody(t *testing.T) {
	t.Parallel()
	w := pinned(t)
	w.reply = func(rw http.ResponseWriter, _ *http.Request) {
		conn, _, _ := rw.(http.Hijacker).Hijack()
		_ = conn.Close()
	}
	if res := w.call(http.MethodGet, "/__nextgen/api/v1/x"); res.Code != http.StatusBadGateway {
		t.Fatal(res.Code)
	}
	for name, length := range map[string]int64{"known": 1<<20 + 1, "unknown": -1} {
		w.reset()
		r := httptest.NewRequest(http.MethodPost, "http://app.internal/__nextgen/api/v1/a", strings.NewReader(strings.Repeat("x", 1<<20+1)))
		r.ContentLength = length
		rw := httptest.NewRecorder()
		w.proxy.ServeHTTP(rw, r)
		if rw.Code != http.StatusRequestEntityTooLarge || len(w.seen()) != 0 {
			t.Error(name, rw.Code)
		}
	}
}
