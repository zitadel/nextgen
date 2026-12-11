package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// signInMethods says whose ways in to count, and which kinds their schema
// lets them use: only a password or a passkey the schema enables counts.
type signInMethods struct {
	projectID      string
	userID         string
	passwordSignIn bool
	passkeySignIn  bool
}

// removedSignInMethod names the way in that is about to go. One of the two is
// set.
type removedSignInMethod struct {
	linkID    string
	passkeyID string
}

// hasAnotherWayIn reports whether the user can still sign in once removing is
// gone: with another linked account, a password or another passkey. It reads
// inside the caller's transaction, after the caller took
// LockUserSignInMethods.
func hasAnotherWayIn(ctx context.Context, stmts AllStatements, methods signInMethods, removing removedSignInMethod) (bool, error) {
	links, err := stmts.ListIDPIdentityLinks(ctx, &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.And(
			database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), methods.projectID),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), methods.userID),
		),
		Pagination: database.Page[domain.IDPIdentityLinkField]{
			Limit: 2,
			OrderBy: database.OrderBy[domain.IDPIdentityLinkField]{
				Columns: []database.Column[domain.IDPIdentityLinkField]{
					database.Col(domain.IDPIdentityLinkFieldCreatedAt),
					database.Col(domain.IDPIdentityLinkFieldID),
				},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return false, err
	}
	for _, link := range links.Items {
		if link.ID != removing.linkID {
			return true, nil
		}
	}
	if methods.passwordSignIn {
		_, err := stmts.GetUserPassword(ctx, database.And(
			database.Equal(database.Col(domain.UserPasswordFieldProjectID), methods.projectID),
			database.Equal(database.Col(domain.UserPasswordFieldUserID), methods.userID),
		))
		if err == nil {
			return true, nil
		}
		if _, none := errors.AsType[*database.NoRowFoundError](err); !none {
			return false, err
		}
	}
	if !methods.passkeySignIn {
		return false, nil
	}
	// Two, because one of them may be the passkey that is going.
	passkeys, err := stmts.ListUserPasskeys(ctx, &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), methods.projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), methods.userID),
		),
		Pagination: database.Page[domain.UserPasskeyField]{
			Limit: 2,
			OrderBy: database.OrderBy[domain.UserPasskeyField]{
				Columns:   []database.Column[domain.UserPasskeyField]{database.Col(domain.UserPasskeyFieldCreatedAt)},
				Direction: database.OrderDesc,
			},
		},
	})
	if err != nil {
		return false, err
	}
	for _, passkey := range passkeys.Items {
		if passkey.ID != removing.passkeyID {
			return true, nil
		}
	}
	return false, nil
}
