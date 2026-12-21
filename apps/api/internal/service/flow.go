package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/flowdefinition"
)

// FlowService is the flow engine's use-case surface. The API handler
// depends only on this interface.
type FlowService interface {
	// Resolve returns the [domain.FlowDefinition] to run. Direct lookup
	// when Name is set; audience match otherwise.
	Resolve(ctx context.Context, req ResolveFlowRequest) (*domain.FlowDefinition, error)
	// AdmitAuthRequest returns the authorization request a flow may be
	// started for, and puts the asking request into the authorization
	// request's chain. The handle is no capability (ADR 081 §8): only a
	// request of the project that is still open, bound to the browser that
	// asks, sent to the origin it asks from, and resolved by the deployment
	// that serves it is returned. Any other is
	// [domain.ErrFlowAuthRequestInvalid], so a caller learns nothing about a
	// request it does not hold, and so is one whose client is gone.
	AdmitAuthRequest(ctx context.Context, in AdmitAuthRequestInput) (*AdmittedAuthRequest, error)
	// Start mints a fresh flow on the resolved definition. Without one, it
	// refuses an authorization request that says `prompt=none` at the
	// client's redirect URI, and starts nothing.
	Start(ctx context.Context, req StartFlowRequest) (flowengine.StepResult, error)
	// Submit advances the flow; the engine reads the definition the state
	// names.
	Submit(ctx context.Context, req SubmitFlowRequest) (flowengine.StepResult, error)
	// GetStep re-emits the current step without advancing.
	GetStep(ctx context.Context, req GetFlowStepRequest) (flowengine.StepResult, error)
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

type StartFlowRequest struct {
	Definition  *domain.FlowDefinition
	Purpose     domain.FlowDefinitionPurpose
	RedirectURI *string
	// AuthRequest is the request AdmitAuthRequest returned, which the flow
	// answers. Nil for a flow of its own.
	AuthRequest *AdmittedAuthRequest
	// LoginHint is the identifier the flow pre-fills, empty for none.
	LoginHint string
	// BrowserSession is the session the browser's session cookie holds, nil
	// for none. Read only with AuthRequest: when it may answer the request,
	// the flow ends at once.
	BrowserSession *BrowserSession
	SessionID      *string
	UserAgent      *domain.UserAgent
}

// BrowserSession is the session a browser's session cookie proves, and the
// user it is signed in to.
type BrowserSession struct {
	ID     string
	UserID string
}

type SubmitFlowRequest struct {
	State         *flowengine.State
	Action        string
	Fields        map[string]any
	GateProofs    map[string]string
	SSOProviderID *string
	// SSOReturn is the browser-side context of an external sign-in the API
	// derived from the request. Set on an sso submission.
	SSOReturn *domain.FlowSSOReturn
	// ChallengeResponse carries the client's answer to a pending ceremony
	// (e.g. a passkey assertion). Nil unless the step issued a challenge.
	ChallengeResponse *flowengine.ChallengeResponse
	// PasskeyRP carries the WebAuthn relying-party params derived from the
	// request, needed when issuing a passkey challenge.
	PasskeyRP *flowengine.PasskeyRP
}

type GetFlowStepRequest struct {
	State *flowengine.State
}

type ResolveFlowRequest struct {
	ProjectID     string
	Purpose       domain.FlowDefinitionPurpose
	Name          *string // direct-lookup slug
	SchemaVersion *string // nil = the revision the release pins
	// Hint scopes audience resolution (ignored when Name is set); see
	// [flowengine.EntryByAudience].
	Hint flowengine.EntryHint
}

func NewFlowService(
	v2Pool *DB,
	stateMachine flowengine.StateMachine,
	builtinBases domain.BuiltinSchemaBases,
	protection SignupProtection,
	clients RequestClients,
	requirements *AuthenticationPolicy,
) FlowService {
	return &flowService{
		protection:   protection,
		v2Pool:       v2Pool,
		stateMachine: stateMachine,
		builtinBases: builtinBases,
		clients:      clients,
		requirements: requirements,
	}
}

type flowService struct {
	protection SignupProtection
	// clients finds the client of an authorization request a flow answers.
	clients      RequestClients
	v2Pool       *DB
	stateMachine flowengine.StateMachine
	// builtinBases resolves a definition's user schema given as a built-in
	// schema's `$id` under whichever base the project stores it.
	builtinBases domain.BuiltinSchemaBases
	// requirements decides whether a session may answer an authorization
	// request without a sign-in.
	requirements *AuthenticationPolicy
}

var _ FlowService = (*flowService)(nil)

// Resolve reads the revisions the request's release pins and lets the flow
// engine choose among them: by name, the one under that handle; by audience,
// all of them.
func (s *flowService) Resolve(ctx context.Context, req ResolveFlowRequest) (_ *domain.FlowDefinition, err error) {
	ctx, end := startSpan(ctx, "FlowService.Resolve")
	defer end(&err)

	pinned, err := runtimePins(ctx, domain.ReleasePointerKindFlowDefinition)
	if err != nil {
		return nil, err
	}
	if len(pinned) == 0 {
		// The release serves no sign-in at all: say that, not that one flow
		// is missing from it.
		return nil, domain.ErrFlowDefinitionNotFound().
			WithMessage("flow definition: the deployed release pins none; deploy a release with a flow")
	}
	criteria := flowengine.EntryCriteria{Purpose: req.Purpose, SchemaVersion: req.SchemaVersion, Hint: req.Hint}
	if req.Name != nil {
		pin, ok := pinned[*req.Name]
		if !ok {
			return nil, domain.ErrFlowDefinitionNotFound()
		}
		def, err := s.v2Pool.Statements().GetFlowDefinitionRevision(ctx, req.ProjectID, pin.RevisionID)
		if err != nil {
			if isNoRowFound(err) {
				return nil, domain.ErrFlowDefinitionNotFound()
			}
			return nil, err
		}
		return flowengine.EntryByName(def, criteria)
	}

	revisionIDs := make([]string, 0, len(pinned))
	for _, pin := range pinned {
		revisionIDs = append(revisionIDs, pin.RevisionID)
	}
	result, err := s.v2Pool.Statements().ListFlowDefinitions(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.FlowDefinitionField]{
		Filter: flowdefinition.ByIDs(req.ProjectID, revisionIDs),
	}, FlowDefinitionQueryOptions{})
	if err != nil {
		return nil, err
	}
	return flowengine.EntryByAudience(result.Items, criteria)
}

// resolveFlowSession returns the id of the session the flow runs against:
// the one the client supplied (a pre-created anonymous session, or an existing
// session for step-up),
// or a freshly persisted anonymous session when none is supplied.
//
// Linking the auth-attempt to this session lets exchange upgrade it in
// place (building -> active) instead of minting a second one.
func (s *flowService) resolveFlowSession(ctx context.Context, req StartFlowRequest) (string, bool, error) {
	if req.SessionID != nil {
		return *req.SessionID, false, nil
	}
	session, err := domain.NewSession(req.Definition.ProjectID, req.UserAgent)
	if err != nil {
		return "", false, fmt.Errorf("flow service: create anonymous session: %w", err)
	}
	// A building shell only links the attempt to a session id for in-place
	// exchange. Its token never reaches a client, so it writes no
	// session.established / auth.token.issued — those belong to the exchange
	// (and to SessionService.Create when a client holds the token).
	if err := s.v2Pool.Statements().InsertSession(ctx, session); err != nil {
		return "", false, fmt.Errorf("flow service: persist anonymous session: %w", err)
	}
	return session.ID, true, nil
}

func (s *flowService) Start(ctx context.Context, req StartFlowRequest) (res flowengine.StepResult, err error) {
	ctx, end := startSpan(ctx, "FlowService.Start")
	defer end(&err)
	// Where the flow was left, never which step: step names are defined per
	// project. res and err are the named results, so this sees every return.
	defer func() { metrics.RecordFlowTransition(ctx, metrics.FlowStart, flowResult(res, err)) }()

	if req.Definition == nil {
		// No definition serves the request: one that forbids a page gets
		// its refusal (ADR 081 §8).
		if req.AuthRequest == nil || !slices.Contains(req.AuthRequest.Prompt, domain.AuthRequestPromptNone) {
			return flowengine.StepResult{}, fmt.Errorf("flow service: start without definition")
		}
		result, answered, err := s.stateMachine.AnswerWithoutSignIn(ctx, flowengine.StartInput{
			Purpose: req.Purpose,
			AuthRequest: &flowengine.AuthRequestRef{
				ID:        req.AuthRequest.ID,
				ProjectID: req.AuthRequest.ProjectID,
				Client:    req.AuthRequest.Client,
				None:      true,
			},
		})
		if err == nil && !answered {
			return flowengine.StepResult{}, fmt.Errorf("flow service: a request without a definition was not refused")
		}
		return result, err
	}
	// A supplied session id must name a real session; reject an empty value up
	// front so it maps to 400 rather than silently producing an unlinked flow.
	if req.SessionID != nil && *req.SessionID == "" {
		return flowengine.StepResult{}, domain.ErrRequestInvalid().WithMessage("session_id must not be empty")
	}

	// The definition names its schema by objectType or id, but the flow and
	// the users it creates are validated against one revision, pinned here at
	// start.
	userSchema, schemaErr := resolveUserSchema(ctx, s.v2Pool.Statements(), s.builtinBases, req.Definition.ProjectID, req.Definition.UserSchema)
	if schemaErr != nil {
		return flowengine.StepResult{}, domain.ErrInternal(schemaErr).WithMessage(
			fmt.Sprintf("failed to resolve user schema %q of flow definition %s", req.Definition.UserSchema, req.Definition.RevisionID))
	}

	// Mint and stamp before the state machine so Path B emits during Start
	// (auth.attempt.created) share flow_id / session_id with Path A request.api.
	flowID, err := s.v2Pool.Statements().NewManagedID(string(domain.PrefixFlow))
	if err != nil {
		return flowengine.StepResult{}, fmt.Errorf("flow service: mint flow id: %w", err)
	}
	audit.BindPublicRequest(ctx, req.Definition.ProjectID, flowID, "")
	// The flow is a carrier, and so is the attempt the state machine creates
	// for it: both store the chain this request is in from here on. A flow
	// created for an authorization request is in that request's chain, which
	// AdmitAuthRequest joined.
	correlationID, err := audit.EnsureCorrelation(ctx)
	if err != nil {
		return flowengine.StepResult{}, err
	}

	in := flowengine.StartInput{
		ID:            flowID,
		Definition:    req.Definition,
		Purpose:       req.Purpose,
		RedirectURI:   req.RedirectURI,
		UserSchemaURL: userSchema.RevisionID,
		UserSchemaRaw: userSchema.Schema,
		CorrelationID: correlationID,
		LoginHint:     req.LoginHint,
	}
	if req.AuthRequest != nil {
		in.AuthRequest = &flowengine.AuthRequestRef{
			ID:        req.AuthRequest.ID,
			ProjectID: req.AuthRequest.ProjectID,
			Client:    req.AuthRequest.Client,
			None:      slices.Contains(req.AuthRequest.Prompt, domain.AuthRequestPromptNone),
		}
		// The session answers a sign-in only: a page that asks to register,
		// to prove a credential afresh or for any other purpose gets its
		// step. A client anyone could present gets the page, where the
		// person sees what signs in. prompt=select_account asks for a page: the person picks the
		// account by signing in, until account choice is a step (ADR 081
		// §11). prompt=create asks for a new account, which no session holds.
		if req.BrowserSession != nil && req.Purpose == domain.FlowDefinitionPurposeLogin && req.AuthRequest.ClientIdentityAssured &&
			!slices.Contains(req.AuthRequest.Prompt, domain.AuthRequestPromptSelectAccount) &&
			!slices.Contains(req.AuthRequest.Prompt, domain.AuthRequestPromptCreate) {
			answers, err := sessionMayAnswer(ctx, s.v2Pool.Statements(), s.requirements, req.AuthRequest.AuthRequest, *req.BrowserSession, userSchema.RevisionID, time.Now())
			if err != nil {
				return flowengine.StepResult{}, fmt.Errorf("flow service: read the browser's session: %w", err)
			}
			if answers {
				in.AuthRequest.LiveSession = &flowengine.LiveSession{ID: req.BrowserSession.ID, UserID: req.BrowserSession.UserID}
			}
		}
	}
	if resolution := RuntimeResolutionFromContext(ctx); resolution != nil {
		if resolution.Deployment != nil {
			in.DeploymentID = resolution.Deployment.ID
		}
		if resolution.Release != nil {
			in.ReleaseID = resolution.Release.ID
		}
	}

	// A flow that ends as it starts runs against no session of its own, so
	// a client that renews silently leaves none behind.
	result, answered, err := s.stateMachine.AnswerWithoutSignIn(ctx, in)
	if err != nil || answered {
		return result, err
	}
	sessionID, newSession, err := s.resolveFlowSession(ctx, req)
	if err != nil {
		return flowengine.StepResult{}, err
	}
	audit.BindPublicRequest(ctx, req.Definition.ProjectID, flowID, sessionID)
	in.Session = flowengine.SessionRef{ID: sessionID}
	in.NewSession = newSession
	return s.stateMachine.Start(ctx, in)
}

// sessionMayAnswer reports whether the browser's session may answer request
// without a sign-in: it is active and signed in to an active user, who last
// proved a credential within the request's max_age, and its checks meet the
// serving release's authentication policy (ADR 097 §4.1). `prompt=login` is a
// max_age of 0, which no session meets. The user must be one the flow's
// definition signs in, of its user schema (userSchemaURL), and the one the
// request's login_hint names, when it names one.
func sessionMayAnswer(ctx context.Context, stmts AllStatements, requirements *AuthenticationPolicy, request *domain.AuthRequest, browser BrowserSession, userSchemaURL string, now time.Time) (bool, error) {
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
	// A sign-in through the definition finds only users of its schema
	// (ADR 058 §5): a session of anyone else's is no answer for it.
	revisions, err := userSchemaRevisionURLs(ctx, stmts, request.ProjectID, userSchemaURL)
	// The flow resolved this schema a moment ago.
	if errors.Is(err, domain.ErrJSONSchemaNotFound()) {
		return false, domain.ErrInternal(err).WithMessage("user schema revision not found")
	}
	if err != nil {
		return false, err
	}
	if !slices.Contains(revisions, user.SchemaURL) {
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

func (s *flowService) AdmitAuthRequest(ctx context.Context, in AdmitAuthRequestInput) (_ *AdmittedAuthRequest, err error) {
	ctx, end := startSpan(ctx, "FlowService.AdmitAuthRequest")
	defer end(&err)

	request, err := s.v2Pool.Statements().GetAuthRequest(ctx, in.ProjectID, in.ID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrFlowAuthRequestInvalid()
		}
		return nil, fmt.Errorf("flow service: read auth request: %w", err)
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
	client, err := requestingClient(ctx, s.clients, request)
	if err != nil {
		return nil, err
	}
	target, err := url.Parse(request.RedirectURI)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("the authorization request holds a redirect URI that does not parse")
	}
	return &AdmittedAuthRequest{AuthRequest: request, Client: flowengine.RequestingClient{
		ID:            request.ClientID,
		ApplicationID: client.ApplicationID,
		Name:          client.Name,
		RedirectHost:  target.Host,
		DocumentHost:  client.DocumentHost,
		FirstParty:    client.FirstParty,
	}, ClientIdentityAssured: clientIdentityAssured(client, target)}, nil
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

func (s *flowService) Submit(ctx context.Context, req SubmitFlowRequest) (res flowengine.StepResult, err error) {
	ctx, end := startSpan(ctx, "FlowService.Submit")
	defer end(&err)
	defer func() { metrics.RecordFlowTransition(ctx, metrics.FlowSubmit, flowResult(res, err)) }()

	if req.State == nil {
		return flowengine.StepResult{}, fmt.Errorf("flow service: submit without state")
	}
	ctx = withRequestAttemptCache(ctx)
	defs := flowDefinitions{pool: s.v2Pool, projectID: req.State.ProjectID}
	// todo: gracefully handle when the definition was updated (status, steps, etc.,) since the flow started
	in := flowengine.SubmitInput{
		Action:            req.Action,
		Fields:            req.Fields,
		GateProofs:        req.GateProofs,
		ChallengeResponse: req.ChallengeResponse,
		PasskeyRP:         req.PasskeyRP,
	}
	if req.SSOProviderID != nil {
		in.SSOProvider = &flowengine.SSOProviderRef{ID: *req.SSOProviderID}
	}
	in.SSOReturn = req.SSOReturn
	return s.stateMachine.Process(ctx, defs, req.State, in)
}

func (s *flowService) GetStep(ctx context.Context, req GetFlowStepRequest) (res flowengine.StepResult, err error) {
	ctx, end := startSpan(ctx, "FlowService.GetStep")
	defer end(&err)
	defer func() { metrics.RecordFlowTransition(ctx, metrics.FlowRender, flowResult(res, err)) }()

	if req.State == nil {
		return flowengine.StepResult{}, fmt.Errorf("flow service: get step without state")
	}
	result, err := s.stateMachine.Render(ctx, flowDefinitions{pool: s.v2Pool, projectID: req.State.ProjectID}, req.State)
	if err != nil {
		return flowengine.StepResult{}, err
	}
	// A render may resolve parked SSO state. Return its updated cookie before
	// attempting issuance, just as Start and Submit do.
	if result.Step != nil && result.Step.SignupRequired && !result.Reseal {
		if s.protection == nil {
			return flowengine.StepResult{}, domain.ErrFlowIntegrity()
		}
		result.Step.SignupChallenge, err = s.protection.Challenge(ctx, result.State)
		if err != nil {
			return flowengine.StepResult{}, err
		}
	}
	return result, nil
}

// flowDefinitions looks up a flow definition by id within the flow's
// project.
type flowDefinitions struct {
	pool      *DB
	projectID string
}

func (d flowDefinitions) Definition(ctx context.Context, id string) (*domain.FlowDefinition, error) {
	return d.pool.Statements().GetFlowDefinitionRevision(ctx, d.projectID, id)
}
