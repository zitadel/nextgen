package auth

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/handover"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/internal/routes"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/middleware"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/proxy"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/telemetry"
	"go.zitadel.com/auth/token"
)

// The paths that Routes serves.
const (
	LoginPath             = "/auth/login"
	LogoutPath            = "/auth/logout"
	LogoutReturnPath      = "/auth/logout/callback"
	BackChannelLogoutPath = "/auth/backchannel-logout"
	defaultCallbackPath   = "/auth/callback"
)

// ZitadelAuth is the library for one application.
type ZitadelAuth struct {
	config       config.ZitadelAuthConfig
	parts        ZitadelParts
	server       *metadata.ZitadelServerMetadata
	discovery    *metadata.ZitadelDiscovery
	signingKeys  []jose.ZitadelPublicKey
	privateHosts []netip.Prefix

	tokenClient *grant.ZitadelTokenClient
	login       *login.ZitadelLogin
	logout      *logout.ZitadelLogout
	sessions    *session.ZitadelSessions
	tokens      *token.ZitadelTokens
	guards      *guard.ZitadelGuards
	routes      http.Handler
	defaults    guard.ZitadelGuard
	address     func(*http.Request) string

	mu   sync.Mutex
	keys *jose.ZitadelKeySet
	url  string
}

func loopbackHTTP(u *url.URL) bool { return u.Scheme == "http" && wire.Loopback(u.Hostname()) }

// New checks the settings and builds all parts. It makes no network call.
func New(cfg config.ZitadelAuthConfig, opts ...ZitadelOption) (*ZitadelAuth, error) {
	cfg, err := cfg.WithDefaults()
	if err != nil {
		return nil, err
	}
	var s settings
	for _, o := range opts {
		o(&s)
	}
	if s.parts.Services.Timeout == 0 {
		s.parts.Services.Timeout = cfg.Timeout
	}
	s.parts.Services = s.parts.Services.WithDefaults()
	if s.dpopGiven {
		if s.proofSender != nil {
			return nil, fail.ConfigInvalid("proofSender")
		}
		if s.proofSender, err = proof.NewDPoPSender(s.dpop, s.parts.Services.Clock); err != nil {
			return nil, err
		}
	}
	if s.parts.Algorithms == nil {
		s.parts.Algorithms = jose.StandardAlgorithms()
	}
	if s.parts.Credential == nil {
		s.parts.Credential = credential.NewPublicCredential()
		if !cfg.ClientSecret.IsZero() {
			if s.parts.Credential, err = credential.NewSecretCredential("", cfg.ClientSecret); err != nil {
				return nil, err
			}
		}
	} else if !cfg.ClientSecret.IsZero() {
		return nil, fail.ConfigInvalid("clientSecret")
	}

	if s.parts.SessionSource == nil && cfg.Hosted() {
		hosted, err := session.NewHosted(cfg.ProjectID, cfg.ProjectSecret, s.parts.Services.HTTPClient, s.parts.Services.Clock)
		if err != nil {
			return nil, err
		}
		s.parts.SessionSource = hosted
	}
	// In hosted mode the login runs in the web components, so there is no OIDC
	// login.
	_, isHosted := s.parts.SessionSource.(*session.ZitadelHostedSession)
	if s.parts.Dialect == nil {
		if isHosted {
			s.parts.Dialect = dialect.NewV5()
		} else {
			s.parts.Dialect = dialect.NewV4()
		}
	}

	var sealer credential.ZitadelSealer
	if len(cfg.Secrets) > 0 {
		if sealer, err = credential.NewSealer(cfg.Secrets); err != nil {
			return nil, err
		}
	}
	var app *url.URL
	insecure := false
	if cfg.RedirectURL != "" {
		app, err = url.Parse(cfg.RedirectURL)
		if err != nil || !wire.Secure(app) || app.Fragment != "" {
			return nil, fail.ConfigInvalid("redirectUrl")
		}
		insecure = loopbackHTTP(app)
	}
	var cookieOptions []session.ZitadelCookieOption
	if insecure {
		cookieOptions = append(cookieOptions, session.Insecure())
	}
	web := app != nil && !sealer.IsZero() && !isHosted
	issuer, err := url.Parse(string(cfg.Issuer))
	if err != nil {
		return nil, fail.ConfigInvalid("issuer")
	}
	switch source := s.parts.SessionSource.(type) {
	case nil:
		if web {
			if s.parts.SessionSource, err = session.NewCookie(sealer, cfg.Lifetime, s.parts.Services.Clock, cookieOptions...); err != nil {
				return nil, err
			}
		}
	case *session.ZitadelHostedSession:
		opts := []session.ZitadelHostedOption{session.CallTimeout(cfg.ProxyTimeout)}
		if app == nil {
			opts = append(opts, session.PerRequestOrigin())
		}
		if cfg.TrustForwardedHeaders {
			opts = append(opts, session.TrustForwardedHeaders())
		}
		s.parts.SessionSource = source.ForServer(issuer, insecure).With(opts...)
	}
	s.parts.Issuer = cfg.Issuer
	for _, decorate := range s.decorators {
		if decorate == nil {
			return nil, fail.ConfigInvalid("decorator")
		}
		s.parts = decorate(s.parts)
	}

	a := &ZitadelAuth{config: cfg, parts: s.parts, server: s.server, signingKeys: s.signingKeys, privateHosts: s.privateHosts, address: s.address}
	services := a.parts.Services
	a.discovery = metadata.NewDiscovery(services.HTTPClient, services.Cache, services.Clock).Observed(services.Observer)
	a.tokenClient = grant.NewTokenClient(services, a.Metadata, a.parts.Credential, cfg.ClientID)
	if dpop, ok := s.proofSender.(*proof.ZitadelDPoPSender); ok {
		a.tokenClient = a.tokenClient.WithDPoP(dpop)
	}
	renewer := grant.NewTokenRenewer(a.tokenClient, sealer, services)
	var resourceLogin func(identifier.ZitadelResourceURL) *url.URL
	if web {
		resourceLogin = func(resource identifier.ZitadelResourceURL) *url.URL {
			return &url.URL{Path: LoginPath, RawQuery: url.Values{"resource": {string(resource)}}.Encode()}
		}
	}
	a.tokens = token.NewTokens(token.ZitadelTokensParts{
		LoginURL: resourceLogin,
		Dialect:  a.parts.Dialect,
		Services: services, Tokens: a.tokenClient, Renewer: renewer, Sealer: sealer, ClientID: cfg.ClientID, Proof: s.proofSender,
		ProjectScopes: func(projects []identifier.ZitadelProjectID) []identifier.ZitadelScope {
			return a.parts.Dialect.Scopes("", "", projects)
		},
	})

	var attemptSealer credential.ZitadelSealer
	if web {
		attemptSealer = sealer
	}
	a.login = login.NewLogin(login.ZitadelLoginParts{
		Config: cfg, Services: services, Tokens: a.tokenClient, Keys: a.KeySet, Algorithms: a.parts.Algorithms,
		Dialect: a.parts.Dialect, Sealer: attemptSealer, Insecure: insecure, Sessions: a.parts.SessionSource,
		Steps: a.parts.AuthorizeSteps, Hooks: a.parts.LoginHooks,
	})
	returnURL := ""
	if app != nil {
		returnURL = app.Scheme + "://" + app.Host + LogoutReturnPath
	}
	a.logout = logout.NewLogout(logout.ZitadelLogoutParts{
		Services: services, Tokens: a.tokenClient, Sessions: a.parts.SessionSource, Keys: a.KeySet,
		ClientID: cfg.ClientID, ReturnURL: returnURL, DefaultReturnTo: cfg.DefaultReturnTo, Sealer: sealer,
		Algorithms: a.parts.Algorithms, Leeway: cfg.Leeway, Insecure: insecure,
	})

	var loginURL func(identifier.ZitadelTeamID) *url.URL
	if web {
		loginURL = func(team identifier.ZitadelTeamID) *url.URL {
			return &url.URL{Path: LoginPath, RawQuery: url.Values{"team": {string(team)}}.Encode()}
		}
	}
	var guardLogin *login.ZitadelLogin
	if web {
		guardLogin = a.login
	}
	loginPath := ""
	if isHosted {
		loginPath = cfg.LoginPath
		loginURL = func(team identifier.ZitadelTeamID) *url.URL {
			o := cfg.SignIn
			o.TeamID = string(team)
			u := login.LoginPageURL(cfg.LoginPath, &url.URL{Path: "/"}, o)
			return u
		}
	}
	var sessionRenewer *grant.ZitadelTokenRenewer
	if !sealer.IsZero() {
		sessionRenewer = renewer
	}
	if a.parts.SessionSource != nil {
		a.sessions = session.NewSessions(a.parts.SessionSource, sessionRenewer, services.Clock, loginURL)
	}
	verifier := a.parts.TokenVerifier
	if verifier == nil {
		verifier = a.localVerifier()
	}
	a.guards = guard.NewGuards(guard.ZitadelGuardParts{
		Sessions: a.sessions, Login: guardLogin, LoginPath: loginPath, SignIn: cfg.SignIn, Dialect: a.parts.Dialect, Verifier: verifier,
		Clock: services.Clock, Leeway: cfg.Leeway, MFAValues: cfg.MFAAcrValues, Observer: logRefusals(services), Decider: a.parts.Decider,
	})
	a.defaults = s.defaultGuard
	if a.defaults == nil {
		a.defaults = a.guards.Login()
	}
	if a.routes, err = a.buildRoutes(app, issuer, s.receivers); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *ZitadelAuth) buildRoutes(app, issuer *url.URL, receivers []receiver) (http.Handler, error) {
	callback := defaultCallbackPath
	if app != nil && app.Path != "" && app.Path != "/" {
		callback = app.Path
	}
	// The receivers are next to the callback. The hosted mode has fixed paths.
	base := callback[:strings.LastIndex(callback, "/")+1]
	if _, isHosted := a.parts.SessionSource.(*session.ZitadelHostedSession); isHosted {
		base = "/auth/"
	}
	parts := routes.Parts{Receivers: map[string]logout.ZitadelLogoutReceiver{}, App: app}
	for _, r := range receivers {
		if r.path != "" && !strings.HasPrefix(r.path, "/") {
			r.path = base + r.path
		}
		if _, twice := parts.Receivers[r.path]; twice {
			return nil, fail.ConfigInvalid("logoutReceivers")
		}
		parts.Receivers[r.path] = r.handler
	}
	if len(receivers) == 0 {
		if back, err := a.logout.BackChannel(); err == nil {
			parts.Receivers[base+"backchannel-logout"] = back
		}
	}
	hosted, isHosted := a.parts.SessionSource.(*session.ZitadelHostedSession)
	if a.parts.SessionSource != nil {
		parts.Logout = a.logout
		parts.Routes.Logout = LogoutPath
		// A hosted session ends without a visit of the server.
		if !isHosted {
			parts.Routes.LogoutReturn = LogoutReturnPath
		}
	}
	if isHosted {
		p, err := proxy.NewHostedProxy(hosted, issuer, app, a.parts.Services.HTTPClient.Transport,
			proxy.WithLoginPath(a.config.LoginPath), proxy.WithClientAddress(a.address))
		if err != nil {
			return nil, err
		}
		parts.Proxy, parts.ProxyPath = p, proxy.Path
		parts.Host = func(r *http.Request) string {
			_, host := bridge.Hosted(hosted).Origin(r)
			return host
		}
	} else if app != nil && a.parts.SessionSource != nil {
		parts.Login = a.login
		parts.Routes.Login, parts.Routes.Callback = LoginPath, strings.TrimSuffix(callback, "/")
	}
	return routes.New(parts)
}

// Me reads the own data of the signed-in user of the hosted mode. It needs the
// session of the request, so call it behind a guard or the session middleware,
// and it reports false without one.
func (a *ZitadelAuth) Me(ctx context.Context) (*session.ZitadelMe, bool) {
	hosted, isHosted := a.parts.SessionSource.(*session.ZitadelHostedSession)
	s, found := session.From(ctx)
	if !isHosted || !found {
		return nil, false
	}
	me, found := bridge.Hosted(hosted).Me(s)
	typed, _ := me.(*session.ZitadelMe)
	return typed, found
}

// Metadata returns the metadata of the server, read at the first use.
func (a *ZitadelAuth) Metadata(ctx context.Context) (metadata.ZitadelServerMetadata, error) {
	if a.server != nil {
		return *a.server, nil
	}
	return a.discovery.Discover(ctx, a.config.Issuer)
}

// KeySet returns the keys that check the tokens of the server.
func (a *ZitadelAuth) KeySet(ctx context.Context) (*jose.ZitadelKeySet, error) {
	if len(a.signingKeys) > 0 {
		return jose.NewFixedKeySet(a.signingKeys...), nil
	}
	server, err := a.Metadata(ctx)
	if err != nil {
		return nil, err
	}
	if server.KeysURL == nil {
		return nil, failure.New(failure.CodeServerRefused)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.keys == nil || a.url != server.KeysURL.String() {
		services := a.parts.Services
		next := jose.NewKeySet(services.HTTPClient, server.KeysURL, services.Cache, services.Clock).Observed(services.Observer)
		if a.keys != nil {
			handover.MoveKeys(a.keys, next)
		}
		a.keys = next
		a.url = server.KeysURL.String()
	}
	return a.keys, nil
}

// Ready reads the metadata and the keys, so that a start-up check finds a wrong
// issuer.
func (a *ZitadelAuth) Ready(ctx context.Context) error {
	// The hosted mode has no metadata or keys to read.
	if a.config.Hosted() {
		return nil
	}
	keys, err := a.KeySet(ctx)
	if err != nil {
		return err
	}
	return keys.Load(ctx)
}

// Close releases idle connections.
func (a *ZitadelAuth) Close(context.Context) error {
	a.parts.Services.HTTPClient.CloseIdleConnections()
	return nil
}

// Routes serves /auth/ and, with a hosted session, the reserved path of the web
// components.
func (a *ZitadelAuth) Routes() http.Handler { return a.routes }

// RoutePatterns lists what Routes serves, as "METHOD path". An entry without a
// method serves every path below it.
func (a *ZitadelAuth) RoutePatterns() []string {
	if h, ok := a.routes.(*routes.Handler); ok {
		return h.Patterns()
	}
	return nil
}

// Login starts and finishes logins.
func (a *ZitadelAuth) Login() *login.ZitadelLogin { return a.login }

// Logout ends sessions.
func (a *ZitadelAuth) Logout() *logout.ZitadelLogout { return a.logout }

// Sessions loads, saves and ends sessions. It is nil without web login and
// without an own session source.
func (a *ZitadelAuth) Sessions() *session.ZitadelSessions { return a.sessions }

// SessionMiddleware keeps the session of each request. It needs a session
// source.
func (a *ZitadelAuth) SessionMiddleware() (*middleware.ZitadelSessionMiddleware, error) {
	if a.sessions == nil {
		return nil, fail.ConfigInvalid("sessionSource")
	}
	out := middleware.NewSessionMiddleware(a.sessions, a.parts.Dialect)
	bridge.OwnMiddleware(out, bridge.GuardsOwner(a.guards))
	return out, nil
}

// Tokens gets tokens for jobs and further APIs.
func (a *ZitadelAuth) Tokens() *token.ZitadelTokens { return a.tokens }

// TokenClient calls the token endpoint with the credential of the application.
func (a *ZitadelAuth) TokenClient() *grant.ZitadelTokenClient { return a.tokenClient }

// Guards builds guards for routes.
func (a *ZitadelAuth) Guards() *guard.ZitadelGuards { return a.guards }

// DefaultGuard is the login guard, or the guard of WithDefaultGuard.
func (a *ZitadelAuth) DefaultGuard() guard.ZitadelGuard { return a.defaults }

// Config returns the settings with their defaults.
func (a *ZitadelAuth) Config() config.ZitadelAuthConfig { return a.config }

// Cache is the cache of the library, such as for the replay guard of a proof
// checker.
func (a *ZitadelAuth) Cache() port.ZitadelCache { return a.parts.Services.Cache }

// Clock gives the time that the library uses.
func (a *ZitadelAuth) Clock() func() time.Time { return a.parts.Services.Clock }

// Dialect reads the claims of the server.
func (a *ZitadelAuth) Dialect() dialect.ZitadelDialect { return a.parts.Dialect }

// logRefusals writes one line with the code of each refused request. It keeps
// the observer of the services, and never reads the token.
func logRefusals(services port.ZitadelServices) port.ZitadelObserver {
	return func(ctx context.Context, operation string) (context.Context, port.ZitadelOperationEnd) {
		ctx, end := observe.Start(ctx, services.Observer, operation)
		return ctx, func(err error, attributes ...telemetry.ZitadelAttribute) {
			end(err, attributes...)
			if err != nil && operation == telemetry.SpanGuardDecide {
				services.Logger.WarnContext(ctx, "a request was refused", "code", failure.CodeOf(err))
			}
		}
	}
}

func (a *ZitadelAuth) localVerifier() *resource.ZitadelLocalVerifier {
	return resource.NewLocalVerifierFrom(a.KeySet, a.parts.Dialect, a.parts.Algorithms, a.parts.Services.Clock, a.config.Leeway).
		Observed(a.parts.Services.Observer)
}

// Resource protects one API. Its address is the audience of its tokens.
func (a *ZitadelAuth) Resource(address identifier.ZitadelResourceURL, opts ...resource.ZitadelResourceOption) (*resource.ZitadelProtectedResource, error) {
	server := a.config.Issuer
	parts := resource.ZitadelResourceParts{Issuer: server, Local: a.parts.TokenVerifier, Observer: logRefusals(a.parts.Services)}
	if parts.Local == nil {
		parts.Local = a.localVerifier()
		parts.Remote = func(cacheFor time.Duration) dialect.ZitadelTokenVerifier {
			return resource.NewRemoteVerifier(a.tokenClient, a.parts.Dialect, a.parts.Services, cacheFor)
		}
	} else {
		parts.Remote = func(time.Duration) dialect.ZitadelTokenVerifier { return a.parts.TokenVerifier }
	}
	protected, err := resource.NewProtectedResource(parts, address, opts...)
	if err == nil {
		bridge.OwnResource(protected, bridge.GuardsOwner(a.guards))
		bridge.ResourceDecider(protected, a.parts.Decider)
	}
	return protected, err
}

// Can reports whether the caller is allowed. An error gives false. Decide gives
// the whole answer.
func (a *ZitadelAuth) Can(ctx context.Context, p dialect.ZitadelPrincipal, subject permission.ZitadelSubject, opts ...permission.ZitadelQuestionOption) (bool, error) {
	answer, err := a.Decide(ctx, p, subject, opts...)
	return err == nil && answer.Allowed, err
}

// Decide answers one question about a caller, with the reason.
func (a *ZitadelAuth) Decide(ctx context.Context, p dialect.ZitadelPrincipal, subject permission.ZitadelSubject, opts ...permission.ZitadelQuestionOption) (permission.ZitadelAnswer, error) {
	q := permission.ZitadelQuestion{Principal: p, Subject: subject}
	for _, o := range opts {
		o(&q)
	}
	answers, err := permission.Decide(ctx, a.parts.Decider, []permission.ZitadelQuestion{q})
	return answers[0], err
}

// CanAll reports whether the caller is allowed for every object, which is true
// for an empty list. An error gives false.
func (a *ZitadelAuth) CanAll(ctx context.Context, p dialect.ZitadelPrincipal, subject permission.ZitadelSubject, objects []permission.ZitadelObjectRef) (bool, error) {
	answers, err := a.DecideAll(ctx, p, subject, objects)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(answers, func(answer permission.ZitadelAnswer) bool { return !answer.Allowed }), nil
}

// DecideAll answers the same question for many objects, in the same order.
func (a *ZitadelAuth) DecideAll(ctx context.Context, p dialect.ZitadelPrincipal, subject permission.ZitadelSubject, objects []permission.ZitadelObjectRef) ([]permission.ZitadelAnswer, error) {
	questions := make([]permission.ZitadelQuestion, len(objects))
	for i := range objects {
		object := objects[i]
		questions[i] = permission.ZitadelQuestion{Principal: p, Subject: subject, Object: &object}
	}
	return permission.Decide(ctx, a.parts.Decider, questions)
}

func init() {
	bridge.Internals = func(auth any) bridge.Auth {
		a, _ := auth.(*ZitadelAuth)
		return bridge.Auth{
			Credential:   a.parts.Credential,
			PrivateHosts: slices.Clone(a.privateHosts),
			Services:     a.parts.Services,
			Decider:      a.parts.Decider,
		}
	}
}
