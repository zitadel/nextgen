package authspec_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
)

// The answer of the login server names it (RFC 9207). Another name is refused.
func TestAnAnswerOfAnotherIssuerIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	callback := a.callback(t, "/orders")
	query := callback.Query()
	query.Set("iss", "https://evil.example.com")
	callback.RawQuery = query.Encode()
	a.browser.CheckRedirect = nil
	res, err := a.browser.Get(callback.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
}

// callback follows a login up to the address that leads back to the
// application.
func (a app) callback(t *testing.T, path string) *url.URL {
	t.Helper()
	a.browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, _ := a.get(t, path)
	atServer, err := a.browser.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	_ = atServer.Body.Close()
	to, err := url.Parse(atServer.Header.Get("Location"))
	if err != nil || to.Path != "/auth/callback" {
		t.Fatal(to, err)
	}
	return to
}

func TestTheAnswerOfTheIssuerOfTheLoginIsAccepted(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.protect()
	callback := a.callback(t, "/orders")
	if res := a.send(t, http.MethodGet, callback.RequestURI(), a.cookies(t)); res.StatusCode >= http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
}

func TestAnAnswerWithoutTheIssuerOfAServerThatSendsItIsRefused(t *testing.T) {
	t.Parallel()
	m, err := newApp(t, "zitadel").auth.Metadata(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m.IssuerInResponse = true
	a := newApp(t, "zitadel", auth.WithServerMetadata(m))
	a.protect()
	callback := a.callback(t, "/orders")
	query := callback.Query()
	query.Del("iss")
	callback.RawQuery = query.Encode()
	if res := a.send(t, http.MethodGet, callback.RequestURI(), a.cookies(t)); res.StatusCode != http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
}

func TestIsAConfigurationErrorWhenItDiffersByATrailingSlash(t *testing.T) {
	t.Parallel()
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: identifier.ZitadelIssuer(server + "/zitadel/"), ClientID: "test-client"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Ready(t.Context()); !errors.Is(err, auth.ErrConfigInvalid) {
		t.Fatal(err)
	}
}
