package authspec_test

import (
	"net/http"
	"net/url"
	"testing"
)

func TestIsGoneAfterLogoutEvenWithTheOldCookie(t *testing.T) {
	t.Parallel()
	a := receiving(t)
	a.protect()
	a.get(t, "/orders")
	old := a.cookies(t)
	a.browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := a.browser.PostForm(a.url+"/auth/logout", url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if after := a.send(t, http.MethodGet, "/orders", old); after.StatusCode != http.StatusFound {
		t.Fatal(after.StatusCode)
	}
}
