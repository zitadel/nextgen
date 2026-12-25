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
	Name      string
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
	gate, err := NewPolicyGates(engine, resolver, decisions).Gate(in.Name, in.Operation)
	if err != nil {
		return policy.Decision{}, err
	}
	bound, err := gate.bind(ctx, in.ProjectID)
	if err != nil {
		return policy.Decision{}, err
	}
	return bound.evaluate(ctx, decisionSubject{userID: in.UserID, confirmed: in.Confirmed}, in.Recording, in.Context)
}

// ResolveSchemaErrorForTest exposes resolveSchemaError for Unavailable mapping tests.
func ResolveSchemaErrorForTest(err error) error {
	return resolveSchemaError(err)
}

// EmitThroughRecordingSchemaStoreForTest runs CreateJSONSchema through the
// store that wraps schema inserts with schema.created (CreateSchemaByUrl path).
func EmitThroughRecordingSchemaStoreForTest(ctx context.Context, stmts AllStatements, schema *domain.JSONSchema) error {
	return recordingSchemaStore{stmts}.CreateJSONSchema(ctx, schema)
}

// FlowAuthAttemptsWithRoot sets the root account NewFlowEngine passes on.
func FlowAuthAttemptsWithRoot(a *FlowAuthAttempts, root domain.RootAccount) *FlowAuthAttempts {
	a.root = root
	return a
}

// WithRequestAttemptCache attaches the per-Submit attempt cache to ctx, as
// FlowService.Submit does.
func WithRequestAttemptCache(ctx context.Context) context.Context {
	return withRequestAttemptCache(ctx)
}

// ProvePassword proves a login name and its password in a sign-in that just
// started.
func ProvePassword(ctx context.Context, attempts AuthAttemptService, hashers ProjectHasherResolver, proof SignInProof) error {
	s := &signInService{attempts: attempts, hashers: hashers}
	_, err := s.provePassword(ctx, &domain.AuthAttempt{ProjectID: "proj"}, proof, []string{SignInMethodPassword})
	return err
}
