package authspec_test

import (
	"net/http"
	"testing"
)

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

func TestDoesNotLogTheUserIn(t *testing.T) {
	t.Parallel()
	f := &faults{}
	f.refuse.Store(true)
	a := newApp(t, "zitadel", f.option())
	a.protect()
	callback := a.callback(t, "/orders")
	res := a.send(t, http.MethodGet, callback.RequestURI(), a.cookies(t))
	if res.StatusCode < http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
	if _, body := a.get(t, "/orders"); body == "ada" {
		t.Fatal("logged in")
	}
}
