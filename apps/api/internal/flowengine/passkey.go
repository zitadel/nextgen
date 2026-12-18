package flowengine

import (
	"context"
	"fmt"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

// passkeyChallengeParams issues an assertion with the request's relying party.
func passkeyChallengeParams(pc *processCtx, _ domain.FlowResolvedFields) (ChallengeParams, error) {
	rp := pc.in.PasskeyRP
	if rp == nil {
		return nil, fmt.Errorf("%w: passkey relying-party params missing", domain.ErrFlowIntegrity())
	}
	return PasskeyChallengeParams{
		RPID:             rp.RPID,
		RPOrigins:        rp.Origins,
		UserVerification: passkeyDefaultUserVerification,
		UserSchemaURL:    pc.state.UserSchemaURL,
	}, nil
}

// passkeyRegistrationChallengeParams issues a creation challenge for the
// flow's user, labelled with the collected identifier.
func passkeyRegistrationChallengeParams(pc *processCtx, fields domain.FlowResolvedFields) (ChallengeParams, error) {
	rp := pc.in.PasskeyRP
	if rp == nil {
		return nil, fmt.Errorf("%w: passkey relying-party params missing", domain.ErrFlowIntegrity())
	}
	username, displayName := passkeyRegistrationDisplay(fields, pc.state.CollectedData.UserData)
	return PasskeyRegistrationChallengeParams{
		UserID:        pc.state.CollectedData.UserID,
		Username:      username,
		DisplayName:   displayName,
		RPID:          rp.RPID,
		RPOrigins:     rp.Origins,
		UserSchemaURL: pc.state.UserSchemaURL,
	}, nil
}

func passkeyRegistrationDisplay(resolved domain.FlowResolvedFields, collected map[string]any) (string, string) {
	_, _, value, ok := FindCollectedFieldByChallenge(resolved.Fields, collected, domain.FlowFieldChallengeIdentifier)
	if !ok {
		return "", ""
	}
	svalue, _ := value.(string)
	label := strings.TrimSpace(svalue)
	if label == "" {
		return "", ""
	}
	return label, label
}

// offersPasskey reports whether the step's passkey sign-in actions are shown.
// They are, except to a user bound by an external sign-in's collision who has
// no passkey: the ceremony could only fail for them. This does show whether the
// bound user has a passkey, which the ceremony itself no longer does (it lists
// a user's passkeys only after a completed check, and a collision is none);
// the visitor reached this account through their own external sign-in, and
// the trade-off is accepted (#3460, out of scope). Anyone else is never asked,
// so the step does not depend on an account the visitor has not reached.
func (r *Runtime) offersPasskey(ctx context.Context, state *State, step *domain.FlowDefinitionStep) (bool, error) {
	if state.CollectedData.SSOConflictConnectionID == "" || state.CollectedData.UserID == "" {
		return true, nil
	}
	if !stepHasActionKind(step, domain.FlowActionKindPasskey) {
		return true, nil
	}
	has, err := r.ssoIdentities.UserHasPasskey(ctx, state.ProjectID, state.CollectedData.UserID)
	if err != nil {
		return false, fmt.Errorf("flow state machine: read passkeys of the bound user: %w", err)
	}
	return has, nil
}

// offersPasskeyRegistration reports whether the step's passkey_register
// actions are shown. They are, except when the enrollment waits for a passkey
// check with user verification (ADR 097 §4.3, rule 1): a user who has a
// passkey and proved themselves another way could only be refused. A flow that
// lets such a user add a passkey offers that check before the enrollment.
func (r *Runtime) offersPasskeyRegistration(ctx context.Context, state *State, step *domain.FlowDefinitionStep) (bool, error) {
	if state.AuthAttemptID == "" || state.CollectedData.UserID == "" {
		return true, nil
	}
	if !stepHasActionKind(step, domain.FlowActionKindPasskeyRegister) {
		return true, nil
	}
	needsCheck, err := r.authAttempts.PasskeyEnrollmentNeedsPasskeyCheck(ctx, state.ProjectID, state.AuthAttemptID)
	if err != nil {
		return false, fmt.Errorf("flow state machine: read the passkey enrollment check: %w", err)
	}
	return !needsCheck, nil
}
