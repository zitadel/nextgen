package guard_test

import (
	"context"
	"go.zitadel.com/auth/login"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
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
	for i, c := range []codeCase{
		{
			Code: "assurance_required",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:    401,
				Challenge: "insufficient_user_authentication",
			},
		},
		{
			Code: "callback_invalid",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 400,
			},
		},
		{
			Code: "config_invalid",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 500,
			},
		},
		{
			Code: "credential_failed",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:            503,
				RetryAfterSeconds: 5,
			},
		},
		{
			Code: "issuer_mismatch",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 400,
			},
		},
		{
			Code: "issuer_not_allowed",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 500,
			},
		},
		{
			Code: "login_refused",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 403,
			},
		},
		{
			Code: "login_required",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 401,
			},
		},
		{
			Code: "permission_missing",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:    403,
				Challenge: "insufficient_scope",
			},
		},
		{
			Code: "proof_invalid",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 401,
			},
		},
		{
			Code: "proof_limit_reached",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:            429,
				RetryAfterSeconds: 5,
			},
		},
		{
			Code: "proof_repeated",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 401,
			},
		},
		{
			Code: "renewal_refused",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 500,
			},
		},
		{
			Code: "server_refused",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 502,
			},
		},
		{
			Code: "server_unavailable",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:            503,
				RetryAfterSeconds: 5,
			},
		},
		{
			Code: "session_too_large",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 500,
			},
		},
		{
			Code: "store_unavailable",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:            503,
				RetryAfterSeconds: 5,
			},
		},
		{
			Code: "token_expired",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:    401,
				Challenge: "invalid_token",
			},
		},
		{
			Code: "token_invalid",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:    401,
				Challenge: "invalid_token",
			},
		},
		{
			Code: "try_again",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status:            503,
				RetryAfterSeconds: 5,
			},
		},
		{
			Code: "webhook_invalid",
			Guard: struct {
				Status, RetryAfterSeconds int
				Challenge                 string
			}{
				Status: 401,
			},
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			sessions := guard.NewGuards(guard.ZitadelGuardParts{
				Sessions: session.NewSessions(failing{err: failure.New(c.Code)}, nil, time.Now, nil),
				Dialect:  dialect.NewV4(), Clock: time.Now,
			})
			w := serve(sessions.Login(), get())
			retry := ""
			if c.Guard.RetryAfterSeconds > 0 {
				retry = strconv.Itoa(c.Guard.RetryAfterSeconds)
			}
			if w.Code != c.Guard.Status || w.Header().Get("Retry-After") != retry {
				t.Error(c.Code, w.Code, w.Header().Get("Retry-After"))
			}
			if c.Guard.Challenge == "" {
				return
			}
			w = serve(challenging(t, c.Code), withBearer(get()))
			if got := w.Header().Get("WWW-Authenticate"); w.Code != c.Guard.Status || !strings.Contains(got, `error="`+c.Guard.Challenge+`"`) {
				t.Error(c.Code, w.Code, got)
			}
		})
	}
}

type codeCase struct {
	Code  failure.ZitadelErrorCode
	Guard struct {
		Status, RetryAfterSeconds int
		Challenge                 string
	}
}

// failing is a session source and a token verifier that fail with err.
type failing struct {
	session.ZitadelUserSessionSource
	err error
}

func (f failing) Load(*http.Request) (session.ZitadelUserSession, bool, error) {
	return session.ZitadelUserSession{}, false, f.err
}

func (f failing) Verify(context.Context, credential.ZitadelAccessToken, dialect.ZitadelExpectation) (dialect.ZitadelPrincipal, error) {
	return dialect.ZitadelPrincipal{}, f.err
}

func withBearer(r *http.Request) *http.Request {
	r.Header.Set("Authorization", "Bearer at")
	return r
}

// challenging is a guard that refuses with this code and a challenge.
func challenging(t *testing.T, code failure.ZitadelErrorCode) guard.ZitadelGuard {
	t.Helper()
	if code == failure.CodeAssuranceRequired {
		user, err := testkit.NewFakeUser("ada").Session().Principal(dialect.NewV4())
		if err != nil {
			t.Fatal(err)
		}
		g, err := guard.NewStepUp(parts(), fixed(guard.Proceed(user, nil)), authorize.ZitadelAssurance{MFA: true})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	verifier := failing{err: failure.New(code)}
	if code == failure.CodePermissionMissing {
		// The token is good and lacks the scope.
		verifier.err = nil
	}
	api, err := resource.NewProtectedResource(resource.ZitadelResourceParts{Issuer: "https://id.example.com", Local: verifier},
		"https://api.example.com", resource.WithScopes("orders"), resource.WithCallers(dialect.ZitadelPrincipal{}.Kind()))
	if err != nil {
		t.Fatal(err)
	}
	return api.Guard()
}

// accepting is a token verifier that takes every token for one caller.
type accepting struct{ p dialect.ZitadelPrincipal }

func (a accepting) Verify(context.Context, credential.ZitadelAccessToken, dialect.ZitadelExpectation) (dialect.ZitadelPrincipal, error) {
	return a.p, nil
}

func TestTwoInstancesDoNotShareACaller(t *testing.T) {
	t.Parallel()
	ada, err := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin")).Session().Principal(dialect.NewV4())
	if err != nil {
		t.Fatal(err)
	}
	expect := guard.WithExpectation(dialect.ZitadelExpectation{Issuer: "https://id.example.com", Audiences: []identifier.ZitadelAudience{"app"}})
	first := guard.NewGuards(guard.ZitadelGuardParts{Verifier: accepting{ada}})
	second := guard.NewGuards(guard.ZitadelGuardParts{Verifier: failing{err: failure.New(failure.CodeTokenInvalid)}})
	firstReject, err := first.Reject(expect)
	if err != nil {
		t.Fatal(err)
	}
	secondReject, err := second.Reject(expect)
	if err != nil {
		t.Fatal(err)
	}
	secondRole, err := guard.NewRole(secondReject, "admin")
	if err != nil {
		t.Fatal(err)
	}
	mixed, err := guard.All(firstReject, secondRole)
	if err != nil {
		t.Fatal(err)
	}
	if w := serve(mixed, withBearer(get())); w.Code == http.StatusOK {
		t.Error("the second instance reused the caller of the first", w.Code)
	}
	firstRole, err := guard.NewRole(firstReject, "admin")
	if err != nil {
		t.Fatal(err)
	}
	same, err := guard.All(firstReject, firstRole)
	if err != nil {
		t.Fatal(err)
	}
	if w := serve(same, withBearer(get())); w.Code != http.StatusOK {
		t.Error(w.Code)
	}
}

func TestBearerToken(t *testing.T) {
	t.Parallel()
	r := get()
	r.Header.Set("Authorization", "bearer abc")
	if v, ok, err := guard.BearerToken(r); v != "abc" || !ok || err != nil {
		t.Fatal(v, ok, err)
	}
	for _, header := range []string{"Bearer ", "Bearer a b", "Bearer a,b", "Bearer a%b"} {
		r.Header.Set("Authorization", header)
		if _, _, err := guard.BearerToken(r); err == nil {
			t.Error(header)
		}
	}
	r.Header.Set("Authorization", "Bearer a.b-c_d~e+f/g==")
	if v, ok, err := guard.BearerToken(r); v != "a.b-c_d~e+f/g==" || !ok || err != nil {
		t.Fatal(v, ok, err)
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
