package authspec_test

import (
	"net/http"
	"testing"

	"go.zitadel.com/auth/guard"
)

func TestARefusedLoginIsForbidden(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	callback := a.callback(t, "/orders")
	query := callback.Query()
	query.Del("code")
	query.Set("error", "access_denied")
	callback.RawQuery = query.Encode()
	res, err := a.browser.Get(callback.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatal(res.StatusCode)
	}
}

func TestARefusedCodeIsSentOnce(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	a.protect()
	callback := a.callback(t, "/orders")
	f.refuse.Store(true)
	path, cookies := callback.RequestURI(), a.cookies(t)
	first := a.send(t, http.MethodGet, path, cookies)
	second := a.send(t, http.MethodGet, path, cookies)
	if first.StatusCode < http.StatusBadRequest || second.StatusCode != http.StatusBadRequest {
		t.Fatal(first.StatusCode, second.StatusCode)
	}
}
