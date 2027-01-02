package testkit_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

func ecSigner(t *testing.T) jose.ZitadelSigner {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(key, jose.ES256, "k")
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestPortContracts(t *testing.T) {
	t.Parallel()
	testkit.TestCache(t, func(*testing.T) port.ZitadelCache { return port.NewMemoryCache(time.Now, 0) })
	testkit.TestLocker(t, func(*testing.T) port.ZitadelLocker { return port.NewMemoryLocker() })
	testkit.TestClock(t, func(*testing.T) func() time.Time { return time.Now })
	testkit.TestClock(t, func(*testing.T) func() time.Time { return testkit.NewFixedClock(time.Unix(1000, 0)).Now })
}

func TestKeyContracts(t *testing.T) {
	t.Parallel()
	testkit.TestSigner(t, ecSigner(t))
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	decrypter, err := jose.NewPEMDecrypter(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("RSA-OAEP-256 with A256GCM", func(t *testing.T) {
		testkit.TestDecrypter(t, decrypter, helloToken(t, &key.PublicKey), []byte("hello"))
	})
}

func helloToken(t *testing.T, recipient *rsa.PublicKey) []byte {
	t.Helper()
	encode := base64.RawURLEncoding.EncodeToString
	head := encode([]byte(`{"alg":"RSA-OAEP-256","enc":"A256GCM"}`))
	secret := make([]byte, 32+12)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	key, iv := secret[:32], secret[32:]
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, recipient, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	out := gcm.Seal(nil, iv, []byte("hello"), []byte(head))
	parts := []string{head, encode(wrapped), encode(iv), encode(out[:len(out)-gcm.Overhead()]), encode(out[len(out)-gcm.Overhead():])}
	return []byte(strings.Join(parts, "."))
}

func TestCredentialAndGrantContracts(t *testing.T) {
	t.Parallel()
	testkit.TestCredential(t, credential.NewPublicCredential())
	secret, err := credential.NewSecret("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	confidential, err := credential.NewSecretCredential("app", secret)
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestCredential(t, confidential)
	refresh, _ := credential.NewRefreshToken("r")
	for _, g := range []grant.ZitadelGrant{
		grant.ZitadelCodeGrant{Code: "c", RedirectURL: "https://app.example.com/cb", Verifier: "v"},
		grant.ZitadelRefreshGrant{RefreshToken: refresh},
		grant.ZitadelServiceGrant{},
		grant.ZitadelAssertionGrant{Signer: ecSigner(t), Subject: "u", Audience: "https://id.example.com"},
	} {
		testkit.TestGrant(t, g)
	}
}

func TestProofAndStepContracts(t *testing.T) {
	t.Parallel()
	signer := ecSigner(t)
	sender, err := proof.NewHTTPSignatureSender(signer)
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestProofSender(t, sender)
	checker, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{signer.PublicKey()}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestProofChecker(t, checker, nil, func() *http.Request {
		r, err := sender.Prove(httptest.NewRequest(http.MethodGet, "https://api.example.com/orders", nil), nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return r
	})
	for _, step := range []authorize.ZitadelAuthorizeStep{
		authorize.NewStateStep(rand.Reader), authorize.NewPKCEStep(rand.Reader), authorize.NewIssuerStep(),
		authorize.NewResourceStep("https://api.example.com"),
		authorize.NewAssuranceStep(authorize.ZitadelAssurance{}, nil),
	} {
		testkit.TestAuthorizeStep(t, step)
	}
}

func TestSessionContracts(t *testing.T) {
	t.Parallel()
	secret, err := credential.NewSecret("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	lifetime := config.ZitadelLifetime{Idle: time.Hour, Max: 8 * time.Hour}
	cookie, err := session.NewCookie(sealer, lifetime, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := session.NewStored(session.NewMemoryStore(), sealer, lifetime, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestSessionSource(t, cookie)
	testkit.TestSessionSource(t, stored)
	testkit.TestSessionStore(t, func(*testing.T) session.ZitadelUserSessionStore { return session.NewMemoryStore() })
	testkit.TestSessionIndex(t, func(*testing.T) testkit.ZitadelIndexedStore { return session.NewMemoryStore() })
}

type verifierOf struct {
	verify func(context.Context, credential.ZitadelAccessToken) (dialect.ZitadelPrincipal, error)
}

// Verify checks with the resource, unless another audience is asked for.
func (v verifierOf) Verify(ctx context.Context, token credential.ZitadelAccessToken, want dialect.ZitadelExpectation) (dialect.ZitadelPrincipal, error) {
	p, err := v.verify(ctx, token)
	if err == nil {
		err = want.Match(p.Claims())
	}
	return p, err
}

type hook struct{}

func (hook) AfterLogin(_ context.Context, s session.ZitadelUserSession) (session.ZitadelUserSession, error) {
	return s, nil
}

type keeping struct{}

func (keeping) Token(context.Context) (credential.ZitadelAccessToken, error) {
	return credential.NewAccessToken("t")
}

func TestApplicationContracts(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	cfg, err := issuer.Config().WithDefaults()
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := credential.NewSealer(cfg.Secrets)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := session.NewStored(session.NewMemoryStore(), sealer, cfg.Lifetime, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(issuer.Config(), auth.WithSessionSource(sessions))
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := a.Logout().BackChannel()
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestLogoutReceiver(t, receiver)
	api, err := a.Resource("https://api.example.com")
	if err != nil {
		t.Fatal(err)
	}
	token, _ := credential.NewAccessToken(issuer.Token(testkit.NewFakeUser("ada"), "https://api.example.com"))
	testkit.TestTokenVerifier(t, verifierOf{api.Verify}, token, api.Expectation())
	testkit.TestGuard(t, api.Guard())
	testkit.TestGuard(t, a.Guards().Login())
	testkit.TestTokenSource(t, keeping{})
	testkit.TestLoginHook(t, hook{})
	testkit.TestDialect(t, dialect.NewV4())
	testkit.TestDialect(t, dialect.NewV5())
}

func TestDeciderContract(t *testing.T) {
	t.Parallel()
	p := testkit.NewFakeUser("ada", testkit.WithRole("admin"), testkit.WithTeam("acme"))
	principal, err := p.Session().Principal(dialect.NewV4())
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestDecider(t, permission.ZitadelRoleDecider{}, []permission.ZitadelQuestion{
		{Principal: principal, Subject: permission.Role("admin")},
		{Principal: principal, Subject: permission.Role("owner")},
	})
}
