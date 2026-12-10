package flowengine

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/zitadel/nextgen/internal/domain"
)

// VouchService settles an application's vouch for its signed-in user on a
// flow's attempt: it finds the user the application's `app:<slug>` link
// names, or creates and links one, and records the user and the vouch factor
// on the attempt (docs/design/api/on-ramp.md §2).
type VouchService interface {
	// Vouch returns the user the attempt now carries. An attempt that expired
	// or was handed off is [domain.ErrFlowNotFound]; an unknown user under
	// link_only [domain.ErrVouchUserUnknown]; an email another user holds
	// [domain.ErrVouchEmailTaken].
	Vouch(ctx context.Context, in VouchInput) (VouchOutcome, error)
}

// VouchInput is one vouch, after the API authenticated the client and found
// its application's `vouch`.
type VouchInput struct {
	ProjectID string
	AttemptID string
	// ApplicationSlug names the link source, `app:<slug>`.
	ApplicationSlug string
	// ClientID is the client_id of the confidential client that vouches.
	ClientID string
	// Create is whether an unknown user is created (`vouch.create` auto).
	Create bool
	// UserSchemaURL is the schema a created user follows.
	UserSchemaURL string
	User          VouchedUser
}

// VouchedUser is the user as the application describes it.
type VouchedUser struct {
	// ID is the application's own id of the user, the link's subject.
	ID    string
	Email string
	// EmailVerified is the application's word that the user proved Email.
	EmailVerified bool
	Name          string
}

// VouchOutcome is who the vouch signed in.
type VouchOutcome struct {
	UserID  string
	Created bool
}

// Vouch signs the flow in as the user an application vouches for and moves
// it on as a typed sign-in with one credential would: to its terminal step,
// which completes it (the handoff, the consent step for a third-party
// client, the answer to the flow's authorization request), or, when the
// definition asks for a second credential, to the step that asks for it, so
// a vouch never stands in for more than one factor. Only an open sign-in or
// sign-up takes a vouch: a flow of another purpose (a re-authentication, a
// recovery), or one whose attempt is not usable or that reached its terminal
// or consent step, is [domain.ErrFlowNotFound], so it reveals no more than a
// missing one.
func (r *Runtime) Vouch(ctx context.Context, defs Definitions, state *State, in VouchInput) (StepResult, VouchOutcome, error) {
	if r.vouches == nil || r.authAttempts == nil {
		return StepResult{}, VouchOutcome{}, fmt.Errorf("%w: vouching is not wired", domain.ErrFlowIntegrity())
	}
	if !vouchablePurpose(state.Purpose) || !vouchablePurpose(state.CurrentPurpose) {
		return StepResult{}, VouchOutcome{}, domain.ErrFlowNotFound()
	}
	def, err := ActiveDefinition(ctx, defs, state)
	if err != nil {
		return StepResult{}, VouchOutcome{}, err
	}
	currentStep, ok := def.FindStep(state.CurrentStep)
	if !ok {
		return StepResult{}, VouchOutcome{}, fmt.Errorf("%w: current step %q missing from definition", domain.ErrFlowIntegrity(), state.CurrentStep)
	}
	if currentStep.Complete != nil || state.Consent == ConsentShown {
		return StepResult{}, VouchOutcome{}, domain.ErrFlowNotFound()
	}
	usable, err := r.authAttempts.Usable(ctx, state.ProjectID, state.AuthAttemptID)
	if err != nil {
		return StepResult{}, VouchOutcome{}, err
	}
	if !usable {
		return StepResult{}, VouchOutcome{}, domain.ErrFlowNotFound()
	}
	landing, ok := vouchLanding(def, currentStep)
	if !ok {
		return StepResult{}, VouchOutcome{}, fmt.Errorf("%w: definition %q has no step a vouch moves to", domain.ErrFlowIntegrity(), def.ID)
	}

	in.ProjectID = state.ProjectID
	in.AttemptID = state.AuthAttemptID
	outcome, err := r.vouches.Vouch(ctx, in)
	if err != nil {
		return StepResult{}, VouchOutcome{}, err
	}

	recordResolvedUser(state, outcome.UserID)
	state.ClearPendingChallenge()
	// The vouch settled who signs in: there is no way back to type another
	// identifier.
	state.ClearBackStack()
	state.CurrentStep = landing.Name
	state.IssuedAt = r.now()
	if landing.Complete == nil {
		step, err := r.renderStep(ctx, def, state)
		if err != nil {
			return StepResult{}, VouchOutcome{}, err
		}
		return StepResult{State: state, Step: step}, outcome, nil
	}
	pc := &processCtx{ctx: ctx, def: def, state: state, currentStep: landing}
	result, err := r.completeFlow(pc, *landing.Complete)
	if errors.Is(err, domain.ErrAuthAttemptAlreadyHandedOff()) {
		// A concurrent request finished the flow first.
		return StepResult{}, VouchOutcome{}, domain.ErrFlowNotFound().WithParent(err)
	}
	if err != nil {
		return StepResult{}, VouchOutcome{}, err
	}
	return result, outcome, nil
}

// vouchablePurpose is whether a flow of this purpose takes a vouch: a sign-in
// or a sign-up, never a re-authentication, a recovery, a profile change or
// the linking of an account, which a vouch must not answer.
func vouchablePurpose(p domain.FlowDefinitionPurpose) bool {
	return p == domain.FlowDefinitionPurposeLogin || p == domain.FlowDefinitionPurposeRegister
}

// vouchLanding is the step a vouched flow moves to. The vouch stands for one
// credential: of the steps the current step reaches through transitions
// within the flow, it is the nearest terminal step that a typed sign-in
// reaches with exactly one credential, else the nearest step reached after
// one credential, which asks for the next. A transition gives a credential
// when it is a passkey action, a sign-in with a provider, or the submit of a
// step that collects an authentication method such as the password.
func vouchLanding(def *domain.FlowDefinition, from *domain.FlowDefinitionStep) (*domain.FlowDefinitionStep, bool) {
	type node struct {
		step        *domain.FlowDefinitionStep
		credentials int
	}
	seen := map[string]bool{vouchKey(from.Name, 0): true}
	queue := []node{{step: from}}
	var stepUp *domain.FlowDefinitionStep
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n.credentials == 1 {
			if n.step.Complete != nil {
				return n.step, true
			}
			if stepUp == nil {
				stepUp = n.step
			}
		}
		if n.step.Complete != nil {
			continue
		}
		// Map order is random: visit the transitions in name order, so the
		// same definition always lands on the same step.
		names := make([]string, 0, len(n.step.Transitions))
		for name := range n.step.Transitions {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			t := n.step.Transitions[name]
			if t.Action != nil || t.Purpose != nil || t.Target == "" {
				continue
			}
			credentials := n.credentials
			if givesCredential(n.step, name) {
				credentials++
			}
			if credentials > 1 || seen[vouchKey(t.Target, credentials)] {
				continue
			}
			seen[vouchKey(t.Target, credentials)] = true
			if next, ok := def.FindStep(t.Target); ok {
				queue = append(queue, node{step: next, credentials: credentials})
			}
		}
	}
	return stepUp, stepUp != nil
}

func vouchKey(step string, credentials int) string {
	return fmt.Sprintf("%d:%s", credentials, step)
}

// givesCredential is whether the transition name of step proves a factor
// when a person takes it.
func givesCredential(step *domain.FlowDefinitionStep, name string) bool {
	if name == domain.FlowImplicitOutcomeSSOAuthenticated || name == domain.FlowImplicitOutcomeSSOUserNotFound {
		return true
	}
	for _, action := range step.Actions {
		if action.Name != name {
			continue
		}
		switch action.Kind {
		case domain.FlowActionKindPasskey, domain.FlowActionKindPasskeyRegister:
			return true
		case domain.FlowActionKindSubmit:
			for _, field := range step.Fields {
				if field.IsAuthMethod() {
					return true
				}
			}
		}
	}
	return false
}
