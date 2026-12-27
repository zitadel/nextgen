package guard

import (
	"errors"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/telemetry"
	"net/http"
	"net/url"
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
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/session"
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
}

type options struct {
	callers   []dialect.ZitadelPrincipalKind
	expect    *dialect.ZitadelExpectation
	team      identifier.ZitadelTeamID
	teamGiven bool
	signIn    *config.ZitadelSignInOptions
	address   identifier.ZitadelResourceURL
	proofs    []proof.ZitadelProofChecker
	proved    bool
}

// ZitadelGuardOption changes a built-in guard.
type ZitadelGuardOption func(*options)

// WithCallers sets the kinds of caller that pass. The default is users only.
func WithCallers(kinds ...dialect.ZitadelPrincipalKind) ZitadelGuardOption {
	return func(o *options) { o.callers = slices.Clone(kinds) }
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

// WithSignIn replaces the sign-in options of the settings for one login guard
// of the hosted mode.
func WithSignIn(o config.ZitadelSignInOptions) ZitadelGuardOption {
	return func(g *options) { g.signIn = &o }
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
	s, found = session.From(r.Context())
	if !found {
		if p.Sessions == nil {
			return result, false
		}
		checked, err := requestctx.Checked(r.Context())
		if !checked {
			s, found, cookies, err = p.Sessions.Fresh(r)
		}
		if err != nil {
			return Refuse(http.StatusServiceUnavailable, codeOf(err), WithCause(err), WithHeader("Retry-After", "5")), true
		}
		if !found {
			return ZitadelGuardResult{cookies: cookies}, false
		}
	}
	principal, err := s.Principal(p.Dialect)
	if err != nil {
		return Refuse(http.StatusUnauthorized, codeOf(err), WithCause(err)), true
	}
	return Proceed(principal, &s).WithCookies(cookies...), true
}

func codeOf(err error) failure.ZitadelErrorCode {
	if code := failure.CodeOf(err); code != "" {
		return code
	}
	return failure.CodeTryAgain
}

// ZitadelLoginGuard sends users without a session to the login page.
type ZitadelLoginGuard struct{ parts ZitadelGuardParts }

// NewLogin needs the parts. The option WithSignIn changes its sign-in options.
func NewLogin(parts ZitadelGuardParts, opts ...ZitadelGuardOption) *ZitadelLoginGuard {
	if o := read(opts); o.signIn != nil {
		parts.SignIn = *o.signIn
	}
	return &ZitadelLoginGuard{parts: parts}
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
	err := failure.ConfigInvalid(field)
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
		status := http.StatusServiceUnavailable
		if errors.Is(err, failure.CodeConfigInvalid) {
			status = http.StatusInternalServerError
		}
		return Refuse(status, codeOf(err), WithCause(err))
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
}

// NewReject accepts a session, or an access token when an expectation is set.
// The caller kind service needs an expectation.
func NewReject(verifier dialect.ZitadelTokenVerifier, opts ...ZitadelGuardOption) (*ZitadelRejectGuard, error) {
	return newReject(ZitadelGuardParts{}, verifier, opts)
}

// NewSessionReject is NewReject that also accepts sessions of the parts.
func NewSessionReject(parts ZitadelGuardParts, opts ...ZitadelGuardOption) (*ZitadelRejectGuard, error) {
	return newReject(parts, parts.Verifier, opts)
}

func newReject(parts ZitadelGuardParts, verifier dialect.ZitadelTokenVerifier, opts []ZitadelGuardOption) (*ZitadelRejectGuard, error) {
	o := read(opts)
	if len(o.callers) == 0 {
		return nil, failure.ConfigInvalid("callers")
	}
	if o.expect != nil {
		if verifier == nil {
			return nil, failure.ConfigInvalid("verifier")
		}
		if err := o.expect.Validate(); err != nil {
			return nil, err
		}
	} else if slices.Contains(o.callers, dialect.ServiceKind()) {
		return nil, failure.ConfigInvalid("expectation")
	}
	g := &ZitadelRejectGuard{parts: parts, verifier: verifier, options: o}
	if o.proved {
		u, err := url.Parse(string(o.address))
		if err != nil || !wire.Secure(u) || o.expect == nil || len(o.proofs) == 0 || slices.Contains(o.proofs, nil) {
			return nil, failure.ConfigInvalid("proofs")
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
	result, found := sessionResult(g.parts, r)
	if !found {
		opts := []ZitadelRefuseOption{}
		for _, c := range binding.Challenges(failure.ZitadelChallenge{}, "", g.options.proofs) {
			opts = append(opts, WithChallenge(c))
		}
		return Refuse(http.StatusUnauthorized, failure.CodeLoginRequired, opts...).WithCookies(result.cookies...)
	}
	return g.pass(result)
}

func (g *ZitadelRejectGuard) token(r *http.Request, scheme, value string) ZitadelGuardResult {
	token, err := credential.NewAccessToken(value)
	if err != nil {
		return g.unauthorized(scheme, "invalid_token", codeOf(err), err, nil)
	}
	principal, err := g.verifier.Verify(r.Context(), token, *g.options.expect)
	if failure.CodeOf(err) == failure.CodeServerUnavailable || failure.CodeOf(err) == failure.CodeStoreUnavailable {
		return Refuse(http.StatusServiceUnavailable, codeOf(err), WithCause(err))
	}
	if err != nil {
		return g.unauthorized(scheme, "invalid_token", codeOf(err), err, nil)
	}
	checked := r
	if g.address != nil {
		checked = binding.Public(r, g.address)
	}
	header, refused := binding.Check(checked, scheme, principal.Claims(), g.options.proofs)
	// A checker that reads the body leaves it readable for the handler.
	r.Body, r.GetBody = checked.Body, checked.GetBody
	if refused != nil {
		if refused.Status == http.StatusServiceUnavailable {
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

// current returns the caller that an outer guard passed, or decides with inner.
func current(inner ZitadelGuard, r *http.Request) ZitadelGuardResult {
	if p, ok := PrincipalFrom(r.Context()); ok {
		var s *session.ZitadelUserSession
		if found, ok := session.From(r.Context()); ok {
			s = &found
		}
		return Proceed(p, s)
	}
	if inner == nil {
		return Refuse(http.StatusUnauthorized, failure.CodeLoginRequired)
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
	ctx, end := port.ZitadelServices{Observer: observer}.Observe(r.Context(), telemetry.SpanGuardDecide)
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
		return nil, failure.ConfigInvalid("subject")
	}
	var q permission.ZitadelQuestion
	for _, o := range opts {
		o(&q)
	}
	if _, action := subject.(permission.ZitadelAction); (action || q.Object != nil) && parts.Decider == nil {
		return nil, failure.ConfigInvalid("decider")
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
		return nil, failure.ConfigInvalid("role")
	}
	if o.teamGiven && o.team == "" {
		return nil, failure.ConfigInvalid("team")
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

func (g *ZitadelPermissionGuard) decide(r *http.Request) ZitadelGuardResult {
	result := current(g.inner, r)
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
		return nil, failure.ConfigInvalid("assurance")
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
		return result
	}
	p, _ := result.Principal()
	if g.assurance.Met(p.ACR(), p.AMR(), p.AuthTime(), g.parts.MFAValues, g.parts.Clock(), g.parts.Leeway) {
		return result
	}
	if _, isSession := result.Session(); isSession && g.parts.Login != nil &&
		(r.Method == http.MethodGet || r.Method == http.MethodHead) {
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

// All passes a request that every guard passes. The first refusal wins.
func All(guards ...ZitadelGuard) (*ZitadelAllGuards, error) {
	if len(guards) == 0 || slices.Contains(guards, nil) {
		return nil, failure.ConfigInvalid("guards")
	}
	return &ZitadelAllGuards{slices.Clone(guards)}, nil
}

// Decide gives the first refusal.
func (a *ZitadelAllGuards) Decide(r *http.Request) ZitadelGuardResult {
	var out ZitadelGuardResult
	out.outcome = proceed
	for _, g := range a.guards {
		result := g.Decide(r)
		if !result.Allowed() {
			return result.WithCookies(out.cookies...)
		}
		if out.principal.IsZero() {
			out.principal = result.principal
		}
		if out.session == nil {
			out.session = result.session
		}
		out.cookies = append(out.cookies, result.cookies...)
		out = out.WithHeaders(result.header)
		r = r.WithContext(result.Context(r.Context()))
	}
	return out
}

// ZitadelGuards builds the guards of one application.
type ZitadelGuards struct{ parts ZitadelGuardParts }

// NewGuards needs the parts.
func NewGuards(parts ZitadelGuardParts) *ZitadelGuards { return &ZitadelGuards{parts: parts} }

// Login sends users without a session to the login page.
func (g *ZitadelGuards) Login(opts ...ZitadelGuardOption) *ZitadelLoginGuard {
	return NewLogin(g.parts, opts...)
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
		return nil, failure.ConfigInvalid("redirectTo")
	case parts.Sessions == nil:
		return nil, failure.ConfigInvalid("sessionSource")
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
	return NewRole(g.Login(), role, opts...)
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
	p, ok := result.Principal()
	if !result.Allowed() || ok && (p.Actor() == "" || g.allow != nil && g.allow(p.Actor())) {
		return result
	}
	return Refuse(http.StatusForbidden, failure.CodePermissionMissing).WithCookies(result.cookies...)
}

// Actor refuses a user that another person acts for, unless allow says yes.
func (g *ZitadelGuards) Actor(allow func(actor identifier.ZitadelUserID) bool) *ZitadelActorGuard {
	return NewActor(g.Login(), allow)
}
