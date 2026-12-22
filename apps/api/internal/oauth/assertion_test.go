package oauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	assertionAudience = "https://api.example.com/oauth"
	mcpEndpoint       = "https://api.example.com/api/v1/mcp"
	// documentClient is a client with a client ID metadata document, as
	// Claude is.
	documentClient = "https://claude.example/client-metadata.json"
	// declaredClient may use the jwt-bearer grant by its declaration.
	declaredClient = "agent"
)

// assertionGrants is a fake AssertionGrants that trusts the issuers in
// trusted, answers every grant with tokens or grantErr, and records what it
// is asked.
type assertionGrants struct {
	trusted    map[string]*service.TrustedAssertionIssuer
	trustedErr error
	tokens     service.IssuedTokens
	grantErr   error
	asked      []string
	got        []service.AssertionGrantInput
}

func (a *assertionGrants) Trusted(_ context.Context, projectID, issuer string) (*service.TrustedAssertionIssuer, error) {
	a.asked = append(a.asked, projectID+" "+issuer)
	if a.trustedErr != nil {
		return nil, a.trustedErr
	}
	return a.trusted[issuer], nil
}

func (a *assertionGrants) Grant(_ context.Context, input service.AssertionGrantInput) (service.IssuedTokens, error) {
	a.got = append(a.got, input)
	if a.grantErr != nil {
		return service.IssuedTokens{}, a.grantErr
	}
	return a.tokens, nil
}

// lookups is a ClientResolver that counts the clients it is asked for.
type lookups struct {
	ClientResolver
	count int
}

func (l *lookups) Client(ctx context.Context, projectID, deploymentID, clientID string) (domain.ApplicationClientDocument, error) {
	l.count++
	return l.ClientResolver.Client(ctx, projectID, deploymentID, clientID)
}

func (l *lookups) AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*service.ServedApplicationClient, error) {
	l.count++
	return l.ClientResolver.AuthenticateClient(ctx, projectID, deploymentID, clientID, secret)
}

// assertionFixture is a platform issuer that takes the identity assertions
// of one trusted issuer, whose keys it fetches over TLS. A test changes what
// it needs before the first request.
type assertionFixture struct {
	idp     *keyIssuer
	key     *ecdsa.PrivateKey
	grants  *assertionGrants
	clients *lookups
	cfg     Config
}

func newAssertionFixture(t *testing.T) *assertionFixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	idp := newKeyIssuer(t)
	idp.keys = []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "ec-1", Algorithm: string(jose.ES256), Use: "sig"}}
	f := &assertionFixture{
		idp: idp,
		key: key,
		grants: &assertionGrants{
			trusted: map[string]*service.TrustedAssertionIssuer{idp.issuer: {
				Issuer:     idp.issuer,
				Connection: &domain.IDJAGConnection{ID: "idp_1", Issuer: idp.issuer, Domains: []string{"example.com"}, Enabled: true},
			}},
			tokens: service.IssuedTokens{AccessToken: domain.NewSecret("the-access-token"), ExpiresIn: domain.AccessTokenTTL, Scopes: []string{"user.read"}},
		},
		clients: &lookups{ClientResolver: clients{
			documentClient: {Type: "public", GrantTypes: []string{"authorization_code"}},
			declaredClient: {GrantTypes: []string{"urn:ietf:params:oauth:grant-type:jwt-bearer"}},
			"shop":         shop["shop"],
		}},
	}
	f.cfg = Config{
		PlatformEnabled: true,
		Settings:        deployed,
		Clients:         f.clients,
		Assertions:      f.grants,
		IssuerKeys:      NewIssuerKeys(idp.server.Client()),
		PlatformAPI: &ProtectedAPI{
			Identifiers:    platformAPI.Identifiers,
			Narrowed:       platformAPI.Narrowed,
			Scopes:         platformAPI.Scopes,
			Asserted:       mcpEndpoint,
			AssertedScopes: func() ([]string, error) { return []string{"team.read", "user.read"}, nil },
		},
	}
	return f
}

// claims are those of a good assertion for documentClient, with set applied;
// a nil value removes the claim.
func (f *assertionFixture) claims(set map[string]any) map[string]any {
	now := time.Now()
	claims := map[string]any{
		"iss":       f.idp.issuer,
		"sub":       "idp-user-1",
		"aud":       assertionAudience,
		"client_id": documentClient,
		"jti":       "jti-1",
		"iat":       now.Unix(),
		"exp":       now.Add(4 * time.Minute).Unix(),
		"email":     "ada@example.com",
	}
	maps.Copy(claims, set)
	maps.DeleteFunc(claims, func(_ string, value any) bool { return value == nil })
	return claims
}

// assertion is a good assertion, with set applied to its claims, signed with
// the issuer's key.
func (f *assertionFixture) assertion(t *testing.T, set map[string]any) string {
	t.Helper()
	return signAssertion(t, jose.ES256, f.key, map[string]any{"kid": "ec-1", "typ": AssertionType}, f.claims(set))
}

// trade posts assertion to the platform issuer's token endpoint for
// documentClient, with set applied to the form as in tokenForm.
func (f *assertionFixture) trade(t *testing.T, assertion string, set map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return f.send(t, http.MethodPost, "/oauth/token", assertionForm(assertion, set), "")
}

func (f *assertionFixture) send(t *testing.T, method, target string, form url.Values, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	r.Host = "api.example.com"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	newMux(t, f.cfg).ServeHTTP(rec, r)
	return rec
}

// assertionForm is a request that trades assertion for documentClient, with
// set applied; an empty value removes the parameter.
func assertionForm(assertion string, set map[string]string) url.Values {
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
		"client_id":  {documentClient},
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

// signAssertion signs payload, JSON of its own or text as it is, with key
// under alg and the header parameters.
func signAssertion(t *testing.T, alg jose.SignatureAlgorithm, key any, header map[string]any, payload any) string {
	t.Helper()
	options := &jose.SignerOptions{}
	for name, value := range header {
		options.WithHeader(jose.HeaderKey(name), value)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: key}, options)
	require.NoError(t, err)
	raw, isText := payload.(string)
	if !isText {
		encoded, err := json.Marshal(payload)
		require.NoError(t, err)
		raw = string(encoded)
	}
	signed, err := signer.Sign([]byte(raw))
	require.NoError(t, err)
	compact, err := signed.CompactSerialize()
	require.NoError(t, err)
	return compact
}

// basic is the Authorization header of a client that authenticates with
// HTTP Basic.
func basic(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

// A checked assertion of a trusted issuer is traded for the token of its
// person, client and target. Its times may be off by the clock skew.
func TestAssertionGrantTradesAnAssertion(t *testing.T) {
	t.Parallel()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	tests := []struct {
		name string
		// claims are applied to a good assertion's.
		claims map[string]any
		// sign replaces how the assertion is signed.
		sign          func(t *testing.T, f *assertionFixture) string
		form          map[string]string
		authorization string
		wantClient    string
		wantScopes    []string
	}{
		{name: "a client with a document"},
		{
			name: "an RS256 key of the issuer",
			sign: func(t *testing.T, f *assertionFixture) string {
				f.idp.keys = append(f.idp.keys, jose.JSONWebKey{Key: &rsaKey.PublicKey, KeyID: "rsa-1"})
				return signAssertion(t, jose.RS256, rsaKey, map[string]any{"kid": "rsa-1", "typ": AssertionType}, f.claims(nil))
			},
		},
		{
			name:       "a declared client with its secret in the form",
			claims:     map[string]any{"client_id": declaredClient},
			form:       map[string]string{"client_id": declaredClient, "client_secret": clientSecret},
			wantClient: declaredClient,
		},
		{
			name:          "a declared client with its secret in the header",
			claims:        map[string]any{"client_id": declaredClient},
			form:          map[string]string{"client_id": ""},
			authorization: basic(declaredClient, url.QueryEscape(specialSecret)),
			wantClient:    declaredClient,
		},
		{name: "an audience in a list", claims: map[string]any{"aud": []string{assertionAudience}}},
		{name: "expired within the skew", claims: map[string]any{
			"iat": time.Now().Add(-4 * time.Minute).Unix(), "exp": time.Now().Add(-30 * time.Second).Unix(),
		}},
		{name: "issued ahead within the skew", claims: map[string]any{"iat": time.Now().Add(30 * time.Second).Unix()}},
		{name: "not before ahead within the skew", claims: map[string]any{"nbf": time.Now().Add(30 * time.Second).Unix()}},
		{name: "the connection's own tenant", claims: map[string]any{"aud_tenant": "idp_1"}},
		{
			name:       "the resource and the scopes the assertion names",
			claims:     map[string]any{"resource": mcpEndpoint, "scope": "user.read"},
			wantScopes: []string{"user.read"},
		},
		{
			name:       "the request narrows the assertion",
			claims:     map[string]any{"resource": mcpEndpoint, "scope": "user.read team.read"},
			form:       map[string]string{"resource": mcpEndpoint + "/x/users", "scope": "team.read"},
			wantScopes: []string{"team.read"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			assertion := ""
			if tt.sign != nil {
				assertion = tt.sign(t, f)
			} else {
				assertion = f.assertion(t, tt.claims)
			}

			rec := f.send(t, http.MethodPost, "/oauth/token", assertionForm(assertion, tt.form), tt.authorization)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			var body map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, map[string]any{
				"access_token": "the-access-token", "token_type": "Bearer", "expires_in": domain.AccessTokenTTL.Seconds(), "scope": "user.read",
			}, body, "no refresh token")
			assert.Equal(t, []string{domain.PlatformProjectID + " " + f.idp.issuer}, f.grants.asked)
			require.Len(t, f.grants.got, 1)
			got := f.grants.got[0]
			assert.WithinDuration(t, time.Now(), got.ExpiresAt, 5*time.Minute)
			got.ExpiresAt = time.Time{}
			want := service.AssertionGrantInput{
				ProjectID: domain.PlatformProjectID,
				Issuer:    assertionAudience,
				Trusted:   f.grants.trusted[f.idp.issuer],
				Email:     "ada@example.com",
				JTI:       "jti-1",
				ClientID:  documentClient,
				Resource:  mcpEndpoint,
				Scopes:    []string{"team.read", "user.read"},
			}
			if tt.wantClient != "" {
				want.ClientID = tt.wantClient
			}
			if tt.wantScopes != nil {
				want.Scopes = tt.wantScopes
			}
			assert.Equal(t, want, got)
		})
	}
}

// Every flaw of an assertion is refused on its own, as invalid_grant that
// says which: each case is a good assertion but for the one thing its name
// says. Nothing is granted, and no client is looked up: that may fetch a
// document from a host the request names.
func TestAssertionGrantRefusesTheAssertion(t *testing.T) {
	t.Parallel()
	stranger, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	header := map[string]any{"kid": "ec-1", "typ": AssertionType}
	in := func(d time.Duration) int64 { return time.Now().Add(d).Unix() }
	const (
		notSigned   = "the assertion is no JWT signed with ES256 or RS256"
		notItsKey   = "the assertion is not signed with a key of its issuer"
		wrongType   = "the assertion's typ must be " + AssertionType
		oneAudience = "the assertion must have one audience"
		thisIssuer  = "the assertion's audience is not this issuer"
		noTimes     = "the assertion must have exp and iat"
	)
	tests := []struct {
		name string
		// claims are applied to a good assertion's.
		claims map[string]any
		// make replaces the assertion.
		make func(t *testing.T, f *assertionFixture) string
		want string
		// wantNoFetch is set when the issuer must not be asked for its keys.
		wantNoFetch bool
	}{
		// What it is, before anything is fetched for it.
		{name: "larger than an assertion is", claims: map[string]any{"padding": strings.Repeat("x", maxAssertionBytes)}, want: "the assertion is too large", wantNoFetch: true},
		{name: "no JWT", make: func(*testing.T, *assertionFixture) string { return "not.a.jwt" }, want: notSigned, wantNoFetch: true},
		{name: "unsigned", want: notSigned, wantNoFetch: true, make: func(t *testing.T, f *assertionFixture) string {
			claims, err := json.Marshal(f.claims(nil))
			require.NoError(t, err)
			encode := base64.RawURLEncoding.EncodeToString
			return encode([]byte(`{"alg":"none","kid":"ec-1","typ":"`+AssertionType+`"}`)) + "." + encode(claims) + "."
		}},
		{name: "HMAC keyed with the issuer's public key", want: notSigned, wantNoFetch: true, make: func(t *testing.T, f *assertionFixture) string {
			public, err := x509.MarshalPKIXPublicKey(&f.key.PublicKey)
			require.NoError(t, err)
			return signAssertion(t, jose.HS256, public, header, f.claims(nil))
		}},
		{name: "claims that are no JSON object", want: "the assertion's claims cannot be read", wantNoFetch: true, make: func(t *testing.T, f *assertionFixture) string {
			return signAssertion(t, jose.ES256, f.key, header, `"claims"`)
		}},
		// Whose it is.
		{name: "no issuer", claims: map[string]any{"iss": nil}, want: "the assertion's issuer is not trusted", wantNoFetch: true},
		{name: "another issuer", claims: map[string]any{"iss": "https://other.example"}, want: "the assertion's issuer is not trusted", wantNoFetch: true},
		{name: "no key named", want: notItsKey, wantNoFetch: true, make: func(t *testing.T, f *assertionFixture) string {
			return signAssertion(t, jose.ES256, f.key, map[string]any{"typ": AssertionType}, f.claims(nil))
		}},
		{name: "a key the issuer does not publish", want: notItsKey, make: func(t *testing.T, f *assertionFixture) string {
			return signAssertion(t, jose.ES256, stranger, map[string]any{"kid": "ec-2", "typ": AssertionType}, f.claims(nil))
		}},
		{name: "a key the assertion brings itself", want: notItsKey, make: func(t *testing.T, f *assertionFixture) string {
			own := jose.JSONWebKey{Key: &stranger.PublicKey, KeyID: "ec-2", Algorithm: string(jose.ES256), Use: "sig"}
			return signAssertion(t, jose.ES256, stranger, map[string]any{"kid": "ec-2", "typ": AssertionType, "jwk": own}, f.claims(nil))
		}},
		{name: "another key under the issuer's kid", want: "the assertion's signature is invalid", make: func(t *testing.T, f *assertionFixture) string {
			return signAssertion(t, jose.ES256, stranger, header, f.claims(nil))
		}},
		{name: "claims changed after it was signed", want: "the assertion's signature is invalid", make: func(t *testing.T, f *assertionFixture) string {
			signed, other := strings.Split(f.assertion(t, nil), "."), strings.Split(f.assertion(t, map[string]any{"email": "eve@example.com"}), ".")
			return signed[0] + "." + other[1] + "." + signed[2]
		}},
		// What it is for.
		{name: "no typ", want: wrongType, make: func(t *testing.T, f *assertionFixture) string {
			return signAssertion(t, jose.ES256, f.key, map[string]any{"kid": "ec-1"}, f.claims(nil))
		}},
		{name: "another JWT of the issuer", want: wrongType, make: func(t *testing.T, f *assertionFixture) string {
			return signAssertion(t, jose.ES256, f.key, map[string]any{"kid": "ec-1", "typ": "JWT"}, f.claims(nil))
		}},
		{name: "no audience", claims: map[string]any{"aud": nil}, want: oneAudience},
		{name: "two audiences", claims: map[string]any{"aud": []string{assertionAudience, "https://other.example/oauth"}}, want: oneAudience},
		{name: "another audience", claims: map[string]any{"aud": "https://other.example/oauth"}, want: thisIssuer},
		{name: "the issuer with a trailing slash", claims: map[string]any{"aud": assertionAudience + "/"}, want: thisIssuer},
		{name: "a customer project's issuer", claims: map[string]any{"aud": assertionAudience + "/proj_123"}, want: thisIssuer},
		{name: "another client's", claims: map[string]any{"client_id": declaredClient}, want: "the assertion was issued to another client"},
		{name: "no client", claims: map[string]any{"client_id": nil}, want: "the assertion was issued to another client"},
		{name: "another connection's tenant", claims: map[string]any{"aud_tenant": "idp_2"}, want: "the assertion's aud_tenant is not the issuer's connection"},
		// Whom it names.
		{name: "no subject", claims: map[string]any{"sub": nil}, want: "the assertion names no subject"},
		{name: "no email", claims: map[string]any{"email": nil}, want: "the assertion names no email"},
		// When it holds.
		{name: "no expiry", claims: map[string]any{"exp": nil}, want: noTimes},
		{name: "no time of issue", claims: map[string]any{"iat": nil}, want: noTimes},
		{name: "expired", claims: map[string]any{"iat": in(-5 * time.Minute), "exp": in(-90 * time.Second)}, want: "the assertion has expired"},
		{name: "issued in the future", claims: map[string]any{"iat": in(90 * time.Second)}, want: "the assertion was issued in the future"},
		{name: "not valid yet", claims: map[string]any{"nbf": in(90 * time.Second)}, want: "the assertion is not valid yet"},
		{name: "lasting longer than one exchange takes", claims: map[string]any{"exp": in(domain.MaxAssertionLifetime + 30*time.Second)}, want: "the assertion lasts too long"},
		// How often it is used.
		{name: "no jti", claims: map[string]any{"jti": nil}, want: "the assertion has no jti"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			assertion := ""
			if tt.make != nil {
				assertion = tt.make(t, f)
			} else {
				assertion = f.assertion(t, tt.claims)
			}

			rec := f.trade(t, assertion, nil)

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, tokenError{Error: "invalid_grant", Description: tt.want}, decodeTokenError(t, rec))
			assert.Empty(t, f.grants.got, "nothing is granted")
			assert.Zero(t, f.clients.count, "no client is looked up")
			if tt.wantNoFetch {
				assert.Zero(t, f.idp.fetches.Load(), "the issuer is not asked for its keys")
			} else {
				assert.EqualValues(t, 1, f.idp.fetches.Load())
			}
		})
	}
}

// A request that a filter in front of the endpoint could read another way,
// or that names no client, is refused before the assertion is read.
func TestAssertionGrantRefusesTheRequest(t *testing.T) {
	t.Parallel()
	invalidClient := tokenError{Error: "invalid_client", Description: "client authentication failed"}
	tests := []struct {
		name          string
		method        string
		form          map[string]string
		repeated      string
		query         string
		authorization string
		wantStatus    int
		want          tokenError
	}{
		{
			name: "a method other than POST", method: http.MethodPut,
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_request", Description: "the method must be POST"},
		},
		{
			// The assertion is a credential, and a URL is logged.
			name: "a parameter in the URL", query: "?scope=user.read",
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_request", Description: "parameters must be in the request body"},
		},
		{
			name: "a parameter sent twice", repeated: "resource",
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_request", Description: "a parameter is repeated"},
		},
		{
			name: "a client assertion", form: map[string]string{"client_assertion": "x.y.z"},
			wantStatus: http.StatusUnauthorized, want: tokenError{Error: "invalid_client", Description: "client assertions are not supported"},
		},
		{
			name: "a client assertion's type", form: map[string]string{"client_assertion_type": "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
			wantStatus: http.StatusUnauthorized, want: tokenError{Error: "invalid_client", Description: "client assertions are not supported"},
		},
		{
			name: "the client in the header and in the form", authorization: basic(declaredClient, clientSecret),
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_request", Description: "authenticate the client one way"},
		},
		{
			name: "the client in the header and its secret in the form", form: map[string]string{"client_id": "", "client_secret": clientSecret},
			authorization: basic(declaredClient, clientSecret),
			wantStatus:    http.StatusBadRequest, want: tokenError{Error: "invalid_request", Description: "authenticate the client one way"},
		},
		{
			name: "a client ID in the header that is not URL-encoded", form: map[string]string{"client_id": ""},
			authorization: basic("%zz", clientSecret),
			wantStatus:    http.StatusUnauthorized, want: invalidClient,
		},
		{
			name: "a secret in the header that is not URL-encoded", form: map[string]string{"client_id": ""},
			authorization: basic(declaredClient, "%zz"),
			wantStatus:    http.StatusUnauthorized, want: invalidClient,
		},
		{
			name: "no client", form: map[string]string{"client_id": ""},
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_request", Description: "client_id is required"},
		},
		{
			// Postgres stores no NUL.
			name: "a client ID no database stores", form: map[string]string{"client_id": "agent\x00"},
			wantStatus: http.StatusUnauthorized, want: invalidClient,
		},
		{
			name: "a client ID longer than any", form: map[string]string{"client_id": strings.Repeat("a", maxClientIDLength+1)},
			wantStatus: http.StatusUnauthorized, want: invalidClient,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			form := assertionForm(f.assertion(t, nil), tt.form)
			if tt.repeated != "" {
				form[tt.repeated] = []string{mcpEndpoint, mcpEndpoint}
			}
			method := http.MethodPost
			if tt.method != "" {
				method = tt.method
			}

			rec := f.send(t, method, "/oauth/token"+tt.query, form, tt.authorization)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Empty(t, f.grants.asked, "the assertion is not read")
			assert.Empty(t, f.grants.got)
		})
	}
}

// The client of a good assertion still authenticates as any other of the
// token endpoint does, and a declared one must be allowed the grant.
func TestAssertionGrantRefusesTheClient(t *testing.T) {
	t.Parallel()
	refused := tokenError{Error: "invalid_client", Description: "client authentication failed"}
	tests := []struct {
		name       string
		clientID   string
		secret     string
		clients    ClientResolver
		wantStatus int
		want       tokenError
	}{
		{name: "unknown, with a document's ID", clientID: "https://other.example/client.json", wantStatus: http.StatusUnauthorized, want: refused},
		{name: "a document that describes no client", clientID: documentClient, clients: failing{err: domain.ErrClientDocumentInvalid("no redirect_uris")}, wantStatus: http.StatusUnauthorized, want: refused},
		{name: "a document the project does not admit", clientID: documentClient, clients: failing{err: domain.ErrClientDocumentNotAdmitted()}, wantStatus: http.StatusUnauthorized, want: refused},
		{name: "a document whose host does not answer", clientID: documentClient, clients: failing{err: domain.ErrClientDocumentUnavailable("timeout")}, wantStatus: http.StatusServiceUnavailable, want: tokenError{Error: "temporarily_unavailable"}},
		{name: "declared, without its secret", clientID: declaredClient, wantStatus: http.StatusUnauthorized, want: tokenError{Error: "invalid_client", Description: "the client must authenticate with its client secret"}},
		{name: "declared, with a wrong secret", clientID: declaredClient, secret: "wrong", wantStatus: http.StatusUnauthorized, want: refused},
		{name: "declared without the grant", clientID: "shop", secret: clientSecret, wantStatus: http.StatusBadRequest, want: tokenError{Error: "unauthorized_client", Description: "the client may not use the jwt-bearer grant"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			if tt.clients != nil {
				f.cfg.Clients = tt.clients
			}

			rec := f.trade(t, f.assertion(t, map[string]any{"client_id": tt.clientID}), map[string]string{"client_id": tt.clientID, "client_secret": tt.secret})

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Empty(t, f.grants.got, "nothing is granted")
		})
	}
}

// The token is for the MCP endpoint and nothing else, and the request may
// not widen what the assertion is for.
func TestAssertionGrantRefusesTheTarget(t *testing.T) {
	t.Parallel()
	const api = "https://api.example.com/api/v1"
	onlyMCP := tokenError{Error: "invalid_target", Description: "an identity assertion gets a token for the MCP endpoint only"}
	tests := []struct {
		name   string
		claims map[string]any
		form   map[string]string
		want   tokenError
	}{
		{name: "the assertion names the API", claims: map[string]any{"resource": api}, want: onlyMCP},
		{name: "the request and the assertion name the API", claims: map[string]any{"resource": api}, form: map[string]string{"resource": api}, want: onlyMCP},
		{name: "a name that only starts like the MCP endpoint's", form: map[string]string{"resource": mcpEndpoint + "-other"}, want: onlyMCP},
		{
			name: "the request names another resource than the assertion", claims: map[string]any{"resource": api}, form: map[string]string{"resource": mcpEndpoint},
			want: tokenError{Error: "invalid_target", Description: "resource is not the assertion's resource"},
		},
		{
			name: "the request asks for a scope the assertion does not name", claims: map[string]any{"scope": "user.read"}, form: map[string]string{"scope": "team.read"},
			want: tokenError{Error: "invalid_scope", Description: "no requested scope is one a token from an identity assertion can hold: it only reads"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)

			rec := f.trade(t, f.assertion(t, tt.claims), tt.form)

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.Empty(t, f.grants.got, "nothing is granted")
		})
	}
}

// What the service refuses is a refusal of the assertion or its person;
// what the server could not decide is a fault, never a refusal, so a client
// does not drop a good assertion for it.
func TestAssertionGrantAnswersWhatFails(t *testing.T) {
	t.Parallel()
	unavailable := tokenError{Error: "temporarily_unavailable"}
	fault := tokenError{Error: "server_error"}
	tests := []struct {
		name       string
		change     func(f *assertionFixture)
		wantStatus int
		want       tokenError
	}{
		{
			name: "used before", change: func(f *assertionFixture) { f.grants.grantErr = service.ErrAssertionReplayed },
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_grant", Description: "the assertion was used before"},
		},
		{
			name: "expired by the time it is used", change: func(f *assertionFixture) { f.grants.grantErr = service.ErrAssertionExpired },
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_grant", Description: "the assertion expired"},
		},
		{
			name: "nobody to act for", change: func(f *assertionFixture) { f.grants.grantErr = domain.ErrUserNotFound() },
			wantStatus: http.StatusBadRequest,
			want:       tokenError{Error: "access_denied", Description: "the assertion's email is not at one of the connection's domains, or no active platform user has it"},
		},
		{name: "the grant's store does not answer", change: func(f *assertionFixture) { f.grants.grantErr = domain.ErrUnavailable() }, wantStatus: http.StatusServiceUnavailable, want: unavailable},
		{name: "the grant fails", change: func(f *assertionFixture) { f.grants.grantErr = domain.ErrInternal(errors.New("boom")) }, wantStatus: http.StatusInternalServerError, want: fault},
		{name: "the connections' store does not answer", change: func(f *assertionFixture) { f.grants.trustedErr = domain.ErrUnavailable() }, wantStatus: http.StatusServiceUnavailable, want: unavailable},
		{name: "reading the connections fails", change: func(f *assertionFixture) { f.grants.trustedErr = errors.New("boom") }, wantStatus: http.StatusInternalServerError, want: fault},
		{
			name: "the assertion's issuer does not answer", change: func(f *assertionFixture) { f.idp.status = http.StatusBadGateway },
			wantStatus: http.StatusServiceUnavailable, want: tokenError{Error: "temporarily_unavailable", Description: "the assertion's issuer did not answer"},
		},
		{
			name: "the issuer serves no OAuth", change: func(f *assertionFixture) { f.cfg.Settings = settings{} },
			wantStatus: http.StatusBadRequest, want: tokenError{Error: "invalid_grant", Description: "the assertion's audience serves no tokens"},
		},
		{name: "the settings' store does not answer", change: func(f *assertionFixture) { f.cfg.Settings = settings{err: domain.ErrUnavailable()} }, wantStatus: http.StatusServiceUnavailable, want: unavailable},
		{
			name: "the MCP endpoint offers no scopes", change: func(f *assertionFixture) { f.cfg.PlatformAPI.AssertedScopes = nil },
			wantStatus: http.StatusInternalServerError, want: tokenError{Error: "server_error", Description: "the MCP endpoint offers no scopes"},
		},
		{
			name: "reading the scopes fails", change: func(f *assertionFixture) {
				f.cfg.PlatformAPI.AssertedScopes = func() ([]string, error) { return nil, errors.New("boom") }
			},
			wantStatus: http.StatusInternalServerError, want: fault,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			tt.change(f)

			rec := f.trade(t, f.assertion(t, nil), nil)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.want, decodeTokenError(t, rec))
			assert.NotContains(t, rec.Body.String(), "boom", "a fault does not say its cause")
		})
	}
}

// Only the platform project's issuer takes identity assertions, and only
// where the server is set up for them. Anywhere else the grant is unknown
// and the assertion is not read.
func TestAssertionGrantIsServedOnlyOnThePlatformIssuer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		path   string
		change func(cfg *Config)
	}{
		{name: "a customer project's issuer", path: tokenPath},
		{name: "the platform project named as a tenant", path: "/oauth/" + domain.PlatformProjectID + "/token"},
		{name: "no platform project", change: func(cfg *Config) { cfg.PlatformEnabled = false }},
		{name: "no grants", change: func(cfg *Config) { cfg.Assertions = nil }},
		{name: "no issuer keys", change: func(cfg *Config) { cfg.IssuerKeys = nil }},
		{name: "no API", change: func(cfg *Config) { cfg.PlatformAPI = nil }},
		{name: "an API without an MCP endpoint", change: func(cfg *Config) { cfg.PlatformAPI = platformAPI }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newAssertionFixture(t)
			if tt.change != nil {
				tt.change(&f.cfg)
			}
			path := "/oauth/token"
			if tt.path != "" {
				path = tt.path
			}

			rec := f.send(t, http.MethodPost, path, assertionForm(f.assertion(t, nil), nil), "")

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, "unsupported_grant_type", decodeTokenError(t, rec).Error)
			assert.Empty(t, f.grants.asked, "the assertion is not read")
			assert.Empty(t, f.grants.got)
		})
	}
}
