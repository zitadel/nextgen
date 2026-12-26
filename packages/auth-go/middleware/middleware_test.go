package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/middleware"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

func TestSessionMiddleware(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	sealer, _ := credential.NewSealer([]credential.ZitadelSecret{secret})
	source, err := session.NewCookie(sealer, config.ZitadelLifetime{Idle: time.Hour, Max: time.Hour}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	cookies, _ := source.Save(t.Context(), testkit.NewFakeUser("ada").Session())
	h := middleware.NewSessionMiddleware(session.NewSessions(source, nil, time.Now, nil), dialect.NewV4()).
		Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, _ := guard.PrincipalFrom(r.Context())
			_, _ = io.WriteString(w, string(p.ID()))
		}))
	for want, set := range map[string][]*http.Cookie{"ada": cookies, "": nil} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, c := range set {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Body.String() != want {
			t.Error(w.Body.String())
		}
	}
}

func TestRouteConfiguration(t *testing.T) {
	t.Parallel()
	receiver := http.NotFoundHandler()
	for name, parts := range map[string]middleware.ZitadelRouteParts{
		"nil receiver": {Receivers: map[string]logout.ZitadelLogoutReceiver{"/a": nil}},
		"relative":     {Receivers: map[string]logout.ZitadelLogoutReceiver{"a": receiver}},
		"pattern":      {Receivers: map[string]logout.ZitadelLogoutReceiver{"/{x}": receiver}},
	} {
		if _, err := middleware.NewRouteHandler(parts); err == nil {
			t.Error(name)
		}
	}
}
