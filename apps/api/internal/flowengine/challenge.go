package flowengine

import (
	"errors"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// challengeMethod declares one two-phase ceremony: the engine issues its
// challenge, holds it pending on the state, and verifies the proof the
// client returns for it.
type challengeMethod struct {
	// check is the auth-attempt check the ceremony runs as.
	check domain.AuthCheckType
	// label names the ceremony in wrapped service errors.
	label string
	// invalidError is the step error a rejected or stale proof renders.
	invalidError string
	// bindsUserAtIssue keeps the user the issued challenge names as the
	// flow's user; verifying resolves no other.
	bindsUserAtIssue bool
	// createsUser lets verifying create the attempt's user: the proof
	// carries the sign-up, and a conflicting user routes as
	// user_already_exists.
	createsUser bool
	// irreversible drops back navigation once the proof verifies.
	irreversible bool
	// keepsPendingOnReject keeps the challenge after a wrong proof, so the
	// user can try again while it has tries left. Otherwise a rejected proof
	// clears it and the next try issues a new one.
	keepsPendingOnReject bool
	// staleError is the step error a challenge that ran out of time or
	// tries renders; empty renders invalidError.
	staleError string
	// resendAfter is how long a pending challenge stands before a
	// submission without a proof replaces it; zero keeps it until it
	// verifies or goes stale.
	resendAfter time.Duration
	// issuesOnEntry issues the challenge when a transition lands on a step
	// that offers it, collects no identifier, and has a user.
	issuesOnEntry bool
	// afterVerify names the outcome to route instead of the action once the
	// proof verified; empty routes the action.
	afterVerify func(r *Runtime, pc *processCtx, userID string) (string, error)
	// params builds what the challenge is issued with from the fields the
	// ceremony reads.
	params func(pc *processCtx, fields domain.FlowResolvedFields) (ChallengeParams, error)
}

// challengeMethods holds one declaration per [PendingChallenge]
// method.
var challengeMethods = map[string]challengeMethod{
	ChallengeMethodPasskey: {
		check:        domain.AuthCheckTypePasskey,
		label:        "passkey",
		invalidError: StepErrorPasskeyInvalid,
		params:       passkeyChallengeParams,
	},
	ChallengeMethodPasskeyRegister: {
		check:            domain.AuthCheckTypePasskeyRegistration,
		label:            "passkey registration",
		invalidError:     StepErrorPasskeyRegistrationInvalid,
		bindsUserAtIssue: true,
		createsUser:      true,
		irreversible:     true,
		params:           passkeyRegistrationChallengeParams,
	},
	ChallengeMethodEmailCode: {
		check:                domain.AuthCheckTypeEmailCode,
		label:                "email code",
		invalidError:         StepErrorCodeInvalid,
		staleError:           StepErrorCodeExpired,
		keepsPendingOnReject: true,
		resendAfter:          domain.EmailCodeResendAfter,
		issuesOnEntry:        true,
		afterVerify:          recoveryNeedsTOTP,
		params:               emailCodeChallengeParams,
	},
	ChallengeMethodTOTP: {
		check:                domain.AuthCheckTypeTOTP,
		label:                "totp",
		invalidError:         StepErrorCodeInvalid,
		keepsPendingOnReject: true,
		issuesOnEntry:        true,
		params:               totpChallengeParams,
	},
}

// emailCodeChallengeParams asks for a code to the flow's user: a recovery
// check in a recovery flow, a verification of their email otherwise. A
// recovery without a user issues a blind challenge.
func emailCodeChallengeParams(pc *processCtx, _ domain.FlowResolvedFields) (ChallengeParams, error) {
	purpose := domain.EmailCodePurposeVerification
	if pc.state.CurrentPurpose == domain.FlowDefinitionPurposeRecovery {
		purpose = domain.EmailCodePurposeRecovery
	}
	return EmailCodeChallengeParams{UserID: pc.state.CollectedData.UserID, Purpose: purpose}, nil
}

func totpChallengeParams(pc *processCtx, _ domain.FlowResolvedFields) (ChallengeParams, error) {
	return TOTPChallengeParams{UserID: pc.state.CollectedData.UserID}, nil
}

// recoveryNeedsTOTP routes totp_required after an email code recovery check
// of a user with an authenticator app: a new password needs its code too
// (ADR 097 §4.4).
func recoveryNeedsTOTP(r *Runtime, pc *processCtx, userID string) (string, error) {
	if pc.state.CurrentPurpose != domain.FlowDefinitionPurposeRecovery || userID == "" {
		return "", nil
	}
	has, err := r.authAttempts.HasTOTP(pc.ctx, pc.state.ProjectID, userID)
	if err != nil {
		return "", fmt.Errorf("flow state machine: read totp enrollment: %w", err)
	}
	if has {
		return domain.FlowImplicitOutcomeTOTPRequired, nil
	}
	return "", nil
}

// entryChallenge returns the challenge a step issues when a transition lands
// on it: the first action whose ceremony issues on entry. A step that
// collects an identifier issues on submit instead, once it knows the user.
func entryChallenge(step *domain.FlowDefinitionStep, resolved domain.FlowResolvedFields) (string, bool) {
	for _, field := range resolved.Fields {
		if field.Challenge == domain.FlowFieldChallengeIdentifier {
			return "", false
		}
	}
	for _, action := range step.Actions {
		method := action.Kind.String()
		if declared, ok := challengeMethods[method]; ok && declared.issuesOnEntry {
			return method, true
		}
	}
	return "", false
}

// challengeMethodFor returns the declaration of method. A proof naming no
// declared method is verified as a passkey assertion.
func challengeMethodFor(method string) challengeMethod {
	if declared, ok := challengeMethods[method]; ok {
		return declared
	}
	return challengeMethods[ChallengeMethodPasskey]
}

// issueChallenge mints a challenge of method and renders the step carrying
// it. fields are what the ceremony reads, resolved the step's.
func (r *Runtime) issueChallenge(pc *processCtx, method string, resolved, fields domain.FlowResolvedFields) (StepResult, error) {
	state := pc.state
	declared := challengeMethods[method]
	params, err := declared.params(pc, fields)
	if err != nil {
		return StepResult{}, err
	}
	out, err := r.authAttempts.IssueChallenge(pc.ctx, IssueChallengeInput{
		ProjectID: state.ProjectID,
		AttemptID: state.AuthAttemptID,
		Params:    params,
	})
	if err != nil {
		return StepResult{}, fmt.Errorf("flow state machine: issue %s: %w", declared.label, err)
	}
	// Checked before the browser prompts, so a taken value leaves no passkey
	// in the password manager that the verify step would refuse. Only a
	// ceremony that creates its user is checked: the lookup pins the owner,
	// which must never replace a user the attempt carries.
	if declared.createsUser && out.Provisional {
		taken, err := r.resolveTakenUniqueValue(pc, fields)
		if err != nil {
			return StepResult{}, err
		}
		if taken {
			return r.routeOutcome(pc, resolved, domain.FlowImplicitOutcomeUserAlreadyExists, false)
		}
	}
	if declared.bindsUserAtIssue {
		// Keep the (possibly minted) user handle so a re-issued challenge
		// stays stable and the verify leg knows which user it targets.
		state.CollectedData.UserID = out.UserID
	}
	state.PendingChallenge = &PendingChallenge{
		ID:          out.ChallengeID,
		Method:      method,
		Options:     out.Options,
		IssuedAt:    r.now(),
		Provisional: out.Provisional,
	}
	return r.renderPendingChallenge(pc, resolved)
}

// verifyChallenge verifies the proof that arrived with the submission, by the
// pending ceremony's method, and routes the submitted action. The pending
// ceremony may be missing if the cookie was lost mid-ceremony; the DB
// rejects unknown challenge ids. fields are what the ceremony reads.
func (r *Runtime) verifyChallenge(pc *processCtx, resolved, fields domain.FlowResolvedFields) (StepResult, error) {
	ctx, state, in := pc.ctx, pc.state, pc.in
	// The server-issued id is authoritative; never trust a client-supplied
	// one to rebind the proof to a different challenge.
	challengeID := in.ChallengeResponse.ChallengeID
	method := in.ChallengeResponse.Method
	if state.PendingChallenge != nil {
		challengeID = state.PendingChallenge.ID
		method = state.PendingChallenge.Method
	}
	declared := challengeMethodFor(method)

	verifyInput := VerifyChallengeInput{
		ProjectID:   state.ProjectID,
		AttemptID:   state.AuthAttemptID,
		Check:       declared.check,
		ChallengeID: challengeID,
		Proof:       in.ChallengeResponse.Proof,
	}
	if declared.createsUser {
		// The attempt service decides from the stored challenge whether the
		// ceremony is provisional; a provisional one spends the sign-up
		// proof and creates the user in the verify transaction.
		verifyInput.SignUp = &ChallengeSignUp{
			UserSchemaURL:  state.UserSchemaURL,
			UserAttributes: state.CollectedData.UserData,
			State:          state,
			GateProofs:     in.GateProofs,
		}
	}
	userID, err := r.authAttempts.VerifyChallenge(ctx, verifyInput)
	if declared.keepsPendingOnReject && state.PendingChallenge != nil && errors.Is(err, domain.ErrAuthAttemptProofRejected(nil)) {
		// A wrong code keeps the code step: the challenge takes another try
		// until it runs out of them.
		return r.renderPendingChallengeError(pc, resolved, domain.FlowStepFailed(declared.invalidError, err))
	}
	if errors.Is(err, domain.ErrAuthAttemptProofRejected(nil)) || errors.Is(err, domain.ErrAuthAttemptStaleChallenge()) {
		// The ceremony window is tighter than the attempt TTL, and a deploy
		// can strand an in-flight ceremony too. Both a rejected and a stale
		// proof render on the step with the pending ceremony cleared, so a
		// retry mints a fresh challenge.
		state.ClearPendingChallenge()
		key := declared.invalidError
		if declared.staleError != "" && errors.Is(err, domain.ErrAuthAttemptStaleChallenge()) {
			key = declared.staleError
		}
		return r.renderStepError(pc, resolved, domain.FlowStepFailed(key, err))
	}
	if declared.createsUser && errors.Is(err, domain.ErrUserAlreadyExists()) {
		return r.routeCreatedUserConflict(pc, resolved, fields)
	}
	if err != nil {
		return StepResult{}, fmt.Errorf("flow state machine: submit %s: %w", declared.label, err)
	}
	if declared.bindsUserAtIssue {
		userID = state.CollectedData.UserID
	}
	recordResolvedUser(state, userID)
	state.ClearPendingChallenge()
	if declared.afterVerify != nil {
		outcome, err := declared.afterVerify(r, pc, userID)
		if err != nil {
			return StepResult{}, err
		}
		if outcome != "" {
			return r.routeOutcome(pc, resolved, outcome, declared.irreversible)
		}
	}
	return r.routeOutcome(pc, resolved, in.Action, declared.irreversible)
}

// enterChallengeStep renders step, which a transition just landed on, with
// the challenge of method issued, so a mailed code is on its way when the
// user sees the step.
func (r *Runtime) enterChallengeStep(pc *processCtx, step *domain.FlowDefinitionStep, resolved domain.FlowResolvedFields, method string) (StepResult, error) {
	pc.currentStep = step
	return r.issueChallenge(pc, method, resolved, resolved)
}

// routeCreatedUserConflict routes a ceremony whose new user lost a unique
// attribute to an existing one, like the identifier dispatch does. That path
// pins the existing user on the attempt before routing — and the downstream
// password step requires a persisted user factor — so the conflicting owner
// is re-resolved here to land in the same state. Trying every collected
// uniquely-keyed field finds the owner even when the race was lost on an
// undesignated unique attribute (e.g. a fresh email but a taken phone).
func (r *Runtime) routeCreatedUserConflict(pc *processCtx, resolved, fields domain.FlowResolvedFields) (StepResult, error) {
	clearUserBoundState(pc.state)
	// No owner found routes anyway and the next step re-collects.
	if _, err := r.resolveTakenUniqueValue(pc, fields); err != nil {
		return StepResult{}, err
	}
	return r.routeOutcome(pc, resolved, domain.FlowImplicitOutcomeUserAlreadyExists, false)
}

// resolveTakenUniqueValue looks up the owner of each collected unique value
// and pins the first one found on the attempt and the state. It reports
// whether a value is taken, which holds even when no owner can be pinned.
func (r *Runtime) resolveTakenUniqueValue(pc *processCtx, fields domain.FlowResolvedFields) (bool, error) {
	state := pc.state
	candidates := uniqueFieldValues(state.CollectedData.UserData, fields)
	if visited, err := r.resolveVisitedFields(pc); err == nil {
		candidates = uniqueFieldValues(state.CollectedData.UserData, fields, visited)
	}
	taken := false
	for _, candidate := range candidates {
		// An attribute can be unique across the whole project (like email) or
		// only within a team (like a handle). Before the sign-up starts, count
		// only the values a new user, who has no team, would actually clash with.
		owner, err := r.ssoIdentities.FindUniqueOwner(pc.ctx, state.ProjectID, state.UserSchemaURL, "", candidate[0], candidate[1])
		if errors.Is(err, domain.ErrSSOOwnerOtherSchema) {
			// Creation would collide, but the flow cannot continue with that
			// user; a later field may still name one it can.
			taken = true
			continue
		}
		if err != nil {
			return false, fmt.Errorf("flow state machine: look up unique value %q: %w", candidate[0], err)
		}
		if owner == "" {
			continue
		}
		// Only a sign-up looks here, so a miss is not a failed sign-in:
		// Register keeps it from writing one.
		userID, err := r.authAttempts.SubmitIdentifier(pc.ctx, SubmitIdentifierInput{
			ProjectID:     state.ProjectID,
			AttemptID:     state.AuthAttemptID,
			AttributeName: candidate[0],
			Value:         candidate[1],
			UserSchemaURL: state.UserSchemaURL,
			Register:      true,
		})
		if err == nil {
			recordResolvedUser(state, userID)
			return true, nil
		}
		if !errors.Is(err, domain.ErrAuthAttemptProofRejected(nil)) {
			return false, fmt.Errorf("flow state machine: resolve conflicting user: %w", err)
		}
		// The owner holds the value, but the sign-in lookup cannot single it
		// out (another team holds it too, or the owner vanished): still taken.
		taken = true
	}
	return taken, nil
}

// renderPendingChallenge renders the step carrying the pending ceremony: one
// just issued, or one a submission of the same kind resumes without a proof.
func (r *Runtime) renderPendingChallenge(pc *processCtx, resolved domain.FlowResolvedFields) (StepResult, error) {
	rendered, err := r.buildStep(pc.ctx, pc.state, pc.currentStep, resolved, nil, nil, nil)
	if err != nil {
		return StepResult{}, err
	}
	attachPendingChallenge(rendered, pc.state.PendingChallenge)
	pc.state.IssuedAt = r.now()
	return StepResult{State: pc.state, Step: rendered}, nil
}

// renderPendingChallengeError re-renders the step with failure and the
// pending ceremony, which takes another try.
func (r *Runtime) renderPendingChallengeError(pc *processCtx, resolved domain.FlowResolvedFields, failure *domain.FlowStepFailure) (StepResult, error) {
	rendered, err := r.buildStep(pc.ctx, pc.state, pc.currentStep, resolved, failure, nil, nil)
	if err != nil {
		return StepResult{}, err
	}
	attachPendingChallenge(rendered, pc.state.PendingChallenge)
	pc.state.IssuedAt = r.now()
	return StepResult{State: pc.state, Step: rendered}, nil
}

// attachPendingChallenge surfaces a pending ceremony on a rendered step so the
// client can run it (and re-run it on a plain GET re-render).
func attachPendingChallenge(step *Step, pc *PendingChallenge) {
	if step == nil || pc == nil {
		return
	}
	step.Challenge = &StepChallenge{
		Method:      pc.Method,
		ChallengeID: pc.ID,
		Options:     pc.Options,
	}
}
