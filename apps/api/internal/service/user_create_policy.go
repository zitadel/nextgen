package service

import (
	"context"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
)

// UserCreatePolicy is the gate for [domain.OperationUserCreate] on the public plane:
// which challenge a sign-up must solve, and whether the one it solved is that
// challenge. The guard, the signup proof of work and its per-attempt limits,
// applies with or without a policy: a policy chooses among challenges and
// never switches the guard off (ADR 078 §4, ADR 088 §5). Credentialed callers
// are never challenged (ADR 088 §3), so creating a user through the API does
// not call it.
type UserCreatePolicy struct {
	operationGate
}

// NewUserCreatePolicy builds the gate. It fails when the catalog has no
// template for [domain.PolicySignUp], so a renamed template stops the server
// at startup instead of failing every sign-up.
func NewUserCreatePolicy(gates *PolicyGates) (*UserCreatePolicy, error) {
	gate, err := gates.Gate(domain.PolicySignUp, domain.OperationUserCreate)
	if err != nil {
		return nil, err
	}
	return &UserCreatePolicy{gate}, nil
}

// Challenge is the challenge a sign-up in the project must solve: the one
// the policy names, or the guard's built-in proof of work when it names none.
// Like the password gate, it fails closed when the policy cannot be read.
func (p *UserCreatePolicy) Challenge(ctx context.Context, projectID string) (string, error) {
	rules, err := p.rules(ctx, projectID)
	if err != nil {
		return "", err
	}
	return challengeOf(rules)
}

// OpenChallenge is [UserCreatePolicy.Challenge] for a sign-up that is about to
// happen: it refuses one while the policy keeps sign-up closed. A policy that
// does not say leaves it open.
func (p *UserCreatePolicy) OpenChallenge(ctx context.Context, projectID string) (string, error) {
	rules, err := p.rules(ctx, projectID)
	if err != nil {
		return "", err
	}
	if !isOpen(rules) {
		return "", domain.ErrSignUpClosed()
	}
	return challengeOf(rules)
}

// Open reports whether strangers may create an account at all.
func (p *UserCreatePolicy) Open(ctx context.Context, projectID string) (bool, error) {
	rules, err := p.rules(ctx, projectID)
	if err != nil {
		return false, err
	}
	return isOpen(rules), nil
}

func isOpen(rules map[string]any) bool {
	open, set := rules["open"]
	return !set || open == true
}

func (p *UserCreatePolicy) rules(ctx context.Context, projectID string) (map[string]any, error) {
	bound, err := p.bind(ctx, projectID)
	if err != nil {
		return nil, err
	}
	constraints, err := bound.policy.Constraints()
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the user create policy")
	}
	return constraints.Rules, nil
}

func challengeOf(rules map[string]any) (string, error) {
	raw, set := rules["challenge"]
	if !set {
		return domain.SignupChallengeProofOfWork, nil
	}
	// The template admits only strings from its enum; anything else read as
	// "unset" would serve a challenge the policy does not name.
	challenge, ok := raw.(string)
	if !ok {
		return "", domain.ErrInternal(fmt.Errorf("challenge is %v", raw)).WithMessage("failed to read the user create policy")
	}
	return challenge, nil
}

// CheckSolved evaluates the policy for a sign-up that solved the named
// challenge. One the policy does not name is refused as an invalid proof,
// so the client refreshes the step and gets the challenge the policy asks
// for. While the policy keeps sign-up closed, no challenge opens it.
func (p *UserCreatePolicy) CheckSolved(ctx context.Context, projectID, solved string) error {
	bound, err := p.bind(ctx, projectID)
	if err != nil {
		return err
	}
	decision, err := bound.evaluate(ctx, decisionSubject{}, recordDecision, map[string]any{"solved_challenge": solved})
	if err != nil {
		return err
	}
	if _, closed := decision.Violations["open"]; closed {
		return domain.ErrSignUpClosed()
	}
	if !decision.Allow {
		return domain.ErrSignUpProofInvalid()
	}
	return nil
}
