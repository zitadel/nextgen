package testkit_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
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
	v := struct {
		PrivateKeyPem string
	}{
		PrivateKeyPem: "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQDhsvRvmAqU/WfV\nYAAUTL/IAxriV2B1qRbLSULfA7FQafWrOQo35/HZ1x5SGjZkEJE/4DO51pFBcvo2\n++vBwbY2DZq4xerSjHiRivAJFWxg0dnp+VRTMzNMA2d2DQpepclv6BluSHLOxep4\n0Y/KOJcFQ9hQ8nq2oi0NQ20Z225P122DiX/SR6myhkp0tJgtf5ONRZl8FMTP2Bh0\n0/KuK+S98O5H324CTWYuHfF2tv9wDELeZY9YUnyiiSOstgOZ5MOOLOQspYY+rxf6\nox9Ga9GtqhuDwCOxkmg9clyPzSYd6Qi6wSElnozF7nuiugDn8ZwMPn90Wc3L9usC\nK6FU4MmxAgMBAAECggEAFiP1AKF8oEL/lZn2SAeDZL6RO5TwvHoa51RHgBMfqNDM\nLcDJtNRHEGSe79TscwKBDTAUQu2+kBoUW6J47SfwlPreq7OWppLrHPPxOiLk39aW\nNvKjiAnkxVcsJhN/aet/iD/PhtcKlCgsKS/9mAvXHMgcB0zSJupf2wY7RKcW+jPr\nt6RMLs2AKYox5rfop+vj9ImWtjqCVl9HsjD6Sj4982WRCvw+hHWXOeP91bXo537c\nTG/8kCG2K2//USdmu+lCOFLPLAiRO9fY2eNsXz4bW85k5QLfEHzINNMxBCcc/Ekn\nEuKAhqsThYifjGyP7ZUMB91a8daGasnmg/nqxSmwFQKBgQD3Gia57oSncKJtijWt\nOFUXPLcfM4WI3QxPN06NRqnVJcYJQriSt7iLrKjLsHYAJ4gnxCv9BysBCU9xDPZJ\nDrX8X1Y0xncv5vUi11yljck2ToIZRFRyezoc/luxATDzItOovjduJs1U0Qk+KXCa\nuE+pE1cZJnq7cGxcc9h64wzRVwKBgQDp04EfXDqCPGF542AphV7kn/mVFtsblHBb\njvcP0sLCjtRFAMzN9q1lGTOJLQnSlu4dHxJPN2FJ8AZ/40tM/NP79eU9SFOjN8my\nzxX3AcPAr6Q3yfZXSRDzD86QL/Qx48iWqEG6mBk+nzzhNb+R0pNFZv1ZCVzuY1VO\nVPenp+ywNwKBgEypBFKyuNzpiLrLIhP3Yg6ve3Bmn4ryaRs6YVhbD91ctq+wz2pV\nLR/IFSX8PN+XZBpSNgNt8d2Ecez0xIOt2K/PNANzfw6RbIO+pLOH5WC/woTsOfa6\nXDEaiH/FitYje97iBHhb+V/S6jcqzBB0FeKyaVcYJQN5wWR9XC/juNpJAoGBANiK\nOoXkT3rUmCDc5O0OyjZHwEbFh9wet37TAxHwSNUMmJ/egcwrqaB6mjNrNjGD/LeT\nUs1xp/NlCV/eCpodeeNYcRczp+D7hRrGlLzPMY18G0RfEHb8/2lZNh5pime5XsXG\nxDgdKyPHLAYUVHii3ifjnLOb7CgIbbPBFCh7ZsI5AoGAHNFetSNcRzQ542aY6L5B\n91IJnurhbNuF2E+t5jo4hBP2Ced4SSJAdqrZUZP1EO6xT0rV32C4hw46wFeIQBmc\nTXCtZ12XooRKOw1clnb1TzJZPC58+j3rW3Dxvq8qpaez4met0ZYSx4oYic9hg/8h\nRn2g69lia6pzpn8YKu87Ap8=\n-----END PRIVATE KEY-----\n",
	}
	decrypter, err := jose.NewPEMDecrypter([]byte(v.PrivateKeyPem))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ Token string }{
		{
			Token: "eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.lNWKiho2zRMLOY7SpItfwKMpCv__2hVgbCUDYiPW-29M_aYNhSt9G67oLkmOK49_Ieg0UM0dQOkDT1KbHLE76sRR01gpdevySY-Hp9G_XRhCLIbBsvBWDy1ude8K-IOhgX3EAuvmi5GtjJkMkI48U4fGEfyljjKVdtYsu80PMpR2Z1KzMgYHBrG9QUTqxonSv6u3eUGASjxnCW0ibXTn-IAf_9DM6_wStG1k1z3l-oIfoz1Fi4SzsxHoPnv9nkFlIr2llCFLFDYqgl9G1n-_xUkF1MwnCfng4oDenqm5QBVhH68CL89K34RbNE7p2R14xH7aIUi1gGNc8gGBLaqFUQ.hlwyyiApf4dO4vSQ.DakDlCE.6WI-Z0YP15eP72Ya_YbDtA",
		},
	} {
		t.Run("RSA-OAEP-256 with A256GCM", func(t *testing.T) {
			testkit.TestDecrypter(t, decrypter, []byte(c.Token), []byte("hello"))
		})
	}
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
