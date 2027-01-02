package guard_test

import (
	"context"
	"errors"
	"io"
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
	"go.zitadel.com/auth/login"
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
	if w := serve(mixed, withBearer(get())); w.Code == 299 {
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
	if w := serve(same, withBearer(get())); w.Code != 299 {
		t.Error(w.Code)
	}
}

func TestRejectTakesNoSessionOfAMiddleware(t *testing.T) {
	t.Parallel()
	g, err := guard.NewReject(nil)
	if err != nil {
		t.Fatal(err)
	}
	if w := serve(g, testkit.NewFakeUser("ada").Request(http.MethodGet, "/")); w.Code != 401 {
		t.Fatal("a session", w.Code)
	}
}

func TestWritesAResult(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		g      guard.ZitadelGuard
		status int
	}{
		"without a kind":        {fixed{}, 500},
		"that proceeds":         {fixed(guard.Proceed(dialect.ZitadelPrincipal{}, nil)), 299},
		"that refuses":          {fixed(guard.Refuse(403, failure.CodePermissionMissing, guard.WithHeader("X-A", "b"))), 403},
		"that refuses with 200": {fixed(guard.Refuse(200, failure.CodePermissionMissing)), 500},
		"with problem details":  {fixed(guard.Refuse(503, failure.CodeTryAgain, guard.WithProblem(failure.ZitadelProblem{Status: 503}))), 503},
	} {
		if w := serve(c.g, get()); w.Code != c.status {
			t.Error(name, w.Code)
		}
	}
}

func TestNilGuardAnswers500(t *testing.T) {
	t.Parallel()
	if w := serve(nil, get()); w.Code != 500 {
		t.Error(w.Code)
	}
}

func TestCodesAnswerTheirStatus(t *testing.T) {
	t.Parallel()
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

func TestReadsTheTokenOfALowerCaseScheme(t *testing.T) {
	t.Parallel()
	r := get()
	r.Header.Set("Authorization", "bearer abc")
	if v, ok, err := guard.BearerToken(r); v != "abc" || !ok || err != nil {
		t.Fatal(v, ok, err)
	}
}

func TestRefusesTheHeader(t *testing.T) {
	t.Parallel()
	r := get()
	for _, header := range []string{"Bearer", "Bearer a b", "Bearer a,b", "Bearer ", "Bearer a%b"} {
		r.Header.Set("Authorization", header)
		if _, _, err := guard.BearerToken(r); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Error(header, err)
		}
	}
}

func TestRefusesATokenInTheQuery(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequest(http.MethodGet, "/?access_token=x", nil)
	r.Header.Set("Authorization", "Bearer abc")
	if _, _, err := guard.BearerToken(r); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

func TestIgnoresAnotherScheme(t *testing.T) {
	t.Parallel()
	r := get()
	r.Header.Set("Authorization", "Basic abc")
	if token, ok, err := guard.BearerToken(r); token != "" || ok || err != nil {
		t.Fatal(token, ok, err)
	}
}

func TestRefusesToBuild(t *testing.T) {
	t.Parallel()
	for name, build := range map[string]func() error{
		"without callers": func() error {
			_, err := guard.NewReject(nil, guard.WithCallers())
			return err
		},
		"with an expectation without audiences": func() error {
			_, err := guard.NewReject(accepting{}, guard.WithExpectation(dialect.ZitadelExpectation{Issuer: "https://i.example"}))
			return err
		},
	} {
		if err := build(); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
}

func TestRefusesToBuildForServicesWithoutAnExpectation(t *testing.T) {
	t.Parallel()
	if _, err := guard.NewReject(nil, guard.WithCallers(dialect.ServiceKind())); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestChallengesACallerWithoutAVerifier(t *testing.T) {
	t.Parallel()
	g, err := guard.NewReject(nil)
	if err != nil {
		t.Fatal(err)
	}
	w := serve(g, get())
	if w.Code != 401 || !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Fatal(w.Code, w.Header())
	}
}

func TestWritesAnEmpty403(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	guard.Refuse(http.StatusForbidden, failure.CodePermissionMissing).Write(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusForbidden || w.Body.Len() != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestLeavesATokenOfTheDPoPSchemeAlone(t *testing.T) {
	t.Parallel()
	r := get()
	r.Header.Set("Authorization", "DPoP at")
	if token, present, err := guard.BearerToken(r); token != "" || present || err != nil {
		t.Fatal(token, present, err)
	}
}

func TestAddsThemToTheAnswerOfTheHandler(t *testing.T) {
	t.Parallel()
	w := serve(fixed(guard.Proceed(dialect.ZitadelPrincipal{}, nil).WithHeaders(http.Header{"Dpop-Nonce": {"n"}})), get())
	if w.Code != 299 || w.Header().Get("DPoP-Nonce") != "n" {
		t.Fatal(w.Code, w.Header())
	}
}

func TestWritesSeveralChallengesOfARefusal(t *testing.T) {
	t.Parallel()
	w := serve(fixed(guard.Refuse(401, failure.CodeLoginRequired,
		guard.WithChallenge(failure.ZitadelChallenge{}), guard.WithChallenge(failure.ZitadelChallenge{Scheme: "DPoP"}))), get())
	if w.Code != 401 || strings.Join(w.Header().Values("WWW-Authenticate"), ", ") != "Bearer, DPoP" {
		t.Fatal(w.Code, w.Header())
	}
}

func TestOn(t *testing.T) {
	t.Parallel()
	insecure := &http.Cookie{Name: "a", Value: "1"}
	for host, secure := range map[string]bool{
		"app.example.com": true, "localhost.evil.example": true, "10.0.0.2:8080": true,
		"localhost:3000": false, "127.0.0.1": false, "[::1]:8080": false,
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
}

func TestDoesNotAddTheAttributeTwice(t *testing.T) {
	t.Parallel()
	r := get()
	r.Host = "app.example.com"
	w := httptest.NewRecorder()
	guard.Proceed(dialect.ZitadelPrincipal{}, nil).WithCookies(&http.Cookie{Name: "a", Value: "1", Path: "/", Secure: true}).Write(w, r)
	if got := w.Header().Values("Set-Cookie"); len(got) != 1 || strings.Count(got[0], "Secure") != 1 {
		t.Error(got)
	}
}

func TestCookiesOnAppLocalhostAreSecure(t *testing.T) {
	t.Parallel()
	insecure := &http.Cookie{Name: "a", Value: "1"}
	r := get()
	r.Host = "app.localhost"
	w := httptest.NewRecorder()
	guard.Proceed(dialect.ZitadelPrincipal{}, nil).WithCookies(insecure).Write(w, r)
	if got := w.Result().Cookies(); len(got) != 1 || !got[0].Secure {
		t.Error(w.Header())
	}
	if insecure.Secure {
		t.Error("the cookie of the caller was changed")
	}
}

type limited struct {
	guard.ZitadelGuard
	limit int64
}

func (l limited) BodyLimit() int64 { return l.limit }

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("broken") }

func serveWithHandler(g guard.ZitadelGuard, handle guard.ErrorHandler, r *http.Request, reached *bool) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	guard.Middleware(g, guard.WithErrorHandler(handle))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*reached = true
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	})).ServeHTTP(w, r)
	return w
}

func TestErrorHandlerReceivesTheRefusalWithItsHeadersAndCookies(t *testing.T) {
	t.Parallel()
	g := fixed(guard.Refuse(401, failure.CodeLoginRequired, guard.WithHeader("WWW-Authenticate", "Bearer")).
		WithCookies(&http.Cookie{Name: "c", Value: "v"}))
	var got *guard.Refusal
	reached := false
	w := serveWithHandler(g, func(w http.ResponseWriter, _ *http.Request, refusal *guard.Refusal) {
		got = refusal
		if w.Header().Get("WWW-Authenticate") != "Bearer" || !strings.Contains(w.Header().Get("Set-Cookie"), "c=v") {
			t.Error("headers are not on the response", w.Header())
		}
		w.WriteHeader(http.StatusTeapot)
	}, get(), &reached)
	if w.Code != http.StatusTeapot || reached {
		t.Fatal(w.Code, reached)
	}
	if got == nil || got.Status != http.StatusUnauthorized || got.Error() != "Unauthorized" || !strings.Contains(got.Header.Get("Set-Cookie"), "c=v") {
		t.Fatal(got)
	}
}

func TestErrorHandlerThatWritesNothingSendsTheStatus(t *testing.T) {
	t.Parallel()
	reached := false
	w := serveWithHandler(fixed(guard.Refuse(403, failure.CodePermissionMissing)), func(http.ResponseWriter, *http.Request, *guard.Refusal) {}, get(), &reached)
	if w.Code != http.StatusForbidden || reached {
		t.Fatal(w.Code, reached)
	}
}

func TestErrorHandlerWritingWithoutAStatusKeepsTheRefusalStatus(t *testing.T) {
	t.Parallel()
	reached := false
	w := serveWithHandler(fixed(guard.Refuse(403, failure.CodePermissionMissing)), func(w http.ResponseWriter, _ *http.Request, _ *guard.Refusal) {
		_, _ = w.Write([]byte("no"))
	}, get(), &reached)
	if w.Code != http.StatusForbidden || w.Body.String() != "no" || reached {
		t.Fatal(w.Code, w.Body.String(), reached)
	}
}

func TestErrorHandlerGetsTheErrorCodeAndTheChallengeError(t *testing.T) {
	t.Parallel()
	g := fixed(guard.Refuse(403, failure.CodePermissionMissing, guard.WithErrorName("insufficient_scope")))
	var got *guard.Refusal
	reached := false
	serveWithHandler(g, func(_ http.ResponseWriter, _ *http.Request, refusal *guard.Refusal) {
		got = refusal
	}, get(), &reached)
	if got == nil || got.Code != failure.CodePermissionMissing || got.ErrorName != "insufficient_scope" {
		t.Fatal(got)
	}
}

func TestCaptureRefusalKeepsTheRefusalOfTheRequest(t *testing.T) {
	t.Parallel()
	ctx, refused := guard.CaptureRefusal(get().Context())
	w := httptest.NewRecorder()
	guard.Middleware(fixed(guard.Refuse(403, failure.CodePermissionMissing, guard.WithErrorName("insufficient_scope"))))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("a refused request reached the handler")
	})).ServeHTTP(w, get().WithContext(ctx))
	got := refused()
	if got == nil || got.Status != http.StatusForbidden || got.Code != failure.CodePermissionMissing || got.ErrorName != "insufficient_scope" {
		t.Fatal(got)
	}
}

func TestRedirectIsSentWithoutTheErrorHandler(t *testing.T) {
	t.Parallel()
	reached := false
	location := &url.URL{Path: "/login"}
	g := fixed(guard.Redirect(login.ZitadelRedirect{Location: location}))
	w := serveWithHandler(g, func(http.ResponseWriter, *http.Request, *guard.Refusal) {
		t.Error("a redirect is not a refusal")
	}, get(), &reached)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/login" || reached {
		t.Fatal(w.Code, w.Header(), reached)
	}
}

func TestOversizedBodyIsRefusedWith413BeforeTheHandler(t *testing.T) {
	t.Parallel()
	reached := false
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345"))
	w := serveWithHandler(limited{fixed(guard.Proceed(dialect.ZitadelPrincipal{}, nil)), 4}, nil, r, &reached)
	if w.Code != http.StatusRequestEntityTooLarge || reached {
		t.Fatal(w.Code, reached)
	}
}

func TestAnOversizedBodyOfARefusedRequestIsNotRead(t *testing.T) {
	t.Parallel()
	reached := false
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345"))
	w := serveWithHandler(limited{fixed(guard.Refuse(401, failure.CodeLoginRequired)), 4}, nil, r, &reached)
	if w.Code != http.StatusUnauthorized || reached {
		t.Fatal(w.Code, reached)
	}
}

func TestBodyWithinTheLimitReachesTheHandlerWhole(t *testing.T) {
	t.Parallel()
	reached := false
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("1234"))
	w := serveWithHandler(limited{fixed(guard.Proceed(dialect.ZitadelPrincipal{}, nil)), 4}, nil, r, &reached)
	if w.Code != http.StatusOK || w.Body.String() != "1234" || !reached {
		t.Fatal(w.Code, w.Body, reached)
	}
}

func TestOversizedRefusalKeepsTheCookies(t *testing.T) {
	t.Parallel()
	reached := false
	var got *guard.Refusal
	g := limited{fixed(guard.Proceed(dialect.ZitadelPrincipal{}, nil).WithCookies(&http.Cookie{Name: "c", Value: "v"})), 4}
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345"))
	serveWithHandler(g, func(w http.ResponseWriter, _ *http.Request, refusal *guard.Refusal) {
		got = refusal
	}, r, &reached)
	if got == nil || got.Status != http.StatusRequestEntityTooLarge || !strings.Contains(got.Header.Get("Set-Cookie"), "c=v") || reached {
		t.Fatal(got, reached)
	}
}

func TestReadErrorOfAnAllowedBodyIsA500(t *testing.T) {
	t.Parallel()
	reached := false
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Body = io.NopCloser(brokenBody{})
	w := serveWithHandler(limited{fixed(guard.Proceed(dialect.ZitadelPrincipal{}, nil)), 4}, nil, r, &reached)
	if w.Code != http.StatusInternalServerError || reached {
		t.Fatal(w.Code, reached)
	}
}
