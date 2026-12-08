package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const userinfoPath = "/oauth/proj_123/userinfo"

// verifierCall is a project and issuer a verifier was built for, and the
// token it was asked about.
type verifierCall struct {
	ProjectID, Issuer, Token string
}

// accessTokens answers every token with token, or err, and records what it
// was asked.
type accessTokens struct {
	token *service.AccessToken
	err   error

	mu    sync.Mutex
	calls []verifierCall
}

func (a *accessTokens) verifiers(projectID, issuer string) service.AccessTokenVerifier {
	return verifierFunc(func(_ context.Context, token string) (*service.AccessToken, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.calls = append(a.calls, verifierCall{ProjectID: projectID, Issuer: issuer, Token: token})
		return a.token, a.err
	})
}

type verifierFunc func(ctx context.Context, token string) (*service.AccessToken, error)

func (f verifierFunc) Verify(ctx context.Context, token string) (*service.AccessToken, error) {
	return f(ctx, token)
}

// forClient is an access token issued without a resource: its audience is
// its client.
var forClient = &service.AccessToken{
	ProjectID: "proj_123",
	UserID:    "user_1",
	ClientID:  "web",
	Audience:  []string{"web"},
}

// askUserinfo sends a userinfo request to path, with authorization as its
// Authorization header and form as its body when set.
func askUserinfo(t *testing.T, h http.Handler, method, path, authorization string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Host = "api.example.com"
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// A client learns who its access token is for: `sub`, and nothing else
// while the server releases no claim. The token comes in the header or in
// the form, and a customer project's token may name any of its issuers,
// since the back channel is none of them.
func TestUserinfoAnswersTheSubject(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		method, path  string
		authorization string
		form          url.Values
		wantCall      verifierCall
	}{
		{
			name:          "header_get",
			method:        http.MethodGet,
			path:          userinfoPath,
			authorization: "Bearer the-token",
			wantCall:      verifierCall{ProjectID: "proj_123", Token: "the-token"},
		},
		{
			name:          "header_post",
			method:        http.MethodPost,
			path:          userinfoPath,
			authorization: "bearer the-token",
			wantCall:      verifierCall{ProjectID: "proj_123", Token: "the-token"},
		},
		{
			name:     "form_body",
			method:   http.MethodPost,
			path:     userinfoPath,
			form:     url.Values{"access_token": {"the-token"}},
			wantCall: verifierCall{ProjectID: "proj_123", Token: "the-token"},
		},
		{
			// The platform project has one issuer, and its token names it.
			name:          "platform",
			method:        http.MethodGet,
			path:          "/oauth/userinfo",
			authorization: "Bearer the-token",
			wantCall:      verifierCall{ProjectID: domain.PlatformProjectID, Issuer: "https://api.example.com/oauth", Token: "the-token"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tokens := &accessTokens{token: forClient}
			mux := newMux(t, Config{PlatformEnabled: true, AccessTokens: tokens.verifiers})

			rec := askUserinfo(t, mux, tt.method, tt.path, tt.authorization, tt.form)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
			assert.JSONEq(t, `{"sub":"user_1"}`, rec.Body.String())
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
			assert.Equal(t, []verifierCall{tt.wantCall}, tokens.calls)
		})
	}
}

// A token userinfo cannot take gets RFC 6750's answer: 401 with
// invalid_token and its challenge, one description whatever the reason. A
// request it cannot read is a 400 with invalid_request. A fault is never a
// refusal: a client that reads 401 drops a token that may still stand.
func TestUserinfoRefusals(t *testing.T) {
	t.Parallel()
	const (
		challenge        = `Bearer realm="oauth", error="invalid_token"`
		requestChallenge = `Bearer realm="oauth", error="invalid_request"`
		refusal          = "the access token is invalid, expired or revoked"
	)
	tests := []struct {
		name          string
		method, path  string
		authorization string
		form          url.Values
		token         *service.AccessToken
		verifyErr     error
		wantStatus    int
		want          tokenError
		wantChallenge string
		// wantVerified is whether the token reached the verifier.
		wantVerified bool
	}{
		{
			name:          "invalid",
			authorization: "Bearer the-token",
			verifyErr:     domain.ErrInvalidToken(),
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_token", Description: refusal},
			wantChallenge: challenge,
			wantVerified:  true,
		},
		{
			name:          "revoked",
			authorization: "Bearer the-token",
			verifyErr:     domain.ErrTokenRevoked(),
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_token", Description: refusal},
			wantChallenge: challenge,
			wantVerified:  true,
		},
		{
			// ADR 082 §5: a token for an API is that API's, not userinfo's.
			name:          "issued_for_an_api",
			authorization: "Bearer the-token",
			token:         &service.AccessToken{UserID: "user_1", ClientID: "web", Audience: []string{"https://api.example.com/api/v1"}},
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_token", Description: refusal},
			wantChallenge: challenge,
			wantVerified:  true,
		},
		{
			name:          "issued_for_the_client_and_an_api",
			authorization: "Bearer the-token",
			token:         &service.AccessToken{UserID: "user_1", ClientID: "web", Audience: []string{"web", "https://api.example.com/api/v1"}},
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_token", Description: refusal},
			wantChallenge: challenge,
			wantVerified:  true,
		},
		{
			// Answered as an unknown token, so the endpoint tells nobody
			// which projects exist.
			name:          "malformed_project",
			path:          "/oauth/not-a-project/userinfo",
			authorization: "Bearer the-token",
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_token", Description: refusal},
			wantChallenge: challenge,
		},
		{
			// RFC 6750 §3.1: a request without a token gets the challenge
			// without an error code.
			name:          "no_token",
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_request", Description: "access token missing"},
			wantChallenge: `Bearer realm="oauth"`,
		},
		{
			// The Basic challenge belongs to the token endpoint: userinfo
			// takes a bearer token, whatever the client sent.
			name:          "basic_credentials",
			authorization: "Basic d2ViOnNlY3JldA==",
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_request", Description: "access token missing"},
			wantChallenge: `Bearer realm="oauth"`,
		},
		{
			name:          "token_in_the_url",
			path:          userinfoPath + "?access_token=the-token",
			wantStatus:    http.StatusBadRequest,
			want:          tokenError{Error: "invalid_request", Description: "the access token must not be in the URL"},
			wantChallenge: requestChallenge,
		},
		{
			name:          "token_in_header_and_body",
			method:        http.MethodPost,
			authorization: "Bearer the-token",
			form:          url.Values{"access_token": {"the-token"}},
			wantStatus:    http.StatusBadRequest,
			want:          tokenError{Error: "invalid_request", Description: "the access token must be sent in one way only"},
			wantChallenge: requestChallenge,
		},
		{
			name:          "token_repeated",
			method:        http.MethodPost,
			form:          url.Values{"access_token": {"the-token", "another"}},
			wantStatus:    http.StatusBadRequest,
			want:          tokenError{Error: "invalid_request", Description: "a parameter is repeated"},
			wantChallenge: requestChallenge,
		},
		{
			name:          "store_unavailable",
			authorization: "Bearer the-token",
			verifyErr:     domain.ErrUnavailable(),
			wantStatus:    http.StatusServiceUnavailable,
			want:          tokenError{Error: "temporarily_unavailable"},
			wantVerified:  true,
		},
		{
			name:          "store_fails",
			authorization: "Bearer the-token",
			verifyErr:     domain.ErrInternal(errors.New("boom")),
			wantStatus:    http.StatusInternalServerError,
			want:          tokenError{Error: "server_error"},
			wantVerified:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tokens := &accessTokens{token: tt.token, err: tt.verifyErr}
			if tt.token == nil && tt.verifyErr == nil {
				tokens.token = forClient
			}
			mux := newMux(t, Config{AccessTokens: tokens.verifiers})
			method, path := tt.method, tt.path
			if method == "" {
				method = http.MethodGet
			}
			if path == "" {
				path = userinfoPath
			}

			rec := askUserinfo(t, mux, method, path, tt.authorization, tt.form)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Equal(t, tt.wantChallenge, rec.Header().Get("WWW-Authenticate"))
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Equal(t, tt.wantVerified, len(tokens.calls) > 0)
		})
	}
}

// The metadata names userinfo where the server serves it, and only there.
func TestMetadataNamesUserinfo(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		cfg  Config
		want any
	}{
		{name: "served", cfg: Config{AccessTokens: (&accessTokens{}).verifiers}, want: "https://api.example.com/oauth/proj_123/userinfo"},
		{name: "not_served", cfg: Config{}, want: nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mux := newMux(t, tt.cfg)
			rec := send(t, mux, http.MethodGet, metadataPath+"/oauth/proj_123", "app.example.com", https)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			var doc map[string]any
			require.NoError(t, decodeJSON(rec.Body.String(), &doc))
			assert.Equal(t, tt.want, doc["userinfo_endpoint"])
		})
	}
}
