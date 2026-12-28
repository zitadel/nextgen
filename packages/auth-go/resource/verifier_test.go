package resource_test

import (
	"errors"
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
	"go.zitadel.com/auth/internal/vectors"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/testkit"
	"maps"
	"net/url"
	"strings"
)

func TestIntrospectionRefusesInactive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	token, _ := credential.NewAccessToken("unknown")
	_, err := a.parts.Remote(0).Verify(t.Context(), token, dialect.ZitadelExpectation{Issuer: "i", Audiences: nil})
	if !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
	protected, _ := resource.NewProtectedResource(a.parts, api)
	if _, err := protected.Verify(t.Context(), token); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

func TestJWTVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		Now      int64
		Issuer   identifier.ZitadelIssuer
		Audience identifier.ZitadelAudience
		JWKS     json.RawMessage
	}
	vectors.Load(t, "jwt.json", &v)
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
	vectors.Each(t, "jwt.json", "cases", func(t *testing.T, c jwtCase) {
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

func TestIntrospectionNeedsExpiryIssuerAndStart(t *testing.T) {
	t.Parallel()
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
	for name, change := range map[string]func(map[string]any){
		"":            func(map[string]any) {},
		"no expiry":   func(c map[string]any) { delete(c, "exp") },
		"no issuer":   func(c map[string]any) { delete(c, "iss") },
		"not yet":     func(c map[string]any) { c["nbf"] = now + 3600 },
		"text expiry": func(c map[string]any) { c["exp"] = "never" },
		"refresh":     func(c map[string]any) { c["token_type"] = "refresh_token" },
	} {
		mu.Lock()
		answer = maps.Clone(good)
		change(answer)
		mu.Unlock()
		token, _ := credential.NewAccessToken("opaque" + strings.ReplaceAll(name, " ", "-"))
		if _, err := protected.Verify(t.Context(), token); (err == nil) != (name == "") {
			t.Error(name, err)
		}
	}
}
