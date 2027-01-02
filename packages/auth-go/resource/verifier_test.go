package resource_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"encoding/json"
	"go.zitadel.com/auth"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/testkit"
	"maps"
	"net/url"
	"strings"
)

func TestRemoteRefusesAnExpectationWithoutAudience(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	token, _ := credential.NewAccessToken("unknown")
	_, err := a.parts.Remote(0).Verify(t.Context(), token, dialect.ZitadelExpectation{Issuer: "i", Audiences: nil})
	if !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestRefusesAnInactiveToken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	token, _ := credential.NewAccessToken("unknown")
	protected, _ := resource.NewProtectedResource(a.parts, api)
	if _, err := protected.Verify(t.Context(), token); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

type vectorKeys struct {
	rsa, pss, other *rsa.PrivateKey
	ec, strict      *ecdsa.PrivateKey
}

func newVectorKeys(t *testing.T) vectorKeys {
	t.Helper()
	var k vectorKeys
	var err error
	if k.rsa, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	if k.pss, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	if k.other, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	if k.ec, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		t.Fatal(err)
	}
	if k.strict, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		t.Fatal(err)
	}
	return k
}

func (k vectorKeys) jwks(t *testing.T) json.RawMessage {
	t.Helper()
	encode := base64.RawURLEncoding.EncodeToString
	rsaKey := func(kid, alg string, key *rsa.PrivateKey) map[string]any {
		return map[string]any{
			"use": "sig", "kty": "RSA", "kid": kid, "alg": alg,
			"n": encode(key.N.Bytes()), "e": encode(big.NewInt(int64(key.E)).Bytes()),
		}
	}
	ecKey := func(kid string, key *ecdsa.PrivateKey) map[string]any {
		point, err := key.PublicKey.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		return map[string]any{
			"use": "sig", "kty": "EC", "kid": kid, "crv": "P-256", "alg": "ES256",
			"x": encode(point[1:33]), "y": encode(point[33:]),
		}
	}
	raw, err := json.Marshal(map[string]any{"keys": []any{
		rsaKey("rsa-1", "RS256", k.rsa),
		ecKey("ec-1", k.ec),
		ecKey("ec-strict", k.strict),
		rsaKey("rsa-pss", "PS256", k.pss),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func unsigned(header, claims string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(header)) + "." + base64.RawURLEncoding.EncodeToString([]byte(claims))
}

func (k vectorKeys) sign(t *testing.T, header, claims string) string {
	t.Helper()
	var members struct{ Kid string }
	if err := json.Unmarshal([]byte(header), &members); err != nil {
		t.Fatal(err)
	}
	signers := map[string]crypto.Signer{"rsa-1": k.rsa, "ec-1": k.ec, "ec-strict": k.strict, "rsa-pss": k.pss}
	return signedWith(t, signers[members.Kid], header, claims)
}

func signedWith(t *testing.T, key crypto.Signer, header, claims string) string {
	t.Helper()
	input := unsigned(header, claims)
	sum := sha256.Sum256([]byte(input))
	var signature []byte
	var err error
	switch private := key.(type) {
	case *ecdsa.PrivateKey:
		r, s, failed := ecdsa.Sign(rand.Reader, private, sum[:])
		if failed != nil {
			t.Fatal(failed)
		}
		signature = append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	case *rsa.PrivateKey:
		if strings.Contains(header, "PS256") {
			signature, err = rsa.SignPSS(rand.Reader, private, crypto.SHA256, sum[:], &rsa.PSSOptions{SaltLength: 32})
		} else {
			signature, err = rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, sum[:])
		}
	}
	if err != nil || signature == nil {
		t.Fatal("not signed", err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func withClaims(token, claims string) string {
	parts := strings.Split(token, ".")
	parts[1] = base64.RawURLEncoding.EncodeToString([]byte(claims))
	return strings.Join(parts, ".")
}

func unusedBitsSet(token string) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	next := strings.IndexByte(alphabet, token[len(token)-1]) + 1
	return token[:len(token)-1] + alphabet[next:next+1]
}

func (k vectorKeys) hmacWithPublicKey(t *testing.T, header, claims string) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&k.rsa.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	input := unsigned(header, claims)
	mac.Write([]byte(input))
	return input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func brokenLine(token string) string {
	return token[:len(token)-4] + "\n" + token[len(token)-4:]
}

func TestJWTVectors(t *testing.T) {
	t.Parallel()
	keys := newVectorKeys(t)
	v := struct {
		Now      int64
		Issuer   identifier.ZitadelIssuer
		Audience identifier.ZitadelAudience
		JWKS     json.RawMessage
	}{
		Audience: "https://api.example.com",
		Issuer:   "https://zitadel.example.com",
		Now:      1800000000,

		JWKS: keys.jwks(t)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(v.JWKS) }))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return time.Unix(v.Now, 0) }
	services := port.ZitadelServices{Clock: clock}.WithDefaults()
	verifier := resource.NewLocalVerifier(jose.NewKeySet(server.Client(), address, services.Cache, clock), dialect.NewV4(), clock)
	want := dialect.ZitadelExpectation{Issuer: v.Issuer, Audiences: []identifier.ZitadelAudience{v.Audience}}
	type jwtCase struct {
		Name, Token string
		Error       failure.ZitadelErrorCode
	}
	for _, c := range []jwtCase{
		{
			Name:  "RS256",
			Token: keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
		},
		{
			Name:  "ES256",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-1","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
		},
		{
			Name:  "v4 type JWT",
			Token: keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"JWT"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
		},
		{
			Name:  "expired",
			Token: keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1799996400,"iat":1799992800,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_expired",
		},
		{
			Name:  "not yet valid",
			Token: keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","nbf":1800003600,"sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "changed claims",
			Token: withClaims(keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`), `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"eve"}`),
			Error: "token_invalid",
		},
		{
			Name:  "wrong key",
			Token: signedWith(t, keys.other, `{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "wrong issuer",
			Token: keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://evil.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "wrong audience",
			Token: keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":"https://other.example.com","client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "ID token",
			Token: keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"JWT"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","nonce":"n","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "logout token",
			Token: keys.sign(t, `{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "no algorithm",
			Token: unsigned(`{"alg":"none","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`) + ".",
			Error: "token_invalid",
		},
		{
			Name:  "public key as HMAC secret",
			Token: keys.hmacWithPublicKey(t, `{"alg":"HS256","kid":"rsa-1","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "not a token",
			Token: "abc",
			Error: "token_invalid",
		},
		{
			Name:  "strict baseline",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
		},
		{
			Name:  "crit that is null",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt","crit":null}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "alg in upper case",
			Token: keys.sign(t, `{"kid":"ec-strict","typ":"at+jwt","ALG":"ES256"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "padded signature",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`) + "==",
			Error: "token_invalid",
		},
		{
			Name:  "line break in the signature",
			Token: brokenLine(keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`)),
			Error: "token_invalid",
		},
		{
			Name:  "unused bits set in the signature",
			Token: unusedBitsSet(keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`)),
			Error: "token_invalid",
		},
		{
			Name:  "nbf that is a string",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":"1"}`),
			Error: "token_invalid",
		},
		{
			Name:  "iat that is a string",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":"1","iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "four parts",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`) + ".AAAA",
			Error: "token_invalid",
		},
		{
			Name:  "nbf that is null",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":null}`),
			Error: "token_invalid",
		},
		{
			Name:  "PS256",
			Token: keys.sign(t, `{"alg":"PS256","kid":"rsa-pss","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
		},
		{
			Name:  "exp that is too large",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1e+300,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "nbf that is too large",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":10000000000000000000}`),
			Error: "token_invalid",
		},
		{
			Name:  "byte order mark before the claims",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, "\ufeff{\"aud\":[\"https://api.example.com\"],\"client_id\":\"app\",\"exp\":1800003600,\"iat\":1800000000,\"iss\":\"https://zitadel.example.com\",\"jti\":\"j1\",\"sub\":\"ada\"}"),
			Error: "token_invalid",
		},
		{
			Name:  "claims that are not UTF-8",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, "{\"aud\":[\"https://api.example.com\"],\"client_id\":\"app\",\"exp\":1800003600,\"iat\":1800000000,\"iss\":\"https://zitadel.example.com\",\"jti\":\"j1\",\"sub\":\"ada\",\"x\":\"\xff\"}"),
			Error: "token_invalid",
		},
		{
			Name:  "expired and wrong audience",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}`, `{"aud":["https://other.example.com"],"client_id":"app","exp":1799996400,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_expired",
		},
		{
			Name:  "typ that is a number",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":5}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "typ that is a list",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":["at+jwt"]}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "empty kid",
			Token: signedWith(t, keys.strict, `{"alg":"ES256","kid":"","typ":"at+jwt"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}`),
			Error: "token_invalid",
		},
		{
			Name:  "empty token ID",
			Token: keys.sign(t, `{"alg":"ES256","kid":"ec-strict","typ":"JWT"}`, `{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"","sub":"ada"}`),
			Error: "token_invalid",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			token, err := credential.NewAccessToken(c.Token)
			if err != nil {
				t.Fatal(err)
			}
			_, err = verifier.Verify(t.Context(), token, want)
			if c.Error == "" && err != nil || c.Error != "" && !errors.Is(err, c.Error) {
				t.Error(c.Name, err)
			}
		})
	}
}

// introspectionVerify starts a server that answers introspection with a good answer,
// changed by each call. It returns the verify of the protected resource for that answer.
func introspectionVerify(t *testing.T) func(change func(map[string]any)) error {
	t.Helper()
	var mu sync.Mutex
	var answer map[string]any
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.Contains(r.URL.Path, ".well-known") {
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": server.URL, "introspection_endpoint": server.URL + "/i",
				"token_endpoint": server.URL + "/t", "authorization_endpoint": server.URL + "/a", "jwks_uri": server.URL + "/k"})
			return
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(server.Close)
	cfg := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config()
	cfg.Issuer = identifier.ZitadelIssuer(server.URL)
	a, err := auth.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	protected, err := a.Resource(api)
	if err != nil {
		t.Fatal(err)
	}
	now := float64(time.Now().Unix())
	good := map[string]any{"active": true, "iss": server.URL, "aud": api, "sub": "u", "auth_time": now, "exp": now + 3600}
	return func(change func(map[string]any)) error {
		mu.Lock()
		answer = maps.Clone(good)
		change(answer)
		mu.Unlock()
		token, _ := credential.NewAccessToken("opaque")
		_, err := protected.Verify(t.Context(), token)
		return err
	}
}

func TestRefusesAToken(t *testing.T) {
	t.Parallel()
	verify := introspectionVerify(t)
	for name, change := range map[string]func(map[string]any){
		"without exp":           func(c map[string]any) { delete(c, "exp") },
		"that is not valid yet": func(c map[string]any) { c["nbf"] = float64(time.Now().Unix()) + 3600 },
	} {
		if err := verify(change); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Error(name, err)
		}
	}
}

func TestRefusesARefreshTokenThatIntrospectionCallsActive(t *testing.T) {
	t.Parallel()
	verify := introspectionVerify(t)
	if err := verify(func(c map[string]any) { c["token_type"] = "refresh_token" }); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

func TestRefusesATokenWithoutAnIssuer(t *testing.T) {
	t.Parallel()
	verify := introspectionVerify(t)
	if err := verify(func(c map[string]any) { delete(c, "iss") }); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

func TestIntrospectionNeedsExpiryIssuerAndStart(t *testing.T) {
	t.Parallel()
	verify := introspectionVerify(t)
	now := float64(time.Now().Unix())
	for name, change := range map[string]func(map[string]any){
		"":             func(map[string]any) {},
		"later issued": func(c map[string]any) { c["iat"] = now + 3600 },
		"text start":   func(c map[string]any) { c["nbf"] = "never" },
	} {
		if err := verify(change); err != nil {
			t.Error(name, err)
		}
	}
	if err := verify(func(c map[string]any) { c["exp"] = "never" }); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Error("a text expiry", err)
	}
	if err := verify(func(c map[string]any) { c["exp"] = now - 30 }); !errors.Is(err, failure.CodeTokenExpired) {
		t.Error("an expired answer", err)
	}
}

func TestKeepsAPositiveAnswerForTheGivenTime(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var hits int
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, ".well-known") {
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": server.URL, "introspection_endpoint": server.URL + "/i",
				"token_endpoint": server.URL + "/t", "authorization_endpoint": server.URL + "/a", "jwks_uri": server.URL + "/k"})
			return
		}
		mu.Lock()
		hits++
		mu.Unlock()
		now := float64(time.Now().Unix())
		_ = json.NewEncoder(w).Encode(map[string]any{"active": true, "iss": server.URL, "aud": api, "sub": "u", "auth_time": now, "exp": now + 3600})
	}))
	t.Cleanup(server.Close)
	cfg := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config()
	cfg.Issuer = identifier.ZitadelIssuer(server.URL)
	a, err := auth.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	protected, err := a.Resource(api, resource.WithIntrospection(resource.CacheFor(30*time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	token, _ := credential.NewAccessToken("opaque")
	for i := range 2 {
		if _, err := protected.Verify(t.Context(), token); err != nil {
			t.Fatal(i, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if hits != 1 {
		t.Fatal(hits)
	}
}
