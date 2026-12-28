package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/session"
)

type read = func(context.Context, ...url.Values) (json.RawMessage, error)

func me(t *testing.T, z *zitadel) (*session.ZitadelMe, map[string]read) {
	t.Helper()
	h := hostedWorld(t, z)
	s, _, err := h.Load(request([]*http.Cookie{{Name: ownCookie, Value: "tok"}}))
	if err != nil {
		t.Fatal(err)
	}
	z.calls = nil
	m, ok := h.Me(s)
	if !ok {
		t.Fatal("no reads")
	}
	return m, map[string]read{
		"profile": m.Profile, "userSchema": m.UserSchema, "sessionDetails": m.SessionDetails, "sessions": m.Sessions,
		"passkeys": m.Passkeys, "identityLinks": m.IdentityLinks, "consents": m.Consents,
		"passwordState": m.PasswordState, "accessTokens": m.AccessTokens, "teams": m.Teams,
	}
}

func TestMeReadVectors(t *testing.T) {
	t.Parallel()
	v := struct{ MeReads map[string]string }{
		MeReads: map[string]string{
			"profile":        "/api/v1/projects/abc/users/me",
			"userSchema":     "/api/v1/projects/abc/users/me/schema",
			"sessionDetails": "/api/v1/projects/abc/sessions/me",
			"sessions":       "/api/v1/projects/abc/users/me/sessions",
			"passkeys":       "/api/v1/projects/abc/users/me/passkeys",
			"identityLinks":  "/api/v1/projects/abc/users/me/identity_links",
			"consents":       "/api/v1/projects/abc/users/me/consents",
			"passwordState":  "/api/v1/projects/abc/users/me/password",
			"accessTokens":   "/api/v1/platform/users/me/personal_access_tokens",
			"teams":          "/api/v1/projects/abc/users/me/teams",
		},
	}
	z := &zitadel{}
	_, reads := me(t, z)
	if len(v.MeReads) != len(reads) {
		t.Fatal(len(v.MeReads))
	}
	for name, path := range v.MeReads {
		z.calls = nil
		document, err := reads[name](t.Context())
		if err != nil || len(document) == 0 || len(z.calls) != 1 || z.calls[0] != "GET "+path {
			t.Error(name, z.calls, err)
		}
	}
}

func TestMeSendsTheQueryAndTheNamedProject(t *testing.T) {
	t.Parallel()
	z := &zitadel{}
	m, _ := me(t, z)
	if _, err := m.Sessions(t.Context(), url.Values{"limit": {"2"}, "project_id": {"other"}}); err != nil {
		t.Fatal(err)
	}
	if z.calls[0] != "GET /api/v1/projects/other/users/me/sessions?limit=2" {
		t.Fatal(z.calls)
	}
}

func TestMeFailsWhenTheServerRefuses(t *testing.T) {
	t.Parallel()
	z := &zitadel{}
	m, _ := me(t, z)
	for status, code := range map[int]failure.ZitadelErrorCode{
		http.StatusUnauthorized: failure.CodeServerRefused, http.StatusBadGateway: failure.CodeServerUnavailable,
	} {
		z.status = status
		if _, err := m.Profile(t.Context()); !errors.Is(err, code) {
			t.Error(status, err)
		}
	}
}

func TestMeNeedsASession(t *testing.T) {
	t.Parallel()
	if _, ok := hostedWorld(t, &zitadel{}).Me(session.ZitadelUserSession{}); ok {
		t.Fatal("reads without a session")
	}
}
