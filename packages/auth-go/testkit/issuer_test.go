package testkit_test

import (
	"net/http"
	"net/url"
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

func TestTheFakeLoginRedirectsOnlyToSafeAddresses(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Unix(1000, 0)))
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for redirect, status := range map[string]int{
		issuer.Config().RedirectURL: 302, "https://app.example.com/auth/callback": 302,
		"http://evil.example.com/": 400, "//evil.example.com": 400, "javascript:alert(1)": 400,
		"https://a@app.example.com/": 400, "https://app.example.com/#x": 400, "/relative": 400,
	} {
		res, err := client.Get(issuer.URL + "/authorize?" + url.Values{
			"client_id": {string(issuer.Config().ClientID)}, "redirect_uri": {redirect},
		}.Encode())
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != status {
			t.Error(redirect, res.StatusCode)
		}
	}
}
