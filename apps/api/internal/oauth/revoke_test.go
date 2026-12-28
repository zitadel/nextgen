package oauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

const revokePath = "/oauth/proj_local_123/revoke"

// projectKey signs as the project signs its access tokens; otherKey is a
// key the project does not hold.
var (
	projectKey, otherKey = newSigningKey("key_1"), newSigningKey("key_1")
	signedByProject      = signJWS(projectKey)
	signedElsewhere      = signJWS(otherKey)
)

func newSigningKey(kid string) jose.JSONWebKey {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return jose.JSONWebKey{Key: private, KeyID: kid, Algorithm: string(jose.EdDSA), Use: "sig"}
}

func signJWS(key jose.JSONWebKey) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA, Key: key}, nil)
	if err != nil {
		panic(err)
	}
	signed, err := signer.Sign([]byte(`{"sub":"user_1"}`))
	if err != nil {
		panic(err)
	}
	compact, err := signed.CompactSerialize()
	if err != nil {
		panic(err)
	}
	return compact
}

// revokeForm is a valid revocation request, with set applied; an empty value
// removes the parameter.
func revokeForm(set map[string]string) url.Values {
	form := url.Values{"token": {"the-refresh-token"}}
	for k, v := range set {
		if v == "" {
			form.Del(k)
			continue
		}
		form.Set(k, v)
	}
	return form
}

// A client revokes a refresh token it was issued (RFC 7009), authenticated
// as at the token endpoint and through the deployment that serves it now.
// The grant ends, and the answer is an empty 200.
func TestRevocationEndsTheGrant(t *testing.T) {
	t.Parallel()
	issuer := "https://app.example.com/oauth/proj_local_123"
	tests := []struct {
		name              string
		granted           domain.RefreshToken
		set               map[string]string
		user, password    string
		clients           ClientResolver
		settings          SettingsSource
		wantDeploymentIDs []string
	}{
		{
			name:              "confidential_client",
			granted:           domain.RefreshToken{ClientID: "web", GrantID: "refresh_1", Issuer: issuer},
			user:              "web",
			password:          clientSecret,
			wantDeploymentIDs: []string{"dep_1"},
		},
		{
			name:    "public_client",
			granted: domain.RefreshToken{ClientID: "native", GrantID: "refresh_1", Issuer: issuer},
			set:     map[string]string{"client_id": "native"},
		},
		{
			// RFC 7009 §2.1: the hint is only a hint.
			name:    "hint_says_access_token",
			granted: domain.RefreshToken{ClientID: "native", GrantID: "refresh_1", Issuer: issuer},
			set:     map[string]string{"client_id": "native", "token_type_hint": "access_token"},
		},
		{
			name:              "declared_client",
			granted:           domain.RefreshToken{ClientID: "shop", GrantID: "refresh_1", Issuer: issuer},
			user:              "shop",
			password:          clientSecret,
			clients:           declaredRefresher{},
			wantDeploymentIDs: []string{"dep_1"},
		},
		{
			// The issuer's authorization server is off: its grants cannot be
			// used, and the client may still end them.
			name:     "issuer_off",
			granted:  domain.RefreshToken{ClientID: "native", GrantID: "refresh_1", Issuer: issuer},
			set:      map[string]string{"client_id": "native"},
			settings: settings{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &refreshes{granted: tt.granted}
			resolver := &recording{ClientResolver: refreshers}
			if tt.clients != nil {
				resolver.ClientResolver = tt.clients
			}
			cfg := Config{Settings: deployed, Clients: resolver, RefreshTokens: store}
			if tt.settings != nil {
				cfg.Settings = tt.settings
			}
			mux := newMux(t, cfg)

			rec := postToken(t, mux, http.MethodPost, revokePath, revokeForm(tt.set), tt.user, tt.password)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Empty(t, rec.Body.String())
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Equal(t, []string{"proj_local_123 the-refresh-token"}, store.opened)
			assert.Equal(t, []domain.RefreshToken{tt.granted}, store.revoked)
			assert.Equal(t, []string{domain.AuthTokenRevokedReasonClientRevoked}, store.reasons)
			assert.Equal(t, tt.wantDeploymentIDs, resolver.deploymentIDs)
		})
	}
}

// What is not a live refresh token of the client's is refused or answered
// without ending anything, and a server fault is never answered as done:
// a client that reads 200 forgets a grant that still stands.
func TestRevocationRefusals(t *testing.T) {
	t.Parallel()
	native := domain.RefreshToken{ClientID: "native", GrantID: "refresh_1", Issuer: "https://app.example.com/oauth/proj_local_123"}
	tests := []struct {
		name           string
		granted        domain.RefreshToken
		set            map[string]string
		user, password string
		openErr        error
		revokeErr      error
		settings       SettingsSource
		clients        ClientResolver
		admitErr       error
		keysErr        error
		noStore        bool
		wantStatus     int
		// want is the error body; none for a 200.
		want        *tokenError
		wantRevoked bool
	}{
		{
			// RFC 7009 §2.2: an invalid token is answered as revoked.
			name:       "token_invalid",
			set:        map[string]string{"client_id": "native"},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusOK,
		},
		{
			// RFC 7009 §2.1: the client authenticates for an invalid token
			// too, so the answer tells nobody without credentials whether a
			// token is live.
			name:       "token_invalid_unknown_client",
			set:        map[string]string{"client_id": "nobody"},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusUnauthorized,
			want:       &tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"},
		},
		{
			name:       "token_invalid_wrong_secret",
			user:       "web",
			password:   "wrong",
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusUnauthorized,
			want:       &tokenError{Error: "invalid_client", Description: "client authentication failed"},
		},
		{
			// The back channel is under the server's own base, no customer
			// project's issuer: a declared client authenticates for a token
			// that names no deployment through the project's newest primary
			// deployment, where its secret is a variable.
			name:       "token_invalid_declared_client",
			user:       "shop",
			password:   clientSecret,
			openErr:    domain.ErrRefreshTokenInvalid(),
			clients:    declaredRefresher{},
			admitErr:   domain.ErrOriginNotFound(),
			settings:   primarySettings{primary: Settings{Enabled: true, DeploymentID: "dep_1"}},
			wantStatus: http.StatusOK,
		},
		{
			name:       "token_invalid_declared_client_wrong_secret",
			user:       "shop",
			password:   "wrong",
			openErr:    domain.ErrRefreshTokenInvalid(),
			clients:    declaredRefresher{},
			admitErr:   domain.ErrOriginNotFound(),
			settings:   primarySettings{primary: Settings{Enabled: true, DeploymentID: "dep_1"}},
			wantStatus: http.StatusUnauthorized,
			want:       &tokenError{Error: "invalid_client", Description: "client authentication failed"},
		},
		{
			name:       "token_invalid_primary_unavailable",
			user:       "shop",
			password:   clientSecret,
			openErr:    domain.ErrRefreshTokenInvalid(),
			clients:    declaredRefresher{},
			admitErr:   domain.ErrOriginNotFound(),
			settings:   primarySettings{err: domain.ErrUnavailable()},
			wantStatus: http.StatusServiceUnavailable,
			want:       &tokenError{Error: "temporarily_unavailable"},
		},
		{
			// A broken Basic header is a failed authentication: 401, as at
			// the token endpoint.
			name:       "token_invalid_broken_basic_header",
			user:       "%zz",
			password:   "x",
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusUnauthorized,
			want:       &tokenError{Error: "invalid_client", Description: "client authentication failed"},
		},
		{
			name:       "token_invalid_confidential_client_without_its_secret",
			set:        map[string]string{"client_id": "web"},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusUnauthorized,
			want:       &tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"},
		},
		{
			name:       "grant_not_served",
			set:        map[string]string{"client_id": "native"},
			noStore:    true,
			wantStatus: http.StatusOK,
		},
		{
			// An access token is not stored, so it cannot be revoked by
			// itself (RFC 7009 §2.2.1).
			name:       "access_token",
			set:        map[string]string{"client_id": "native", "token": signedByProject},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusBadRequest,
			want:       &tokenError{Error: "unsupported_token_type", Description: "only a refresh token can be revoked; revoke the refresh token of its grant"},
		},
		{
			// Two dots make no access token: only the project's signature
			// does.
			name:       "jws_another_key_signed",
			set:        map[string]string{"client_id": "native", "token": signedElsewhere},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusOK,
		},
		{
			name:       "three_parts_that_are_no_token",
			set:        map[string]string{"client_id": "native", "token": "not.a.token"},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusOK,
		},
		{
			// RFC 7009 §2.1: the hint is only a hint.
			name:       "invalid_token_hinted_as_access_token",
			set:        map[string]string{"client_id": "native", "token_type_hint": "access_token"},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusOK,
		},
		{
			name:       "signing_keys_unavailable",
			set:        map[string]string{"client_id": "native", "token": signedByProject},
			openErr:    domain.ErrRefreshTokenInvalid(),
			keysErr:    domain.ErrUnavailable(),
			wantStatus: http.StatusServiceUnavailable,
			want:       &tokenError{Error: "temporarily_unavailable"},
		},
		{
			// RFC 7009 §2.1: a client revokes only its own tokens.
			name:       "token_of_another_client",
			granted:    domain.RefreshToken{ClientID: "web", GrantID: "refresh_1", Issuer: native.Issuer},
			set:        map[string]string{"client_id": "native"},
			wantStatus: http.StatusBadRequest,
			want:       &tokenError{Error: "invalid_grant", Description: "the token was not issued to this client"},
		},
		{
			name:       "confidential_client_without_its_secret",
			granted:    domain.RefreshToken{ClientID: "web", GrantID: "refresh_1", Issuer: native.Issuer},
			set:        map[string]string{"client_id": "web"},
			wantStatus: http.StatusUnauthorized,
			want:       &tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"},
		},
		{
			name:       "wrong_secret",
			granted:    domain.RefreshToken{ClientID: "web", GrantID: "refresh_1", Issuer: native.Issuer},
			user:       "web",
			password:   "wrong",
			wantStatus: http.StatusUnauthorized,
			want:       &tokenError{Error: "invalid_client", Description: "client authentication failed"},
		},
		{
			name:       "no_token",
			set:        map[string]string{"client_id": "native", "token": ""},
			wantStatus: http.StatusBadRequest,
			want:       &tokenError{Error: "invalid_request", Description: "token missing"},
		},
		{
			name:       "open_unavailable",
			set:        map[string]string{"client_id": "native"},
			openErr:    domain.ErrUnavailable(),
			wantStatus: http.StatusServiceUnavailable,
			want:       &tokenError{Error: "temporarily_unavailable"},
		},
		{
			name:       "settings_fail",
			set:        map[string]string{"client_id": "native"},
			settings:   settings{err: domain.ErrInternal(errors.New("boom"))},
			wantStatus: http.StatusInternalServerError,
			want:       &tokenError{Error: "server_error"},
		},
		{
			name:        "revoke_unavailable",
			set:         map[string]string{"client_id": "native"},
			revokeErr:   domain.ErrUnavailable(),
			wantStatus:  http.StatusServiceUnavailable,
			want:        &tokenError{Error: "temporarily_unavailable"},
			wantRevoked: true,
		},
		{
			name:        "revoke_fails",
			set:         map[string]string{"client_id": "native"},
			revokeErr:   domain.ErrInternal(errors.New("boom")),
			wantStatus:  http.StatusInternalServerError,
			want:        &tokenError{Error: "server_error"},
			wantRevoked: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			granted := tt.granted
			if granted.ClientID == "" {
				granted = native
			}
			store := &refreshes{granted: granted, openErr: tt.openErr, revokeErr: tt.revokeErr}
			keys := &signingKeys{keys: map[string][]jose.JSONWebKey{"proj_local_123": {projectKey.Public()}}, err: tt.keysErr}
			cfg := Config{Settings: deployed, Clients: refreshers, RefreshTokens: store, SigningKeys: keys}
			if tt.settings != nil {
				cfg.Settings = tt.settings
			}
			if tt.clients != nil {
				cfg.Clients = tt.clients
			}
			if tt.admitErr != nil {
				cfg.Admission = &admission{err: tt.admitErr}
			}
			if tt.noStore {
				cfg.RefreshTokens = nil
			}
			mux := newMux(t, cfg)

			rec := postToken(t, mux, http.MethodPost, revokePath, revokeForm(tt.set), tt.user, tt.password)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if rec.Code == http.StatusUnauthorized && tt.user != "" {
				assert.Equal(t, `Basic realm="oauth"`, rec.Header().Get("WWW-Authenticate"), "RFC 6749 §5.2 challenges a client that sent Basic credentials")
			}
			if tt.want == nil {
				assert.Empty(t, rec.Body.String())
			} else {
				assert.Equal(t, *tt.want, decodeTokenError(t, rec))
			}
			if tt.wantRevoked {
				assert.Len(t, store.revoked, 1)
			} else {
				assert.Empty(t, store.revoked, "no grant is ended")
			}
		})
	}
}

// RFC 7009 §2.1 sends the request as a form POST, and the credentials stay
// out of the URL as at the token endpoint.
func TestRevocationMethod(t *testing.T) {
	t.Parallel()
	store := &refreshes{granted: domain.RefreshToken{ClientID: "native", Issuer: "https://app.example.com/oauth/proj_local_123"}}
	mux := newMux(t, Config{Settings: deployed, Clients: refreshers, RefreshTokens: store})

	rec := postToken(t, mux, http.MethodGet, revokePath+"?"+revokeForm(map[string]string{"client_id": "native"}).Encode(), nil, "", "")

	assert.GreaterOrEqual(t, rec.Code, 400, rec.Body.String())
	assert.Empty(t, store.revoked)
}

// primarySettings is a SettingsSource whose project's newest primary
// deployment answers primary; no issuer has settings of its own.
type primarySettings struct {
	primary Settings
	err     error
}

func (primarySettings) Get(context.Context, Issuer) (Settings, error) { return Settings{}, nil }

func (s primarySettings) Primary(context.Context, string) (Settings, error) { return s.primary, s.err }
