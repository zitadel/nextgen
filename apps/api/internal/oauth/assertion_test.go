package oauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	assertionTokenPath = "/oauth/token"
	// testIssuer is a made-up trusted issuer; its sibling differs only in
	// the last segment of the path.
	testIssuer      = "https://assertions.example/issuers/org-1"
	testTeam        = "team_trusted"
	assertionClient = "https://client.example/oauth/mcp-client-metadata"
	ourIssuer       = "https://api.example.com/oauth"
	ourMCP          = "https://api.example.com/api/v1/mcp"
)

// issuerKeyRing is a fake IssuerKeys over keys it holds by issuer and kid.
// It records the issuers it was asked about, so a test can tell nothing was
// fetched for one.
type issuerKeyRing struct {
	mu    sync.Mutex
	keys  map[string]map[string]jose.JSONWebKey
	err   error
	asked []string
}

func (k *issuerKeyRing) Key(_ context.Context, issuer, keyID string, alg jose.SignatureAlgorithm) (*jose.JSONWebKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.asked = append(k.asked, issuer)
	if k.err != nil {
		return nil, k.err
	}
	key, ok := k.keys[issuer][keyID]
	if !ok || !keyFits(key, alg) {
		return nil, issuerKeysInvalid("no key %q", keyID)
	}
	return &key, nil
}

// grants is a fake AssertionGrants that records what it is asked.
type grants struct {
	mu  sync.Mutex
	got []service.AssertionGrantInput
	err error
}

func (g *grants) Grant(_ context.Context, input service.AssertionGrantInput) (service.IssuedTokens, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.got = append(g.got, input)
	if g.err != nil {
		return service.IssuedTokens{}, g.err
	}
	return service.IssuedTokens{AccessToken: "the-access-token", ExpiresIn: domain.AssertionAccessTokenTTL, Scopes: input.Scopes}, nil
}

// pinned is a fake AssertionConnections: the connections the platform
// project's live release pins, and none for any other issuer.
type pinned struct {
	connections []idp.AssertionConnection
	err         error
}

func (p pinned) AssertionConnections(_ context.Context, issuer Issuer) ([]idp.AssertionConnection, error) {
	if !issuer.Platform {
		return nil, nil
	}
	return p.connections, p.err
}

type assertionFixture struct {
	ecKey  *ecdsa.PrivateKey
	rsaKey *rsa.PrivateKey
	keys   *issuerKeyRing
	grants *grants
	mux    http.Handler
}

func newAssertionFixture(t *testing.T, trusted ...idp.AssertionConnection) *assertionFixture {
	t.Helper()
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	if len(trusted) == 0 {
		trusted = []idp.AssertionConnection{{Slug: "assertions", Issuer: testIssuer, TeamIDs: []string{testTeam}}}
	}
	f := &assertionFixture{
		ecKey:  ecKey,
		rsaKey: rsaKey,
		keys: &issuerKeyRing{keys: map[string]map[string]jose.JSONWebKey{
			testIssuer: {
				"ec-1":  {Key: &ecKey.PublicKey, KeyID: "ec-1", Algorithm: string(jose.ES256), Use: "sig"},
				"rsa-1": {Key: &rsaKey.PublicKey, KeyID: "rsa-1", Algorithm: string(jose.RS256), Use: "sig"},
			},
		}},
		grants: &grants{},
	}
	f.mux = newMux(t, Config{
		PlatformEnabled:      true,
		Clients:              clients{assertionClient: {Type: "public"}},
		AuthRequests:         &codes{},
		PlatformAPI:          platformAPI,
		AssertionConnections: pinned{connections: trusted},
		AssertionGrants:      f.grants,
		IssuerKeys:           f.keys,
	})
	return f
}

// assertionClaimsOf are the claims of a valid assertion, with set applied; a
// nil value removes the claim.
func assertionClaimsOf(set map[string]any) map[string]any {
	now := time.Now()
	claims := map[string]any{
		"iss":       testIssuer,
		"sub":       "subject-1",
		"email":     "ada@example.com",
		"aud":       ourIssuer,
		"client_id": assertionClient,
		"iat":       now.Unix(),
		"exp":       now.Add(45 * time.Second).Unix(),
		"jti":       "jti-1",
	}
	for k, v := range set {
		if v == nil {
			delete(claims, k)
			continue
		}
		claims[k] = v
	}
	return claims
}

// sign signs claims with key, under alg, kid and typ; an empty typ sends
// none.
func sign(t *testing.T, key any, alg jose.SignatureAlgorithm, kid, typ string, claims map[string]any) string {
	t.Helper()
	opts := (&jose.SignerOptions{}).WithHeader("kid", kid)
	if typ != "" {
		opts = opts.WithType(jose.ContentType(typ))
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: key}, opts)
	require.NoError(t, err)
	payload, err := json.Marshal(claims)
	require.NoError(t, err)
	signed, err := signer.Sign(payload)
	require.NoError(t, err)
	compact, err := signed.CompactSerialize()
	require.NoError(t, err)
	return compact
}

func (f *assertionFixture) assertion(t *testing.T, set map[string]any) string {
	t.Helper()
	return sign(t, f.ecKey, jose.ES256, "ec-1", AssertionType, assertionClaimsOf(set))
}

// unsigned is an assertion with alg none.
func unsigned(t *testing.T, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "none", "typ": AssertionType, "kid": "ec-1"})
	require.NoError(t, err)
	payload, err := json.Marshal(claims)
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload) + "."
}

// assertionForm is a valid request for assertion, with set applied; an
// empty value removes the parameter.
func assertionForm(assertion string, set map[string]string) url.Values {
	form := url.Values{
		"grant_type": {string(jwtBearer)},
		"assertion":  {assertion},
		"client_id":  {assertionClient},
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

const jwtBearer = "urn:ietf:params:oauth:grant-type:jwt-bearer"

// A valid assertion of a trusted issuer buys an access token for the MCP
// endpoint with the read scopes asked for, and no refresh token.
func TestAssertionGrantIssuesAToken(t *testing.T) {
	t.Parallel()
	f := newAssertionFixture(t)

	rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath,
		assertionForm(f.assertion(t, nil), map[string]string{"scope": "user.read user.write offline_access openid"}), "", "")

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "the-access-token", body["access_token"])
	assert.Equal(t, "Bearer", body["token_type"])
	assert.EqualValues(t, 1800, body["expires_in"])
	assert.Equal(t, "user.read", body["scope"])
	assert.NotContains(t, body, "refresh_token")

	require.Len(t, f.grants.got, 1)
	got := f.grants.got[0]
	assert.Equal(t, domain.PlatformProjectID, got.ProjectID)
	assert.Equal(t, ourIssuer, got.Issuer)
	assert.Equal(t, testIssuer, got.AssertionIssuer)
	assert.Equal(t, []string{testTeam}, got.TeamIDs)
	assert.Equal(t, "ada@example.com", got.Email)
	assert.Equal(t, "jti-1", got.JTI)
	assert.Equal(t, assertionClient, got.ClientID)
	assert.Equal(t, ourMCP, got.Resource)
	assert.Equal(t, []string{"user.read"}, got.Scopes)
}

// RS256 is accepted as ES256 is.
func TestAssertionGrantAcceptsRS256(t *testing.T) {
	t.Parallel()
	f := newAssertionFixture(t)
	assertion := sign(t, f.rsaKey, jose.RS256, "rsa-1", AssertionType, assertionClaimsOf(nil))

	rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath, assertionForm(assertion, nil), "", "")

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

// Without scope, the token holds the scopes the assertion names, or else
// every read scope the resource defines; never more than the assertion's.
func TestAssertionGrantScopes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		requested string
		asserted  any
		want      []string
		wantError string
	}{
		{name: "none asked or asserted", want: []string{"team.read", "user.read"}},
		{name: "those the assertion names", asserted: "user.read user.write", want: []string{"user.read"}},
		{name: "asked, within the assertion's", requested: "user.read team.read", asserted: "user.read", want: []string{"user.read"}},
		{name: "only write scopes", requested: "user.write", wantError: "invalid_scope"},
		{name: "a scope the API does not define", requested: "user.read billing.read", wantError: "invalid_scope"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath,
				assertionForm(f.assertion(t, map[string]any{"scope": tt.asserted}), map[string]string{"scope": tt.requested}), "", "")
			if tt.wantError != "" {
				require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
				assert.Equal(t, tt.wantError, decodeTokenError(t, rec).Error)
				assert.Empty(t, f.grants.got)
				return
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Len(t, f.grants.got, 1)
			assert.Equal(t, tt.want, f.grants.got[0].Scopes)
		})
	}
}

// The resource, when sent, is the MCP endpoint, however its URL is spelled;
// a URL below it names it. Anything else is invalid_target.
func TestAssertionGrantResource(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		resource string
		ok       bool
	}{
		{resource: ourMCP, ok: true},
		{resource: ourMCP + "/", ok: true},
		{resource: "https://API.Example.com:443/api/v1/mcp", ok: true},
		{resource: ourMCP + "/readonly", ok: true},
		{resource: "https://api.example.com/api/v1"},
		{resource: "https://other.example/api/v1/mcp"},
		{resource: "https://api.example.com:8443/api/v1/mcp"},
		{resource: ourMCP + "?x=1"},
		{resource: "/api/v1/mcp"},
	} {
		t.Run(tt.resource, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath,
				assertionForm(f.assertion(t, nil), map[string]string{"resource": tt.resource}), "", "")
			if !tt.ok {
				require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
				assert.Equal(t, invalidTarget, decodeTokenError(t, rec).Error)
				assert.Empty(t, f.grants.got)
				return
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Len(t, f.grants.got, 1)
			assert.Equal(t, ourMCP, f.grants.got[0].Resource, "the token is for the endpoint only")
		})
	}
}

// Every check of the assertion refuses with invalid_grant, and none reaches
// the service.
func TestAssertionGrantRefusesTheAssertion(t *testing.T) {
	t.Parallel()
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	for _, tt := range []struct {
		name      string
		assertion func(f *assertionFixture, t *testing.T) string
		clientID  string
		// fetches is whether the issuer's keys were asked for.
		fetches bool
	}{
		{
			name: "an issuer that differs only in its path",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return f.assertion(t, map[string]any{"iss": "https://assertions.example/issuers/org-2"})
			},
		},
		{
			name: "an issuer with a trailing slash",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return f.assertion(t, map[string]any{"iss": testIssuer + "/"})
			},
		},
		{
			name: "an aud_tenant naming another team",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return f.assertion(t, map[string]any{"aud_tenant": "team_other"})
			},
		},
		{
			name: "a key the issuer does not publish",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return sign(t, f.ecKey, jose.ES256, "ec-unknown", AssertionType, assertionClaimsOf(nil))
			},
			fetches: true,
		},
		{
			name: "a signature of another key",
			assertion: func(_ *assertionFixture, t *testing.T) string {
				return sign(t, other, jose.ES256, "ec-1", AssertionType, assertionClaimsOf(nil))
			},
			fetches: true,
		},
		{
			name: "HS256",
			assertion: func(_ *assertionFixture, t *testing.T) string {
				return sign(t, []byte(strings.Repeat("k", 32)), jose.HS256, "ec-1", AssertionType, assertionClaimsOf(nil))
			},
		},
		{
			name:      "alg none",
			assertion: func(_ *assertionFixture, t *testing.T) string { return unsigned(t, assertionClaimsOf(nil)) },
		},
		{
			name: "no typ",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return sign(t, f.ecKey, jose.ES256, "ec-1", "", assertionClaimsOf(nil))
			},
			fetches: true,
		},
		{
			name: "another typ",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return sign(t, f.ecKey, jose.ES256, "ec-1", "JWT", assertionClaimsOf(nil))
			},
			fetches: true,
		},
		{
			name: "another audience",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return f.assertion(t, map[string]any{"aud": "https://other.example/oauth"})
			},
			fetches: true,
		},
		{
			name: "a second audience",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return f.assertion(t, map[string]any{"aud": []string{ourIssuer, "https://other.example/oauth"}})
			},
			fetches: true,
		},
		{
			name:      "a client_id that is not the request's",
			assertion: func(f *assertionFixture, t *testing.T) string { return f.assertion(t, nil) },
			clientID:  "https://other-client.example/metadata",
			fetches:   true,
		},
		{
			name:      "no subject",
			assertion: func(f *assertionFixture, t *testing.T) string { return f.assertion(t, map[string]any{"sub": nil}) },
			fetches:   true,
		},
		{
			name:      "no email",
			assertion: func(f *assertionFixture, t *testing.T) string { return f.assertion(t, map[string]any{"email": nil}) },
			fetches:   true,
		},
		{
			name: "expired",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return f.assertion(t, map[string]any{"exp": time.Now().Add(-2 * time.Minute).Unix()})
			},
			fetches: true,
		},
		{
			name: "issued in the future",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return f.assertion(t, map[string]any{"iat": time.Now().Add(2 * time.Minute).Unix()})
			},
			fetches: true,
		},
		{
			name:      "no iat",
			assertion: func(f *assertionFixture, t *testing.T) string { return f.assertion(t, map[string]any{"iat": nil}) },
			fetches:   true,
		},
		{
			name: "lasting too long",
			assertion: func(f *assertionFixture, t *testing.T) string {
				return f.assertion(t, map[string]any{"exp": time.Now().Add(time.Hour).Unix()})
			},
			fetches: true,
		},
		{
			name:      "no jti",
			assertion: func(f *assertionFixture, t *testing.T) string { return f.assertion(t, map[string]any{"jti": nil}) },
			fetches:   true,
		},
		{
			name:      "no JWT at all",
			assertion: func(*assertionFixture, *testing.T) string { return "not-a-jwt" },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			form := assertionForm(tt.assertion(f, t), nil)
			if tt.clientID != "" {
				form.Set("client_id", tt.clientID)
			}

			rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath, form, "", "")

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, "invalid_grant", decodeTokenError(t, rec).Error)
			assert.Empty(t, f.grants.got)
			if !tt.fetches {
				assert.Empty(t, f.keys.asked, "nothing is fetched for an assertion refused first")
			}
		})
	}
}

// An issuer whose keys cannot be had answers 503 when it did not answer,
// so the client tries again, and invalid_grant otherwise.
func TestAssertionGrantIssuerKeys(t *testing.T) {
	t.Parallel()
	f := newAssertionFixture(t)
	f.keys.err = issuerUnavailable("timeout")
	rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath, assertionForm(f.assertion(t, nil), nil), "", "")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	assert.Equal(t, "temporarily_unavailable", decodeTokenError(t, rec).Error)
}

// A connection that maps two teams signs a person in to either; an assertion
// that names its team with aud_tenant counts for that team alone.
func TestAssertionGrantChoosesTheTeam(t *testing.T) {
	t.Parallel()
	two := idp.AssertionConnection{Slug: "assertions", Issuer: testIssuer, TeamIDs: []string{testTeam, "team_second"}}

	f := newAssertionFixture(t, two)
	rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath, assertionForm(f.assertion(t, nil), nil), "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Len(t, f.grants.got, 1)
	assert.Equal(t, []string{testTeam, "team_second"}, f.grants.got[0].TeamIDs)
	assert.Equal(t, testIssuer, f.grants.got[0].AssertionIssuer)

	f = newAssertionFixture(t, two)
	rec = postToken(t, f.mux, http.MethodPost, assertionTokenPath,
		assertionForm(f.assertion(t, map[string]any{"aud_tenant": "team_second"}), nil), "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Len(t, f.grants.got, 1)
	assert.Equal(t, []string{"team_second"}, f.grants.got[0].TeamIDs)
}

// The release is read for the trust on every request; when it cannot be
// read the grant fails as a fault of the server, never as a refusal.
func TestAssertionGrantWhenTheReleaseCannotBeRead(t *testing.T) {
	t.Parallel()
	f := newAssertionFixture(t)
	mux := newMux(t, Config{
		PlatformEnabled:      true,
		Clients:              clients{assertionClient: {Type: "public"}},
		AuthRequests:         &codes{},
		PlatformAPI:          platformAPI,
		AssertionConnections: pinned{err: errors.New("the database is away")},
		AssertionGrants:      f.grants,
		IssuerKeys:           f.keys,
	})
	rec := postToken(t, mux, http.MethodPost, assertionTokenPath, assertionForm(f.assertion(t, nil), nil), "", "")
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	assert.Equal(t, "server_error", decodeTokenError(t, rec).Error)
	assert.Empty(t, f.grants.got)
	assert.Empty(t, f.keys.asked)
}

// What the service refuses: a jti used before is invalid_grant, and a person
// who may not be signed in access_denied with the cause.
func TestAssertionGrantServiceRefusals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		err        error
		wantStatus int
		want       tokenError
	}{
		{err: service.ErrAssertionReplayed, wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_grant", Description: "the assertion was used before"}},
		{
			err:        &service.AssertionUserRefusedError{Cause: "no account has this email address"},
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "access_denied", Description: "no account has this email address"},
		},
		{err: domain.ErrUnavailable(), wantStatus: http.StatusServiceUnavailable, want: tokenError{Error: "temporarily_unavailable"}},
		{err: errors.New("boom"), wantStatus: http.StatusInternalServerError, want: tokenError{Error: "server_error"}},
	} {
		t.Run(tt.want.Error, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			f.grants.err = tt.err
			rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath, assertionForm(f.assertion(t, nil), nil), "", "")
			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
		})
	}
}

// The request carries its parameters once, in a POST body, with its client
// in the form; an unknown client is refused after the assertion is checked.
func TestAssertionGrantRefusesTheRequest(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		method     string
		path       string
		form       func(assertion string) url.Values
		auth       string
		wantStatus int
		wantError  string
	}{
		{
			name: "no client_id", form: func(a string) url.Values { return assertionForm(a, map[string]string{"client_id": ""}) },
			wantStatus: http.StatusBadRequest, wantError: "invalid_request",
		},
		{
			name: "an unknown client", form: func(a string) url.Values {
				return assertionForm(a, map[string]string{"client_id": "https://unknown.example/metadata"})
			},
			wantStatus: http.StatusBadRequest, wantError: "invalid_grant",
		},
		{
			name: "a parameter in the query", path: assertionTokenPath + "?scope=user.read",
			form: func(a string) url.Values { return assertionForm(a, nil) }, wantStatus: http.StatusBadRequest, wantError: "invalid_request",
		},
		{
			name: "a repeated parameter", form: func(a string) url.Values {
				form := assertionForm(a, nil)
				form.Add("scope", "user.read")
				form.Add("scope", "team.read")
				return form
			},
			wantStatus: http.StatusBadRequest, wantError: "invalid_request",
		},
		{
			name: "HTTP Basic", form: func(a string) url.Values { return assertionForm(a, nil) }, auth: "Basic eDp5",
			wantStatus: http.StatusBadRequest, wantError: "invalid_request",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			path := tt.path
			if path == "" {
				path = assertionTokenPath
			}
			method := tt.method
			if method == "" {
				method = http.MethodPost
			}
			rec := sendToken(t, f.mux, method, path, tt.form(f.assertion(t, nil)), tt.auth)
			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.wantError, decodeTokenError(t, rec).Error)
			assert.Empty(t, f.grants.got)
		})
	}
}

// A client the assertion was issued to, but which the issuer does not know,
// is refused as any unknown client.
func TestAssertionGrantRefusesAnUnknownClient(t *testing.T) {
	t.Parallel()
	f := newAssertionFixture(t)
	const unknown = "https://unknown.example/metadata"
	rec := postToken(t, f.mux, http.MethodPost, assertionTokenPath,
		assertionForm(f.assertion(t, map[string]any{"client_id": unknown}), map[string]string{"client_id": unknown}), "", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	assert.Equal(t, "invalid_client", decodeTokenError(t, rec).Error)
	assert.Empty(t, f.grants.got)
}

// Only the platform project's issuer serves the grant, and only with a
// trusted issuer.
func TestAssertionGrantIsNotServedElsewhere(t *testing.T) {
	t.Parallel()
	f := newAssertionFixture(t)
	rec := postToken(t, f.mux, http.MethodPost, tokenPath, assertionForm(f.assertion(t, nil), nil), "", "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "unsupported_grant_type", decodeTokenError(t, rec).Error)

	none := newMux(t, Config{PlatformEnabled: true, Clients: clients{assertionClient: {Type: "public"}}, AuthRequests: &codes{}, PlatformAPI: platformAPI})
	rec = postToken(t, none, http.MethodPost, assertionTokenPath, assertionForm(f.assertion(t, nil), nil), "", "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "unsupported_grant_type", decodeTokenError(t, rec).Error)
	assert.Empty(t, f.keys.asked)
}

// The platform issuer's metadata lists the JWT bearer grant only while an
// issuer is trusted; no other issuer's ever does.
func TestMetadataListsTheAssertionGrant(t *testing.T) {
	t.Parallel()
	grantTypes := func(t *testing.T, mux http.Handler, path string) []any {
		t.Helper()
		rec := send(t, mux, http.MethodGet, path, "api.example.com", https)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var doc map[string]any
		require.NoError(t, decodeJSON(rec.Body.String(), &doc))
		return doc["grant_types_supported"].([]any)
	}
	f := newAssertionFixture(t)
	assert.Equal(t, []any{"authorization_code", "refresh_token", jwtBearer}, grantTypes(t, f.mux, metadataPath+"/oauth"))
	assert.Equal(t, []any{"authorization_code", "refresh_token"}, grantTypes(t, f.mux, metadataPath+"/oauth/proj_123"))

	none := newMux(t, Config{PlatformEnabled: true, PlatformAPI: platformAPI, AssertionGrants: &grants{}, IssuerKeys: &issuerKeyRing{}})
	assert.Equal(t, []any{"authorization_code", "refresh_token"}, grantTypes(t, none, metadataPath+"/oauth"))
}
