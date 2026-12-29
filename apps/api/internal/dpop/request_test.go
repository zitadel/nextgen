package dpop_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
)

func TestChallenge(t *testing.T) {
	assert.Equal(t, `DPoP algs="ES256 EdDSA"`, dpop.Challenge(nil))
	assert.Equal(t, `DPoP error="invalid_token", error_description="bound to a key", algs="ES256 EdDSA"`,
		dpop.Challenge(&dpop.Error{Code: dpop.CodeInvalidToken, Description: "bound to a key"}))
}

// through sends r through the middleware of a server at base, and returns the
// request as the server's handler gets it.
func through(t *testing.T, base string, r *http.Request) *http.Request {
	t.Helper()
	var got *http.Request
	dpop.Middleware(parseURL(t, base), window)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r })).
		ServeHTTP(httptest.NewRecorder(), r)
	require.NotNil(t, got, "the middleware refuses nothing itself")
	return got
}

// The proof is checked against the address clients call the server at,
// whatever the request says its host is.
func TestMiddlewarePassesABoundTokenOnAsABearerToken(t *testing.T) {
	key := dpoptest.NewKey(t)
	for name, tt := range map[string]struct{ base, url string }{
		"a server at the root of its host": {base: "https://api.example.com", url: "https://api.example.com/mcp/a%2Fb"},
		"a base with a trailing slash":     {base: "https://api.example.com/", url: "https://api.example.com/mcp/a%2Fb"},
		"a server below a path":            {base: "https://example.com/zitadel", url: "https://example.com/zitadel/mcp/a%2Fb"},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://10.0.0.7:8080/mcp/a%2Fb?x=1", nil)
			r.Header.Set("X-Forwarded-Host", "elsewhere.example.com")
			key.Send(t, r, tt.url, accessToken)

			got := through(t, tt.base, r)
			assert.Equal(t, []string{"Bearer " + accessToken}, got.Header.Values("Authorization"))
			assert.NoError(t, dpop.CheckBinding(got.Context(), key.Thumbprint))
			assert.Equal(t, "DPoP "+accessToken, r.Header.Get("Authorization"), "the caller's request stays as it was")
		})
	}
}

// The scheme is written in any case, with one space or more behind it, and the
// proof's ath is the hash of the token alone.
func TestMiddlewareReadsTheCredentialAsHTTPWritesIt(t *testing.T) {
	key := dpoptest.NewKey(t)
	for _, authorization := range []string{"dpop " + accessToken, "DPoP  " + accessToken} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", nil)
		key.Send(t, r, "https://api.example.com/mcp", accessToken)
		r.Header.Set("Authorization", authorization)

		got := through(t, "https://api.example.com", r)
		assert.Equal(t, "Bearer "+accessToken, got.Header.Get("Authorization"), authorization)
		assert.NoError(t, dpop.CheckBinding(got.Context(), key.Thumbprint), authorization)
	}
}

// Of two credentials the one the proof was checked with is the one the
// server sees: another beside it would be taken unchecked.
func TestMiddlewareLeavesOneCredential(t *testing.T) {
	key := dpoptest.NewKey(t)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", nil)
	key.Send(t, r, "https://api.example.com/mcp", accessToken)
	r.Header["Authorization"] = []string{"Bearer another", "DPoP " + accessToken}

	got := through(t, "https://api.example.com", r)
	assert.Equal(t, []string{"Bearer " + accessToken}, got.Header.Values("Authorization"))
}

func TestMiddlewareLeavesOtherRequestsAlone(t *testing.T) {
	for name, authorization := range map[string]string{
		"no credential":            "",
		"a bearer token":           "Bearer " + accessToken,
		"basic":                    "Basic " + accessToken,
		"a scheme alone":           "DPoP",
		"a scheme before no token": "DPoP ",
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", nil)
			if authorization != "" {
				r.Header.Set("Authorization", authorization)
			}
			// A proof without the scheme says nothing about a token.
			r.Header.Set("DPoP", "a.b.c")

			got := through(t, "https://api.example.com", r)
			assert.Same(t, r, got)
			assert.NoError(t, dpop.CheckBinding(got.Context(), ""))
		})
	}
}

func TestCheckBindingRefuses(t *testing.T) {
	const url = "https://api.example.com/mcp"
	key, other := dpoptest.NewKey(t), dpoptest.NewKey(t)
	proven := func(send func(r *http.Request)) *http.Request {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", nil)
		send(r)
		return through(t, "https://api.example.com", r)
	}
	for name, tt := range map[string]struct {
		send        func(r *http.Request)
		thumbprint  string
		code        string
		description string
	}{
		"a bound token sent as a bearer token": {
			send:        func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+accessToken) },
			thumbprint:  key.Thumbprint,
			code:        "invalid_token",
			description: "must be sent with the DPoP scheme",
		},
		"a bound token as a bearer token beside a good proof": {
			send: func(r *http.Request) {
				key.Send(t, r, url, accessToken)
				r.Header.Set("Authorization", "Bearer "+accessToken)
			},
			thumbprint:  key.Thumbprint,
			code:        "invalid_token",
			description: "must be sent with the DPoP scheme",
		},
		"a token bound to another key": {
			send:        func(r *http.Request) { other.Send(t, r, url, accessToken) },
			thumbprint:  key.Thumbprint,
			code:        "invalid_token",
			description: "bound to another key",
		},
		"a token bound to no key, sent with a proof": {
			send:        func(r *http.Request) { key.Send(t, r, url, accessToken) },
			code:        "invalid_token",
			description: "must be sent with the Bearer scheme",
		},
		"a proof for another URL": {
			send:        func(r *http.Request) { key.Send(t, r, "https://api.example.com/other", accessToken) },
			thumbprint:  key.Thumbprint,
			code:        "invalid_dpop_proof",
			description: url,
		},
		"a proof of another token": {
			send: func(r *http.Request) {
				key.Send(t, r, url, "another")
				r.Header.Set("Authorization", "DPoP "+accessToken)
			},
			thumbprint:  key.Thumbprint,
			code:        "invalid_dpop_proof",
			description: "ath",
		},
		"no proof": {
			send:        func(r *http.Request) { r.Header.Set("Authorization", "DPoP "+accessToken) },
			thumbprint:  key.Thumbprint,
			code:        "invalid_dpop_proof",
			description: "one",
		},
		"no proof, of a token bound to no key": {
			send:        func(r *http.Request) { r.Header.Set("Authorization", "DPoP "+accessToken) },
			code:        "invalid_dpop_proof",
			description: "one",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var refusal *dpop.Error
			require.ErrorAs(t, dpop.CheckBinding(proven(tt.send).Context(), tt.thumbprint), &refusal)
			assert.Equal(t, tt.code, refusal.Code)
			assert.Contains(t, refusal.Description, tt.description)
		})
	}
}
