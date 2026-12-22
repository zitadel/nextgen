package cphttp

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// idToken is a JWT shaped as the metadata server's, expiring at exp.
func idToken(n int, exp time.Time) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"RS256"}`)) + "." + enc(fmt.Appendf(nil, `{"aud":"https://platform.run.app","exp":%d,"n":%d}`, exp.Unix(), n)) + ".sig"
}

// metadataServer stands in for Google's metadata server: it answers each
// identity request with a new token expiring in an hour.
func metadataServer(t *testing.T, now func() time.Time) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/computeMetadata/v1/instance/service-accounts/default/identity" || r.Header.Get("Metadata-Flavor") != "Google" {
			http.Error(w, "not the identity request", http.StatusBadRequest)
			return
		}
		if got := r.URL.Query().Get("audience"); got != "https://platform.run.app" {
			http.Error(w, "audience "+got, http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, idToken(int(asked.Add(1)), now().Add(time.Hour)))
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

func TestGoogleIDTokenTransportSetsTheServerlessHeaderAndKeepsTheRest(t *testing.T) {
	clock := time.Unix(1_800_000_000, 0)
	now := func() time.Time { return clock }
	meta, asked := metadataServer(t, now)
	var seen []http.Header
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Clone())
	}))
	t.Cleanup(platform.Close)

	transport := NewGoogleIDTokenTransport("https://platform.run.app/", nil)
	transport.Metadata, transport.Now = meta.URL, now
	client := &http.Client{Transport: transport}
	send := func() {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, platform.URL+"/_cp/v1/authorize", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer the-users")
		req.Header.Set("X-Zitadel-Cell-Assertion", "signed")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if req.Header.Get(ServerlessAuthorizationHeader) != "" {
			t.Error("the caller's request was changed")
		}
	}
	send()
	send()
	if asked.Load() != 1 {
		t.Errorf("asked the metadata server %d times for two requests, want 1", asked.Load())
	}
	clock = clock.Add(56 * time.Minute) // within idTokenEarly of the expiry
	send()
	if asked.Load() != 2 {
		t.Errorf("asked %d times after the token neared its expiry, want 2", asked.Load())
	}
	for i, h := range seen {
		if !strings.HasPrefix(h.Get(ServerlessAuthorizationHeader), "Bearer ey") {
			t.Errorf("request %d: %s = %q", i, ServerlessAuthorizationHeader, h.Get(ServerlessAuthorizationHeader))
		}
		if h.Get("Authorization") != "Bearer the-users" || h.Get("X-Zitadel-Cell-Assertion") != "signed" {
			t.Errorf("request %d: the request's own headers changed: %v", i, h)
		}
	}
}

func TestGoogleIDTokenTransportFailsWithoutAToken(t *testing.T) {
	meta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no service account", http.StatusNotFound)
	}))
	t.Cleanup(meta.Close)
	reached := false
	platform := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	t.Cleanup(platform.Close)
	transport := NewGoogleIDTokenTransport("https://platform.run.app", nil)
	transport.Metadata = meta.URL
	_, err := (&http.Client{Transport: transport}).Get(platform.URL)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("err = %v, want the metadata server's 404", err)
	}
	if reached {
		t.Error("the request went out without a token")
	}
	for _, bad := range []string{"not-a-jwt", "a.!.c", "a." + base64.RawURLEncoding.EncodeToString([]byte(`{}`)) + ".c"} {
		if _, err := tokenExpiry(bad); err == nil {
			t.Errorf("tokenExpiry(%q): no error", bad)
		}
	}
}

func TestPlatformTransport(t *testing.T) {
	base := http.DefaultTransport
	if got, err := PlatformTransport("", "https://platform.run.app", base); err != nil || got != base {
		t.Errorf(`"": %v %v, want base`, got, err)
	}
	if got, err := PlatformTransport("google", "https://platform.run.app", base); err != nil {
		t.Errorf("google: %v", err)
	} else if g, ok := got.(*GoogleIDTokenTransport); !ok || g.Audience != "https://platform.run.app" || g.Base != base {
		t.Errorf("google: %#v", got)
	}
	if _, err := PlatformTransport("aws", "https://platform", base); err == nil {
		t.Error("aws: no error")
	}
}
