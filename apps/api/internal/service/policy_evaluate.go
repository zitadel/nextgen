package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

// EvaluatePolicyInput is one dry run: the config to evaluate and what the
// operation's request carries and would look up, for the operation named.
type EvaluatePolicyInput struct {
	ProjectID string
	Name      string
	Config    map[string]any
	// PasswordSet is the request of an [domain.PolicyPassword] dry run.
	PasswordSet *PasswordSetEvaluation
	// UserCreate is the request of an [domain.PolicySignUp] dry run.
	UserCreate *UserCreateEvaluation
	// ClientAdmit is the request of an [domain.PolicyClientAdmission] dry run.
	ClientAdmit *ClientAdmitEvaluation
	// Authentication is the request of a [domain.PolicyAuthentication] dry run.
	Authentication *AuthenticationEvaluation
}

// AuthenticationEvaluation is a sign-in as a dry run states it: the operation
// to evaluate for, and the checks a real one reads from the attempt or the
// session.
type AuthenticationEvaluation struct {
	Operation string
	Checks    []domain.AuthCheck
}

// PasswordSetEvaluation is a password set as a dry run states it: the
// candidate, and the facts a real set looks up instead.
type PasswordSetEvaluation struct {
	Password    string
	SelfService bool
	// HistoryMatches says whether the candidate matches each of the user's
	// kept passwords, current first, newest first.
	HistoryMatches []bool
}

// UserCreateEvaluation is a sign-up as a dry run states it: the challenge it
// solved, which a real sign-up proves by solving it.
type UserCreateEvaluation struct {
	SolvedChallenge string
}

// ClientAdmitEvaluation is a client as a dry run states it: the client ID it
// would present, the URL of its metadata document. Nothing is fetched.
type ClientAdmitEvaluation struct {
	ClientID string
}

// PolicyDecision is what the operation would answer: allowed, or refused
// with the live error's code and violations.
type PolicyDecision struct {
	Allowed    bool
	Code       string
	Violations map[string]any
}

// Evaluate runs an operation's policy check on a config the caller passes,
// without writing anything. Of the project it reads only the hashing method,
// which bounds how long a password may be. The config is checked as a publish
// checks it, and the check is the live operation's own code with the
// policy and the looked-up facts swapped in, so a refusal carries the code
// and violations the operation would answer.
func (s *PolicyService) Evaluate(ctx context.Context, in EvaluatePolicyInput) (_ *PolicyDecision, err error) {
	ctx, end := startSpan(ctx, "PolicyService.Evaluate")
	defer end(&err)

	raw, err := s.canonicalConfig(ctx, in.Name, in.Config)
	if err != nil {
		return nil, err
	}
	inst, err := policyInstance(in.Name, raw)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to decode policy config")
	}
	// No recorder: a dry run writes no events.
	gates := NewPolicyGates(s.engine, instanceResolver{inst}, nil)
	switch in.Name {
	case domain.PolicyPassword:
		if in.PasswordSet == nil {
			return nil, domain.ErrInternal(errors.New("no password set to evaluate"))
		}
		shared, err := gates.Gate(domain.PolicyPassword, domain.OperationPasswordSet)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to evaluate the password policy")
		}
		gate := &PasswordPolicy{
			operationGate: shared,
			history:       statedPasswordHistory(in.PasswordSet.HistoryMatches),
			hashers:       s.hashers,
		}
		_, err = gate.CheckPassword(ctx, SetPasswordInput{
			ProjectID:   in.ProjectID,
			Password:    in.PasswordSet.Password,
			SelfService: in.PasswordSet.SelfService,
		})
		return passwordDecision(err)
	case domain.PolicySignUp:
		if in.UserCreate == nil {
			return nil, domain.ErrInternal(errors.New("no sign-up to evaluate"))
		}
		gate, err := NewUserCreatePolicy(gates)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to evaluate the user create policy")
		}
		return userCreateDecision(gate.CheckSolved(ctx, "", in.UserCreate.SolvedChallenge))
	case domain.PolicyClientAdmission:
		if in.ClientAdmit == nil {
			return nil, domain.ErrInternal(errors.New("no client to evaluate"))
		}
		gate := &ClientAdmissionPolicy{engine: s.engine, resolver: instanceResolver{inst}}
		return clientAdmitDecision(gate.Check(ctx, "", "", in.ClientAdmit.ClientID))
	case domain.PolicyAuthentication:
		if in.Authentication == nil {
			return nil, domain.ErrInternal(errors.New("no sign-in to evaluate"))
		}
		gate, err := NewAuthenticationPolicy(gates, in.Authentication.Operation)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to evaluate the authentication policy")
		}
		decision, err := gate.Check(ctx, "", "", in.Authentication.Checks, false)
		if err != nil {
			return nil, err
		}
		result := &PolicyDecision{Allowed: decision.Allow, Violations: decision.Violations}
		// Only the handoff refuses on the decision; a token refresh and a
		// session read have no refusal yet, so no code. Without a verified
		// credential the handoff returns att.not_completed, which is not the
		// policy's refusal.
		credential := (&domain.AuthAttempt{Checks: in.Authentication.Checks}).IsCompleted()
		if !decision.Allow && credential && in.Authentication.Operation == domain.OperationAuthAttemptHandOff {
			result.Code = domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code
		}
		return result, nil
	default:
		// The config passed its template, so the policy exists; it only has
		// no dry run yet. TestPolicyService_EvaluateCoversEveryTemplate fails
		// when a template lands without its case here.
		return nil, domain.ErrPolicyInvalid(nil, nil).WithMessage("policy: invalid: no dry run for policy " + in.Name)
	}
}

// passwordDecision turns CheckPassword's answer into a decision: its
// refusals are the decision. Anything else it returns is a server fault
// (the policy could not be bound or evaluated), so it stays internal, and the
// refusal codes never reach the caller as errors.
func passwordDecision(err error) (*PolicyDecision, error) {
	if err == nil {
		return &PolicyDecision{Allowed: true}, nil
	}
	if errors.Is(err, domain.ErrUserPasswordEmpty()) {
		return &PolicyDecision{Code: domain.ErrUserPasswordEmpty().Code}, nil
	}
	if errors.Is(err, domain.ErrUserPasswordPolicyViolation(nil)) {
		decision := &PolicyDecision{Code: domain.ErrUserPasswordPolicyViolation(nil).Code}
		if de, ok := errors.AsType[domain.Error](err); ok {
			if details, ok := de.Details.(domain.PolicyDenialDetails); ok {
				decision.Violations = details.Violations
			}
		}
		return decision, nil
	}
	return nil, domain.ErrInternal(err).WithMessage("failed to evaluate the password policy")
}

// userCreateDecision turns CheckSolved's answer into a decision. A refused
// challenge is the decision, with the live sign-up's code; the live error
// names no rules, so neither does the decision. Anything else is a server
// fault.
func userCreateDecision(err error) (*PolicyDecision, error) {
	if err == nil {
		return &PolicyDecision{Allowed: true}, nil
	}
	if errors.Is(err, domain.ErrFlowProofInvalid()) {
		return &PolicyDecision{Code: domain.ErrFlowProofInvalid().Code}, nil
	}
	return nil, domain.ErrInternal(err).WithMessage("failed to evaluate the user create policy")
}

// clientAdmitDecision turns Check's answer into a decision. A client the
// policy does not admit, and a client ID that is no document URL, are the
// decision, with the code the OAuth server's refusal is logged with; the
// live refusal names no rules, so neither does the decision. Anything else
// is a server fault.
func clientAdmitDecision(err error) (*PolicyDecision, error) {
	if err == nil {
		return &PolicyDecision{Allowed: true}, nil
	}
	if errors.Is(err, domain.ErrClientDocumentNotAdmitted()) {
		return &PolicyDecision{Code: domain.ErrClientDocumentNotAdmitted().Code}, nil
	}
	if errors.Is(err, domain.ErrClientDocumentInvalid("")) {
		return &PolicyDecision{Code: domain.ErrClientDocumentInvalid("").Code}, nil
	}
	return nil, domain.ErrInternal(err).WithMessage("failed to evaluate the client admission policy")
}

// instanceResolver resolves the one instance a dry run evaluates, whatever
// the project or the deployment.
type instanceResolver struct{ inst *policy.Instance }

func (r instanceResolver) ResolveDeploymentPolicy(context.Context, string, string, string) (*policy.Instance, error) {
	return r.inst, nil
}

func (r instanceResolver) ResolvePolicy(context.Context, string, string) (ResolvedPolicy, error) {
	return ResolvedPolicy{Instance: r.inst}, nil
}

// statedPasswordHistory is the history a dry run states instead of reading
// the user's kept passwords. Only the first depth entries count, as only that
// many kept passwords would be compared.
type statedPasswordHistory []bool

func (h statedPasswordHistory) matches(_ context.Context, _ SetPasswordInput, depth int64) ([]bool, string, error) {
	// Never nil: the template reads the list, and nil is not an empty one.
	return append([]bool{}, h[:min(int64(len(h)), depth)]...), "", nil
}
