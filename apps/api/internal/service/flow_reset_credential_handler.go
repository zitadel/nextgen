package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
)

// FlowResetCredentialHandler implements the `reset_credential` on_success:
// set a password on the resolved user, record the password factor, and mark
// the verified user_activation invitation accepted in the same transaction.
//
// Invite-only: recovery is not shipped. The handler refuses to mutate a
// password without a verified invitation factor bound to the same user, and
// FlowOnSuccessSpec.Requires publishes that invitation must be collected
// upstream. Do not add a recovery branch here until recovery owns its own
// proof and on_success contract.
type FlowResetCredentialHandler struct {
	hashers     ProjectHasherResolver
	passwords   PasswordGate
	userService UserService
	db          StatementPool
	invitations *InvitationService
}

func NewFlowResetCredentialHandler(
	hashers ProjectHasherResolver,
	passwords PasswordGate,
	userService UserService,
	db StatementPool,
	invitations *InvitationService,
) *FlowResetCredentialHandler {
	return &FlowResetCredentialHandler{
		hashers:     hashers,
		passwords:   passwords,
		userService: userService,
		db:          db,
		invitations: invitations,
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
	if h.invitations == nil {
		return flowengine.OnSuccessResult{}, domain.ErrInternal(fmt.Errorf("reset_credential: invitation service is not configured"))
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
			if details, ok := derr.Details.(domain.PolicyDenialDetails); ok {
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
		userID:    userID,
		factors: []domain.AuthFactor{
			&domain.AuthFactorPassword{},
		},
	}

	actions := []UserAction{
		// Before the password row exists, so a credential set elsewhere while
		// the link was pending is visible and the new hash is not written.
		refuseDurableSignInAction{projectID: in.ProjectID, userID: userID},
		setPasswordAction,
		recordFactorsAction,
		NewAcceptUserActivationAction(h.invitations, in.ProjectID, invitation.InvitationID, userID),
	}

	err = h.userService.ApplyActions(ctx, actions...)
	if err != nil {
		if errors.Is(err, domain.ErrUserPasswordPolicyViolation(nil)) {
			if derr, ok := errors.AsType[domain.Error](err); ok {
				if details, ok := derr.Details.(domain.PolicyDenialDetails); ok {
					return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(domain.PasswordPolicyStepError(details.Violations), err)}, nil
				}
			}
		}
		if invitationStepError(err) {
			return flowengine.OnSuccessResult{
				StepError: domain.FlowStepFailed(flowengine.StepErrorInvalidInvitation, err),
			}, nil
		}
		return flowengine.OnSuccessResult{}, err
	}

	return flowengine.OnSuccessResult{
		UserID:       userID,
		Irreversible: true,
	}, nil
}

// refuseDurableSignInAction runs inside the credential transaction, ahead of
// the password write.
type refuseDurableSignInAction struct {
	projectID string
	userID    string
}

func (a refuseDurableSignInAction) Prepare(context.Context) error { return nil }

func (a refuseDurableSignInAction) Apply(ctx context.Context, stmts AllStatements) error {
	return refuseDurableSignIn(ctx, stmts, a.projectID, a.userID)
}

// invitationStepError reports invitation domain failures that the invite
// flow should surface as error.invalid_invitation rather than a 5xx.
func invitationStepError(err error) bool {
	return errors.Is(err, domain.ErrInvitationNotPending()) ||
		errors.Is(err, domain.ErrInvitationNotFound()) ||
		errors.Is(err, domain.ErrInvitationInviterNotAdmin()) ||
		errors.Is(err, domain.ErrInvitationProjectUnclaimed()) ||
		errors.Is(err, domain.ErrInvitationUserAlreadyActive()) ||
		errors.Is(err, domain.ErrInvitationUserNotActive()) ||
		errors.Is(err, domain.ErrInvitationInvalid())
}
