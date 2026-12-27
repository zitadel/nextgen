package authspec_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/session"
)

// The session server of the next generation is not in the mock server, so a
// small server stands for it.
func TestASessionThatTheServerHoldsIsRead(t *testing.T) {
	t.Parallel()
	sessions := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"session_id":"s1","project_id":"p1","user_id":"ada"}`)
	}))
	t.Cleanup(sessions.Close)
	secret, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	address, err := url.Parse(sessions.URL)
	if err != nil {
		t.Fatal(err)
	}
	hosted, err := session.NewHosted("p1", secret, sessions.Client(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	source := hosted.ForServer(address, true)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: "zitadel_session_p1", Value: "token"})
	s, found, err := source.Load(r)
	if err != nil || !found || s.UserID != "ada" {
		t.Fatal(found, err)
	}
}

func TestASessionOfAnotherProjectIsRefused(t *testing.T) {
	t.Parallel()
	sessions := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"session_id":"s1","project_id":"p2","user_id":"ada"}`)
	}))
	t.Cleanup(sessions.Close)
	secret, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	address, err := url.Parse(sessions.URL)
	if err != nil {
		t.Fatal(err)
	}
	hosted, err := session.NewHosted("p1", secret, sessions.Client(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	source := hosted.ForServer(address, true)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: "zitadel_session_p1", Value: "token"})
	if s, found, _ := source.Load(r); found {
		t.Fatal(s)
	}
}
