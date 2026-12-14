package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// RenameUserPasskeyAction changes the name of one of a user's passkeys on
// their own request. Only the name changes, and the change is recorded in the
// same transaction.
type RenameUserPasskeyAction struct {
	ProjectID string
	UserID    string
	SessionID string
	PasskeyID string
	Name      string
}

// NewRenameUserPasskeyAction returns the action that names the passkey
// passkeyID of a user name.
//
// @param projectID the project the user belongs to.
// @param userID the user who owns the passkey.
// @param sessionID the session that asks for the rename, which the event records.
// @param passkeyID the ID of the passkey to rename.
// @param name the new name of the passkey.
// @returns the action, ready to be applied in a transaction.
func NewRenameUserPasskeyAction(projectID, userID, sessionID, passkeyID, name string) *RenameUserPasskeyAction {
	return &RenameUserPasskeyAction{
		ProjectID: projectID,
		UserID:    userID,
		SessionID: sessionID,
		PasskeyID: passkeyID,
		Name:      name,
	}
}

// Prepare implements [UserAction]; there is nothing to do outside the
// transaction.
//
// @returns nil.
func (o *RenameUserPasskeyAction) Prepare(context.Context) error { return nil }

// Apply implements [UserAction]. A passkey the user does not have answers
// user.passkey_not_found, as one that does not exist does.
//
// @param ctx the transaction's context.
// @param stmts the statements of the transaction.
// @returns user.passkey_not_found when the passkey is not the user's, an
// internal error when the write fails, or the error of recording the rename.
func (o *RenameUserPasskeyAction) Apply(ctx context.Context, stmts AllStatements) error {
	filter := database.And(
		database.Equal(database.Col(domain.UserPasskeyFieldProjectID), o.ProjectID),
		database.Equal(database.Col(domain.UserPasskeyFieldUserID), o.UserID),
		database.Equal(database.Col(domain.UserPasskeyFieldID), o.PasskeyID),
	)
	err := stmts.UpdateUserPasskey(ctx, filter, &domain.UserPasskeyNameUpdate{Name: o.Name})
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return domain.ErrUserPasskeyNotFound()
	}
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to rename the passkey")
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthFactorPasskeyRenamed,
		Category:   domain.EventCategoryAuth,
		ProjectID:  o.ProjectID,
		EntityType: "user_passkey",
		EntityID:   o.PasskeyID,
		UserID:     o.UserID,
		SessionID:  optionalString(o.SessionID),
		Payload: domain.AuthFactorPayload{
			UserID:   o.UserID,
			FactorID: o.PasskeyID,
		},
	})
}
