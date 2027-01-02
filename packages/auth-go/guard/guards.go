package guard

import (
	"context"
	"mime"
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
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/binding"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/deciders"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/telemetry"
)

// ZitadelGuardParts are the helpers of the built-in guards.
type ZitadelGuardParts struct {
	Sessions *session.ZitadelSessions
	// Login starts the login of a user without a session. Nil answers 401.
	Login     *login.ZitadelLogin
	Dialect   dialect.ZitadelDialect
	Verifier  dialect.ZitadelTokenVerifier
	Clock     func() time.Time
	Leeway    time.Duration
	MFAValues []string
	// Observer is told about each decision. It can be nil.
	Observer port.ZitadelObserver
	// Decider answers actions and questions about objects. It can be nil.
	Decider permission.ZitadelDecider
	// LoginPath is the login page of the hosted mode, or empty. A user without
	// a session goes there, with SignIn in the query.
	LoginPath string
	SignIn    config.ZitadelSignInOptions
	// owner tells the guards of one instance apart. NewGuards sets it.
	owner *byte
}

func init() {
	bridge.GuardsOwner = func(guards any) any {
		if g, ok := guards.(*ZitadelGuards); ok {
			return g.parts.owner
		}
		return nil
	}
}

type options struct {
	callers   []dialect.ZitadelPrincipalKind
	called    bool
	expect    *dialect.ZitadelExpectation
	team      identifier.ZitadelTeamID
	teamGiven bool
	address   identifier.ZitadelResourceURL
	proofs    []proof.ZitadelProofChecker
	proved    bool
}

// ZitadelGuardOption changes a reject or a role guard. A guard refuses an
// option that it does not use with config_invalid.
type ZitadelGuardOption func(*options)

// WithCallers sets the kinds of caller that pass. The default is users only.
func WithCallers(kinds ...dialect.ZitadelPrincipalKind) ZitadelGuardOption {
	return func(o *options) { o.callers, o.called = slices.Clone(kinds), true }
}

// WithExpectation sets the issuer and audiences of accepted tokens.
func WithExpectation(e dialect.ZitadelExpectation) ZitadelGuardOption {
	return func(o *options) { o.expect = &e }
}

// WithProofs checks proofs, such as DPoP, on the tokens of a reject guard. It
// needs the public address of the API and an expectation.
func WithProofs(address identifier.ZitadelResourceURL, checkers ...proof.ZitadelProofChecker) ZitadelGuardOption {
	return func(o *options) {
		o.address, o.proofs, o.proved = address, append(o.proofs, checkers...), true
	}
}

// InTeam asks for a role in this team, not in the active one.
func InTeam(team identifier.ZitadelTeamID) ZitadelGuardOption {
	return func(o *options) { o.team, o.teamGiven = team, true }
}

func read(opts []ZitadelGuardOption) options {
	o := options{callers: []dialect.ZitadelPrincipalKind{dialect.UserKind()}}
	for _, f := range opts {
		f(&o)
	}
	return o
}

// sessionResult reads the session of the request: the one that an earlier step
// put into the context, or the one of the session source.
func sessionResult(p ZitadelGuardParts, r *http.Request) (result ZitadelGuardResult, found bool) {
	var s session.ZitadelUserSession
	var cookies []*http.Cookie
	if binding.Carries(r) {
		return result, false
	}
	s, found = session.From(r.Context())
	if found && p.Sessions != nil && bridge.ForeignSession(s, p.Sessions) {
		s, found = session.ZitadelUserSession{}, false
	}
	if !found {
		if p.Sessions == nil {
			return result, false
		}
		checked, err := requestctx.Checked(r.Context(), p.Sessions)
		if !checked {
			s, found, cookies, err = p.Sessions.Fresh(r)
		}
		if err != nil {
			return Refuse(codeOf(err).HTTPStatus(), codeOf(err), WithCause(err)), true
		}
		if !found {
			return ZitadelGuardResult{cookies: cookies}, false
		}
	}
	switch _, err := s.AccessToken(); failure.CodeOf(err) {
	case "":
	case failure.CodeLoginRequired, failure.CodeRenewalRefused:
		return ZitadelGuardResult{cookies: cookies}, false
	default:
		return Refuse(codeOf(err).HTTPStatus(), codeOf(err), WithCause(err)).WithCookies(cookies...), true
	}
	principal, err := s.Principal(p.Dialect)
	if err != nil {
		return Refuse(http.StatusUnauthorized, codeOf(err), WithCause(err)), true
	}
	if refused, cross := crossSite(p.Sessions, r); cross {
		return refused.WithCookies(cookies...), true
	}
	return Proceed(principal, &s).WithCookies(cookies...), true
}

// crossSite refuses a write that another site made. The browser names the site
// of a request, and without that the origin must have the host of the
// application, which in the hosted mode can come from a trusted proxy.
func crossSite(sessions *session.ZitadelSessions, r *http.Request) (ZitadelGuardResult, bool) {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return ZitadelGuardResult{}, false
	}
	host := r.Host
	if public, hosted := bridge.SessionsHost(sessions, r); hosted {
		host = public
	}
	own := false
	switch site, origin := r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Origin"); {
	case site != "":
		own = site == "same-origin" || site == "none"
	case origin == "":
		own = true
	default:
		u, err := url.Parse(origin)
		own = err == nil && strings.EqualFold(u.Host, host)
	}
	if own {
		return ZitadelGuardResult{}, false
	}
	return Refuse(http.StatusForbidden, failure.CodePermissionMissing), true
}

func codeOf(err error) failure.ZitadelErrorCode {
	if code := failure.CodeOf(err); code != "" {
		return code
	}
	return failure.CodeTryAgain
}

// ZitadelLoginGuard sends users without a session to the login page.
type ZitadelLoginGuard struct{ parts ZitadelGuardParts }

// NewLogin needs the parts.
func NewLogin(parts ZitadelGuardParts) *ZitadelLoginGuard {
	return &ZitadelLoginGuard{parts: parts}
}

// NewLoginWithSignIn replaces the sign-in options of the settings for one login
// guard. Only the hosted mode reads them, so it needs a login path.
func NewLoginWithSignIn(parts ZitadelGuardParts, signIn config.ZitadelSignInOptions) (*ZitadelLoginGuard, error) {
	if parts.LoginPath == "" {
		return nil, fail.ConfigInvalid("signIn")
	}
	parts.SignIn = signIn
	return NewLogin(parts), nil
}

// Decide passes a session and redirects a browser that has none.
func (g *ZitadelLoginGuard) Decide(r *http.Request) ZitadelGuardResult {
	return observed(g.parts.Observer, "login", r, g.decide)
}

func (g *ZitadelLoginGuard) decide(r *http.Request) ZitadelGuardResult {
	result, found := sessionResult(g.parts, r)
	if found {
		return result
	}
	if g.parts.LoginPath != "" {
		return hostedLogin(g.parts, r).WithCookies(result.cookies...)
	}
	// Only a page load can go to the login page and come back.
	if g.parts.Login == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return Refuse(http.StatusUnauthorized, failure.CodeLoginRequired).WithCookies(result.cookies...)
	}
	return startLogin(g.parts, r, authorize.ZitadelAssurance{}).WithCookies(result.cookies...)
}

// samePath compares two paths without their trailing slashes.
func samePath(a, b string) bool { return strings.TrimRight(a, "/") == strings.TrimRight(b, "/") }

// loop answers a guard that would redirect a page to itself.
func loop(field string) ZitadelGuardResult {
	err := fail.ConfigInvalid(field)
	return Refuse(http.StatusInternalServerError, failure.CodeConfigInvalid, WithCause(err))
}

// hostedLogin sends a page load to the login page of the application.
func hostedLogin(p ZitadelGuardParts, r *http.Request) ZitadelGuardResult {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return Refuse(http.StatusUnauthorized, failure.CodeLoginRequired)
	}
	if err := p.SignIn.Validate(); err != nil {
		return Refuse(http.StatusInternalServerError, failure.CodeConfigInvalid, WithCause(err))
	}
	page := login.LoginPageURL(p.LoginPath, r.URL, p.SignIn)
	// The login page itself is behind this guard.
	if samePath(page.Path, r.URL.Path) {
		return loop("loginPath")
	}
	return Redirect(login.ZitadelRedirect{Location: page})
}

func startLogin(p ZitadelGuardParts, r *http.Request, assurance authorize.ZitadelAssurance) ZitadelGuardResult {
	returnTo := &url.URL{Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: r.URL.RawQuery}
	redirectTo, err := p.Login.Start(r.Context(), login.ZitadelLoginStartOptions{
		ReturnTo: returnTo.String(), Assurance: assurance, Previous: r.Cookies(),
	})
	if err != nil {
		return Refuse(codeOf(err).HTTPStatus(), codeOf(err), WithCause(err))
	}
	return Redirect(redirectTo)
}

// ZitadelRejectGuard answers 401 or 403 instead of redirecting.
type ZitadelRejectGuard struct {
	parts    ZitadelGuardParts
	verifier dialect.ZitadelTokenVerifier
	options  options
	// address is the public address of the API, or nil without proofs.
	address *url.URL
	// tokenOnly is a guard without sessions, also without one that a middleware
	// put into the context.
	tokenOnly bool
}

// NewReject accepts an access token when an expectation is set. It takes no
// session, which NewSessionReject does. The caller kind service needs an
// expectation.
func NewReject(verifier dialect.ZitadelTokenVerifier, opts ...ZitadelGuardOption) (*ZitadelRejectGuard, error) {
	g, err := newReject(ZitadelGuardParts{}, verifier, opts)
	if g != nil {
		g.tokenOnly = true
	}
	return g, err
}

// NewSessionReject is NewReject that also accepts sessions of the parts. A
// write with a session must come from the application itself.
func NewSessionReject(parts ZitadelGuardParts, opts ...ZitadelGuardOption) (*ZitadelRejectGuard, error) {
	return newReject(parts, parts.Verifier, opts)
}

func newReject(parts ZitadelGuardParts, verifier dialect.ZitadelTokenVerifier, opts []ZitadelGuardOption) (*ZitadelRejectGuard, error) {
	o := read(opts)
	if o.teamGiven {
		return nil, fail.ConfigInvalid("team")
	}
	if len(o.callers) == 0 {
		return nil, fail.ConfigInvalid("callers")
	}
	if o.expect != nil {
		if verifier == nil {
			return nil, fail.ConfigInvalid("verifier")
		}
		if err := o.expect.Validate(); err != nil {
			return nil, err
		}
	} else if slices.Contains(o.callers, dialect.ServiceKind()) {
		return nil, fail.ConfigInvalid("expectation")
	}
	g := &ZitadelRejectGuard{parts: parts, verifier: verifier, options: o}
	if o.proved {
		u, err := url.Parse(string(o.address))
		if err != nil || !wire.Secure(u) || u.User != nil || o.expect == nil || len(o.proofs) == 0 || slices.Contains(o.proofs, nil) {
			return nil, fail.ConfigInvalid("proofs")
		}
		g.address = u
	}
	return g, nil
}

func (g *ZitadelRejectGuard) unauthorized(scheme, errorName string, code failure.ZitadelErrorCode, cause error, header http.Header) ZitadelGuardResult {
	status := http.StatusUnauthorized
	if errorName == "invalid_request" {
		status = http.StatusBadRequest
	}
	opts := []ZitadelRefuseOption{WithCause(cause)}
	for _, c := range binding.Challenges(failure.ZitadelChallenge{Error: errorName}, scheme, g.options.proofs) {
		opts = append(opts, WithChallenge(c))
	}
	return Refuse(status, code, opts...).WithHeaders(header)
}

// Decide passes a caller of an accepted kind.
func (g *ZitadelRejectGuard) Decide(r *http.Request) ZitadelGuardResult {
	return observed(g.parts.Observer, "reject", r, g.decide)
}

func (g *ZitadelRejectGuard) decide(r *http.Request) ZitadelGuardResult {
	if g.options.expect != nil {
		value, scheme, err := binding.Token(r)
		if err != nil {
			return g.unauthorized(scheme, "invalid_request", codeOf(err), err, nil)
		}
		if scheme != "" {
			return g.token(r, scheme, value)
		}
	}
	var result ZitadelGuardResult
	var found bool
	if !g.tokenOnly {
		result, found = sessionResult(g.parts, r)
	}
	if !found {
		opts := []ZitadelRefuseOption{}
		for _, c := range binding.Challenges(failure.ZitadelChallenge{}, "", g.options.proofs) {
			opts = append(opts, WithChallenge(c))
		}
		return Refuse(http.StatusUnauthorized, failure.CodeLoginRequired, opts...).WithCookies(result.cookies...)
	}
	return g.pass(result)
}

// again decides about a caller that an earlier guard of All has checked. The
// expectation and the kinds of this guard apply too.
func (g *ZitadelRejectGuard) again(r *http.Request, c checkedCaller) ZitadelGuardResult {
	if g.options.expect != nil {
		value, scheme, err := binding.Token(r)
		if err != nil {
			return g.unauthorized(scheme, "invalid_request", codeOf(err), err, nil)
		}
		if scheme != "" {
			if _, refused, ok := g.verify(r, scheme, value); !ok {
				return refused
			}
		}
	}
	return g.pass(Proceed(c.principal, c.session))
}

func (g *ZitadelRejectGuard) verify(r *http.Request, scheme, value string) (dialect.ZitadelPrincipal, ZitadelGuardResult, bool) {
	var none dialect.ZitadelPrincipal
	token, err := credential.NewAccessToken(value)
	if err != nil {
		return none, g.unauthorized(scheme, "invalid_token", codeOf(err), err, nil), false
	}
	principal, err := g.verifier.Verify(r.Context(), token, *g.options.expect)
	if failure.CodeOf(err) == failure.CodeServerUnavailable || failure.CodeOf(err) == failure.CodeStoreUnavailable {
		return none, Refuse(http.StatusServiceUnavailable, codeOf(err), WithCause(err)), false
	}
	if err != nil {
		return none, g.unauthorized(scheme, "invalid_token", codeOf(err), err, nil), false
	}
	return principal, ZitadelGuardResult{}, true
}

func (g *ZitadelRejectGuard) token(r *http.Request, scheme, value string) ZitadelGuardResult {
	principal, refusedToken, ok := g.verify(r, scheme, value)
	if !ok {
		return refusedToken
	}
	checked := r
	if g.address != nil {
		checked = binding.Public(r, g.address)
	}
	header, refused := binding.Check(checked, scheme, principal.Claims(), g.options.proofs)
	// A checker that reads the body leaves it readable for the handler.
	r.Body, r.GetBody = checked.Body, checked.GetBody
	if refused != nil {
		if refused.Status != http.StatusUnauthorized {
			return Refuse(refused.Status, refused.Code, WithCause(refused.Cause))
		}
		return g.unauthorized(scheme, refused.Name, refused.Code, refused.Cause, header)
	}
	return g.pass(Proceed(principal, nil).WithHeaders(header))
}

func (g *ZitadelRejectGuard) pass(result ZitadelGuardResult) ZitadelGuardResult {
	if p, ok := result.Principal(); result.Allowed() && (!ok || !slices.Contains(g.options.callers, p.Kind())) {
		return Refuse(http.StatusForbidden, failure.CodePermissionMissing).WithCookies(result.cookies...)
	}
	return result
}

// checkedCaller is the caller that an earlier guard of All has checked. Only
// All sets it: a principal that a middleware put into the context never
// replaces a guard.
type checkedCaller struct {
	principal dialect.ZitadelPrincipal
	session   *session.ZitadelUserSession
	// owner is the instance whose guard checked the principal.
	owner any
	// passed are the guards that authenticated and passed, each with what it
	// found.
	passed []passedGuard
}

type passedGuard struct {
	guard     ZitadelGuard
	principal dialect.ZitadelPrincipal
	session   *session.ZitadelUserSession
}

type checkedCallerKey struct{}

// authenticating is the guard that finds the caller for g, inside the guards
// that only check the caller.
func authenticating(g ZitadelGuard) ZitadelGuard {
	switch w := g.(type) {
	case *ZitadelPermissionGuard:
		return authenticating(w.inner)
	case *ZitadelAssuranceGuard:
		return authenticating(w.inner)
	case *ZitadelActorGuard:
		return authenticating(w.inner)
	case *ZitadelAllGuards:
		return authenticating(w.guards[0])
	}
	return g
}

// same reports the very same guard. A guard of the application that is not a
// pointer is never the same, because it need not be comparable.
func same(a, b ZitadelGuard) bool {
	return a != nil && reflect.TypeOf(a).Kind() == reflect.Pointer && a == b
}

// finderOf is the instance that found the caller of the result, or nil.
func finderOf(g ZitadelGuard, result ZitadelGuardResult) any {
	if result.owner != nil {
		return result.owner
	}
	return ownerOf(g)
}

// ownerOf is the instance that made the guard, or nil.
func ownerOf(g ZitadelGuard) any {
	switch w := g.(type) {
	case *ZitadelLoginGuard:
		return w.parts.owner
	case *ZitadelRejectGuard:
		return w.parts.owner
	case *ZitadelPermissionGuard:
		return ownerOf(w.inner)
	case *ZitadelAssuranceGuard:
		return ownerOf(w.inner)
	case *ZitadelActorGuard:
		return ownerOf(w.inner)
	case *ZitadelAllGuards:
		return ownerOf(w.guards[0])
	}
	if bridge.ResourceOwner != nil {
		return bridge.ResourceOwner(g)
	}
	return nil
}

// otherCaller answers a guard that found another caller than an earlier one.
func otherCaller(result ZitadelGuardResult) ZitadelGuardResult {
	return Refuse(http.StatusForbidden, failure.CodePermissionMissing).WithCookies(result.cookies...)
}

// current decides with inner, which finds the caller of the request. Inside All
// it refuses a caller other than the one that All returns.
func current(inner ZitadelGuard, r *http.Request) ZitadelGuardResult {
	result := find(inner, r)
	c, checked := r.Context().Value(checkedCallerKey{}).(checkedCaller)
	if checked && !c.principal.IsZero() && result.Allowed() && !result.principal.IsZero() && !sameCaller(c.principal, result.principal) {
		return otherCaller(result)
	}
	return result
}

// find gives the caller for current. A caller that an earlier guard of All found
// is reused only by guards of the same instance.
func find(inner ZitadelGuard, r *http.Request) ZitadelGuardResult {
	c, checked := r.Context().Value(checkedCallerKey{}).(checkedCaller)
	mine := checked && !c.principal.IsZero() && c.owner == ownerOf(inner)
	// The guard that already passed in this All does not authenticate twice,
	// because a proof works once. Any other guard always runs.
	for _, p := range c.passed {
		if same(p.guard, inner) {
			return Proceed(p.principal, p.session)
		}
	}
	switch g := inner.(type) {
	case nil:
		// Without an inner guard the caller comes from the request.
		if checked && !c.principal.IsZero() {
			return Proceed(c.principal, c.session)
		}
		p, ok := PrincipalFrom(r.Context())
		if !ok {
			return Refuse(http.StatusUnauthorized, failure.CodeLoginRequired)
		}
		var s *session.ZitadelUserSession
		if found, ok := session.From(r.Context()); ok {
			if refused, cross := crossSite(nil, r); cross {
				return refused
			}
			s = &found
		}
		return Proceed(p, s)
	// A login guard only reads the session, which an earlier one did.
	case *ZitadelLoginGuard:
		if mine {
			return Proceed(c.principal, c.session)
		}
	// Without proofs a token can be checked again. A guard with proofs checks
	// them itself.
	case *ZitadelRejectGuard:
		if mine && len(g.options.proofs) == 0 && (!g.tokenOnly || c.session == nil) {
			return g.again(r, c)
		}
		if _, scheme, err := binding.Token(r); mine && err == nil && scheme == "" && !g.tokenOnly && c.session != nil {
			return g.pass(Proceed(c.principal, c.session))
		}
	}
	// A built-in inner guard is part of this decision and not a second one.
	if part, ok := inner.(interface {
		decide(r *http.Request) ZitadelGuardResult
	}); ok {
		return part.decide(r)
	}
	return inner.Decide(r)
}

func observed(observer port.ZitadelObserver, name string, r *http.Request, decide func(*http.Request) ZitadelGuardResult) ZitadelGuardResult {
	ctx, end := observe.Start(r.Context(), observer, telemetry.SpanGuardDecide)
	observedRequest := r.WithContext(ctx)
	result := decide(observedRequest)
	// A checker that reads the body leaves it readable for the handler.
	r.Body, r.GetBody = observedRequest.Body, observedRequest.GetBody
	outcome := "refuse"
	switch result.outcome {
	case proceed:
		outcome = "proceed"
	case redirect:
		outcome = "redirect"
	}
	cause := result.cause
	if cause == nil && result.outcome == refuse && result.code != "" {
		cause = failure.New(result.code)
	}
	end(cause,
		telemetry.ZitadelAttribute{Key: telemetry.AttributeGuardName, Value: name},
		telemetry.ZitadelAttribute{Key: telemetry.AttributeGuardResult, Value: outcome})
	return result
}

// ZitadelPermissionGuard passes callers that have a permission.
type ZitadelPermissionGuard struct {
	inner    ZitadelGuard
	role     identifier.ZitadelRole
	observer port.ZitadelObserver
	team     identifier.ZitadelTeamID
	given    bool
	// A guard of NewPermission asks a question instead of reading a role.
	subject permission.ZitadelSubject
	options []permission.ZitadelQuestionOption
	decider permission.ZitadelDecider
}

// NewPermission asks for a role, a scope or an action, also on one object,
// after inner has found the caller. An action or an object needs a decider of
// the application.
func NewPermission(parts ZitadelGuardParts, inner ZitadelGuard, subject permission.ZitadelSubject, opts ...permission.ZitadelQuestionOption) (*ZitadelPermissionGuard, error) {
	if subject == nil {
		return nil, fail.ConfigInvalid("subject")
	}
	var q permission.ZitadelQuestion
	for _, o := range opts {
		o(&q)
	}
	switch v := subject.(type) {
	case permission.ZitadelAction:
		if v == "" {
			return nil, fail.ConfigInvalid("action")
		}
		if parts.Decider == nil || !deciders.Answers(parts.Decider, "action") {
			return nil, fail.ConfigInvalid("decider")
		}
	case permission.Role:
		if v == "" {
			return nil, fail.ConfigInvalid("role")
		}
	case permission.Scope:
		if v == "" {
			return nil, fail.ConfigInvalid("scope")
		}
	}
	if o := q.Object; o != nil {
		if o.Type == "" || o.ID == "" {
			return nil, fail.ConfigInvalid("object")
		}
		if _, action := subject.(permission.ZitadelAction); !action {
			return nil, fail.ConfigInvalid("object")
		}
	}
	// A scope is read from the token, which has no teams.
	if _, scope := subject.(permission.Scope); scope && q.Team != "" && !deciders.Answers(parts.Decider, "scope") {
		return nil, fail.ConfigInvalid("team")
	}
	return &ZitadelPermissionGuard{inner: inner, observer: parts.Observer, subject: subject, options: slices.Clone(opts), decider: parts.Decider}, nil
}

// Permission asks for a role, a scope or an action of a logged-in user.
func (g *ZitadelGuards) Permission(subject permission.ZitadelSubject, opts ...permission.ZitadelQuestionOption) (*ZitadelPermissionGuard, error) {
	return NewPermission(g.parts, g.Login(), subject, opts...)
}

// NewRole checks the role after inner has found the caller.
func NewRole(inner ZitadelGuard, role identifier.ZitadelRole, opts ...ZitadelGuardOption) (*ZitadelPermissionGuard, error) {
	o := read(opts)
	if role == "" {
		return nil, fail.ConfigInvalid("role")
	}
	switch {
	case o.teamGiven && o.team == "":
		return nil, fail.ConfigInvalid("team")
	case o.called:
		return nil, fail.ConfigInvalid("callers")
	case o.expect != nil:
		return nil, fail.ConfigInvalid("expectation")
	case o.proved:
		return nil, fail.ConfigInvalid("proofs")
	}
	var observer port.ZitadelObserver
	if part, ok := inner.(*ZitadelLoginGuard); ok {
		observer = part.parts.Observer
	}
	return &ZitadelPermissionGuard{inner: inner, role: role, team: o.team, given: o.teamGiven, observer: observer}, nil
}

// Decide answers 403 without the role.
func (g *ZitadelPermissionGuard) Decide(r *http.Request) ZitadelGuardResult {
	return observed(g.observer, "role", r, g.decide)
}

// browserPage reports whether the request is a page load of a browser: a GET or
// HEAD that has no Authorization header and accepts text/html.
func browserPage(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if len(r.Header.Values("Authorization")) > 0 {
		return false
	}
	for _, accept := range r.Header.Values("Accept") {
		for part := range strings.SplitSeq(accept, ",") {
			if media, _, _ := mime.ParseMediaType(part); media == "text/html" {
				return true
			}
		}
	}
	return false
}

// browserRedirect keeps the redirect to the login page of a browser page load.
// Any other request without a session is refused with 401 and a WWW-Authenticate
// challenge, whether the login guard would have redirected it or refused it.
func browserRedirect(r *http.Request, result ZitadelGuardResult) ZitadelGuardResult {
	missing := result.outcome == refuse && result.status == http.StatusUnauthorized && result.code == failure.CodeLoginRequired
	if browserPage(r) || (result.outcome != redirect && !missing) {
		return result
	}
	challenges := binding.Challenges(failure.ZitadelChallenge{}, "", nil)
	opts := make([]ZitadelRefuseOption, 0, len(challenges))
	for _, c := range challenges {
		opts = append(opts, WithChallenge(c))
	}
	return Refuse(http.StatusUnauthorized, failure.CodeLoginRequired, opts...).WithCookies(result.cookies...)
}

func (g *ZitadelPermissionGuard) decide(r *http.Request) ZitadelGuardResult {
	result := browserRedirect(r, current(g.inner, r))
	p, ok := result.Principal()
	if !result.Allowed() {
		return result
	}
	if g.subject != nil {
		return g.ask(r, result, p, ok)
	}
	team := g.team
	if !g.given {
		team = p.Team()
	}
	if !ok || team == "" || !p.HasRole(g.role, team) {
		return Refuse(http.StatusForbidden, failure.CodePermissionMissing).WithCookies(result.cookies...)
	}
	return result
}

// ask denies when the decider says no or cannot answer.
func (g *ZitadelPermissionGuard) ask(r *http.Request, result ZitadelGuardResult, p dialect.ZitadelPrincipal, known bool) ZitadelGuardResult {
	if known {
		q := permission.ZitadelQuestion{Principal: p, Subject: g.subject}
		for _, o := range g.options {
			o(&q)
		}
		answers, err := permission.Decide(r.Context(), g.decider, []permission.ZitadelQuestion{q})
		if code := failure.CodeOf(err); code == failure.CodeServerUnavailable || code == failure.CodeStoreUnavailable {
			return Refuse(http.StatusServiceUnavailable, code, WithCause(err)).WithCookies(result.cookies...)
		}
		if err == nil && answers[0].Allowed {
			return result
		}
		if err != nil {
			return Refuse(http.StatusForbidden, failure.CodePermissionMissing, WithCause(err)).WithCookies(result.cookies...)
		}
	}
	return Refuse(http.StatusForbidden, failure.CodePermissionMissing).WithCookies(result.cookies...)
}

// ZitadelAssuranceGuard asks for a stronger or newer login (RFC 9470).
type ZitadelAssuranceGuard struct {
	parts     ZitadelGuardParts
	inner     ZitadelGuard
	assurance authorize.ZitadelAssurance
}

// NewStepUp checks the login after inner has found the caller.
func NewStepUp(parts ZitadelGuardParts, inner ZitadelGuard, assurance authorize.ZitadelAssurance) (*ZitadelAssuranceGuard, error) {
	if assurance.IsZero() || parts.Clock == nil {
		return nil, fail.ConfigInvalid("assurance")
	}
	return &ZitadelAssuranceGuard{parts: parts, inner: inner, assurance: assurance}, nil
}

// Decide sends a browser to a new login, and answers a token with the
// challenge of RFC 9470.
func (g *ZitadelAssuranceGuard) Decide(r *http.Request) ZitadelGuardResult {
	return observed(g.parts.Observer, "step_up", r, g.decide)
}

func (g *ZitadelAssuranceGuard) decide(r *http.Request) ZitadelGuardResult {
	result := current(g.inner, r)
	if !result.Allowed() {
		return browserRedirect(r, result)
	}
	p, _ := result.Principal()
	if g.assurance.Met(p.ACR(), p.AMR(), p.AuthTime(), g.parts.MFAValues, g.parts.Clock(), g.parts.Leeway) {
		return result
	}
	if _, isSession := result.Session(); isSession && g.parts.Login != nil && browserPage(r) {
		return startLogin(g.parts, r, g.assurance).WithCookies(result.cookies...)
	}
	challenge := failure.ZitadelChallenge{Error: "insufficient_user_authentication", ACRValues: g.assurance.ACRValues}
	if len(challenge.ACRValues) == 0 && g.assurance.MFA {
		challenge.ACRValues = g.parts.MFAValues
	}
	if seconds := int(g.assurance.MaxAge / time.Second); seconds > 0 {
		challenge.MaxAgeSeconds = &seconds
	}
	return Refuse(http.StatusUnauthorized, failure.CodeAssuranceRequired, WithChallenge(challenge)).WithCookies(result.cookies...)
}

// ZitadelAllGuards passes a request that every one of its guards passes.
type ZitadelAllGuards struct{ guards []ZitadelGuard }

// All passes a request that every guard passes, all of them for one caller. The
// first refusal wins, and a guard that finds another caller than an earlier one
// refuses with 403.
func All(guards ...ZitadelGuard) (*ZitadelAllGuards, error) {
	if len(guards) == 0 || slices.Contains(guards, nil) {
		return nil, fail.ConfigInvalid("guards")
	}
	return &ZitadelAllGuards{slices.Clone(guards)}, nil
}

// Decide gives the first refusal.
func (a *ZitadelAllGuards) Decide(r *http.Request) ZitadelGuardResult {
	var out ZitadelGuardResult
	out.outcome = proceed
	base := r.Context()
	checked, _ := base.Value(checkedCallerKey{}).(checkedCaller)
	for _, g := range a.guards {
		result := g.Decide(r)
		if !result.Allowed() {
			return result.WithCookies(out.cookies...)
		}
		if !checked.principal.IsZero() && !result.principal.IsZero() && !sameCaller(checked.principal, result.principal) {
			return otherCaller(result).WithCookies(out.cookies...)
		}
		if out.principal.IsZero() && !result.principal.IsZero() {
			checked.owner = finderOf(g, result)
			out.owner = checked.owner
		}
		if out.principal.IsZero() {
			out.principal = result.principal
		}
		// A caller that a token guard checked replaces an earlier session.
		if !result.principal.IsZero() && result.session == nil {
			out.session, checked.session = nil, nil
		}
		if out.session == nil {
			out.session = result.session
		}
		out.cookies = append(out.cookies, result.cookies...)
		out = out.WithHeaders(result.header)
		if !result.principal.IsZero() {
			checked.passed = append(slices.Clip(checked.passed), passedGuard{authenticating(g), result.principal, result.session})
		}
		if !out.principal.IsZero() {
			checked.principal, checked.session = out.principal, out.session
		}
		r = r.WithContext(context.WithValue(base, checkedCallerKey{}, checked))
	}
	return out
}

// ZitadelGuards builds the guards of one application.
type ZitadelGuards struct{ parts ZitadelGuardParts }

// NewGuards needs the parts.
func NewGuards(parts ZitadelGuardParts) *ZitadelGuards {
	parts.owner = new(byte)
	return &ZitadelGuards{parts: parts}
}

// Login sends users without a session to the login page.
func (g *ZitadelGuards) Login() *ZitadelLoginGuard { return NewLogin(g.parts) }

// LoginWithSignIn is Login with its own sign-in options, in the hosted mode.
func (g *ZitadelGuards) LoginWithSignIn(signIn config.ZitadelSignInOptions) (*ZitadelLoginGuard, error) {
	return NewLoginWithSignIn(g.parts, signIn)
}

// ZitadelSignedOutGuard keeps signed-in users away from a page for signed-out
// ones, such as the login page.
type ZitadelSignedOutGuard struct {
	parts      ZitadelGuardParts
	redirectTo *url.URL
}

// NewSignedOut needs sessions and the page for signed-in users. Empty means /.
func NewSignedOut(parts ZitadelGuardParts, redirectTo string) (*ZitadelSignedOutGuard, error) {
	if redirectTo == "" {
		redirectTo = "/"
	}
	value, ok := config.ParseLocalPath(redirectTo)
	to, err := url.Parse(value)
	switch {
	case !ok || err != nil:
		return nil, fail.ConfigInvalid("redirectTo")
	case parts.Sessions == nil:
		return nil, fail.ConfigInvalid("sessionSource")
	}
	return &ZitadelSignedOutGuard{parts: parts, redirectTo: to}, nil
}

// SignedOut passes users without a session.
func (g *ZitadelGuards) SignedOut(redirectTo string) (*ZitadelSignedOutGuard, error) {
	return NewSignedOut(g.parts, redirectTo)
}

// Decide redirects a signed-in user, unless the login page has work to finish
// for them. A session that could not be checked passes.
func (g *ZitadelSignedOutGuard) Decide(r *http.Request) ZitadelGuardResult {
	return observed(g.parts.Observer, "signed_out", r, g.decide)
}

func (g *ZitadelSignedOutGuard) decide(r *http.Request) ZitadelGuardResult {
	result, found := sessionResult(g.parts, r)
	switch {
	case !found, result.code == failure.CodeServerUnavailable && g.parts.Sessions.Hosted():
		return Proceed(dialect.ZitadelPrincipal{}, nil).WithCookies(result.cookies...)
	case !result.Allowed() || login.PendingSignIn(r.URL.Query()):
		return result
	case samePath(g.redirectTo.Path, r.URL.Path):
		return loop("redirectTo").WithCookies(result.cookies...)
	}
	to := *g.redirectTo
	return Redirect(login.ZitadelRedirect{Location: &to}).WithCookies(result.cookies...)
}

// Reject answers 401 or 403.
func (g *ZitadelGuards) Reject(opts ...ZitadelGuardOption) (*ZitadelRejectGuard, error) {
	return NewSessionReject(g.parts, opts...)
}

// Role passes users that have the role.
func (g *ZitadelGuards) Role(role identifier.ZitadelRole, opts ...ZitadelGuardOption) (*ZitadelPermissionGuard, error) {
	guard, err := NewRole(g.Login(), role, opts...)
	// A decider of the application that answers roles replaces the token.
	if err == nil && deciders.Answers(g.parts.Decider, "role") {
		guard.subject, guard.decider = permission.Role(role), g.parts.Decider
		if guard.given {
			guard.options = []permission.ZitadelQuestionOption{permission.WithTeam(guard.team)}
		}
	}
	return guard, err
}

// StepUp asks for a stronger or newer login.
func (g *ZitadelGuards) StepUp(assurance authorize.ZitadelAssurance) (*ZitadelAssuranceGuard, error) {
	return NewStepUp(g.parts, g.Login(), assurance)
}

// ZitadelActorGuard refuses or allows a caller that acts for another person,
// such as a support agent who impersonates a user.
type ZitadelActorGuard struct {
	inner    ZitadelGuard
	allow    func(actor identifier.ZitadelUserID) bool
	observer port.ZitadelObserver
}

// NewActor checks who acts, after inner has found the caller. A nil allow
// refuses every caller that acts for another person.
func NewActor(inner ZitadelGuard, allow func(actor identifier.ZitadelUserID) bool) *ZitadelActorGuard {
	var observer port.ZitadelObserver
	if part, ok := inner.(*ZitadelLoginGuard); ok {
		observer = part.parts.Observer
	}
	return &ZitadelActorGuard{inner: inner, allow: allow, observer: observer}
}

// Decide answers 403 for an actor that is not allowed.
func (g *ZitadelActorGuard) Decide(r *http.Request) ZitadelGuardResult {
	return observed(g.observer, "actor", r, g.decide)
}

func (g *ZitadelActorGuard) decide(r *http.Request) ZitadelGuardResult {
	result := current(g.inner, r)
	if !result.Allowed() {
		return browserRedirect(r, result)
	}
	p, ok := result.Principal()
	if ok && (p.Actor() == "" || g.allow != nil && g.allow(p.Actor())) {
		return result
	}
	return Refuse(http.StatusForbidden, failure.CodePermissionMissing).WithCookies(result.cookies...)
}

// Actor refuses a user that another person acts for, unless allow says yes.
func (g *ZitadelGuards) Actor(allow func(actor identifier.ZitadelUserID) bool) *ZitadelActorGuard {
	return NewActor(g.Login(), allow)
}
