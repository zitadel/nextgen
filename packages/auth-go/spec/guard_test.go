package authspec_test

import (
	"net/http"
	"strings"
	"testing"

	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
)

func TestAcceptsTheTokenOfTheLoginAndRefusesOthers(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	login, _ := a.get(t, "/orders")
	token := login.Header.Get("X-Token")
	for name, c := range map[string]struct {
		opts   []resource.ZitadelResourceOption
		token  string
		status int
	}{
		"local": {nil, token, http.StatusNoContent},
		// The mock answers introspection without the claims of the login, so its
		// user counts as a service there.
		"introspection": {[]resource.ZitadelResourceOption{resource.WithIntrospection(),
			resource.WithCallers(dialect.ServiceKind())}, token, http.StatusNoContent},
		"role":         {[]resource.ZitadelResourceOption{resource.WithRoles("admin")}, token, http.StatusNoContent},
		"missing role": {[]resource.ZitadelResourceOption{resource.WithRoles("owner")}, token, http.StatusForbidden},
		"broken":       {nil, token + "x", http.StatusUnauthorized},
		"none":         {nil, "", http.StatusUnauthorized},
	} {
		protected, err := a.auth.Resource(api, c.opts...)
		if err != nil {
			t.Fatal(err)
		}
		handler := guard.Middleware(protected.Guard())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		a.mux.Handle("/api/"+strings.ReplaceAll(name, " ", "-"), handler)
		r, _ := http.NewRequest(http.MethodGet, a.url+"/api/"+strings.ReplaceAll(name, " ", "-"), nil)
		if c.token != "" {
			r.Header.Set("Authorization", "Bearer "+c.token)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != c.status {
			t.Error(name, res.StatusCode, res.Header.Get("WWW-Authenticate"))
		}
	}
}

func TestRefusesAServiceWhereOnlyUsersMayCall(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	login, _ := a.get(t, "/orders")
	protected, err := a.auth.Resource(api, resource.WithIntrospection(), resource.WithCallers(dialect.UserKind()))
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/users-only", guard.Middleware(protected.Guard())(whoami))
	r, _ := http.NewRequest(http.MethodGet, a.url+"/users-only", nil)
	r.Header.Set("Authorization", "Bearer "+login.Header.Get("X-Token"))
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatal(res.StatusCode)
	}
}

func TestNamesTheScopeThatIsMissing(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource(api, resource.WithCallers(dialect.UserKind(), dialect.ServiceKind()),
		resource.WithScopes(identifier.ZitadelScope("orders:write")))
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/api", guard.Middleware(protected.Guard())(whoami))
	r, _ := http.NewRequest(http.MethodGet, a.url+"/api", nil)
	r.Header.Set("Authorization", "Bearer "+serviceToken(t, a).Reveal())
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden || !strings.Contains(res.Header.Get("WWW-Authenticate"), `scope="orders:write"`) {
		t.Fatal(res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
}

func TestStartsNoLoginAtAnAPIGuard(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource(api)
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/api", guard.Middleware(protected.Guard())(whoami))
	res := a.send(t, http.MethodGet, "/api", nil)
	if res.Header.Get("Location") != "" || res.StatusCode != http.StatusUnauthorized {
		t.Fatal(res.StatusCode, res.Header.Get("Location"))
	}
}
