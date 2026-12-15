package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// fakePolicyRevisions serves policy revisions from memory, by revision id.
type fakePolicyRevisions map[string]*domain.Policy

func (f fakePolicyRevisions) GetPolicyRevision(_ context.Context, _, revisionID string) (*domain.Policy, error) {
	return f[revisionID], nil
}

func TestPinnedMFAEnabled(t *testing.T) {
	t.Parallel()

	revisions := fakePolicyRevisions{
		"rev_on":  {Name: domain.PolicyAuthentication, Config: []byte(`{"mfa_enabled":true}`)},
		"rev_off": {Name: domain.PolicyAuthentication, Config: []byte(`{"mfa_enabled":false}`)},
	}
	pin := func(revisionID string) domain.ReleasePointer {
		return domain.ReleasePointer{Kind: domain.ReleasePointerKindPolicy, Handle: domain.PolicyAuthentication, RevisionID: revisionID}
	}

	t.Run("a release that sets mfa_enabled requires it", func(t *testing.T) {
		t.Parallel()
		got, err := pinnedMFAEnabled(withPins(t, pin("rev_on")), revisions, "proj")
		require.NoError(t, err)
		assert.True(t, got)
	})

	t.Run("a release that leaves it off does not", func(t *testing.T) {
		t.Parallel()
		got, err := pinnedMFAEnabled(withPins(t, pin("rev_off")), revisions, "proj")
		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("a release that pins no authentication policy does not", func(t *testing.T) {
		t.Parallel()
		got, err := pinnedMFAEnabled(withPins(t), revisions, "proj")
		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("a request with no release does not", func(t *testing.T) {
		t.Parallel()
		got, err := pinnedMFAEnabled(t.Context(), revisions, "proj")
		require.NoError(t, err)
		assert.False(t, got)
	})
}
