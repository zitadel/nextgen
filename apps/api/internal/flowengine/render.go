package flowengine

import (
	"context"
	"fmt"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// Render re-emits the current step without advancing. It refreshes IssuedAt
// only when it resolves a parked SSO identity, the one render the handler
// re-seals.
func (r *Runtime) Render(ctx context.Context, defs Definitions, state *State) (StepResult, error) {
	def, err := ActiveDefinition(ctx, defs, state)
	if err != nil {
		return StepResult{}, err
	}
	result, err := r.render(ctx, def, state)
	if err != nil {
		return result, err
	}
	announceSignupGate(def, &result)
	return result, nil
}

// render renders the current step, or the step a parked SSO identity
// resolves to.
func (r *Runtime) render(ctx context.Context, def *domain.FlowDefinition, state *State) (StepResult, error) {
	if result, reseal, err := r.resolveSSOIdentity(ctx, def, state); err != nil || result.Step != nil {
		result.Reseal = reseal
		return result, err
	}
	// A reload while the consent step shows renders it again, not the
	// terminal step the flow stands on.
	if state.Consent == ConsentShown {
		consent, err := r.askConsent(ctx, state)
		if err != nil {
			return StepResult{}, err
		}
		// Nothing asks any more: the attempt that was signed in has expired
		// or was handed off since the step was shown. That is the sign-in
		// running out, not a fault, so the browser starts again, as a submit
		// of the step would be told.
		if consent == nil {
			return StepResult{}, domain.ErrFlowRestartRequired()
		}
		return StepResult{State: state, Step: consent}, nil
	}
	step, err := r.renderStep(ctx, def, state)
	if err != nil {
		return StepResult{}, err
	}
	// Re-emit an in-flight ceremony so a page reload can resume it.
	attachPendingChallenge(step, state.PendingChallenge)
	return StepResult{State: state, Step: step}, nil
}

// renderStepError re-renders the current step with an error key set,
// so the user stays put and sees what went wrong.
func (r *Runtime) renderStepError(pc *processCtx, resolved domain.FlowResolvedFields, failure *domain.FlowStepFailure) (StepResult, error) {
	step, err := r.buildStep(pc.ctx, pc.state, pc.currentStep, resolved, failure, nil, nil)
	if err != nil {
		return StepResult{}, err
	}
	pc.state.IssuedAt = r.now()
	return StepResult{State: pc.state, Step: step}, nil
}

// renderStep renders the step currently pinned by state.CurrentStep.
// Callers advance state before invoking so state.CurrentStep already points
// at the step they want rendered. Back does not come through here: it
// resolves its target once and builds from that set.
func (r *Runtime) renderStep(ctx context.Context, def *domain.FlowDefinition, state *State) (*Step, error) {
	step, ok := def.FindStep(state.CurrentStep)
	if !ok {
		return nil, fmt.Errorf("%w: render unknown step %q", domain.ErrFlowIntegrity(), state.CurrentStep)
	}
	resolved, err := r.resolveStepFields(ctx, state, step)
	if err != nil {
		return nil, err
	}
	if err := r.prefillStep(ctx, state, step, &resolved); err != nil {
		return nil, err
	}
	// A terminal step renders as complete, so a re-render of a finished flow
	// says so (GET /flows/{flow_id} answers 410 on it).
	return r.buildStep(ctx, state, step, resolved, nil, step.Complete, nil)
}

// buildStep assembles a Step from the raw pieces. The step it renders is
// always the caller's to name: Start and renderStep supply state + step
// directly, mid-pipeline callers pass pc.state + pc.currentStep, and
// the back handler passes pc.state with the back-stack step it just popped to.
func (r *Runtime) buildStep(ctx context.Context, state *State, step *domain.FlowDefinitionStep, resolved domain.FlowResolvedFields, failure *domain.FlowStepFailure, complete *domain.FlowStepComplete, redirectURL *string) (*Step, error) {
	providers, err := r.resolveSSOProviders(ctx, state, step)
	if err != nil {
		return nil, err
	}
	conflict := state.CollectedData.SSOConflictConnectionID
	if conflict != "" {
		// Choosing the provider whose sign-in collided would collide again.
		providers = slices.DeleteFunc(providers, func(p domain.FlowSSOProvider) bool {
			return p.ConnectionID == conflict
		})
	}
	// One enrollment policy when a user is bound: load factors once, filter
	// when anything among the step's methods is enrolled, and fold the SSO
	// conflict passkey gate into that same result (no second probe).
	enrolled, factors, filterByEnrollment, err := r.loadEnrolledCredentials(ctx, state, step, providers)
	if err != nil {
		return nil, err
	}
	// ADR 097: narrowing reveals enrolled methods. Only do it on login after
	// a completed check (not identifier alone), and never on invite/reset
	// steps that exist to set a credential the account may not have yet.
	if filterByEnrollment {
		filterByEnrollment, err = r.shouldFilterByEnrollment(ctx, state)
		if err != nil {
			return nil, err
		}
	}
	offerPasskey := true
	if state.CollectedData.UserID != "" &&
		conflict != "" &&
		stepHasActionKind(step, domain.FlowActionKindPasskey) &&
		!filterByEnrollment {
		// Authored chooser kept (nothing enrolled among offered methods), but
		// a collision-bound account without a passkey must not see the action.
		offerPasskey = factors.Passkey
	}
	// Surface only user-selectable actions declared on the step.
	// Implicit outcomes (e.g. user_not_found) live in step.Transitions
	// but are engine-emitted routing keys, not buttons for the client.
	actions := make([]StepAction, 0, len(step.Actions)+1)
	for _, a := range step.Actions {
		if a.Kind == domain.FlowActionKindPasskey && !offerPasskey {
			continue
		}
		textKey := a.TextKey
		if textKey == "" {
			textKey = step.Name + ".action." + a.Name
		}
		actions = append(actions, StepAction{
			Name:    a.Name,
			Kind:    a.Kind,
			TextKey: textKey,
			Primary: a.Primary,
		})
	}
	// Inject `back` when there's somewhere to return to. TextKey
	// follows the `<step>.action.<name>` convention.
	if len(state.BackStack) > 0 && step.Complete == nil {
		actions = append(actions, StepAction{
			Name:    domain.FlowBackActionName,
			Kind:    domain.FlowActionKindBack,
			TextKey: step.Name + ".action." + domain.FlowBackActionName,
		})
	}
	fields := resolved.Fields
	if filterByEnrollment {
		fields, actions, providers = applyEnrolledCredentials(fields, actions, providers, enrolled)
	}
	applyAutocomplete(fields, state.CurrentPurpose)
	// A step that offers providers reaches users who have no password, and the
	// text cannot depend on the user without revealing how the account signs in.
	// It gets its own key; a client without that key falls back to the plain one.
	// Passkey-only after enrollment filtering uses `.passkey` so the card does
	// not ask for a password the field set no longer collects. Gated on
	// filterByEnrollment so identifier (which also offers a passkey action)
	// keeps its authored description.
	descriptionKey := step.Name + ".description"
	switch {
	case filterByEnrollment && shouldAutoIssuePasskey(fields, actions, providers):
		descriptionKey += ".passkey"
	case len(providers) > 0:
		descriptionKey += ".sso"
	}
	var errorKey *string
	if failure != nil {
		errorKey = &failure.Key
	}
	paired := resolved
	paired.Fields = fields
	// A failed step (SSO cancel, bad password, …) must not auto-start again:
	// the visitor needs a chance to pick Back or another method.
	var auto *StepAutoAction
	if failure == nil {
		auto = stepAutoAction(fields, actions, providers)
	}
	return &Step{
		Name:         step.Name,
		Texts:        StepTexts{TitleKey: step.Name + ".title", DescriptionKey: descriptionKey},
		Purpose:      state.CurrentPurpose,
		Error:        errorKey,
		Failure:      failure,
		Complete:     complete,
		RedirectURL:  redirectURL,
		Fields:       fields,
		Actions:      actions,
		SSOProviders: providers,
		Identifier:   pairedIdentifier(paired, state.CollectedData.UserData),
		AutoAction:   auto,
	}, nil
}

// shouldFilterByEnrollment is the ADR 097 / purpose gate on top of the
// enrollment probe: login only, and only after a completed check.
func (r *Runtime) shouldFilterByEnrollment(ctx context.Context, state *State) (bool, error) {
	if state.CurrentPurpose != domain.FlowDefinitionPurposeLogin {
		return false, nil
	}
	if state.AuthAttemptID == "" || r.authAttempts == nil {
		return false, nil
	}
	completed, err := r.authAttempts.HasCompletedCheck(ctx, state.ProjectID, state.AuthAttemptID)
	if err != nil {
		return false, fmt.Errorf("flow state machine: read completed checks of the attempt: %w", err)
	}
	return completed, nil
}

// applyAutocomplete stamps each field's autofill token. The purpose is not
// known at resolve time — the definition validator resolves without one, and
// applyOutcomeFlip can change it mid-flow — so the token belongs to a render
// rather than to the resolved field set.
func applyAutocomplete(fields []domain.FlowField, purpose domain.FlowDefinitionPurpose) {
	for i := range fields {
		fields[i].Autocomplete = domain.AutocompleteForField(fields[i], purpose)
	}
}

// pairedIdentifier returns the identifier a password form carries beside
// the password input so a manager can store the two as one credential.
// Nil unless the step collects a password, collects no identifier of its
// own, and the schema designates one a value was collected for.
func pairedIdentifier(resolved domain.FlowResolvedFields, collected map[string]any) *StepIdentifier {
	if resolved.IdentifierName == "" {
		return nil
	}
	var holdsPassword bool
	for _, f := range resolved.Fields {
		switch f.Challenge {
		case domain.FlowFieldChallengeIdentifier:
			return nil
		case domain.FlowFieldChallengePassword:
			holdsPassword = true
		}
	}
	if !holdsPassword {
		return nil
	}
	value, ok := collectedString(collected, resolved.IdentifierName)
	if !ok {
		return nil
	}
	return &StepIdentifier{
		Value:        value,
		Autocomplete: domain.AutocompleteUsername,
	}
}
