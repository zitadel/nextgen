package authspec_test

import (
	"io"
	"net/http"
	"testing"

	"go.zitadel.com/auth/session"
)

func TestGivesTheSessionToTheApplication(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	sessions, err := a.auth.SessionMiddleware()
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/who", sessions.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		_, _ = io.WriteString(w, "user="+string(s.UserID))
	})))
	_, before := a.get(t, "/who")
	a.get(t, "/auth/login")
	_, after := a.get(t, "/who")
	if before != "user=" || after != "user=ada" {
		t.Fatal(before, after)
	}
}

func TestTheMiddlewareTreatsAChangedCookieAsAGuest(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	sessions, err := a.auth.SessionMiddleware()
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/who", sessions.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		_, _ = io.WriteString(w, "user="+string(s.UserID))
	})))
	a.get(t, "/auth/login")
	for _, c := range a.cookies(t) {
		c.Value = "x" + c.Value
		a.mux.HandleFunc("/forge/"+c.Name, func(w http.ResponseWriter, _ *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: c.Name, Value: c.Value, Path: "/"})
		})
		a.get(t, "/forge/"+c.Name)
	}
	if _, body := a.get(t, "/who"); body != "user=" {
		t.Fatal(body)
	}
}

func TestReachesTheHandlerAsAGuest(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	sessions, err := a.auth.SessionMiddleware()
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/who", sessions.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		_, _ = io.WriteString(w, "user="+string(s.UserID))
	})))
	if _, body := a.get(t, "/who"); body != "user=" {
		t.Fatal(body)
	}
}
