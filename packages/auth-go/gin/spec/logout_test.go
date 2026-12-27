package ginspec_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	ginauth "go.zitadel.com/auth/gin"
)

func TestLogoutEndsTheSessionInTheApplicationAndAtTheServer(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.router.GET("/orders", ginauth.Require(a.auth.Guards().Login()), whoami)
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
