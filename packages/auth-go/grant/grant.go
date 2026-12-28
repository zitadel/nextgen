// Package grant gets tokens from the token endpoint.
package grant

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/telemetry"
)

// ZitadelGrant is one way to get a token.
type ZitadelGrant interface {
	Parameters(ctx context.Context) (url.Values, error)
}

// ZitadelTokenSet holds the tokens of one answer.
type ZitadelTokenSet struct {
	AccessToken  credential.ZitadelAccessToken
	ExpiresAt    time.Time
	RefreshToken credential.ZitadelRefreshToken
	IDToken      credential.ZitadelIDToken
	Scopes       []identifier.ZitadelScope
}

func scopeValue(scopes []identifier.ZitadelScope) string {
	return strings.Join(ids.Strings(scopes), " ")
}

func setIf(v url.Values, name, value string) {
	if value != "" {
		v.Set(name, value)
	}
}

// ZitadelCodeGrant exchanges an authorization code (RFC 6749).
type ZitadelCodeGrant struct {
	Code        string
	RedirectURL string
	Verifier    string
	// Resources are the APIs of the login, one "resource" value each (RFC 8707).
	Resources []identifier.ZitadelResourceURL
}

// Parameters returns the form of the grant.
func (g ZitadelCodeGrant) Parameters(context.Context) (url.Values, error) {
	v := url.Values{"grant_type": {"authorization_code"}, "code": {g.Code}, "redirect_uri": {g.RedirectURL}}
	setIf(v, "code_verifier", g.Verifier)
	for _, resource := range g.Resources {
		v.Add("resource", string(resource))
	}
	return v, nil
}

// ZitadelRefreshGrant renews with a refresh token.
type ZitadelRefreshGrant struct {
	RefreshToken credential.ZitadelRefreshToken
	Scopes       []identifier.ZitadelScope
	Resource     identifier.ZitadelResourceURL
}

// Parameters returns the form of the grant.
func (g ZitadelRefreshGrant) Parameters(context.Context) (url.Values, error) {
	if g.RefreshToken.IsZero() {
		return nil, failure.New(failure.CodeLoginRequired)
	}
	v := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {g.RefreshToken.Reveal()}}
	setIf(v, "scope", scopeValue(g.Scopes))
	setIf(v, "resource", string(g.Resource))
	return v, nil
}

// ZitadelServiceGrant is the client credentials grant.
type ZitadelServiceGrant struct {
	Scopes   []identifier.ZitadelScope
	Resource identifier.ZitadelResourceURL
}

// Parameters returns the form of the grant.
func (g ZitadelServiceGrant) Parameters(context.Context) (url.Values, error) {
	v := url.Values{"grant_type": {"client_credentials"}}
	setIf(v, "scope", scopeValue(g.Scopes))
	setIf(v, "resource", string(g.Resource))
	return v, nil
}

// ZitadelAssertionGrant is the JWT bearer grant (RFC 7523), such as with the
// key of a service account.
type ZitadelAssertionGrant struct {
	Signer   jose.ZitadelSigner
	Subject  identifier.ZitadelUserID
	Audience identifier.ZitadelIssuer
	Scopes   []identifier.ZitadelScope
	Resource identifier.ZitadelResourceURL
	Clock    func() time.Time
}

// Parameters signs a fresh assertion.
func (g ZitadelAssertionGrant) Parameters(ctx context.Context) (url.Values, error) {
	if g.Signer == nil || g.Subject == "" {
		return nil, fail.ConfigInvalid("assertion")
	}
	now := time.Now
	if g.Clock != nil {
		now = g.Clock
	}
	at := now()
	assertion, err := jose.Sign(ctx, g.Signer, nil, map[string]any{
		"iss": g.Subject, "sub": g.Subject, "aud": g.Audience, "jti": rand.Text(),
		"iat": at.Unix(), "exp": at.Add(time.Minute).Unix(),
	})
	if err != nil {
		return nil, err
	}
	v := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	setIf(v, "scope", scopeValue(g.Scopes))
	setIf(v, "resource", string(g.Resource))
	return v, nil
}

// MetadataSource returns the metadata of the login server.
type MetadataSource func(ctx context.Context) (metadata.ZitadelServerMetadata, error)

// ZitadelTokenClient sends requests with the proof of the application.
type ZitadelTokenClient struct {
	services   port.ZitadelServices
	metadata   MetadataSource
	credential credential.ZitadelCredential
	clientID   identifier.ZitadelClientID

	dpop *proof.ZitadelDPoPSender
	// nonces holds the last DPoP-Nonce of each endpoint.
	nonces *sync.Map
}

// NewTokenClient needs all its helpers.
func NewTokenClient(services port.ZitadelServices, source MetadataSource, c credential.ZitadelCredential, clientID identifier.ZitadelClientID) *ZitadelTokenClient {
	return &ZitadelTokenClient{services: services, metadata: source, credential: c, clientID: clientID}
}

// WithCredential returns a client that proves itself in another way.
func (t *ZitadelTokenClient) WithCredential(c credential.ZitadelCredential, clientID identifier.ZitadelClientID) *ZitadelTokenClient {
	out := NewTokenClient(t.services, t.metadata, c, clientID)
	out.dpop, out.nonces = t.dpop, t.nonces
	return out
}

// WithDPoP returns a client that binds its tokens to the key of the sender
// (RFC 9449).
func (t *ZitadelTokenClient) WithDPoP(sender *proof.ZitadelDPoPSender) *ZitadelTokenClient {
	out := *t
	out.dpop, out.nonces = sender, &sync.Map{}
	return &out
}

// Metadata returns the metadata that the client uses.
func (t *ZitadelTokenClient) Metadata(ctx context.Context) (metadata.ZitadelServerMetadata, error) {
	return t.metadata(ctx)
}

// Introspect asks the introspection endpoint of the login server about an
// access token. status is the status of the answer, and zero when the server was
// not asked.
func (t *ZitadelTokenClient) Introspect(ctx context.Context, token credential.ZitadelAccessToken) (claims jose.ZitadelClaims, status int, err error) {
	res, err := t.post(ctx, func(m metadata.ZitadelServerMetadata) *url.URL { return m.IntrospectionEndpoint },
		url.Values{"token": {token.Reveal()}, "token_type_hint": {"access_token"}}, nil)
	if err != nil {
		return nil, 0, err
	}
	if res.Status != http.StatusOK {
		return nil, res.Status, wire.Refused(res)
	}
	if err := wire.JSON(res, &claims); err != nil {
		return nil, res.Status, err
	}
	return claims, res.Status, nil
}

// post sends the form. With DPoP, a server that asks for its nonce gets the
// request once more, with the parameters of again, or with the same form when
// again is nil.
func (t *ZitadelTokenClient) post(ctx context.Context, endpoint func(metadata.ZitadelServerMetadata) *url.URL, form url.Values,
	again func(context.Context) (url.Values, error)) (wire.Response, error) {
	server, err := t.metadata(ctx)
	if err != nil {
		return wire.Response{}, err
	}
	address := endpoint(server)
	if address == nil {
		return wire.Response{}, failure.New(failure.CodeServerRefused)
	}
	before := t.nonce(address)
	res, err := t.attempt(ctx, server, address, form)
	if err != nil || res.Status == http.StatusOK || t.nonce(address) == before ||
		wire.Refused(res).ServerError != "use_dpop_nonce" {
		return res, err
	}
	if again != nil {
		if form, err = again(ctx); err != nil {
			return wire.Response{}, err
		}
	}
	return t.attempt(ctx, server, address, form)
}

// nonce is the last DPoP-Nonce of an endpoint, and empty without DPoP.
func (t *ZitadelTokenClient) nonce(address *url.URL) string {
	if t.dpop == nil {
		return ""
	}
	nonce, _ := t.nonces.Load(address.String())
	value, _ := nonce.(string)
	return value
}

// attempt sends the form once, with new client authentication and, with DPoP, a
// new proof.
func (t *ZitadelTokenClient) attempt(ctx context.Context, server metadata.ZitadelServerMetadata, address *url.URL,
	form url.Values) (wire.Response, error) {
	r, err := t.credential.Authenticate(ctx, credential.ZitadelTokenRequest{
		Endpoint: address, Issuer: server.Issuer, ClientID: t.clientID, Form: form, Now: t.services.Clock(),
	}.Clone())
	if err != nil {
		if failure.CodeOf(err) == "" {
			err = failure.New(failure.CodeCredentialFailed, failure.Cause(err))
		}
		return wire.Response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address.String(), strings.NewReader(r.Form.Encode()))
	if err != nil {
		return wire.Response{}, fail.ConfigInvalid("endpoint", failure.Cause(err))
	}
	req.Header = r.Header.Clone()
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if t.dpop != nil {
		if req, err = t.dpop.Prove(req, nil, t.nonce(address)); err != nil {
			return wire.Response{}, err
		}
	}
	res, err := wire.Do(ctx, t.services.HTTPClient, t.services.Timeout, req)
	if next := res.Header.Get("DPoP-Nonce"); t.dpop != nil && next != "" {
		t.nonces.Store(address.String(), next)
	}
	return res, err
}

// token sends a grant to the token endpoint. With DPoP, a retry builds fresh
// parameters.
func (t *ZitadelTokenClient) token(ctx context.Context, g ZitadelGrant, form url.Values) (wire.Response, error) {
	if t.dpop != nil {
		server, err := t.metadata(ctx)
		if err != nil {
			return wire.Response{}, err
		}
		// A server without DPoP would give a bearer token.
		if !slices.Contains(server.DPoPSigningAlgValues, t.dpop.Algorithm()) {
			return wire.Response{}, failure.New(failure.CodeServerRefused, failure.Standard("RFC 9449"))
		}
	}
	endpoint := func(m metadata.ZitadelServerMetadata) *url.URL { return m.TokenEndpoint }
	return t.post(ctx, endpoint, form, g.Parameters)
}

// Send gets the tokens of a grant.
func (t *ZitadelTokenClient) Send(ctx context.Context, g ZitadelGrant) (set ZitadelTokenSet, err error) {
	if t.clientID == "" {
		return set, failure.New(failure.CodeConfigInvalid, failure.Field("clientId"))
	}
	ctx, end := observe.Start(ctx, t.services.Observer, telemetry.SpanTokenRequest)
	var grantType string
	defer func() {
		attributes := []telemetry.ZitadelAttribute{{Key: telemetry.AttributeGrantType, Value: grantType}}
		if e, ok := errors.AsType[*failure.ZitadelAuthError](err); ok && e.ServerError != "" {
			attributes = append(attributes, telemetry.ZitadelAttribute{Key: telemetry.AttributeServerError, Value: serverError(e.ServerError)})
		}
		end(err, attributes...)
	}()
	form, err := g.Parameters(ctx)
	if err != nil {
		return set, err
	}
	grantType = form.Get("grant_type")
	res, err := t.token(ctx, g, form)
	if err != nil {
		return set, err
	}
	var answer struct {
		AccessToken  string   `json:"access_token"`
		TokenType    string   `json:"token_type"`
		ExpiresIn    lifetime `json:"expires_in"`
		RefreshToken string   `json:"refresh_token"`
		IDToken      string   `json:"id_token"`
		Scope        string   `json:"scope"`
	}
	if err := wire.JSON(res, &answer); err != nil {
		return set, err
	}
	want := "Bearer"
	if t.dpop != nil {
		want = "DPoP"
	}
	if answer.AccessToken == "" || !strings.EqualFold(answer.TokenType, want) {
		// A bearer token is never used in the place of a bound one.
		if t.dpop != nil {
			return set, failure.New(failure.CodeProofInvalid, failure.Standard("RFC 9449"))
		}
		return set, failure.New(failure.CodeTokenInvalid)
	}
	set.AccessToken, _ = credential.NewAccessToken(answer.AccessToken)
	if answer.RefreshToken != "" {
		set.RefreshToken, _ = credential.NewRefreshToken(answer.RefreshToken)
	}
	if answer.IDToken != "" {
		set.IDToken, _ = credential.NewIDToken(answer.IDToken)
	}
	if answer.ExpiresIn.named {
		set.ExpiresAt = t.services.Clock().Add(time.Duration(answer.ExpiresIn.seconds * float64(time.Second)))
	}
	set.Scopes = ids.From[identifier.ZitadelScope](strings.Fields(answer.Scope))
	return set, nil
}

// lifetime is the "expires_in" of an answer in seconds. Some servers send it as
// a string. A value that is no number names no lifetime.
type lifetime struct {
	seconds float64
	named   bool
}

// UnmarshalJSON reads the value as the number that JavaScript makes of it.
func (l *lifetime) UnmarshalJSON(data []byte) error {
	text := string(data)
	switch quoted := ""; {
	case text == "null" || text == "false":
		text = "0"
	case text == "true":
		text = "1"
	case json.Unmarshal(data, &quoted) == nil:
		if text = strings.TrimSpace(quoted); text == "" {
			text = "0"
		}
	}
	if seconds, err := strconv.ParseFloat(text, 64); err == nil && !math.IsNaN(seconds) && !math.IsInf(seconds, 0) {
		*l = lifetime{seconds: seconds, named: true}
	}
	return nil
}

// ZitadelRevocation cancels a token (RFC 7009).
type ZitadelRevocation struct{ client *ZitadelTokenClient }

// NewRevocation needs the token client.
func NewRevocation(client *ZitadelTokenClient) ZitadelRevocation {
	return ZitadelRevocation{client: client}
}

// Revoke cancels an access or refresh token. A second call succeeds.
func (r ZitadelRevocation) Revoke(ctx context.Context, token interface{ Reveal() string }) error {
	res, err := r.client.post(ctx, func(m metadata.ZitadelServerMetadata) *url.URL { return m.RevocationEndpoint },
		url.Values{"token": {token.Reveal()}}, nil)
	if err != nil {
		return err
	}
	if res.Status != http.StatusOK {
		return wire.Refused(res)
	}
	return nil
}

// reuse is how long a renewed token set serves callers with the old refresh
// token.
const reuse = time.Minute

const renewPurpose = "renewal"

// ZitadelTokenRenewer renews a refresh token once, also for parallel callers.
type ZitadelTokenRenewer struct {
	client   *ZitadelTokenClient
	sealer   credential.ZitadelSealer
	cache    port.ZitadelCache
	locker   port.ZitadelLocker
	services port.ZitadelServices
}

// NewTokenRenewer needs all its helpers.
func NewTokenRenewer(client *ZitadelTokenClient, sealer credential.ZitadelSealer, services port.ZitadelServices) *ZitadelTokenRenewer {
	return &ZitadelTokenRenewer{client: client, sealer: sealer, cache: services.Cache, locker: services.Locker, services: services}
}

type cachedSet struct {
	AccessToken string
	ExpiresAt   time.Time
	IDToken     string
	Scopes      []identifier.ZitadelScope
}

// renewal is what one refresh token was spent for: the next refresh token and
// the tokens of each API.
type renewal struct {
	RefreshToken string
	Sets         map[identifier.ZitadelResourceURL]cachedSet
}

func (r renewal) set(resource identifier.ZitadelResourceURL) (ZitadelTokenSet, bool) {
	c, ok := r.Sets[resource]
	if !ok {
		return ZitadelTokenSet{}, false
	}
	set := ZitadelTokenSet{ExpiresAt: c.ExpiresAt, Scopes: c.Scopes}
	set.AccessToken, _ = credential.NewAccessToken(c.AccessToken)
	set.RefreshToken, _ = credential.NewRefreshToken(r.RefreshToken)
	set.IDToken, _ = credential.NewIDToken(c.IDToken)
	return set, true
}

// Renew returns the new token set for a refresh grant. Callers with the same
// refresh token wait for each other, also for different APIs, because a refresh
// token is used once. A refusal of the server gives renewal_refused. The renewal
// finishes when the caller stops waiting.
func (r *ZitadelTokenRenewer) Renew(ctx context.Context, g ZitadelRefreshGrant) (set ZitadelTokenSet, err error) {
	ctx, end := observe.Start(ctx, r.services.Observer, telemetry.SpanSessionRenew)
	defer func() {
		result := "renewed"
		switch {
		case errors.Is(err, failure.CodeRenewalRefused):
			result = "refused"
		case err != nil:
			result = "temporary_failure"
		}
		end(err, telemetry.ZitadelAttribute{Key: telemetry.AttributeRenewalResult, Value: result})
	}()
	sum := sha256.Sum256([]byte(g.RefreshToken.Reveal()))
	key := "zitadel:renewal:" + base64.RawURLEncoding.EncodeToString(sum[:])
	if found, ok := r.lookup(ctx, key).set(g.Resource); ok {
		return found, nil
	}
	err = r.locker.WithLock(ctx, key, 2*r.services.Timeout, func(ctx context.Context) error {
		entry := r.lookup(ctx, key)
		if found, ok := entry.set(g.Resource); ok {
			set = found
			return nil
		}
		ctx = context.WithoutCancel(ctx)
		next := g
		if entry.RefreshToken != "" {
			next.RefreshToken, _ = credential.NewRefreshToken(entry.RefreshToken)
		}
		renewed, err := r.client.Send(ctx, next)
		if e, ok := errors.AsType[*failure.ZitadelAuthError](err); ok && e.Code == failure.CodeServerRefused &&
			(e.ServerError == "invalid_grant" || e.ServerError == "invalid_request") {
			return failure.New(failure.CodeRenewalRefused, failure.Server(e.ServerError, e.ServerDescription))
		}
		if err != nil {
			return err
		}
		if renewed.RefreshToken.IsZero() {
			renewed.RefreshToken = next.RefreshToken
		}
		set = renewed
		entry.RefreshToken = renewed.RefreshToken.Reveal()
		if entry.Sets == nil {
			entry.Sets = map[identifier.ZitadelResourceURL]cachedSet{}
		}
		entry.Sets[g.Resource] = cachedSet{renewed.AccessToken.Reveal(), renewed.ExpiresAt, renewed.IDToken.Reveal(), renewed.Scopes}
		r.store(ctx, key, entry)
		return nil
	})
	return set, err
}

func (r *ZitadelTokenRenewer) store(ctx context.Context, key string, entry renewal) {
	raw, err := json.Marshal(entry)
	if err == nil {
		var sealed string
		if sealed, err = r.sealer.Seal(renewPurpose, raw); err == nil {
			err = r.cache.Put(ctx, key, []byte(sealed), reuse)
		}
	}
	if err != nil {
		r.services.Logger.WarnContext(ctx, "renewed tokens were not cached", "code", failure.CodeOf(err))
	}
}

func (r *ZitadelTokenRenewer) lookup(ctx context.Context, key string) renewal {
	var entry renewal
	value, ok, err := r.cache.Get(ctx, key)
	if err != nil || !ok {
		return renewal{}
	}
	raw, err := r.sealer.Open(renewPurpose, string(value))
	if err != nil || json.Unmarshal(raw, &entry) != nil {
		return renewal{}
	}
	return entry
}

var (
	_ ZitadelGrant = ZitadelCodeGrant{}
	_ ZitadelGrant = ZitadelRefreshGrant{}
	_ ZitadelGrant = ZitadelServiceGrant{}
	_ ZitadelGrant = ZitadelAssertionGrant{}
)

// serverError keeps a registered error code of OAuth and hides any other text of
// the server.
func serverError(code string) string {
	switch code {
	case "invalid_request", "invalid_client", "invalid_grant", "unauthorized_client",
		"unsupported_grant_type", "invalid_scope", "invalid_target", "server_error", "temporarily_unavailable":
		return code
	}
	return "other"
}
