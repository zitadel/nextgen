package flowengine

import (
	"github.com/zitadel/nextgen/internal/domain"
)

// codeHandler handles kind=email_code and kind=totp: a six-digit code the
// user types, mailed to them or shown by their authenticator app. With a
// proof the submission verifies the pending code. Without one it asks for a
// code: the identifier dispatch runs first on a step that collects one, then
// a code is issued, or the pending one stands while it is younger than its
// method's resendAfter.
type codeHandler struct {
	method string
}

func (h codeHandler) process(r *Runtime, pc *processCtx) (StepResult, error) {
	resolved, halt, err := r.takeInputs(pc, stepInputs{identifierOnly: true, challengeMethod: h.method})
	if err != nil {
		return StepResult{}, err
	}
	if halt != nil {
		return *halt, nil
	}
	if pc.in.ChallengeResponse != nil {
		return r.verifyChallenge(pc, resolved, resolved)
	}
	state := pc.state
	// A recovery code goes out blind for an identifier that names no user,
	// so the step does not say whether an account exists.
	blindAllowed := h.method == ChallengeMethodEmailCode && state.CurrentPurpose == domain.FlowDefinitionPurposeRecovery
	dispatch, err := r.dispatchChallenges(pc, resolved)
	if err != nil {
		return StepResult{}, err
	}
	if dispatch.StepError != nil {
		return r.renderStepError(pc, resolved, dispatch.StepError)
	}
	if dispatch.Outcome != "" && !(blindAllowed && dispatch.Outcome == domain.FlowImplicitOutcomeUserNotFound) {
		return r.routeOutcome(pc, resolved, dispatch.Outcome, false)
	}
	if state.CollectedData.UserID == "" && !blindAllowed {
		return r.renderStepError(pc, resolved, domain.FlowStepFailed(StepErrorSignInFirst, nil))
	}
	declared := challengeMethods[h.method]
	if pending := state.PendingChallenge; pending != nil && pending.Method == h.method &&
		(declared.resendAfter == 0 || r.now().Before(pending.IssuedAt.Add(declared.resendAfter))) {
		return r.renderPendingChallenge(pc, resolved)
	}
	return r.issueChallenge(pc, h.method, resolved, resolved)
}
