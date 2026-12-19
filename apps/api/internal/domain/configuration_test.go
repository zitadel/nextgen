package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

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
	}, changes, "a resource only previous pins is not removed")

	assert.Empty(t, DiffConfiguration(previous, previous))
	assert.NotNil(t, DiffConfiguration(nil, nil), "no change is an empty list, not null")
	assert.Len(t, DiffConfiguration(nil, next), 3)
}
