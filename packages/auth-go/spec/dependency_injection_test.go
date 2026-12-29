package authspec_test

import (
	"context"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/token"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/port"
)

type cache struct {
	port.ZitadelCache
	reads *atomic.Int32
}

func (c cache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	c.reads.Add(1)
	return c.ZitadelCache.Get(ctx, key)
}

// observing is a login hook that sees the session of the login and keeps it.
type observing struct{ logins *atomic.Int32 }

func (o observing) AfterLogin(_ context.Context, s session.ZitadelUserSession) (session.ZitadelUserSession, error) {
	o.logins.Add(1)
	return s, nil
}

// refusing is a login hook that refuses every login.
type refusing struct{}

func (refusing) AfterLogin(context.Context, session.ZitadelUserSession) (session.ZitadelUserSession, error) {
	return session.ZitadelUserSession{}, &failure.ZitadelAuthError{Code: failure.CodeLoginRefused}
}

func TestUsesTheCacheAndTheLoginHookOfTheApplication(t *testing.T) {
	t.Parallel()
	var reads, logins atomic.Int32
	a := newApp(t, "zitadel",
		auth.WithCache(cache{port.NewMemoryCache(time.Now, port.DefaultMaxEntries), &reads}),
		auth.WithLoginHooks(observing{&logins}))
	if err := a.auth.Ready(t.Context()); err != nil || reads.Load() == 0 {
		t.Fatal(reads.Load(), err)
	}
	a.protect()
	if _, body := a.get(t, "/orders"); body != "ada" || logins.Load() != 1 {
		t.Fatal(body, logins.Load())
	}
}

func TestEndsALoginThatTheHookRefuses(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel", auth.WithLoginHooks(refusing{}))
	a.protect()
	if res, _ := a.get(t, "/orders"); res.StatusCode != http.StatusForbidden {
		t.Fatal(res.StatusCode)
	}
}

type closed struct{}

func (closed) Decide(*http.Request) guard.ZitadelGuardResult {
	return guard.Refuse(http.StatusTeapot, failure.CodePermissionMissing)
}

func TestAGuardOfTheApplicationWorksLikeABuiltInOne(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/closed", guard.Middleware(closed{})(whoami))
	if res, body := a.get(t, "/closed"); res.StatusCode != http.StatusTeapot {
		t.Fatal(res.StatusCode, body)
	}
}

func TestAServiceTokenSourceIsBuiltFromItsParts(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	services := port.ZitadelServices{}.WithDefaults()
	discovery := metadata.NewDiscovery(services.HTTPClient, services.Cache, services.Clock)
	secret, err := credential.NewSecret("test-client-secret")
	if err != nil {
		t.Fatal(err)
	}
	client, err := credential.NewSecretCredential("", secret)
	if err != nil {
		t.Fatal(err)
	}
	m, err := a.auth.Metadata(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	tokens := token.NewTokens(token.ZitadelTokensParts{Services: services, Tokens: grant.NewTokenClient(services,
		func(ctx context.Context) (metadata.ZitadelServerMetadata, error) {
			return discovery.Discover(ctx, m.Issuer)
		},
		client, "test-client")})
	source, err := tokens.Service(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := source.Token(t.Context()); err != nil || got.IsZero() {
		t.Fatal(err)
	}
}
