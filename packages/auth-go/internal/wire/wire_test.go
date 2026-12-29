package wire_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/wire"
)

func call(t *testing.T, h http.HandlerFunc) (wire.Response, error) {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	req, err := http.NewRequest(http.MethodGet, s.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	return wire.Do(t.Context(), s.Client(), time.Second, req)
}

func TestDoDoesNotFollowRedirects(t *testing.T) {
	t.Parallel()
	r, err := call(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/next", http.StatusFound)
	})
	if err != nil || r.Status != http.StatusFound {
		t.Fatal(r.Status, err)
	}
}

func TestDoFailures(t *testing.T) {
	t.Parallel()
	for name, h := range map[string]http.HandlerFunc{
		"server error": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) },
		"rate limit":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) },
		"too large": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("a", wire.MaxBody+1)))
		},
	} {
		if _, err := call(t, h); !errors.Is(err, failure.CodeServerUnavailable) {
			t.Error(name, err)
		}
	}
}

func TestJSONKeepsServerError(t *testing.T) {
	t.Parallel()
	err := wire.JSON(wire.Response{Status: 400, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(`{"error":"invalid_grant"}`)}, &struct{}{})
	e, ok := errors.AsType[*failure.ZitadelAuthError](err)
	if !ok || e.Code != failure.CodeServerRefused || e.ServerError != "invalid_grant" {
		t.Fatal(err)
	}
}

func TestRefusedKeepsTheConsentOfAnswer(t *testing.T) {
	t.Parallel()
	json := http.Header{"Content-Type": {"application/json"}}
	err := wire.JSON(wire.Response{Status: 400, Header: json, Body: []byte(`{"error":"consent_required","consent_url":"https://id.example.com/consent?id=1","cause":"scope"}`)}, &struct{}{})
	e, ok := errors.AsType[*failure.ZitadelAuthError](err)
	if !ok || e.ConsentURL == nil || e.ConsentURL.String() != "https://id.example.com/consent?id=1" || e.ConsentCause != "scope" {
		t.Fatal(err)
	}
	err = wire.JSON(wire.Response{Status: 400, Header: json, Body: []byte(`{"error":"invalid_grant","consent_url":"https://id.example.com/consent"}`)}, &struct{}{})
	e, ok = errors.AsType[*failure.ZitadelAuthError](err)
	if !ok || e.ConsentURL != nil || e.ConsentCause != "" {
		t.Fatal(err)
	}
}

func TestSecure(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]bool{"https://x.com": true, "http://localhost:1": true, "http://127.0.0.1": true, "http://[::1]:1": true, "http://a.localhost": false, "http://127.0.0.2": false, "http://x.com": false, "/path": false} {
		u, err := url.Parse(in)
		if err != nil || wire.Secure(u) != want {
			t.Error(in)
		}
	}
}
