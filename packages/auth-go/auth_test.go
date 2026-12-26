package auth_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

// serve starts an application whose redirect address is its own.
func serve(t *testing.T, opts ...auth.ZitadelOption) (*httptest.Server, *testkit.ZitadelFakeIssuer, *auth.ZitadelAuth) {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	cfg := issuer.Config()
	cfg.RedirectURL = server.URL + "/auth/callback"
	a, err := auth.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/auth/", a.Routes())
	mux.Handle("/orders", guard.Middleware(a.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		_, _ = io.WriteString(w, "orders of "+string(s.UserID))
	})))
	return server, issuer, a
}

func browser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

func read(t *testing.T, res *http.Response, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return string(body)
}

func TestLoginAndLogoutThroughTheRoutes(t *testing.T) {
	t.Parallel()
	server, issuer, _ := serve(t)
	client := browser(t)
	res, err := client.Get(server.URL + "/orders")
	if got := read(t, res, err); got != "orders of ada" {
		t.Fatal(res.StatusCode, got)
	}
	// The issuer of the test has no end_session page, so stop at the redirect.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err = client.PostForm(server.URL+"/auth/logout", url.Values{})
	read(t, res, err)
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil || location.Path != "/end_session" || len(issuer.Revoked()) == 0 {
		t.Fatal(res.StatusCode, location, err)
	}
	res, err = client.Get(server.URL + "/auth/logout/callback?state=" + url.QueryEscape(location.Query().Get("state")))
	read(t, res, err)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatal(res.StatusCode)
	}
	res, err = client.Get(server.URL + "/orders")
	read(t, res, err)
	if res.StatusCode != http.StatusFound {
		t.Fatal("still logged in", res.StatusCode)
	}
}

func TestCrossSiteLogoutIsRefused(t *testing.T) {
	t.Parallel()
	server, _, _ := serve(t)
	r, _ := http.NewRequest(http.MethodPost, server.URL+"/auth/logout", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := http.DefaultClient.Do(r)
	read(t, res, err)
	if res.StatusCode != http.StatusForbidden {
		t.Fatal(res.StatusCode)
	}
}

func TestProtectedAPI(t *testing.T) {
	t.Parallel()
	_, issuer, a := serve(t)
	if err := a.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	api, err := a.Resource("https://orders.example.com")
	if err != nil {
		t.Fatal(err)
	}
	user := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	token, _ := credential.NewAccessToken(issuer.Token(user, "https://orders.example.com"))
	p, err := api.Verify(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := a.Can(t.Context(), p, permission.Role("admin")); err != nil || !got.Allowed {
		t.Fatal(got, err)
	}
	if got, err := a.CanAll(t.Context(), p, permission.Action("view"), []permission.ZitadelObjectRef{{Type: "d", ID: "1"}}); err == nil || got[0].Allowed {
		t.Fatal("no decider", got)
	}
	stepUp, err := a.Guards().StepUp(authorize.ZitadelAssurance{MFA: true})
	if err != nil || stepUp == nil {
		t.Fatal(err)
	}
	if err := a.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestConfiguration(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("x")
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	with := func(change func(*config.ZitadelAuthConfig)) config.ZitadelAuthConfig {
		c := base
		change(&c)
		return c
	}
	for name, c := range map[string]struct {
		cfg  config.ZitadelAuthConfig
		opts []auth.ZitadelOption
	}{
		"issuer": {config.ZitadelAuthConfig{ClientID: "app"}, nil},
		"two credentials": {with(func(c *config.ZitadelAuthConfig) { c.ClientSecret = secret }),
			[]auth.ZitadelOption{auth.WithCredential(credential.NewPublicCredential())}},
		"redirect": {with(func(c *config.ZitadelAuthConfig) { c.RedirectURL = "http://app.example.com/cb" }), nil},
	} {
		if _, err := auth.New(c.cfg, c.opts...); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(name, err)
		}
	}
	// New makes no network call, and web login is not needed for an API.
	a, err := auth.New(base)
	if err != nil || a.Sessions() != nil || a.DefaultGuard() == nil {
		t.Fatal(err)
	}
	if _, err := a.SessionMiddleware(); !errors.Is(err, auth.ErrConfigInvalid) {
		t.Fatal(err)
	}
}

func TestDecoratorRunsAfterAllOptions(t *testing.T) {
	t.Parallel()
	var seen auth.ZitadelParts
	_, _, _ = serve(t, auth.WithDecorator(func(p auth.ZitadelParts) auth.ZitadelParts {
		seen = p
		return p
	}), auth.WithDecider(nil))
	if seen.SessionSource == nil || seen.Credential == nil || seen.Dialect == nil {
		t.Fatal("parts not resolved")
	}
}
