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
	Name  string
}

// VouchOutcome is who the vouch signed in.
type VouchOutcome struct {
	UserID  string
	Created bool
}

// Vouch signs the flow in as the user an application vouches for and
// completes it, as a sign-in that reaches its terminal step does: the handoff,
// the consent step for a third-party client, the answer to the flow's
// authorization request. Only an open flow takes a vouch: one whose attempt
// is usable and that has not reached its terminal or consent step;
// otherwise it is [domain.ErrFlowNotFound], so a finished flow reveals no
// more than a missing one.
func (r *Runtime) Vouch(ctx context.Context, defs Definitions, state *State, in VouchInput) (StepResult, VouchOutcome, error) {
	if r.vouches == nil || r.authAttempts == nil {
		return StepResult{}, VouchOutcome{}, fmt.Errorf("%w: vouching is not wired", domain.ErrFlowIntegrity())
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
	terminal, ok := vouchTerminal(def, currentStep)
	if !ok {
		return StepResult{}, VouchOutcome{}, fmt.Errorf("%w: definition %q has no terminal step to complete a vouch on", domain.ErrFlowIntegrity(), def.ID)
	}

	in.ProjectID = state.ProjectID
	in.AttemptID = state.AuthAttemptID
	outcome, err := r.vouches.Vouch(ctx, in)
	if err != nil {
		return StepResult{}, VouchOutcome{}, err
	}

	recordResolvedUser(state, outcome.UserID)
	state.ClearPendingChallenge()
	state.CurrentStep = terminal.Name
	state.IssuedAt = r.now()
	pc := &processCtx{ctx: ctx, def: def, state: state, currentStep: terminal}
	result, err := r.completeFlow(pc, *terminal.Complete)
	if errors.Is(err, domain.ErrAuthAttemptAlreadyHandedOff()) {
		// A concurrent request finished the flow first.
		return StepResult{}, VouchOutcome{}, domain.ErrFlowNotFound().WithParent(err)
	}
	if err != nil {
		return StepResult{}, VouchOutcome{}, err
	}
	return result, outcome, nil
}

// vouchTerminal is the terminal step a vouched flow completes on: the
// nearest one the current step reaches through transitions within the flow,
// as a typed sign-in would, else the definition's first terminal step.
func vouchTerminal(def *domain.FlowDefinition, from *domain.FlowDefinitionStep) (*domain.FlowDefinitionStep, bool) {
	seen := map[string]bool{from.Name: true}
	queue := []*domain.FlowDefinitionStep{from}
	for len(queue) > 0 {
		step := queue[0]
		queue = queue[1:]
		if step.Complete != nil {
			return step, true
		}
		// Map order is random: visit the transitions in name order, so the
		// same definition always completes on the same step.
		names := make([]string, 0, len(step.Transitions))
		for name := range step.Transitions {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			t := step.Transitions[name]
			if t.Action != nil || t.Purpose != nil || t.Target == "" || seen[t.Target] {
				continue
			}
			seen[t.Target] = true
			if next, ok := def.FindStep(t.Target); ok {
				queue = append(queue, next)
			}
		}
	}
	for i := range def.Steps {
		if def.Steps[i].Complete != nil {
			return &def.Steps[i], true
		}
	}
	return nil, false
}
