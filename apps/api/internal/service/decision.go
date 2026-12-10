package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/authz/appmodel"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// DecisionAPI is an API as the decision service reads it: the document
// revision that declares it, its clients and its actions.
type DecisionAPI struct {
	ApplicationID string
	// RevisionID is the application revision whose rules decide.
	RevisionID string
	Identifier string
	// Clients are the client IDs that may ask for decisions about it.
	Clients []string
	// Scopes are the scopes the API defines.
	Scopes  []string
	Actions []domain.DecisionAction
}

// DecisionAPIResolver finds the API a project serves under an identifier.
// An unknown one is [domain.ErrApplicationNotFound].
type DecisionAPIResolver interface {
	ResolveDecisionAPI(ctx context.Context, projectID, identifier string) (*DecisionAPI, error)
}

// DecisionClientAuthenticator authenticates a client of a project with its
// secret. A wrong secret or unknown client is any error that is no server
// fault.
type DecisionClientAuthenticator interface {
	AuthenticateDecisionClient(ctx context.Context, projectID, clientID, secret string) error
}

// DecisionToken is an access token as Zitadel verified it for a decision.
type DecisionToken struct {
	Audience []string
	Caller   domain.DecisionCallerChain
	// DelegationEnded is true when the token was issued under a delegation
	// that is revoked or expired since.
	DelegationEnded bool
}

// DecisionTokenVerifier verifies an access token a project issued: its
// signature with the project's keys, typ, issuer, expiry, and its session,
// grant or delegation. A token it refuses is [domain.ErrInvalidToken] or
// [domain.ErrTokenRevoked]; any other error is a server fault.
type DecisionTokenVerifier interface {
	VerifyDecisionToken(ctx context.Context, projectID, token string) (*DecisionToken, error)
}

// DecisionRequest is one call of requestDecision.
type DecisionRequest struct {
	ClientID     string
	ClientSecret string
	Token        string
	API          string
	Action       string
	Context      map[string]any
	Resource     string
}

// DecisionService answers an API's questions about an action and records
// every answer (docs/design/api/agent-authority.md §3).
type DecisionService struct {
	db       StatementPool
	apis     DecisionAPIResolver
	clients  DecisionClientAuthenticator
	tokens   DecisionTokenVerifier
	now      func() time.Time
	compiled decisionRuleCache
	// receipts signs an answered decision's receipt; nil signs none.
	receipts *DecisionReceipts
	// relations answers allowed() in rules; nil fails a rule that calls it.
	relations DecisionRelations
}

// DecisionRelations answers allowed(relation, object) in decision rules from
// the project's own authorization model (on-ramp.md §5).
type DecisionRelations interface {
	// DecisionChecker is nil when the project has no model.
	DecisionChecker(ctx context.Context, projectID string) (RelationAllower, error)
}

// RelationAllower answers one decision's allowed() calls against one model.
// A question that does not fit the model, or reads too much, wraps
// [policy.ErrDecisionRelation].
type RelationAllower interface {
	Allowed(ctx context.Context, subject appmodel.Subject, relation string, object appmodel.Ref) (bool, error)
}

// NewDecisionService builds the service.
func NewDecisionService(db StatementPool, apis DecisionAPIResolver, clients DecisionClientAuthenticator, tokens DecisionTokenVerifier, receipts *DecisionReceipts, relations DecisionRelations) *DecisionService {
	return &DecisionService{db: db, apis: apis, clients: clients, tokens: tokens, receipts: receipts, relations: relations, now: time.Now}
}

// withReceipt sets d's receipt, once d is answered.
func (s *DecisionService) withReceipt(ctx context.Context, d *domain.Decision) (*domain.Decision, error) {
	if s.receipts == nil {
		return d, nil
	}
	var answers []*domain.ApprovalAnswer
	if d.ApprovalID != "" && d.ApprovalStatus != domain.ApprovalStatusPending {
		var err error
		answers, err = s.db.Statements().ListApprovalAnswers(ctx, d.ProjectID, d.ApprovalID)
		if err != nil {
			return nil, mapStorageError(err)
		}
	}
	receipt, err := s.receipts.Sign(ctx, d, answers)
	if err != nil {
		return nil, err
	}
	d.Receipt = receipt
	return d, nil
}

// RequestDecision authenticates the API's client, verifies the caller's
// token itself, runs the action's rules and records the answer with its
// event. A rule that asks opens an approval.
func (s *DecisionService) RequestDecision(ctx context.Context, in DecisionRequest) (_ *domain.Decision, err error) {
	ctx, end := startSpan(ctx, "DecisionService.RequestDecision")
	defer end(&err)

	projectID, err := tokenProject(in.Token)
	if err != nil {
		return nil, err
	}
	if err := s.authenticate(ctx, projectID, in.ClientID, in.ClientSecret); err != nil {
		return nil, err
	}
	api, err := s.apis.ResolveDecisionAPI(ctx, projectID, in.API)
	if err != nil {
		if errors.Is(err, domain.ErrApplicationNotFound()) {
			return nil, domain.ErrDecisionInvalid("the project declares no API " + in.API)
		}
		return nil, err
	}
	// Another API's client learns nothing more of this one than a stranger.
	if !slices.Contains(api.Clients, in.ClientID) {
		return nil, domain.ErrDecisionClientUnauthorized()
	}
	token, err := s.tokens.VerifyDecisionToken(ctx, projectID, in.Token)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidToken()) || errors.Is(err, domain.ErrTokenRevoked()) {
			return nil, domain.ErrDecisionTokenInvalid().WithParent(err)
		}
		return nil, err
	}
	if !slices.Contains(token.Audience, api.Identifier) {
		return nil, domain.ErrDecisionInvalid("the token was issued for another API; api must equal its aud")
	}
	index := slices.IndexFunc(api.Actions, func(a domain.DecisionAction) bool { return a.Name == in.Action })
	if index < 0 {
		return nil, domain.ErrDecisionInvalid("the API declares no action " + in.Action)
	}
	action := api.Actions[index]
	if len(in.Resource) > domain.MaxDecisionResource {
		return nil, domain.ErrDecisionInvalid("resource is longer than 512 bytes")
	}
	rules, err := s.compiled.get(api, action)
	if err != nil {
		// applyLoginConfig refuses rules that do not compile, so this is a
		// document written before the check: the server cannot decide.
		return nil, domain.ErrInternal(err)
	}
	callContext, err := rules.CheckContext(in.Context)
	if err != nil {
		return nil, domain.ErrDecisionInvalid(strings.TrimPrefix(err.Error(), "policy: "))
	}

	now := s.now().UTC()
	decision := &domain.Decision{
		ProjectID:             projectID,
		ApplicationID:         api.ApplicationID,
		ApplicationRevisionID: api.RevisionID,
		API:                   api.Identifier,
		AskedBy:               in.ClientID,
		Action:                action.Name,
		Context:               callContext,
		Resource:              in.Resource,
		Caller:                token.Caller,
		ApprovalStatus:        "",
	}
	switch {
	case token.DelegationEnded:
		decision.Decision, decision.Reason = domain.DecideDeny, domain.DecisionReasonDelegation
	case action.Scope != "" && !slices.Contains(token.Caller.Scopes, action.Scope):
		decision.Decision, decision.Reason = domain.DecideDeny, domain.DecisionReasonScope
	default:
		relations := s.decisionRelations(projectID, token.Caller)
		match, err := rules.Decide(ctx, policy.DecisionInput{
			Caller: policy.DecisionCaller{
				UserID:    token.Caller.UserID,
				ClientID:  token.Caller.ClientID,
				Delegated: token.Caller.Delegated(),
				Scopes:    token.Caller.Scopes,
			},
			Context:  callContext,
			Resource: in.Resource,
			Allowed:  relations.allowed,
		})
		if err != nil {
			if errors.Is(err, policy.ErrDecisionContext) || errors.Is(err, policy.ErrDecisionRelation) {
				return nil, domain.ErrDecisionInvalid(strings.ReplaceAll(err.Error(), "policy: ", ""))
			}
			if relations.err != nil {
				return nil, relations.err
			}
			return nil, domain.ErrInternal(err)
		}
		for _, check := range match.Relations {
			decision.Relations = append(decision.Relations, domain.AuthzRelationCheck{
				Relation: check.Relation, Object: check.Object, Subject: relations.subject.String(), Allowed: check.Allowed,
			})
		}
		decision.Decision, decision.Rule = match.Decide, match.Rule
		decision.Reason = domain.DecisionReasonRule
		if match.Rule == "" {
			decision.Reason = domain.DecisionReasonNoRule
		}
		decision.ApprovalsRequired = match.Approvals
	}
	switch decision.Decision {
	case domain.DecideAllow:
		decision.Status, decision.ExpiresAt = domain.DecisionStatusAllowed, now.Add(domain.DecisionAllowTTL)
	case domain.DecideAsk:
		decision.Status, decision.ExpiresAt = domain.DecisionStatusPending, now.Add(domain.DecisionAskTTL)
		decision.ApprovalStatus = domain.ApprovalStatusPending
	default:
		decision.Status, decision.ExpiresAt = domain.DecisionStatusDenied, now
	}

	// A decision is a carrier: its events, and those of the requests that
	// act on it later, share its id as their chain.
	if decision.ID, err = s.db.Statements().NewManagedID(string(domain.PrefixDecision)); err != nil {
		return nil, err
	}
	audit.JoinCorrelation(ctx, decision.ID)
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.CreateDecision(ctx, decision); err != nil {
			return err
		}
		return emitDecisionAsked(ctx, stmts, decision)
	})
	if err != nil {
		return nil, mapStorageError(err)
	}
	return s.withReceipt(ctx, decision)
}

// GetDecision reads a decision for one of its API's clients. A decision
// whose time ran out reads as what the job will make of it.
func (s *DecisionService) GetDecision(ctx context.Context, clientID, secret, decisionID string) (_ *domain.Decision, err error) {
	ctx, end := startSpan(ctx, "DecisionService.GetDecision")
	defer end(&err)
	decision, err := s.clientDecision(ctx, clientID, secret, decisionID)
	if err != nil {
		return nil, err
	}
	lapse(decision, s.now())
	return s.withReceipt(ctx, decision)
}

// ReportOutcome records how an allowed action ended, once, before the
// decision expires.
func (s *DecisionService) ReportOutcome(ctx context.Context, clientID, secret, decisionID, outcome string, detail json.RawMessage) (_ *domain.Decision, err error) {
	ctx, end := startSpan(ctx, "DecisionService.ReportOutcome")
	defer end(&err)
	var status domain.DecisionStatus
	switch outcome {
	case string(domain.DecisionStatusSucceeded), string(domain.DecisionStatusFailed):
		status = domain.DecisionStatus(outcome)
	default:
		return nil, domain.ErrDecisionInvalid("outcome must be succeeded or failed")
	}
	if len(detail) > domain.MaxDecisionOutcomeDetail {
		return nil, domain.ErrDecisionInvalid("detail is larger than 2 KiB")
	}
	if len(detail) > 0 {
		var object map[string]any
		if err := json.Unmarshal(detail, &object); err != nil || object == nil {
			return nil, domain.ErrDecisionInvalid("detail must be a JSON object")
		}
	}
	decision, err := s.clientDecision(ctx, clientID, secret, decisionID)
	if err != nil {
		return nil, err
	}
	lapse(decision, s.now())
	if decision.Status != domain.DecisionStatusAllowed {
		return nil, domain.ErrDecisionConflict(decision.Status)
	}
	decision.Status = status
	decision.OutcomeDetail = detail
	audit.JoinCorrelation(ctx, decision.ID)
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.UpdateDecision(ctx, decision, domain.DecisionStatusAllowed, decision.ApprovalStatus); err != nil {
			return err
		}
		return emitOutcomeReported(ctx, stmts, decision)
	})
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		// Another report, or the job, came first.
		current, readErr := s.db.Statements().GetDecision(ctx, decisionID)
		if readErr != nil {
			return nil, mapStorageError(readErr)
		}
		return nil, domain.ErrDecisionConflict(current.Status)
	}
	if err != nil {
		return nil, mapStorageError(err)
	}
	return s.withReceipt(ctx, decision)
}

// clientDecision reads a decision for a client that authenticates in the
// decision's project and is one of its API's clients now. Anything else is
// not found: a stranger learns nothing of which decisions exist.
func (s *DecisionService) clientDecision(ctx context.Context, clientID, secret, decisionID string) (*domain.Decision, error) {
	if !domain.PrefixDecision.Matches(decisionID) {
		return nil, domain.ErrDecisionNotFound()
	}
	decision, err := s.db.Statements().GetDecision(ctx, decisionID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrDecisionClientUnauthorized()
	}
	if err != nil {
		return nil, mapStorageError(err)
	}
	if err := s.authenticate(ctx, decision.ProjectID, clientID, secret); err != nil {
		return nil, err
	}
	// The client that asked is checked too: taking a client off the API
	// ends its access to the decisions it asked for.
	api, err := s.apis.ResolveDecisionAPI(ctx, decision.ProjectID, decision.API)
	if err != nil && !errors.Is(err, domain.ErrApplicationNotFound()) {
		return nil, err
	}
	if err != nil || !slices.Contains(api.Clients, clientID) {
		return nil, domain.ErrDecisionNotFound()
	}
	return decision, nil
}

func (s *DecisionService) authenticate(ctx context.Context, projectID, clientID, secret string) error {
	if clientID == "" || secret == "" {
		return domain.ErrDecisionClientUnauthorized()
	}
	err := s.clients.AuthenticateDecisionClient(ctx, projectID, clientID, secret)
	if err == nil {
		return nil
	}
	// Only a refusal means no: an outage, or an error nothing classified,
	// stays a server fault and never reads as a bad credential.
	if domain.IsServerFault(err) || errors.Is(err, domain.ErrUnavailable()) {
		return err
	}
	return domain.ErrDecisionClientUnauthorized().WithParent(err)
}

// lapse reads a decision whose time ran out as what the job makes of it: an
// allowed one without an outcome as unknown, a pending one as expired.
func lapse(d *domain.Decision, now time.Time) {
	if now.Before(d.ExpiresAt) {
		return
	}
	switch d.Status {
	case domain.DecisionStatusAllowed:
		d.Status = domain.DecisionStatusUnknown
	case domain.DecisionStatusPending:
		d.Status = domain.DecisionStatusExpired
		d.ApprovalStatus = domain.ApprovalStatusExpired
	}
}

// tokenProject reads the project from the token's issuer before the token
// is verified: the project's keys then verify it, so a token that lies about
// its issuer is refused there. A project's issuer ends in /oauth/{project_id}
// on the back channel and on every origin it serves.
func tokenProject(token string) (string, error) {
	parsed, err := jwt.ParseSigned(token, accessTokenAlgorithms)
	if err != nil {
		return "", domain.ErrDecisionTokenInvalid().WithParent(err)
	}
	var claims struct {
		Issuer string `json:"iss"`
	}
	if err := parsed.UnsafeClaimsWithoutVerification(&claims); err != nil {
		return "", domain.ErrDecisionTokenInvalid().WithParent(err)
	}
	issuer, err := url.Parse(claims.Issuer)
	if err != nil {
		return "", domain.ErrDecisionTokenInvalid().WithParent(err)
	}
	segments := strings.Split(strings.TrimSuffix(issuer.Path, "/"), "/")
	if len(segments) < 2 || segments[len(segments)-2] != "oauth" || !domain.PrefixProject.Matches(segments[len(segments)-1]) {
		return "", domain.ErrDecisionTokenInvalid()
	}
	return segments[len(segments)-1], nil
}

// decisionRuleCache keeps compiled actions by revision, so a call compiles
// an action's rules once per document revision.
type decisionRuleCache struct {
	mu    sync.Mutex
	rules map[string]*policy.DecisionRules
}

// maxCachedDecisionActions bounds the cache; it is emptied when full.
const maxCachedDecisionActions = 1024

func (c *decisionRuleCache) get(api *DecisionAPI, action domain.DecisionAction) (*policy.DecisionRules, error) {
	key := api.RevisionID + "\x00" + api.Identifier + "\x00" + action.Name
	c.mu.Lock()
	rules, ok := c.rules[key]
	c.mu.Unlock()
	if ok {
		return rules, nil
	}
	rules, err := policy.CompileDecisionAction(api.Identifier, action)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rules == nil || len(c.rules) >= maxCachedDecisionActions {
		c.rules = make(map[string]*policy.DecisionRules)
	}
	c.rules[key] = rules
	return rules, nil
}

// decisionRelationRun answers the allowed() calls of one decision for its
// caller: the user acted for, or the client when it acts as itself. The
// project's model is read once, at the first call.
type decisionRelationRun struct {
	service   DecisionRelations
	projectID string
	subject   appmodel.Subject
	loaded    bool
	checker   RelationAllower
	// err is a server fault the run met, returned as it is.
	err error
}

func (s *DecisionService) decisionRelations(projectID string, caller domain.DecisionCallerChain) *decisionRelationRun {
	subject := appmodel.Subject{Type: appmodel.TypeUser, ID: caller.UserID}
	if caller.UserID == "" {
		subject = appmodel.Subject{Type: appmodel.TypeClient, ID: caller.ClientID}
	}
	return &decisionRelationRun{service: s.relations, projectID: projectID, subject: subject}
}

func (r *decisionRelationRun) allowed(ctx context.Context, relation, object string) (bool, error) {
	if r.service == nil {
		return false, fmt.Errorf("%w: this server does not check relations", policy.ErrDecisionRelation)
	}
	if !r.loaded {
		checker, err := r.service.DecisionChecker(ctx, r.projectID)
		if err != nil {
			r.err = err
			return false, err
		}
		r.checker, r.loaded = checker, true
	}
	if r.checker == nil {
		return false, fmt.Errorf("%w: the project has no authorization model; add authorization.model to the login config", policy.ErrDecisionRelation)
	}
	ref, err := appmodel.ParseRef(object)
	if err != nil {
		return false, fmt.Errorf("%w: allowed(%q, %q): %v", policy.ErrDecisionRelation, relation, object, err)
	}
	allowed, err := r.checker.Allowed(ctx, r.subject, relation, ref)
	if errors.Is(err, policy.ErrDecisionRelation) {
		return false, fmt.Errorf("allowed(%q, %q): %w", relation, object, err)
	}
	if err != nil {
		r.err = err
	}
	return allowed, err
}
