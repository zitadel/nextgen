package testkit_test

import (
	"net/http"
	"testing"
	"time"

	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/testkit"
)

func TestFakeIssuerSignsTokens(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Unix(1_800_000_000, 0)))
	for name, c := range map[string]struct{ token, claim, want string }{
		"user":    {issuer.Token(testkit.NewFakeUser("ada"), "https://api.example.com"), "sub", "ada"},
		"service": {issuer.ServiceToken("job", "https://api.example.com"), "sub", "job"},
		"logout":  {issuer.LogoutToken("ada", "sid"), "sid", "sid"},
	} {
		parsed, err := jose.Parse(c.token)
		if err != nil || parsed.Claims.String(c.claim) != c.want || parsed.Claims.String("iss") != string(issuer.Config().Issuer) {
			t.Error(name, err, parsed.Claims)
		}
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
