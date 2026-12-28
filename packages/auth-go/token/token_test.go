package token_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/testkit"
	"go.zitadel.com/auth/token"
)

type app struct {
	issuer *testkit.ZitadelFakeIssuer
	clock  *testkit.ZitadelFixedClock
	tokens *token.ZitadelTokens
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
	sealer, _ := credential.NewSealer(cfg.Secrets)
	tokens := grant.NewTokenClient(services, source, client, cfg.ClientID)
	return app{issuer: issuer, clock: clock, tokens: token.NewTokens(token.ZitadelTokensParts{
		Services: services, Tokens: tokens, Renewer: grant.NewTokenRenewer(tokens, sealer, services),
		Sealer: sealer, ClientID: cfg.ClientID,
	})}
}

func get(t *testing.T, s token.ZitadelTokenSource) string {
	t.Helper()
	got, err := s.Token(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return got.Reveal()
}

func TestServiceTokensAreCachedUntilTheyExpire(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	s, err := a.tokens.Service(nil, token.WithResource("https://api.example.com"))
	if err != nil {
		t.Fatal(err)
	}
	first := get(t, s)
	other, _ := a.tokens.Service(nil, token.WithResource("https://api.example.com"))
	if get(t, s) != first || get(t, other) != first {
		t.Fatal("not cached")
	}
	a.clock.Advance(2 * time.Hour)
	if get(t, s) == first {
		t.Fatal("expired token used again")
	}
}

func TestAssertionAndRevoke(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, _ := jose.FromCryptoSigner(key, jose.ES256, "k")
	s, err := a.tokens.Assertion("robot", signer)
	if err != nil || get(t, s) == "" {
		t.Fatal(err)
	}
	if _, err := a.tokens.Assertion("", signer); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
	refresh, _ := credential.NewRefreshToken("r")
	if err := a.tokens.Revoke(t.Context(), refresh); err != nil || len(a.issuer.Revoked()) != 1 {
		t.Fatal(err)
	}
}

func TestAccessTokenForAnotherAPI(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	s := testkit.NewFakeUser("ada").Session().WithResourceTokens("https://payroll.example.com", grant.ZitadelTokenSet{})
	if _, err := a.tokens.AccessTokenFor(t.Context(), s, "https://payroll.example.com"); !errors.Is(err, failure.CodeLoginRequired) {
		t.Fatal(err)
	}
	s.Tokens.RefreshToken, _ = credential.NewRefreshToken("unknown")
	if _, err := a.tokens.AccessTokenFor(t.Context(), s, "https://payroll.example.com"); !errors.Is(err, failure.CodeRenewalRefused) {
		t.Fatal(err)
	}
	held := s
	set := grant.ZitadelTokenSet{ExpiresAt: a.clock.Now().Add(time.Hour)}
	set.AccessToken, _ = credential.NewAccessToken("payroll")
	held = held.WithResourceTokens("https://payroll.example.com", set)
	next, err := a.tokens.AccessTokenFor(t.Context(), held, "https://payroll.example.com")
	if err != nil || next.ResourceTokens["https://payroll.example.com"].AccessToken.Reveal() != "payroll" {
		t.Fatal(err)
	}
}

// answering is a token service whose token endpoint always gives one token.
func answering(t *testing.T, access string, d dialect.ZitadelDialect) *token.ZitadelTokens {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if code, refused := strings.CutPrefix(access, "error:"); refused {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": code})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 3600, "refresh_token": "rotated"})
	}))
	t.Cleanup(server.Close)
	endpoint, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	services := port.ZitadelServices{Clock: testkit.NewFixedClock(time.Unix(1_700_000_000, 0)).Now}.WithDefaults()
	cfg, err := newApp(t).issuer.Config().WithDefaults()
	if err != nil {
		t.Fatal(err)
	}
	sealer, _ := credential.NewSealer(cfg.Secrets)
	secret, err := credential.NewSecretCredential("", cfg.ClientSecret)
	if err != nil {
		t.Fatal(err)
	}
	client := grant.NewTokenClient(services, func(context.Context) (metadata.ZitadelServerMetadata, error) {
		return metadata.ZitadelServerMetadata{TokenEndpoint: endpoint}, nil
	}, secret, "web")
	return token.NewTokens(token.ZitadelTokensParts{LoginURL: func(resource identifier.ZitadelResourceURL) *url.URL {
		return &url.URL{Path: "/login", RawQuery: url.Values{"resource": {string(resource)}}.Encode()}
	}, Dialect: d, Services: services, Tokens: client, Renewer: grant.NewTokenRenewer(client, sealer, services)})
}

func TestAccessTokenForRefusesAResourceThatTheLoginDidNotAskFor(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	s := testkit.NewFakeUser("ada").Session().WithResourceTokens("https://payroll.example.com", grant.ZitadelTokenSet{})
	s.Tokens.RefreshToken, _ = credential.NewRefreshToken("r")
	for _, resource := range []identifier.ZitadelResourceURL{"https://other.example.com", "https://payroll.example.com/"} {
		if _, err := a.tokens.AccessTokenFor(t.Context(), s, resource); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Fatal(resource, err)
		}
	}
}

func TestAccessTokenForChecksTheAudienceOfANewToken(t *testing.T) {
	t.Parallel()
	const payroll = "https://payroll.example.com"
	issuer := newApp(t).issuer
	for _, c := range []struct {
		name, project, token string
		refused              bool
	}{
		{"resource", "", issuer.Sign("at+jwt", jose.ZitadelClaims{"aud": []any{payroll}}), false},
		{"other resource", "", issuer.Sign("at+jwt", jose.ZitadelClaims{"aud": "https://other.example.com"}), true},
		{"no audience", "", issuer.Sign("at+jwt", jose.ZitadelClaims{"sub": "ada"}), true},
		{"project", "287456", issuer.Sign("at+jwt", jose.ZitadelClaims{"aud": []any{"287456"}}), false},
		{"other project", "287456", issuer.Sign("at+jwt", jose.ZitadelClaims{"aud": []any{payroll, "1"}}), true},
		{"opaque", "", "opaque-token", false},
	} {
		tokens := answering(t, c.token, dialect.NewV4())
		s := testkit.NewFakeUser("ada").Session().WithResourceTokens(payroll, grant.ZitadelTokenSet{})
		s.Tokens.RefreshToken, _ = credential.NewRefreshToken("r")
		if c.project != "" {
			s.ResourceProjects = map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID{payroll: identifier.ZitadelProjectID(c.project)}
		}
		next, err := tokens.AccessTokenFor(t.Context(), s, payroll)
		kept := !next.ResourceTokens[payroll].AccessToken.IsZero()
		replaced := next.Tokens.AccessToken.Reveal() == c.token
		if errors.Is(err, failure.CodeTokenInvalid) != c.refused || !replaced || kept == c.refused || next.Tokens.RefreshToken.Reveal() != "rotated" {
			t.Fatal(c.name, err)
		}
	}
}

func TestOnlyZitadelV4NamesTheProjectAndReplacesTheAccessToken(t *testing.T) {
	t.Parallel()
	const payroll = "https://payroll.example.com"
	access := newApp(t).issuer.Sign("at+jwt", jose.ZitadelClaims{"aud": []any{payroll}})
	tokens := answering(t, access, dialect.NewV5())
	s := testkit.NewFakeUser("ada").Session().WithResourceTokens(payroll, grant.ZitadelTokenSet{})
	s.Tokens.RefreshToken, _ = credential.NewRefreshToken("r")
	s.ResourceProjects = map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID{payroll: "287456"}
	next, err := tokens.AccessTokenFor(t.Context(), s, payroll)
	if err != nil || next.Tokens.AccessToken.Reveal() == access || next.ResourceTokens[payroll].AccessToken.Reveal() != access {
		t.Fatal(err)
	}
}

func TestResourceVectorAudiences(t *testing.T) {
	t.Parallel()
	type audienceCase struct {
		Name, Dialect string
		Resource      identifier.ZitadelResourceURL
		Project       identifier.ZitadelProjectID
		Aud           []any
		Accepted      bool
	}
	issuer := newApp(t).issuer
	for _, c := range []audienceCase{
		{
			Accepted: true,
			Aud: []any{
				"287456",
			},
			Dialect:  "v4",
			Name:     "v4 with a project",
			Project:  "287456",
			Resource: "https://payroll.example.com",
		},
		{
			Accepted: false,
			Aud: []any{
				"https://payroll.example.com",
			},
			Dialect:  "v4",
			Name:     "v4 with a project, only the resource",
			Project:  "287456",
			Resource: "https://payroll.example.com",
		},
		{
			Accepted: true,
			Aud: []any{
				"https://payroll.example.com",
			},
			Dialect:  "v4",
			Name:     "v4 without a project",
			Resource: "https://payroll.example.com",
		},
		{
			Accepted: false,
			Aud: []any{
				"287456",
			},
			Dialect:  "v4",
			Name:     "v4 without a project, another audience",
			Resource: "https://payroll.example.com",
		},
		{
			Accepted: false,
			Aud: []any{
				"287456",
			},
			Dialect:  "v5",
			Name:     "v5 ignores the project",
			Project:  "287456",
			Resource: "https://payroll.example.com",
		},
		{
			Accepted: false,
			Aud: []any{
				"https://payroll.example.com/",
			},
			Dialect:  "v5",
			Name:     "a slash is another address",
			Resource: "https://payroll.example.com",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			var d dialect.ZitadelDialect = dialect.NewV4()
			if c.Dialect == "v5" {
				d = dialect.NewV5()
			}
			tokens := answering(t, issuer.Sign("at+jwt", jose.ZitadelClaims{"aud": c.Aud}), d)
			s := testkit.NewFakeUser("ada").Session().WithResourceTokens(c.Resource, grant.ZitadelTokenSet{})
			s.Tokens.RefreshToken, _ = credential.NewRefreshToken("r")
			if c.Project != "" {
				s.ResourceProjects = map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID{c.Resource: c.Project}
			}
			if _, err := tokens.AccessTokenFor(t.Context(), s, c.Resource); (err == nil) != c.Accepted {
				t.Error(c.Name, err)
			}
		})
	}
}

func TestAResourceWithoutAGrantOnNextgenNeedsALogin(t *testing.T) {
	t.Parallel()
	const payroll = "https://payroll.example.com"
	for _, c := range []struct {
		dialect dialect.ZitadelDialect
		refusal string
		code    failure.ZitadelErrorCode
		login   string
	}{
		{dialect.NewV5(), "invalid_target", failure.CodeLoginRequired, "/login?resource=https%3A%2F%2Fpayroll.example.com"},
		{dialect.NewV5(), "invalid_scope", failure.CodeServerRefused, ""},
		{dialect.NewV4(), "invalid_target", failure.CodeServerRefused, ""},
	} {
		s := testkit.NewFakeUser("ada").Session().WithResourceTokens(payroll, grant.ZitadelTokenSet{})
		s.Tokens.RefreshToken, _ = credential.NewRefreshToken("r")
		_, err := answering(t, "error:"+c.refusal, c.dialect).AccessTokenFor(t.Context(), s, payroll)
		refused, ok := errors.AsType[*failure.ZitadelAuthError](err)
		login := ""
		if ok && refused.LoginURL != nil {
			login = refused.LoginURL.String()
		}
		if !ok || refused.Code != c.code || login != c.login || refused.ServerError != c.refusal {
			t.Fatal(c.refusal, err, login)
		}
	}
}

func TestBoundTokensAreNotSharedBetweenKeys(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	clock := testkit.NewFixedClock(time.Unix(1_700_000_000, 0))
	cache := port.NewMemoryCache(clock.Now, 10)
	services := port.ZitadelServices{Clock: clock.Now, Cache: cache}.WithDefaults()
	secret, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	sealer, _ := credential.NewSealer([]credential.ZitadelSecret{secret})
	cfg, _ := a.issuer.Config().WithDefaults()
	source := func(ctx context.Context) (metadata.ZitadelServerMetadata, error) {
		return metadata.NewDiscovery(services.HTTPClient, port.NewMemoryCache(clock.Now, 1), clock.Now).Discover(ctx, cfg.Issuer)
	}
	client, _ := credential.NewSecretCredential("", cfg.ClientSecret)
	grants := grant.NewTokenClient(services, source, client, cfg.ClientID)
	with := func(sender proof.ZitadelProofSender) string {
		tokens := token.NewTokens(token.ZitadelTokensParts{
			Services: services, Tokens: grants, Sealer: sealer, ClientID: cfg.ClientID, Proof: sender,
		})
		s, err := tokens.Service(nil)
		if err != nil {
			t.Fatal(err)
		}
		return get(t, s)
	}
	first, second := dpopSender(t), dpopSender(t)
	bearer, bound := with(nil), with(first)
	if bound == bearer || with(second) == bound {
		t.Fatal("a token of another key was used again")
	}
	if with(first) != bound || with(nil) != bearer {
		t.Fatal("not cached")
	}
}

func answeringEachTimeAnew(t *testing.T, field string) (token.ZitadelTokenSource, *testkit.ZitadelFixedClock) {
	t.Helper()
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"access_token":"t%d","token_type":"Bearer"%s}`, asked.Add(1), field)
	}))
	t.Cleanup(server.Close)
	endpoint, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	clock := testkit.NewFixedClock(time.Unix(1_700_000_000, 0))
	services := port.ZitadelServices{Clock: clock.Now}.WithDefaults()
	client := grant.NewTokenClient(services, func(context.Context) (metadata.ZitadelServerMetadata, error) {
		return metadata.ZitadelServerMetadata{TokenEndpoint: endpoint}, nil
	}, credential.NewPublicCredential(), "web")
	s, err := token.NewTokens(token.ZitadelTokensParts{Services: services, Tokens: client}).Service(nil)
	if err != nil {
		t.Fatal(err)
	}
	return s, clock
}

func TestATokenWithoutALifetimeIsKeptForHalfAMinute(t *testing.T) {
	t.Parallel()
	s, clock := answeringEachTimeAnew(t, "")
	first := get(t, s)
	clock.Advance(29 * time.Second)
	if get(t, s) != first {
		t.Fatal("not kept")
	}
	clock.Advance(time.Second)
	if get(t, s) == first {
		t.Fatal("kept for too long")
	}
}

func TestATokenWithALifetimeOfZeroIsNotKept(t *testing.T) {
	t.Parallel()
	s, _ := answeringEachTimeAnew(t, `,"expires_in":0`)
	first := get(t, s)
	if get(t, s) == first {
		t.Fatal("kept")
	}
}

func TestServiceSourcesAreKeptForEachScopeAndResource(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	source := func(c credential.ZitadelCredential, opts ...token.ZitadelSourceOption) token.ZitadelTokenSource {
		s, err := a.tokens.Service(c, opts...)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	options := []token.ZitadelSourceOption{token.WithScopes("a"), token.WithResource("https://api.example.com")}
	kept := source(nil, options...)
	if source(nil, options...) != kept {
		t.Fatal("not the same source")
	}
	own := credential.NewPublicCredential()
	for name, other := range map[string]token.ZitadelTokenSource{
		"scope":      source(nil, token.WithScopes("b"), token.WithResource("https://api.example.com")),
		"resource":   source(nil, token.WithScopes("a"), token.WithResource("https://other.example.com")),
		"credential": source(own, options...),
	} {
		if other == kept {
			t.Error(name)
		}
	}
}
