package authspec_test

import (
	"bytes"
	"cmp"
	"errors"
	"go.zitadel.com/auth/guard"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

const api = "https://orders.example.com"

var epoch = time.Unix(0, 0)

type app struct {
	auth    *auth.ZitadelAuth
	url     string
	mux     *http.ServeMux
	browser *http.Client
}

// newApp starts an application that logs in at one issuer of the mock server.
func newApp(t *testing.T, issuer string, opts ...auth.ZitadelOption) app {
	t.Helper()
	mux := http.NewServeMux()
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	secret, err := credential.NewSecret("test-client-secret")
	if err != nil {
		t.Fatal(err)
	}
	seal, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	lifetime := testkit.NewFakeIssuer(t, testkit.NewFixedClock(epoch)).Config().Lifetime
	a, err := auth.New(config.ZitadelAuthConfig{
		Issuer: identifier.ZitadelIssuer(server + "/" + issuer), ClientID: "test-client", ClientSecret: secret,
		RedirectURL: web.URL + "/auth/callback", Secrets: []credential.ZitadelSecret{seal}, Lifetime: lifetime,
	}, append([]auth.ZitadelOption{auth.WithDialect(dialect.NewV4())}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/auth/", a.Routes())
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return app{auth: a, url: web.URL, mux: mux, browser: &http.Client{Jar: jar, Transport: pageLoad{}}}
}

type pageLoad struct{}

func (pageLoad) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Accept", "text/html")
	return http.DefaultTransport.RoundTrip(r)
}

// whoami answers with the user of the session and their access token.
var whoami = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	s, _ := session.From(r.Context())
	token, err := s.AccessToken()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("X-Token", token.Reveal())
	_, _ = io.WriteString(w, string(s.UserID))
})

func (a app) get(t *testing.T, path string) (*http.Response, string) {
	t.Helper()
	res, err := a.browser.Get(a.url + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

// faults stands between the application and the server. It counts the renewals
// and can make the token endpoint refuse, or the whole server unreachable.
type faults struct {
	renewals     atomic.Int32
	discoveries  atomic.Int32
	tokens       atomic.Int32
	revocations  atomic.Int32
	refuse, down atomic.Bool
	// refuseRevoke makes the revocation endpoint refuse with unsupported_token_type.
	refuseRevoke atomic.Bool
	// code is the OAuth error of a refusal, or else invalid_grant.
	code string
}

func (f *faults) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.down.Load() {
		return nil, errors.New("the server is down")
	}
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/token") {
		f.tokens.Add(1)
	}
	if strings.HasSuffix(r.URL.Path, "/.well-known/openid-configuration") {
		f.discoveries.Add(1)
	}
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/revoke") {
		f.revocations.Add(1)
		if f.refuseRevoke.Load() {
			return &http.Response{StatusCode: http.StatusBadRequest, Request: r,
				Header: http.Header{"Content-Type": {"application/json"}},
				Body:   io.NopCloser(strings.NewReader(`{"error":"unsupported_token_type"}`))}, nil
		}
	}
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/token") {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if bytes.Contains(body, []byte("grant_type=refresh_token")) {
			f.renewals.Add(1)
		}
		if f.refuse.Load() {
			code := cmp.Or(f.code, "invalid_grant")
			return &http.Response{StatusCode: http.StatusBadRequest, Request: r,
				Header: http.Header{"Content-Type": {"application/json"}},
				Body:   io.NopCloser(strings.NewReader(`{"error":"` + code + `"}`))}, nil
		}
	}
	return http.DefaultTransport.RoundTrip(r)
}

func (f *faults) option() auth.ZitadelOption {
	return auth.WithHTTPClient(&http.Client{Transport: f})
}

// send calls the application with the cookies and follows no redirect.
func (a app) send(t *testing.T, method, path string, cookies []*http.Cookie) *http.Response {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, a.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	client := &http.Client{Transport: pageLoad{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res
}

// cookies are those that the browser holds for the application.
func (a app) cookies(t *testing.T) []*http.Cookie {
	t.Helper()
	at, err := url.Parse(a.url)
	if err != nil {
		t.Fatal(err)
	}
	return a.browser.Jar.Cookies(at)
}

// protect puts the page of the user behind a login at /orders.
func (a app) protect() {
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
}
