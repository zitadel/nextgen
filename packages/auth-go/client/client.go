package client

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
)

const (
	protectedPrefix = "/.well-known/oauth-protected-resource"
	attemptLife     = 10 * time.Minute
	recordLife      = 30 * 24 * time.Hour
	answerLimit     = 1 << 20
	purpose         = "mcp-client"
)

type clientOptions struct {
	registrations []ZitadelRegistration
	store         ZitadelTokenStore
	redirect      string
	scopes        []identifier.ZitadelScope
	// serverScopes are the scopes that a server may ask for. Nil means every
	// scope that ZITADEL does not reserve.
	serverScopes []identifier.ZitadelScope
	issuers      []identifier.ZitadelIssuer
	maxStepUps   int
	appServers   []string
}

// ZitadelClientOption changes an MCP client.
type ZitadelClientOption func(*clientOptions)

// WithRegistrations replaces the default registration. They are tried in order.
func WithRegistrations(r ...ZitadelRegistration) ZitadelClientOption {
	return func(o *clientOptions) { o.registrations = slices.Clone(r) }
}

// WithAppClientServers lists the origins of the MCP servers, such as
// https://mcp.example.com, that the client ID and credential of the application
// may be used for. Without it the default registration applies to no server.
// Registrations of WithRegistrations are not limited by it.
func WithAppClientServers(origins ...string) ZitadelClientOption {
	return func(o *clientOptions) { o.appServers = slices.Clone(origins) }
}

// WithStore replaces the memory store. Another store needs secrets in the
// configuration.
func WithStore(s ZitadelTokenStore) ZitadelClientOption {
	return func(o *clientOptions) { o.store = s }
}

// WithRedirectURL replaces the callback address of Setup.
func WithRedirectURL(address string) ZitadelClientOption {
	return func(o *clientOptions) { o.redirect = address }
}

// WithLoginScopes asks for further scopes at every login.
func WithLoginScopes(scopes ...identifier.ZitadelScope) ZitadelClientOption {
	return func(o *clientOptions) { o.scopes = slices.Clone(scopes) }
}

// WithServerScopes sets the scopes that an MCP server may ask for, in its
// discovery document or in a challenge. Without it a server may ask for every
// scope except the reserved urn:zitadel:, team: and idp: scopes, which give
// access to ZITADEL and to other projects, or choose the team and the login. With it, only the listed scopes are taken from a
// server, and a listed reserved scope is taken too. It does not limit the scopes
// of WithLoginScopes.
func WithServerScopes(scopes ...identifier.ZitadelScope) ZitadelClientOption {
	// An empty list allows none, and is not the same as no list.
	return func(o *clientOptions) { o.serverScopes = append([]identifier.ZitadelScope{}, scopes...) }
}

// WithAllowedIssuers limits the login servers.
func WithAllowedIssuers(issuers ...identifier.ZitadelIssuer) ZitadelClientOption {
	// An empty list allows none, and is not the same as no list.
	return func(o *clientOptions) { o.issuers = append([]identifier.ZitadelIssuer{}, issuers...) }
}

// WithMaxStepUps limits how often one connection asks for a new login because
// of a missing scope or a weak login. The default is two.
func WithMaxStepUps(n int) ZitadelClientOption {
	return func(o *clientOptions) { o.maxStepUps = n }
}

// ZitadelMCPClient logs users in at MCP servers that are not known in advance.
type ZitadelMCPClient struct {
	auth    *auth.ZitadelAuth
	options clientOptions
	http    *http.Client
	sealer  credential.ZitadelSealer
	// app is the default registration, only for the servers of appOrigins.
	app        ZitadelRegistration
	appOrigins []string
}

// guardedTransport refuses every address that is not public, unless Setup
// allows it. The check runs on the resolved address at the time of the dial, so
// a name that changes cannot pass it.
func guardedTransport(allowed []netip.Prefix) *http.Transport {
	dialer := &net.Dialer{Timeout: port.DefaultTimeout, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			return err
		}
		ip = ip.Unmap()
		if slices.ContainsFunc(allowed, func(p netip.Prefix) bool { return p.Contains(ip) }) {
			return nil
		}
		if !public(ip) {
			return errors.New("the address is not public")
		}
		return nil
	}}
	// No proxy: a proxy would resolve the name itself and pass the check.
	return &http.Transport{DialContext: dialer.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: port.DefaultTimeout}
}

// special are the IPv4 ranges that are not the public internet, from the
// registry of IANA, and the parts of 2000::/3 that are not: protocol
// assignments with Teredo, documentation and 6to4.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("224.0.0.0/3"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

// Only this part of IPv6 is the public internet.
var global = netip.MustParsePrefix("2000::/3")

// public reports an address of the public internet. It takes an unmapped one.
func public(ip netip.Addr) bool {
	return (ip.Is4() || global.Contains(ip)) && !slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// NewClient returns a client. It makes no network call.
func NewClient(a *auth.ZitadelAuth, opts ...ZitadelClientOption) (*ZitadelMCPClient, error) {
	if a == nil {
		return nil, fail.ConfigInvalid("auth")
	}
	o := clientOptions{redirect: a.Config().RedirectURL, maxStepUps: 2}
	for _, f := range opts {
		f(&o)
	}
	if o.redirect != "" {
		u, err := url.Parse(o.redirect)
		if err != nil || !secureAddress(u) {
			return nil, fail.ConfigInvalid("redirectUrl")
		}
	}
	var origins []string
	for _, entry := range o.appServers {
		u, ok := listedOrigin(entry)
		if !ok {
			return nil, fail.ConfigInvalid("appClientServers")
		}
		origins = append(origins, origin(u))
	}
	// The key of this process cannot open what a store of the caller kept before,
	// so such a store needs secrets.
	if _, own := o.store.(*ZitadelMemoryTokenStore); o.store != nil && !own && len(a.Config().Secrets) == 0 {
		return nil, fail.ConfigInvalid("secrets")
	}
	if o.store == nil {
		o.store = NewMemoryTokenStore()
		bridge.Internals(a).Services.Logger.Warn("the MCP client keeps tokens in memory, so they are lost on restart")
	}
	var app ZitadelRegistration
	if len(o.registrations) == 0 && a.Config().ClientID != "" {
		c := bridge.Internals(a).Credential
		fixed, err := NewFixedRegistration(a.Config().Issuer, a.Config().ClientID, c)
		if err != nil {
			return nil, err
		}
		app = fixed
	}
	client := &ZitadelMCPClient{auth: a, options: o, app: app, appOrigins: origins, http: &http.Client{
		Transport:     guardedTransport(bridge.Internals(a).PrivateHosts),
		Timeout:       bridge.Internals(a).Services.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	// Without secrets the stored values are sealed with a key of this process.
	secrets := a.Config().Secrets
	if len(secrets) == 0 {
		secret, err := credential.NewSecret(random())
		if err != nil {
			return nil, err
		}
		secrets = []credential.ZitadelSecret{secret}
	}
	sealer, err := credential.NewSealer(secrets)
	if err != nil {
		return nil, err
	}
	client.sealer = sealer
	return client, nil
}

func secureAddress(u *url.URL) bool {
	if u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return u.Scheme == "http" && (u.Hostname() == "localhost" || (err == nil && ip.IsLoopback()))
}

// listedOrigin reads an entry of WithAppClientServers: an https origin, or an
// http origin of this machine, and nothing more.
func listedOrigin(entry string) (*url.URL, bool) {
	u, err := url.Parse(entry)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") ||
		u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(entry, "#*") {
		return nil, false
	}
	local := slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, strings.ToLower(u.Hostname()))
	return u, u.Scheme == "https" || (u.Scheme == "http" && local)
}

// origin is the scheme, host and effective port of an address.
func origin(u *url.URL) string {
	scheme, port := strings.ToLower(u.Scheme), u.Port()
	if port == "" {
		port = "443"
		if scheme == "http" {
			port = "80"
		}
	}
	return scheme + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

func canonical(server string) (*url.URL, error) {
	u, err := url.Parse(server)
	if err != nil || !secureAddress(u) {
		return nil, fail.ConfigInvalid("server")
	}
	u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	u.Path, u.RawPath = strings.TrimSuffix(u.Path, "/"), ""
	return u, nil
}

func key(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "zitadel:mcp:" + hex.EncodeToString(sum[:])
}

// record is what the client keeps for one owner and server, and for one login
// attempt.
type record struct {
	Owner    string   `json:"owner"`
	Server   string   `json:"server"`
	Issuer   string   `json:"issuer"`
	ClientID string   `json:"clientId"`
	Scopes   []string `json:"scopes,omitempty"`
	Verifier string   `json:"verifier,omitempty"`
	Access   string   `json:"access,omitempty"`
	Refresh  string   `json:"refresh,omitempty"`
	Expires  int64    `json:"expires,omitempty"`
	StepUps  int      `json:"stepUps,omitempty"`
}

func (c *ZitadelMCPClient) save(ctx context.Context, name string, r record, life time.Duration) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	sealed, err := c.sealer.Seal(purpose, raw)
	if err != nil {
		return err
	}
	if memory, ok := c.options.store.(*ZitadelMemoryTokenStore); ok {
		memory.insert(r.Owner, name, []byte(sealed), life)
		return nil
	}
	return c.options.store.Put(ctx, name, []byte(sealed), life)
}

func (c *ZitadelMCPClient) open(raw []byte, found bool, err error) (record, bool, error) {
	var r record
	if err != nil || !found {
		return r, false, err
	}
	if raw, err = c.sealer.Open(purpose, string(raw)); err != nil {
		return r, false, nil
	}
	return r, json.Unmarshal(raw, &r) == nil, nil
}

func (c *ZitadelMCPClient) load(ctx context.Context, name string) (record, bool, error) {
	return c.open(c.options.store.Get(ctx, name))
}

// locked makes one change at a time of the stored token of an owner and server.
func (c *ZitadelMCPClient) locked(ctx context.Context, name string, work func(context.Context) error) error {
	services := bridge.Internals(c.auth).Services
	return services.Locker.WithLock(ctx, name, services.Timeout*3, work)
}

// count changes the number of new logins, and nothing else of the stored token.
func (c *ZitadelMCPClient) count(ctx context.Context, name string, stepUps int) error {
	return c.locked(ctx, name, func(ctx context.Context) error {
		r, found, err := c.load(ctx, name)
		if err != nil || !found {
			return err
		}
		r.StepUps = stepUps
		return c.save(ctx, name, r, recordLife)
	})
}

// fetch reads a JSON document that a remote server wrote.
func (c *ZitadelMCPClient) fetch(ctx context.Context, address string, withBody bool) (int, http.Header, []byte, error) {
	if u, err := url.Parse(address); err != nil || !secureAddress(u) {
		return 0, nil, nil, failure.New(failure.CodeServerRefused)
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	r.Header.Set("Accept", "application/json, text/event-stream")
	res, err := c.http.Do(r)
	if err != nil {
		return 0, nil, nil, failure.New(failure.CodeServerRefused, failure.Cause(err))
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK || !withBody {
		return res.StatusCode, res.Header, nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, answerLimit))
	return res.StatusCode, res.Header, body, err
}

// reserved start the scopes with a meaning of ZITADEL: the urn scopes of v4, and
// the team and identity provider scopes of v5.
var reserved = []string{"urn:zitadel:", "team:", "idp:"}

// fromServer keeps the scopes that a server may ask for. One entry of a server
// can hold several scopes, because a space separates them in the request.
func (c *ZitadelMCPClient) fromServer(entries []string) []string {
	var out []string
	for _, entry := range entries {
		for scope := range strings.FieldsSeq(entry) {
			allowed := !slices.ContainsFunc(reserved, func(start string) bool {
				return strings.HasPrefix(strings.ToLower(scope), start)
			})
			if c.options.serverScopes != nil {
				allowed = slices.Contains(c.options.serverScopes, identifier.ZitadelScope(scope))
			}
			if allowed {
				out = append(out, scope)
			}
		}
	}
	return out
}

// discover finds the login server of an MCP server (RFC 9728, RFC 8414).
func (c *ZitadelMCPClient) discover(ctx context.Context, server *url.URL) (metadata.ZitadelServerMetadata, []string, error) {
	var none metadata.ZitadelServerMetadata
	refused := failure.New(failure.CodeServerRefused)
	_, header, _, err := c.fetch(ctx, server.String(), false)
	if err != nil {
		return none, nil, err
	}
	challenge, _ := failure.ParseChallenge(header.Values("WWW-Authenticate"))
	origin := server.Scheme + "://" + server.Host
	type lookup struct{ address, resource string }
	lookups := []lookup{{origin + protectedPrefix + server.Path, server.String()}, {origin + protectedPrefix, origin}}
	if challenge.ResourceMetadata != "" {
		lookups = []lookup{{challenge.ResourceMetadata, server.String()}}
	}
	var document struct {
		Resource string   `json:"resource"`
		Servers  []string `json:"authorization_servers"`
		Scopes   []string `json:"scopes_supported"`
	}
	found := false
	for _, l := range lookups {
		status, _, body, err := c.fetch(ctx, l.address, true)
		if err != nil {
			return none, nil, err
		}
		if status != http.StatusOK {
			continue
		}
		if json.Unmarshal(body, &document) != nil || strings.TrimSuffix(document.Resource, "/") != l.resource {
			return none, nil, refused
		}
		found = true
		break
	}
	if !found {
		return none, nil, refused
	}
	var issuer *url.URL
	var name identifier.ZitadelIssuer
	for _, s := range document.Servers {
		u, err := url.Parse(s)
		if err == nil && secureAddress(u) && (c.options.issuers == nil || slices.Contains(c.options.issuers, identifier.ZitadelIssuer(s))) {
			issuer, name = u, identifier.ZitadelIssuer(s)
			break
		}
	}
	if issuer == nil {
		return none, nil, failure.New(failure.CodeIssuerNotAllowed)
	}
	scopes := challenge.Scope
	if len(scopes) == 0 {
		scopes = document.Scopes
	}
	m, err := c.loginServer(ctx, issuer, name)
	return m, c.fromServer(scopes), err
}

func (c *ZitadelMCPClient) loginServer(ctx context.Context, issuer *url.URL, name identifier.ZitadelIssuer) (metadata.ZitadelServerMetadata, error) {
	var none metadata.ZitadelServerMetadata
	origin := issuer.Scheme + "://" + issuer.Host
	path := strings.TrimSuffix(issuer.Path, "/")
	addresses := []string{origin + "/.well-known/oauth-authorization-server" + path, origin + "/.well-known/openid-configuration" + path}
	if path != "" {
		addresses = append(addresses, origin+path+"/.well-known/openid-configuration")
	}
	for _, address := range addresses {
		status, _, body, err := c.fetch(ctx, address, true)
		if err != nil {
			return none, err
		}
		if status != http.StatusOK {
			continue
		}
		m, err := metadata.Parse(body, name)
		if err != nil {
			return none, err
		}
		if !slices.Contains(m.CodeChallengeMethods, "S256") || m.AuthorizationEndpoint == nil || m.TokenEndpoint == nil {
			return none, failure.New(failure.CodeServerRefused)
		}
		return m, nil
	}
	return none, failure.New(failure.CodeServerRefused)
}

func (c *ZitadelMCPClient) register(ctx context.Context, server *url.URL, m metadata.ZitadelServerMetadata) (ZitadelRegisteredClient, error) {
	registrations := c.options.registrations
	if c.app != nil && slices.Contains(c.appOrigins, origin(server)) {
		registrations = []ZitadelRegistration{c.app}
	}
	for _, r := range registrations {
		client, applies, err := r.Client(ctx, m)
		if err != nil || applies {
			return client, err
		}
	}
	return ZitadelRegisteredClient{}, failure.New(failure.CodeServerRefused)
}

func (c *ZitadelMCPClient) tokens(m metadata.ZitadelServerMetadata, client ZitadelRegisteredClient) *grant.ZitadelTokenClient {
	services := bridge.Internals(c.auth).Services
	services.HTTPClient = c.http
	return grant.NewTokenClient(services, func(context.Context) (metadata.ZitadelServerMetadata, error) { return m, nil },
		client.Credential, client.ClientID)
}

func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// startLogin records an attempt and returns the error that carries its address.
func (c *ZitadelMCPClient) startLogin(ctx context.Context, owner string, server *url.URL, extra []string, parameters url.Values, stepUps int) error {
	if c.options.redirect == "" {
		return fail.ConfigInvalid("redirectUrl")
	}
	m, scopes, err := c.discover(ctx, server)
	if err != nil {
		return err
	}
	client, err := c.register(ctx, server, m)
	if err != nil {
		return err
	}
	all := append(slices.Clone(scopes), extra...)
	all = append(all, ids.Strings(c.options.scopes)...)
	if slices.Contains(m.ScopesSupported, "offline_access") {
		all = append(all, "offline_access")
	}
	slices.Sort(all)
	all = slices.Compact(all)
	state, verifier := random(), random()
	attempt := record{
		Owner: owner, Server: server.String(), Issuer: string(m.Issuer), ClientID: string(client.ClientID),
		Scopes: all, Verifier: verifier, StepUps: stepUps,
	}
	if err := c.save(ctx, key("attempt", state), attempt, attemptLife); err != nil {
		return err
	}
	login := *m.AuthorizationEndpoint
	q := login.Query()
	maps.Copy(q, parameters)
	for name, value := range map[string]string{
		"response_type": "code", "client_id": string(client.ClientID), "redirect_uri": c.options.redirect,
		"state": state, "code_challenge": authorize.Challenge(verifier), "code_challenge_method": "S256",
		"resource": server.String(), "scope": strings.Join(all, " "),
	} {
		if value != "" {
			q.Set(name, value)
		}
	}
	login.RawQuery = q.Encode()
	return failure.New(failure.CodeLoginRequired, failure.LoginURL(&login))
}

// Connect returns an HTTP client for the MCP server that carries the token of
// the owner. Without a token it fails with login_required, which carries the
// login address.
func (c *ZitadelMCPClient) Connect(ctx context.Context, server, owner string) (*http.Client, error) {
	if owner == "" {
		return nil, fail.ConfigInvalid("owner")
	}
	u, err := canonical(server)
	if err != nil {
		return nil, err
	}
	stored, found, err := c.load(ctx, key("token", owner, u.String()))
	if err != nil {
		return nil, err
	}
	if !found || (stored.Refresh == "" && time.Now().Unix() >= stored.Expires) {
		return nil, c.startLogin(ctx, owner, u, nil, nil, 0)
	}
	return c.client(&transport{client: c, owner: owner, server: u}), nil
}

// Finish completes the login at the callback of the platform. The owner must be
// the one who started it.
func (c *ZitadelMCPClient) Finish(r *http.Request, owner string) (*http.Client, error) {
	ctx := r.Context()
	invalid := failure.New(failure.CodeCallbackInvalid)
	query := r.URL.Query()
	state := query.Get("state")
	if state == "" || owner == "" {
		return nil, invalid
	}
	attempt, found, err := c.open(c.options.store.Take(ctx, key("attempt", state)))
	if err != nil {
		return nil, err
	}
	if !found || attempt.Owner != owner {
		return nil, invalid
	}
	u, err := canonical(attempt.Server)
	if err != nil {
		return nil, err
	}
	issuer, err := url.Parse(attempt.Issuer)
	if err != nil {
		return nil, invalid
	}
	m, err := c.loginServer(ctx, issuer, identifier.ZitadelIssuer(attempt.Issuer))
	if err != nil {
		return nil, err
	}
	iss := query.Get("iss")
	if (iss == "" && m.IssuerInResponse) || (iss != "" && iss != attempt.Issuer) {
		return nil, failure.New(failure.CodeIssuerMismatch)
	}
	if query.Has("error") {
		return nil, failure.New(failure.CodeLoginRefused)
	}
	code := query.Get("code")
	if code == "" {
		return nil, invalid
	}
	client, err := c.register(ctx, u, m)
	if err != nil {
		return nil, err
	}
	if string(client.ClientID) != attempt.ClientID {
		return nil, invalid
	}
	set, err := c.tokens(m, client).Send(ctx, grant.ZitadelCodeGrant{
		Code: code, RedirectURL: c.options.redirect, Verifier: attempt.Verifier,
		Resources: []identifier.ZitadelResourceURL{identifier.ZitadelResourceURL(u.String())},
	})
	if err != nil {
		return nil, err
	}
	attempt.Verifier = ""
	attempt.keep(set)
	// A renewal that runs now must not replace the new login.
	name := key("token", owner, u.String())
	if err := c.locked(ctx, name, func(ctx context.Context) error {
		return c.save(ctx, name, attempt, recordLife)
	}); err != nil {
		return nil, err
	}
	return c.client(&transport{client: c, owner: owner, server: u}), nil
}

func (r *record) keep(set grant.ZitadelTokenSet) {
	r.Access = set.AccessToken.Reveal()
	if !set.RefreshToken.IsZero() {
		r.Refresh = set.RefreshToken.Reveal()
	}
	r.Expires = set.ExpiresAt.Unix()
	if set.ExpiresAt.IsZero() {
		r.Expires = time.Now().Add(time.Hour).Unix()
	}
}

// ConnectService returns a client that uses a token without a user (client
// credentials).
func (c *ZitadelMCPClient) ConnectService(ctx context.Context, server string) (*http.Client, error) {
	u, err := canonical(server)
	if err != nil {
		return nil, err
	}
	if _, _, err := c.discover(ctx, u); err != nil {
		return nil, err
	}
	return c.client(&transport{client: c, server: u, service: true}), nil
}

func (c *ZitadelMCPClient) client(t *transport) *http.Client {
	// No time limit, because a stream stays open. A redirect is never followed,
	// because it would send the body to another place.
	return &http.Client{Transport: t, CheckRedirect: stay}
}

func stay(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// transport adds the token to requests for one MCP server only.
type transport struct {
	client  *ZitadelMCPClient
	owner   string
	server  *url.URL
	service bool

	mu     sync.Mutex
	cached record
}

func (t *transport) covers(u *url.URL) bool {
	return origin(u) == origin(t.server) &&
		(u.Path == t.server.Path || strings.HasPrefix(u.Path, t.server.Path+"/")) && direct(u)
}

// direct reports a path that no server can read as another one: no dot segment
// and no encoded or back slash.
func direct(u *url.URL) bool {
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return false
	}
	return !slices.ContainsFunc(strings.Split(u.Path, "/"), func(s string) bool {
		return s == "." || s == ".." || strings.Contains(s, "\\")
	})
}

// token returns a usable token. A token equal to rejected is renewed.
func (t *transport) token(ctx context.Context, rejected string) (record, error) {
	c := t.client
	name := key("token", t.owner, t.server.String())
	fresh := func(r record) bool {
		return r.Access != "" && r.Access != rejected && time.Now().Add(30*time.Second).Unix() < r.Expires
	}
	if t.service {
		t.mu.Lock()
		defer t.mu.Unlock()
		if fresh(t.cached) {
			return t.cached, nil
		}
		m, scopes, err := c.discover(ctx, t.server)
		if err != nil {
			return record{}, err
		}
		client, err := c.register(ctx, t.server, m)
		if err != nil {
			return record{}, err
		}
		set, err := c.tokens(m, client).Send(ctx, grant.ZitadelServiceGrant{
			Scopes:   append(ids.From[identifier.ZitadelScope](scopes), c.options.scopes...),
			Resource: identifier.ZitadelResourceURL(t.server.String()),
		})
		if err != nil {
			return record{}, err
		}
		t.cached.keep(set)
		return t.cached, nil
	}
	var out record
	err := c.locked(ctx, name, func(ctx context.Context) (err error) {
		out, err = t.renew(ctx, name, fresh)
		return err
	})
	return out, err
}

// renew reads the record again inside the lock, because another worker can
// have renewed it.
func (t *transport) renew(ctx context.Context, name string, fresh func(record) bool) (record, error) {
	c := t.client
	r, found, err := c.load(ctx, name)
	if err != nil {
		return r, err
	}
	if found && fresh(r) {
		return r, nil
	}
	if !found || r.Refresh == "" {
		return r, c.startLogin(ctx, t.owner, t.server, nil, nil, 0)
	}
	issuer, err := url.Parse(r.Issuer)
	if err != nil {
		return r, err
	}
	m, err := c.loginServer(ctx, issuer, identifier.ZitadelIssuer(r.Issuer))
	if err != nil {
		return r, err
	}
	client, err := c.register(ctx, t.server, m)
	if err != nil {
		return r, err
	}
	// A refresh token goes only to the client that got it.
	if string(client.ClientID) != r.ClientID {
		return r, c.startLogin(ctx, t.owner, t.server, nil, nil, 0)
	}
	refresh, err := credential.NewRefreshToken(r.Refresh)
	if err != nil {
		return r, err
	}
	set, err := c.tokens(m, client).Send(ctx, grant.ZitadelRefreshGrant{
		RefreshToken: refresh, Resource: identifier.ZitadelResourceURL(t.server.String()),
	})
	if failed, ok := errors.AsType[*failure.ZitadelAuthError](err); ok && failed.ServerError == "invalid_grant" {
		return r, c.startLogin(ctx, t.owner, t.server, nil, nil, 0)
	}
	if err != nil {
		return r, err
	}
	r.keep(set)
	return r, c.save(ctx, name, r, recordLife)
}

// RoundTrip implements http.RoundTripper.
func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	base := t.client.http.Transport
	// The token goes only to the server that it is for.
	if !t.covers(r.URL) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, fail.ConfigInvalid("url")
	}
	ctx := r.Context()
	current, err := t.token(ctx, "")
	if err != nil {
		return nil, err
	}
	send := func(access string, body io.ReadCloser) (*http.Response, error) {
		next := r.Clone(ctx)
		next.Body = body
		next.Header.Set("Authorization", "Bearer "+access)
		return base.RoundTrip(next)
	}
	res, err := send(current.Access, r.Body)
	if err != nil {
		return nil, err
	}
	challenge, _ := failure.ParseChallenge(res.Header.Values("WWW-Authenticate"))
	switch {
	case res.StatusCode == http.StatusUnauthorized && challenge.Error == "insufficient_user_authentication",
		res.StatusCode == http.StatusForbidden && challenge.Error == "insufficient_scope":
		_ = res.Body.Close()
		if t.service {
			return nil, failure.New(failure.CodePermissionMissing)
		}
		stepUps := current.StepUps
		if challenge.Error == "insufficient_scope" {
			if stepUps >= t.client.options.maxStepUps {
				return nil, failure.New(failure.CodePermissionMissing)
			}
			stepUps++
			// Counted also when the user never finishes the new login.
			if err := t.client.count(ctx, key("token", t.owner, t.server.String()), stepUps); err != nil {
				return nil, err
			}
		}
		parameters := url.Values{}
		if len(challenge.ACRValues) > 0 {
			parameters.Set("acr_values", strings.Join(challenge.ACRValues, " "))
		}
		if challenge.MaxAgeSeconds != nil {
			parameters.Set("max_age", strconv.Itoa(*challenge.MaxAgeSeconds))
		}
		return nil, t.client.startLogin(ctx, t.owner, t.server, t.client.fromServer(append(slices.Clone(current.Scopes), challenge.Scope...)), parameters, stepUps)
	case res.StatusCode == http.StatusUnauthorized && challenge.Error == "invalid_token" && (r.Body == nil || r.GetBody != nil):
		_ = res.Body.Close()
		renewed, err := t.token(ctx, current.Access)
		if err != nil {
			return nil, err
		}
		var body io.ReadCloser
		if r.GetBody != nil {
			if body, err = r.GetBody(); err != nil {
				return nil, err
			}
		}
		return send(renewed.Access, body)
	}
	if res.StatusCode < http.StatusBadRequest && current.StepUps > 0 && !t.service {
		t.settled(ctx)
	}
	return res, nil
}

// settled ends an operation that needed new logins, so that the limit counts
// for each operation and not for the life of the token.
func (t *transport) settled(ctx context.Context) {
	if err := t.client.count(ctx, key("token", t.owner, t.server.String()), 0); err != nil {
		bridge.Internals(t.client.auth).Services.Logger.Warn("the step-up count was not saved")
	}
}
