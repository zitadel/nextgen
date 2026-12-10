package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// Approver is a person signed in to a project to answer an approval, and how
// recently they proved it was them.
type Approver struct {
	UserID string
	// Method is the newest check of the sign-in that counts for an
	// approval: domain.ApprovalMethodPasskey for a passkey with user
	// verification, domain.ApprovalMethodSSO for the company's identity
	// provider. Empty when the sign-in has neither.
	Method string
	// CheckedAt is when that check happened.
	CheckedAt time.Time
}

// ApproverAuthenticator reads who signed in to a project from the token the
// approval page holds. A token it refuses is any error that is no server
// fault.
type ApproverAuthenticator interface {
	AuthenticateApprover(ctx context.Context, projectID, token string) (*Approver, error)
}

// ApproverChecker answers whether a user of a project holds approver on an
// API, directly or through a team, and whether a user of the platform
// project is an admin of a project, for one of Zitadel's own operations.
type ApproverChecker interface {
	IsApprover(ctx context.Context, projectID, api, userID string) (bool, error)
	IsProjectAdmin(ctx context.Context, projectID, userID string) (bool, error)
}

// Approval is an approval with the decision it belongs to and the answers
// given so far.
type Approval struct {
	Decision *domain.Decision
	Answers  []*domain.ApprovalAnswer
	// AskedBy names who asks, so an approver reads a name, not an ID.
	AskedBy ApprovalAskedBy
}

// ApprovalAskedBy names the caller of an approval's decision for the people
// who answer it. Names are best effort: one that cannot be read is left
// empty, and the page falls back to the caller's IDs.
type ApprovalAskedBy struct {
	// ClientName is the name the acting client gives itself (its metadata
	// document's client_name, or its application's name).
	ClientName string
	// User is the user acted for; nil for a client acting as itself.
	User *domain.UserRef
}

// ApprovalClients reads a project's client by its ID, for its name.
type ApprovalClients interface {
	Client(ctx context.Context, projectID, deploymentID, clientID string) (domain.ApplicationClientDocument, error)
}

// ApprovalService lets the people who hold approver on an API answer the
// approvals its rules ask for (docs/design/api/agent-authority.md §4).
type ApprovalService struct {
	db        StatementPool
	approvers ApproverAuthenticator
	checker   ApproverChecker
	clients   ApprovalClients
	users     UserRefResolver
	platform  string
	now       func() time.Time
}

// NewApprovalService builds the service. platformProjectID is the project
// whose people sign in to answer one of Zitadel's own operations. clients
// and users name who asks; either may be nil, and the approval then carries
// IDs only.
func NewApprovalService(db StatementPool, platformProjectID string, approvers ApproverAuthenticator, checker ApproverChecker, clients ApprovalClients, users UserRefResolver) *ApprovalService {
	return &ApprovalService{db: db, platform: platformProjectID, approvers: approvers, checker: checker, clients: clients, users: users, now: time.Now}
}

// callerProject is the project whose issuer issued the token of the
// decision's caller, where its client and user live and where its approvers
// sign in: an API's own, and the platform project for one of Zitadel's own
// operations, which the platform's people approve.
func (s *ApprovalService) callerProject(decision *domain.Decision) string {
	if decision.Own() {
		return s.platform
	}
	return decision.ProjectID
}

// approval is decision with its answers and who asks.
func (s *ApprovalService) approval(ctx context.Context, decision *domain.Decision) (*Approval, error) {
	answers, err := s.db.Statements().ListApprovalAnswers(ctx, decision.ProjectID, decision.ApprovalID)
	if err != nil {
		return nil, mapStorageError(err)
	}
	return &Approval{Decision: decision, Answers: answers, AskedBy: s.askedBy(ctx, decision)}, nil
}

// askedBy names the decision's caller. A name it cannot read stays empty:
// it is for the page, and the IDs are always there.
func (s *ApprovalService) askedBy(ctx context.Context, decision *domain.Decision) ApprovalAskedBy {
	var by ApprovalAskedBy
	if s.clients != nil {
		// No deployment: the client as the project serves it now.
		if client, err := s.clients.Client(ctx, s.callerProject(decision), "", decision.Caller.ClientID); err == nil {
			by.ClientName = client.Name
		}
	}
	if s.users != nil && decision.Caller.UserID != "" {
		refs, err := s.users.ResolveUserRefs(ctx, s.callerProject(decision), []string{decision.Caller.UserID})
		if ref, ok := refs[decision.Caller.UserID]; err == nil && ok {
			by.User = &ref
		}
	}
	return by
}

// GetApproval reads an approval for a person who may answer it.
func (s *ApprovalService) GetApproval(ctx context.Context, token, approvalID string) (_ *Approval, err error) {
	ctx, end := startSpan(ctx, "ApprovalService.GetApproval")
	defer end(&err)
	decision, approver, err := s.approverDecision(ctx, token, approvalID)
	if err != nil {
		return nil, err
	}
	if err := s.mayAnswer(ctx, decision, approver); err != nil {
		return nil, err
	}
	lapse(decision, s.now())
	return s.approval(ctx, decision)
}

// ApprovalSignIn is where the approval page signs an approver in: the
// approval's project and the origin of its live deployment, whose issuer of
// the project the approver signs in at. For one of Zitadel's own operations
// it is the platform project with no origin: the platform issuer.
type ApprovalSignIn struct {
	ProjectID string
	Origin    string
}

// SignIn finds where an approver of approvalID signs in. It needs no
// credential: the approval ID is opaque and unguessable, and the answer says
// nothing of the approval itself. A project with nothing deployed has no
// issuer to sign in at, and is the same 404 as an unknown approval.
func (s *ApprovalService) SignIn(ctx context.Context, approvalID string) (_ *ApprovalSignIn, err error) {
	ctx, end := startSpan(ctx, "ApprovalService.SignIn")
	defer end(&err)
	if !domain.PrefixApproval.Matches(approvalID) {
		return nil, domain.ErrApprovalNotFound()
	}
	stmts := s.db.Statements()
	decision, err := stmts.GetDecisionByApproval(ctx, approvalID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrApprovalNotFound()
	}
	if err != nil {
		return nil, mapStorageError(err)
	}
	// Only an approval someone may still answer is signed in to, and the
	// answer for any other says nothing about it.
	lapse(decision, s.now())
	if decision.ApprovalStatus != domain.ApprovalStatusPending {
		return nil, domain.ErrApprovalNotFound()
	}
	// One of Zitadel's own operations is approved on the platform issuer,
	// which the API names without an origin.
	if decision.Own() {
		return &ApprovalSignIn{ProjectID: s.platform}, nil
	}
	deployment, err := newestPrimary(ctx, stmts, decision.ProjectID)
	if err != nil {
		return nil, mapStorageError(err)
	}
	if deployment == nil || len(deployment.Targets) == 0 {
		return nil, domain.ErrApprovalNotFound()
	}
	return &ApprovalSignIn{ProjectID: decision.ProjectID, Origin: deployment.Targets[0].Origin}, nil
}

// Answer records one person's approve or decline. Enough approvals grant
// the approval and allow the decision for five minutes; one decline ends
// it.
func (s *ApprovalService) Answer(ctx context.Context, token, approvalID, answer string) (_ *Approval, err error) {
	ctx, end := startSpan(ctx, "ApprovalService.Answer")
	defer end(&err)
	if answer != domain.ApprovalAnswerApprove && answer != domain.ApprovalAnswerDecline {
		return nil, domain.ErrApprovalConflict("an answer is approve or decline")
	}
	decision, approver, err := s.approverDecision(ctx, token, approvalID)
	if err != nil {
		return nil, err
	}
	if err := s.mayAnswer(ctx, decision, approver); err != nil {
		return nil, err
	}
	now := s.now()
	if approver.Method != domain.ApprovalMethodPasskey && approver.Method != domain.ApprovalMethodSSO ||
		approver.CheckedAt.IsZero() || now.Sub(approver.CheckedAt) > domain.ApprovalStepUpMaxAge {
		return nil, domain.ErrApprovalStepUpRequired()
	}
	lapse(decision, now)
	if decision.ApprovalStatus != domain.ApprovalStatusPending {
		return nil, domain.ErrApprovalConflict("this approval is " + string(decision.ApprovalStatus))
	}

	given := &domain.ApprovalAnswer{
		ProjectID:  decision.ProjectID,
		ApprovalID: decision.ApprovalID,
		DecisionID: decision.ID,
		ApproverID: approver.UserID,
		Answer:     answer,
		Method:     approver.Method,
	}
	audit.JoinCorrelation(ctx, decision.ID)
	fromStatus, fromApproval := decision.Status, decision.ApprovalStatus
	switch answer {
	case domain.ApprovalAnswerDecline:
		decision.Status = domain.DecisionStatusDeclined
		decision.ApprovalStatus = domain.ApprovalStatusDeclined
	default:
		decision.ApprovalsGiven++
		if decision.ApprovalsGiven >= decision.ApprovalsRequired {
			decision.Status = domain.DecisionStatusAllowed
			decision.ApprovalStatus = domain.ApprovalStatusGranted
			decision.ExpiresAt = now.Add(domain.DecisionAllowTTL)
		}
	}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.CreateApprovalAnswer(ctx, given); err != nil {
			return err
		}
		// The compare-and-set keeps two answers that race from both counting
		// against one stored count.
		if err := stmts.UpdateDecision(ctx, decision, fromStatus, fromApproval); err != nil {
			return err
		}
		if err := emitApprovalAnswered(ctx, stmts, decision, given); err != nil {
			return err
		}
		if decision.ApprovalStatus == domain.ApprovalStatusPending {
			return nil
		}
		return emitApprovalClosed(ctx, stmts, decision, false)
	})
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		return nil, domain.ErrApprovalConflict("you already answered this approval")
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrApprovalConflict("this approval changed while you answered; read it again")
	}
	if err != nil {
		return nil, mapStorageError(err)
	}
	return s.approval(ctx, decision)
}

// approverDecision reads the approval's decision and the person signed in
// to its project. An unknown approval is not found.
func (s *ApprovalService) approverDecision(ctx context.Context, token, approvalID string) (*domain.Decision, *Approver, error) {
	if !domain.PrefixApproval.Matches(approvalID) {
		return nil, nil, domain.ErrApprovalNotFound()
	}
	if token == "" {
		return nil, nil, domain.ErrApprovalUnauthorized()
	}
	decision, err := s.db.Statements().GetDecisionByApproval(ctx, approvalID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil, domain.ErrApprovalNotFound()
	}
	if err != nil {
		return nil, nil, mapStorageError(err)
	}
	approver, err := s.approvers.AuthenticateApprover(ctx, s.callerProject(decision), token)
	if err != nil {
		if e, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(e) {
			return nil, nil, err
		}
		if errors.Is(err, domain.ErrUnavailable()) {
			return nil, nil, err
		}
		return nil, nil, domain.ErrApprovalUnauthorized().WithParent(err)
	}
	return decision, approver, nil
}

// mayAnswer lets through a person who holds approver on the decision's API
// and is neither the user it acts for nor anyone in the chain that acts. One
// of Zitadel's own operations is answered by the person the agent acts for,
// their passkey on their own agent's act, or by an admin of the project it
// acts on (docs/design/api/agent-authority.md §4).
func (s *ApprovalService) mayAnswer(ctx context.Context, decision *domain.Decision, approver *Approver) error {
	if approver.UserID == "" {
		return domain.ErrApprovalForbidden()
	}
	if decision.Own() {
		if approver.UserID == decision.Caller.UserID {
			return nil
		}
		project := decision.OwnDecisionProjectID()
		if project == "" {
			// An operation on someone's own account: only they approve it.
			return domain.ErrApprovalForbidden()
		}
		ok, err := s.checker.IsProjectAdmin(ctx, project, approver.UserID)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrApprovalForbidden()
		}
		return nil
	}
	if excludedApprover(decision, approver.UserID) {
		return domain.ErrApprovalSelf()
	}
	ok, err := s.checker.IsApprover(ctx, decision.ProjectID, decision.API, approver.UserID)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrApprovalForbidden()
	}
	return nil
}

// excludedApprover is the user a decision acts for, the one who granted the
// delegation, and any subject of the act chain.
func excludedApprover(decision *domain.Decision, userID string) bool {
	caller := decision.Caller
	if userID == caller.UserID || userID == caller.Grantor {
		return true
	}
	type actor struct {
		Subject string `json:"sub"`
		Actor   *actor `json:"act"`
	}
	if len(caller.Act) == 0 {
		return false
	}
	var act actor
	if err := json.Unmarshal(caller.Act, &act); err != nil {
		// An unreadable chain may hide the person: refuse.
		return true
	}
	for a := &act; a != nil; a = a.Actor {
		if a.Subject == userID {
			return true
		}
	}
	return false
}
