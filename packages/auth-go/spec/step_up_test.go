package authspec_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/login"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/guard"
)

type pageLoads struct{}

func (pageLoads) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Accept", "text/html")
	return http.DefaultTransport.RoundTrip(r)
}

func TestARiskyActionAsksForAStrongerLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.browser.Transport = pageLoads{}
	stepUp, err := a.auth.Guards().StepUp(authorize.ZitadelAssurance{MFA: true})
	if err != nil {
		t.Fatal(err)
	}
	a.get(t, "/auth/login")
	a.mux.Handle("/pay", guard.Middleware(stepUp)(whoami))
	a.browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, _ := a.get(t, "/pay")
	if res.StatusCode != http.StatusFound || !strings.Contains(res.Header.Get("Location"), "acr_values=mfa") {
		t.Fatal(res.StatusCode, res.Header.Get("Location"))
	}
}

func TestRefusesAPasswordLoginWhereTwoFactorsAreAsked(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		redirect, err := a.auth.Login().Start(r.Context(), login.ZitadelLoginStartOptions{Assurance: authorize.ZitadelAssurance{MFA: true}})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for _, cookie := range redirect.Cookies {
			http.SetCookie(w, cookie)
		}
		http.Redirect(w, r, redirect.Location.String(), http.StatusFound)
	})
	if res, _ := a.get(t, "/start"); res.StatusCode < http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
}

func TestLetsAFreshEnoughLoginIn(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.browser.Transport = pageLoads{}
	stepUp, err := a.auth.Guards().StepUp(authorize.ZitadelAssurance{MaxAge: 10 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/safe", guard.Middleware(stepUp)(whoami))
	if res, body := a.get(t, "/safe"); res.StatusCode != http.StatusOK {
		t.Fatal(res.StatusCode, body)
	}
}
