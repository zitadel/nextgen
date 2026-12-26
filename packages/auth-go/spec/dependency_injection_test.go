package authspec_test

import (
	"context"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/metadata"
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

func TestTheCacheOfTheApplicationIsUsed(t *testing.T) {
	t.Parallel()
	var reads atomic.Int32
	a := newApp(t, "zitadel", auth.WithCache(cache{port.NewMemoryCache(time.Now, port.DefaultMaxEntries), &reads}))
	if err := a.auth.Ready(t.Context()); err != nil || reads.Load() == 0 {
		t.Fatal(reads.Load(), err)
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
