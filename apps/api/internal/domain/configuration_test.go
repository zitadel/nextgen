package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckExpectedRevision(t *testing.T) {
	t.Parallel()

	live := "aa"
	other := "bb"
	tests := []struct {
		name     string
		current  *string
		expected ExpectedRevision
		conflict bool
	}{
		{name: "no guard, nothing applied", current: nil, expected: ExpectedRevision{}},
		{name: "no guard, something applied", current: &live, expected: ExpectedRevision{}},
		{name: "expects nothing, nothing applied", current: nil, expected: ExpectedRevision{Set: true}},
		{name: "expects nothing, something applied", current: &live, expected: ExpectedRevision{Set: true}, conflict: true},
		{name: "expects the live revision", current: &live, expected: ExpectedRevision{Set: true, Revision: new("aa")}},
		{name: "expects another revision", current: &live, expected: ExpectedRevision{Set: true, Revision: &other}, conflict: true},
		{name: "expects a revision, nothing applied", current: nil, expected: ExpectedRevision{Set: true, Revision: &other}, conflict: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckExpectedRevision(tt.current, tt.expected)
			if !tt.conflict {
				require.NoError(t, err)
				return
			}
			var de Error
			require.ErrorAs(t, err, &de)
			assert.Equal(t, "cfg.conflict", de.Code)
			assert.Equal(t, ConfigurationConflictDetails{Revision: tt.current}, de.Details)
		})
	}
}

func TestDiffConfiguration(t *testing.T) {
	t.Parallel()

	previous := []ReleasePointer{
		{Kind: ReleasePointerKindSchema, Handle: "human-user", RevisionID: "sch_1"},
		{Kind: ReleasePointerKindFlowDefinition, Handle: "login", RevisionID: "flowdef_1"},
		{Kind: ReleasePointerKindIDP, Handle: "google", RevisionID: "idprev_1"},
	}
	next := []ReleasePointer{
		{Kind: ReleasePointerKindSchema, Handle: "human-user", RevisionID: "sch_1"},
		{Kind: ReleasePointerKindFlowDefinition, Handle: "login", RevisionID: "flowdef_2"},
		{Kind: ReleasePointerKindBranding, Handle: "default", RevisionID: "brnd_1"},
	}

	changes := DiffConfiguration(previous, next)
	assert.Equal(t, []ConfigurationChange{
		{Kind: ReleasePointerKindBranding, Handle: "default", Change: ConfigurationChangeAdded},
		{Kind: ReleasePointerKindFlowDefinition, Handle: "login", Change: ConfigurationChangeChanged},
		{Kind: ReleasePointerKindIDP, Handle: "google", Change: ConfigurationChangeRemoved},
	}, changes)

	assert.Empty(t, DiffConfiguration(previous, previous))
	assert.NotNil(t, DiffConfiguration(nil, nil), "no change is an empty list, not null")
	assert.Len(t, DiffConfiguration(nil, next), 3)
}
