package resource

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"go.zitadel.com/auth/telemetry"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
)

func invalid() error { return failure.New(failure.CodeTokenInvalid) }

// ZitadelLocalVerifier checks a signed access token without a call to ZITADEL
// (RFC 9068).
type ZitadelLocalVerifier struct {
	observer   port.ZitadelObserver
	keys       func(ctx context.Context) (*jose.ZitadelKeySet, error)
	dialect    dialect.ZitadelDialect
	algorithms jose.ZitadelStandardAlgorithms
	clock      func() time.Time
	leeway     time.Duration
}

// NewLocalVerifier needs the keys, the dialect and the clock. The leeway is one
// minute.
func NewLocalVerifier(keys *jose.ZitadelKeySet, d dialect.ZitadelDialect, clock func() time.Time) *ZitadelLocalVerifier {
	return NewLocalVerifierFrom(func(context.Context) (*jose.ZitadelKeySet, error) { return keys, nil },
		d, jose.StandardAlgorithms(), clock, time.Minute)
}

// NewLocalVerifierFrom gets the key set at the first use.
func NewLocalVerifierFrom(keys func(context.Context) (*jose.ZitadelKeySet, error), d dialect.ZitadelDialect,
	algorithms jose.ZitadelStandardAlgorithms, clock func() time.Time, leeway time.Duration) *ZitadelLocalVerifier {
	return &ZitadelLocalVerifier{keys: keys, dialect: d, algorithms: algorithms, clock: clock, leeway: leeway}
}

// accessType reports whether the header and claims are those of an access
// token. ZITADEL v4 writes the type JWT, so an ID or logout token is told apart
// by its claims.
func accessType(token jose.ZitadelJWT, want string) bool {
	typ := strings.TrimPrefix(strings.ToLower(token.Header.String("typ")), "application/")
	if want != "" {
		return typ == strings.TrimPrefix(strings.ToLower(want), "application/")
	}
	if typ == "at+jwt" {
		return true
	}
	if typ != "jwt" && typ != "" {
		return false
	}
	for _, name := range []string{"nonce", "at_hash", "sid", "azp", "events"} {
		if _, ok := token.Claims[name]; ok {
			return false
		}
	}
	return token.Claims.String("jti") != ""
}

// Observed tells the observer about each check and returns the verifier.
func (v *ZitadelLocalVerifier) Observed(observer port.ZitadelObserver) *ZitadelLocalVerifier {
	v.observer = observer
	return v
}

// Verify checks the signature, the type, the issuer, the audience and the time.
func (v *ZitadelLocalVerifier) Verify(ctx context.Context, token credential.ZitadelAccessToken, want dialect.ZitadelExpectation) (principal dialect.ZitadelPrincipal, err error) {
	ctx, end := port.ZitadelServices{Observer: v.observer}.Observe(ctx, telemetry.SpanTokenVerify)
	defer func() {
		end(err, telemetry.ZitadelAttribute{Key: telemetry.AttributeTokenKind, Value: string(principal.Kind())})
	}()
	var none dialect.ZitadelPrincipal
	if err := want.Validate(); err != nil {
		return none, err
	}
	parsed, err := jose.Parse(token.Reveal())
	if err != nil {
		return none, err
	}
	if !accessType(parsed, want.TokenType) {
		return none, invalid()
	}
	keys, err := v.keys(ctx)
	if err != nil {
		return none, err
	}
	found, err := keys.Keys(ctx, identifier.ZitadelKeyID(parsed.Header.String("kid")), parsed.Header.String("alg"))
	if err != nil {
		return none, err
	}
	if !slices.ContainsFunc(found, func(k jose.ZitadelPublicKey) bool { return parsed.Verify(k, v.algorithms) == nil }) {
		return none, invalid()
	}
	if err := want.Match(parsed.Claims); err != nil {
		return none, err
	}
	if err := parsed.Claims.CheckTime(v.clock(), v.leeway); err != nil {
		return none, err
	}
	return v.dialect.Principal(parsed.Claims, token)
}

// ZitadelRemoteVerifier asks ZITADEL about a token (RFC 7662).
type ZitadelRemoteVerifier struct {
	client   *grant.ZitadelTokenClient
	dialect  dialect.ZitadelDialect
	services port.ZitadelServices
	cacheFor time.Duration
	leeway   time.Duration
}

// NewRemoteVerifier needs the token client. With cacheFor above zero an answer
// is used again for that long, so a revoked token stays valid that long.
func NewRemoteVerifier(client *grant.ZitadelTokenClient, d dialect.ZitadelDialect, services port.ZitadelServices, cacheFor, leeway time.Duration) *ZitadelRemoteVerifier {
	return &ZitadelRemoteVerifier{client: client, dialect: d, services: services, cacheFor: cacheFor, leeway: leeway}
}

// Verify asks the introspection endpoint. The token type of the expectation is
// not checked, because the answer of the server has none.
func (v *ZitadelRemoteVerifier) Verify(ctx context.Context, token credential.ZitadelAccessToken, want dialect.ZitadelExpectation) (principal dialect.ZitadelPrincipal, err error) {
	if err := want.Validate(); err != nil {
		return principal, err
	}
	ctx, end := v.services.Observe(ctx, telemetry.SpanTokenIntrospect)
	status := 0
	defer func() {
		var attributes []telemetry.ZitadelAttribute
		if status != 0 {
			attributes = append(attributes, telemetry.ZitadelAttribute{Key: telemetry.AttributeStatusCode, Value: status})
		}
		end(err, attributes...)
	}()
	claims, err := v.claims(ctx, token, &status)
	if err != nil {
		return principal, err
	}
	// A refresh token is for the token endpoint only, never for an API.
	if kind, _ := claims["token_type"].(string); strings.EqualFold(kind, "refresh_token") {
		return principal, failure.New(failure.CodeTokenInvalid)
	}
	// The answer must name its issuer and expiry, as a signed token does.
	if err := want.Match(claims); err != nil {
		return principal, err
	}
	if err := claims.CheckTime(v.services.Clock(), v.leeway); err != nil {
		return principal, err
	}
	return v.dialect.Principal(claims, token)
}

// claims returns the answer about the token. status is set when the server was
// asked.
func (v *ZitadelRemoteVerifier) claims(ctx context.Context, token credential.ZitadelAccessToken, status *int) (jose.ZitadelClaims, error) {
	sum := sha256.Sum256([]byte(token.Reveal()))
	key := "zitadel:introspection:" + base64.RawURLEncoding.EncodeToString(sum[:])
	var claims jose.ZitadelClaims
	if v.cacheFor > 0 {
		if value, ok, err := v.services.Cache.Get(ctx, key); err == nil && ok && json.Unmarshal(value, &claims) == nil {
			return claims, nil
		}
	}
	res, err := v.client.Post(ctx, func(m metadata.ZitadelServerMetadata) *url.URL { return m.IntrospectionEndpoint },
		url.Values{"token": {token.Reveal()}, "token_type_hint": {"access_token"}})
	if err != nil {
		return nil, err
	}
	*status = res.Status
	if res.Status != http.StatusOK {
		return nil, wire.Refused(res)
	}
	claims = nil
	if err := wire.JSON(res, &claims); err != nil {
		return nil, err
	}
	if active, _ := claims["active"].(bool); !active {
		return nil, invalid()
	}
	if v.cacheFor > 0 {
		ttl := v.cacheFor
		if expires, ok := claims.Time("exp"); ok {
			ttl = min(ttl, expires.Sub(v.services.Clock()))
		}
		if raw, err := json.Marshal(claims); err == nil && ttl > 0 {
			if err := v.services.Cache.Put(ctx, key, raw, ttl); err != nil {
				v.services.Logger.WarnContext(ctx, "introspection answer was not cached", "code", failure.CodeOf(err))
			}
		}
	}
	return claims, nil
}

var (
	_ dialect.ZitadelTokenVerifier = (*ZitadelLocalVerifier)(nil)
	_ dialect.ZitadelTokenVerifier = (*ZitadelRemoteVerifier)(nil)
)
