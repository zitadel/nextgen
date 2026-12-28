package binding_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/binding"
)

func TestToken(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]struct {
		scheme, token string
		fails         bool
	}{
		"Bearer a": {binding.Bearer, "a", false}, "dpop a": {binding.DPoP, "a", false}, "DPoP  a": {binding.DPoP, "a", false},
		"Basic a": {"", "", false}, "DPoP": {binding.DPoP, "", true}, "DPoP a, b": {binding.DPoP, "", true},
		"Bearer a.b-c_d~e+f/g==": {binding.Bearer, "a.b-c_d~e+f/g==", false}, "Bearer a%b": {binding.Bearer, "", true},
		"Bearer a:b": {binding.Bearer, "", true}, "Bearer \"a\"": {binding.Bearer, "", true}, "DPoP a%b": {binding.DPoP, "a%b", false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", value)
		token, scheme, err := binding.Token(r)
		if token != want.token || scheme != want.scheme || (err != nil) != want.fails {
			t.Error(value, token, scheme, err)
		}
	}
}

func TestPublicDoesNotChangeTheRequest(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequest(http.MethodGet, "/a%2Fb?c=1", nil)
	address, _ := url.Parse("https://api.example.com/base")
	got := binding.Public(r, address)
	if got.URL.String() != "https://api.example.com/a%2Fb?c=1" || r.URL.Host != "" {
		t.Fatal(got.URL, r.URL)
	}
	// A checker reads the authority from Host, which the caller chose.
	for address, host := range map[string]string{
		"https://api.example.com":      "api.example.com",
		"https://api.example.com:443":  "api.example.com",
		"https://api.example.com:8443": "api.example.com:8443",
	} {
		u, _ := url.Parse(address)
		if got := binding.Public(r, u); got.Host != host || r.Host != "example.com" {
			t.Error(address, got.Host, r.Host)
		}
	}
}

func TestChallengesWithoutADPoPChecker(t *testing.T) {
	t.Parallel()
	got := binding.Challenges(failure.ZitadelChallenge{Error: "invalid_token"}, binding.DPoP, nil)
	if len(got) != 1 || got[0].String() != `Bearer error="invalid_token"` {
		t.Fatal(got)
	}
}
