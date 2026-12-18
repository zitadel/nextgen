package flowengine

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// POC for #3757 (draft ADR 101). Not for merge.

// AuthenticationRequirementsStep is the step the engine shows before a
// terminal step that the authentication policy refuses.
const AuthenticationRequirementsStep = domain.FlowStepNameAuthenticationRequirements

// RequirementsStep is what the engine step holds while it is shown.
type RequirementsStep struct {
	// Deferred is the terminal step the flow goes to once the attempt is
	// complete.
	Deferred string
	// Methods are the checks the step offers, the attempt's required_factors
	// when the step was built. Empty offers the passkey enrollment.
	Methods []domain.AuthCheckType `json:",omitempty"`
}

// currentStep returns the step the flow stands on: a step of the definition,
// or the engine step built from the state.
func currentStep(def *domain.FlowDefinition, state *State) (*domain.FlowDefinitionStep, bool) {
	if state.CurrentStep != AuthenticationRequirementsStep || state.Requirements == nil {
		step, ok := def.FindStep(state.CurrentStep)
		if !ok {
			return nil, false
		}
		return withPasskeyAction(def, state, step), true
	}
	step := &domain.FlowDefinitionStep{
		Name:        AuthenticationRequirementsStep,
		Transitions: map[string]domain.FlowStepTransition{},
	}
	offer := func(action string, kind domain.FlowActionKind) {
		step.Actions = append(step.Actions, domain.FlowStepAction{Name: action, Kind: kind, Primary: len(step.Actions) == 0})
		step.Transitions[action] = domain.FlowStepTransition{Target: state.Requirements.Deferred}
	}
	for _, method := range state.Requirements.Methods {
		switch method {
		case domain.AuthCheckTypePassword:
			step.Fields = append(step.Fields, domain.Field(domain.FlowFieldPassword))
			offer(ActionSubmit, domain.FlowActionKindSubmit)
		case domain.AuthCheckTypePasskey:
			offer(ActionPasskey, domain.FlowActionKindPasskey)
		}
	}
	// Nothing enrolled completes the attempt, so the user enrolls a passkey.
	if len(step.Actions) == 0 {
		// A session's checks are not checks of this flow, and an enrollment
		// needs one (ADR 097 §4.3): the user enters the password with it.
		// shortcut: a session user without a password stays stuck here, decide the prerequisite for them in the ADR.
		if state.SessionUserID != "" {
			step.Fields = append(step.Fields, domain.Field(domain.FlowFieldPassword))
		}
		offer(ActionPasskeyRegister, domain.FlowActionKindPasskeyRegister)
	}
	return step, true
}

// withPasskeyAction adds a passkey action to the login entry step under
// mfa_enabled, so a user whose only method is a passkey can make the first
// check in a flow definition that offers none. Every user gets the action:
// offering it per user would show who has a passkey (ADR 097 §3).
// shortcut: assumes the schema enables passkey, which release validation requires under mfa_enabled for a schema whose users sign in.
func withPasskeyAction(def *domain.FlowDefinition, state *State, step *domain.FlowDefinitionStep) *domain.FlowDefinitionStep {
	if !state.MFAEnabled || state.SessionUserID != "" || state.CurrentPurpose != domain.FlowDefinitionPurposeLogin ||
		step.Name != def.Purposes[domain.FlowDefinitionPurposeLogin] ||
		slices.ContainsFunc(step.Actions, func(a domain.FlowStepAction) bool { return a.Kind == domain.FlowActionKindPasskey }) {
		return step
	}
	// The passkey completes the attempt, so the flow ends on the first terminal step.
	i := slices.IndexFunc(def.Steps, func(s domain.FlowDefinitionStep) bool { return s.Complete != nil })
	if _, taken := step.Transitions[ActionPasskey]; i < 0 || taken {
		return step
	}
	// The definition is shared between requests: the step is copied.
	added := *step
	added.Actions = append(slices.Clone(step.Actions), domain.FlowStepAction{
		Name:    ActionPasskey,
		Kind:    domain.FlowActionKindPasskey,
		TextKey: AuthenticationRequirementsStep + ".action." + ActionPasskey,
	})
	added.Transitions = maps.Clone(step.Transitions)
	if added.Transitions == nil {
		added.Transitions = map[string]domain.FlowStepTransition{}
	}
	added.Transitions[ActionPasskey] = domain.FlowStepTransition{Target: def.Steps[i].Name}
	return &added
}

// requirementsTextPrefix is what the title and description keys of the engine
// step start with: one title cannot fit every case, so the keys name the
// purpose of the flow and what the step displays (draft ADR 101). "" on any
// other step.
func requirementsTextPrefix(state *State) string {
	if state.CurrentStep != AuthenticationRequirementsStep || state.Requirements == nil {
		return ""
	}
	displays := "verify"
	if len(state.Requirements.Methods) == 0 {
		displays = "enroll"
	}
	return AuthenticationRequirementsStep + "." + state.CurrentPurpose.String() + "." + displays
}

// showAuthenticationRequirements puts the flow on the engine step in front of
// the terminal step deferred. A caller from a submission has restored the
// state to the step of the refused action.
func (r *Runtime) showAuthenticationRequirements(ctx context.Context, def *domain.FlowDefinition, state *State, deferred string) (StepResult, error) {
	methods, err := r.authAttempts.CompletingMethods(ctx, state.ProjectID, state.AuthAttemptID)
	if err != nil {
		return StepResult{}, fmt.Errorf("flow state machine: list completing methods: %w", err)
	}
	state.Requirements = &RequirementsStep{Deferred: deferred, Methods: methods}
	state.CurrentStep = AuthenticationRequirementsStep
	// The user is verified: no way back to the steps that identified them.
	state.ClearBackStack()
	state.IssuedAt = r.now()
	step, err := r.renderStep(ctx, def, state)
	if err != nil {
		return StepResult{}, err
	}
	return StepResult{State: state, Step: step}, nil
}

// startOnAuthenticationRequirements starts a login flow for a signed-in
// session on the engine step when the session's checks do not meet the
// authentication policy (draft ADR 101 §3), and on its terminal step when
// they do. shown is false when the flow starts on its entry step as usual.
func (r *Runtime) startOnAuthenticationRequirements(ctx context.Context, def *domain.FlowDefinition, state *State) (_ StepResult, shown bool, _ error) {
	if state.SessionUserID == "" || state.Purpose != domain.FlowDefinitionPurposeLogin {
		return StepResult{}, false, nil
	}
	// No transition led here, so the flow ends on the first terminal step.
	i := slices.IndexFunc(def.Steps, func(s domain.FlowDefinitionStep) bool { return s.Complete != nil })
	if i < 0 {
		return StepResult{}, false, nil
	}
	completed, err := r.authAttempts.Completed(ctx, state.ProjectID, state.AuthAttemptID)
	if err != nil {
		return StepResult{}, false, err
	}
	if completed {
		// The session meets the policy: nothing to do, and nothing handed
		// off, as a session flow that ends without a check.
		state.CurrentStep = def.Steps[i].Name
		step, err := r.renderStep(ctx, def, state)
		return StepResult{State: state, Step: step}, err == nil, err
	}
	// The session token proved who this is: the flow holds them from the start.
	recordResolvedUser(state, state.SessionUserID)
	result, err := r.showAuthenticationRequirements(ctx, def, state, def.Steps[i].Name)
	return result, err == nil, err
}
