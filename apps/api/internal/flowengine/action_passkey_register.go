package flowengine

import "github.com/zitadel/nextgen/internal/domain"

// passkeyRegisterHandler handles kind=passkey_register, a two-phase WebAuthn
// enrollment. The issue leg uses the collected user id (or lets the
// registration service mint a provisional one), then issues a creation
// challenge; the verify leg persists the credential.
type passkeyRegisterHandler struct{}

func (passkeyRegisterHandler) process(r *Runtime, pc *processCtx) (StepResult, error) {
	// The issue leg commits the step's fields to the user it registers; the
	// verify leg sends none.
	resolved, halt, err := r.takeInputs(pc, stepInputs{
		collectsStepFields: pc.in.ChallengeResponse == nil,
		challengeMethod:    ChallengeMethodPasskeyRegister,
	})
	if err != nil {
		return StepResult{}, err
	}
	if halt != nil {
		return *halt, nil
	}
	// The visited-fields union lets the display name pull attributes from
	// earlier steps.
	passkeyResolved := resolved
	if needsPasskeyRegistrationVisitedFields(pc.state, pc.in) {
		visitedResolved, err := r.resolveVisitedFields(pc)
		if err != nil {
			return StepResult{}, err
		}
		passkeyResolved = visitedResolved
	}
	if pc.in.ChallengeResponse != nil {
		return r.verifyChallenge(pc, resolved, passkeyResolved)
	}
	if pc.state.PendingChallenge != nil {
		return r.renderPendingChallenge(pc, resolved)
	}
	// The issue leg requires the step's password, so a sign-in step checks
	// it first: adding a passkey to an existing user takes a check in the
	// flow, and an unchecked password is none. Without a user there is
	// nothing to check it against: the registration is provisional and
	// creates the user.
	hasUser := pc.state.CollectedData.UserID != "" || pc.state.SessionUserID != ""
	if pc.state.CurrentPurpose == domain.FlowDefinitionPurposeLogin && hasUser {
		if _, password, ok := fieldValueByChallenge(resolved, pc.in.Fields, domain.FlowFieldChallengePassword); ok {
			failure, err := r.verifySignInPassword(pc, password)
			if err != nil {
				return StepResult{}, err
			}
			if failure != nil {
				return r.renderStepError(pc, resolved, failure)
			}
		}
	}
	return r.issueChallenge(pc, ChallengeMethodPasskeyRegister, resolved, passkeyResolved)
}

// acceptsSignupProof lets any submission to the step carry the proof while a
// registration is pending: it creates its user when the attempt has none yet.
// Only the attestation spends the proof, but the step announces the gate for
// as long as the ceremony is pending, so a client solves it for whatever it
// submits next: the password path it falls back to after a cancelled prompt
// must not be refused for bringing it.
func (passkeyRegisterHandler) acceptsSignupProof(state *State, in SubmitInput) bool {
	pending := state.PendingChallenge != nil && state.PendingChallenge.Method == ChallengeMethodPasskeyRegister
	// Without a pending registration only its attestation may bring the
	// proof: an assertion of a sign-in the step also offers creates nobody.
	attests := in.ChallengeResponse != nil && in.ChallengeResponse.Method == ChallengeMethodPasskeyRegister
	return pending || attests
}

// needsPasskeyRegistrationVisitedFields reports whether a passkey_register
// submission runs the registration ceremony: every leg but the verify leg of
// an assertion.
func needsPasskeyRegistrationVisitedFields(state *State, in SubmitInput) bool {
	if in.ChallengeResponse == nil {
		return true
	}
	if state != nil && state.PendingChallenge != nil {
		return state.PendingChallenge.Method == ChallengeMethodPasskeyRegister
	}
	return in.ChallengeResponse.Method == ChallengeMethodPasskeyRegister
}
