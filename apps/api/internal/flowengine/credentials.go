package flowengine

import (
	"context"
	"fmt"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// enrolledCredentials is what the identified user can actually use among the
// methods the current step declares. Empty when the visitor is not yet bound
// to a user, or when the account has none of those methods enrolled — in
// those cases the step renders as authored.
type enrolledCredentials struct {
	password bool
	passkey  bool
	// providers is the step's resolved SSO list narrowed to connections the
	// user has linked. Nil means "do not filter providers".
	providers []domain.FlowSSOProvider
}

// loadEnrolledCredentials probes the bound user's enrolled factors when the
// step offers credential methods. It returns ok=false when there is no bound
// user, or when the account has none of the step's methods — callers then
// leave the authored step alone so an empty enrollment cannot blank the UI.
//
// factors is always filled when a bound user was probed (even when ok=false),
// so conflict gating can still read passkey presence without a second round
// trip.
func (r *Runtime) loadEnrolledCredentials(
	ctx context.Context,
	state *State,
	step *domain.FlowDefinitionStep,
	providers []domain.FlowSSOProvider,
) (enrolled enrolledCredentials, factors EnrolledFactors, ok bool, err error) {
	userID := state.CollectedData.UserID
	if userID == "" || r.enrollment == nil {
		return enrolledCredentials{}, EnrolledFactors{}, false, nil
	}
	offersPassword := stepHasPasswordField(step)
	offersPasskeyAction := stepHasActionKind(step, domain.FlowActionKindPasskey)
	if !offersPassword && !offersPasskeyAction && len(providers) == 0 {
		return enrolledCredentials{}, EnrolledFactors{}, false, nil
	}

	factors, err = r.enrollment.LoadEnrolledFactors(ctx, state.ProjectID, userID)
	if err != nil {
		return enrolledCredentials{}, EnrolledFactors{}, false, fmt.Errorf("flow state machine: read enrolled factors of the bound user: %w", err)
	}

	var out enrolledCredentials
	if offersPassword {
		out.password = factors.Password
	}
	if offersPasskeyAction {
		out.passkey = factors.Passkey
	}
	if len(providers) > 0 {
		linkedSet := make(map[string]struct{}, len(factors.LinkedConnectionIDs))
		for _, id := range factors.LinkedConnectionIDs {
			linkedSet[id] = struct{}{}
		}
		kept := make([]domain.FlowSSOProvider, 0, len(providers))
		for _, p := range providers {
			if _, ok := linkedSet[p.ConnectionID]; ok {
				kept = append(kept, p)
			}
		}
		out.providers = kept
	}

	if !out.password && !out.passkey && len(out.providers) == 0 {
		// Nothing enrolled among what the step offers: keep the authored
		// shape so the visitor is not stranded on an empty card. factors
		// still carries the probe result for conflict passkey gating.
		return enrolledCredentials{}, factors, false, nil
	}
	return out, factors, true, nil
}

func stepHasPasswordField(step *domain.FlowDefinitionStep) bool {
	return slices.Contains(step.Fields, domain.FlowFieldPassword)
}

// applyEnrolledCredentials narrows the rendered fields, actions and providers
// to what the bound user can use. Primary is reassigned when the authored
// primary action was filtered out.
func applyEnrolledCredentials(
	fields []domain.FlowField,
	actions []StepAction,
	providers []domain.FlowSSOProvider,
	enrolled enrolledCredentials,
) ([]domain.FlowField, []StepAction, []domain.FlowSSOProvider) {
	if enrolled.providers != nil {
		providers = enrolled.providers
	}
	hadPasswordField := slices.ContainsFunc(fields, func(f domain.FlowField) bool {
		return f.Challenge == domain.FlowFieldChallengePassword
	})
	if !enrolled.password {
		fields = slices.DeleteFunc(fields, func(f domain.FlowField) bool {
			return f.Challenge == domain.FlowFieldChallengePassword
		})
		// Drop submit only when the password field was the last thing to send.
		// A step that still collects other fields (invite token, profile) keeps
		// submit so those values can still go through.
		if hadPasswordField && !stepHasSubmittableFields(fields) {
			actions = slices.DeleteFunc(actions, func(a StepAction) bool {
				return a.Kind == domain.FlowActionKindSubmit
			})
		}
	}
	if !enrolled.passkey {
		actions = slices.DeleteFunc(actions, func(a StepAction) bool {
			return a.Kind == domain.FlowActionKindPasskey
		})
	}
	ensurePrimaryAction(actions)
	return fields, actions, providers
}

func stepHasSubmittableFields(fields []domain.FlowField) bool {
	return len(fields) > 0
}

// ensurePrimaryAction marks a remaining credential method primary when
// filtering removed the authored primary (e.g. password-only → passkey-only).
// Prefer passkey/submit over navigate so "Forgot password" never becomes the
// main button on a passkey-only card.
func ensurePrimaryAction(actions []StepAction) {
	hasPrimary := false
	for _, a := range actions {
		if a.Primary && a.Kind != domain.FlowActionKindBack {
			hasPrimary = true
			break
		}
	}
	if hasPrimary {
		return
	}
	for i := range actions {
		switch actions[i].Kind {
		case domain.FlowActionKindPasskey, domain.FlowActionKindSubmit, domain.FlowActionKindPasskeyRegister:
			actions[i].Primary = true
			return
		}
	}
	for i := range actions {
		if actions[i].Kind == domain.FlowActionKindBack || actions[i].Kind == domain.FlowActionKindNavigate {
			continue
		}
		actions[i].Primary = true
		return
	}
}

// shouldAutoIssuePasskey reports whether the rendered step should start the
// WebAuthn ceremony immediately: no fields, no providers, and a passkey
// action remains. Same predicate drives description keys, routing auto-issue,
// and [stepAutoAction].
func shouldAutoIssuePasskey(fields []domain.FlowField, actions []StepAction, providers []domain.FlowSSOProvider) bool {
	if len(fields) > 0 || len(providers) > 0 {
		return false
	}
	for _, a := range actions {
		if a.Kind == domain.FlowActionKindPasskey {
			return true
		}
	}
	return false
}

// StepAutoActionKind is the wire kind of [StepAutoAction].
type StepAutoActionKind string

const (
	StepAutoActionPasskey StepAutoActionKind = "passkey"
	StepAutoActionSSO     StepAutoActionKind = "sso"
)

// StepAutoAction mirrors OpenAPI `flow-step.auto_action`: the single method
// the client should run once the step has rendered.
type StepAutoAction struct {
	Kind       StepAutoActionKind
	ProviderID string
}

// stepAutoAction returns the auto-start hint after enrollment narrowing, or
// nil when the visitor must choose. Passkey-only and single-IdP (no fields,
// no passkey) are the auto-startable shapes.
func stepAutoAction(fields []domain.FlowField, actions []StepAction, providers []domain.FlowSSOProvider) *StepAutoAction {
	if shouldAutoIssuePasskey(fields, actions, providers) {
		return &StepAutoAction{Kind: StepAutoActionPasskey}
	}
	if len(fields) > 0 || len(providers) != 1 {
		return nil
	}
	for _, a := range actions {
		if a.Kind == domain.FlowActionKindPasskey {
			return nil
		}
	}
	id := providers[0].ID
	if id == "" {
		return nil
	}
	return &StepAutoAction{Kind: StepAutoActionSSO, ProviderID: id}
}
