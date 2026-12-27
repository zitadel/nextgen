package resource_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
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
			return resource.NewRemoteVerifier(tokens, dialect.NewV4(), services, d, time.Minute)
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
		"valid":          {"/", []string{good}, nil, 200, ""},
		"role and scope": {"/", []string{good}, []resource.ZitadelResourceOption{resource.WithRoles("reader"), resource.WithScopes("orders:read")}, 200, ""},
		"introspection":  {"/", []string{good}, []resource.ZitadelResourceOption{resource.WithIntrospection(resource.CacheFor(time.Minute))}, 200, ""},
		"none":           {"/", nil, nil, 401, "Bearer resource_metadata"},
		"two headers":    {"/", []string{good, good}, nil, 400, "invalid_request"},
		"query":          {"/?access_token=x", []string{good}, nil, 400, "invalid_request"},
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

func TestDocumentAndConfiguration(t *testing.T) {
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
	for _, bad := range []string{"http://orders.example.com", "nonsense", api + "?a=1"} {
		if _, err := resource.NewProtectedResource(a.parts, identifier.ZitadelResourceURL(bad)); !errors.Is(err, failure.CodeConfigInvalid) {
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

func TestARoleNeedsAnActiveTeam(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	token := a.issuer.Token(testkit.NewFakeUser("ada", testkit.WithRole("admin")), api)
	if w := a.call(t, "/", []string{"Bearer " + token}, resource.WithRoles("admin")); w.Code != 403 {
		t.Error(w.Code)
	}
}

func TestEveryChallengeNamesTheScopes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for name, header := range map[string][]string{"none": nil, "bad": {"Bearer x.y.z"}} {
		w := a.call(t, "/", header, resource.WithScopes("orders:read"))
		if got := w.Header().Get("WWW-Authenticate"); w.Code != 401 || !strings.Contains(got, `scope="orders:read"`) {
			t.Error(name, w.Code, got)
		}
	}
}
