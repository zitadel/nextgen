package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// failingProviderUserSchemas serves the schema revisions and fails every read
// of an identity provider revision, so a call that loads one fails.
type failingProviderUserSchemas struct {
	fakeUserSchemas
}

func (failingProviderUserSchemas) GetIDPConnectionRevision(context.Context, string, string) (*domain.IDPConnection, error) {
	return nil, errors.New("identity provider read failed")
}

func TestPinnedPasswordSignIn(t *testing.T) {
	t.Parallel()

	passwordOn := &domain.JSONSchema{URL: "sch_on", ObjectType: new("human-user"), Schema: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","x-auth-methods":{"password":{"enabled":true},"passkey":{"enabled":false},"sso":{"enabled":true,"providers":["google"]}}}`)}
	passwordOff := &domain.JSONSchema{URL: "sch_off", ObjectType: new("human-user"), Schema: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","x-auth-methods":{"password":{"enabled":false},"passkey":{"enabled":true},"sso":{"enabled":true,"providers":["google"]}}}`)}
	stmts := failingProviderUserSchemas{fakeUserSchemas: fakeUserSchemas{passwordOn, passwordOff}}
	googlePin := domain.ReleasePointer{Kind: domain.ReleasePointerKindIDP, Handle: "google", RevisionID: "rev_google"}

	tests := []struct {
		name      string
		noRelease bool
		schemaURL string
		pins      []domain.ReleasePointer
		want      bool
		wantErr   error
	}{
		{
			name:      "password on, with a pinned provider that cannot be read",
			schemaURL: passwordOn.URL,
			pins: []domain.ReleasePointer{
				{Kind: domain.ReleasePointerKindSchema, Handle: "human-user", RevisionID: passwordOn.URL},
				googlePin,
			},
			want: true,
		},
		{
			name:      "password off, with a pinned provider that cannot be read",
			schemaURL: passwordOff.URL,
			pins: []domain.ReleasePointer{
				{Kind: domain.ReleasePointerKindSchema, Handle: "human-user", RevisionID: passwordOff.URL},
				googlePin,
			},
			want: false,
		},
		{
			name:      "no release turns nothing off",
			noRelease: true,
			schemaURL: "sch_unknown",
			want:      true,
		},
		{
			name:      "a release that pins no revision of the schema turns nothing off",
			schemaURL: passwordOff.URL,
			want:      true,
		},
		{
			name:      "an unknown schema is an internal error",
			schemaURL: "sch_unknown",
			pins:      []domain.ReleasePointer{{Kind: domain.ReleasePointerKindSchema, Handle: "human-user", RevisionID: passwordOn.URL}},
			wantErr:   domain.ErrInternal(nil),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if !tt.noRelease {
				ctx = withPins(t, tt.pins...)
			}
			got, err := pinnedPasswordSignIn(ctx, stmts, "proj", tt.schemaURL)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
