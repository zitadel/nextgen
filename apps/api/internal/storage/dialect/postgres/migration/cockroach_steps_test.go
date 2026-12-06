package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegionalStepStatements(t *testing.T) {
	for _, tc := range []struct {
		step         cockroachRegionalStep
		stmt, placed string
	}{
		{
			step:   localityStep("l", "tokens", "GLOBAL"),
			stmt:   "ALTER TABLE zitadel_nextgen.tokens SET LOCALITY GLOBAL",
			placed: "%LOCALITY GLOBAL;",
		},
		{
			step:   primaryKeyStep("k", "claim_challenges", "claim_challenges_pkey", "project_id", "id"),
			stmt:   "ALTER TABLE zitadel_nextgen.claim_challenges DROP CONSTRAINT claim_challenges_pkey, ADD CONSTRAINT claim_challenges_pkey PRIMARY KEY (project_id, id)",
			placed: "%CONSTRAINT claim_challenges_pkey PRIMARY KEY (project_id ASC, id ASC)%",
		},
		{
			step:   skipUniqueChecksStep("u", "invitations", "uq_invitations_token_hash"),
			stmt:   "ALTER INDEX zitadel_nextgen.invitations@uq_invitations_token_hash SET (skip_unique_checks = true)",
			placed: "%INDEX uq_invitations_token_hash %skip_unique_checks = true%",
		},
	} {
		assert.Equal(t, tc.stmt, tc.step.stmt)
		assert.Equal(t, tc.placed, tc.step.placed)
	}
}

// Step names are what a schema records as done: two steps with one name
// would leave the second unrun.
func TestRegionalStepNamesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, step := range cockroachRegionalSteps {
		assert.False(t, seen[step.name], step.name)
		seen[step.name] = true
	}
}
