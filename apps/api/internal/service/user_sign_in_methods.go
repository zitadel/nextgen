package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// signInMethods says whose ways in to count, and which kinds their schema lets
// them use: only a password, a passkey or a linked account whose provider the
// schema enables counts.
type signInMethods struct {
	projectID string
	userID    string
	PinnedSignIn
}

// removedSignInMethod names the way in that is about to go. One of the two is
// set.
type removedSignInMethod struct {
	linkID    string
	passkeyID string
}

// hasAnotherWayIn reports whether the user can still sign in once removing is
// gone: with another linked account whose provider counts, a password or
// another passkey. It reads inside the caller's transaction, after the caller
// took LockUserSignInMethods. The check counts a passkey whatever domain it was
// made for. A passkey made for another domain can let someone remove their only
// method that works here. This is accepted, because an admin can restore access.
func hasAnotherWayIn(ctx context.Context, stmts AllStatements, methods signInMethods, removing removedSignInMethod) (bool, error) {
	linked, err := hasAnotherLinkedAccount(ctx, stmts, methods, removing)
	if err != nil || linked {
		return linked, err
	}
	if methods.Password {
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
	if !methods.Passkey {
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

// hasAnotherLinkedAccount reports whether a linked account other than the one
// being removed counts as a way in. Only the links of the providers the schema
// enables are read, so the two read at most are the two that count.
func hasAnotherLinkedAccount(ctx context.Context, stmts AllStatements, methods signInMethods, removing removedSignInMethod) (bool, error) {
	filter := []database.Filter[domain.IDPIdentityLinkField]{
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), methods.projectID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), methods.userID),
	}
	if !methods.SSOAll {
		if len(methods.SSOConnectionIDs) == 0 {
			return false, nil
		}
		connections := make([]database.Filter[domain.IDPIdentityLinkField], 0, len(methods.SSOConnectionIDs))
		for _, connectionID := range methods.SSOConnectionIDs {
			connections = append(connections, database.Equal(database.Col(domain.IDPIdentityLinkFieldConnectionID), connectionID))
		}
		filter = append(filter, database.Or(connections...))
	}
	links, err := stmts.ListIDPIdentityLinks(ctx, &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.And(filter...),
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
	return false, nil
}
