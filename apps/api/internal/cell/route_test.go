package cell

import (
	"net/http/httptest"
	"testing"
)

func TestPublicRoute(t *testing.T) {
	const p = "proj_01M97AR369CZ7DE2926434HH4H"
	for _, tc := range []struct {
		method, target, project string
	}{
		{"GET", "/oauth/" + p + "/jwks", p},
		{"POST", "/oauth/" + p + "/token", p},
		{"GET", "/oauth/" + p + "/.well-known/openid-configuration", p},
		{"GET", "/.well-known/oauth-authorization-server/oauth/" + p, p},
		{"GET", "/.well-known/oauth-authorization-server/__nextgen/oauth/" + p, p},
		{"GET", "/.well-known/oauth-authorization-server", ""},
		{"GET", "/oauth/token", ""},
		{"GET", "/api/v1/projects/" + p + "/sessions/me", p},
		{"DELETE", "/api/v1/projects/" + p + "/sessions/me", p},
		{"POST", "/api/v1/projects/" + p + "/flows", p},
		{"GET", "/api/v1/projects/" + p + "/flows/flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", p},
		{"POST", "/api/v1/projects/" + p + "/flows/flow_01KWH8Q5NZT7F0N9WD3P2E4YM7/submit", p},
		{"POST", "/api/v1/projects/" + p + "/auth_attempts", p},
		{"GET", "/api/v1/projects/" + p + "/users/me/passkeys", p},
		{"GET", "/api/v1/projects/" + p + "/users/user_1", ""},
		{"GET", "/api/v1/projects/" + p + "/schemas", ""},
		{"GET", "/api/v1/platform/me/projects", ""},
		{"GET", "/idp/google/callback?code=c&state=" + p + ".r4nd0m", p},
		{"GET", "/__nextgen/idp/google/callback?state=" + p + ".r4nd0m", p},
		{"GET", "/idp/google/callback?state=r4nd0m", ""},
		{"GET", "/idp/google/callback?state=" + p + ".", ""},
	} {
		r := httptest.NewRequest(tc.method, tc.target, nil)
		if got := publicRoute(r); got != tc.project {
			t.Errorf("%s %s = %q, want %q", tc.method, tc.target, got, tc.project)
		}
	}
}
