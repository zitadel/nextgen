package session

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/wire"
)

// ZitadelMe reads the own data of the signed-in user of the hosted mode. Each
// method is one call to ZITADEL with the session token, and returns the JSON
// document of the answer. A refusal is server_refused, and no answer is
// server_unavailable. A project_id in the query names the project of the path,
// else it is the project of the application. The other entries are sent as the
// query.
type ZitadelMe struct {
	hosted *ZitadelHostedSession
	token  string
}

// me reads the data of the user of the session. It reports false without one.
func (h *ZitadelHostedSession) me(s ZitadelUserSession) (*ZitadelMe, bool) {
	token := s.Tokens.AccessToken.Reveal()
	if token == "" {
		return nil, false
	}
	return &ZitadelMe{hosted: h, token: token}, true
}

func (m *ZitadelMe) read(ctx context.Context, path string, inProject bool, query []url.Values) (json.RawMessage, error) {
	if m.hosted.server == nil {
		return nil, fail.ConfigInvalid("server")
	}
	q := url.Values{}
	for _, values := range query {
		maps.Copy(q, values)
	}
	base := "api/v1/platform"
	if inProject {
		project := q.Get("project_id")
		if project == "" {
			project = string(m.hosted.projectID)
		}
		q.Del("project_id")
		base = "api/v1/projects/" + url.PathEscape(project)
	}
	address := m.hosted.server.JoinPath(base, path)
	address.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, fail.ConfigInvalid("server", failure.Cause(err))
	}
	req.AddCookie(&http.Cookie{Name: hostedCookie, Value: m.token})
	res, err := wire.Do(ctx, m.hosted.client, m.hosted.timeout, req)
	if err != nil {
		return nil, err
	}
	var document json.RawMessage
	if err := wire.JSON(res, &document); err != nil {
		return nil, err
	}
	return document, nil
}

// Profile is the own user.
func (m *ZitadelMe) Profile(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me", true, query)
}

// UserSchema describes the fields of the own user.
func (m *ZitadelMe) UserSchema(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me/schema", true, query)
}

// SessionDetails are those of the current session.
func (m *ZitadelMe) SessionDetails(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "sessions/me", true, query)
}

// Sessions are the own sessions.
func (m *ZitadelMe) Sessions(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me/sessions", true, query)
}

// Passkeys are the own passkeys.
func (m *ZitadelMe) Passkeys(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me/passkeys", true, query)
}

// IdentityLinks are the linked accounts of identity providers.
func (m *ZitadelMe) IdentityLinks(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me/identity_links", true, query)
}

// Consents are the granted consents.
func (m *ZitadelMe) Consents(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me/consents", true, query)
}

// PasswordState says whether the user has a password.
func (m *ZitadelMe) PasswordState(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me/password", true, query)
}

// AccessTokens are the own personal access tokens of the platform, without
// their secrets.
func (m *ZitadelMe) AccessTokens(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me/personal_access_tokens", false, query)
}

// Teams are the teams of the user.
func (m *ZitadelMe) Teams(ctx context.Context, query ...url.Values) (json.RawMessage, error) {
	return m.read(ctx, "users/me/teams", true, query)
}
