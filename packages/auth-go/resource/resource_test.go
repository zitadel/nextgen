package resource_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/testkit"
)

const api = "https://orders.example.com"

type app struct {
	issuer *testkit.ZitadelFakeIssuer
	clock  *testkit.ZitadelFixedClock
	parts  resource.ZitadelResourceParts
}

func newApp(t *testing.T) app {
	t.Helper()
	clock := testkit.NewFixedClock(time.Unix(1_700_000_000, 0))
	issuer := testkit.NewFakeIssuer(t, clock)
	cfg, err := issuer.Config().WithDefaults()
	if err != nil {
		t.Fatal(err)
	}
	services := port.ZitadelServices{Clock: clock.Now}.WithDefaults()
	discovery := metadata.NewDiscovery(services.HTTPClient, services.Cache, clock.Now)
	source := func(ctx context.Context) (metadata.ZitadelServerMetadata, error) {
		return discovery.Discover(ctx, cfg.Issuer)
	}
	client, err := credential.NewSecretCredential("", cfg.ClientSecret)
	if err != nil {
		t.Fatal(err)
	}
	tokens := grant.NewTokenClient(services, source, client, cfg.ClientID)
	local := resource.NewLocalVerifierFrom(func(ctx context.Context) (*jose.ZitadelKeySet, error) {
		m, err := source(ctx)
		if err != nil {
			return nil, err
		}
		return jose.NewKeySet(services.HTTPClient, m.KeysURL, services.Cache, clock.Now), nil
	}, dialect.NewV4(), jose.StandardAlgorithms(), clock.Now, time.Minute)
	return app{issuer: issuer, clock: clock, parts: resource.ZitadelResourceParts{
		Issuer: cfg.Issuer, Local: local,
		Remote: func(d time.Duration) dialect.ZitadelTokenVerifier {
			return resource.NewRemoteVerifier(tokens, dialect.NewV4(), services, d)
		},
	}}
}

func (a app) call(t *testing.T, target string, header []string, opts ...resource.ZitadelResourceOption) *httptest.ResponseRecorder {
	t.Helper()
	protected, err := resource.NewProtectedResource(a.parts, api, opts...)
	if err != nil {
		t.Fatal(err)
	}
	handler := guard.Middleware(protected.Guard())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := resource.PrincipalFrom(r.Context())
		_, _ = io.WriteString(w, string(p.ID()))
	}))
	r := httptest.NewRequest(http.MethodGet, target, nil)
	for _, h := range header {
		r.Header.Add("Authorization", h)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestGuard(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ada := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("reader"), testkit.WithScope("orders:read"))
	good := "Bearer " + a.issuer.Token(ada, api)
	for name, c := range map[string]struct {
		target string
		header []string
		opts   []resource.ZitadelResourceOption
		status int
		says   string
	}{
		"role and scope": {"/", []string{good}, []resource.ZitadelResourceOption{resource.WithRoles("reader"), resource.WithScopes("orders:read")}, 200, ""},
		"introspection":  {"/", []string{good}, []resource.ZitadelResourceOption{resource.WithIntrospection(resource.CacheFor(time.Minute))}, 200, ""},
		"two headers":    {"/", []string{good, good}, nil, 400, "invalid_request"},
		"opaque":         {"/", []string{"Bearer abc"}, nil, 401, "invalid_token"},
		"other audience": {"/", []string{"Bearer " + a.issuer.Token(ada, "https://other")}, nil, 401, "invalid_token"},
		"scope":          {"/", []string{good}, []resource.ZitadelResourceOption{resource.WithScopes("orders:write")}, 403, "insufficient_scope"},
		"role":           {"/", []string{good}, []resource.ZitadelResourceOption{resource.WithRoles("admin")}, 403, ""},
		"service":        {"/", []string{"Bearer " + a.issuer.ServiceToken("job", api)}, nil, 403, ""},
		"service allowed": {"/", []string{"Bearer " + a.issuer.ServiceToken("job", api)},
			[]resource.ZitadelResourceOption{resource.WithCallers(dialect.UserKind(), dialect.ServiceKind())}, 200, ""},
		"problem": {"/", nil, []resource.ZitadelResourceOption{resource.WithProblemDetails()}, 401, ""},
	} {
		w := a.call(t, c.target, c.header, c.opts...)
		if w.Code != c.status || !strings.Contains(w.Header().Get("WWW-Authenticate"), c.says) {
			t.Error(name, w.Code, w.Header().Get("WWW-Authenticate"))
		}
		if name == "problem" && w.Header().Get("Content-Type") != "application/problem+json" {
			t.Error(name, w.Header())
		}
	}
}

func TestExpiredAndBoundAndForgedTokens(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	now := float64(a.clock.Now().Unix())
	claims := func(change func(jose.ZitadelClaims)) jose.ZitadelClaims {
		c := jose.ZitadelClaims{"iss": a.issuer.URL, "aud": api, "sub": "ada", "auth_time": now, "jti": "1", "exp": now + 60}
		change(c)
		return c
	}
	header := func(typ string, change func(jose.ZitadelClaims)) []string {
		return []string{"Bearer " + a.issuer.Sign(typ, claims(change))}
	}
	for name, c := range map[string]struct {
		header []string
		status int
	}{
		"v4 type":    {header("JWT", func(jose.ZitadelClaims) {}), 200},
		"id token":   {header("JWT", func(c jose.ZitadelClaims) { c["nonce"] = "n" }), 401},
		"logout":     {header("logout+jwt", func(jose.ZitadelClaims) {}), 401},
		"expired":    {header("at+jwt", func(c jose.ZitadelClaims) { c["exp"] = now - 120 }), 401},
		"no expiry":  {header("at+jwt", func(c jose.ZitadelClaims) { delete(c, "exp") }), 401},
		"bound":      {header("at+jwt", func(c jose.ZitadelClaims) { c["cnf"] = map[string]any{"jkt": "x"} }), 401},
		"other iss":  {header("at+jwt", func(c jose.ZitadelClaims) { c["iss"] = "https://evil" }), 401},
		"none alg":   {[]string{"Bearer eyJhbGciOiJub25lIn0.eyJzdWIiOiJhZGEifQ."}, 401},
		"bad signer": {[]string{header("at+jwt", func(jose.ZitadelClaims) {})[0] + "A"}, 401},
	} {
		if w := a.call(t, "/", c.header); w.Code != c.status {
			t.Error(name, w.Code)
		}
	}
}

func TestPublishesItsMetadata(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	protected, err := resource.NewProtectedResource(a.parts, api+"/v1", resource.WithScopes("orders:read"))
	if err != nil || protected.MetadataURL() != api+"/.well-known/oauth-protected-resource/v1" {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	protected.Document().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(w.Body.String(), `"authorization_servers"`) || !strings.Contains(w.Body.String(), "orders:read") {
		t.Fatal(w.Body.String())
	}
	for _, bad := range []string{"http://orders.example.com", "nonsense", api + "?a=1", "https://user:s3cret@orders.example.com", "https://user@orders.example.com"} {
		if _, err := resource.NewProtectedResource(a.parts, identifier.ZitadelResourceURL(bad)); !errors.Is(err, failure.CodeConfigInvalid) || strings.Contains(err.Error(), "s3cret") {
			t.Error(bad, err)
		}
	}
}

type ignoresTheKey struct{}

func (ignoresTheKey) Check(*http.Request, jose.ZitadelClaims) (http.Header, error) { return nil, nil }

func TestABoundTokenNeedsACheckOfItsKey(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	now := float64(a.clock.Now().Unix())
	token := a.issuer.Sign("at+jwt", jose.ZitadelClaims{"iss": a.issuer.URL, "aud": api, "sub": "ada", "auth_time": now,
		"jti": "1", "exp": now + 60, "cnf": map[string]any{"jkt": "someoneElsesKey"}})
	if w := a.call(t, "/", []string{"Bearer " + token}, resource.WithProofs(ignoresTheKey{})); w.Code != 401 {
		t.Error(w.Code)
	}
	signature, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{key(t)}, a.clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	for _, both := range [][]proof.ZitadelProofChecker{{ignoresTheKey{}, signature}, {signature, ignoresTheKey{}}} {
		if w := a.call(t, "/", []string{"Bearer " + token}, resource.WithProofs(both...)); w.Code != 401 {
			t.Error("with a second checker", w.Code)
		}
	}
}

func key(t *testing.T) jose.ZitadelPublicKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(private, jose.ES256, "agent")
	if err != nil {
		t.Fatal(err)
	}
	return signer.PublicKey()
}

func TestRefusesARoleOfACallerWithoutAnActiveTeam(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	token := a.issuer.Token(testkit.NewFakeUser("ada", testkit.WithRole("admin")), api)
	if w := a.call(t, "/", []string{"Bearer " + token}, resource.WithRoles("admin")); w.Code != 403 {
		t.Error(w.Code)
	}
}

func TestNeedsEveryRoleOfTheListInTheActiveTeam(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	both := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("reader"), testkit.WithRole("admin"))
	one := testkit.NewFakeUser("bob", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	roles := []resource.ZitadelResourceOption{resource.WithRoles("reader", "admin")}
	if w := a.call(t, "/", []string{"Bearer " + a.issuer.Token(both, api)}, roles...); w.Code != 200 {
		t.Error(w.Code)
	}
	if w := a.call(t, "/", []string{"Bearer " + a.issuer.Token(one, api)}, roles...); w.Code != 403 {
		t.Error(w.Code)
	}
}

type brokenVerifier struct{}

func (brokenVerifier) Verify(context.Context, credential.ZitadelAccessToken, dialect.ZitadelExpectation) (dialect.ZitadelPrincipal, error) {
	return dialect.ZitadelPrincipal{}, failure.New(failure.CodeConfigInvalid, failure.Field("issuer"))
}

func TestAConfigErrorIsNotAClientError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.parts.Local = brokenVerifier{}
	token := a.issuer.Token(testkit.NewFakeUser("ada"), api)
	if w := a.call(t, "/", []string{"Bearer " + token}); w.Code != http.StatusInternalServerError {
		t.Error(w.Code)
	}
}

func TestNamesTheScopesInThe401Of(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for name, header := range map[string][]string{"none": nil, "bad": {"Bearer x.y.z"}, "other audience": {"Bearer " + a.issuer.Token(testkit.NewFakeUser("ada"), "https://other")}} {
		w := a.call(t, "/", header, resource.WithScopes("orders:read"))
		if got := w.Header().Get("WWW-Authenticate"); w.Code != 401 || !strings.Contains(got, `scope="orders:read"`) {
			t.Error(name, w.Code, got)
		}
	}
}

// dpopClient is a client with its key, and the token of the fake issuer that is
// bound to it.
type dpopClient struct {
	sender *proof.ZitadelDPoPSender
	token  string
}

func (a app) dpopClient(t *testing.T) dpopClient {
	t.Helper()
	sender := dpopSender(t, a.clock.Now)
	now := float64(a.clock.Now().Unix())
	return dpopClient{sender: sender, token: a.issuer.Sign("at+jwt", jose.ZitadelClaims{
		"iss": a.issuer.URL, "aud": api, "sub": "ada", "auth_time": now, "jti": "bound", "exp": now + 3600,
		"cnf": map[string]any{"jkt": string(sender.Thumbprint())},
	})}
}

func dpopSender(t *testing.T, clock func() time.Time) *proof.ZitadelDPoPSender {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(private, jose.ES256, "")
	if err != nil {
		t.Fatal(err)
	}
	sender, err := proof.NewDPoPSender(signer, clock)
	if err != nil {
		t.Fatal(err)
	}
	return sender
}

func (a app) checker(t *testing.T, opts ...proof.ZitadelDPoPOption) *proof.ZitadelDPoPChecker {
	t.Helper()
	c, err := proof.NewDPoPChecker(proof.NewReplayGuard(port.NewMemoryCache(a.clock.Now, 100)), a.clock.Now, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// request is what the server sees: a relative address and a Host header.
func request(t *testing.T, sender *proof.ZitadelDPoPSender, scheme, token, signedFor string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/orders", nil)
	r.Host = "evil.example.com"
	if signedFor != "" {
		access, _ := credential.NewAccessToken(token)
		out, err := sender.Prove(httptest.NewRequest(http.MethodGet, signedFor, nil), &access, "")
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("DPoP", out.Header.Get("DPoP"))
	}
	if scheme != "" {
		r.Header.Set("Authorization", scheme+" "+token)
	}
	return r
}

func TestAnswersTheDPoPCases(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	client := a.dpopClient(t)
	unbound := a.issuer.Token(testkit.NewFakeUser("ada"), api)
	strict := []resource.ZitadelResourceOption{resource.WithProofs(a.checker(t))}
	mixed := []resource.ZitadelResourceOption{resource.WithProofs(a.checker(t, proof.WithAllowBearer()))}
	const url = api + "/orders"
	t.Run("checks a proof once when All uses the guard twice", func(t *testing.T) {
		protected, err := resource.NewProtectedResource(a.parts, api, strict...)
		if err != nil {
			t.Fatal(err)
		}
		all, err := guard.All(protected.Guard(), guard.NewActor(protected.Guard(), nil))
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		guard.Middleware(all)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).
			ServeHTTP(w, request(t, client.sender, "DPoP", client.token, url))
		if w.Code != http.StatusOK {
			t.Fatal(w.Code, w.Header())
		}
	})
	for name, c := range map[string]struct {
		scheme, token, proof string
		opts                 []resource.ZitadelResourceOption
		status               int
		says                 []string
	}{
		"a proven token":                   {"DPoP", client.token, url, strict, 200, nil},
		"the htu of another host":          {"DPoP", client.token, "https://evil.example.com/orders", strict, 401, []string{`DPoP error="invalid_dpop_proof"`}},
		"no proof":                         {"DPoP", client.token, "", strict, 401, []string{`DPoP error="invalid_dpop_proof"`}},
		"no token":                         {"", "", "", strict, 401, []string{`DPoP resource_metadata=`, `algs="RS256 PS256 ES256 ES384 EdDSA"`}},
		"a stolen token as bearer":         {"Bearer", client.token, "", strict, 401, []string{`DPoP error="invalid_token"`}},
		"a stolen token, bearer allowed":   {"Bearer", client.token, "", mixed, 401, []string{`Bearer error="invalid_token"`}},
		"a bound bearer token with proof":  {"Bearer", client.token, url, mixed, 401, []string{`Bearer error="invalid_token"`}},
		"an unbound token":                 {"Bearer", unbound, "", strict, 401, []string{`DPoP error="invalid_token"`}},
		"an unbound token, bearer allowed": {"Bearer", unbound, "", mixed, 200, nil},
		"an unbound token as DPoP":         {"DPoP", unbound, url, mixed, 401, []string{`DPoP error="invalid_token"`, "Bearer resource_metadata"}},
		"no token, bearer allowed":         {"", "", "", mixed, 401, []string{"Bearer resource_metadata", "DPoP resource_metadata"}},
	} {
		protected, err := resource.NewProtectedResource(a.parts, api, c.opts...)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		guard.Middleware(protected.Guard())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).
			ServeHTTP(w, request(t, client.sender, c.scheme, c.token, c.proof))
		got := strings.Join(w.Header().Values("WWW-Authenticate"), "\n")
		if w.Code != c.status {
			t.Error(name, w.Code, got)
		}
		for _, says := range c.says {
			if !strings.Contains(got, says) {
				t.Error(name, got)
			}
		}
	}
}

func TestAnswers429ToAUserWithTooManyUnexpiredProofs(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	client := a.dpopClient(t)
	protected, err := resource.NewProtectedResource(a.parts, api,
		resource.WithProofs(a.checker(t, proof.WithMaxProofsPerUser(1))))
	if err != nil {
		t.Fatal(err)
	}
	handler := guard.Middleware(protected.Guard())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	send := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, request(t, client.sender, "DPoP", client.token, api+"/orders"))
		return w
	}
	send()
	w := send()
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "5" || w.Header().Get("WWW-Authenticate") != "" {
		t.Error(w.Code, w.Header())
	}
}

func TestAsksForANonceTakesItAndSendsTheNextOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	client := a.dpopClient(t)
	secret, err := credential.NewSecret("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	protected, err := resource.NewProtectedResource(a.parts, api, resource.WithProofs(a.checker(t, proof.WithNonce(sealer))))
	if err != nil {
		t.Fatal(err)
	}
	handler := guard.Middleware(protected.Guard())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	send := func(nonce string) *httptest.ResponseRecorder {
		access, _ := credential.NewAccessToken(client.token)
		r, err := client.sender.Prove(httptest.NewRequest(http.MethodGet, api+"/orders", nil), &access, nonce)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	first := send("")
	nonce := first.Header().Get("DPoP-Nonce")
	if first.Code != 401 || nonce == "" || !strings.Contains(first.Header().Get("WWW-Authenticate"), `error="use_dpop_nonce"`) {
		t.Fatal(first.Code, first.Header())
	}
	if w := send(nonce); w.Code != 200 {
		t.Fatal(w.Code, w.Header())
	}
	// An old nonce passes, and the answer carries the next one.
	a.clock.Advance(3 * time.Minute)
	if w := send(nonce); w.Code != 200 || w.Header().Get("DPoP-Nonce") == "" {
		t.Error("no new nonce", w.Code, w.Header())
	}
}

func TestDescribesTheDocumentOfADPoPAPI(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for name, c := range map[string]struct {
		opts []resource.ZitadelResourceOption
		want []string
		not  string
	}{
		"bearer": {nil, nil, "dpop"},
		"DPoP": {[]resource.ZitadelResourceOption{resource.WithProofs(a.checker(t))},
			[]string{`"dpop_signing_alg_values_supported":["RS256",`, `"dpop_bound_access_tokens_required":true`}, "nothing"},
		"both": {[]resource.ZitadelResourceOption{resource.WithProofs(a.checker(t, proof.WithAllowBearer()))},
			[]string{`"dpop_signing_alg_values_supported"`}, "dpop_bound_access_tokens_required"},
	} {
		protected, err := resource.NewProtectedResource(a.parts, api, c.opts...)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		protected.Document().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		for _, want := range c.want {
			if !strings.Contains(w.Body.String(), want) {
				t.Error(name, w.Body.String())
			}
		}
		if strings.Contains(w.Body.String(), c.not) {
			t.Error(name, w.Body.String())
		}
	}
}

func TestLeavesTheSignedBodyToTheHandlerBehindAPublicAddress(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(private, jose.ES256, "agent")
	if err != nil {
		t.Fatal(err)
	}
	sender, err := proof.NewHTTPSignatureSender(signer, proof.WithSenderClock(a.clock.Now))
	if err != nil {
		t.Fatal(err)
	}
	signature, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{signer.PublicKey()}, a.clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	protected, err := resource.NewProtectedResource(a.parts, api, resource.WithProofs(signature))
	if err != nil {
		t.Fatal(err)
	}
	access, _ := credential.NewAccessToken(a.issuer.Token(testkit.NewFakeUser("ada"), api))
	out, err := sender.Prove(httptest.NewRequest(http.MethodPost, api+"/orders", strings.NewReader("order")), &access, "")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, api+"/orders", strings.NewReader("order"))
	r.Header = out.Header
	w := httptest.NewRecorder()
	guard.Middleware(protected.Guard())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(w, r.Body)
	})).ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "order" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRolesInAnotherTeamDoNotCount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	now := float64(a.clock.Now().Unix())
	token := a.issuer.Sign("at+jwt", jose.ZitadelClaims{"iss": a.issuer.URL, "aud": api, "sub": "ada", "auth_time": now,
		"jti": "1", "exp": now + 60, "urn:zitadel:iam:user:resourceowner:id": "acme",
		"urn:zitadel:iam:org:project:roles": map[string]any{"admin": map[string]any{"acme": "acme"}, "editor": map[string]any{"other": "other"}}})
	if w := a.call(t, "/", []string{"Bearer " + token}, resource.WithRoles("admin", "editor")); w.Code != 403 {
		t.Error(w.Code)
	}
}

func TestRefusesTheTokenWithInvalidToken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	now := float64(a.clock.Now().Unix())
	claims := func(change func(jose.ZitadelClaims)) jose.ZitadelClaims {
		c := jose.ZitadelClaims{"iss": a.issuer.URL, "aud": api, "sub": "ada", "auth_time": now, "jti": "1", "exp": now + 60}
		change(c)
		return c
	}
	for _, c := range []struct {
		name  string
		token string
	}{
		{"another audience", a.issuer.Sign("at+jwt", claims(func(c jose.ZitadelClaims) { c["aud"] = "x" }))},
		{"an expired token", a.issuer.Sign("at+jwt", claims(func(c jose.ZitadelClaims) { c["exp"] = now - 120 }))},
		{"an ID token", a.issuer.Sign("JWT", claims(func(c jose.ZitadelClaims) { c["nonce"] = "n" }))},
		{"a bound token without a checker", a.issuer.Sign("at+jwt", claims(func(c jose.ZitadelClaims) { c["cnf"] = map[string]any{"jkt": "x"} }))},
	} {
		w := a.call(t, "/", []string{"Bearer " + c.token})
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), `error="invalid_token"`) {
			t.Error(c.name, w.Code, w.Header().Get("WWW-Authenticate"))
		}
	}
}

func TestAcceptsTheJWTAccessTokenOfZITADELV4ByItsClaims(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	now := float64(a.clock.Now().Unix())
	token := a.issuer.Sign("at+jwt", jose.ZitadelClaims{"iss": a.issuer.URL, "aud": api, "sub": "ada", "jti": "1", "exp": now + 60})
	if w := a.call(t, "/", []string{"Bearer " + token}, resource.WithCallers(dialect.UserKind(), dialect.ServiceKind())); w.Code != 200 {
		t.Error(w.Code)
	}
}

func TestDoesNotTakeAV4JWTWithoutALoginTraceForAUser(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	now := float64(a.clock.Now().Unix())
	token := a.issuer.Sign("at+jwt", jose.ZitadelClaims{"iss": a.issuer.URL, "aud": api, "sub": "ada", "jti": "1", "exp": now + 60})
	if w := a.call(t, "/", []string{"Bearer " + token}); w.Code != http.StatusForbidden {
		t.Error(w.Code)
	}
}

func TestAnswersAMalformedAuthorizationWith400(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, header := range []string{"Bearer a, Bearer b", "Bearer a b", "DPoP"} {
		if w := a.call(t, "/", []string{header}); w.Code != http.StatusBadRequest {
			t.Error(header, w.Code)
		}
	}
}

func TestTakesAnotherSchemeForNoToken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	w := a.call(t, "/", []string{"Basic abc"})
	if w.Code != http.StatusUnauthorized || strings.Contains(w.Header().Get("WWW-Authenticate"), "error") {
		t.Fatal(w.Code, w.Header().Get("WWW-Authenticate"))
	}
}

func TestAsksForAMissingScope(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	scoped := []resource.ZitadelResourceOption{resource.WithScopes("orders:read")}
	w := a.call(t, "/", []string{"Bearer " + a.issuer.Token(testkit.NewFakeUser("ada"), api)}, scoped...)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Header().Get("WWW-Authenticate"), `error="insufficient_scope", scope="orders:read"`) {
		t.Fatal(w.Code, w.Header().Get("WWW-Authenticate"))
	}
	w = a.call(t, "/", []string{"Bearer " + a.issuer.Token(testkit.NewFakeUser("ada", testkit.WithScope("orders:read")), api)}, scoped...)
	if w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
}

func TestAResourceURLKeepsItsText(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, value := range []string{"https://acme.zitadel.cloud", "https://acme.zitadel.cloud/", "http://localhost:8080", "http://127.0.0.1", "http://[::1]:1"} {
		protected, err := resource.NewProtectedResource(a.parts, identifier.ZitadelResourceURL(value))
		if err != nil {
			t.Fatal(value, err)
		}
		w := httptest.NewRecorder()
		protected.Document().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		var doc map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil || doc["resource"] != value {
			t.Error(value, err, doc["resource"])
		}
	}
}

func TestRefusesAnAddressThatIsNoResource(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, bad := range []string{"", "acme.zitadel.cloud", "http://example.com", " https://a.example", "https://a.example#f", "https://@a.example"} {
		if _, err := resource.NewProtectedResource(a.parts, identifier.ZitadelResourceURL(bad)); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(bad, err)
		}
	}
}

func TestAcceptsASignedToken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	w := a.call(t, "/", []string{"Bearer " + a.issuer.Token(testkit.NewFakeUser("ada"), api)})
	if w.Code != http.StatusOK || w.Body.String() != "ada" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestChallengesARequestWithoutAToken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	w := a.call(t, "/", nil)
	if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != `Bearer resource_metadata="`+api+`/.well-known/oauth-protected-resource"` {
		t.Fatal(w.Code, w.Header().Get("WWW-Authenticate"))
	}
}

func TestRefusesATokenInTheQuery(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	if w := a.call(t, "/?access_token=x", []string{"Bearer " + a.issuer.Token(testkit.NewFakeUser("ada"), api)}); w.Code != http.StatusBadRequest || !strings.Contains(w.Header().Get("WWW-Authenticate"), "invalid_request") {
		t.Error(w.Code, w.Header().Get("WWW-Authenticate"))
	}
}

func TestAnswersTheAudienceList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, c := range []struct {
		name   string
		aud    identifier.ZitadelResourceURL
		opts   []resource.ZitadelResourceOption
		status int
		says   string
	}{
		{"the address when a list is set", api, []resource.ZitadelResourceOption{resource.WithAudiences("client")}, http.StatusUnauthorized, "invalid_token"},
		{"a listed audience", "client", []resource.ZitadelResourceOption{resource.WithAudiences("client")}, http.StatusOK, ""},
		{"the address when no list is set", api, nil, http.StatusOK, ""},
		{"the address when the list is empty", api, []resource.ZitadelResourceOption{resource.WithAudiences()}, http.StatusOK, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := a.call(t, "/", []string{"Bearer " + a.issuer.Token(testkit.NewFakeUser("ada"), c.aud)}, c.opts...)
			if w.Code != c.status || !strings.Contains(w.Header().Get("WWW-Authenticate"), c.says) {
				t.Error(c.name, w.Code, w.Header().Get("WWW-Authenticate"))
			}
		})
	}
}

func TestDoesNotTakeAServiceTokenWithItsOwnUserIDForAUser(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	now := float64(a.clock.Now().Unix())
	token := a.issuer.Sign("at+jwt", jose.ZitadelClaims{"iss": a.issuer.URL, "aud": api, "sub": "123", "client_id": "robot", "jti": "1", "exp": now + 60})
	if w := a.call(t, "/", []string{"Bearer " + token}); w.Code != http.StatusForbidden {
		t.Error(w.Code)
	}
}

func TestNeedsARoleInTheOwnTeamAndAUser(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	roles := []resource.ZitadelResourceOption{resource.WithRoles("r")}
	if w := a.call(t, "/", []string{"Bearer " + a.issuer.Token(testkit.NewFakeUser("ada"), api)}, roles...); w.Code != http.StatusForbidden {
		t.Error(w.Code)
	}
	if w := a.call(t, "/", []string{"Bearer " + a.issuer.ServiceToken("job", api)}, roles...); w.Code != http.StatusForbidden {
		t.Error(w.Code)
	}
}

func TestRefusesTheDPoPSchemeWithTheTokenOnAnAPIWithoutAChecker(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	client := a.dpopClient(t)
	unbound := a.issuer.Token(testkit.NewFakeUser("ada"), api)
	for name, token := range map[string]string{"token": client.token, "unbound": unbound} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			protected, err := resource.NewProtectedResource(a.parts, api)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			guard.Middleware(protected.Guard())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).
				ServeHTTP(w, request(t, client.sender, "DPoP", token, api+"/orders"))
			if w.Code != http.StatusUnauthorized || !strings.Contains(strings.Join(w.Header().Values("WWW-Authenticate"), "\n"), `Bearer error="invalid_token"`) {
				t.Error(name, w.Code, w.Header())
			}
		})
	}
}

func TestNamesAMissingScope(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	client := a.dpopClient(t)
	protected, err := resource.NewProtectedResource(a.parts, api, resource.WithProofs(a.checker(t)), resource.WithScopes("x"))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	guard.Middleware(protected.Guard())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).
		ServeHTTP(w, request(t, client.sender, "DPoP", client.token, api+"/orders"))
	if w.Code != http.StatusForbidden || !strings.Contains(strings.Join(w.Header().Values("WWW-Authenticate"), "\n"), `DPoP error="insufficient_scope", scope="x"`) {
		t.Error(w.Code, w.Header())
	}
}

type kindDecider struct {
	allowed bool
	err     error
}

func (kindDecider) Answers() []string { return []string{"role", "scope"} }

func (d kindDecider) Decide(_ context.Context, questions []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	if d.err != nil {
		return nil, d.err
	}
	answers := make([]permission.ZitadelAnswer, len(questions))
	for i := range answers {
		answers[i].Allowed = d.allowed
	}
	return answers, nil
}

func TestTheDeciderOfTheApplicationAnswersTheRolesAndScopesOfTheAPI(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	withTeam := "Bearer " + issuer.Token(testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("reader"), testkit.WithScope("orders:read")), api)
	noTeam := "Bearer " + issuer.Token(testkit.NewFakeUser("bob", testkit.WithRole("reader"), testkit.WithScope("orders:read")), api)
	roles := []resource.ZitadelResourceOption{resource.WithRoles("reader")}
	scopes := []resource.ZitadelResourceOption{resource.WithScopes("orders:read")}
	for name, c := range map[string]struct {
		decider kindDecider
		header  string
		opts    []resource.ZitadelResourceOption
		status  int
	}{
		"role refused":         {kindDecider{}, withTeam, roles, http.StatusForbidden},
		"scope refused":        {kindDecider{}, withTeam, scopes, http.StatusForbidden},
		"role allowed no team": {kindDecider{allowed: true}, noTeam, roles, http.StatusForbidden},
		"role allowed":         {kindDecider{allowed: true}, withTeam, roles, http.StatusOK},
		"role failing":         {kindDecider{err: errors.New("broken")}, withTeam, roles, http.StatusForbidden},
		"scope unavailable":    {kindDecider{err: failure.New(failure.CodeServerUnavailable)}, withTeam, scopes, http.StatusServiceUnavailable},
	} {
		a, err := auth.New(issuer.Config(), auth.WithDecider(c.decider))
		if err != nil {
			t.Fatal(name, err)
		}
		protected, err := a.Resource(api, c.opts...)
		if err != nil {
			t.Fatal(name, err)
		}
		r := httptest.NewRequest(http.MethodGet, api+"/orders", nil)
		r.Header.Set("Authorization", c.header)
		w := httptest.NewRecorder()
		guard.Middleware(protected.Guard())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(w, r)
		if w.Code != c.status {
			t.Error(name, w.Code, w.Header())
		}
	}
}
