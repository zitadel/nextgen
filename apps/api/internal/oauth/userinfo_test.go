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

// clientLookups is a ClientResolver over clients that records the deployment
// each lookup names.
type clientLookups struct {
	clients
	deploymentIDs []string
}

func (c *clientLookups) Client(ctx context.Context, projectID, deploymentID, clientID string) (domain.ApplicationClientDocument, error) {
	c.deploymentIDs = append(c.deploymentIDs, deploymentID)
	return c.clients.Client(ctx, projectID, deploymentID, clientID)
}

// servedAt is the settings of an issuer whose authorization server is on,
// served by deployment dep_1.
var servedAt = settings{settings: Settings{Enabled: true, DeploymentID: "dep_1"}}

// forClient is an access token issued without a resource: its audience is
// its client.
var forClient = &service.AccessToken{
	ProjectID: "proj_123",
	Issuer:    "https://app.example.com/oauth/proj_123",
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
// since the back channel is none of them. Its client is looked up in the
// newest deployment to the token's issuer (ADR 081 §10).
func TestUserinfoAnswersTheSubject(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		method, path  string
		authorization string
		form          url.Values
		wantCall      verifierCall
		platform      bool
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
			// The library reads the header only for the Bearer scheme, so
			// the token still came one way.
			name:          "basic_header_and_form_body",
			method:        http.MethodPost,
			path:          userinfoPath,
			authorization: "Basic d2ViOnNlY3JldA==",
			form:          url.Values{"access_token": {"the-token"}},
			wantCall:      verifierCall{ProjectID: "proj_123", Token: "the-token"},
		},
		{
			// The platform project has one issuer, and its token names it.
			name:          "platform",
			method:        http.MethodGet,
			path:          "/oauth/userinfo",
			authorization: "Bearer the-token",
			wantCall:      verifierCall{ProjectID: domain.PlatformProjectID, Issuer: "https://api.example.com/oauth", Token: "the-token"},
			platform:      true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tokens := &accessTokens{token: forClient}
			issuers := &issuerSettings{settings: servedAt}
			lookups := &clientLookups{clients: clients{"web": {}}}
			mux := newMux(t, Config{PlatformEnabled: true, Settings: issuers, Clients: lookups, AccessTokens: tokens.verifiers})

			rec := askUserinfo(t, mux, tt.method, tt.path, tt.authorization, tt.form)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
			assert.JSONEq(t, `{"sub":"user_1"}`, rec.Body.String())
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
			assert.Equal(t, []verifierCall{tt.wantCall}, tokens.calls)
			assert.Equal(t, []Issuer{{ProjectID: tt.wantCall.ProjectID, URL: mustParseURL(t, forClient.Issuer), Platform: tt.platform}}, issuers.issuers)
			assert.Equal(t, []string{"dep_1"}, lookups.deploymentIDs)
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
		// settings and clients answer for the token's issuer: servedAt and
		// a client web when nil.
		settings      SettingsSource
		clients       ClientResolver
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
			name:          "bound_token_as_bearer",
			authorization: "Bearer" + " the-token",
			token:         &service.AccessToken{ClientID: "web", Audience: []string{"web"}, KeyThumbprint: "key_1"},
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_token", Description: refusal},
			wantChallenge: challenge,
			wantVerified:  true,
		},
		{
			name:          "bound_token_in_form",
			method:        http.MethodPost,
			form:          url.Values{"access_token": {"the-token"}},
			token:         &service.AccessToken{ClientID: "web", Audience: []string{"web"}, KeyThumbprint: "key_1"},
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
			// ADR 081 §10: the token's issuer no longer serves it.
			name:          "authorization_server_off",
			authorization: "Bearer the-token",
			settings:      settings{settings: Settings{Enabled: false}},
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_token", Description: refusal},
			wantChallenge: challenge,
			wantVerified:  true,
		},
		{
			name:          "client_gone",
			authorization: "Bearer the-token",
			clients:       clients{},
			wantStatus:    http.StatusUnauthorized,
			want:          tokenError{Error: "invalid_token", Description: refusal},
			wantChallenge: challenge,
			wantVerified:  true,
		},
		{
			name:          "client_document_not_admitted",
			authorization: "Bearer the-token",
			clients:       failing{err: domain.ErrClientDocumentNotAdmitted()},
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
			// The library reads a parameter's name in any case.
			name:          "token_in_the_url_in_another_case",
			path:          userinfoPath + "?ACCESS_TOKEN=the-token",
			authorization: "Bearer the-token",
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
			name:          "token_repeated_in_another_case",
			method:        http.MethodPost,
			form:          url.Values{"access_token": {"the-token"}, "ACCESS_TOKEN": {"another"}},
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
		{
			name:          "settings_unavailable",
			authorization: "Bearer the-token",
			settings:      settings{err: domain.ErrUnavailable()},
			wantStatus:    http.StatusServiceUnavailable,
			want:          tokenError{Error: "temporarily_unavailable"},
			wantVerified:  true,
		},
		{
			name:          "settings_fail",
			authorization: "Bearer the-token",
			settings:      settings{err: errors.New("boom")},
			wantStatus:    http.StatusInternalServerError,
			want:          tokenError{Error: "server_error"},
			wantVerified:  true,
		},
		{
			// The host of the client's document does not answer.
			name:          "client_document_unavailable",
			authorization: "Bearer the-token",
			clients:       failing{err: domain.ErrClientDocumentUnavailable("")},
			wantStatus:    http.StatusServiceUnavailable,
			want:          tokenError{Error: "temporarily_unavailable"},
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
			cfg := Config{Settings: tt.settings, Clients: tt.clients, AccessTokens: tokens.verifiers}
			if cfg.Settings == nil {
				cfg.Settings = servedAt
			}
			if cfg.Clients == nil {
				cfg.Clients = clients{"web": {}}
			}
			mux := newMux(t, cfg)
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

// A request with two Authorization headers is malformed: the library would
// take the token of the first and ignore the second. One whose first header
// is not Bearer the library refuses itself, as a request without a token.
func TestUserinfoRefusesARepeatedAuthorizationHeader(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"two_bearer_tokens":   {"Bearer the-token", "Bearer another"},
		"bearer_before_basic": {"Bearer the-token", "Basic d2ViOnNlY3JldA=="},
	}
	for name, headers := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokens := &accessTokens{token: forClient}
			mux := newMux(t, Config{Settings: servedAt, Clients: clients{"web": {}}, AccessTokens: tokens.verifiers})
			r := httptest.NewRequest(http.MethodGet, userinfoPath, nil)
			r.Host = "api.example.com"
			for _, header := range headers {
				r.Header.Add("Authorization", header)
			}
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, r)

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, tokenError{Error: "invalid_request", Description: "the Authorization header is repeated"}, decodeTokenError(t, rec))
			assert.Equal(t, `Bearer realm="oauth", error="invalid_request"`, rec.Header().Get("WWW-Authenticate"))
			assert.Empty(t, tokens.calls)
		})
	}
}

// Where the server does not serve userinfo, a request without a token names
// no challenge: no scheme is offered there.
func TestUnservedUserinfoNamesNoChallenge(t *testing.T) {
	t.Parallel()
	mux := newMux(t, Config{Clients: shop, AuthRequests: &codes{}})

	rec := send(t, mux, http.MethodGet, userinfoPath, "api.example.com", nil)

	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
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

// userSchemas answers every schema read with document, or err, and records
// the schema ids it was asked for.
type userSchemas struct {
	document string
	err      error

	mu   sync.Mutex
	read []string
}

func (u *userSchemas) GetSchema(_ context.Context, projectID, _, schemaID string) (*domain.JSONSchema, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.read = append(u.read, projectID+" "+schemaID)
	if u.err != nil {
		return nil, u.err
	}
	return &domain.JSONSchema{ProjectID: projectID, URL: schemaID, Schema: []byte(u.document)}, nil
}

// claimingSchema annotates a claim of every standard scope, email_verified,
// which the server never asserts, and department, which is no standard
// claim. nickname carries no x-claim.
const claimingSchema = `{
	"type": "object",
	"properties": {
		"email":         {"type": "string", "format": "email", "x-claim": "email"},
		"emailVerified": {"type": "boolean", "x-claim": "email_verified"},
		"givenName":     {"type": "string", "x-claim": "given_name"},
		"familyName":    {"type": "string", "x-claim": "family_name"},
		"nickname":      {"type": "string"},
		"phone":         {"type": "string", "x-claim": "phone_number"},
		"department":    {"type": "string", "x-claim": "department"},
		"home": {
			"type": "object",
			"x-claim": "address",
			"properties": {
				"street_address": {"type": "string"},
				"locality":       {"type": "string"},
				"country":        {"type": "string"}
			}
		}
	}
}`

// claimingUser holds a value for every property of claimingSchema.
var claimingUser = &domain.User{
	ID:        "user_1",
	SchemaURL: "sch_claims",
	Attributes: domain.AttributesFromMap(map[string]any{
		"email":         "ada@example.com",
		"emailVerified": true,
		"givenName":     "Ada",
		"familyName":    "Lovelace",
		"nickname":      "ada",
		"phone":         "+41 44 000 00 00",
		"department":    "Research",
		"home":          map[string]any{"street_address": "1 Analytical Way", "locality": "London", "country": "GB"},
	}),
}

// Each scope the token carries releases its standard claims from the
// properties whose x-claim names them (ADR 082 §6), and only those: no
// email_verified, which nothing verified, no claim the schema's x-claim
// invents, and no property without x-claim. A token with no scope that
// releases claims answers `sub` without reading the schema.
func TestUserinfoReleasesTheClaimsOfTheTokensScopes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		scopes []string
		schema string
		want   string
		// wantRead is whether userinfo read the user's schema.
		wantRead bool
	}{
		{
			name:     "profile",
			scopes:   []string{"profile"},
			schema:   claimingSchema,
			want:     `{"sub": "user_1", "given_name": "Ada", "family_name": "Lovelace"}`,
			wantRead: true,
		},
		{
			name:     "email",
			scopes:   []string{"email", "offline_access"},
			schema:   claimingSchema,
			want:     `{"sub": "user_1", "email": "ada@example.com"}`,
			wantRead: true,
		},
		{
			name:   "every_scope",
			scopes: []string{"profile", "email", "address", "phone"},
			schema: claimingSchema,
			want: `{
				"sub": "user_1",
				"given_name": "Ada",
				"family_name": "Lovelace",
				"email": "ada@example.com",
				"phone_number": "+41 44 000 00 00",
				"address": {"street_address": "1 Analytical Way", "locality": "London", "country": "GB"}
			}`,
			wantRead: true,
		},
		{
			name:   "no_scope_that_releases_claims",
			scopes: []string{"offline_access"},
			schema: claimingSchema,
			want:   `{"sub": "user_1"}`,
		},
		{
			name:   "no_scope",
			schema: claimingSchema,
			want:   `{"sub": "user_1"}`,
		},
		{
			// The default schema annotates no property.
			name:     "a_schema_without_x_claim",
			scopes:   []string{"profile", "email"},
			schema:   `{"type": "object", "properties": {"email": {"type": "string", "format": "email", "x-unique": "project"}}}`,
			want:     `{"sub": "user_1"}`,
			wantRead: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			token := *forClient
			token.Scopes = tt.scopes
			token.User = claimingUser
			schemas := &userSchemas{document: tt.schema}
			mux := newMux(t, Config{
				Settings:     servedAt,
				Clients:      clients{"web": {}},
				AccessTokens: (&accessTokens{token: &token}).verifiers,
				UserSchemas:  schemas,
			})

			rec := askUserinfo(t, mux, http.MethodGet, userinfoPath, "Bearer the-token", nil)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.JSONEq(t, tt.want, rec.Body.String())
			if tt.wantRead {
				assert.Equal(t, []string{"proj_123 sch_claims"}, schemas.read, "the revision the user was written under")
			} else {
				assert.Empty(t, schemas.read)
			}
		})
	}
}

// A schema the server cannot read is a fault, never a refusal: the client
// keeps its token.
func TestUserinfoSchemaFaults(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		err        error
		wantStatus int
		want       tokenError
	}{
		{name: "unavailable", err: domain.ErrUnavailable(), wantStatus: http.StatusServiceUnavailable, want: tokenError{Error: "temporarily_unavailable"}},
		{name: "fails", err: domain.ErrInternal(errors.New("boom")), wantStatus: http.StatusInternalServerError, want: tokenError{Error: "server_error"}},
		{name: "gone", err: domain.ErrJSONSchemaNotFound(), wantStatus: http.StatusInternalServerError, want: tokenError{Error: "server_error"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			token := *forClient
			token.Scopes = []string{"email"}
			token.User = claimingUser
			mux := newMux(t, Config{
				Settings:     servedAt,
				Clients:      clients{"web": {}},
				AccessTokens: (&accessTokens{token: &token}).verifiers,
				UserSchemas:  &userSchemas{err: tt.err},
			})

			rec := askUserinfo(t, mux, http.MethodGet, userinfoPath, "Bearer the-token", nil)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
		})
	}
}
