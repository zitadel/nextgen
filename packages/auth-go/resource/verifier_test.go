package resource_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"encoding/json"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/vectors"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/resource"
	"net/url"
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
		Cases    []struct {
			Name, Token string
			Error       failure.ZitadelErrorCode
		}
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
	for _, c := range v.Cases {
		token, err := credential.NewAccessToken(c.Token)
		if err != nil {
			t.Fatal(err)
		}
		_, err = verifier.Verify(t.Context(), token, want)
		if c.Error == "" && err != nil || c.Error != "" && !errors.Is(err, c.Error) {
			t.Error(c.Name, err)
		}
	}
}
