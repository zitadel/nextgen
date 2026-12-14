package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// fakeSignInMethodStatements serves the ways in of one user from memory: a
// password when password is set, and the given links and passkeys.
type fakeSignInMethodStatements struct {
	AllStatements
	password   bool
	links      []*domain.IDPIdentityLink
	passkeys   []*domain.UserPasskey
	passkeyErr error
}

func (f fakeSignInMethodStatements) GetUserPassword(context.Context, database.Filter[domain.UserPasswordField]) (*domain.UserPassword, error) {
	if !f.password {
		return nil, new(database.NoRowFoundError)
	}
	return &domain.UserPassword{ID: "pw_1"}, nil
}

func (f fakeSignInMethodStatements) ListIDPIdentityLinks(context.Context, *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
	return &database.ListResult[*domain.IDPIdentityLink]{Items: f.links}, nil
}

func (f fakeSignInMethodStatements) ListUserPasskeys(context.Context, *database.ListOptions[domain.UserPasskeyField]) (*database.ListResult[*domain.UserPasskey], error) {
	if f.passkeyErr != nil {
		return nil, f.passkeyErr
	}
	return &database.ListResult[*domain.UserPasskey]{Items: f.passkeys}, nil
}

func TestHasAnotherWayIn(t *testing.T) {
	t.Parallel()

	const removingLink = "idl_removing"
	const removingPasskey = "upk_removing"
	link := func(id string) *domain.IDPIdentityLink { return &domain.IDPIdentityLink{ID: id} }
	passkey := func(id string) *domain.UserPasskey { return &domain.UserPasskey{ID: id} }
	all := signInMethods{projectID: "proj_1", userID: "user_1", PinnedSignIn: PinnedSignIn{Password: true, Passkey: true, SSOAll: true}}

	tests := []struct {
		name     string
		stmts    fakeSignInMethodStatements
		methods  signInMethods
		removing removedSignInMethod
		want     bool
		wantErr  bool
	}{
		{
			name:     "another linked account is a way in",
			stmts:    fakeSignInMethodStatements{links: []*domain.IDPIdentityLink{link(removingLink), link("idl_other")}},
			methods:  all,
			removing: removedSignInMethod{linkID: removingLink},
			want:     true,
		},
		{
			name:     "the link being removed is no way in on its own",
			stmts:    fakeSignInMethodStatements{links: []*domain.IDPIdentityLink{link(removingLink)}},
			methods:  signInMethods{projectID: "proj_1", userID: "user_1", PinnedSignIn: PinnedSignIn{SSOAll: true}},
			removing: removedSignInMethod{linkID: removingLink},
			want:     false,
		},
		{
			name:     "a password is a way in",
			stmts:    fakeSignInMethodStatements{password: true},
			methods:  all,
			removing: removedSignInMethod{linkID: removingLink},
			want:     true,
		},
		{
			name:     "a password the schema turns off is no way in",
			stmts:    fakeSignInMethodStatements{password: true},
			methods:  signInMethods{projectID: "proj_1", userID: "user_1", PinnedSignIn: PinnedSignIn{Passkey: true}},
			removing: removedSignInMethod{linkID: removingLink},
			want:     false,
		},
		{
			name:     "another passkey is a way in",
			stmts:    fakeSignInMethodStatements{passkeys: []*domain.UserPasskey{passkey(removingPasskey), passkey("upk_other")}},
			methods:  signInMethods{projectID: "proj_1", userID: "user_1", PinnedSignIn: PinnedSignIn{Passkey: true}},
			removing: removedSignInMethod{passkeyID: removingPasskey},
			want:     true,
		},
		{
			name:     "the passkey being removed is no way in on its own",
			stmts:    fakeSignInMethodStatements{passkeys: []*domain.UserPasskey{passkey(removingPasskey)}},
			methods:  signInMethods{projectID: "proj_1", userID: "user_1", PinnedSignIn: PinnedSignIn{Passkey: true}},
			removing: removedSignInMethod{passkeyID: removingPasskey},
			want:     false,
		},
		{
			name:     "a passkey the schema turns off is no way in",
			stmts:    fakeSignInMethodStatements{passkeys: []*domain.UserPasskey{passkey("upk_other")}},
			methods:  signInMethods{projectID: "proj_1", userID: "user_1"},
			removing: removedSignInMethod{passkeyID: removingPasskey},
			want:     false,
		},
		{
			name:     "an unreadable passkey list is a fault",
			stmts:    fakeSignInMethodStatements{passkeyErr: errors.New("connection lost")},
			methods:  signInMethods{projectID: "proj_1", userID: "user_1", PinnedSignIn: PinnedSignIn{Passkey: true}},
			removing: removedSignInMethod{passkeyID: removingPasskey},
			wantErr:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := hasAnotherWayIn(t.Context(), tt.stmts, tt.methods, tt.removing)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHasAnotherLinkedAccount(t *testing.T) {
	t.Parallel()

	const removingLink = "idl_removing"
	link := func(id string) *domain.IDPIdentityLink { return &domain.IDPIdentityLink{ID: id} }

	t.Run("with no enabled provider no linked account counts", func(t *testing.T) {
		t.Parallel()
		stmts := fakeSignInMethodStatements{links: []*domain.IDPIdentityLink{link("idl_other")}}
		methods := signInMethods{projectID: "proj_1", userID: "user_1"}

		got, err := hasAnotherLinkedAccount(t.Context(), stmts, methods, removedSignInMethod{linkID: removingLink})
		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("a link to an enabled provider counts", func(t *testing.T) {
		t.Parallel()
		stmts := fakeSignInMethodStatements{links: []*domain.IDPIdentityLink{link("idl_other")}}
		methods := signInMethods{projectID: "proj_1", userID: "user_1", PinnedSignIn: PinnedSignIn{SSOConnectionIDs: []string{"idp_google"}}}

		got, err := hasAnotherLinkedAccount(t.Context(), stmts, methods, removedSignInMethod{linkID: removingLink})
		require.NoError(t, err)
		assert.True(t, got)
	})
}
