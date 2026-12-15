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

// passkeyRemovalFacts reads what is true of the user's other ways in once the
// passkey removingPasskeyID is gone: a password the schema enables, a linked
// account of a provider it enables, and the passkeys that stay. It reads inside
// the caller's transaction, after the caller took LockUserSignInMethods, and
// leaves the decision to [domain.CheckPasskeyRemoval]. The count includes a
// passkey whatever domain it was made for. A passkey made for another domain
// can let someone remove their only method that works here. This is accepted,
// because an admin can restore access. A known limit: the linked accounts
// counted are those of the providers the user schema lists, while the sign-in
// page offers those the flow step lists. A hand-edited flow where the two
// differ can lock a user out until an admin restores access. A release check
// that the two agree is future work.
func passkeyRemovalFacts(ctx context.Context, stmts AllStatements, methods signInMethods, removingPasskeyID string) (domain.PasskeyRemovalFacts, error) {
	var facts domain.PasskeyRemovalFacts
	linked, err := hasAnotherLinkedAccount(ctx, stmts, methods)
	if err != nil {
		return facts, err
	}
	facts.HasLinkedAccount = linked
	if methods.Password {
		_, err := stmts.GetUserPassword(ctx, database.And(
			database.Equal(database.Col(domain.UserPasswordFieldProjectID), methods.projectID),
			database.Equal(database.Col(domain.UserPasswordFieldUserID), methods.userID),
		))
		if err == nil {
			facts.HasPassword = true
		} else if _, none := errors.AsType[*database.NoRowFoundError](err); !none {
			return facts, err
		}
	}
	if !methods.Passkey {
		return facts, nil
	}
	// Two, because one of them may be the passkey that is going.
	passkeys, err := stmts.ListUserPasskeys(ctx, &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), methods.projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), methods.userID),
		),
		Pagination: database.Page[domain.UserPasskeyField]{
			Limit: 2,
		},
	})
	if err != nil {
		return facts, err
	}
	for _, passkey := range passkeys.Items {
		if passkey.ID != removingPasskeyID {
			facts.OtherPasskeys++
		}
	}
	return facts, nil
}

// hasAnotherLinkedAccount reports whether a linked account counts as a way in.
// Only the links of the providers the schema enables are read, so one read at
// most is enough to tell.
func hasAnotherLinkedAccount(ctx context.Context, stmts AllStatements, methods signInMethods) (bool, error) {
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
			Limit: 1,
		},
	})
	if err != nil {
		return false, err
	}
	return len(links.Items) > 0, nil
}
