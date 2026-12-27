package testkit

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/jose"
)

// fakeClientID is the client of the fake login server.
const fakeClientID = "test-client"

// ZitadelFakeIssuer is a login server in the test process. It logs in its
// current user without a page.
type ZitadelFakeIssuer struct {
	URL   string
	t     testing.TB
	clock *ZitadelFixedClock
	key   jose.ZitadelSigner

	mu      sync.Mutex
	user    ZitadelFakeUser
	codes   map[string]url.Values
	refresh map[string]ZitadelFakeUser
	revoked []string
}

// NewFakeIssuer starts the server. It stops when the test ends.
func NewFakeIssuer(t testing.TB, clock *ZitadelFixedClock) *ZitadelFakeIssuer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(key, jose.ES256, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	f := &ZitadelFakeIssuer{t: t, clock: clock, key: signer, user: NewFakeUser("ada"),
		codes: map[string]url.Values{}, refresh: map[string]ZitadelFakeUser{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", f.metadata)
	mux.HandleFunc("GET /keys", f.keys)
	mux.HandleFunc("GET /authorize", f.authorize)
	mux.HandleFunc("POST /token", f.token)
	mux.HandleFunc("POST /revoke", f.revoke)
	mux.HandleFunc("POST /introspect", f.introspect)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	f.URL = server.URL
	return f
}

// Config is the configuration of an application of this server.
func (f *ZitadelFakeIssuer) Config() config.ZitadelAuthConfig {
	clientSecret, _ := credential.NewSecret("test-client-secret")
	cookieSecret, _ := credential.NewSecret(strings.Repeat("test-secret-", 3))
	return config.ZitadelAuthConfig{
		Issuer: identifier.ZitadelIssuer(f.URL), ClientID: fakeClientID, ClientSecret: clientSecret,
		RedirectURL: "http://127.0.0.1:8080/auth/callback",
		Secrets:     []credential.ZitadelSecret{cookieSecret},
		Lifetime:    config.ZitadelLifetime{Idle: time.Hour, Max: 8 * time.Hour},
	}
}

// LogIn sets the user of the next login.
func (f *ZitadelFakeIssuer) LogIn(user ZitadelFakeUser) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.user = user
}

// EndLogins forgets every refresh token, so each renewal is refused with
// invalid_grant.
func (f *ZitadelFakeIssuer) EndLogins() {
	f.mu.Lock()
	defer f.mu.Unlock()
	clear(f.refresh)
}

// Revoked returns the tokens that were revoked.
func (f *ZitadelFakeIssuer) Revoked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.revoked...)
}

// Sign signs claims with the key of the server.
func (f *ZitadelFakeIssuer) Sign(typ string, claims jose.ZitadelClaims) string {
	f.t.Helper()
	token, err := jose.Sign(f.t.Context(), f.key, map[string]any{"typ": typ}, claims)
	if err != nil {
		f.t.Error(err)
	}
	return token
}

func (f *ZitadelFakeIssuer) accessClaims(user ZitadelFakeUser, audience string) jose.ZitadelClaims {
	now := f.clock.Now()
	c := user.claims(now)
	maps.Copy(c, jose.ZitadelClaims{
		"iss": f.URL, "aud": []any{audience}, "client_id": fakeClientID, "jti": rand.Text(),
		"iat": float64(now.Unix()), "exp": float64(now.Add(time.Hour).Unix()),
	})
	if len(user.Scopes) > 0 {
		c["scope"] = strings.Join(ids.Strings(user.Scopes), " ")
	}
	return c
}

// Token is an access token of the user for one API, valid for one hour.
func (f *ZitadelFakeIssuer) Token(user ZitadelFakeUser, audience identifier.ZitadelResourceURL) string {
	f.t.Helper()
	return f.Sign("at+jwt", f.accessClaims(user, string(audience)))
}

// ServiceToken is an access token of a service account.
func (f *ZitadelFakeIssuer) ServiceToken(id identifier.ZitadelClientID, audience identifier.ZitadelResourceURL) string {
	f.t.Helper()
	now := f.clock.Now()
	return f.Sign("at+jwt", jose.ZitadelClaims{
		"iss": f.URL, "aud": []any{string(audience)}, "sub": string(id), "client_id": string(id), "jti": rand.Text(),
		"iat": float64(now.Unix()), "exp": float64(now.Add(time.Hour).Unix()),
	})
}

// LogoutToken is a back-channel logout token for one user and session.
func (f *ZitadelFakeIssuer) LogoutToken(user identifier.ZitadelUserID, sid identifier.ZitadelServerSessionID) string {
	f.t.Helper()
	now := f.clock.Now()
	c := jose.ZitadelClaims{
		"iss": f.URL, "aud": []any{fakeClientID}, "jti": rand.Text(),
		"iat": float64(now.Unix()), "exp": float64(now.Add(time.Minute).Unix()),
		"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
	}
	if user != "" {
		c["sub"] = string(user)
	}
	if sid != "" {
		c["sid"] = string(sid)
	}
	return f.Sign("logout+jwt", c)
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *ZitadelFakeIssuer) metadata(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusOK, map[string]any{
		"issuer": f.URL, "authorization_endpoint": f.URL + "/authorize", "token_endpoint": f.URL + "/token",
		"jwks_uri": f.URL + "/keys", "revocation_endpoint": f.URL + "/revoke",
		"introspection_endpoint": f.URL + "/introspect", "end_session_endpoint": f.URL + "/end_session",
		"code_challenge_methods_supported":               []string{"S256"},
		"authorization_response_iss_parameter_supported": true,
	})
}

func (f *ZitadelFakeIssuer) keys(w http.ResponseWriter, _ *http.Request) {
	key, err := jose.MarshalJWK(f.key.PublicKey())
	if err != nil {
		write(w, http.StatusInternalServerError, nil)
		return
	}
	write(w, http.StatusOK, map[string]any{"keys": []json.RawMessage{key}})
}

// isValidRedirect accepts what the library accepts as a redirect URL: https,
// or http to the own machine, without user info or fragment.
func isValidRedirect(target string) bool {
	u, err := url.Parse(target)
	return err == nil && wire.Secure(u) && u.User == nil && u.Fragment == ""
}

func (f *ZitadelFakeIssuer) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	to, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || q.Get("client_id") != fakeClientID {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	code := rand.Text()
	f.mu.Lock()
	f.codes[code] = q
	f.mu.Unlock()
	to.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {f.URL}}.Encode()
	target := to.String()
	if !isValidRedirect(target) {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (f *ZitadelFakeIssuer) token(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	refused := func(code string) { write(w, http.StatusBadRequest, map[string]string{"error": code}) }
	user, nonce := f.user, ""
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		request, ok := f.codes[r.PostFormValue("code")]
		if !ok || request.Get("redirect_uri") != r.PostFormValue("redirect_uri") ||
			request.Get("code_challenge") != authorize.Challenge(r.PostFormValue("code_verifier")) {
			refused("invalid_grant")
			return
		}
		delete(f.codes, r.PostFormValue("code"))
		nonce = request.Get("nonce")
	case "refresh_token":
		known, ok := f.refresh[r.PostFormValue("refresh_token")]
		if !ok {
			refused("invalid_grant")
			return
		}
		delete(f.refresh, r.PostFormValue("refresh_token"))
		user = known
	case "client_credentials", "urn:ietf:params:oauth:grant-type:jwt-bearer":
		audience := r.PostFormValue("resource")
		write(w, http.StatusOK, map[string]any{"token_type": "Bearer", "expires_in": 3600,
			"access_token": f.ServiceToken(fakeClientID, identifier.ZitadelResourceURL(audience))})
		return
	default:
		refused("unsupported_grant_type")
		return
	}
	audience := r.PostFormValue("resource")
	if audience == "" {
		audience = fakeClientID
	}
	now := f.clock.Now()
	id := user.claims(now)
	maps.Copy(id, jose.ZitadelClaims{
		"iss": f.URL, "aud": []any{fakeClientID}, "sid": "sid-" + string(user.ID),
		"iat": float64(now.Unix()), "exp": float64(now.Add(time.Hour).Unix()),
	})
	if nonce != "" {
		id["nonce"] = nonce
	}
	next := rand.Text()
	f.refresh[next] = user
	write(w, http.StatusOK, map[string]any{
		"access_token": f.Sign("at+jwt", f.accessClaims(user, audience)), "token_type": "Bearer", "expires_in": 3600,
		"refresh_token": next, "id_token": f.Sign("JWT", id),
	})
}

func (f *ZitadelFakeIssuer) revoke(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked = append(f.revoked, r.PostFormValue("token"))
	delete(f.refresh, r.PostFormValue("token"))
	w.WriteHeader(http.StatusOK)
}

func (f *ZitadelFakeIssuer) introspect(w http.ResponseWriter, r *http.Request) {
	parsed, err := jose.Parse(r.PostFormValue("token"))
	if err != nil || parsed.Verify(f.key.PublicKey(), jose.StandardAlgorithms()) != nil ||
		parsed.Claims.CheckTime(f.clock.Now(), 0) != nil {
		write(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	c := maps.Clone(parsed.Claims)
	c["active"] = true
	write(w, http.StatusOK, c)
}
