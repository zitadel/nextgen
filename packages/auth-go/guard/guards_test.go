package guard_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/telemetry"
	"go.zitadel.com/auth/testkit"
)

func parts() guard.ZitadelGuardParts {
	return guard.ZitadelGuardParts{Dialect: dialect.NewV4(), Clock: time.Now, MFAValues: []string{"mfa"}}
}

func TestBuiltInGuards(t *testing.T) {
	t.Parallel()
	guards := guard.NewGuards(parts())
	ada := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	as := func() *http.Request { return ada.Request(http.MethodGet, "/admin") }
	admin, err := guards.Role("admin", guard.InTeam("acme"))
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, _ := guards.Role("admin", guard.InTeam("other"))
	strong, _ := guards.StepUp(authorize.ZitadelAssurance{MFA: true})
	reject, _ := guards.Reject()
	both, _ := guard.All(guards.Login(), admin)
	neither, _ := guard.All(guards.Login(), elsewhere)
	for name, c := range map[string]struct {
		g      guard.ZitadelGuard
		r      *http.Request
		status int
	}{
		"login":             {guards.Login(), as(), 299},
		"no session":        {guards.Login(), get(), 401},
		"role":              {admin, as(), 299},
		"role elsewhere":    {elsewhere, as(), 403},
		"reject":            {reject, as(), 299},
		"reject no session": {reject, get(), 401},
		"step up":           {strong, as(), 401},
		"all":               {both, as(), 299},
		"all refuses":       {neither, as(), 403},
	} {
		w := serve(c.g, c.r)
		if w.Code != c.status {
			t.Error(name, w.Code)
		}
		if name == "step up" && w.Header().Get("WWW-Authenticate") != `Bearer error="insufficient_user_authentication", acr_values="mfa"` {
			t.Error(w.Header().Get("WWW-Authenticate"))
		}
	}
	t.Run("a principal in the context skips no guard", func(t *testing.T) {
		t.Parallel()
		grace := testkit.NewFakeUser("grace", testkit.WithTeam("acme"))
		// The request as a session middleware leaves it.
		behind := func() *http.Request {
			r := grace.Request(http.MethodGet, "/admin")
			s := grace.Session()
			p, err := s.Principal(dialect.NewV4())
			if err != nil {
				t.Fatal(err)
			}
			return r.WithContext(guard.Proceed(p, &s).Context(r.Context()))
		}
		recent := authorize.ZitadelAssurance{MaxAge: 100000 * time.Hour}
		overRole, err := guard.NewStepUp(parts(), admin, recent)
		if err != nil {
			t.Fatal(err)
		}
		actor := guard.NewActor(admin, nil)
		login := guards.Login()
		afterLogin, _ := guard.All(login, overRole)
		nested, _ := guard.All(login, actor)
		for name, g := range map[string]guard.ZitadelGuard{
			"role": admin, "step up over role": overRole, "actor over role": actor,
			"step up after a login in all": afterLogin, "actor after a login in all": nested,
		} {
			if w := serve(g, behind()); w.Code != http.StatusForbidden {
				t.Error(name, w.Code)
			}
		}
	})
	t.Run("a write of a session comes from the application", func(t *testing.T) {
		t.Parallel()
		for name, c := range map[string]struct {
			method, site, origin string
			status               int
		}{
			"cross-site post":   {http.MethodPost, "cross-site", "", 403},
			"same-site delete":  {http.MethodDelete, "same-site", "", 403},
			"another origin":    {http.MethodPut, "", "https://evil.example", 403},
			"same-origin post":  {http.MethodPost, "same-origin", "", 299},
			"cross-site get":    {http.MethodGet, "cross-site", "", 299},
			"a client, no sign": {http.MethodPost, "", "", 299},
		} {
			for guarded, g := range map[string]guard.ZitadelGuard{"login": guards.Login(), "role": admin, "reject": reject} {
				r := ada.Request(c.method, "/admin")
				if c.site != "" {
					r.Header.Set("Sec-Fetch-Site", c.site)
				}
				if c.origin != "" {
					r.Header.Set("Origin", c.origin)
				}
				if w := serve(g, r); w.Code != c.status {
					t.Error(name, guarded, w.Code)
				}
			}
		}
	})
	if _, err := guard.All(); err == nil {
		t.Error("empty")
	}
	if _, err := guards.Role(""); err == nil {
		t.Error("role")
	}
	if _, err := guards.StepUp(authorize.ZitadelAssurance{}); err == nil {
		t.Error("assurance")
	}
}

func TestActorGuard(t *testing.T) {
	t.Parallel()
	guards := guard.NewGuards(parts())
	as := func(actor identifier.ZitadelUserID) *http.Request {
		s := testkit.NewFakeUser("ada").Session()
		s.Actor = actor
		if actor != "" {
			s.Claims["act"] = map[string]any{"sub": string(actor)}
		}
		r := get()
		return r.WithContext(requestctx.WithSession(r.Context(), s))
	}
	support := func(actor identifier.ZitadelUserID) bool { return actor == "support" }
	for name, c := range map[string]struct {
		g      guard.ZitadelGuard
		actor  identifier.ZitadelUserID
		status int
	}{
		"nobody acts":   {guards.Actor(nil), "", 299},
		"acting":        {guards.Actor(nil), "support", 403},
		"allowed actor": {guards.Actor(support), "support", 299},
		"other actor":   {guards.Actor(support), "eve", 403},
		"no caller":     {guard.NewActor(passing{}, nil), "", 403},
	} {
		if w := serve(c.g, as(c.actor)); w.Code != c.status {
			t.Error(name, w.Code)
		}
	}
}

func TestARefusalWithoutACauseIsRecorded(t *testing.T) {
	t.Parallel()
	var got []error
	p := parts()
	p.Observer = func(ctx context.Context, _ string) (context.Context, port.ZitadelOperationEnd) {
		return ctx, func(err error, _ ...telemetry.ZitadelAttribute) { got = append(got, err) }
	}
	owner, err := guard.NewGuards(p).Role("owner")
	if err != nil {
		t.Fatal(err)
	}
	serve(owner, testkit.NewFakeUser("ada").Request(http.MethodGet, "/"))
	if len(got) != 1 || failure.CodeOf(got[0]) != failure.CodePermissionMissing {
		t.Fatal(got)
	}
}

type broken struct{ err error }

func (b broken) Decide(context.Context, []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	return nil, b.err
}

type decides bool

// answering allows everything, and says which kinds it answers.
type answering []string

func (a answering) Answers() []string { return a }

func (answering) Decide(ctx context.Context, q []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	return decides(true).Decide(ctx, q)
}

func (d decides) Decide(_ context.Context, q []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	out := make([]permission.ZitadelAnswer, len(q))
	for i := range out {
		out[i].Allowed = bool(d)
	}
	return out, nil
}

func TestPermissionGuard(t *testing.T) {
	t.Parallel()
	ada := testkit.NewFakeUser("ada", testkit.WithRole("admin"), testkit.WithScope("orders:read"), testkit.WithTeam("acme"))
	object := permission.WithObject(permission.ZitadelObjectRef{Type: "order", ID: "1"})
	for name, c := range map[string]struct {
		decider permission.ZitadelDecider
		subject permission.ZitadelSubject
		options []permission.ZitadelQuestionOption
		status  int
	}{
		"scope":          {nil, permission.Scope("orders:read"), nil, 299},
		"missing scope":  {nil, permission.Scope("admin"), nil, 403},
		"action allowed": {decides(true), permission.Action("edit"), nil, 299},
		"action refused": {decides(false), permission.Action("edit"), nil, 403},
		"decider down":   {broken{failure.New(failure.CodeServerUnavailable)}, permission.Action("edit"), nil, 503},
		"decider broken": {broken{errors.New("boom")}, permission.Action("edit"), nil, 403},
		"object allowed": {decides(true), permission.Action("edit"), []permission.ZitadelQuestionOption{object}, 299},
	} {
		p := parts()
		p.Decider = c.decider
		g, err := guard.NewGuards(p).Permission(c.subject, c.options...)
		if err != nil {
			t.Fatal(name, err)
		}
		if w := serve(g, ada.Request(http.MethodGet, "/")); w.Code != c.status {
			t.Error(name, w.Code)
		}
	}
	guards := guard.NewGuards(parts())
	if _, err := guards.Permission(permission.Action("edit")); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("an action without a decider", err)
	}
	if _, err := guards.Permission(permission.Scope("a"), object); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("an object without a decider", err)
	}
}

// A role belongs to a team. Without an active team, no role counts.
func TestARoleGuardNeedsATeam(t *testing.T) {
	t.Parallel()
	admin, err := guard.NewGuards(parts()).Role("admin")
	if err != nil {
		t.Fatal(err)
	}
	ada := testkit.NewFakeUser("ada", testkit.WithRole("admin"))
	if w := serve(admin, ada.Request(http.MethodGet, "/")); w.Code != http.StatusForbidden {
		t.Error(w.Code)
	}
	t.Run("a session without a usable token does not pass", func(t *testing.T) {
		t.Parallel()
		guards := guard.NewGuards(parts())
		reject, _ := guards.Reject()
		for name, c := range map[string]struct {
			expires time.Time
			gone    bool
			status  int
			retry   string
		}{
			"no token":      {gone: true, status: http.StatusUnauthorized},
			"expired token": {expires: time.Now().Add(-time.Minute), status: http.StatusServiceUnavailable, retry: "5"},
		} {
			s := testkit.NewFakeUser("ada").Session()
			s.Tokens.ExpiresAt = c.expires
			if c.gone {
				s.Tokens.AccessToken = credential.ZitadelAccessToken{}
			}
			for guarded, g := range map[string]guard.ZitadelGuard{"login": guards.Login(), "reject": reject} {
				r := get()
				w := serve(g, r.WithContext(requestctx.WithSession(r.Context(), s)))
				if w.Code != c.status || w.Header().Get("Retry-After") != c.retry {
					t.Error(name, guarded, w.Code)
				}
			}
		}
	})
	t.Run("a decider of the application can replace the roles", func(t *testing.T) {
		t.Parallel()
		p := parts()
		p.Decider = answering{"role"}
		admin, err := guard.NewGuards(p).Role("admin")
		if err != nil {
			t.Fatal(err)
		}
		if w := serve(admin, testkit.NewFakeUser("ada").Request(http.MethodGet, "/")); w.Code != 299 {
			t.Error(w.Code)
		}
		if _, err := guard.NewGuards(p).Permission(permission.Action("edit")); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error("a decider of roles answers no action", err)
		}
	})
	t.Run("an empty action or object is refused", func(t *testing.T) {
		t.Parallel()
		p := parts()
		p.Decider = decides(true)
		guards := guard.NewGuards(p)
		for name, c := range map[string]struct {
			subject permission.ZitadelSubject
			options []permission.ZitadelQuestionOption
		}{
			"action":           {permission.Action(""), nil},
			"object type":      {permission.Action("edit"), []permission.ZitadelQuestionOption{permission.WithObject(permission.ZitadelObjectRef{ID: "1"})}},
			"object id":        {permission.Action("edit"), []permission.ZitadelQuestionOption{permission.WithObject(permission.ZitadelObjectRef{Type: "order"})}},
			"object of a role": {permission.Role("admin"), []permission.ZitadelQuestionOption{permission.WithObject(permission.ZitadelObjectRef{Type: "order", ID: "1"})}},
		} {
			if _, err := guards.Permission(c.subject, c.options...); !errors.Is(err, failure.CodeConfigInvalid) {
				t.Error(name, err)
			}
		}
	})
}

// hosted are the parts of the hosted mode. The server answers each probe with
// the status, and with a user of the project on 200.
func hosted(t *testing.T, status int) guard.ZitadelGuardParts {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"session_id":"s","project_id":"abc","user_id":"ada"}`)
	}))
	t.Cleanup(server.Close)
	secret, _ := credential.NewSecret("x")
	source, err := session.NewHosted("abc", secret, server.Client(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	address, _ := url.Parse(server.URL)
	return guard.ZitadelGuardParts{
		Sessions: session.NewSessions(source.ForServer(address, false), nil, time.Now, nil),
		Dialect:  dialect.NewV4(), LoginPath: "/login",
	}
}

func decide(g guard.ZitadelGuard, method, target string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	r.Header.Set("Accept", "text/html")
	r.AddCookie(&http.Cookie{Name: "__Host-zitadel_session_abc", Value: "tok"})
	w := httptest.NewRecorder()
	g.Decide(r).Write(w, r)
	return w
}

func TestAHostedUserPassesTheLoginGuard(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequest(http.MethodGet, "/a", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-zitadel_session_abc", Value: "tok"})
	p, ok := guard.NewGuards(hosted(t, http.StatusOK)).Login().Decide(r).Principal()
	if !ok || p.ID() != "ada" {
		t.Fatal(p.ID(), ok)
	}
}

func TestAHostedGuardSendsToTheLoginPage(t *testing.T) {
	t.Parallel()
	parts := hosted(t, http.StatusUnauthorized)
	parts.SignIn = config.ZitadelSignInOptions{TeamID: "acme"}
	w := decide(guard.NewGuards(parts).Login(), http.MethodGet, "/reports?tab=open")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/login?next=%2Freports%3Ftab%3Dopen&team_id=acme" {
		t.Fatal(w.Code, w.Header())
	}
	// The refused cookie is cleared, and no cache keeps that answer.
	if c := w.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Header())
	}
}

func signedOutRequest(g guard.ZitadelGuard, header http.Header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/reports", nil)
	maps.Copy(r.Header, header)
	w := httptest.NewRecorder()
	g.Decide(r).Write(w, r)
	return w
}

func TestARoleAndPermissionGuardsRedirectOnlyABrowserPage(t *testing.T) {
	t.Parallel()
	browser := http.Header{"Accept": {"text/html,application/xhtml+xml;q=0.9"}}
	role := func(t *testing.T) guard.ZitadelGuard {
		t.Helper()
		g, err := guard.NewGuards(hosted(t, http.StatusUnauthorized)).Role("admin", guard.InTeam("acme"))
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	scope := func(t *testing.T) guard.ZitadelGuard {
		t.Helper()
		g, err := guard.NewGuards(hosted(t, http.StatusUnauthorized)).Permission(permission.Scope("orders:read"))
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	step := func(t *testing.T) guard.ZitadelGuard {
		t.Helper()
		parts := hosted(t, http.StatusUnauthorized)
		parts.Clock = time.Now
		g, err := guard.NewGuards(parts).StepUp(authorize.ZitadelAssurance{MFA: true})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	actor := func(t *testing.T) guard.ZitadelGuard {
		t.Helper()
		return guard.NewGuards(hosted(t, http.StatusUnauthorized)).Actor(nil)
	}
	login := func(t *testing.T) guard.ZitadelGuard {
		t.Helper()
		return guard.NewGuards(hosted(t, http.StatusUnauthorized)).Login()
	}
	chained := func(t *testing.T) guard.ZitadelGuard {
		t.Helper()
		g, err := guard.All(login(t), role(t))
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	for guardName, build := range map[string]func(*testing.T) guard.ZitadelGuard{"role": role, "scope": scope, "step up": step, "actor": actor, "login": login, "login before role": chained} {
		for name, c := range map[string]struct {
			header   http.Header
			status   int
			location bool
		}{
			"browser page":        {browser, http.StatusFound, true},
			"browser with q":      {http.Header{"Accept": {"application/json;q=0.5, text/html;q=0.9"}}, http.StatusFound, true},
			"api request":         {http.Header{"Accept": {"application/json"}}, http.StatusUnauthorized, false},
			"no accept header":    {http.Header{}, http.StatusUnauthorized, false},
			"bearer page":         {http.Header{"Accept": {"text/html"}, "Authorization": {"Bearer tok"}}, http.StatusUnauthorized, false},
			"bearer api request":  {http.Header{"Accept": {"application/json"}, "Authorization": {"Bearer tok"}}, http.StatusUnauthorized, false},
			"dpop page":           {http.Header{"Accept": {"text/html"}, "Authorization": {"DPoP tok"}}, http.StatusUnauthorized, false},
			"empty auth, browser": {http.Header{"Accept": {"text/html"}, "Authorization": {}}, http.StatusFound, true},
		} {
			w := signedOutRequest(build(t), c.header)
			if w.Code != c.status || (w.Header().Get("Location") != "") != c.location {
				t.Error(guardName, name, w.Code, w.Header())
			}
			if c.status == http.StatusUnauthorized && !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Bearer") {
				t.Error(guardName, name, w.Header())
			}
		}
	}
}

func TestARoleGuardRefusesAPostWithoutRedirecting(t *testing.T) {
	t.Parallel()
	g, err := guard.NewGuards(hosted(t, http.StatusUnauthorized)).Role("admin", guard.InTeam("acme"))
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/reports", nil)
	r.Header.Set("Accept", "text/html")
	w := httptest.NewRecorder()
	g.Decide(r).Write(w, r)
	if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") == "" {
		t.Fatal(w.Code, w.Header())
	}
}

func TestALoginGuardRefusesAnAPICaller(t *testing.T) {
	t.Parallel()
	g := guard.NewGuards(hosted(t, http.StatusUnauthorized)).Login()
	bearer := http.Header{"Accept": {"application/json"}, "Authorization": {"Bearer tok"}}
	if w := signedOutRequest(g, bearer); w.Code != http.StatusUnauthorized || w.Header().Get("Location") != "" {
		t.Fatal(w.Code, w.Header())
	}
}

func TestAGuardCanHaveItsOwnSignInOptions(t *testing.T) {
	t.Parallel()
	g, err := guard.NewGuards(hosted(t, http.StatusUnauthorized)).
		LoginWithSignIn(config.ZitadelSignInOptions{FlowPurpose: "reauth"})
	if err != nil {
		t.Fatal(err)
	}
	if w := decide(g, http.MethodGet, "/a"); w.Header().Get("Location") != "/login?flow_purpose=reauth&next=%2Fa" {
		t.Fatal(w.Header())
	}
}

func TestAHostedGuardRefusesAWrite(t *testing.T) {
	t.Parallel()
	if w := decide(guard.NewGuards(hosted(t, http.StatusUnauthorized)).Login(), http.MethodPost, "/a"); w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code)
	}
}

func TestALoginPageBehindItsGuardIsAnError(t *testing.T) {
	t.Parallel()
	if w := decide(guard.NewGuards(hosted(t, http.StatusUnauthorized)).Login(), http.MethodGet, "/login/"); w.Code != http.StatusInternalServerError {
		t.Fatal(w.Code, w.Header())
	}
}

func TestAHostedGuardAnswers503WithoutAVerdict(t *testing.T) {
	t.Parallel()
	w := decide(guard.NewGuards(hosted(t, http.StatusInternalServerError)).Login(), http.MethodGet, "/a")
	if w.Code != http.StatusServiceUnavailable || len(w.Result().Cookies()) != 0 {
		t.Fatal(w.Code, w.Header())
	}
}

func TestSignedOutGuard(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status, code int
		target, to   string
	}{
		"signed in":     {200, http.StatusFound, "/login", "/home"},
		"signed out":    {401, http.StatusOK, "/login", ""},
		"undecided":     {500, http.StatusOK, "/login", ""},
		"flow":          {200, http.StatusOK, "/login?flow=1", ""},
		"auth request":  {200, http.StatusOK, "/login?auth_request=1", ""},
		"reauth":        {200, http.StatusOK, "/login?flow_purpose=reauth", ""},
		"another login": {200, http.StatusFound, "/login?flow_purpose=login", "/home"},
		"own target":    {200, http.StatusInternalServerError, "/home/", ""},
	} {
		g, err := guard.NewGuards(hosted(t, c.status)).SignedOut("/home")
		if err != nil {
			t.Fatal(err)
		}
		w := decide(g, http.MethodGet, c.target)
		if w.Code != c.code || w.Header().Get("Location") != c.to {
			t.Error(name, w.Code, w.Header())
		}
	}
}

func TestAVisitorOfTheSignedOutPageHasNoCaller(t *testing.T) {
	t.Parallel()
	for name, status := range map[string]int{"signed out": 401, "undecided": 500} {
		g, err := guard.NewGuards(hosted(t, status)).SignedOut("/home")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/login", nil)
		r.AddCookie(&http.Cookie{Name: "__Host-zitadel_session_abc", Value: "tok"})
		reached := false
		guard.Middleware(g)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			reached = true
			if p, ok := guard.PrincipalFrom(r.Context()); ok {
				t.Error(name, p)
			}
			if s, ok := session.From(r.Context()); ok {
				t.Error(name, s)
			}
		})).ServeHTTP(httptest.NewRecorder(), r)
		if !reached {
			t.Error(name, "did not pass")
		}
	}
}

func TestASignedOutGuardNeedsALocalTarget(t *testing.T) {
	t.Parallel()
	if _, err := guard.NewGuards(hosted(t, 200)).SignedOut("//evil.example"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestARejectGuardChecksProofs(t *testing.T) {
	t.Parallel()
	const api = "https://orders.example.com"
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(private, jose.ES256, "")
	if err != nil {
		t.Fatal(err)
	}
	sender, err := proof.NewDPoPSender(signer, nil)
	if err != nil {
		t.Fatal(err)
	}
	replay := proof.NewReplayGuard(port.NewMemoryCache(time.Now, 100))
	checker, err := proof.NewDPoPChecker(replay, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	claims := jose.ZitadelClaims{"sub": "ada", "auth_time": float64(1_700_000_000), "cnf": map[string]any{"jkt": string(sender.Thumbprint())}}
	verifier := claimed{claims: claims}
	expect := guard.WithExpectation(dialect.ZitadelExpectation{Issuer: "https://id.example.com", Audiences: []identifier.ZitadelAudience{api}})
	plain, err := guard.NewReject(verifier, expect)
	if err != nil {
		t.Fatal(err)
	}
	proven, err := guard.NewReject(verifier, expect, guard.WithProofs(api, checker))
	if err != nil {
		t.Fatal(err)
	}
	signed := func() *http.Request {
		access, _ := credential.NewAccessToken("at")
		out, err := sender.Prove(httptest.NewRequest(http.MethodGet, api+"/orders", nil), &access, "")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/orders", nil)
		r.Header = out.Header
		return r
	}
	bearer := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/orders", nil)
		r.Header.Set("Authorization", "Bearer at")
		return r
	}
	for name, c := range map[string]struct {
		g      guard.ZitadelGuard
		r      *http.Request
		status int
		says   string
	}{
		"a proven token":                  {proven, signed(), 299, ""},
		"a bound token as bearer":         {proven, bearer(), 401, `DPoP error="invalid_token"`},
		"a bound bearer token, no proofs": {plain, bearer(), 401, `Bearer error="invalid_token"`},
		"DPoP without a checker":          {plain, signed(), 401, `Bearer error="invalid_token"`},
		"no token":                        {proven, get(), 401, "DPoP algs="},
	} {
		w := serve(c.g, c.r)
		if w.Code != c.status || !strings.Contains(w.Header().Get("WWW-Authenticate"), c.says) {
			t.Error(name, w.Code, w.Header())
		}
	}
	t.Run("all checks a proof once and every guard runs", func(t *testing.T) {
		t.Parallel()
		role, err := guard.NewRole(proven, "admin")
		if err != nil {
			t.Fatal(err)
		}
		services, err := guard.NewReject(verifier, expect, guard.WithCallers(dialect.ServiceKind()))
		if err != nil {
			t.Fatal(err)
		}
		for name, c := range map[string]struct {
			second guard.ZitadelGuard
			status int
		}{
			"the same proof":         {guard.NewActor(proven, nil), 299},
			"a role":                 {guard.NewActor(role, nil), 403},
			"another kind of caller": {guard.NewActor(services, nil), 403},
		} {
			all, err := guard.All(proven, c.second)
			if err != nil {
				t.Fatal(err)
			}
			if w := serve(all, signed()); w.Code != c.status {
				t.Error(name, w.Code, w.Header())
			}
		}
		// The proofs of another guard are checked too, whatever an earlier one
		// checked.
		either, err := proof.NewDPoPChecker(replay, time.Now, proof.WithAllowBearer())
		if err != nil {
			t.Fatal(err)
		}
		lenient, err := guard.NewReject(claimed{claims: jose.ZitadelClaims{"sub": "ada", "auth_time": float64(1_700_000_000)}}, expect, guard.WithProofs(api, either))
		if err != nil {
			t.Fatal(err)
		}
		strict, err := guard.NewReject(claimed{claims: jose.ZitadelClaims{"sub": "ada", "auth_time": float64(1_700_000_000)}}, expect, guard.WithProofs(api, checker))
		if err != nil {
			t.Fatal(err)
		}
		mixed, _ := guard.All(lenient, guard.NewActor(strict, nil))
		if w := serve(mixed, bearer()); w.Code != http.StatusUnauthorized {
			t.Error("the proofs of the second guard", w.Code)
		}
		// A guard that asks for a proof checks it when no earlier one did.
		// A guard without proofs refuses a token that is bound to a key.
		unproven, _ := guard.All(adding{"X-A", "b"}, guard.NewActor(proven, nil))
		if w := serve(unproven, bearer()); w.Code != http.StatusUnauthorized {
			t.Error("bound token as bearer", w.Code)
		}
	})
	t.Run("answers 429 to a user with too many unexpired proofs", func(t *testing.T) {
		t.Parallel()
		one, err := proof.NewDPoPChecker(proof.NewReplayGuard(port.NewMemoryCache(time.Now, 100)), time.Now,
			proof.WithMaxProofsPerUser(1))
		if err != nil {
			t.Fatal(err)
		}
		limited, err := guard.NewReject(verifier, expect, guard.WithProofs(api, one))
		if err != nil {
			t.Fatal(err)
		}
		serve(limited, signed())
		w := serve(limited, signed())
		if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "5" || w.Header().Get("WWW-Authenticate") != "" {
			t.Error(w.Code, w.Header())
		}
	})
	for name, opts := range map[string][]guard.ZitadelGuardOption{
		"no expectation": {guard.WithProofs(api, checker)},
		"plain http":     {expect, guard.WithProofs("http://orders.example.com", checker)},
		"no checker":     {expect, guard.WithProofs(api)},
		"a nil checker":  {expect, guard.WithProofs(api, nil)},
	} {
		if _, err := guard.NewReject(verifier, opts...); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
}

// claimed accepts every token with the claims.
type claimed struct{ claims jose.ZitadelClaims }

func (c claimed) Verify(_ context.Context, token credential.ZitadelAccessToken, _ dialect.ZitadelExpectation) (dialect.ZitadelPrincipal, error) {
	return dialect.NewV4().Principal(c.claims, token)
}

type passing struct{}

func (passing) Decide(*http.Request) guard.ZitadelGuardResult {
	return guard.Proceed(dialect.ZitadelPrincipal{}, nil)
}

type adding struct{ name, value string }

func (a adding) Decide(*http.Request) guard.ZitadelGuardResult {
	return guard.Proceed(dialect.ZitadelPrincipal{}, nil).WithHeaders(http.Header{a.name: {a.value}})
}

func TestALoginDoesNotReuseAServiceCaller(t *testing.T) {
	t.Parallel()
	const api = "https://orders.example.com"
	expect := guard.WithExpectation(dialect.ZitadelExpectation{Issuer: "https://id.example.com", Audiences: []identifier.ZitadelAudience{api}})
	services, err := guard.NewReject(claimed{claims: jose.ZitadelClaims{"sub": "svc"}}, expect, guard.WithCallers(dialect.ServiceKind()))
	if err != nil {
		t.Fatal(err)
	}
	all, err := guard.All(services, guard.NewLogin(parts()))
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/orders", nil)
	r.Header.Set("Authorization", "Bearer at")
	if w := serve(all, r); w.Code == 299 {
		t.Error("a service caller passed the login", w.Code)
	}
}

func TestAllKeepsTheHeadersOfEveryGuard(t *testing.T) {
	t.Parallel()
	all, err := guard.All(adding{"Dpop-Nonce", "n"}, adding{"X-Other", "o"})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	all.Decide(r).Write(w, r)
	if w.Header().Get("DPoP-Nonce") != "n" || w.Header().Get("X-Other") != "o" {
		t.Fatal(w.Header())
	}
}

// Login, step-up, actor and signed-out guards take no options, so their types
// refuse the rest.
func TestGuardOptionsThatTheGuardDoesNotUseAreRefused(t *testing.T) {
	t.Parallel()
	p := parts()
	guards := guard.NewGuards(p)
	team := guard.InTeam("acme")
	callers := guard.WithCallers(dialect.UserKind())
	expect := guard.WithExpectation(dialect.ZitadelExpectation{Issuer: "https://id.example.com", Audiences: []identifier.ZitadelAudience{"api"}})
	proofs := guard.WithProofs("https://api.example.com")
	role := func(o guard.ZitadelGuardOption) error { _, err := guards.Role("admin", o); return err }
	reject := func(o guard.ZitadelGuardOption) error { _, err := guards.Reject(o); return err }
	for name, c := range map[string]struct {
		field string
		err   func() error
	}{
		"sign-in options outside the hosted mode": {"signIn", func() error {
			_, err := guards.LoginWithSignIn(config.ZitadelSignInOptions{FlowPurpose: "reauth"})
			return err
		}},
		"a team on reject":         {"team", func() error { return reject(team) }},
		"callers on a role":        {"callers", func() error { return role(callers) }},
		"an expectation on a role": {"expectation", func() error { return role(expect) }},
		"proofs on a role":         {"proofs", func() error { return role(proofs) }},
		"a team on a scope": {"team", func() error {
			_, err := guards.Permission(permission.Scope("orders"), permission.WithTeam("acme"))
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var refused *failure.ZitadelAuthError
			if err := c.err(); !errors.As(err, &refused) || refused.Code != failure.CodeConfigInvalid || refused.Field != c.field {
				t.Fatal(err)
			}
		})
	}
}

// mixed is an application, one of its APIs that knows the token "at" as the
// given caller, and a request with that token next to the session of an admin.
func mixed(t *testing.T, stored testkit.ZitadelFakeUser, claims map[string]any) (*auth.ZitadelAuth, guard.ZitadelGuard, func() *http.Request) {
	t.Helper()
	session := testkit.NewFakeUser("bob", testkit.WithTeam("acme")).Session()
	for name, value := range claims {
		session.Claims[name] = value
		if name == "amr" {
			session.AMR = []string{"mfa"}
		}
	}
	bob, err := session.Principal(dialect.NewV4())
	if err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config(), auth.WithTokenVerifier(accepting{bob}))
	if err != nil {
		t.Fatal(err)
	}
	api, err := a.Resource("https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	return a, api.Guard(), func() *http.Request { return withBearer(stored.Request(http.MethodGet, "/")) }
}

func TestAChainChecksTheCallerItReturns(t *testing.T) {
	t.Parallel()
	admin := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	strong := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin"), testkit.WithMFA())
	mfa := authorize.ZitadelAssurance{MFA: true}
	chain := func(t *testing.T, guards ...guard.ZitadelGuard) guard.ZitadelGuard {
		t.Helper()
		all, err := guard.All(guards...)
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	status := func(t *testing.T, g guard.ZitadelGuard, r *http.Request, want int) {
		t.Helper()
		if w := serve(g, r); w.Code != want {
			t.Error(w.Code)
		}
	}
	t.Run("refuses a token without the role next to the session of an admin", func(t *testing.T) {
		t.Parallel()
		a, resource, request := mixed(t, admin, nil)
		role, err := a.Guards().Role("admin")
		if err != nil {
			t.Fatal(err)
		}
		status(t, chain(t, resource, role), request(), http.StatusForbidden)
	})
	t.Run("refuses step-up on the token caller next to a stronger session", func(t *testing.T) {
		t.Parallel()
		a, resource, request := mixed(t, strong, nil)
		stepUp, err := a.Guards().StepUp(mfa)
		if err != nil {
			t.Fatal(err)
		}
		status(t, chain(t, resource, stepUp), request(), http.StatusUnauthorized)
	})
	t.Run("refuses an actor token next to the session of a caller without an actor", func(t *testing.T) {
		t.Parallel()
		a, resource, request := mixed(t, admin, map[string]any{"act": map[string]any{"sub": "eve"}})
		status(t, chain(t, resource, a.Guards().Actor(nil)), request(), http.StatusForbidden)
	})
	t.Run("checks the token caller next to a weaker session", func(t *testing.T) {
		t.Parallel()
		a, resource, request := mixed(t, admin, map[string]any{"amr": []any{"mfa"}})
		stepUp, err := a.Guards().StepUp(mfa)
		if err != nil {
			t.Fatal(err)
		}
		result := chain(t, resource, stepUp).Decide(request())
		if p, ok := result.Principal(); !ok || p.ID() != "bob" {
			t.Error(result.Code(), p)
		}
	})
	t.Run("refuses a resource guard that finds another caller than the session", func(t *testing.T) {
		t.Parallel()
		a, resource, request := mixed(t, admin, nil)
		status(t, chain(t, a.Guards().Login(), resource), request(), http.StatusUnauthorized)
	})
	t.Run("does not pass the role of another instance on the token caller", func(t *testing.T) {
		t.Parallel()
		_, resource, request := mixed(t, admin, nil)
		other, _, _ := mixed(t, admin, nil)
		role, err := other.Guards().Role("admin")
		if err != nil {
			t.Fatal(err)
		}
		status(t, chain(t, resource, role), request(), http.StatusUnauthorized)
	})
	t.Run("refuses stacked guards that find different callers", func(t *testing.T) {
		t.Parallel()
		a, resource, request := mixed(t, admin, nil)
		role, err := a.Guards().Role("admin")
		if err != nil {
			t.Fatal(err)
		}
		ran := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(299) })
		w := httptest.NewRecorder()
		guard.Middleware(resource)(guard.Middleware(role)(ran)).ServeHTTP(w, request())
		if w.Code != http.StatusUnauthorized {
			t.Error(w.Code)
		}
	})
}
