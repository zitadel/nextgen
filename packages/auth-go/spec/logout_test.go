package authspec_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.zitadel.com/auth/guard"
)

func TestEndsTheSessionInTheApplicationAndAtTheServer(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	a.get(t, "/orders")
	a.browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := a.browser.PostForm(a.url+"/auth/logout", url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if to := res.Header.Get("Location"); !strings.HasPrefix(to, server+"/zitadel/endsession?") {
		t.Fatal(res.StatusCode, to)
	}
	after, _ := a.get(t, "/orders")
	if after.StatusCode != http.StatusFound {
		t.Fatal("still logged in", after.StatusCode)
	}
}

func TestRefusesALogoutByALink(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.protect()
	a.get(t, "/orders")
	if res := a.send(t, http.MethodGet, "/auth/logout", a.cookies(t)); res.StatusCode < http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
	if res, body := a.get(t, "/orders"); res.StatusCode != http.StatusOK || body != "ada" {
		t.Fatal("logged out", res.StatusCode, body)
	}
}

func TestRefusesAnAnswerThatNoLogoutOfTheBrowserStarted(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	if res := a.send(t, http.MethodGet, "/auth/logout/callback?state=unknown", nil); res.StatusCode < http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
}
