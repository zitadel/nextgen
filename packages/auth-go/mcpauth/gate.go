package mcpauth

import (
	"bytes"
	"context"
	"errors"
	"go.zitadel.com/auth/telemetry"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/authzen"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/resource"
)

const (
	protectedPrefix = "/.well-known/oauth-protected-resource"
	serverPath      = "/.well-known/oauth-authorization-server"
	principalKey    = "zitadel.principal"
	defaultLimit    = 1 << 20
)

type gateOptions struct {
	streamable *mcp.StreamableHTTPOptions
	url        identifier.ZitadelResourceURL
	audiences  []identifier.ZitadelAudience
	scopes     []identifier.ZitadelScope
	callers    []dialect.ZitadelPrincipalKind
	proofs     []proof.ZitadelProofChecker
	hosts      []string
	mfa        []string
	bodyLimit  int64
	anonymous  bool
	introspect bool
	coaz       ZitadelCoazEvaluator
	cel        authzen.ZitadelExpressionEvaluator
}

// ZitadelGateOption changes a gate.
type ZitadelGateOption func(*gateOptions)

// WithStreamableHTTPOptions configures the endpoint of the SDK.
func WithStreamableHTTPOptions(o *mcp.StreamableHTTPOptions) ZitadelGateOption {
	return func(g *gateOptions) { g.streamable = o }
}

// WithResourceURL sets the public address of the MCP endpoint. It is required.
func WithResourceURL(address identifier.ZitadelResourceURL) ZitadelGateOption {
	return func(g *gateOptions) { g.url = address }
}

// WithAudiences accepts further audiences.
func WithAudiences(audiences ...identifier.ZitadelAudience) ZitadelGateOption {
	return func(g *gateOptions) { g.audiences = append(g.audiences, audiences...) }
}

// WithScopes needs the scopes for every call with a token.
func WithScopes(scopes ...identifier.ZitadelScope) ZitadelGateOption {
	return func(g *gateOptions) { g.scopes = append(g.scopes, scopes...) }
}

// WithCallers sets the accepted kinds of caller. The default is users only.
func WithCallers(kinds ...dialect.ZitadelPrincipalKind) ZitadelGateOption {
	return func(g *gateOptions) { g.callers = slices.Clone(kinds) }
}

// WithProofs checks a proof on every request with a token.
func WithProofs(checkers ...proof.ZitadelProofChecker) ZitadelGateOption {
	return func(g *gateOptions) { g.proofs = append(g.proofs, checkers...) }
}

// WithHosts sets the accepted Host headers. The default is the host of the
// resource address.
func WithHosts(hosts ...string) ZitadelGateOption {
	return func(g *gateOptions) { g.hosts = slices.Clone(hosts) }
}

// WithMFAAcrValues sets the acr values that count as two factors.
func WithMFAAcrValues(values ...string) ZitadelGateOption {
	return func(g *gateOptions) { g.mfa = slices.Clone(values) }
}

// WithBodyLimit sets the largest request body, from 64 KiB to 16 MiB.
func WithBodyLimit(bytes int64) ZitadelGateOption {
	return func(g *gateOptions) { g.bodyLimit = bytes }
}

// WithAnonymousListing lets callers without a token list the entries. It is on
// by default.
func WithAnonymousListing(allowed bool) ZitadelGateOption {
	return func(g *gateOptions) { g.anonymous = allowed }
}

// WithIntrospection asks ZITADEL about every token.
func WithIntrospection() ZitadelGateOption {
	return func(g *gateOptions) { g.introspect = true }
}

// ZitadelMCPGate is the handler in front of the MCP endpoint. Mount it at the
// endpoint and at the two well-known paths.
type ZitadelMCPGate struct {
	auth     *auth.ZitadelAuth
	factory  func(*http.Request) *mcp.Server
	options  gateOptions
	resource *resource.ZitadelProtectedResource
	address  *url.URL
	next     http.Handler

	mu       sync.Mutex
	sessions map[string]*mcp.Server
	lists    map[*mcp.Server]*serverLists
}

type serverKey struct{}

// Serve builds the gate. The factory gives the server of a request, as in the
// SDK.
func Serve(a *auth.ZitadelAuth, factory func(*http.Request) *mcp.Server, opts ...ZitadelGateOption) (*ZitadelMCPGate, error) {
	if a == nil || factory == nil {
		return nil, failure.ConfigInvalid("server")
	}
	o := gateOptions{callers: []dialect.ZitadelPrincipalKind{dialect.UserKind()}, bodyLimit: defaultLimit, anonymous: true, cel: authzen.ZitadelCELSubset{}}
	for _, f := range opts {
		f(&o)
	}
	if o.bodyLimit < 64<<10 || o.bodyLimit > 16<<20 {
		return nil, failure.ConfigInvalid("bodyLimit")
	}
	if o.mfa == nil {
		o.mfa = a.Config().MFAAcrValues
	}
	ro := []resource.ZitadelResourceOption{
		resource.WithAudiences(o.audiences...), resource.WithScopes(o.scopes...),
		resource.WithCallers(o.callers...), resource.WithProofs(o.proofs...),
	}
	if o.introspect {
		ro = append(ro, resource.WithIntrospection())
	}
	protected, err := a.Resource(o.url, ro...)
	if err != nil {
		return nil, err
	}
	address, err := url.Parse(string(o.url))
	if err != nil {
		return nil, failure.ConfigInvalid("resourceUrl")
	}
	if len(o.hosts) == 0 {
		o.hosts = []string{address.Host}
	}
	if len(o.audiences) > 0 {
		a.Services().Logger.Warn("the MCP server accepts a shared audience")
	}
	g := &ZitadelMCPGate{auth: a, factory: factory, options: o, resource: protected, address: address, sessions: map[string]*mcp.Server{},
		lists: map[*mcp.Server]*serverLists{}}
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		s, _ := r.Context().Value(serverKey{}).(*mcp.Server)
		return s
	}, o.streamable)
	// The SDK reads the caller from its own context value, and binds a session
	// to the user of it.
	authenticated := sdkauth.RequireBearerToken(func(ctx context.Context, _ string, _ *http.Request) (*sdkauth.TokenInfo, error) {
		p, ok := guard.PrincipalFrom(ctx)
		if !ok {
			return nil, sdkauth.ErrInvalidToken
		}
		expires, ok := p.Claims().Time("exp")
		if !ok {
			expires = time.Now().Add(time.Minute)
		}
		// The gate already checked the expiry with its own clock and leeway.
		if soonest := time.Now().Add(time.Minute); expires.Before(soonest) {
			expires = soonest
		}
		return &sdkauth.TokenInfo{
			UserID: string(p.ID()), Scopes: identifier.Strings(p.Scopes()), Expiration: expires,
			Extra: map[string]any{principalKey: p},
		}, nil
	}, nil)(handler)
	g.next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := guard.PrincipalFrom(r.Context()); ok {
			authenticated.ServeHTTP(w, r)
			return
		}
		handler.ServeHTTP(w, r)
	})
	return g, nil
}

// CallerFrom returns the caller of an MCP request.
func CallerFrom(req mcp.Request) (dialect.ZitadelPrincipal, bool) {
	if req == nil {
		return dialect.ZitadelPrincipal{}, false
	}
	extra := req.GetExtra()
	if extra == nil || extra.TokenInfo == nil {
		return dialect.ZitadelPrincipal{}, false
	}
	p, ok := extra.TokenInfo.Extra[principalKey].(dialect.ZitadelPrincipal)
	return p, ok
}

// ServeHTTP serves the discovery documents and guards the endpoint.
func (g *ZitadelMCPGate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !g.hostAllowed(r.Host) {
		http.Error(w, http.StatusText(http.StatusMisdirectedRequest), http.StatusMisdirectedRequest)
		return
	}
	switch {
	case r.URL.Path == protectedPrefix+strings.TrimSuffix(g.address.Path, "/"):
		document := g.resource.Document()
		document.ScopesSupported = append(document.ScopesSupported, g.ruleScopes(r)...)
		slices.Sort(document.ScopesSupported)
		document.ScopesSupported = slices.Compact(document.ScopesSupported)
		document.ServeHTTP(w, r)
	case r.URL.Path == serverPath:
		g.serverMetadata(w, r)
	default:
		g.endpoint(w, r)
	}
}

func (g *ZitadelMCPGate) hostAllowed(host string) bool {
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	return slices.ContainsFunc(g.options.hosts, func(allowed string) bool {
		return strings.EqualFold(allowed, host) || strings.EqualFold(allowed, name)
	})
}

// serverMetadata is for clients that look for the login server at the MCP
// server.
func (g *ZitadelMCPGate) serverMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	m, err := g.auth.Metadata(r.Context())
	if err != nil {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	document, err := m.Document()
	if err != nil {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, _ = w.Write(document)
}

func (g *ZitadelMCPGate) endpoint(w http.ResponseWriter, r *http.Request) {
	var m message
	var body []byte
	if r.Method == http.MethodPost {
		var err error
		body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, g.options.bodyLimit))
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			http.Error(w, http.StatusText(http.StatusRequestEntityTooLarge), http.StatusRequestEntityTooLarge)
			return
		}
		if err == nil {
			m, err = parse(body)
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
	}
	// The tool is named in the span only when the server knows it, because any
	// other name is free text of the caller.
	tool := ""
	if m.method == "tools/call" {
		ctx, end := g.auth.Services().Observe(r.Context(), telemetry.SpanMCPCall)
		status := &statusWriter{ResponseWriter: w}
		w = status
		defer func() {
			attributes := []telemetry.ZitadelAttribute{{Key: telemetry.AttributeMCPMethod, Value: m.method}}
			if tool != "" {
				attributes = append(attributes, telemetry.ZitadelAttribute{Key: telemetry.AttributeMCPTool, Value: tool})
			}
			end(status.failure(), attributes...)
		}()
		r = r.WithContext(ctx)
	}
	server, known := g.server(r)
	if !known {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}
	targets, err := named(m)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	// The token is checked before the rules are read, so that a caller without
	// one learns nothing about the entries.
	var principal dialect.ZitadelPrincipal
	present := r.Header.Get("Authorization") != "" || r.URL.Query().Has("access_token")
	if present {
		result := g.resource.Guard().Decide(r)
		if !result.Allowed() {
			refused(w, result.Code())
			result.Write(w, r)
			return
		}
		principal, _ = result.Principal()
		r = r.WithContext(result.Context(r.Context()))
	}
	var mapping *coazMapping
	for i, target := range targets {
		rule, hasRule, found, err := g.rule(r.Context(), server, target)
		if err == nil && m.method == "tools/call" {
			tool = m.name
		}
		public := err == nil && hasRule && rule.Public
		if !present && !public && (err != nil || !g.options.anonymous || !open(target.method) || hasRule) {
			g.challenge(w, http.StatusUnauthorized, failure.ZitadelChallenge{Scope: rule.Scopes})
			return
		}
		if err != nil {
			g.broken(w, err)
			return
		}
		if hasRule && !rule.Public && !g.allow(w, principal, rule, target) {
			return
		}
		if i == 0 {
			mapping = found
		}
	}
	if g.options.coaz != nil && !principal.IsZero() && !g.decide(w, r, principal, mapping, m) {
		return
	}
	out := &sessionWriter{ResponseWriter: w, before: func(status int) { g.remember(r, status, w.Header().Get(sessionHeader), server) }}
	g.next.ServeHTTP(out, r.WithContext(context.WithValue(r.Context(), serverKey{}, server)))
	out.commit(http.StatusOK)
}

// sessionWriter learns the session before the client can see the answer, so
// that the next request of the client finds it.
type sessionWriter struct {
	http.ResponseWriter
	before    func(status int)
	committed bool
}

func (w *sessionWriter) commit(status int) {
	if !w.committed {
		w.committed = true
		w.before(status)
	}
}

func (w *sessionWriter) WriteHeader(status int) {
	if status >= http.StatusOK {
		w.commit(status)
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *sessionWriter) Write(p []byte) (int, error) {
	w.commit(http.StatusOK)
	return w.ResponseWriter.Write(p)
}

// Flush sends buffered data, which event streams need.
func (w *sessionWriter) Flush() {
	w.commit(http.StatusOK)
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap gives http.ResponseController the writer below.
func (w *sessionWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

const (
	sessionHeader = "Mcp-Session-Id"
	maxSessions   = 10000
)

func (g *ZitadelMCPGate) stateless() bool {
	return g.options.streamable != nil && g.options.streamable.Stateless
}

// server returns the server whose rules apply: in a session it is the server
// that the session was opened with, which the SDK keeps too.
func (g *ZitadelMCPGate) server(r *http.Request) (*mcp.Server, bool) {
	if id := r.Header.Get(sessionHeader); id != "" && !g.stateless() {
		g.mu.Lock()
		defer g.mu.Unlock()
		s, ok := g.sessions[id]
		return s, ok
	}
	s := g.factory(r)
	return s, s != nil
}

func (g *ZitadelMCPGate) remember(r *http.Request, status int, opened string, server *mcp.Server) {
	if g.stateless() || status < http.StatusOK || status >= http.StatusMultipleChoices {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.Method == http.MethodDelete {
		delete(g.sessions, r.Header.Get(sessionHeader))
		return
	}
	if opened == "" || r.Header.Get(sessionHeader) != "" {
		return
	}
	// A dropped session gets 404 and the client opens a new one.
	for id := range g.sessions {
		if len(g.sessions) < maxSessions {
			break
		}
		delete(g.sessions, id)
	}
	g.sessions[opened] = server
}

// ruleScopes are the scopes of every rule, for the discovery document.
func (g *ZitadelMCPGate) ruleScopes(r *http.Request) []identifier.ZitadelScope {
	server := g.factory(r)
	if server == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), g.auth.Services().Timeout)
	defer cancel()
	var out []identifier.ZitadelScope
	err := g.serverLists(server).use(ctx, server, func(e entries) error {
		metas := slices.Concat(slices.Collect(maps.Values(e.tools)), slices.Collect(maps.Values(e.prompts)),
			slices.Collect(maps.Values(e.resources)))
		for _, template := range e.templates {
			metas = append(metas, template.Meta)
		}
		for _, meta := range metas {
			if rule, ok, err := parseRule(meta); ok && err == nil {
				out = append(out, identifier.From[identifier.ZitadelScope](rule.Scopes)...)
			}
		}
		return nil
	})
	if err != nil {
		g.auth.Services().Logger.Error("the scopes of the rules cannot be read", "code", failure.CodeOf(err))
	}
	return out
}

// maxServers bounds the cache for a factory that returns a new server for each
// request.
const maxServers = 128

// entries are the lists of one server: the _meta of each entry.
type entries struct {
	tools, prompts, resources map[string]mcp.Meta
	templates                 []*mcp.ResourceTemplate
}

// serverLists keeps the lists of one server. It holds one in-memory client
// session, which reads them again after a list_changed notification.
type serverLists struct {
	stale atomic.Bool

	mu      sync.Mutex
	session *mcp.ClientSession
	close   func()
	read    *entries
	closed  bool
}

func (g *ZitadelMCPGate) serverLists(server *mcp.Server) *serverLists {
	g.mu.Lock()
	defer g.mu.Unlock()
	if l, ok := g.lists[server]; ok {
		return l
	}
	for other, l := range g.lists {
		if len(g.lists) < maxServers {
			break
		}
		delete(g.lists, other)
		go l.shut()
	}
	l := &serverLists{}
	g.lists[server] = l
	return l
}

func (l *serverLists) shut() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	l.drop()
}

func (l *serverLists) drop() {
	if l.close != nil {
		l.close()
	}
	l.session, l.close, l.read = nil, nil, nil
}

// use gives the lists to look, and reads them first when there are none, when
// the server reported a change, or when look finds no entry.
func (l *serverLists) use(ctx context.Context, server *mcp.Server, look func(entries) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.read != nil && !l.stale.Load() {
		if err := look(*l.read); !errors.Is(err, errUnknownEntry) {
			return err
		}
		// A new session learns a kind of entry that the server did not have.
		l.drop()
	}
	// An entry that was evicted is used once and closed again.
	if l.closed {
		defer l.drop()
	}
	if l.session == nil {
		session, done, err := l.connect(context.WithoutCancel(ctx), server)
		if err != nil {
			return err
		}
		l.session, l.close = session, done
	}
	l.stale.Store(false)
	read, err := list(ctx, l.session)
	if err != nil {
		l.drop()
		return err
	}
	l.read = &read
	return look(read)
}

// connect opens an in-memory session to read the lists of a server.
func (l *serverLists) connect(ctx context.Context, server *mcp.Server) (*mcp.ClientSession, func(), error) {
	serverSide, clientSide := mcp.NewInMemoryTransports()
	serving, err := server.Connect(ctx, serverSide, nil)
	if err != nil {
		return nil, nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "gate", Version: "1"}, &mcp.ClientOptions{
		ToolListChangedHandler:     func(context.Context, *mcp.ToolListChangedRequest) { l.stale.Store(true) },
		PromptListChangedHandler:   func(context.Context, *mcp.PromptListChangedRequest) { l.stale.Store(true) },
		ResourceListChangedHandler: func(context.Context, *mcp.ResourceListChangedRequest) { l.stale.Store(true) },
	})
	session, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		_ = serving.Close()
		return nil, nil, err
	}
	return session, func() { _ = session.Close(); _ = serving.Close() }, nil
}

func list(ctx context.Context, session *mcp.ClientSession) (entries, error) {
	e := entries{tools: map[string]mcp.Meta{}, prompts: map[string]mcp.Meta{}, resources: map[string]mcp.Meta{}}
	capabilities := session.InitializeResult().Capabilities
	if capabilities.Tools != nil {
		for tool, err := range session.Tools(ctx, nil) {
			if err != nil {
				return entries{}, err
			}
			e.tools[tool.Name] = tool.Meta
		}
	}
	if capabilities.Prompts != nil {
		for prompt, err := range session.Prompts(ctx, nil) {
			if err != nil {
				return entries{}, err
			}
			e.prompts[prompt.Name] = prompt.Meta
		}
	}
	if capabilities.Resources != nil {
		for r, err := range session.Resources(ctx, nil) {
			if err != nil {
				return entries{}, err
			}
			e.resources[r.URI] = r.Meta
		}
		for t, err := range session.ResourceTemplates(ctx, nil) {
			if err != nil {
				return entries{}, err
			}
			e.templates = append(e.templates, t)
		}
	}
	return e, nil
}

// named returns the message once for itself and once for every resource that
// it subscribes to.
func named(m message) ([]message, error) {
	out := []message{m}
	if m.method != "subscriptions/listen" {
		return out, nil
	}
	notifications, ok := m.params["notifications"].(map[string]any)
	if !ok && m.params["notifications"] != nil {
		return nil, errMessage
	}
	raw := notifications["resourceSubscriptions"]
	uris, ok := raw.([]any)
	if !ok && raw != nil {
		return nil, errMessage
	}
	for _, item := range uris {
		uri, ok := item.(string)
		if !ok {
			return nil, errMessage
		}
		next := m
		next.method, next.uri = "resources/subscribe", uri
		out = append(out, next)
	}
	return out, nil
}

func (g *ZitadelMCPGate) challenge(w http.ResponseWriter, status int, c failure.ZitadelChallenge) {
	c.ResourceMetadata = g.resource.MetadataURL()
	switch c.Error {
	case "insufficient_scope":
		refused(w, failure.CodePermissionMissing)
	case "insufficient_user_authentication":
		refused(w, failure.CodeAssuranceRequired)
	default:
		refused(w, failure.CodeLoginRequired)
	}
	w.Header().Set("WWW-Authenticate", c.String())
	http.Error(w, http.StatusText(status), status)
}

func (g *ZitadelMCPGate) broken(w http.ResponseWriter, err error) {
	if errors.Is(err, errUnknownEntry) {
		refused(w, failure.CodePermissionMissing)
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	refused(w, failure.CodeConfigInvalid)
	g.auth.Services().Logger.Error("an access rule cannot be read", "code", failure.CodeOf(err))
	problem := failure.ZitadelProblem{Status: http.StatusInternalServerError, Title: "access rule cannot be read"}
	problem.Write(w)
}

// allow applies the rule in the order of the specification: kind, role, team,
// scope and login.
func (g *ZitadelMCPGate) allow(w http.ResponseWriter, p dialect.ZitadelPrincipal, rule ZitadelAccess, m message) bool {
	forbidden := func() bool {
		refused(w, failure.CodePermissionMissing)
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return false
	}
	if len(rule.Callers) > 0 && !slices.Contains(rule.Callers, p.Kind()) {
		return forbidden()
	}
	if len(rule.Roles) > 0 && !slices.ContainsFunc(rule.Roles, func(role string) bool {
		return p.HasRole(identifier.ZitadelRole(role), p.Team())
	}) {
		return forbidden()
	}
	if rule.Team.Required || rule.Team.Argument != "" {
		if p.Team() == "" {
			return forbidden()
		}
		if rule.Team.Argument != "" {
			if value, _ := m.arguments[rule.Team.Argument].(string); value != string(p.Team()) {
				return forbidden()
			}
		}
	}
	for _, scope := range rule.Scopes {
		if !p.HasScope(identifier.ZitadelScope(scope)) {
			g.challenge(w, http.StatusForbidden, failure.ZitadelChallenge{Error: "insufficient_scope", Scope: rule.Scopes})
			return false
		}
	}
	need := authorize.ZitadelAssurance{
		MFA: rule.Login.MFA, MaxAge: time.Duration(rule.Login.MaxAgeSeconds) * time.Second, ACRValues: rule.Login.Acr,
	}
	services := g.auth.Services()
	if need.IsZero() || need.Met(p.ACR(), p.AMR(), p.AuthTime(), g.options.mfa, services.Clock(), g.auth.Config().Leeway) {
		return true
	}
	c := failure.ZitadelChallenge{Error: "insufficient_user_authentication", ACRValues: rule.Login.Acr}
	if len(c.ACRValues) == 0 && rule.Login.MFA {
		c.ACRValues = g.options.mfa
	}
	if rule.Login.MaxAgeSeconds > 0 {
		c.MaxAgeSeconds = &rule.Login.MaxAgeSeconds
	}
	g.challenge(w, http.StatusUnauthorized, c)
	return false
}

var errUnknownEntry = errors.New("no such entry")

// rule finds the rule of the entry that a message names, in the lists of the
// server itself. An entry that cannot be found is refused.
func (g *ZitadelMCPGate) rule(ctx context.Context, server *mcp.Server, m message) (ZitadelAccess, bool, *coazMapping, error) {
	var kind string
	switch m.method {
	case "tools/call":
		kind = "tool"
	case "prompts/get":
		kind = "prompt"
	case "resources/read", "resources/subscribe", "resources/unsubscribe":
		kind = "resource"
	case "completion/complete":
		switch m.refType {
		case "ref/prompt":
			kind = "prompt"
		case "ref/resource":
			kind = "resource"
		default:
			return ZitadelAccess{}, false, nil, errUnknownEntry
		}
	default:
		return ZitadelAccess{}, false, nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, g.auth.Services().Timeout)
	defer cancel()
	var meta mcp.Meta
	err := g.serverLists(server).use(ctx, server, func(e entries) error {
		var err error
		meta, err = find(e, kind, m)
		return err
	})
	if err != nil {
		return ZitadelAccess{}, false, nil, err
	}
	rule, hasRule, err := parseRule(meta)
	if err == nil && rule.Team.Argument != "" && kind == "resource" {
		err = failure.ConfigInvalid(AccessKey)
	}
	var mapping *coazMapping
	if err == nil && g.options.coaz != nil {
		mapping, err = g.mapping(meta)
	}
	return rule, hasRule, mapping, err
}

func find(e entries, kind string, m message) (mcp.Meta, error) {
	switch kind {
	case "tool":
		if meta, ok := e.tools[m.name]; ok {
			return meta, nil
		}
	case "prompt":
		if meta, ok := e.prompts[m.name]; ok {
			return meta, nil
		}
	default:
		if meta, ok := e.resources[m.uri]; ok {
			return meta, nil
		}
		var found []*mcp.ResourceTemplate
		for _, t := range e.templates {
			if t.URITemplate == m.uri || matches(t.URITemplate, m.uri) {
				found = append(found, t)
			}
		}
		// With several templates it is not known which one the server uses.
		if len(found) == 1 {
			return found[0].Meta, nil
		}
	}
	return nil, errUnknownEntry
}

var variable = regexp.MustCompile(`\\\{[^}]*\\\}`)

// matches compares a URI with a template. A variable can hold any text, so that
// more templates match and none is missed.
func matches(template, uri string) bool {
	pattern, err := regexp.Compile("^" + variable.ReplaceAllString(regexp.QuoteMeta(template), ".*") + "$")
	return err == nil && pattern.MatchString(uri)
}

// statusWriter keeps the status of the answer for the span of a tool call.
type statusWriter struct {
	http.ResponseWriter
	status int
	code   failure.ZitadelErrorCode
}

// refused records why the gate refuses the call, for the span.
func refused(w http.ResponseWriter, code failure.ZitadelErrorCode) {
	if s, ok := w.(*statusWriter); ok {
		s.code = code
	}
}

func (s *statusWriter) WriteHeader(status int) {
	if s.status == 0 {
		s.status = status
	}
	s.ResponseWriter.WriteHeader(status)
}

// Unwrap lets the streaming of the server reach the connection.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Flush is needed by handlers that do not use a response controller.
func (s *statusWriter) Flush() { _ = http.NewResponseController(s.ResponseWriter).Flush() }

// failure is the error of a refused call: the code of the gate, or the code
// that fits the status of the server.
func (s *statusWriter) failure() error {
	switch {
	case s.code != "":
		return failure.New(s.code)
	case s.status < http.StatusBadRequest:
		return nil
	case s.status < http.StatusInternalServerError:
		return failure.New(failure.CodeTokenInvalid)
	}
	return failure.New(failure.CodeServerUnavailable)
}
