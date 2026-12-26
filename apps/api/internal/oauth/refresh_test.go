package oauth

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// refreshes is a fake RefreshStore. It opens every token as granted, or
// fails with openErr, answers every refresh with tokens or refreshErr and
// every revocation with revokeErr, recording what it is asked.
type refreshes struct {
	granted    domain.RefreshToken
	openErr    error
	tokens     service.IssuedTokens
	refreshErr error
	revokeErr  error
	opened     []string
	got        []service.RefreshInput
	revoked    []domain.RefreshToken
	reasons    []string
}

func (f *refreshes) Open(_ context.Context, projectID, sealed string) (*domain.RefreshToken, error) {
	f.opened = append(f.opened, projectID+" "+sealed)
	if f.openErr != nil {
		return nil, f.openErr
	}
	token := f.granted
	return &token, nil
}

func (f *refreshes) Refresh(_ context.Context, input service.RefreshInput) (service.IssuedTokens, error) {
	f.got = append(f.got, input)
	if f.refreshErr != nil {
		return service.IssuedTokens{}, f.refreshErr
	}
	return f.tokens, nil
}

func (f *refreshes) Revoke(_ context.Context, token *domain.RefreshToken, reason string) error {
	f.reasons = append(f.reasons, reason)
	f.revoked = append(f.revoked, *token)
	return f.revokeErr
}

// issuerSettings is a SettingsSource that records the issuers it is asked
// for.
type issuerSettings struct {
	settings
	issuers []Issuer
}

func (s *issuerSettings) Get(ctx context.Context, issuer Issuer) (Settings, error) {
	s.issuers = append(s.issuers, issuer)
	return s.settings.Get(ctx, issuer)
}

var (
	// refreshers are clients that may refresh: a confidential and a public
	// one, beside shop, which may not.
	refreshers = clients{
		"shop":   shop["shop"],
		"web":    {GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{callback}},
		"native": {Type: "public", GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{"http://127.0.0.1/callback"}},
	}
	refreshed = service.IssuedTokens{
		AccessToken:  domain.NewSecret("the-next-access-token"),
		ExpiresIn:    domain.AccessTokenTTL,
		RefreshToken: domain.NewSecret("the-next-refresh-token"),
		Scopes:       []string{"user.read", "offline_access"},
	}
)

// refreshForm is a valid refresh request, with set applied; an empty value
// removes the parameter.
func refreshForm(set map[string]string) url.Values {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"the-refresh-token"}}
	for k, v := range set {
		if v == "" {
			form.Del(k)
			continue
		}
		form.Set(k, v)
	}
	return form
}

// A refresh token is exchanged for a new access token and the refresh token
// that replaces it. The client is served by the newest deployment to the
// issuer its grant was given at (ADR 081 §10), which the endpoint reads from
// the token: a back-channel request names no issuer of its own.
func TestTokenRefreshes(t *testing.T) {
	t.Parallel()
	const api = "https://api.example.com/api/v1/mcp"
	tests := []struct {
		name           string
		path           string
		platform       bool
		granted        domain.RefreshToken
		set            map[string]string
		user, password string
		clients        ClientResolver
		wantIssuer     Issuer
		// wantDeploymentIDs are the deployments a secret was checked in; a
		// public client's is checked in none.
		wantDeploymentIDs []string
		wantInput         service.RefreshInput
	}{
		{
			name:              "confidential_client",
			granted:           domain.RefreshToken{ClientID: "web", Issuer: "https://app.example.com/oauth/proj_123", Scopes: []string{"offline_access"}},
			user:              "web",
			password:          clientSecret,
			wantIssuer:        Issuer{ProjectID: "proj_123", URL: &url.URL{Scheme: "https", Host: "app.example.com", Path: "/oauth/proj_123"}},
			wantDeploymentIDs: []string{"dep_1"},
			wantInput:         service.RefreshInput{ClientID: "web"},
		},
		{
			// A public client holds no secret: its client ID is all it sends.
			name:       "public_client",
			granted:    domain.RefreshToken{ClientID: "native", Issuer: "https://app.example.com/oauth/proj_123", Scopes: []string{"offline_access"}},
			set:        map[string]string{"client_id": "native"},
			wantIssuer: Issuer{ProjectID: "proj_123", URL: &url.URL{Scheme: "https", Host: "app.example.com", Path: "/oauth/proj_123"}},
			wantInput:  service.RefreshInput{ClientID: "native"},
		},
		{
			// A declared client's secret is a variable of the deployment
			// that serves it now, not of the one that served the sign-in.
			name:              "declared_client",
			granted:           domain.RefreshToken{ClientID: "shop", Issuer: "https://app.example.com/oauth/proj_123", Scopes: []string{"offline_access"}},
			user:              "shop",
			password:          clientSecret,
			clients:           declaredRefresher{},
			wantIssuer:        Issuer{ProjectID: "proj_123", URL: &url.URL{Scheme: "https", Host: "app.example.com", Path: "/oauth/proj_123"}},
			wantDeploymentIDs: []string{"dep_1"},
			wantInput:         service.RefreshInput{ClientID: "shop"},
		},
		{
			// The platform's grant is for its API: the scopes that API still
			// defines go with the refresh, so one it dropped leaves the grant.
			name:       "platform_api",
			path:       "/oauth/token",
			platform:   true,
			granted:    domain.RefreshToken{ClientID: "native", Issuer: "https://api.example.com/oauth", Resource: api, Scopes: []string{"user.read", "offline_access"}},
			set:        map[string]string{"client_id": "native", "resource": api},
			wantIssuer: Issuer{ProjectID: domain.PlatformProjectID, Platform: true, URL: &url.URL{Scheme: "https", Host: "api.example.com", Path: "/oauth"}},
			wantInput:  service.RefreshInput{ClientID: "native", Defined: []string{"team.read", "user.read", "user.write"}},
		},
		{
			// A client connected to a URL below the MCP endpoint names it
			// again, which is read as the endpoint its grant is for.
			name:       "below_the_mcp_endpoint",
			path:       "/oauth/token",
			platform:   true,
			granted:    domain.RefreshToken{ClientID: "native", Issuer: "https://api.example.com/oauth", Resource: "https://api.example.com/api/v1/mcp", Scopes: []string{"user.read", "offline_access"}},
			set:        map[string]string{"client_id": "native", "resource": "https://api.example.com/api/v1/mcp/x/users/readonly"},
			wantIssuer: Issuer{ProjectID: domain.PlatformProjectID, Platform: true, URL: &url.URL{Scheme: "https", Host: "api.example.com", Path: "/oauth"}},
			wantInput:  service.RefreshInput{ClientID: "native", Defined: []string{"team.read", "user.read", "user.write"}},
		},
		{
			// RFC 6749 §6: a refresh may ask for some of the granted scopes.
			name:       "narrowed",
			path:       "/oauth/token",
			platform:   true,
			granted:    domain.RefreshToken{ClientID: "native", Issuer: "https://api.example.com/oauth", Resource: api, Scopes: []string{"user.read", "user.write", "offline_access"}},
			set:        map[string]string{"client_id": "native", "scope": "user.read"},
			wantIssuer: Issuer{ProjectID: domain.PlatformProjectID, Platform: true, URL: &url.URL{Scheme: "https", Host: "api.example.com", Path: "/oauth"}},
			wantInput:  service.RefreshInput{ClientID: "native", Defined: []string{"team.read", "user.read", "user.write"}, Requested: []string{"user.read"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &refreshes{granted: tt.granted, tokens: refreshed}
			resolver := &recording{ClientResolver: refreshers}
			if tt.clients != nil {
				resolver.ClientResolver = tt.clients
			}
			source := &issuerSettings{settings: deployed}
			mux := newMux(t, Config{PlatformEnabled: tt.platform, Settings: source, Clients: resolver, RefreshTokens: store, PlatformAPI: platformAPI})
			path, projectID := tokenPath, "proj_123"
			if tt.path != "" {
				path, projectID = tt.path, domain.PlatformProjectID
			}

			rec := postToken(t, mux, http.MethodPost, path, refreshForm(tt.set), tt.user, tt.password)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Equal(t, "no-cache", rec.Header().Get("Pragma"), "RFC 6749 section 5.1")
			var body map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, map[string]any{
				"access_token":  "the-next-access-token",
				"token_type":    "Bearer",
				"expires_in":    float64(300),
				"refresh_token": "the-next-refresh-token",
				"scope":         "user.read offline_access",
			}, body)
			assert.Equal(t, []string{projectID + " the-refresh-token"}, store.opened, "the token is opened in the path's project")
			assert.Equal(t, []Issuer{tt.wantIssuer}, source.issuers, "the deployment is the newest to the grant's issuer")
			assert.Equal(t, tt.wantDeploymentIDs, resolver.deploymentIDs)
			require.Len(t, store.got, 1)
			granted := tt.granted
			tt.wantInput.Token = &granted
			assert.Equal(t, tt.wantInput, store.got[0])
		})
	}
}

// declaredRefresher is client shop as a deployment declares it, with the
// refresh token grant: only dep_1 serves it.
type declaredRefresher struct{}

func (declaredRefresher) document() domain.ApplicationClientDocument {
	return domain.ApplicationClientDocument{GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{callback}}
}

func (d declaredRefresher) Client(context.Context, string, string, string) (domain.ApplicationClientDocument, error) {
	return d.document(), nil
}

func (d declaredRefresher) AuthenticateClient(_ context.Context, _, deploymentID, _, secret string) (*service.ServedApplicationClient, error) {
	if deploymentID != "dep_1" {
		return nil, domain.ErrReleaseNotDeployed(nil)
	}
	if secret != clientSecret {
		return nil, domain.ErrApplicationClientSecretInvalid()
	}
	return &service.ServedApplicationClient{Document: d.document()}, nil
}

// A client the project does not admit any more loses its grant with the
// refusal: admitted again, it asks the person again. A document that is gone
// or broken may return and keeps the grant, and so does a request that names another client than
// the token's.
func TestTokenEndsTheGrantOfAClientShutOut(t *testing.T) {
	t.Parallel()
	const documentClient = "https://client.example.com/oauth/client-metadata.json"
	unauthorized := tokenError{Error: "invalid_client", Description: "client authentication failed"}
	tests := []struct {
		name string
		// holder is the client the token was issued to; the one that sends
		// it when unset.
		holder, clientID string
		err              error
		revokeErr        error
		wantStatus       int
		want             tokenError
		wantEnded        bool
	}{
		{name: "not admitted", clientID: documentClient, err: domain.ErrClientDocumentNotAdmitted(), wantStatus: http.StatusUnauthorized, want: unauthorized, wantEnded: true},
		{name: "documents not served", clientID: documentClient, err: domain.ErrApplicationClientNotFound(), wantStatus: http.StatusUnauthorized, want: unauthorized, wantEnded: true},
		{name: "document gone", clientID: documentClient, err: domain.ErrClientDocumentInvalid("the document's host answered 404, not 200"), wantStatus: http.StatusUnauthorized, want: unauthorized},
		{name: "document broken", clientID: documentClient, err: domain.ErrClientDocumentInvalid("it is no JSON"), wantStatus: http.StatusUnauthorized, want: unauthorized},
		{name: "document unavailable", clientID: documentClient, err: domain.ErrClientDocumentUnavailable("its host does not answer"), wantStatus: http.StatusServiceUnavailable, want: tokenError{Error: "temporarily_unavailable"}},
		{name: "application's client not served", clientID: "native", err: domain.ErrApplicationClientNotFound(), wantStatus: http.StatusUnauthorized, want: tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"}},
		{name: "another client's token", holder: "native", clientID: documentClient, err: domain.ErrClientDocumentNotAdmitted(), wantStatus: http.StatusUnauthorized, want: unauthorized},
		{name: "ending unavailable", clientID: documentClient, err: domain.ErrClientDocumentNotAdmitted(), revokeErr: domain.ErrUnavailable(), wantStatus: http.StatusServiceUnavailable, want: tokenError{Error: "temporarily_unavailable"}},
		{name: "ending fails", clientID: documentClient, err: domain.ErrClientDocumentNotAdmitted(), revokeErr: domain.ErrInternal(errors.New("boom")), wantStatus: http.StatusInternalServerError, want: tokenError{Error: "server_error"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			holder := cmp.Or(tt.holder, tt.clientID)
			granted := domain.RefreshToken{ClientID: holder, Issuer: "https://app.example.com/oauth/proj_123", Scopes: []string{"offline_access"}}
			store := &refreshes{granted: granted, revokeErr: tt.revokeErr, tokens: refreshed}
			mux := newMux(t, Config{PlatformEnabled: true, Settings: deployed, Clients: failing{err: tt.err}, RefreshTokens: store})
			var actor *audit.ActorContext
			recorded := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ctx := audit.WithActorSlot(r.Context())
				actor, _ = audit.ActorSlotFromContext(ctx)
				mux.ServeHTTP(w, r.WithContext(ctx))
			})

			rec := postToken(t, recorded, http.MethodPost, tokenPath, refreshForm(map[string]string{"client_id": tt.clientID}), "", "")

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Empty(t, store.got)
			if tt.wantEnded {
				assert.Equal(t, []domain.RefreshToken{granted}, store.revoked)
				assert.Equal(t, []string{domain.AuthTokenRevokedReasonClientNotAdmitted}, store.reasons)
				assert.Equal(t, "proj_123", actor.ProjectID, "the request that ended the grant is on the project's record")
				assert.Equal(t, documentClient, actor.ClientID)
			} else if tt.revokeErr == nil {
				assert.Empty(t, store.revoked)
			}
		})
	}
}

// The issuer of a grant given on a custom domain is on only as that domain,
// which a request to the token endpoint does not name: the server looks it
// up. It ends the grant once the domain is not the project's, and only then:
// a failed lookup leaves the grant as it is.
func TestTokenRefreshesAGrantOfACustomDomain(t *testing.T) {
	t.Parallel()
	hosted := func(projectID string) func(context.Context, string) (*domain.ProjectDomain, error) {
		return func(_ context.Context, host string) (*domain.ProjectDomain, error) {
			if host != "auth.example.com" {
				return nil, nil
			}
			return &domain.ProjectDomain{ProjectID: projectID, Hostname: host}, nil
		}
	}
	down := func(err error) func(context.Context, string) (*domain.ProjectDomain, error) {
		return func(context.Context, string) (*domain.ProjectDomain, error) { return nil, err }
	}
	tests := []struct {
		name         string
		issuer       string
		hostedDomain func(context.Context, string) (*domain.ProjectDomain, error)
		wantStatus   int
		wantError    string
	}{
		{name: "the_projects_domain", hostedDomain: hosted("proj_123"), wantStatus: http.StatusOK},
		{name: "a_domain_of_another_project", hostedDomain: hosted("proj_other"), wantStatus: http.StatusBadRequest, wantError: "invalid_grant"},
		{name: "a_removed_domain", issuer: "https://gone.example.com/oauth/proj_123", hostedDomain: hosted("proj_123"), wantStatus: http.StatusBadRequest, wantError: "invalid_grant"},
		{name: "no_hosted_login", wantStatus: http.StatusBadRequest, wantError: "invalid_grant"},
		{name: "lookup_unavailable", hostedDomain: down(domain.ErrUnavailable()), wantStatus: http.StatusServiceUnavailable, wantError: "temporarily_unavailable"},
		{name: "lookup_fails", hostedDomain: down(errors.New("boom")), wantStatus: http.StatusInternalServerError, wantError: "server_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &refreshes{
				granted: domain.RefreshToken{ClientID: "native", Issuer: cmp.Or(tt.issuer, "https://auth.example.com/oauth/proj_123"), Scopes: []string{"offline_access"}},
				tokens:  refreshed,
			}
			h := newMux(t, Config{Settings: onItsDomain{}, Clients: refreshers, RefreshTokens: store, HostedDomain: tt.hostedDomain})
			rec := postToken(t, h, http.MethodPost, "/oauth/proj_123/token", refreshForm(map[string]string{"client_id": "native"}), "", "")
			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if tt.wantError != "" {
				assert.Equal(t, tt.wantError, decodeTokenError(t, rec).Error)
				assert.Empty(t, store.got)
			}
		})
	}
}

// onItsDomain is a SettingsSource whose issuers are on only as the custom
// domain the request is marked with.
type onItsDomain struct{}

func (onItsDomain) Get(ctx context.Context, issuer Issuer) (Settings, error) {
	if !service.HostedDomainFromContext(ctx).Is(issuer.ProjectID, issuer.Origin()) {
		return Settings{}, nil
	}
	return Settings{Enabled: true, DeploymentID: "dep_1"}, nil
}

// Whatever ended a grant, the client learns one thing: it must ask the user
// again (invalid_grant, RFC 6749 §5.2). A grant is never renewed for another
// resource or with a scope it does not hold, and a server fault is never
// answered as a refusal, which would make a client drop a grant that still
// stands.
func TestTokenRefusesTheRefresh(t *testing.T) {
	t.Parallel()
	const api = "https://api.example.com/api/v1/mcp"
	invalid := tokenError{Error: "invalid_grant", Description: "the refresh token is invalid, expired or already used"}
	platformGrant := domain.RefreshToken{ClientID: "native", Issuer: "https://api.example.com/oauth", Resource: api, Scopes: []string{"user.read", "offline_access"}}
	tests := []struct {
		name           string
		path           string
		granted        domain.RefreshToken
		set            map[string]string
		user, password string
		openErr        error
		refreshErr     error
		settings       SettingsSource
		api            *ProtectedAPI
		// noStore mounts the server without a RefreshStore.
		noStore       bool
		wantStatus    int
		want          tokenError
		wantRefreshed bool
	}{
		{
			name:       "token_invalid",
			set:        map[string]string{"client_id": "native"},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusBadRequest,
			want:       invalid,
		},
		{
			// The client is not looked up for a token that says nothing.
			name:       "token_invalid_and_client_unknown",
			set:        map[string]string{"client_id": "nobody"},
			openErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus: http.StatusBadRequest,
			want:       invalid,
		},
		{
			name:       "open_unavailable",
			set:        map[string]string{"client_id": "native"},
			openErr:    domain.ErrUnavailable(),
			wantStatus: http.StatusServiceUnavailable,
			want:       tokenError{Error: "temporarily_unavailable"},
		},
		{
			name:       "open_fails",
			set:        map[string]string{"client_id": "native"},
			openErr:    domain.ErrInternal(errors.New("boom")),
			wantStatus: http.StatusInternalServerError,
			want:       tokenError{Error: "server_error"},
		},
		{
			// The issuer's authorization server was turned off, or its
			// release revoked: its grants end at their next refresh.
			name:       "issuer_off",
			set:        map[string]string{"client_id": "native"},
			settings:   settings{},
			wantStatus: http.StatusBadRequest,
			want:       invalid,
		},
		{
			name:       "settings_unavailable",
			set:        map[string]string{"client_id": "native"},
			settings:   settings{err: domain.ErrUnavailable()},
			wantStatus: http.StatusServiceUnavailable,
			want:       tokenError{Error: "temporarily_unavailable"},
		},
		{
			name:       "settings_fail",
			set:        map[string]string{"client_id": "native"},
			settings:   settings{err: domain.ErrInternal(errors.New("boom"))},
			wantStatus: http.StatusInternalServerError,
			want:       tokenError{Error: "server_error"},
		},
		{
			// The answer of a confidential client that sent no secret: the
			// endpoint does not tell which client IDs exist.
			name:       "client_unknown",
			set:        map[string]string{"client_id": "nobody"},
			wantStatus: http.StatusUnauthorized,
			want:       tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"},
		},
		{
			name:       "client_unknown_with_a_secret",
			user:       "nobody",
			password:   clientSecret,
			wantStatus: http.StatusUnauthorized,
			want:       tokenError{Error: "invalid_client", Description: "client authentication failed"},
		},
		{
			name:       "confidential_client_without_its_secret",
			set:        map[string]string{"client_id": "web"},
			wantStatus: http.StatusUnauthorized,
			want:       tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"},
		},
		{
			// The library refuses a grant the client's document does not list.
			name:       "client_may_not_refresh",
			user:       "shop",
			password:   clientSecret,
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "unauthorized_client", Description: `grant_type "refresh_token" not allowed`},
		},
		{
			name:       "no_token",
			set:        map[string]string{"client_id": "native", "refresh_token": ""},
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_request", Description: "refresh_token missing"},
		},
		{
			name:       "another_resource",
			path:       "/oauth/token",
			granted:    platformGrant,
			set:        map[string]string{"client_id": "native", "resource": "https://api.example.com/api/v1"},
			api:        platformAPI,
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_target", Description: "resource is not the one the grant was given for"},
		},
		{
			// The issuer no longer signs for the API the grant is for.
			name:       "api_gone",
			path:       "/oauth/token",
			granted:    platformGrant,
			set:        map[string]string{"client_id": "native"},
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "invalid_target", Description: "resource names no API of this issuer"},
		},
		{
			name:          "scope_not_granted",
			set:           map[string]string{"client_id": "native", "scope": "user.write"},
			refreshErr:    domain.ErrRefreshScopeNotGranted(),
			wantStatus:    http.StatusBadRequest,
			want:          tokenError{Error: "invalid_scope", Description: "a requested scope was not granted"},
			wantRefreshed: true,
		},
		{
			// Used twice, expired, revoked, or its session or user ended.
			name:          "grant_ended",
			set:           map[string]string{"client_id": "native"},
			refreshErr:    domain.ErrRefreshTokenInvalid(),
			wantStatus:    http.StatusBadRequest,
			want:          invalid,
			wantRefreshed: true,
		},
		{
			name:          "refresh_unavailable",
			set:           map[string]string{"client_id": "native"},
			refreshErr:    domain.ErrUnavailable(),
			wantStatus:    http.StatusServiceUnavailable,
			want:          tokenError{Error: "temporarily_unavailable"},
			wantRefreshed: true,
		},
		{
			name:          "refresh_fails",
			set:           map[string]string{"client_id": "native"},
			refreshErr:    domain.ErrEncryptionKeyNotFound(),
			wantStatus:    http.StatusInternalServerError,
			want:          tokenError{Error: "server_error"},
			wantRefreshed: true,
		},
		{
			name:       "grant_not_served",
			set:        map[string]string{"client_id": "native"},
			noStore:    true,
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "unsupported_grant_type"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			granted := tt.granted
			if granted.ClientID == "" {
				granted = domain.RefreshToken{ClientID: "native", Issuer: "https://app.example.com/oauth/proj_123", Scopes: []string{"offline_access"}}
			}
			store := &refreshes{granted: granted, openErr: tt.openErr, refreshErr: tt.refreshErr, tokens: refreshed}
			cfg := Config{PlatformEnabled: true, Settings: deployed, Clients: refreshers, RefreshTokens: store, PlatformAPI: tt.api}
			if tt.settings != nil {
				cfg.Settings = tt.settings
			}
			if tt.noStore {
				cfg.RefreshTokens = nil
			}
			mux := newMux(t, cfg)
			path := tokenPath
			if tt.path != "" {
				path = tt.path
			}

			rec := postToken(t, mux, http.MethodPost, path, refreshForm(tt.set), tt.user, tt.password)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Empty(t, store.revoked, "a refused refresh ends no grant")
			if tt.wantRefreshed {
				assert.Len(t, store.got, 1)
			} else {
				assert.Empty(t, store.got, "the grant is not touched")
			}
		})
	}
}
