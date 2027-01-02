package proof_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/testkit"
)

type dpopCase struct {
	Name, Method, URL, Token, JKT, Proof, Result string
	Now                                          int64
}

var (
	_, vectorKey, _ = ed25519.GenerateKey(nil)
	_, otherKey, _  = ed25519.GenerateKey(nil)
	esKey, _        = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	vectorJKT       = thumbprintOf(`{"crv":"Ed25519","kty":"OKP","x":"` + encode(vectorKey.Public().(ed25519.PublicKey)) + `"}`)
	esPoint, _      = esKey.PublicKey.Bytes()
	esJKT           = thumbprintOf(`{"crv":"P-256","kty":"EC","x":"` + encode(esPoint[1:33]) + `","y":"` + encode(esPoint[33:]) + `"}`)
)

func encode(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func thumbprintOf(members string) string {
	sum := sha256.Sum256([]byte(members))
	return encode(sum[:])
}

func edMembers(key ed25519.PrivateKey) map[string]any {
	return map[string]any{"kty": "OKP", "crv": "Ed25519", "x": encode(key.Public().(ed25519.PublicKey))}
}

func privateMembers(key ed25519.PrivateKey) map[string]any {
	members := edMembers(key)
	members["d"] = encode(key.Seed())
	return members
}

func ecMembers(t *testing.T, key *ecdsa.PublicKey) map[string]any {
	t.Helper()
	point, err := key.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"kty": "EC", "crv": "P-256", "x": encode(point[1:33]), "y": encode(point[33:])}
}

type dpopOf struct {
	Claims, Header map[string]any
	Without        []string
	Key            crypto.Signer
	Signature      *string
}

func dpopProof(t *testing.T, how dpopOf) string {
	t.Helper()
	header := map[string]any{"alg": "EdDSA", "jwk": edMembers(vectorKey), "typ": "dpop+jwt"}
	claims := map[string]any{
		"ath": "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0", "htm": "GET", "htu": "https://api.example.com/orders", "iat": 1700000000, "jti": "id-1",
	}
	maps.Copy(header, how.Header)
	maps.Copy(claims, how.Claims)
	for _, name := range how.Without {
		delete(header, name)
		delete(claims, name)
	}
	parts := make([]string, 2)
	for i, part := range []map[string]any{header, claims} {
		raw, err := json.Marshal(part)
		if err != nil {
			t.Fatal(err)
		}
		parts[i] = encode(raw)
	}
	input := strings.Join(parts, ".")
	if how.Signature != nil {
		return input + "." + *how.Signature
	}
	key := how.Key
	if key == nil {
		key = vectorKey
	}
	if ec, ok := key.(*ecdsa.PrivateKey); ok {
		return input + "." + encode(p1363(t, ec, input))
	}
	signature, err := key.Sign(rand.Reader, []byte(input), crypto.Hash(0))
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + encode(signature)
}

func p1363(t *testing.T, key *ecdsa.PrivateKey, input string) []byte {
	t.Helper()
	sum := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
}

type dpopVectors struct {
	Thumbprint, Token string
	Ath               string
}

func loadDPoP(t *testing.T) dpopVectors {
	t.Helper()
	v := dpopVectors{
		Ath:        "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0",
		Thumbprint: vectorJKT,
		Token:      "at-1.example.token",
	}
	return v
}

// dpopRequest is a request as a guard gives it to a checker.
func dpopRequest(method, address, token, signed string) *http.Request {
	r := httptest.NewRequest(method, address, nil)
	if token != "" {
		r.Header.Set("Authorization", "DPoP "+token)
	}
	if signed != "" {
		r.Header.Set("DPoP", signed)
	}
	return r
}

func boundTo(jkt string) jose.ZitadelClaims {
	if jkt == "" {
		return jose.ZitadelClaims{}
	}
	return jose.ZitadelClaims{"cnf": map[string]any{"jkt": jkt}}
}

func checker(t *testing.T, clock func() time.Time, opts ...proof.ZitadelDPoPOption) *proof.ZitadelDPoPChecker {
	t.Helper()
	c, err := proof.NewDPoPChecker(proof.NewReplayGuard(port.NewMemoryCache(clock, 100)), clock, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func challengeName(err error) string {
	e, ok := errors.AsType[*failure.ZitadelAuthError](err)
	if !ok {
		return "ok"
	}
	return e.ServerError
}

func TestDPoPVectors(t *testing.T) {
	t.Parallel()
	for _, c := range []dpopCase{
		{
			Name:   "a valid proof",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{}),
			Result: "ok",
		},
		{
			Name:   "an ES256 proof",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    esJKT,
			Proof:  dpopProof(t, dpopOf{Header: map[string]any{"alg": "ES256", "jwk": ecMembers(t, &esKey.PublicKey)}, Key: esKey}),
			Result: "ok",
		},
		{
			Name:   "iat at the start of the window",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"iat": 1699999700}}),
			Result: "ok",
		},
		{
			Name:   "iat at the end of the window",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"iat": 1700000300}}),
			Result: "ok",
		},
		{
			Name:   "iat too old",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"iat": 1699999699}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "iat too far ahead",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"iat": 1700000301}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "no iat",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Without: []string{"iat"}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "iat is text",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"iat": `1700000000`}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "no jti",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Without: []string{"jti"}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another method",
			Now:    1700000000,
			Method: "DELETE",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "htm in lower case",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"htm": `get`}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another path",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/other",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another host",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"htu": `https://evil.example.com/orders`}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another scheme",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"htu": `http://api.example.com/orders`}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "htu with user info",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"htu": `https://a@api.example.com/orders`}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "htu with query, fragment, default port and capitals",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"htu": `HTTPS://API.example.com:443/orders?x=1#y`}}),
			Result: "ok",
		},
		{
			Name:   "the query of the request is ignored",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders?page=2",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{}),
			Result: "ok",
		},
		{
			Name:   "an escaped slash is not a slash",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/a/b",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"htu": `https://api.example.com/a%2Fb`}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "an unreserved character can be escaped",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"htu": `https://api.example.com/%6Frders`}}),
			Result: "ok",
		},
		{
			Name:   "no ath",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Without: []string{"ath"}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "the ath of another token",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"ath": `2SmKENGwc1g33EvYXaxkGw887yekfl1TpU8vP1svz_o`}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another token with this proof",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "stolen",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "a key that the token is not bound to",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Header: map[string]any{"jwk": edMembers(otherKey)}, Key: otherKey}),
			Result: "invalid_token",
		},
		{
			Name:   "a token that is bound to no key",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "",
			Proof:  dpopProof(t, dpopOf{}),
			Result: "invalid_token",
		},
		{
			Name:   "signed by another key than the jwk",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Key: otherKey}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "typ JWT",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Header: map[string]any{"typ": "JWT"}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "no typ",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Without: []string{"typ"}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "no jwk",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Without: []string{"jwk"}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "a jwk with the private key",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Header: map[string]any{"jwk": privateMembers(vectorKey)}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "a critical header",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Header: map[string]any{"crit": []string{"exp"}}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "alg none",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Header: map[string]any{"alg": "none"}, Signature: new("")}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "alg HS256",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Header: map[string]any{"alg": "HS256", "jwk": map[string]any{"kty": "oct", "k": encode([]byte(rand.Text()))}}, Signature: new(encode([]byte("sig")))}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "not a JWT",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  "abc",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "too long",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    vectorJKT,
			Proof:  dpopProof(t, dpopOf{Claims: map[string]any{"jti": strings.Repeat("a", 5000)}}),
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "RFC 9449 §7.1, call with a token",
			Now:    1562262618,
			Method: "GET",
			URL:    "https://resource.example.org/protectedresource",
			Token:  "Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU",
			JKT:    "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I",
			Proof:  "eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA",
			Result: "ok",
		},
		{
			Name:   "oauth4webapi 3.8.9 ES256",
			Now:    1797918984,
			Method: "POST",
			URL:    "https://api.example.com/mcp",
			Token:  "at-1.example.token",
			JKT:    "YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI",
			Proof:  "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A",
			Result: "ok",
		},
		{
			Name:   "@modelcontextprotocol/client 2.6.0 ES256",
			Now:    1797918984,
			Method: "POST",
			URL:    "https://api.example.com/mcp",
			Token:  "at-1.example.token",
			JKT:    "MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU",
			Proof:  "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q",
			Result: "ok",
		},
		{
			Name:   "@modelcontextprotocol/client 2.6.0 EdDSA",
			Now:    1797918984,
			Method: "POST",
			URL:    "https://api.example.com/mcp",
			Token:  "at-1.example.token",
			JKT:    "KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI",
			Proof:  "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ",
			Result: "ok",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			clock := func() time.Time { return time.Unix(c.Now, 0) }
			_, err := checker(t, clock).Check(dpopRequest(c.Method, c.URL, c.Token, c.Proof), boundTo(c.JKT))
			if got := challengeName(err); got != c.Result {
				t.Error(c.Name, got, err)
			}
		})
	}
}

func dpopSender(t *testing.T, clock func() time.Time) *proof.ZitadelDPoPSender {
	t.Helper()
	s, err := jose.FromCryptoSigner(vectorKey, jose.EdDSA, "")
	if err != nil {
		t.Fatal(err)
	}
	sender, err := proof.NewDPoPSender(s, clock)
	if err != nil {
		t.Fatal(err)
	}
	return sender
}

func TestDPoPSender(t *testing.T) {
	t.Parallel()
	v := loadDPoP(t)
	clock := func() time.Time { return time.Unix(1_700_000_000, 0) }
	sender := dpopSender(t, clock)
	if string(sender.Thumbprint()) != v.Thumbprint || sender.Algorithm() != jose.EdDSA {
		t.Fatal(sender.Thumbprint(), sender.Algorithm())
	}
	token, _ := credential.NewAccessToken(v.Token)
	in, _ := http.NewRequest(http.MethodPost, "https://API.example.com:443/orders?page=1#x", nil)
	out, err := sender.Prove(in, &token, "n-1")
	if err != nil {
		t.Fatal(err)
	}
	if in.Header.Get("DPoP") != "" || out.Header.Get("Authorization") != "DPoP "+v.Token {
		t.Fatal(in.Header, out.Header)
	}
	signed, err := jose.Parse(out.Header.Get("DPoP"))
	if err != nil {
		t.Fatal(err)
	}
	jwk, _ := signed.Header["jwk"].(map[string]any)
	if signed.Header.String("typ") != "dpop+jwt" || jwk["x"] == nil || jwk["d"] != nil {
		t.Error(signed.Header)
	}
	for name, want := range map[string]string{
		"htm": "POST", "htu": "https://api.example.com/orders", "ath": v.Ath, "nonce": "n-1",
	} {
		if signed.Claims.String(name) != want {
			t.Error(name, signed.Claims.String(name))
		}
	}
	// A token request has no token, and each proof has its own ID.
	again, err := sender.Prove(in, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	next, _ := jose.Parse(again.Header.Get("DPoP"))
	if again.Header.Get("Authorization") != "" || next.Claims["ath"] != nil || next.Claims["nonce"] != nil ||
		next.Claims.String("jti") == signed.Claims.String("jti") {
		t.Error(next.Claims)
	}
	testkit.TestProofSender(t, sender)
}

func TestDPoPTargets(t *testing.T) {
	t.Parallel()
	sender := dpopSender(t, time.Now)
	for i, target := range []struct{ Address, Htu string }{
		{
			Address: "https://api.example.com",
			Htu:     "https://api.example.com/",
		},
		{
			Address: "HTTPS://API.Example.com:443/a?b=1#c",
			Htu:     "https://api.example.com/a",
		},
		{
			Address: "http://localhost:80/a",
			Htu:     "http://localhost/a",
		},
		{
			Address: "http://localhost:8080/a/",
			Htu:     "http://localhost:8080/a/",
		},
		{
			Address: "https://api.example.com/a%2Fb/%7e%20x",
			Htu:     "https://api.example.com/a%2Fb/~%20x",
		},
		{
			Address: "https://a.example/%24%26%2B%3A%3D%40",
			Htu:     "https://a.example/$&+:=@",
		},
		{
			Address: "https://a.example/!*'();,",
			Htu:     "https://a.example/%21%2A%27%28%29%3B%2C",
		},
		{
			Address: "https://a.example/%ff%c3%A9",
			Htu:     "https://a.example/%FF%C3%A9",
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			r, err := http.NewRequest(http.MethodGet, target.Address, nil)
			if err != nil {
				t.Fatal(err)
			}
			out, err := sender.Prove(r, nil, "")
			if err != nil {
				t.Fatal(err)
			}
			signed, _ := jose.Parse(out.Header.Get("DPoP"))
			if got := signed.Claims.String("htu"); got != target.Htu {
				t.Error(target.Address, got)
			}
		})
	}
}

// bound is a fresh request with a valid proof of the key of the vectors.
func bound(t *testing.T, sender *proof.ZitadelDPoPSender, nonce string) *http.Request {
	t.Helper()
	token, _ := credential.NewAccessToken("at")
	r := httptest.NewRequest(http.MethodGet, "https://api.example.com/orders", nil)
	out, err := sender.Prove(r, &token, nonce)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDPoPCheckerContract(t *testing.T) {
	t.Parallel()
	sender := dpopSender(t, time.Now)
	testkit.TestProofChecker(t, checker(t, time.Now), boundTo(string(sender.Thumbprint())),
		func() *http.Request { return bound(t, sender, "") })
}

type brokenCache struct{ port.ZitadelCache }

func (brokenCache) AddIfAbsent(context.Context, string, time.Duration) (bool, error) {
	return false, errors.New("down")
}

func (brokenCache) AddWithinLimit(context.Context, string, time.Duration, port.ZitadelQuota) (port.ZitadelAddOutcome, error) {
	return "", errors.New("down")
}

// issued is a copy of the claims with that issuer.
func issued(issuer string, claims jose.ZitadelClaims) jose.ZitadelClaims {
	out := maps.Clone(claims)
	out["iss"] = issuer
	return out
}

// ownerCache keeps the owner of the last proof.
type ownerCache struct {
	port.ZitadelCache
	owner *string
}

func (c ownerCache) AddWithinLimit(_ context.Context, _ string, _ time.Duration, quota port.ZitadelQuota) (port.ZitadelAddOutcome, error) {
	*c.owner = quota.Owner
	return port.OutcomeAdded, nil
}

func TestAUserHoldsALimitedNumberOfProofs(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	sender := dpopSender(t, clock)
	user := func(sub, client string) jose.ZitadelClaims {
		claims := boundTo(string(sender.Thumbprint()))
		claims["sub"], claims["client_id"] = sub, client
		return claims
	}
	alice := user("alice", "web")
	check := func(c *proof.ZitadelDPoPChecker, claims jose.ZitadelClaims) failure.ZitadelErrorCode {
		_, err := c.Check(bound(t, sender, ""), claims)
		return failure.CodeOf(err)
	}
	t.Run("refuses the next proof of that user and client only", func(t *testing.T) {
		c := checker(t, clock, proof.WithMaxProofsPerUser(1))
		used := bound(t, sender, "")
		if _, err := c.Check(used, alice); err != nil {
			t.Fatal(err)
		}
		if code := check(c, alice); code != failure.CodeProofLimitReached || code.HTTPStatus() != http.StatusTooManyRequests {
			t.Error(code)
		}
		if _, err := c.Check(used, alice); !errors.Is(err, failure.CodeProofRepeated) {
			t.Error(err)
		}
		for _, other := range []jose.ZitadelClaims{user("bob", "web"), user("alice", "cli")} {
			if code := check(c, other); code != "" {
				t.Error(code)
			}
		}
	})
	t.Run("keeps a separate limit for each issuer", func(t *testing.T) {
		c, none := checker(t, clock, proof.WithMaxProofsPerUser(1)), boundTo(string(sender.Thumbprint()))
		for _, claims := range []jose.ZitadelClaims{user("alice", "web"), none} {
			one, other := issued("https://a.example", claims), issued("https://b.example", claims)
			if first, next, second := check(c, one), check(c, one), check(c, other); first != "" || next != failure.CodeProofLimitReached || second != "" {
				t.Error(first, next, second)
			}
		}
	})
	t.Run("counts tokens without a subject against their key", func(t *testing.T) {
		c, claims := checker(t, clock, proof.WithMaxProofsPerUser(1)), boundTo(string(sender.Thumbprint()))
		if first, next, other := check(c, claims), check(c, claims), check(c, alice); first != "" || next != failure.CodeProofLimitReached || other != "" {
			t.Error(first, next, other)
		}
	})
	t.Run("does not count a refused proof", func(t *testing.T) {
		c := checker(t, clock, proof.WithMaxProofsPerUser(1))
		wrong := bound(t, sender, "")
		wrong.Method = http.MethodPut
		if _, err := c.Check(wrong, alice); err == nil {
			t.Fatal("another method")
		}
		if code := check(c, alice); code != "" {
			t.Error(code)
		}
	})
	t.Run("stores only the hash of the owner", func(t *testing.T) {
		owner := ""
		c, err := proof.NewDPoPChecker(proof.NewReplayGuard(ownerCache{owner: &owner}), clock)
		if err != nil {
			t.Fatal(err)
		}
		if code := check(c, issued("https://a.example/<é>&\"", user("<a>&/é\u2028\b\x01\"\\", ""))); code != "" {
			t.Fatal(code)
		}
		sum := sha256.Sum256([]byte("[\"sub\",\"https://a.example/<é>&\\\"\",\"<a>&/é\u2028\\b\\u0001\\\"\\\\\",\"\"]"))
		if owner != "zitadel:replay:owner:"+base64.RawURLEncoding.EncodeToString(sum[:]) {
			t.Error(owner)
		}
	})
}

func TestAUserHoldsProofsUntilTheyExpire(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	sender := dpopSender(t, clock)
	claims := boundTo(string(sender.Thumbprint()))
	c := checker(t, clock, proof.WithMaxProofsPerUser(1))
	if _, err := c.Check(bound(t, sender, ""), claims); err != nil {
		t.Fatal(err)
	}
	now = now.Add(301 * time.Second)
	if _, err := c.Check(bound(t, sender, ""), claims); err != nil {
		t.Fatal("no room", err)
	}
	if got, set := checker(t, clock).MaxProofsPerUser(), checker(t, clock, proof.WithMaxProofsPerUser(7)).MaxProofsPerUser(); got != 5000 || set != 7 {
		t.Error(got, set)
	}
}

func TestAProofWorksOnce(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	// The client is ahead by the whole window, so the proof stays fresh for
	// two windows.
	ahead := dpopSender(t, func() time.Time { return time.Unix(1_700_000_300, 0) })
	claims := boundTo(string(ahead.Thumbprint()))
	c := checker(t, clock)
	r := bound(t, ahead, "")
	wrong := r.Clone(t.Context())
	wrong.Method = http.MethodPut
	if _, err := c.Check(wrong, claims); err == nil {
		t.Fatal("another method")
	}
	// A refused proof is not used up.
	if _, err := c.Check(r, claims); err != nil {
		t.Fatal(err)
	}
	for _, later := range []time.Duration{0, 10 * time.Minute} {
		now = time.Unix(1_700_000_000, 0).Add(later)
		if _, err := c.Check(r, claims); !errors.Is(err, failure.CodeProofRepeated) || challengeName(err) != "invalid_dpop_proof" {
			t.Error(later, err)
		}
	}
	down, err := proof.NewDPoPChecker(proof.NewReplayGuard(brokenCache{}), clock)
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(1_700_000_300, 0)
	if _, err := down.Check(bound(t, ahead, ""), claims); !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal("a failing cache does not fail closed", err)
	}
}

func TestAsksForItsOwnNonceAndRenewsItAfterHalfAWindow(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	secret, err := credential.NewSecret("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	sender := dpopSender(t, clock)
	claims := boundTo(string(sender.Thumbprint()))
	c := checker(t, clock, proof.WithNonce(sealer))
	ask := func(nonce string) (string, string) {
		header, err := c.Check(bound(t, sender, nonce), claims)
		return header.Get("DPoP-Nonce"), challengeName(err)
	}
	fresh, name := ask("")
	if fresh == "" || name != "use_dpop_nonce" {
		t.Fatal(fresh, name)
	}
	if next, name := ask(fresh); name != "ok" || next != "" {
		t.Fatal("a fresh nonce", next, name)
	}
	if _, name := ask("forged"); name != "use_dpop_nonce" {
		t.Error("forged", name)
	}
	// An old nonce still passes, and the answer brings the next one.
	now = now.Add(3 * time.Minute)
	if next, name := ask(fresh); name != "ok" || next == "" {
		t.Error("an old nonce", next, name)
	}
	now = now.Add(3 * time.Minute)
	if next, name := ask(fresh); name != "use_dpop_nonce" || next == "" {
		t.Error("an expired nonce", next, name)
	}
}

func TestAProofNeedsOneTokenOfTheDPoPScheme(t *testing.T) {
	t.Parallel()
	sender := dpopSender(t, time.Now)
	claims := boundTo(string(sender.Thumbprint()))
	for name, change := range map[string]func(*http.Request){
		"two proofs":   func(r *http.Request) { r.Header.Add("DPoP", r.Header.Get("DPoP")) },
		"bearer":       func(r *http.Request) { r.Header.Set("Authorization", "Bearer at") },
		"no token":     func(r *http.Request) { r.Header.Del("Authorization") },
		"two tokens":   func(r *http.Request) { r.Header.Add("Authorization", "DPoP at") },
		"no host":      func(r *http.Request) { r.URL.Host = "" },
		"cnf not text": nil,
	} {
		r, c := bound(t, sender, ""), claims
		if change == nil {
			c = jose.ZitadelClaims{"cnf": "x"}
		} else {
			change(r)
		}
		if _, err := checker(t, time.Now).Check(r, c); err == nil {
			t.Error(name)
		}
	}
}

func TestDPoPConfiguration(t *testing.T) {
	t.Parallel()
	replay := proof.NewReplayGuard(port.NewMemoryCache(time.Now, 1))
	for name, opts := range map[string][]proof.ZitadelDPoPOption{
		"wide window":          {proof.WithWindow(6 * time.Minute)},
		"no window":            {proof.WithWindow(0)},
		"none":                 {proof.WithDPoPAlgorithms("none")},
		"shared secret":        {proof.WithDPoPAlgorithms("HS256")},
		"no algorithm":         {proof.WithDPoPAlgorithms()},
		"no sealer":            {proof.WithNonce(credential.ZitadelSealer{})},
		"a limit of no proofs": {proof.WithMaxProofsPerUser(0)},
		"a negative limit":     {proof.WithMaxProofsPerUser(-1)},
	} {
		if _, err := proof.NewDPoPChecker(replay, time.Now, opts...); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
	if _, err := proof.NewDPoPChecker(proof.ZitadelReplayGuard{}, time.Now); err == nil {
		t.Error("no cache")
	}
	c, err := proof.NewDPoPChecker(replay, time.Now, proof.WithDPoPAlgorithms("ES256"), proof.WithAllowBearer())
	if err != nil || !c.AllowBearer() || len(c.Algorithms()) != 1 || !c.ChecksBinding() {
		t.Fatal(err)
	}
	// The key of the vectors signs with EdDSA.
	sender := dpopSender(t, time.Now)
	if _, err := c.Check(bound(t, sender, ""), boundTo(string(sender.Thumbprint()))); err == nil {
		t.Error("an algorithm outside the list")
	}
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := jose.FromCryptoSigner(private, jose.RS256, "")
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	es384, err := jose.FromCryptoSigner(ecKey, jose.ES384, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string]jose.ZitadelSigner{"RS256": other, "ES384": es384, "no signer": nil} {
		if _, err := proof.NewDPoPSender(key, nil); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
}

func TestAProofIsReadAsABrowserReadsIt(t *testing.T) {
	t.Parallel()
	clock := func() time.Time { return time.Unix(1700000000, 0) }
	for name, address := range map[string]string{
		"htu with dot segments": "https://api.example.com/a/%2e%2E/./orders",
		"htu with white space":  " https://api.example.com/orders ",
	} {
		proof := dpopProof(t, dpopOf{Claims: map[string]any{"htu": address}})
		_, err := checker(t, clock).Check(dpopRequest("GET", "https://api.example.com/orders", "at-1.example.token", proof), boundTo(vectorJKT))
		if err != nil {
			t.Error(name, err)
		}
	}
}

func TestAThumbprintKeepsTheLeadingZerosOfTheProof(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	modulus := encode(append([]byte{0}, key.N.Bytes()...))
	header := `{"alg":"RS256","typ":"dpop+jwt","jwk":{"kty":"RSA","n":"` + modulus + `","e":"AQAB"}}`
	claims := `{"ath":"` + thumbprintOf("token") + `","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"zeros"}`
	input := encode([]byte(header)) + "." + encode([]byte(claims))
	sum := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return time.Unix(1700000000, 0) }
	jkt := thumbprintOf(`{"e":"AQAB","kty":"RSA","n":"` + modulus + `"}`)
	request := dpopRequest("GET", "https://api.example.com/orders", "token", input+"."+encode(signature))
	if _, err := checker(t, clock).Check(request, boundTo(jkt)); err != nil {
		t.Fatal(err)
	}
}
