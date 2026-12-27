package guard_test

import (
	"go.zitadel.com/auth/login"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/testkit"
)

type fixed guard.ZitadelGuardResult

func (f fixed) Decide(*http.Request) guard.ZitadelGuardResult { return guard.ZitadelGuardResult(f) }

func serve(g guard.ZitadelGuard, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	guard.Middleware(g)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(299) })).ServeHTTP(w, r)
	return w
}

func get() *http.Request { return httptest.NewRequest(http.MethodGet, "/", nil) }

func TestResults(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		g      guard.ZitadelGuard
		status int
	}{
		"zero":    {fixed{}, 500},
		"nil":     {nil, 500},
		"proceed": {fixed(guard.Proceed(dialect.ZitadelPrincipal{}, nil)), 299},
		"refuse":  {fixed(guard.Refuse(403, failure.CodePermissionMissing, guard.WithHeader("X-A", "b"))), 403},
		"status":  {fixed(guard.Refuse(200, failure.CodePermissionMissing)), 500},
		"problem": {fixed(guard.Refuse(409, failure.CodeTryAgain, guard.WithProblem(failure.ZitadelProblem{Status: 409}))), 409},
	} {
		if w := serve(c.g, get()); w.Code != c.status {
			t.Error(name, w.Code)
		}
	}
}

func TestBearerToken(t *testing.T) {
	t.Parallel()
	r := get()
	r.Header.Set("Authorization", "bearer abc")
	if v, ok, err := guard.BearerToken(r); v != "abc" || !ok || err != nil {
		t.Fatal(v, ok, err)
	}
	for _, header := range []string{"Bearer ", "Bearer a b", "Bearer a,b"} {
		r.Header.Set("Authorization", header)
		if _, _, err := guard.BearerToken(r); err == nil {
			t.Error(header)
		}
	}
	r.Header.Set("Authorization", "Basic abc")
	if _, ok, err := guard.BearerToken(r); ok || err != nil {
		t.Fatal("basic")
	}
}

func TestRejectConfiguration(t *testing.T) {
	t.Parallel()
	for name, opts := range map[string][]guard.ZitadelGuardOption{
		"service without expectation":  {guard.WithCallers(dialect.ServiceKind())},
		"no callers":                   {guard.WithCallers()},
		"expectation without verifier": {guard.WithExpectation(dialect.ZitadelExpectation{Issuer: "i"})},
	} {
		if _, err := guard.NewReject(nil, opts...); err == nil {
			t.Error(name)
		}
	}
	g, err := guard.NewReject(nil)
	if err != nil {
		t.Fatal(err)
	}
	w := serve(g, get())
	if w.Code != 401 || !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Fatal(w.Code, w.Header())
	}
	// A guard for tokens takes no session that a middleware put there.
	if w := serve(g, testkit.NewFakeUser("ada").Request(http.MethodGet, "/")); w.Code != 401 {
		t.Fatal("a session", w.Code)
	}
}

func TestARefusalHasNoBodyWithoutProblemDetails(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	guard.Refuse(http.StatusForbidden, failure.CodePermissionMissing).Write(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusForbidden || w.Body.Len() != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestABearerTokenIsNotADPoPToken(t *testing.T) {
	t.Parallel()
	r := get()
	r.Header.Set("Authorization", "DPoP at")
	if token, present, err := guard.BearerToken(r); token != "" || present || err != nil {
		t.Fatal(token, present, err)
	}
}

func TestAResultThatPassesCanAddHeaders(t *testing.T) {
	t.Parallel()
	result := guard.Proceed(dialect.ZitadelPrincipal{}, nil).WithHeaders(http.Header{"Dpop-Nonce": {"n"}})
	w := httptest.NewRecorder()
	result.Write(w, get())
	if w.Header().Get("DPoP-Nonce") != "n" || !result.Allowed() {
		t.Fatal(w.Header())
	}
}

func TestCookiesAreSecureExceptOnTheOwnMachine(t *testing.T) {
	t.Parallel()
	insecure := &http.Cookie{Name: "a", Value: "1"}
	for host, secure := range map[string]bool{
		"app.example.com": true, "localhost.evil.example": true, "10.0.0.2:8080": true,
		"localhost:3000": false, "127.0.0.1": false, "[::1]:8080": false, "app.localhost": false,
	} {
		for name, result := range map[string]guard.ZitadelGuardResult{
			"session":  guard.Proceed(dialect.ZitadelPrincipal{}, nil).WithCookies(insecure),
			"redirect": guard.Redirect(login.ZitadelRedirect{Location: &url.URL{Path: "/"}, Cookies: []*http.Cookie{insecure}}),
		} {
			r := get()
			r.Host = host
			w := httptest.NewRecorder()
			result.Write(w, r)
			if got := w.Result().Cookies(); len(got) != 1 || got[0].Secure != secure {
				t.Error(host, name, w.Header())
			}
		}
	}
	if insecure.Secure {
		t.Error("the cookie of the caller was changed")
	}
}
