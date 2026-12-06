package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegionalStepStatements(t *testing.T) {
	for _, tc := range []struct {
		step   cockroachRegionalStep
		stmts  []string
		placed string
	}{
		{
			step:   localityStep("l", "tokens", "GLOBAL"),
			stmts:  []string{"ALTER TABLE zitadel_nextgen.tokens SET LOCALITY GLOBAL"},
			placed: "%LOCALITY GLOBAL;",
		},
		{
			step:   primaryKeyStep("k", "claim_challenges", "claim_challenges_pkey", "project_id", "id"),
			stmts:  []string{"ALTER TABLE zitadel_nextgen.claim_challenges DROP CONSTRAINT claim_challenges_pkey, ADD CONSTRAINT claim_challenges_pkey PRIMARY KEY (project_id, id)"},
			placed: "%CONSTRAINT claim_challenges_pkey PRIMARY KEY (project_id ASC, id ASC)%",
		},
		{
			step:   skipUniqueChecksStep("u", "invitations", "uq_invitations_token_hash"),
			stmts:  []string{"ALTER INDEX zitadel_nextgen.invitations@uq_invitations_token_hash SET (skip_unique_checks = true)"},
			placed: "%INDEX uq_invitations_token_hash (%skip_unique_checks%true%",
		},
		{
			step: regionalByProjectStep("r", "releases"),
			stmts: []string{
				"ALTER TABLE zitadel_nextgen.releases ADD COLUMN IF NOT EXISTS home_region " + regionDefinitionToken,
				"ALTER TABLE zitadel_nextgen.releases SET LOCALITY REGIONAL BY ROW AS home_region",
			},
			placed: "%LOCALITY REGIONAL BY ROW AS home_region;",
		},
	} {
		assert.Equal(t, tc.stmts, tc.step.stmts)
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

// A column a regionalByProjectStep adds is one alignCockroachRegionColumns
// takes as in place for the same regions, and re-homes when they change.
func TestRegionalByProjectColumnIsAligned(t *testing.T) {
	def := wantedRegionMapping("project_id", sixRegions).definition()
	create := "CREATE TABLE releases (\n\tproject_id STRING NOT NULL,\n\thome_region " + def + ",\n\tCONSTRAINT releases_pkey PRIMARY KEY (project_id ASC, id ASC)\n) LOCALITY REGIONAL BY ROW AS home_region;"
	table := parseRegionTable("releases", create)
	stmt, err := table.step(sixRegions, "")
	require.NoError(t, err)
	assert.Empty(t, stmt)

	stmt, err = table.step(sixRegions[:3], "")
	require.NoError(t, err)
	assert.Contains(t, stmt, "ADD COLUMN "+regionColumnNext)
}

// Every regional table of the baseline reads its region from project_id
// through the same definition a regionalByProjectStep writes.
func TestRegionalByProjectDefinitionMatchesBaseline(t *testing.T) {
	defs := regionColumnDefinitions(regionalBaseline(sixRegions))
	want := wantedRegionMapping("project_id", sixRegions).definition()
	assert.Equal(t, want, defs["claim_challenges"])
}
