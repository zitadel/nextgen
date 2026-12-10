package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// FlowSetPasswordHandler implements the `set_password` on_success: a
// forgotten password replaced in a recovery flow (ADR 097 §4.4). The attempt
// must hold an email code recovery check for the flow's user, and a TOTP
// check when the user has an authenticator app. A user with passkeys and no
// password gets none this way. The new password counts as a
// password check, so the flow can sign the user in (rule 4).
type FlowSetPasswordHandler struct {
	hashers     ProjectHasherResolver
	passwords   PasswordGate
	userService UserService
	db          StatementPool
}

func NewFlowSetPasswordHandler(hashers ProjectHasherResolver, passwords PasswordGate, userService UserService, db StatementPool) *FlowSetPasswordHandler {
	return &FlowSetPasswordHandler{hashers: hashers, passwords: passwords, userService: userService, db: db}
}

var _ flowengine.OnSuccessHandler = (*FlowSetPasswordHandler)(nil)

func (h *FlowSetPasswordHandler) Handle(ctx context.Context, in flowengine.OnSuccessInput) (_ flowengine.OnSuccessResult, err error) {
	ctx, end := startSpan(ctx, "FlowSetPasswordHandler.Handle")
	defer end(&err)

	if in.State == nil || in.ProjectID == "" || in.State.ProjectID != in.ProjectID {
		return flowengine.OnSuccessResult{}, domain.ErrFlowIntegrity()
	}
	password := in.State.CollectedData.AuthMethods[domain.AuthMethodPassword]
	if password == "" {
		return flowengine.OnSuccessResult{}, fmt.Errorf("%w: set_password has no password in collected data", domain.ErrFlowIntegrity())
	}
	userID := in.State.CollectedData.UserID
	if userID == "" {
		return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(flowengine.StepErrorSignInFirst, nil)}, nil
	}

	stmts := h.db.Statements()
	attempt, err := stmts.GetAuthAttemptByID(ctx, in.ProjectID, in.State.AuthAttemptID)
	if err != nil {
		return flowengine.OnSuccessResult{}, fmt.Errorf("set_password: read auth attempt: %w", err)
	}
	recovery, ok := domain.CheckAs[*domain.AuthFactorEmailCode](attempt, domain.AuthCheckTypeEmailCode)
	if !ok || recovery.Purpose != domain.EmailCodePurposeRecovery || recovery.UserID != userID {
		return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(flowengine.StepErrorRecoveryRequired, nil)}, nil
	}
	passkeyOnly, err := userIsPasskeyOnly(ctx, stmts, in.ProjectID, userID)
	if err != nil {
		return flowengine.OnSuccessResult{}, err
	}
	if passkeyOnly {
		// An account that signs in only with passkeys gets no password
		// from its mailbox alone: that would make the mailbox enough to
		// take it over.
		return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(flowengine.StepErrorRecoveryRequired, nil)}, nil
	}
	hasTOTP, err := userHasTOTP(ctx, stmts, in.ProjectID, userID)
	if err != nil {
		return flowengine.OnSuccessResult{}, err
	}
	if hasTOTP {
		totp, ok := domain.CheckAs[*domain.AuthFactorTOTP](attempt, domain.AuthCheckTypeTOTP)
		if !ok || totp.UserID != userID {
			return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(flowengine.StepErrorTOTPRequired, nil)}, nil
		}
	}

	setPassword := NewSetUserPasswordAction(
		SetPasswordInput{
			ProjectID:   in.ProjectID,
			UserID:      userID,
			Password:    password,
			SelfService: true,
		},
		h.hashers,
		h.passwords,
	)
	// Enrolling the replacement counts as a check of it (ADR 097 §4.4 rule
	// 4): the password factor is recorded in the same transaction.
	recordFactor := &recordAttemptFactorsAction{
		projectID: in.ProjectID,
		attemptID: in.State.AuthAttemptID,
		factors:   []domain.AuthFactor{&domain.AuthFactorPassword{}},
	}
	if err := h.userService.ApplyActions(ctx, setPassword, recordFactor); err != nil {
		if errors.Is(err, domain.ErrUserPasswordPolicyViolation(nil)) {
			if derr, ok := errors.AsType[domain.Error](err); ok {
				if details, ok := derr.Details.(domain.PasswordPolicyViolations); ok {
					return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(domain.PasswordPolicyStepError(details.Violations), err)}, nil
				}
			}
		}
		return flowengine.OnSuccessResult{}, err
	}
	return flowengine.OnSuccessResult{Irreversible: true}, nil
}

// userIsPasskeyOnly reports a user with at least one passkey and no
// password.
func userIsPasskeyOnly(ctx context.Context, stmts AllStatements, projectID, userID string) (bool, error) {
	_, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	if err == nil {
		return false, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return false, domain.ErrInternal(err).WithMessage("failed to read the user's password")
	}
	opts := &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
	}
	passkeys, err := stmts.ListUserPasskeys(ctx, opts.WithLimit(1))
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to read the user's passkeys")
	}
	return len(passkeys.Items) > 0, nil
}
