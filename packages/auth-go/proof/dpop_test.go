package proof_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/jwk"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/testkit"
)

type dpopCase struct {
	Name, Method, URL, Token, JKT, Proof, Result string
	Now                                          int64
}

type dpopVectors struct {
	PrivateKey        json.RawMessage
	Thumbprint, Token string
	Ath               string
}

func loadDPoP(t *testing.T) dpopVectors {
	t.Helper()
	v := dpopVectors{
		Ath:        "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0",
		PrivateKey: json.RawMessage(`{"kty":"OKP","crv":"Ed25519","x":"nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4","d":"QjMgbjxheUpropI_Az3s3PypU1P9Wwr8V8FjaGrC0EI"}`),
		Thumbprint: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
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
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
			Result: "ok",
		},
		{
			Name:   "an ES256 proof",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "m-TMNIgoJKPdmD_emc8_MI0w6-XG02GMSLu193zVNLE",
			Proof:  "eyJhbGciOiJFUzI1NiIsImp3ayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6IkRWMWpNck12T0wySHktQ3lnWWJRMjlXTmFYVDVRSkZZVWVKYTVwZEJiZ0UiLCJ5IjoiWDg1dmZJWVFua2xuWmNTUGE4d0RGMFdaSWJLcW5UQTk2T1RIUm5FNTYySSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.A67jmgURU2Xqgt-14tyGt7OwJmOm5t8iZ2NDmUqj-75cRTavnxnRl8O6luuKWW4eoSHCZrLKUsVSpDRRvTKM1g",
			Result: "ok",
		},
		{
			Name:   "iat at the start of the window",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0.-x4Z8_72jFjooxUTM7-V87VUjA9QzfsV7q6zPQjhB25r6B40QWjhD-NgSRl7NxCyMbJmfF3-_jZQYXaRPlXNBQ",
			Result: "ok",
		},
		{
			Name:   "iat at the end of the window",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLCJqdGkiOiJpZC0xIn0.DIUxJ-y80UNom0Hy87avEziWCGkg2cJSD9j73x5HEFoL2WZRy_NCTXYv5cs2U72zeq7OXXCQrdTeLUtPztSXAg",
			Result: "ok",
		},
		{
			Name:   "iat too old",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0.FtyecDcJ4pzTXuGtudKDXZZXzZ7lXbxNE5OVVzfHDmMmX1MMhZMGMnUcDdZ5cqiFCRC__R5NzHnKHPI0ruLkBQ",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "iat too far ahead",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0.gs0D6ghvmzm2NV23JT8d7wBv5qCcpSivZ_MtQVN7wJOabXuVYUzlTrT_S7I7JxDz57WHsFo-8N8imwB-eJ_YBQ",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "no iat",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9.5I0-uvvILCEnjQCIFFJkP1sK_qyw7hSkR5N-Vh7okyPUI--2hTykgos-cExwFSHPIbq24PBFiIxd23ApldNUDA",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "iat is text",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ.npFd5P5DM2ZSnaC9dWQxf-zF6acDbmL-0A0uD3ckDzzUjeKbIgJK60H1Fs2ThmwBipv95E8FqdGCIvfzgpCMBQ",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "no jti",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwfQ._CrZ2QVOhziK0ZXoAlN_DOsHYiP9B4uDbYr_PF_HANwBeKJVO7l6TeBDnd9uz6mCY7qavPprvDoJWzNIQN77Bg",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another method",
			Now:    1700000000,
			Method: "DELETE",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "htm in lower case",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0._Dj_AdJE7tqcPj209HgVvG563pBzjrOehloKqkDDE5W-KaQrhCymhcFNiWjbMkhOY-RYjGinQqPdZ859ijZECQ",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another path",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/other",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another host",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.ZC7B7UwHhomY6tM8hqjvwrRpbuu5X4Yn47zliI1qGeADMXuIgafEBb3uZQ6VaOUjT4R6IpkzihgJ64p1QBIwBw",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another scheme",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.vpSG4yunb4HRYNybJfayZZPI0GyLRDmqC7v3tiwQsUI50sBgWBNH_SRIUWMpGQEkeYO8aRHed_7eMdZEDBz6AQ",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "htu with user info",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.MyA1auvJqx1kraJnKhdFiTbVrU5A3R6K-0SsNMFeil8RSpvtOslATy6h0_b2LjHHsCVnZSj79PMC-dB9cbnRDg",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "htu with query, fragment, default port and capitals",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiSFRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.cLoEwAX3qAwYCxReEL6WcYDin_xDzIkLtfCTZDLrQxOczLzaaOxbBIXMCmVaG7jPR7i5WJG6Xx08iBXUe-P3Dw",
			Result: "ok",
		},
		{
			Name:   "the query of the request is ignored",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders?page=2",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
			Result: "ok",
		},
		{
			Name:   "an escaped slash is not a slash",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/a/b",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ._iGxbjBnwnQzGe6sm0EkeyqlCpm2moVTcHKxG9uJD8nuhqQpCYpCgy1BYwqNrDO3k3_jEJzZiamare0oCrvYBg",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "an unreserved character can be escaped",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJTZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.QirmRoC8GElUOsXTABgzWk-b5qM3f5nO2b9eXwMznR4hrMJrqlfUsq9JKzvBIDHTdc9R3HLWPVFGBndDiqzgBA",
			Result: "ok",
		},
		{
			Name:   "no ath",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.AUj3A8H4aedtkr97ri5B4OsRZX_3lm5ZxfgCvAbAdFDU4URvPpuVAcjmjwMbXbZ9jQ1bkyrbNA0rYLsJzaEyBg",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "the ath of another token",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQMXN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.FU1aNP6vR1ia0Y8avBTxFkLLNa9s85q2YfCU5vjzdLVPCXxisY7reqkzEhEvT5vX82OAg5fCOC5HaPo854cYBw",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "another token with this proof",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "stolen",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "a key that the token is not bound to",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6IlBXSkZ6VElBOTBlRlB2WGRXaVZOUlYwMkkwMnU3aUxCcjhiVUNNYUQ3dTgifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.akEBURLfBUKhbgCfGoso_90ee9oV1nrQnQbnVC6VOmnZA91UQozMrOB5BEJys9tZFbngEtWgzVqdUlwSYYGTCw",
			Result: "invalid_token",
		},
		{
			Name:   "a token that is bound to no key",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
			Result: "invalid_token",
		},
		{
			Name:   "signed by another key than the jwk",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Ywpk2OwVZc3lauTS9z4ksj9tOL846QRanRJMj-Yc_B9uRf3AB6Zp08Vfk0OWHubQrj6MRdzNOAnaFYDnPG_zCw",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "typ JWT",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiSldUIn0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.drfcdcLBV1bnpK72JxheIScl8XQADqbeElkjNzQivn7k8D6jKRtk1HYygIYPCaUAdIIJB_Vzy20W3qgSmZRJBQ",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "no typ",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifX0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.iGok-XjgIiDl9Xqxa8swLmMVJrUNZD1tEJKklFuV2vO-4tKT8EI7e8EyQfNbYpqyCExDxNOB74KJq630WJ6CDw",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "no jwk",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0In0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.hccYNd4wvs7Tsrkutpjt_QoSY4OkAJE28on3cSzMmf_M1kEoTriG1-jIFsTFLZwJQy6qF30sWA8LXbAGOo_VCw",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "a jwk with the private key",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQiLCJkIjoiUWpNZ2JqeGhlVXByb3BJX0F6M3MzUHlwVTFQOVd3cjhWOEZqYUdyQzBFSSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.NBJVS-Tljloj6d4wHlg8JZMtVe4X3F09nkmjLX1szKaTVJ2lmuxGKiTTBAIKt73m7MdLBnrQiv6WwXMcV-H7DQ",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "a critical header",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImNyaXQiOlsiZXhwIl0sImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Dh9PZnXADTTxP_Ds08Ggxgf2s0OejqtzN1y6l8BxRB-zVgJGixbwumGu6s5egcG65kYBosHUbYil8tskgSEVAA",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "alg none",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJub25lIiwidHlwIjoiZHBvcCtqd3QiLCJqd2siOnsia3R5IjoiT0tQIiwiY3J2IjoiRWQyNTUxOSIsIngiOiJuUUY0Z24zV0R3ajNzRDhnX3NrRG4yWEh4RUI3WldTaWx1MmlERkJGdVk0In19.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "alg HS256",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJIUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Im9jdCIsImsiOiJjMlZqY21WMCJ9fQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.c2ln",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "not a JWT",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "abc",
			Result: "invalid_dpop_proof",
		},
		{
			Name:   "too long",
			Now:    1700000000,
			Method: "GET",
			URL:    "https://api.example.com/orders",
			Token:  "at-1.example.token",
			JKT:    "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
			Proof:  "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9.LjPIymTh9P3EN8PNsT_7IGRLqKh29Y_WFH0b2NGa1pyHHqFrv4iMNCRzE2uIhbiC5U9fKOeVJmpaCAtR9YfoAw",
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
	var key struct{ D string }
	if err := json.Unmarshal(loadDPoP(t).PrivateKey, &key); err != nil {
		t.Fatal(err)
	}
	seed, ok := jwk.Decode(key.D)
	if !ok {
		t.Fatal("bad key")
	}
	s, err := jose.FromCryptoSigner(ed25519.NewKeyFromSeed(seed), jose.EdDSA, "")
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

func TestDPoPNonce(t *testing.T) {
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
		"wide window":   {proof.WithWindow(6 * time.Minute)},
		"no window":     {proof.WithWindow(0)},
		"none":          {proof.WithDPoPAlgorithms("none")},
		"shared secret": {proof.WithDPoPAlgorithms("HS256")},
		"no algorithm":  {proof.WithDPoPAlgorithms()},
		"no sealer":     {proof.WithNonce(credential.ZitadelSealer{})},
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
	for name, key := range map[string]jose.ZitadelSigner{"RS256": other, "no signer": nil} {
		if _, err := proof.NewDPoPSender(key, nil); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
}
