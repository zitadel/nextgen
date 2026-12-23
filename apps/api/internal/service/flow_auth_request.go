package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// RequestClients finds the client an authorization request names:
// [ClientDirectory].
type RequestClients interface {
	RequestClient(ctx context.Context, projectID, deploymentID, clientID string) (*RequestClient, error)
}

// authCodeIssuer is the part of [AuthRequestService] a flow needs.
type authCodeIssuer interface {
	IssueCode(ctx context.Context, projectID, authRequestID, userID, sessionID string, scopes []string) (string, error)
}

// SecretScopesOf names the scopes of an API, by the identifier a request
// names as its `resource`, that a consent never remembers: those of the
// operations that answer with a credential (ADR 082, amendment of
// 2026-12-02).
type SecretScopesOf func(resource string) ([]string, error)

// FlowAuthRequests answers authorization requests for the flow engine.
type FlowAuthRequests struct {
	requests authCodeIssuer
	clients  RequestClients
	db       StatementPool
	secrets  SecretScopesOf
	now      func() time.Time
	// noSkip asks every client for consent, with the person's last answer
	// ticked: no remembered answer skips the step.
	noSkip bool
}

// NewFlowAuthRequests builds the engine's view of the authorization requests.
// secrets may be nil: every scope can then be remembered.
func NewFlowAuthRequests(requests authCodeIssuer, clients RequestClients, db StatementPool, secrets SecretScopesOf) *FlowAuthRequests {
	return &FlowAuthRequests{requests: requests, clients: clients, db: db, secrets: secrets, now: time.Now}
}

// WithoutConsentSkip asks every client for consent, a remembered answer only
// ticking the step: a deployment whose people cannot reach revoking a consent
// skips none (ADR 082, amendment of 2026-12-02).
func (a *FlowAuthRequests) WithoutConsentSkip() *FlowAuthRequests {
	a.noSkip = true
	return a
}

// AdmittedAuthRequest is an authorization request a flow may answer, and the
// client that sent it.
type AdmittedAuthRequest struct {
	*domain.AuthRequest
	Client flowengine.RequestingClient
	// ClientIdentityAssured is whether only the client can receive the
	// answer ([clientIdentityAssured]). A request of any other client is
	// never answered without a page (RFC 8252 §8.6).
	ClientIdentityAssured bool
}

// AdmitAuthRequestInput names an authorization request a flow is to be
// started for, with what the browser that asks sent.
type AdmitAuthRequestInput struct {
	ProjectID string
	ID        string
	// Binding is the nonce of the cookie that binds the request to the
	// browser, and Origin the origin the browser sent the request from.
	Binding string
	Origin  string
}

// BrowserSession is the session a browser's session cookie proves, and the
// user it is signed in to.
type BrowserSession struct {
	ID     string
	UserID string
}

// Admit returns the authorization request a sign-in is started for. See
// [FlowService.AdmitAuthRequest].
func (a *FlowAuthRequests) Admit(ctx context.Context, in AdmitAuthRequestInput) (_ *AdmittedAuthRequest, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Admit")
	defer end(&err)

	return admitAuthRequest(ctx, a.db.Statements(), a.clients, in)
}

// Requester names the client that sent a request, for a page that shows who the
// person signs in to.
func (a *FlowAuthRequests) Requester(ctx context.Context, projectID, requestID string) (_ *flowengine.RequestingClient, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Requester")
	defer end(&err)

	request, target, err := a.request(ctx, flowengine.AuthRequestInput{ProjectID: projectID, RequestID: requestID})
	if err != nil {
		return nil, err
	}
	client, err := requestingClient(ctx, a.clients, request)
	if err != nil {
		return nil, err
	}
	asks := whoAsks(request, client, target)
	return &asks, nil
}

// admitAuthRequest returns the authorization request a sign-in may answer, and
// puts the asking request into its chain. See [FlowService.AdmitAuthRequest].
func admitAuthRequest(ctx context.Context, stmts AllStatements, clients RequestClients, in AdmitAuthRequestInput) (*AdmittedAuthRequest, error) {
	request, err := stmts.GetAuthRequest(ctx, in.ProjectID, in.ID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrFlowAuthRequestInvalid()
		}
		return nil, fmt.Errorf("read auth request: %w", err)
	}
	if !authRequestOpenFor(request, in, time.Now()) {
		return nil, domain.ErrFlowAuthRequestInvalid()
	}
	// The flow reads the release the request resolved (ADR 081 §10).
	if resolution := RuntimeResolutionFromContext(ctx); resolution != nil && resolution.Deployment != nil &&
		request.DeploymentID != "" && resolution.Deployment.ID != request.DeploymentID {
		return nil, domain.ErrFlowAuthRequestInvalid()
	}
	audit.JoinCorrelation(ctx, request.CorrelationID)
	client, err := requestingClient(ctx, clients, request)
	if err != nil {
		return nil, err
	}
	target, err := url.Parse(request.RedirectURI)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("the authorization request holds a redirect URI that does not parse")
	}
	return &AdmittedAuthRequest{
		AuthRequest:           request,
		Client:                whoAsks(request, client, target),
		ClientIdentityAssured: clientIdentityAssured(client, target),
	}, nil
}

// authRequestOpenFor reports whether request may still be answered by a flow
// started for in: it has no code yet, has not expired, is bound to the
// browser that sent in, and was sent to the origin in came from.
func authRequestOpenFor(request *domain.AuthRequest, in AdmitAuthRequestInput, now time.Time) bool {
	if !request.CodeHash.IsZero() || !now.Before(request.ExpiresAt) {
		return false
	}
	if in.Binding == "" || request.BindingHash == "" ||
		subtle.ConstantTimeCompare([]byte(domain.HashSecret(in.Binding)), []byte(request.BindingHash)) != 1 {
		return false
	}
	issuer, err := url.Parse(request.Issuer)
	if err != nil || in.Origin == "" {
		return false
	}
	return strings.EqualFold(issuer.Scheme+"://"+issuer.Host, in.Origin)
}

// whoAsks names the client of request, as a page shows who the person signs in
// to.
func whoAsks(request *domain.AuthRequest, client *RequestClient, target *url.URL) flowengine.RequestingClient {
	return flowengine.RequestingClient{
		ID:            request.ClientID,
		ApplicationID: client.ApplicationID,
		Name:          client.Name,
		RedirectHost:  target.Host,
		DocumentHost:  client.DocumentHost,
		FirstParty:    client.FirstParty,
		Loopback:      client.Public && onDevice(target),
	}
}

// sessionMayAnswer reports whether the browser's session may answer request
// without a sign-in: it is active and signed in to an active user, who last
// proved a credential within the request's max_age, and its checks meet the
// serving release's authentication policy (ADR 097 §4.1). `prompt=login` is a
// max_age of 0, which no session meets. The user must be one the
// sign-in finds, of one of its user schemas (userSchemaURLs), and the one the
// request's login_hint names, when it names one.
func sessionMayAnswer(ctx context.Context, stmts AllStatements, requirements *AuthenticationPolicy, request *AdmittedAuthRequest, browser BrowserSession, userSchemaURLs []string, now time.Time) (bool, error) {
	// A client anyone could present gets the page, where the person sees what
	// signs in. prompt=select_account asks for a page: the person picks the
	// account by signing in, until account choice is a step (ADR 081 §11).
	// prompt=create asks for a new account, which no session holds.
	if !request.ClientIdentityAssured || slices.Contains(request.Prompt, domain.AuthRequestPromptSelectAccount) ||
		slices.Contains(request.Prompt, domain.AuthRequestPromptCreate) {
		return false, nil
	}
	session, err := stmts.GetSessionByID(ctx, request.ProjectID, browser.ID)
	if errors.Is(err, domain.ErrSessionNotFound()) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !sessionCarries(session, browser.UserID, now) {
		return false, nil
	}
	// prompt=login: a new sign-in, whatever the clocks say about the last.
	if request.MaxAge != nil && *request.MaxAge == 0 {
		return false, nil
	}
	if request.MaxAge != nil {
		var signedInAt time.Time
		for _, factor := range session.Factors {
			if factor.Type().IsCredential() && factor.GetLastVerifiedAt().After(signedInAt) {
				signedInAt = factor.GetLastVerifiedAt()
			}
		}
		if now.Sub(signedInAt) > *request.MaxAge {
			return false, nil
		}
	}
	user, err := activeUser(ctx, stmts, request.ProjectID, browser.UserID)
	if err != nil || user == nil {
		return false, err
	}
	// A sign-in finds only users of its schemas (ADR 058 §5): a session of
	// anyone else's is no answer for it.
	found := false
	for _, userSchemaURL := range userSchemaURLs {
		revisions, err := userSchemaRevisionURLs(ctx, stmts, request.ProjectID, userSchemaURL)
		// The sign-in resolved this schema a moment ago.
		if errors.Is(err, domain.ErrJSONSchemaNotFound()) {
			return false, domain.ErrInternal(err).WithMessage("user schema revision not found")
		}
		if err != nil {
			return false, err
		}
		found = found || slices.Contains(revisions, user.SchemaURL)
	}
	if !found {
		return false, nil
	}
	if request.LoginHint != "" {
		// The client says who signs in; a session of someone else, or a hint
		// that names nobody, leaves the person to sign in.
		hinted, err := resolveDesignatedUser(ctx, stmts, request.ProjectID, request.LoginHint, false, "flow")
		if errors.Is(err, errIdentifierUnresolved) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if hinted.ID != user.ID {
			return false, nil
		}
	}
	// The last check of the session, so no denial is recorded for a session
	// that fails an earlier one. Consent is checked after this, in the engine.
	checks := make([]domain.AuthCheck, len(session.Factors))
	for i, factor := range session.Factors {
		checks[i] = factor
	}
	// true writes the decision as an event (ADR 097 §4). Nothing else
	// evaluates the policy for a session reuse, so without the event nobody
	// can see why the person had to sign in again.
	// This runs on every session reuse. Limit the event volume with
	// events.policy.decisions, not here: with its default, deny, only a
	// session that fails the policy writes an event.
	decision, err := requirements.Check(ctx, request.ProjectID, browser.UserID, checks, true)
	if err != nil {
		return false, err
	}
	return decision.Allow, nil
}

// Consent implements [flowengine.AuthRequestService]. A first-party client
// needs no consent unless the request says `prompt=consent` (ADR 081 §11,
// ADR 082 §3). Every other client is asked, with the person's last answer
// ticked; one whose identity is assured skips the step when the person
// already answered for every scope it asks (ADR 082, amendment of
// 2026-12-02).
func (a *FlowAuthRequests) Consent(ctx context.Context, in flowengine.AuthRequestInput) (_ *flowengine.Consent, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Consent")
	defer end(&err)

	request, target, err := a.request(ctx, in)
	if err != nil {
		return nil, err
	}
	// Another sign-in answered the request, or it expired, as a refused one
	// does: nothing is left to consent to.
	if !request.CodeHash.IsZero() || !a.now().Before(request.ExpiresAt) {
		return nil, domain.ErrFlowAuthRequestInvalid()
	}
	client, err := requestingClient(ctx, a.clients, request)
	if err != nil {
		return nil, err
	}
	// A first-party client is asked no consent, unless the request says
	// `prompt=consent` or names a scope that is never granted without one.
	if client.FirstParty && !slices.Contains(request.Prompt, domain.AuthRequestPromptConsent) &&
		!slices.ContainsFunc(request.Scopes, domain.ConsentRequired) {
		return nil, nil
	}
	loopback := client.Public && onDevice(target)
	consent := &flowengine.Consent{
		Digest: client.Digest,
		Client: flowengine.ConsentClient{
			ID:           request.ClientID,
			Name:         client.Name,
			RedirectHost: target.Host,
			DocumentHost: client.DocumentHost,
			Loopback:     loopback,
		},
		Resource: request.Resource,
		Scopes:   request.Scopes,
	}
	remembered, err := a.remembered(ctx, in, request, client.Digest)
	if err != nil || remembered == nil {
		return consent, err
	}
	never, err := a.never(request.Resource)
	if err != nil {
		return nil, err
	}
	// A client whose identity is assured skips the step when the person
	// answered for every scope it asks; any other is asked each time.
	assured := clientIdentityAssured(client, target)
	// A scope that is never remembered, one that returns a credential or is
	// granted only on the step (ADR 095 §5), shows the step: a skip never
	// leaves out a scope the request names.
	if !a.noSkip && assured && !slices.Contains(request.Prompt, domain.AuthRequestPromptConsent) && !slices.ContainsFunc(request.Scopes, never) {
		if granted, ok := remembered.Answered(request.Scopes, never); ok {
			consent.Remembered, consent.Granted = true, granted
			return consent, nil
		}
	}
	// The step starts as the person last answered: what they granted
	// ticked, everything else unticked. When that would tick none of the
	// API scopes asked for, it starts as with nothing remembered, since an
	// allow must grant one. A client whose identity is not assured starts
	// with no scope that deletes ticked, whatever the person answered
	// before: any program on the device may be the one asking.
	ticked := slices.DeleteFunc(slices.Clone(request.Scopes), func(scope string) bool {
		return !slices.Contains(remembered.Scopes, scope) || never(scope) ||
			(!assured && domain.ScopeAccessOf(scope) == domain.ScopeAccessDelete)
	})
	if len(domain.APIScopes(request.Scopes)) == 0 || len(domain.APIScopes(ticked)) > 0 {
		consent.Selected = ticked
	}
	return consent, nil
}

// remembered is the person's live consent for the request's client and API,
// or nil when there is none. A consent given to the client as it was before
// its document changed (another digest) is none: neither its ticks nor its
// answers carry over to the client it is now.
func (a *FlowAuthRequests) remembered(ctx context.Context, in flowengine.AuthRequestInput, request *domain.AuthRequest, digest string) (*domain.Consent, error) {
	if in.UserID == "" {
		return nil, nil
	}
	consent, err := a.db.Statements().GetConsent(ctx, in.ProjectID, in.UserID, request.ClientID, request.Resource)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil
	}
	if err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return nil, mapped
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to read the consent")
	}
	if !consent.Live(a.now()) || consent.ClientDigest != digest {
		return nil, nil
	}
	return consent, nil
}

// never reports the scopes of resource a consent never remembers.
// A scope granted only on the consent step (ADR 095 §5) is never remembered
// either, whatever the API's document marks.
func (a *FlowAuthRequests) never(resource string) (func(string) bool, error) {
	var secrets []string
	if a.secrets != nil {
		var err error
		if secrets, err = a.secrets(resource); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the scopes that return a credential")
		}
	}
	return func(scope string) bool { return domain.ConsentRequired(scope) || slices.Contains(secrets, scope) }, nil
}

// onDevice reports whether a redirect may answer on the person's own
// device, which any program there can listen on (RFC 8252 §8.6). It is
// stricter than [domain.IsLoopbackOrigin], which other rules share: a
// trailing dot, the unspecified address, and a host whose last label is
// numeric, which a browser reads as an IPv4 address in any of its forms
// (127.1, 2130706433, 0x7f.1), all count as the device, so only a DNS name
// or a canonical address that is not the device's assures a client.
func onDevice(target *url.URL) bool {
	host := strings.TrimSuffix(strings.ToLower(target.Hostname()), ".")
	if domain.IsLoopbackOrigin("https://"+target.Host) || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsUnspecified()
	}
	labels := strings.Split(host, ".")
	last := labels[len(labels)-1]
	return last != "" && strings.Trim(strings.TrimPrefix(last, "0x"), "0123456789abcdef") == "" &&
		(strings.HasPrefix(last, "0x") || strings.Trim(last, "0123456789") == "")
}

// clientIdentityAssured reports whether only client can receive an answer at
// target: it authenticates with a secret, or its answer goes to an https host
// that is not on the person's device. Any program on that device can present
// a client that holds no secret and returns there (RFC 8252 §8.6).
func clientIdentityAssured(client *RequestClient, target *url.URL) bool {
	return !client.Public || (target.Scheme == "https" && !onDevice(target))
}

// remember stores the person's answer on the consent step: per scope the
// step offered, granted or declined, over what they answered before.
func (a *FlowAuthRequests) remember(ctx context.Context, in flowengine.AuthRequestInput, request *domain.AuthRequest) error {
	client, err := requestingClient(ctx, a.clients, request)
	if err != nil {
		return err
	}
	if client.FirstParty {
		return nil
	}
	// The client changed while the step showed: the person answered for the
	// client they saw, and a later request of this one starts from nothing.
	// A flow that holds no shown client, sealed before the flow kept it, is
	// answered but not remembered either.
	if in.ShownDigest == "" || in.ShownDigest != client.Digest {
		return nil
	}
	never, err := a.never(request.Resource)
	if err != nil {
		return err
	}
	previous, err := a.remembered(ctx, in, request, client.Digest)
	if err != nil {
		return err
	}
	now := a.now().UTC()
	consent := &domain.Consent{
		ProjectID:    in.ProjectID,
		UserID:       in.UserID,
		ClientID:     request.ClientID,
		Resource:     request.Resource,
		ClientDigest: client.Digest,
		SessionID:    in.SessionID,
		UpdatedAt:    now,
		ExpiresAt:    now.Add(domain.ConsentTTL),
	}
	consent.Scopes, consent.Declined = domain.RememberConsent(previous, request.Scopes, in.Scopes, never)
	audit.JoinCorrelation(ctx, request.CorrelationID)
	if err := a.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().PutConsent(ctx, consent); err != nil {
			return err
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthConsentGranted,
			Category:   domain.EventCategoryAuth,
			ProjectID:  consent.ProjectID,
			EntityType: "auth_request",
			EntityID:   request.ID,
			UserID:     consent.UserID,
			SessionID:  optionalString(consent.SessionID),
			ClientID:   consent.ClientID,
			Payload:    domain.AuthConsentGrantedPayload{Scopes: consent.Scopes, Declined: consent.Declined},
		})
	}); err != nil {
		err = mapStorageError(err)
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to store the consent")
	}
	return nil
}

// Answer implements [flowengine.AuthRequestService]. A request that expired
// while the person signed in, or that another flow answered first, is
// [domain.ErrFlowAuthRequestInvalid]: the sign-in is not at fault, and the
// client starts again.
func (a *FlowAuthRequests) Answer(ctx context.Context, in flowengine.AuthRequestInput) (_ string, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Answer")
	defer end(&err)

	request, target, err := a.request(ctx, in)
	if err != nil {
		return "", err
	}
	// The answer is remembered before the code is issued: a code that a
	// failed write left without its consent would ask the person again,
	// which is the safe way round.
	if in.Answered && request.CodeHash.IsZero() {
		if err := a.remember(ctx, in, request); err != nil {
			return "", err
		}
	}
	code, err := a.issueCode(ctx, in, in.Scopes)
	if err != nil {
		return "", err
	}
	query := target.Query()
	query.Set("code", code)
	return answerTo(target, query, request), nil
}

// Deny implements [flowengine.AuthRequestService]. The request expires, as a
// refused one does, so no later flow answers it, in one transaction with its
// event: a failed write leaves the request as it was, to deny again.
func (a *FlowAuthRequests) Deny(ctx context.Context, in flowengine.AuthRequestInput) (_ string, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Deny")
	defer end(&err)

	request, target, err := a.request(ctx, in)
	if err != nil {
		return "", err
	}
	// Join before spend: a failed refusal still puts request.api on the
	// request's chain, as AdmitAuthRequest does on load.
	audit.JoinCorrelation(ctx, request.CorrelationID)
	// RFC 6749 §4.1.2.1: the resource owner denied the request.
	const denied = "access_denied"
	if err := a.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := spendAuthRequest(ctx, tx.Statements(), request); err != nil {
			return err
		}
		return emitAuthRequestRefused(ctx, tx.Statements(), request, in, denied)
	}); err != nil {
		return "", err
	}
	query := target.Query()
	query.Set("error", denied)
	return answerTo(target, query, request), nil
}

// Refuse implements [flowengine.AuthRequestService].
func (a *FlowAuthRequests) Refuse(ctx context.Context, in flowengine.AuthRequestInput, refusal string) (_ string, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Refuse")
	defer end(&err)

	request, _, err := a.request(ctx, in)
	if err != nil {
		return "", err
	}
	// Join before spend: a failed refusal still puts request.api on the
	// request's chain, as AdmitAuthRequest does on load.
	audit.JoinCorrelation(ctx, request.CorrelationID)
	var answer string
	err = a.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if answer, err = refuseAuthRequest(ctx, tx.Statements(), request, refusal); err != nil {
			return err
		}
		return emitAuthRequestRefused(ctx, tx.Statements(), request, in, refusal)
	})
	return answer, err
}

// emitAuthRequestRefused writes the auth.request.refused event of request,
// which its client is told it was refused with refusal.
func emitAuthRequestRefused(ctx context.Context, stmts AllStatements, request *domain.AuthRequest, in flowengine.AuthRequestInput, refusal string) error {
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthRequestRefused,
		Category:   domain.EventCategoryAuth,
		ProjectID:  request.ProjectID,
		EntityType: "auth_request",
		EntityID:   request.ID,
		UserID:     in.UserID,
		SessionID:  optionalString(in.SessionID),
		ClientID:   request.ClientID,
		Payload:    domain.AuthRequestRefusedPayload{Error: refusal},
	}); err != nil {
		err = mapStorageError(err)
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to record the refused authorization request")
	}
	return nil
}

// refuseAuthRequest spends request and returns the redirect that tells its
// client refusal. The request expires, as a denied one is spent, so no later
// flow answers it: once the browser signs in, a reload of the login page
// would otherwise send a code for the state the client heard refused.
func refuseAuthRequest(ctx context.Context, stmts AllStatements, request *domain.AuthRequest, refusal string) (string, error) {
	target, err := url.Parse(request.RedirectURI)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("the authorization request holds a redirect URI that does not parse")
	}
	if err := spendAuthRequest(ctx, stmts, request); err != nil {
		return "", err
	}
	query := target.Query()
	query.Set("error", refusal)
	return answerTo(target, query, request), nil
}

// spendAuthRequest expires request, so no flow answers it any more. A request
// that expired, or that another flow answered a moment ago, is
// [domain.ErrFlowAuthRequestInvalid].
func spendAuthRequest(ctx context.Context, stmts AllStatements, request *domain.AuthRequest) error {
	if err := stmts.ExpireAuthRequest(ctx, request.ProjectID, request.ID, time.Now().UTC()); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrFlowAuthRequestInvalid()
		}
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		return domain.ErrInternal(err).WithMessage("failed to spend the authorization request")
	}
	return nil
}

// requestingClient finds the client that sent request. A client gone since
// is [domain.ErrFlowAuthRequestInvalid]: nothing is left to answer.
func requestingClient(ctx context.Context, clients RequestClients, request *domain.AuthRequest) (*RequestClient, error) {
	client, err := clients.RequestClient(ctx, request.ProjectID, request.DeploymentID, request.ClientID)
	// The client, the release that declared it or the document that
	// describes it went away, or the project's policy stopped admitting it.
	if errors.Is(err, domain.ErrApplicationClientNotFound()) || errors.Is(err, domain.ErrReleaseRevoked()) ||
		errors.Is(err, domain.ErrClientDocumentInvalid("")) || errors.Is(err, domain.ErrClientDocumentNotAdmitted()) {
		return nil, domain.ErrFlowAuthRequestInvalid()
	}
	// The document's host does not answer, and the server kept no copy:
	// the person may try again.
	if errors.Is(err, domain.ErrClientDocumentUnavailable("")) {
		return nil, domain.ErrUnavailable().WithParent(err)
	}
	return client, err
}

// request reads the request and the redirect URI its answer goes to: the one
// the authorization endpoint matched against the client's registered ones.
func (a *FlowAuthRequests) request(ctx context.Context, in flowengine.AuthRequestInput) (*domain.AuthRequest, *url.URL, error) {
	request, err := a.db.Statements().GetAuthRequest(ctx, in.ProjectID, in.RequestID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil, domain.ErrFlowAuthRequestInvalid()
		}
		if mapped := mapStorageError(err); mapped != err {
			return nil, nil, mapped
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to read the authorization request")
	}
	target, err := url.Parse(request.RedirectURI)
	if err != nil {
		return nil, nil, domain.ErrInternal(err).WithMessage("the authorization request holds a redirect URI that does not parse")
	}
	return request, target, nil
}

func (a *FlowAuthRequests) issueCode(ctx context.Context, in flowengine.AuthRequestInput, scopes []string) (string, error) {
	code, err := a.requests.IssueCode(ctx, in.ProjectID, in.RequestID, in.UserID, in.SessionID, scopes)
	if errors.Is(err, domain.ErrAuthCodeNotIssued()) {
		return "", domain.ErrFlowAuthRequestInvalid()
	}
	return code, err
}

// answerTo is target with query, the request's state, and the issuer, which
// the client checks the answer came from (RFC 9207).
func answerTo(target *url.URL, query url.Values, request *domain.AuthRequest) string {
	query.Set("state", request.State)
	query.Set("iss", request.Issuer)
	answer := *target
	answer.RawQuery = query.Encode()
	return answer.String()
}

var _ flowengine.AuthRequestService = (*FlowAuthRequests)(nil)

// optionalString is s, or nil when s is empty.
func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
