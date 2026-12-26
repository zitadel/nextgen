package testkit_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

func TestClockAndRandom(t *testing.T) {
	t.Parallel()
	c := testkit.NewFixedClock(time.Unix(10, 0))
	c.Advance(time.Second)
	if c.Now().Unix() != 11 {
		t.Fatal(c.Now())
	}
	got := make([]byte, 3)
	if _, err := io.ReadFull(testkit.NewFixedRandom([]byte("ab")), got); err != nil || string(got) != "aba" {
		t.Fatal(string(got), err)
	}
}

func TestTransportAndIssuer(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Unix(1000, 0)))
	transport := testkit.NewScriptedTransport(t)
	transport.FailNext(1)
	for i, ok := range []bool{false, true} {
		res, err := transport.Client().Get(issuer.URL + "/.well-known/openid-configuration")
		if (err == nil) != ok {
			t.Fatal(i, err)
		}
		if res != nil {
			_ = res.Body.Close()
			if res.StatusCode != http.StatusOK {
				t.Fatal(res.Status)
			}
		}
	}
	token, err := jose.Parse(issuer.Token(testkit.NewFakeUser("ada", testkit.WithRole("admin")), "https://api"))
	if err != nil || token.Claims.String("sub") != "ada" {
		t.Fatal(err)
	}
}

func TestFakeUserRequest(t *testing.T) {
	t.Parallel()
	r := testkit.NewFakeUser("ada", testkit.WithMFA()).Request(http.MethodGet, "/x")
	s, ok := session.From(r.Context())
	if !ok || s.UserID != "ada" || s.ACR != "mfa" {
		t.Fatal(s, ok)
	}
}
