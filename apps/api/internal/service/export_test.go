package service

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

// Test helpers for resolve/reuse paths that stay unexported in production.

func ResolveExistingIDP(
	s *idpConnectionService,
	ctx context.Context,
	stmts AllStatements,
	existing *domain.IDPConnection,
	document []byte,
) (*CreateIDPConnectionOutput, error) {
	return s.resolveExistingIDP(ctx, stmts, existing, document)
}

func ResolveOrCreateIDP(
	s *idpConnectionService,
	ctx context.Context,
	stmts AllStatements,
	projectID, slug string,
	document []byte,
) (*CreateIDPConnectionOutput, error) {
	return s.resolveOrCreate(ctx, stmts, projectID, slug, document)
}

func NewIDPConnectionServiceForTest(v2Pool *DB, schemas BuiltinSchemaProvider) *idpConnectionService {
	return NewIDPConnectionService(v2Pool, schemas)
}

func ResolveOrPublishPolicy(
	s *PolicyService,
	ctx context.Context,
	stmts AllStatements,
	projectID, operation string,
	raw []byte,
) (*domain.Policy, error) {
	return s.resolveOrPublish(ctx, stmts, projectID, operation, raw)
}

// NewSignupProtectionForTest fixes whether each issuance sweeps expired rows.
func NewSignupProtectionForTest(db StatementPool, keys KeyService, policy *UserCreatePolicy, sweep bool) SignupProtection {
	p := NewSignupProtection(db, keys, policy).(*signupProtection)
	p.sweep = func() bool { return sweep }
	return p
}

func EnsureProjectOwnerRemains(ctx context.Context, stmts AllStatements, userID, teamID string) error {
	return ensureProjectOwnerRemains(ctx, stmts, userID, teamID)
}

// GateEvaluation is one evaluation through the shared policy gate, as an
// operation's gate runs it.
type GateEvaluation struct {
	Operation string
	ProjectID string
	// UserID and Confirmed are the decision's subject.
	UserID    string
	Confirmed bool
	Recording GateRecording
	Context   map[string]any
}

type GateRecording = decisionRecording

const (
	RecordDecision = recordDecision
	RecordDenial   = recordDenial
	RecordNothing  = recordNothing
)

func EvaluateThroughGate(ctx context.Context, engine *policy.Engine, resolver PolicyResolver, decisions *PolicyDecisionRecorder, in GateEvaluation) (policy.Decision, error) {
	gate := operationGate{engine: engine, resolver: resolver, decisions: decisions, operation: in.Operation, label: "test"}
	bound, err := gate.bind(ctx, in.ProjectID)
	if err != nil {
		return policy.Decision{}, err
	}
	return bound.evaluate(ctx, decisionSubject{userID: in.UserID, confirmed: in.Confirmed}, in.Recording, in.Context)
}

// EndConsents runs the action a password set for the person runs after the
// set: it revokes every consent of userID. tokenProjectID is the project
// whose people hold personal access tokens.
func EndConsents(ctx context.Context, stmts AllStatements, tokenProjectID, projectID, userID string) error {
	return (&endConsentsAction{ProjectID: projectID, UserID: userID, tokenProjectID: tokenProjectID}).Apply(ctx, stmts)
}
