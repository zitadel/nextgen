package authspec_test

import (
	"net/http"
	"testing"

	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/permission"
)

func TestTheRolesOfATokenAnswerQuestions(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/can", guard.Middleware(a.auth.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := guard.PrincipalFrom(r.Context())
		admin, err := a.auth.Can(r.Context(), p, permission.Role("admin"))
		owner, other := a.auth.Can(r.Context(), p, permission.Role("owner"))
		if err != nil || other != nil || !admin.Allowed || owner.Allowed {
			http.Error(w, "wrong answer", http.StatusInternalServerError)
		}
	})))
	if res, body := a.get(t, "/can"); res.StatusCode != http.StatusOK {
		t.Fatal(res.StatusCode, body)
	}
}

func TestAnActionWithoutADecisionPointIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/can", guard.Middleware(a.auth.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := guard.PrincipalFrom(r.Context())
		if got, err := a.auth.Can(r.Context(), p, permission.Action("read")); err == nil || got.Allowed {
			http.Error(w, "allowed", http.StatusInternalServerError)
		}
	})))
	if res, body := a.get(t, "/can"); res.StatusCode != http.StatusOK {
		t.Fatal(res.StatusCode, body)
	}
}
