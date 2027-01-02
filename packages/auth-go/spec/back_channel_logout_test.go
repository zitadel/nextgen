package authspec_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/session"
)

// logoutToken asks the mock server for a logout message about the user.
func logoutToken(t *testing.T) string {
	t.Helper()
	res, err := http.PostForm(server+"/zitadel/token", url.Values{
		"grant_type": {"client_credentials"}, "scope": {"logout"}, "client_id": {"test-client"}, "client_secret": {"test-client-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var answer struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil || answer.AccessToken == "" {
		t.Fatal(res.StatusCode, err)
	}
	return answer.AccessToken
}

// receiving is an application with stored sessions.
func receiving(t *testing.T) app {
	t.Helper()
	seal, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{seal})
	if err != nil {
		t.Fatal(err)
	}
	lifetime := config.ZitadelLifetime{Idle: time.Hour, Max: 2 * time.Hour}
	source, err := session.NewStored(session.NewMemoryStore(), sealer, lifetime, time.Now, session.Insecure())
	if err != nil {
		t.Fatal(err)
	}
	return newApp(t, "zitadel", auth.WithSessionSource(source))
}

// deliver sends a logout message and returns the status.
func (a app) deliver(t *testing.T, message string) int {
	t.Helper()
	res, err := http.PostForm(a.url+"/auth/backchannel-logout", url.Values{"logout_token": {message}})
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

func TestEndsTheStoredSession(t *testing.T) {
	t.Parallel()
	a := receiving(t)
	a.protect()
	if _, body := a.get(t, "/orders"); body != "ada" {
		t.Fatal(body)
	}
	if status := a.deliver(t, logoutToken(t)); status != http.StatusOK {
		t.Fatal(status)
	}
	a.browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if after, _ := a.get(t, "/orders"); after.StatusCode != http.StatusFound {
		t.Fatal("still logged in", after.StatusCode)
	}
}

func TestRefusesAMessageThatWasChanged(t *testing.T) {
	t.Parallel()
	a := receiving(t)
	a.protect()
	if _, body := a.get(t, "/orders"); body != "ada" {
		t.Fatal(body)
	}
	if status := a.deliver(t, logoutToken(t)+"x"); status != http.StatusBadRequest {
		t.Fatal(status)
	}
	if after, _ := a.get(t, "/orders"); after.StatusCode != http.StatusOK {
		t.Fatal("logged out", after.StatusCode)
	}
}

func TestRefusesAnAccessTokenAsAMessage(t *testing.T) {
	t.Parallel()
	a := receiving(t)
	if status := a.deliver(t, serviceToken(t, a).Reveal()); status != http.StatusBadRequest {
		t.Fatal(status)
	}
}

func TestRefusesAMessageThatWasReceivedBefore(t *testing.T) {
	t.Parallel()
	a := receiving(t)
	message := logoutToken(t)
	if first, second := a.deliver(t, message), a.deliver(t, message); first != http.StatusOK || second != http.StatusBadRequest {
		t.Fatal(first, second)
	}
}

func TestIsNotServedWhenSessionsCannotBeFoundByUser(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	if status := a.deliver(t, logoutToken(t)); status != http.StatusNotFound {
		t.Fatal(status)
	}
}
