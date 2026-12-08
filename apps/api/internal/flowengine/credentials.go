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
func (r *Runtime) loadEnrolledCredentials(
	ctx context.Context,
	state *State,
	step *domain.FlowDefinitionStep,
	providers []domain.FlowSSOProvider,
) (enrolledCredentials, bool, error) {
	userID := state.CollectedData.UserID
	if userID == "" || r.ssoIdentities == nil {
		return enrolledCredentials{}, false, nil
	}
	offersPassword := stepHasPasswordField(step)
	offersPasskeyAction := stepHasActionKind(step, domain.FlowActionKindPasskey)
	if !offersPassword && !offersPasskeyAction && len(providers) == 0 {
		return enrolledCredentials{}, false, nil
	}

	var out enrolledCredentials
	if offersPassword {
		has, err := r.ssoIdentities.UserHasPassword(ctx, state.ProjectID, userID)
		if err != nil {
			return enrolledCredentials{}, false, fmt.Errorf("flow state machine: read password of the bound user: %w", err)
		}
		out.password = has
	}
	if offersPasskeyAction {
		has, err := r.ssoIdentities.UserHasPasskey(ctx, state.ProjectID, userID)
		if err != nil {
			return enrolledCredentials{}, false, fmt.Errorf("flow state machine: read passkeys of the bound user: %w", err)
		}
		out.passkey = has
	}
	if len(providers) > 0 {
		linked, err := r.ssoIdentities.UserLinkedConnectionIDs(ctx, state.ProjectID, userID)
		if err != nil {
			return enrolledCredentials{}, false, fmt.Errorf("flow state machine: read identity links of the bound user: %w", err)
		}
		linkedSet := make(map[string]struct{}, len(linked))
		for _, id := range linked {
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
		// shape so the visitor is not stranded on an empty card.
		return enrolledCredentials{}, false, nil
	}
	return out, true, nil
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
		// A submit on a credential step collects the password. Without a
		// password field there is nothing for it to send.
		if hadPasswordField {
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

// ensurePrimaryAction marks the first non-back action primary when filtering
// removed the authored primary (e.g. password-only → passkey-only).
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
		if actions[i].Kind == domain.FlowActionKindBack {
			continue
		}
		actions[i].Primary = true
		return
	}
}

// shouldAutoIssuePasskey reports whether the rendered step should start the
// WebAuthn ceremony immediately: the visitor is identified, the only remaining
// credential method is passkey, and a passkey action is still offered.
func shouldAutoIssuePasskey(fields []domain.FlowField, actions []StepAction, providers []domain.FlowSSOProvider) bool {
	if len(providers) > 0 {
		return false
	}
	for _, f := range fields {
		if f.Challenge == domain.FlowFieldChallengePassword {
			return false
		}
	}
	for _, a := range actions {
		if a.Kind == domain.FlowActionKindPasskey {
			return true
		}
	}
	return false
}
