package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// FlowCreateUserWithPasswordHandler implements the `create_user` on_success:
// persist a new user from validated identifier + password fields.
type FlowCreateUserWithPasswordHandler struct {
	protection  SignupProtection
	hashers     ProjectHasherResolver
	passwords   PasswordGate
	userService UserService
	schemaStore domain.JSONSchemaStore
	db          StatementPool
}

func NewFlowCreateUserHandler(
	hashers ProjectHasherResolver,
	passwords PasswordGate,
	userService UserService,
	schemaStore domain.JSONSchemaStore,
	db StatementPool,
	protection SignupProtection,
) *FlowCreateUserWithPasswordHandler {
	return &FlowCreateUserWithPasswordHandler{
		protection:  protection,
		userService: userService,
		schemaStore: schemaStore,
		hashers:     hashers,
		passwords:   passwords,
		db:          db,
	}
}

var _ flowengine.OnSuccessHandler = (*FlowCreateUserWithPasswordHandler)(nil)

func (h *FlowCreateUserWithPasswordHandler) Handle(ctx context.Context, in flowengine.OnSuccessInput) (flowengine.OnSuccessResult, error) {
	if in.State == nil || in.ProjectID == "" || in.State.ProjectID != in.ProjectID {
		return flowengine.OnSuccessResult{}, domain.ErrFlowIntegrity()
	}
	password := in.State.CollectedData.AuthMethods[domain.AuthMethodPassword]
	if password == "" {
		return flowengine.OnSuccessResult{}, fmt.Errorf("%w: create_user has no password in collected data", domain.ErrFlowIntegrity())
	}

	// Signup has no password history. Check its cheap policy before spending
	// the proof; SetUserPasswordAction still checks again before hashing.
	if _, err := h.passwords.CheckPassword(ctx, SetPasswordInput{ProjectID: in.ProjectID, Password: password, EarlyCheck: true}); err != nil {
		if derr, ok := errors.AsType[domain.Error](err); ok && errors.Is(err, domain.ErrUserPasswordPolicyViolation(nil)) {
			if details, ok := derr.Details.(domain.PasswordPolicyViolations); ok {
				return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(domain.PasswordPolicyStepError(details.Violations), err)}, nil
			}
		}
		return flowengine.OnSuccessResult{}, err
	}

	// Spend once, before password hashing or any user mutation. A failed
	// signup still costs the proof; the next GET issues a new challenge.
	if h.protection == nil {
		return flowengine.OnSuccessResult{}, domain.ErrFlowIntegrity()
	}
	if err := h.protection.Consume(ctx, in.State, in.GateProofs[domain.SignupGate]); err != nil {
		return flowengine.OnSuccessResult{}, err
	}
	userID, err := h.db.Statements().NewManagedID(string(domain.PrefixUser))
	if err != nil {
		return flowengine.OnSuccessResult{}, fmt.Errorf("create_user: mint user id: %w", err)
	}

	createUserAction := NewCreateUserAction(
		CreateUserInput{
			ProjectID:  in.ProjectID,
			SchemaURL:  in.UserSchemaURL,
			Attributes: in.State.CollectedData.UserData,
			ID:         userID,
		},
		h.schemaStore,
	)
	setPasswordAction := NewSetUserPasswordAction(
		SetPasswordInput{
			ProjectID: in.ProjectID,
			UserID:    userID,
			Password:  password,
			NewUser:   true,
		},
		h.hashers,
		h.passwords,
	)
	// The user just chose this password, so knowledge is proven: record real
	// user + password factors on the attempt in the same transaction, so the
	// exchanged session reflects how the user authenticated.
	recordFactorsAction := &recordAttemptFactorsAction{
		projectID: in.ProjectID,
		attemptID: in.State.AuthAttemptID,
		userID:    userID,
		factors: []domain.AuthFactor{
			&domain.AuthFactorUser{UserID: userID},
			&domain.AuthFactorPassword{},
		},
	}

	err = h.userService.ApplyActions(ctx, createUserAction, setPasswordAction, recordFactorsAction)
	if err != nil {
		if derr, ok := errors.AsType[domain.Error](err); ok && derr.Code == domain.ErrUserAlreadyExists().Code {
			if unique, ok := errors.AsType[*database.UniqueError](err); ok {
				emitUserCreateFailedBestEffort(ctx, h.db.Statements(), in.ProjectID, unique)
			}
			return flowengine.OnSuccessResult{StepError: domain.FlowStepFailed(flowengine.StepErrorUserAlreadyExists, err)}, nil
		}
		// A password the policy rejects stays on the step, next to the field,
		// so the user can pick another one instead of seeing a failed request.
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

// recordAttemptFactorsAction upserts verified factors on the auth attempt as
// part of a user-mutation transaction, emitting the same auth.check.succeeded
// events a challenge/proof cycle would.
type recordAttemptFactorsAction struct {
	projectID string
	attemptID string
	// userID is the user the factors belong to.
	userID  string
	factors []domain.AuthFactor
}

func (a *recordAttemptFactorsAction) Prepare(context.Context) error { return nil }

func (a *recordAttemptFactorsAction) Apply(ctx context.Context, stmts AllStatements) error {
	attempt, err := stmts.GetAuthAttemptByID(ctx, a.projectID, a.attemptID)
	if err != nil {
		return fmt.Errorf("record attempt factors: %w", err)
	}
	for _, factor := range a.factors {
		_, err := recordDirectAuthFactor(ctx, stmts, attempt, factor, a.userID)
		// A concurrent request verified a factor for another user on the
		// attempt: the sign-up cannot take it over, so the flow restarts.
		if errors.Is(err, &database.GuardError{Guard: database.GuardAuthAttemptUser}) {
			return domain.ErrFlowRestartRequired().WithParent(err)
		}
		if err != nil {
			return fmt.Errorf("record attempt factors: %w", err)
		}
	}
	return nil
}

var _ UserAction = (*recordAttemptFactorsAction)(nil)
