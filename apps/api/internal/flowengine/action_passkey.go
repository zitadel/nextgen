package flowengine

// passkeyHandler handles kind=passkey, a two-phase WebAuthn sign-in. The issue
// leg runs the identifier dispatch so the ceremony is bound to the identified
// user, and only that, because the leg submits nothing else (see
// [identifierFieldsOnly]). The challenge lists that user's passkeys as
// allowCredentials only after a completed check; before one it lists none, and
// the verify leg accepts only a passkey of the identified user. Discoverable
// login is allowed when no user is yet identified.
type passkeyHandler struct{}

func (passkeyHandler) process(r *Runtime, pc *processCtx) (StepResult, error) {
	resolved, halt, err := r.takeInputs(pc, stepInputs{identifierOnly: true, challengeMethod: ChallengeMethodPasskey})
	if err != nil {
		return StepResult{}, err
	}
	if halt != nil {
		return *halt, nil
	}
	if pc.in.ChallengeResponse != nil {
		return r.verifyChallenge(pc, resolved, resolved)
	}
	dispatch, err := r.dispatchChallenges(pc, resolved)
	if err != nil {
		return StepResult{}, err
	}
	if dispatch.StepError != nil {
		return r.renderStepError(pc, resolved, dispatch.StepError)
	}
	if dispatch.Outcome != "" {
		// user_not_found and the like — skip the ceremony and route directly.
		return r.routeOutcome(pc, resolved, dispatch.Outcome, false)
	}
	if pc.state.PendingChallenge != nil {
		return r.renderPendingChallenge(pc, resolved)
	}
	return r.issueChallenge(pc, ChallengeMethodPasskey, resolved, resolved)
}
