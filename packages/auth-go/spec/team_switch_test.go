package authspec_test

import (
	"errors"
	"net/http"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/session"
)

func TestNeedsANewLoginForAnotherTeam(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	a.mux.Handle("/switch", guard.Middleware(a.auth.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		if _, err := a.auth.Sessions().SwitchTeam(r.Context(), s, "other"); !errors.Is(err, auth.ErrLoginRequired) {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})))
	a.get(t, "/orders")
	if res, _ := a.get(t, "/switch"); res.StatusCode != http.StatusOK {
		t.Fatal(res.StatusCode)
	}
}

func TestTheTeamOfTheSessionNeedsNoNewLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/switch", guard.Middleware(a.auth.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		if _, err := a.auth.Sessions().SwitchTeam(r.Context(), s, "acme"); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})))
	if res, body := a.get(t, "/switch"); res.StatusCode != http.StatusOK {
		t.Fatal(res.StatusCode, body)
	}
}
