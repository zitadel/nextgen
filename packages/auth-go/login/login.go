package login

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/telemetry"
)

// ZitadelLoginHook is an own step that can change or refuse a login.
type ZitadelLoginHook interface {
	AfterLogin(ctx context.Context, s session.ZitadelUserSession) (session.ZitadelUserSession, error)
}

// KeySource returns the keys of the issuer.
type KeySource func(ctx context.Context) (*jose.ZitadelKeySet, error)

// ZitadelLoginParts are all helpers of a ZitadelLogin. Sealer and Sessions are
// only needed for web login. Insecure is for http on a loopback address only.
type ZitadelLoginParts struct {
	Config     config.ZitadelAuthConfig
	Services   port.ZitadelServices
	Tokens     *grant.ZitadelTokenClient
	Keys       KeySource
	Algorithms jose.ZitadelStandardAlgorithms
	Dialect    dialect.ZitadelDialect
	Sealer     credential.ZitadelSealer
	Insecure   bool
	Sessions   session.ZitadelUserSessionSource
	Steps      []authorize.ZitadelAuthorizeStep
	Hooks      []ZitadelLoginHook
}

// ZitadelLogin starts and finishes logins.
type ZitadelLogin struct {
	parts    ZitadelLoginParts
	attempts *attemptCookie
}

// NewLogin needs the parts. The configuration must have its defaults.
func NewLogin(parts ZitadelLoginParts) *ZitadelLogin {
	parts.Steps, parts.Hooks = slices.Clone(parts.Steps), slices.Clone(parts.Hooks)
	l := &ZitadelLogin{parts: parts}
	if !parts.Sealer.IsZero() {
		l.attempts = &attemptCookie{sealer: parts.Sealer, clock: parts.Services.Clock, secure: !parts.Insecure}
	}
	return l
}

func (l *ZitadelLogin) metadata(ctx context.Context) (metadata.ZitadelServerMetadata, error) {
	return l.parts.Tokens.Metadata(ctx)
}

func (l *ZitadelLogin) web() error {
	if l.attempts == nil || l.parts.Sessions == nil {
		return l.parts.Config.ValidateWebLogin()
	}
	return nil
}

func (l *ZitadelLogin) origin() *url.URL {
	u, err := url.Parse(l.parts.Config.RedirectURL)
	if err != nil {
		return nil
	}
	return u
}

func (l *ZitadelLogin) returnTo(value string) string {
	if r, ok := ParseReturnTo(value, l.origin()); ok {
		return r.URL().String()
	}
	return l.parts.Config.DefaultReturnTo
}

func (l *ZitadelLogin) steps(o ZitadelLoginStartOptions) []authorize.ZitadelAuthorizeStep {
	r := l.parts.Services.Random
	steps := []authorize.ZitadelAuthorizeStep{
		authorize.NewStateStep(r), authorize.NewPKCEStep(r), authorize.NewIssuerStep(),
		authorize.NewResourceStep(o.Resources...),
		authorize.NewAssuranceStep(o.Assurance, l.parts.Config.MFAAcrValues),
	}
	return append(steps, l.parts.Steps...)
}

// scopes is openid, the configured scopes or offline_access, those of this
// login and those that the dialect needs.
func (l *ZitadelLogin) scopes(o ZitadelLoginStartOptions) []identifier.ZitadelScope {
	configured := l.parts.Config.Scopes
	if len(configured) == 0 {
		configured = []identifier.ZitadelScope{"offline_access"}
	}
	var projects []identifier.ZitadelProjectID
	for _, resource := range o.Resources {
		if p, ok := o.Projects[resource]; ok {
			projects = append(projects, p)
		}
	}
	var out []identifier.ZitadelScope
	for _, list := range [][]identifier.ZitadelScope{{"openid"}, configured, o.Scopes, l.parts.Dialect.Scopes(o.Team, o.IdpHint, projects)} {
		for _, s := range list {
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	return out
}

// guarded are the parameters that no own step can change.
var guarded = [...]string{"response_type", "client_id", "redirect_uri", "scope", "state", "nonce", "code_challenge", "code_challenge_method", "request"}

func (l *ZitadelLogin) prepare(ctx context.Context, o ZitadelLoginStartOptions, redirect string) (*url.URL, loginAttempt, error) {
	server, err := l.metadata(ctx)
	if err != nil {
		return nil, loginAttempt{}, err
	}
	if server.AuthorizationEndpoint == nil {
		return nil, loginAttempt{}, failure.New(failure.CodeServerRefused)
	}
	for resource := range o.Projects {
		if !slices.Contains(o.Resources, resource) {
			return nil, loginAttempt{}, fail.ConfigInvalid("projects")
		}
	}
	request := authorize.ZitadelAuthorizeRequest{Params: url.Values{
		"response_type": {"code"},
		"client_id":     {string(l.parts.Config.ClientID)},
		"redirect_uri":  {redirect},
		"scope":         {strings.Join(ids.Strings(l.scopes(o)), " ")},
	}}
	for name, value := range map[string]string{"login_hint": o.LoginHint, "ui_locales": strings.Join(o.UILocales, " "), "prompt": string(o.Prompt)} {
		if value != "" {
			request.Params.Set(name, value)
		}
	}
	steps := l.steps(o)
	builtIn := len(steps) - len(l.parts.Steps)
	var secured url.Values
	for i, step := range steps {
		if i == builtIn {
			secured = cloneValues(request.Params)
		}
		if request, err = step.Prepare(ctx, request); err != nil {
			return nil, loginAttempt{}, err
		}
	}
	for _, name := range guarded {
		if secured != nil && !slices.Equal(secured[name], request.Params[name]) {
			return nil, loginAttempt{}, fail.ConfigInvalid("authorizeSteps")
		}
	}
	address := *server.AuthorizationEndpoint
	query := address.Query()
	maps.Copy(query, request.Params)
	address.RawQuery = query.Encode()
	return &address, loginAttempt{
		State: request.State, Nonce: request.Nonce, Verifier: request.Verifier,
		ReturnTo: l.returnTo(o.ReturnTo), CreatedAt: l.parts.Services.Clock().Unix(),
		Team: o.Team, Assurance: o.Assurance, Scopes: l.scopes(o),
		Resources: o.Resources, Projects: o.Projects,
	}, nil
}

func cloneValues(v url.Values) url.Values {
	out := url.Values{}
	for name, values := range v {
		out[name] = slices.Clone(values)
	}
	return out
}

// stepNames names the steps for a span. The type of a step of the application
// is not told.
func stepNames(steps []authorize.ZitadelAuthorizeStep) []string {
	names := make([]string, len(steps))
	for i, step := range steps {
		switch step.(type) {
		case authorize.ZitadelStateStep:
			names[i] = "state"
		case authorize.ZitadelPKCEStep:
			names[i] = "pkce"
		case authorize.ZitadelIssuerStep:
			names[i] = "issuer"
		case authorize.ZitadelResourceStep:
			names[i] = "resource"
		case authorize.ZitadelAssuranceStep:
			names[i] = "assurance"
		default:
			names[i] = "custom"
		}
	}
	return names
}

// Start returns the address of the login page and the attempt cookie.
func (l *ZitadelLogin) Start(ctx context.Context, o ZitadelLoginStartOptions) (redirect ZitadelRedirect, err error) {
	ctx, end := observe.Start(ctx, l.parts.Services.Observer, telemetry.SpanLoginStart)
	defer func() {
		end(err, telemetry.ZitadelAttribute{Key: telemetry.AttributeAuthorizeSteps, Value: stepNames(l.steps(o))})
	}()
	if l.parts.Config.ClientID == "" {
		return redirect, failure.New(failure.CodeConfigInvalid, failure.Field("clientId"))
	}
	if err := l.web(); err != nil {
		return redirect, err
	}
	address, attempt, err := l.prepare(ctx, o, l.parts.Config.RedirectURL)
	if err != nil {
		return redirect, err
	}
	cookie, err := l.attempts.write(append(l.attempts.read(o.Previous), attempt))
	if err != nil {
		return redirect, err
	}
	return ZitadelRedirect{Location: address, Cookies: []*http.Cookie{cookie}}, nil
}

// accept checks the callback parameters against the attempt and exchanges the
// code.
func (l *ZitadelLogin) accept(ctx context.Context, params url.Values, attempt loginAttempt, redirect string) (grant.ZitadelTokenSet, jose.ZitadelClaims, error) {
	var none grant.ZitadelTokenSet
	server, err := l.metadata(ctx)
	if err != nil {
		return none, nil, err
	}
	answer := authorize.ZitadelAuthorizeAnswer{
		Params: params, State: attempt.State, Nonce: attempt.Nonce, Verifier: attempt.Verifier,
		Issuer: server.Issuer, IssuerRequired: server.IssuerInResponse,
	}
	for _, step := range l.steps(ZitadelLoginStartOptions{}) {
		if answer, err = step.Accept(ctx, answer); err != nil {
			return none, nil, err
		}
	}
	if code := params.Get("error"); code != "" {
		return none, nil, failure.New(failure.CodeLoginRefused, failure.Server(code, params.Get("error_description")))
	}
	if params.Get("code") == "" {
		return none, nil, failure.New(failure.CodeCallbackInvalid)
	}
	// One use for each attempt, also when the cookie is replayed.
	sum := sha256.Sum256([]byte(attempt.State))
	key := "zitadel:attempt:" + base64.RawURLEncoding.EncodeToString(sum[:])
	added, err := l.parts.Services.Cache.AddIfAbsent(ctx, key, attemptLife)
	if err != nil {
		return none, nil, fail.StoreUnavailable(err)
	}
	if !added {
		return none, nil, failure.New(failure.CodeCallbackInvalid)
	}
	set, err := l.parts.Tokens.Send(ctx, grant.ZitadelCodeGrant{Code: params.Get("code"), RedirectURL: redirect, Verifier: attempt.Verifier, Resources: attempt.Resources})
	if err != nil {
		// Anybody can start a login and send a code that is refused. Such an
		// entry must not stay, or they fill the cache of the replay checks. The
		// cache has no delete, so the entry gets a short life, also when the
		// client is gone by now.
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), l.parts.Services.Timeout)
		defer cancel()
		if putErr := l.parts.Services.Cache.Put(release, key, nil, time.Second); putErr != nil {
			l.parts.Services.Logger.WarnContext(ctx, "a login attempt was not released", "code", failure.CodeOf(putErr))
		}
		return none, nil, err
	}
	if len(set.Scopes) == 0 {
		set.Scopes = slices.Clone(attempt.Scopes)
	}
	claims, err := l.checkIDToken(ctx, set.IDToken, server.Issuer, attempt.Nonce)
	if err != nil {
		return none, nil, err
	}
	if a := attempt.Assurance; !a.IsZero() {
		at, _ := claims.Time("auth_time")
		if !a.Met(claims.String("acr"), claims.Strings("amr"), at, l.parts.Config.MFAAcrValues, l.parts.Services.Clock(), l.parts.Config.Leeway) {
			return none, nil, failure.New(failure.CodeAssuranceRequired)
		}
	}
	if attempt.Team != "" {
		asked := session.ZitadelUserSession{UserID: identifier.ZitadelUserID(claims.String("sub")), Claims: claims, Tokens: set}
		p, err := asked.Principal(l.parts.Dialect)
		if err != nil {
			return none, nil, err
		}
		if p.Team() != attempt.Team {
			return none, nil, failure.New(failure.CodeLoginRefused)
		}
	}
	return set, claims, nil
}

func (l *ZitadelLogin) checkIDToken(ctx context.Context, token credential.ZitadelIDToken, issuer identifier.ZitadelIssuer, nonce string) (jose.ZitadelClaims, error) {
	parsed, err := jose.Parse(token.Reveal())
	if err != nil {
		return nil, err
	}
	if err := parsed.CheckHeader(l.parts.Algorithms); err != nil {
		return nil, err
	}
	keys, err := l.parts.Keys(ctx)
	if err != nil {
		return nil, err
	}
	found, err := keys.Keys(ctx, identifier.ZitadelKeyID(parsed.Header.String("kid")), parsed.Header.String("alg"))
	if err != nil {
		return nil, err
	}
	err = failure.New(failure.CodeTokenInvalid)
	for _, key := range found {
		if err = parsed.Verify(key, l.parts.Algorithms); err == nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	c := parsed.Claims
	if err := c.CheckTime(l.parts.Services.Clock(), l.parts.Config.Leeway); err != nil {
		return nil, err
	}
	client := string(l.parts.Config.ClientID)
	audiences := c.Strings("aud")
	party, hasParty := c["azp"]
	if c.String("iss") != string(issuer) || !slices.Contains(audiences, client) ||
		hasParty && party != client || c.String("nonce") != nonce || c.String("sub") == "" {
		return nil, failure.New(failure.CodeTokenInvalid)
	}
	return c, nil
}

// protocolClaims are not needed after the check and only grow the session.
var protocolClaims = [...]string{"nonce", "at_hash", "c_hash", "iss", "aud", "exp", "iat", "nbf", "jti", "azp"}

func (l *ZitadelLogin) newSession(set grant.ZitadelTokenSet, claims jose.ZitadelClaims) (session.ZitadelUserSession, error) {
	var id [32]byte
	if _, err := io.ReadFull(l.parts.Services.Random, id[:]); err != nil {
		return session.ZitadelUserSession{}, fail.ConfigInvalid("random", failure.Cause(err))
	}
	for _, name := range protocolClaims {
		delete(claims, name)
	}
	now := l.parts.Services.Clock().UTC()
	s := session.ZitadelUserSession{
		ID:              identifier.ZitadelSessionID(base64.RawURLEncoding.EncodeToString(id[:])),
		UserID:          identifier.ZitadelUserID(claims.String("sub")),
		ServerSessionID: identifier.ZitadelServerSessionID(claims.String("sid")),
		ACR:             claims.String("acr"),
		AMR:             claims.Strings("amr"),
		Claims:          claims,
		Tokens:          set,
		CreatedAt:       now,
		LastUsed:        now,
	}
	if at, ok := claims.Time("auth_time"); ok {
		s.AuthTime = at.UTC()
	}
	p, err := s.Principal(l.parts.Dialect)
	if err != nil {
		return s, err
	}
	s.Team, s.Actor = p.Team(), p.Actor()
	return s, nil
}

// Finish reads the callback, checks it, exchanges the code, runs the hooks and
// saves the session.
func (l *ZitadelLogin) Finish(r *http.Request) (result ZitadelLoginResult, err error) {
	ctx, end := observe.Start(r.Context(), l.parts.Services.Observer, telemetry.SpanLoginCallback)
	defer func() { end(err) }()
	if err := l.web(); err != nil {
		return result, err
	}
	params := r.URL.Query()
	attempts := l.attempts.read(r.Cookies())
	i := slices.IndexFunc(attempts, func(a loginAttempt) bool { return a.State == params.Get("state") })
	if i < 0 {
		return result, failure.New(failure.CodeCallbackInvalid)
	}
	attempt := attempts[i]
	set, claims, err := l.accept(ctx, params, attempt, l.parts.Config.RedirectURL)
	if err != nil {
		return result, err
	}
	s, err := l.newSession(set, claims)
	if err != nil {
		return result, err
	}
	// AccessTokenFor gives tokens only for these resources.
	for _, resource := range attempt.Resources {
		s = s.WithResourceTokens(resource, grant.ZitadelTokenSet{})
	}
	s.ResourceProjects = attempt.Projects
	for _, hook := range l.parts.Hooks {
		before := s
		if s, err = hook.AfterLogin(ctx, s); err != nil {
			if failure.CodeOf(err) == "" {
				err = failure.New(failure.CodeLoginRefused, failure.Cause(err))
			}
			return result, err
		}
		// A hook adds to a session. It cannot make it the one of another login.
		if s.UserID != before.UserID || s.ServerSessionID != before.ServerSessionID || !reflect.DeepEqual(s.Tokens, before.Tokens) {
			return result, fail.ConfigInvalid("loginHooks")
		}
	}
	cookies, err := l.parts.Sessions.Save(ctx, s)
	if err != nil {
		return result, err
	}
	cleared, err := l.attempts.write(slices.Delete(attempts, i, i+1))
	if err != nil {
		return result, err
	}
	returnTo, err := url.Parse(l.returnTo(attempt.ReturnTo))
	if err != nil {
		return result, failure.New(failure.CodeCallbackInvalid)
	}
	return ZitadelLoginResult{Session: s, Cookies: append(cookies, cleared), ReturnTo: returnTo}, nil
}

// ZitadelLoopbackLogin logs in a command-line tool through the browser of the
// same computer (RFC 8252).
type ZitadelLoopbackLogin struct{ login *ZitadelLogin }

// NewLoopbackLogin needs the login.
func NewLoopbackLogin(l *ZitadelLogin) *ZitadelLoopbackLogin { return &ZitadelLoopbackLogin{login: l} }

type loopback struct {
	options ZitadelLoginStartOptions
	timeout time.Duration
}

// ZitadelLoopbackOption changes one loopback login.
type ZitadelLoopbackOption func(*loopback)

// WithRequest sets the options of the login.
func WithRequest(o ZitadelLoginStartOptions) ZitadelLoopbackOption {
	return func(l *loopback) { l.options = o }
}

// WithTimeout sets how long the tool waits for the browser.
func WithTimeout(d time.Duration) ZitadelLoopbackOption {
	return func(l *loopback) { l.timeout = d }
}

// Login opens the browser with open and waits for the answer on a port of the
// loopback address.
func (l *ZitadelLoopbackLogin) Login(ctx context.Context, open func(string) error, opts ...ZitadelLoopbackOption) (grant.ZitadelTokenSet, error) {
	o := loopback{timeout: 5 * time.Minute}
	for _, opt := range opts {
		opt(&o)
	}
	var none grant.ZitadelTokenSet
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return none, fail.ConfigInvalid("loopback", failure.Cause(err))
	}
	redirect := "http://" + listener.Addr().String() + "/callback"
	address, attempt, err := l.login.prepare(ctx, o.options, redirect)
	if err != nil {
		_ = listener.Close()
		return none, err
	}
	answers := make(chan url.Values, 1)
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Other requests to the port do not end the login.
		if r.URL.Path != "/callback" || r.URL.Query().Get("state") != attempt.State {
			http.NotFound(w, r)
			return
		}
		select {
		case answers <- r.URL.Query():
		default:
		}
		_, _ = io.WriteString(w, "You can close this window and return to the terminal.\n")
	})}
	go func() { _ = server.Serve(listener) }()
	defer func() {
		shutdown, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()
		_ = server.Shutdown(shutdown)
	}()
	if err := open(address.String()); err != nil {
		return none, failure.New(failure.CodeLoginRefused, failure.Cause(err))
	}
	select {
	case params := <-answers:
		set, _, err := l.login.accept(ctx, params, attempt, redirect)
		return set, err
	case <-ctx.Done():
		return none, failure.New(failure.CodeTryAgain, failure.Cause(ctx.Err()))
	}
}
