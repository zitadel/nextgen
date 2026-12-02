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
	// A third-party client gets its answer only after the person agreed to
	// it (ADR 081 §11). The flow stays on its terminal step while the consent
	// step shows; accepting comes back here.
	consent, err := r.askConsent(pc.ctx, pc.state)
	if err != nil {
		return StepResult{}, err
	}
	if consent != nil {
		pc.state.Consent = ConsentShown
		pc.state.IssuedAt = r.now()
		return StepResult{State: pc.state, Step: consent}, nil
	}
	handoff, err := r.authAttempts.Handoff(pc.ctx, HandoffInput{
		ProjectID: pc.state.ProjectID,
		AttemptID: pc.state.AuthAttemptID,
	})
	if err != nil {
		return StepResult{}, fmt.Errorf("flow state machine: handoff: %w", err)
	}
	// A flow started for an authorization request ends in a redirect to the
	// client, whatever its terminal step says (ADR 081 §9). The request gets
	// its code only now: the handoff above is what proves the sign-in
	// complete, and its exchange signs the person in to the session the code
	// is bound to.
	if pc.state.AuthRequestID != nil {
		if err := r.answerAuthRequest(pc, rendered); err != nil {
			return StepResult{}, err
		}
	}
	return StepResult{
		State:                 pc.state,
		Step:                  rendered,
		HandoffToken:          handoff.Token,
		HandoffTokenExpiresAt: handoff.ExpiresAt,
	}, nil
}

// answerAuthRequest gives the flow's authorization request its code and turns
// the terminal step into the redirect that carries it to the client.
func (r *Runtime) answerAuthRequest(pc *processCtx, rendered *Step) error {
	if r.authRequests == nil || pc.state.SessionID == "" {
		return fmt.Errorf("%w: an authorization request cannot be answered here", domain.ErrFlowIntegrity())
	}
	uri, err := r.authRequests.Answer(pc.ctx, r.authRequestInput(pc.state))
	if err != nil {
		return fmt.Errorf("flow state machine: answer authorization request: %w", err)
	}
	redirectTo(pc.state, rendered, uri)
	return nil
}
