package oauth

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	tokenPath    = "/oauth/proj_123/token"
	clientSecret = "s3cret"
	// specialSecret has the characters HTTP Basic URL-encodes (RFC 6749
	// section 2.3.1).
	specialSecret = "p@ss:w%rd +/&="
	// verifier is the PKCE verifier of RFC 7636 appendix B.
	verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
)

// AuthenticateClient knows clientSecret and specialSecret for every client
// of the fake. Its clients are registered, so it ignores deploymentID.
func (c clients) AuthenticateClient(ctx context.Context, projectID, _, clientID, secret string) (*service.ServedApplicationClient, error) {
	doc, err := c.Client(ctx, projectID, "", clientID)
	if err != nil {
		return nil, err
	}
	if secret != clientSecret && secret != specialSecret {
		return nil, domain.ErrApplicationClientSecretInvalid()
	}
	return &service.ServedApplicationClient{Document: doc}, nil
}

func (f failing) AuthenticateClient(context.Context, string, string, string, string) (*service.ServedApplicationClient, error) {
	return nil, f.err
}

// RedeemCode is never reached in the authorization endpoint's tests.
func (a *authRequests) RedeemCode(context.Context, service.RedeemCodeInput) (service.IssuedTokens, error) {
	return service.IssuedTokens{}, errors.New("authRequests redeems no codes")
}

// declared is a ClientResolver for client shop as a deployment declares it.
// It answers each deployment a code may name as the service does: dep_1
// serves the client, dep_revoked has a revoked release, any other is not a
// deployment of the project, and none leaves the client unserved.
type declared struct{}

func (declared) Client(context.Context, string, string, string) (domain.ApplicationClientDocument, error) {
	return shop["shop"], nil
}

func (declared) AuthenticateClient(_ context.Context, _, deploymentID, clientID, secret string) (*service.ServedApplicationClient, error) {
	switch deploymentID {
	case "dep_1":
	case "":
		return nil, domain.ErrReleaseNotDeployed(nil)
	case "dep_revoked":
		return nil, domain.ErrReleaseRevoked()
	default:
		return nil, domain.ErrDeploymentNotFound()
	}
	if clientID != "shop" {
		return nil, domain.ErrApplicationClientNotFound()
	}
	if secret != clientSecret {
		return nil, domain.ErrApplicationClientSecretInvalid()
	}
	return &service.ServedApplicationClient{Document: shop["shop"]}, nil
}

// recording is a ClientResolver that records the project and the deployment
// each authentication names.
type recording struct {
	ClientResolver
	projectIDs    []string
	deploymentIDs []string
}

func (r *recording) AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*service.ServedApplicationClient, error) {
	r.projectIDs = append(r.projectIDs, projectID)
	r.deploymentIDs = append(r.deploymentIDs, deploymentID)
	return r.ClientResolver.AuthenticateClient(ctx, projectID, deploymentID, clientID, secret)
}

// codes is a fake AuthRequestStore that records the redemptions it gets and
// answers each with token and expiresIn, with refresh and scopes when set,
// or with err.
type codes struct {
	got       []service.RedeemCodeInput
	token     string
	expiresIn time.Duration
	refresh   string
	scopes    []string
	err       error
}

func (c *codes) Create(context.Context, *domain.AuthRequest) (string, error) {
	return "", errors.New("codes stores no requests")
}

func (c *codes) RedeemCode(_ context.Context, input service.RedeemCodeInput) (service.IssuedTokens, error) {
	c.got = append(c.got, input)
	if c.err != nil {
		return service.IssuedTokens{}, c.err
	}
	return service.IssuedTokens{AccessToken: domain.NewSecret(c.token), ExpiresIn: c.expiresIn, RefreshToken: domain.NewSecret(c.refresh), Scopes: c.scopes}, nil
}

// tokenForm is a valid code exchange, with set applied; an empty value
// removes the parameter.
func tokenForm(set map[string]string) url.Values {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {"the-code"},
		"redirect_uri":  {callback},
		"code_verifier": {verifier},
	}
	for k, v := range set {
		if v == "" {
			form.Del(k)
			continue
		}
		form.Set(k, v)
	}
	return form
}

// postToken sends form to path as a back-channel request, with HTTP Basic
// authentication when user is set.
func postToken(t *testing.T, h http.Handler, method, path string, form url.Values, user, password string) *httptest.ResponseRecorder {
	t.Helper()
	authorization := ""
	if user != "" {
		authorization = "Basic " + base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(user)+":"+url.QueryEscape(password)))
	}
	return sendToken(t, h, method, path, form, authorization)
}

// sendToken sends form to path as a back-channel request, with authorization
// as its Authorization header when set.
func sendToken(t *testing.T, h http.Handler, method, path string, form url.Values, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Host = "api.example.com"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// tokenError is the error body of the token endpoint.
type tokenError struct {
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

func decodeTokenError(t *testing.T, rec *httptest.ResponseRecorder) tokenError {
	t.Helper()
	var body tokenError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body
}

// A client authenticated with its secret, in the Authorization header or in
// the form, exchanges a code for an access token. Only the access token, its
// type and its lifetime are answered.
func TestTokenExchangesACode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		path           string
		platform       bool
		set            map[string]string
		user, password string
		wantProjectID  string
		// expiresIn is what the store answers; the token lives AccessTokenTTL
		// when unset.
		expiresIn     time.Duration
		wantExpiresIn float64
		// clients replaces shop when set.
		clients ClientResolver
		// wantDeploymentID is the deployment the authentication is asked for:
		// the one the code names.
		wantDeploymentID string
	}{
		{name: "client_secret_basic", user: "shop", password: clientSecret},
		{
			// The library URL-decodes a Basic secret (RFC 6749 section 2.3.1).
			name:     "secret_with_special_characters",
			user:     "shop",
			password: specialSecret,
		},
		{
			// A registered client ignores the deployment the code names.
			name:             "registered_client_with_a_deployment_in_the_code",
			set:              map[string]string{"code": "dep_1.the-code"},
			user:             "shop",
			password:         clientSecret,
			wantDeploymentID: "dep_1",
		},
		{
			// A declared client is served by the deployment its code names.
			name:             "declared_client",
			set:              map[string]string{"code": "dep_1.the-code"},
			user:             "shop",
			password:         clientSecret,
			clients:          declared{},
			wantDeploymentID: "dep_1",
		},
		{
			// The session expires first: expires_in is its rest, in whole
			// seconds rounded down.
			name:          "session_expires_first",
			user:          "shop",
			password:      clientSecret,
			expiresIn:     2*time.Minute + 999*time.Millisecond,
			wantExpiresIn: 120,
		},
		{name: "client_secret_post", set: map[string]string{"client_id": "shop", "client_secret": clientSecret}},
		{name: "without_pkce", set: map[string]string{"code_verifier": ""}, user: "shop", password: clientSecret},
		// The empty tenant is the platform project's issuer.
		{name: "platform_issuer", path: "/oauth/token", platform: true, user: "shop", password: clientSecret, wantProjectID: domain.PlatformProjectID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &codes{token: "the-access-token", expiresIn: cmp.Or(tt.expiresIn, domain.AccessTokenTTL)}
			resolver := &recording{ClientResolver: shop}
			if tt.clients != nil {
				resolver.ClientResolver = tt.clients
			}
			mux := newMux(t, Config{PlatformEnabled: tt.platform, Clients: resolver, AuthRequests: store})
			path := tokenPath
			if tt.path != "" {
				path = tt.path
			}
			wantProjectID := "proj_123"
			if tt.wantProjectID != "" {
				wantProjectID = tt.wantProjectID
			}

			rec := postToken(t, mux, http.MethodPost, path, tokenForm(tt.set), tt.user, tt.password)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Equal(t, "no-cache", rec.Header().Get("Pragma"), "RFC 6749 section 5.1")
			var body map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, map[string]any{
				"access_token": "the-access-token",
				"token_type":   "Bearer",
				"expires_in":   cmp.Or(tt.wantExpiresIn, 300),
			}, body, "no scope, refresh_token or id_token")
			wantVerifier := verifier
			if _, ok := tt.set["code_verifier"]; ok {
				wantVerifier = ""
			}
			assert.Equal(t, []string{wantProjectID}, resolver.projectIDs, "the client is looked up in the path's project")
			assert.Equal(t, []string{tt.wantDeploymentID}, resolver.deploymentIDs)
			assert.Equal(t, []service.RedeemCodeInput{{
				ProjectID:    wantProjectID,
				ClientID:     "shop",
				Code:         cmp.Or(tt.set["code"], "the-code"),
				RedirectURI:  callback,
				CodeVerifier: wantVerifier,
				Confidential: true,
			}}, store.got)
		})
	}
}

// A request that was granted offline_access is answered with a refresh token
// beside the access token, and with the scopes that were granted. The
// resource the token request names goes to the store, which compares it
// with the authorization request's.
func TestTokenAnswersARefreshTokenAndTheScopes(t *testing.T) {
	t.Parallel()
	store := &codes{token: "the-access-token", expiresIn: domain.AccessTokenTTL, refresh: "the-refresh-token", scopes: []string{"user.read", "offline_access"}}
	mux := newMux(t, Config{Clients: shop, AuthRequests: store})

	rec := postToken(t, mux, http.MethodPost, tokenPath, tokenForm(map[string]string{"resource": "https://api.example.com/api/v1/mcp"}), "shop", clientSecret)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, map[string]any{
		"access_token":  "the-access-token",
		"token_type":    "Bearer",
		"expires_in":    float64(300),
		"refresh_token": "the-refresh-token",
		"scope":         "user.read offline_access",
	}, body)
	require.Len(t, store.got, 1)
	assert.Equal(t, "https://api.example.com/api/v1/mcp", store.got[0].Resource)
}

// The platform project's issuer reads the resource a code exchange names as
// it read the authorization request's: a URL below the MCP endpoint is the
// endpoint, which the store compares with what the request stored. A
// customer project's issuer narrows nothing.
func TestTokenReadsAURLBelowTheMCPEndpointAsTheEndpoint(t *testing.T) {
	t.Parallel()
	const narrowed = "https://api.example.com/api/v1/mcp/x/users/readonly"
	for _, tt := range []struct {
		name     string
		path     string
		platform bool
		want     string
	}{
		{name: "the platform project's issuer", path: "/oauth/token", platform: true, want: "https://api.example.com/api/v1/mcp"},
		{name: "a customer project's issuer", path: tokenPath, want: narrowed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &codes{token: "the-access-token", expiresIn: domain.AccessTokenTTL}
			mux := newMux(t, Config{PlatformEnabled: tt.platform, Clients: shop, AuthRequests: store, PlatformAPI: platformAPI})

			rec := postToken(t, mux, http.MethodPost, tt.path, tokenForm(map[string]string{"resource": narrowed}), "shop", clientSecret)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Len(t, store.got, 1)
			assert.Equal(t, tt.want, store.got[0].Resource)
		})
	}
}

// A public client holds no secret: it exchanges its code with its client ID
// alone, and PKCE proves it (ADR 082 §2). A confidential client that sends
// no secret is refused, and so is a secret for a public client.
func TestTokenPublicClient(t *testing.T) {
	t.Parallel()
	resolver := clients{
		"native": {Type: "public", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"http://127.0.0.1/callback"}},
		"shop":   shop["shop"],
	}
	t.Run("exchanges a code without a secret", func(t *testing.T) {
		t.Parallel()
		store := &codes{token: "the-access-token", expiresIn: domain.AccessTokenTTL}
		mux := newMux(t, Config{Clients: resolver, AuthRequests: store})

		rec := postToken(t, mux, http.MethodPost, tokenPath, tokenForm(map[string]string{"client_id": "native", "redirect_uri": "http://127.0.0.1:51004/callback"}), "", "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Len(t, store.got, 1)
		assert.Equal(t, "native", store.got[0].ClientID)
		assert.Equal(t, verifier, store.got[0].CodeVerifier)
		assert.False(t, store.got[0].Confidential, "the grant it starts refreshes without a secret")
	})
	// A confidential client and an unknown one get the same answer, so the
	// endpoint does not tell which client IDs exist.
	for name, clientID := range map[string]string{"a confidential client needs its secret": "shop", "an unknown client": "nobody"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := &codes{token: "the-access-token"}
			mux := newMux(t, Config{Clients: resolver, AuthRequests: store})

			rec := postToken(t, mux, http.MethodPost, tokenPath, tokenForm(map[string]string{"client_id": clientID}), "", "")

			require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
			assert.Equal(t, tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"}, decodeTokenError(t, rec))
			assert.Empty(t, store.got)
		})
	}
	t.Run("a lookup that fails is a fault, with or without a secret", func(t *testing.T) {
		t.Parallel()
		mux := newMux(t, Config{Clients: failing{err: domain.ErrUnavailable()}, AuthRequests: &codes{}})

		rec := postToken(t, mux, http.MethodPost, tokenPath, tokenForm(map[string]string{"client_id": "native"}), "", "")

		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Equal(t, "temporarily_unavailable", decodeTokenError(t, rec).Error)
	})
	t.Run("a public client has no secret to send", func(t *testing.T) {
		t.Parallel()
		store := &codes{token: "the-access-token"}
		mux := newMux(t, Config{Clients: publicOnly{resolver}, AuthRequests: store})

		rec := postToken(t, mux, http.MethodPost, tokenPath, tokenForm(nil), "native", clientSecret)

		require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
		assert.Equal(t, "invalid_client", decodeTokenError(t, rec).Error)
		assert.Empty(t, store.got)
	})
}

// A client with a document whose document cannot be used is refused like
// any client that fails to authenticate. One whose document's host does not
// answer is asked to try again: a client that read a refusal there would
// drop a grant that still stands.
func TestTokenClientWithADocument(t *testing.T) {
	t.Parallel()
	const clientID = "https://client.example.com/oauth/client-metadata.json"
	tests := []struct {
		name       string
		err        error
		wantStatus int
		want       tokenError
	}{
		{
			name: "the document describes no client", err: domain.ErrClientDocumentInvalid("the document's host answered 404, not 200"),
			wantStatus: http.StatusUnauthorized, want: tokenError{Error: "invalid_client", Description: "client authentication failed"},
		},
		{
			name: "its host does not answer", err: domain.ErrClientDocumentUnavailable("the document's host did not answer in time"),
			wantStatus: http.StatusServiceUnavailable, want: tokenError{Error: "temporarily_unavailable"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &codes{token: "the-access-token"}
			mux := newMux(t, Config{Clients: failing{err: tt.err}, AuthRequests: store})

			rec := postToken(t, mux, http.MethodPost, tokenPath, tokenForm(map[string]string{"client_id": clientID}), "", "")

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Empty(t, store.got)
		})
	}
}

// publicOnly authenticates as the service does: a public client has no
// secret, so any secret sent for it is wrong.
type publicOnly struct{ clients }

func (p publicOnly) AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*service.ServedApplicationClient, error) {
	if doc, err := p.Client(ctx, projectID, deploymentID, clientID); err == nil && doc.IsPublic() {
		return nil, domain.ErrApplicationClientSecretInvalid()
	}
	return p.clients.AuthenticateClient(ctx, projectID, deploymentID, clientID, secret)
}

// A client that does not authenticate is refused before its code is read.
// An unknown client and a wrong secret get the same answer, so the endpoint
// does not tell which client IDs exist. A 401 names the Basic scheme
// (RFC 6749 §5.2).
func TestTokenRefusesTheClient(t *testing.T) {
	t.Parallel()
	refused := tokenError{Error: "invalid_client", Description: "client authentication failed"}
	tests := []struct {
		name           string
		path           string
		set            map[string]string
		user, password string
		clients        ClientResolver
		wantStatus     int
		want           tokenError
		// authorization is sent as the Authorization header when set.
		authorization string
		// wantDeploymentIDs, when set, are the deployments the authentications
		// were asked for.
		wantDeploymentIDs []string
		// wantChallenge expects the Basic challenge: only a 401 to Basic
		// credentials gets it.
		wantChallenge bool
	}{
		{name: "unknown_client_basic", user: "nobody", password: clientSecret, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true},
		{name: "wrong_secret_basic", user: "shop", password: "wrong", wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true},
		{name: "unknown_client_post", set: map[string]string{"client_id": "nobody", "client_secret": clientSecret}, wantStatus: http.StatusUnauthorized, want: refused},
		{name: "wrong_secret_post", set: map[string]string{"client_id": "shop", "client_secret": "wrong"}, wantStatus: http.StatusUnauthorized, want: refused},
		{
			// Another scheme is not Basic credentials: no challenge.
			name:          "wrong_secret_post_with_bearer_header",
			set:           map[string]string{"client_id": "shop", "client_secret": "wrong"},
			authorization: "Bearer x",
			wantStatus:    http.StatusUnauthorized,
			want:          refused,
		},
		// A declared client is served only by the deployment its code names,
		// so a request that names none that serves it gets the answer of an
		// unknown client.
		{name: "declared_without_code", set: map[string]string{"code": ""}, user: "shop", password: clientSecret, clients: declared{}, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true, wantDeploymentIDs: []string{""}},
		{name: "declared_code_without_deployment", user: "shop", password: clientSecret, clients: declared{}, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true, wantDeploymentIDs: []string{""}},
		{
			// A NUL byte is text no dialect stores: the deployment is not
			// looked up.
			name: "declared_deployment_not_storable", set: map[string]string{"code": "dep\x001.the-code"}, user: "shop", password: clientSecret,
			clients: declared{}, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true, wantDeploymentIDs: []string{""},
		},
		{
			name: "declared_deployment_too_long", set: map[string]string{"code": strings.Repeat("d", 65) + ".the-code"}, user: "shop", password: clientSecret,
			clients: declared{}, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true, wantDeploymentIDs: []string{""},
		},
		{
			name: "declared_unknown_deployment", set: map[string]string{"code": "dep_gone.the-code"}, user: "shop", password: clientSecret,
			clients: declared{}, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true, wantDeploymentIDs: []string{"dep_gone"},
		},
		{
			// Only an authorization code names a deployment; another grant
			// with a stray code names none.
			name: "declared_other_grant_with_a_code", set: map[string]string{"grant_type": "client_credentials", "code": "dep_1.the-code"}, user: "shop", password: clientSecret,
			clients: declared{}, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true, wantDeploymentIDs: []string{""},
		},
		{
			name: "declared_release_revoked", set: map[string]string{"code": "dep_revoked.the-code"}, user: "shop", password: clientSecret,
			clients: declared{}, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true, wantDeploymentIDs: []string{"dep_revoked"},
		},
		{
			name: "declared_wrong_secret", set: map[string]string{"code": "dep_1.the-code"}, user: "shop", password: "wrong",
			clients: declared{}, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true, wantDeploymentIDs: []string{"dep_1"},
		},
		{
			name:       "no_secret",
			set:        map[string]string{"client_id": "shop"},
			wantStatus: http.StatusUnauthorized,
			want:       tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"},
		},
		{
			name:       "client_assertion",
			set:        map[string]string{"client_id": "shop", "client_assertion": "a.b.c", "client_assertion_type": "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
			wantStatus: http.StatusUnauthorized,
			want:       tokenError{Error: "invalid_client", Description: "client assertions are not supported"},
		},
		{
			// The client ID is never looked up: a NUL byte is text no
			// dialect stores, and the resolver would answer a 500.
			name:       "client_id_with_nul",
			set:        map[string]string{"client_id": "sh\x00op", "client_secret": clientSecret},
			clients:    failing{err: errors.New("the resolver must not be called")},
			wantStatus: http.StatusUnauthorized,
			want:       refused,
		},
		{
			// No client holds an ID longer than application.json allows.
			name:       "client_id_too_long",
			set:        map[string]string{"client_id": strings.Repeat("a", 256), "client_secret": clientSecret},
			clients:    failing{err: errors.New("the resolver must not be called")},
			wantStatus: http.StatusUnauthorized,
			want:       refused,
		},
		{
			// A revoked release serves no client.
			name:       "release_revoked",
			user:       "shop",
			password:   clientSecret,
			clients:    failing{err: domain.ErrReleaseRevoked()},
			wantStatus: http.StatusUnauthorized,
			want:       refused, wantChallenge: true,
		},
		{name: "project_id_malformed", path: "/oauth/not-a-project/token", user: "shop", password: clientSecret, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true},
		{name: "platform_issuer_off", path: "/oauth/token", user: "shop", password: clientSecret, wantStatus: http.StatusUnauthorized, want: refused, wantChallenge: true},
		{
			name:       "lookup_unavailable",
			user:       "shop",
			password:   clientSecret,
			clients:    failing{err: domain.ErrUnavailable()},
			wantStatus: http.StatusServiceUnavailable,
			want:       tokenError{Error: "temporarily_unavailable"},
		},
		{
			name:       "lookup_fails",
			user:       "shop",
			password:   clientSecret,
			clients:    failing{err: domain.ErrInternal(errors.New("boom"))},
			wantStatus: http.StatusInternalServerError,
			want:       tokenError{Error: "server_error"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &codes{token: "the-access-token"}
			resolver := &recording{ClientResolver: shop}
			if tt.clients != nil {
				resolver.ClientResolver = tt.clients
			}
			mux := newMux(t, Config{Clients: resolver, AuthRequests: store})
			path := tokenPath
			if tt.path != "" {
				path = tt.path
			}

			var rec *httptest.ResponseRecorder
			if tt.authorization != "" {
				rec = sendToken(t, mux, http.MethodPost, path, tokenForm(tt.set), tt.authorization)
			} else {
				rec = postToken(t, mux, http.MethodPost, path, tokenForm(tt.set), tt.user, tt.password)
			}

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Empty(t, store.got, "the code is not read")
			if tt.wantDeploymentIDs != nil {
				assert.Equal(t, tt.wantDeploymentIDs, resolver.deploymentIDs)
			}
			if tt.wantChallenge {
				assert.Equal(t, `Basic realm="oauth"`, rec.Header().Get("WWW-Authenticate"))
			} else {
				assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
			}
		})
	}
}

// A deleted project's clients stay stored until its purge, and the endpoint
// refuses them as those of a project that never was.
func TestTokenRefusesADeletedProject(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
	}{
		{"deleted", database.NewNoRowFoundError(nil), http.StatusUnauthorized, "invalid_client"},
		{"unreadable", errors.New("connection reset"), http.StatusInternalServerError, "server_error"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &codes{token: "the-access-token"}
			mux := newMux(t, Config{Clients: shop, AuthRequests: store, Projects: &projects{err: tt.err}})
			rec := postToken(t, mux, http.MethodPost, tokenPath, tokenForm(nil), "shop", clientSecret)
			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.wantError, decodeTokenError(t, rec).Error)
			assert.Empty(t, store.got, "the code is not read")
		})
	}
}

// A request the endpoint cannot read the same way as a filter in front of
// it is refused before the client is authenticated.
func TestTokenRefusesTheRequest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		method string
		form   url.Values
		// inQuery sends form in the URL query instead of the body.
		inQuery        bool
		user, password string
		// authorization replaces the Basic header built from user and
		// password when set.
		authorization string
		wantStatus    int
		wantError     string
	}{
		{
			// "shop:%zz": the library cannot URL-decode the secret. Its
			// invalid_client still leaves as a 401 with the challenge.
			name:          "basic_not_url_encoded",
			form:          tokenForm(nil),
			authorization: "Basic " + base64.StdEncoding.EncodeToString([]byte("shop:%zz")),
			wantStatus:    http.StatusUnauthorized,
			wantError:     "invalid_client",
		},
		{
			name:       "parameter_repeated",
			form:       url.Values{"grant_type": {"authorization_code"}, "code": {"a", "b"}, "redirect_uri": {callback}},
			user:       "shop",
			password:   clientSecret,
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid_request",
		},
		{
			// Two methods of client authentication at once (RFC 6749 §2.3).
			name:       "basic_and_post",
			form:       tokenForm(map[string]string{"client_id": "shop", "client_secret": clientSecret}),
			user:       "shop",
			password:   clientSecret,
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid_request",
		},
		{
			// A GET would carry the secret in the URL (RFC 6749 §3.2).
			name:       "get",
			method:     http.MethodGet,
			form:       tokenForm(nil),
			inQuery:    true,
			user:       "shop",
			password:   clientSecret,
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid_request",
		},
		{
			// The credentials must not be in the URL (RFC 6749 §2.3.1), even
			// on a POST.
			name:       "secret_in_query",
			form:       tokenForm(map[string]string{"client_id": "shop", "client_secret": clientSecret}),
			inQuery:    true,
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid_request",
		},
		{
			name:       "client_without_the_grant",
			form:       tokenForm(nil),
			user:       "no-codes",
			password:   clientSecret,
			wantStatus: http.StatusBadRequest,
			wantError:  "unauthorized_client",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &codes{token: "the-access-token"}
			mux := newMux(t, Config{Clients: shop, AuthRequests: store})
			method := cmp.Or(tt.method, http.MethodPost)
			path := tokenPath
			if tt.inQuery {
				path += "?" + tt.form.Encode()
				tt.form = nil
			}

			var rec *httptest.ResponseRecorder
			if tt.authorization != "" {
				rec = sendToken(t, mux, method, path, tt.form, tt.authorization)
			} else {
				rec = postToken(t, mux, method, path, tt.form, tt.user, tt.password)
			}

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.wantError, decodeTokenError(t, rec).Error)
			assert.Empty(t, store.got, "the code is not read")
			if tt.wantStatus == http.StatusUnauthorized {
				assert.Equal(t, `Basic realm="oauth"`, rec.Header().Get("WWW-Authenticate"))
			}
		})
	}
}

// Each refusal of the code is invalid_grant. The client learns the cause only
// for what it sent itself: the redirect_uri and the code_verifier. A server
// fault, whatever its code, is a 500, or a 503 when a retry may succeed.
func TestTokenRefusesTheCode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		err        error
		wantStatus int
		want       tokenError
	}{
		{
			name:       "code_invalid",
			err:        domain.ErrAuthCodeInvalid(),
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_grant", Description: "the code is invalid, expired or already used"},
		},
		{
			name:       "redirect_uri_mismatch",
			err:        domain.ErrAuthCodeRedirectURIMismatch(),
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_grant", Description: "redirect_uri does not match the authorization request"},
		},
		{
			name:       "code_verifier_missing",
			err:        domain.ErrAuthCodeVerifierMissing(),
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_grant", Description: "code_verifier is required"},
		},
		{
			name:       "code_verifier_invalid",
			err:        domain.ErrAuthCodeVerifierInvalid(),
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_grant", Description: "code_verifier does not match the code_challenge"},
		},
		{
			name:       "code_verifier_unexpected",
			err:        domain.ErrAuthCodeVerifierUnexpected(),
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_grant", Description: "code_verifier was sent, but the authorization request had no code_challenge"},
		},
		{
			// RFC 8707 §2.2: the token request may name the resource again,
			// and only the one the authorization request named.
			name:       "resource_mismatch",
			err:        domain.ErrAuthCodeResourceMismatch(),
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_target", Description: "resource does not match the authorization request"},
		},
		{
			name:       "unavailable",
			err:        domain.ErrUnavailable(),
			wantStatus: http.StatusServiceUnavailable,
			want:       tokenError{Error: "temporarily_unavailable"},
		},
		{
			// The signing key's encryption key is missing: a fault, though
			// not an internal error by its code.
			name:       "encryption_key_missing",
			err:        domain.ErrEncryptionKeyNotFound(),
			wantStatus: http.StatusInternalServerError,
			want:       tokenError{Error: "server_error"},
		},
		{
			name:       "internal",
			err:        domain.ErrInternal(errors.New("boom")),
			wantStatus: http.StatusInternalServerError,
			want:       tokenError{Error: "server_error"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &codes{err: tt.err}
			mux := newMux(t, Config{Clients: shop, AuthRequests: store})

			rec := postToken(t, mux, http.MethodPost, tokenPath, tokenForm(nil), "shop", clientSecret)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Len(t, store.got, 1)
		})
	}
}
