package proxy_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/proxy"
	"go.zitadel.com/auth/session"
)

func TestProxy(t *testing.T) {
	t.Parallel()
	var got *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		w.Header().Add("Set-Cookie", "__Host-zitadel_session=new; Path=/; Domain=id.example.com")
		w.Header().Add("Set-Cookie", "zitadel_session_other=x")
		w.Header().Set("Location", r.URL.Query().Get("to"))
	}))
	defer server.Close()
	secret, _ := credential.NewSecret("project-secret")
	hosted, err := session.NewHosted("p", secret, server.Client(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	serverURL, _ := url.Parse(server.URL)
	app, _ := url.Parse("https://app.example.com")
	p, err := proxy.NewHostedProxy(hosted, serverURL, app, server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, target string, header map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader("{}"))
		for name, value := range header {
			r.Header.Set(name, value)
		}
		w := httptest.NewRecorder()
		got = nil
		p.ServeHTTP(w, r)
		return w
	}
	exchange := "/__nextgen/api/v1/projects/p/sessions/exchange"
	w := call(http.MethodPost, exchange, map[string]string{
		"Sec-Fetch-Site": "same-origin", "Authorization": "Bearer mine", "Connection": "X-Foo", "X-Foo": "hop",
		"Cookie": "__Host-zitadel_session_p=tok; __Host-zitadel_session=planted; __Host-zitadel-session=lib; app=1",
	})
	if got.URL.Path != "/api/v1/projects/p/sessions/exchange" || got.Header.Get("Authorization") != "Bearer project-secret" {
		t.Fatal(got.URL, got.Header)
	}
	if got.Header.Get("Cookie") != "__Host-zitadel_session=tok; app=1" {
		t.Fatal(got.Header.Get("Cookie"))
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "__Host-zitadel_session_p" || cookies[0].Domain != "" || !cookies[0].HttpOnly || got.Header.Get("X-Foo") != "" {
		t.Fatal(w.Header())
	}
	for to, want := range map[string]string{
		"https://evil.example.com//x?a=1": "/x?a=1",
		"next?flow=1":                     "/__nextgen/idp/google/next?flow=1",
		"javascript:alert(1)":             "",
		"":                                "",
	} {
		w := call(http.MethodGet, "/__nextgen/idp/google/callback?to="+url.QueryEscape(to), nil)
		if got := w.Header().Get("Location"); got != want {
			t.Errorf("%q: %q, want %q", to, got, want)
		}
	}
	for name, header := range map[string]map[string]string{
		"cross site":    {"Sec-Fetch-Site": "cross-site"},
		"other origin":  {"Origin": "https://evil.example.com"},
		"other project": {"Sec-Fetch-Site": "same-origin"},
	} {
		target := exchange
		if name == "other project" {
			target = "/__nextgen/api/v1/projects/q/sessions/exchange"
		}
		call(http.MethodPost, target, header)
		if got == nil || got.Header.Get("Authorization") != "" {
			t.Error(name, "got the secret")
		}
	}
	for _, target := range []string{"/__nextgen/admin", "/__nextgen/oauth/q/token", "/__nextgen/api/v1/../../admin", "/other"} {
		if w := call(http.MethodGet, target, nil); w.Code != http.StatusNotFound || got != nil {
			t.Error(target, w.Code)
		}
	}
}
