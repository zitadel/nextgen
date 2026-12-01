package flowengine

import (
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
)

// completeFlow is the one point where a flow completes: every route onto a
// terminal step comes through it, and only it mints the handoff.
func (r *Runtime) completeFlow(pc *processCtx, kind domain.FlowStepComplete) (StepResult, error) {
	// No back past a point of no return.
	pc.state.ClearBackStack()
	rendered, err := r.renderStep(pc.ctx, pc.def, pc.state)
	if err != nil {
		return StepResult{}, err
	}
	rendered.Complete = &kind
	if kind == domain.FlowStepCompleteRedirect && pc.state.RedirectURI != nil {
		uri := *pc.state.RedirectURI
		rendered.RedirectURL = &uri
	}

	// Skip handoff when no user was resolved (e.g. user_not_found →
	// no-account): render the terminal step without minting a token. Handoff
	// itself fails closed on an identifier-only attempt (IsCompleted
	// requires a verified credential-class factor), but a no-account terminal
	// has nothing to hand off and must return the step cleanly rather than
	// surface ErrAuthAttemptNotCompleted.
	if pc.state.CollectedData.UserID == "" {
		return StepResult{State: pc.state, Step: rendered}, nil
	}

	if pc.state.AuthAttemptID == "" {
		return StepResult{}, fmt.Errorf("%w: terminate without auth attempt id", domain.ErrFlowIntegrity())
	}
	handoff, err := r.authAttempts.Handoff(pc.ctx, HandoffInput{
		ProjectID: pc.state.ProjectID,
		AttemptID: pc.state.AuthAttemptID,
	})
	if err != nil {
		return StepResult{}, fmt.Errorf("flow state machine: handoff: %w", err)
	}
	return StepResult{
		State:                 pc.state,
		Step:                  rendered,
		HandoffToken:          handoff.Token,
		HandoffTokenExpiresAt: handoff.ExpiresAt,
	}, nil
}
