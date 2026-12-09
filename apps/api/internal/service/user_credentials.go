package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// UserHasDurableSignInMethod reports whether the user already has a password,
// passkey or identity-provider link that can sign them in without an
// activation invite.
func UserHasDurableSignInMethod(ctx context.Context, stmts AllStatements, projectID, userID string) (bool, error) {
	_, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	if err == nil {
		return true, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return false, domain.ErrInternal(err).WithMessage("failed to check user password")
	}
	passkeys, err := stmts.ListUserPasskeys(ctx, &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
		Pagination: database.Page[domain.UserPasskeyField]{Limit: 1},
	})
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to check user passkeys")
	}
	if len(passkeys.Items) > 0 {
		return true, nil
	}
	links, err := stmts.ListIDPIdentityLinks(ctx, &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.And(
			database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), userID),
		),
		Pagination: database.Page[domain.IDPIdentityLinkField]{Limit: 1},
	})
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to check identity links")
	}
	return len(links.Items) > 0, nil
}
