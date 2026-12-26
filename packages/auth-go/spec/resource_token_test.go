package authspec_test

import (
	"errors"
	"go.zitadel.com/auth"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"io"
	"net/http"
	"net/url"
	"testing"

	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/session"
)

const billing = "https://billing.example.com"

// billed logs in with a request for the billing API and then asks /token for a
// token of the resource, and again with the session that the first call gave.
func billed(t *testing.T, issuer string, resource identifier.ZitadelResourceURL) (app, *faults, *http.Response, string) {
	t.Helper()
	f := &faults{}
	a := newApp(t, issuer, f.option())
	a.mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		redirect, err := a.auth.Login().Start(r.Context(), login.ZitadelLoginStartOptions{
			ReturnTo: "/token", Resources: []identifier.ZitadelResourceURL{billing}, Previous: r.Cookies(),
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for _, cookie := range redirect.Cookies {
			http.SetCookie(w, cookie)
		}
		http.Redirect(w, r, redirect.Location.String(), http.StatusFound)
	})
	a.mux.Handle("/token", guard.Middleware(a.auth.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		next, err := a.auth.Tokens().AccessTokenFor(r.Context(), s, resource)
		if err == nil {
			next, err = a.auth.Tokens().AccessTokenFor(r.Context(), next, resource)
		}
		if err != nil {
			_, _ = io.WriteString(w, string(failure.CodeOf(err)))
			return
		}
		if got, err := next.AccessTokenFor(resource); err == nil && !got.IsZero() {
			_, _ = io.WriteString(w, "token")
		}
	})))
	res, body := a.get(t, "/start")
	return a, f, res, body
}

func TestALoginGetsATokenForAnotherAPIOnce(t *testing.T) {
	t.Parallel()
	if _, f, res, body := billed(t, "plain", billing); body != "token" || f.renewals.Load() != 1 {
		t.Fatal(res.StatusCode, body, f.renewals.Load())
	}
}

func TestATokenForAnAPIThatTheLoginDidNotAskForIsRefused(t *testing.T) {
	t.Parallel()
	if _, f, res, body := billed(t, "plain", "https://payroll.example.com"); body != "config_invalid" || f.renewals.Load() != 0 {
		t.Fatal(res.StatusCode, body, f.renewals.Load())
	}
}

// This issuer of the mock server names only the orders API in "aud".
func TestATokenWithAnotherAudienceIsRefused(t *testing.T) {
	t.Parallel()
	if _, _, res, body := billed(t, "zitadel", billing); body != "token_invalid" {
		t.Fatal(res.StatusCode, body)
	}
}

// A nextgen server grants the API of a login only, and refuses another one with
// invalid_target.
func TestAResourceWithoutAGrantStartsALoginForIt(t *testing.T) {
	t.Parallel()
	f := &faults{code: "invalid_target"}
	a := newApp(t, "plain", f.option(), auth.WithDialect(dialect.NewV5()))
	var login *url.URL
	a.mux.Handle("/token", guard.Middleware(a.auth.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		f.refuse.Store(true)
		_, err := a.auth.Tokens().AccessTokenFor(r.Context(), s.WithResourceTokens(billing, grant.ZitadelTokenSet{}), billing)
		if refused, ok := errors.AsType[*auth.ZitadelAuthError](err); ok && errors.Is(err, auth.ErrLoginRequired) {
			login = refused.LoginURL
		}
	})))
	a.get(t, "/token")
	if login == nil {
		t.Fatal("no login address")
	}
	res := a.send(t, http.MethodGet, login.String(), nil)
	to, err := res.Location()
	if err != nil || to.Query().Get("resource") != billing {
		t.Fatal(res.StatusCode, to, err)
	}
}
