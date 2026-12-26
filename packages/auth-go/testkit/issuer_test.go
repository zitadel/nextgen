package testkit_test

import (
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
