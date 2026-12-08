package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
)

// FlowResetCredentialHandler implements the `reset_credential` on_success:
// set a password on the resolved user, record the password factor, and when
// the attempt redeemed a user_activation invitation, mark it accepted in the
// same transaction.
//
// Ownership: recovery is not shipped yet, so reset_credential requires a
// verified invitation factor on the attempt bound to the same user. A flow
// that only collected an identifier must not replace that user's password.
type FlowResetCredentialHandler struct {
	hashers           ProjectHasherResolver
	passwords         PasswordGate
	userService       UserService
	db                StatementPool
	projectRole       ProjectRoleCheck
	platformProjectID string
}

func NewFlowResetCredentialHandler(
	hashers ProjectHasherResolver,
	passwords PasswordGate,
	userService UserService,
	db StatementPool,
	projectRole ProjectRoleCheck,
	platformProjectID string,
) *FlowResetCredentialHandler {
	return &FlowResetCredentialHandler{
		hashers:           hashers,
		passwords:         passwords,
		userService:       userService,
		db:                db,
		projectRole:       projectRole,
		platformProjectID: platformProjectID,
	}
}

var _ flowengine.OnSuccessHandler = (*FlowResetCredentialHandler)(nil)

func (h *FlowResetCredentialHandler) Handle(ctx context.Context, in flowengine.OnSuccessInput) (flowengine.OnSuccessResult, error) {
	if in.State == nil || in.ProjectID == "" || in.State.ProjectID != in.ProjectID {
		return flowengine.OnSuccessResult{}, domain.ErrFlowIntegrity()
	}
	userID := in.State.CollectedData.UserID
	if userID == "" {
		return flowengine.OnSuccessResult{}, fmt.Errorf("%w: reset_credential has no resolved user", domain.ErrFlowIntegrity())
	}
	password := in.State.CollectedData.AuthMethods[domain.AuthMethodPassword]
	if password == "" {
		return flowengine.OnSuccessResult{}, fmt.Errorf("%w: reset_credential has no password in collected data", domain.ErrFlowIntegrity())
	}

	attempt, err := h.db.Statements().GetAuthAttemptByID(ctx, in.ProjectID, in.State.AuthAttemptID)
	if err != nil {
		return flowengine.OnSuccessResult{}, fmt.Errorf("reset_credential: load auth attempt: %w", err)
	}
	invitation, hasInvitation := domain.CheckAs[*domain.AuthFactorInvitation](attempt, domain.AuthCheckTypeInvitation)
	if !hasInvitation {
		// Recovery would supply its own proof; until then, refuse mutation
		// without a verified invitation redeem bound to this attempt.
		return flowengine.OnSuccessResult{}, fmt.Errorf("%w: reset_credential requires a verified invitation", domain.ErrFlowIntegrity())
	}
	userFactor, hasUser := domain.CheckAs[*domain.AuthFactorUser](attempt, domain.AuthCheckTypeUser)
	if !hasUser || userFactor.UserID == "" || userFactor.UserID != userID {
		return flowengine.OnSuccessResult{}, fmt.Errorf("%w: reset_credential invitation is not bound to the resolved user", domain.ErrFlowIntegrity())
	}

	// Cheap policy check before hashing; SetUserPasswordAction still checks again.
	if _, err := h.passwords.CheckPassword(ctx, SetPasswordInput{
		ProjectID:  in.ProjectID,
		UserID:     userID,
		Password:   password,
		NewUser:    false,
		EarlyCheck: true,
	}); err != nil {
		if derr, ok := errors.AsType[domain.Error](err); ok && errors.Is(err, domain.ErrUserPasswordPolicyViolation(nil)) {
			if details, ok := derr.Details.(domain.PasswordPolicyViolations); ok {
				return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(domain.PasswordPolicyStepError(details.Violations), err)}, nil
			}
		}
		return flowengine.OnSuccessResult{}, err
	}

	setPasswordAction := NewSetUserPasswordAction(
		SetPasswordInput{
			ProjectID: in.ProjectID,
			UserID:    userID,
			Password:  password,
			NewUser:   false,
		},
		h.hashers,
		h.passwords,
	)
	recordFactorsAction := &recordAttemptFactorsAction{
		projectID: in.ProjectID,
		attemptID: in.State.AuthAttemptID,
		factors: []domain.AuthFactor{
			&domain.AuthFactorPassword{},
		},
	}

	actions := []UserAction{
		setPasswordAction,
		recordFactorsAction,
		&acceptInvitationAction{
			projectID:         in.ProjectID,
			invitationID:      invitation.InvitationID,
			userID:            userID,
			projectRole:       h.projectRole,
			platformProjectID: h.platformProjectID,
		},
	}

	err = h.userService.ApplyActions(ctx, actions...)
	if err != nil {
		if errors.Is(err, domain.ErrUserPasswordPolicyViolation(nil)) {
			if derr, ok := errors.AsType[domain.Error](err); ok {
				if details, ok := derr.Details.(domain.PasswordPolicyViolations); ok {
					return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(domain.PasswordPolicyStepError(details.Violations), err)}, nil
				}
			}
		}
		return flowengine.OnSuccessResult{}, err
	}

	return flowengine.OnSuccessResult{
		UserID:       userID,
		Irreversible: true,
	}, nil
}

// acceptInvitationAction marks a pending invitation accepted inside a user
// mutation transaction (invite password / passkey establishment), rechecking
// creator admin authority and project eligibility (ADR 086 §10).
type acceptInvitationAction struct {
	projectID         string
	invitationID      string
	userID            string
	projectRole       ProjectRoleCheck
	platformProjectID string
}

func (a *acceptInvitationAction) Prepare(context.Context) error { return nil }

func (a *acceptInvitationAction) Apply(ctx context.Context, stmts AllStatements) error {
	entity, err := stmts.GetInvitationByID(ctx, a.projectID, a.invitationID)
	if err != nil {
		return fmt.Errorf("accept invitation: load: %w", notPendingOnMiss(err))
	}
	if err := ensureInvitationAcceptAuthority(ctx, stmts, a.platformProjectID, a.projectRole, entity); err != nil {
		return err
	}
	now := time.Now().UTC()
	accepted, err := stmts.ChangeInvitationStatus(ctx, a.projectID, a.invitationID, domain.InvitationStatusAccepted, a.userID, now)
	if err != nil {
		return fmt.Errorf("accept invitation: %w", notPendingOnMiss(err))
	}
	return emitInvitationAccepted(ctx, stmts, accepted, a.userID)
}

var _ UserAction = (*acceptInvitationAction)(nil)
