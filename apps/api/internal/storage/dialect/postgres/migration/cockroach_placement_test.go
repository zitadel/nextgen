package migration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSuperFollowerPlacement(t *testing.T) {
	t.Parallel()
	regions := []cockroachRegion{
		{"E", "aws-eu-central-1"}, {"K", "aws-eu-west-2"}, {"D", "aws-eu-west-1"},
		{"N", "aws-us-east-1"}, {"H", "aws-us-east-2"}, {"W", "aws-us-west-2"},
	}
	supers := map[string]string{"E": "eu", "K": "eu", "D": "eu", "N": "us", "H": "us", "W": "us"}
	stmts := superFollowerPlacement(regions, supers)
	require.Len(t, stmts, 6*len(cockroachFollowerReadTables))

	var frankfurtTokens string
	for _, s := range stmts {
		if strings.HasPrefix(s, `ALTER PARTITION "aws-eu-central-1" OF INDEX zitadel_nextgen.tokens@*`) {
			frankfurtTokens = s
		}
	}
	require.NotEmpty(t, frankfurtTokens)
	// Five voters, all in the EU; one non-voter in each US region.
	assert.Contains(t, frankfurtTokens, "num_replicas = 8, num_voters = 5")
	assert.Contains(t, frankfurtTokens, "voter_constraints = '{+region=aws-eu-central-1: 2, +region=aws-eu-west-2: 2, +region=aws-eu-west-1: 1}'")
	assert.Contains(t, frankfurtTokens, "+region=aws-us-east-1: 1, +region=aws-us-east-2: 1, +region=aws-us-west-2: 1}'")
	assert.Contains(t, frankfurtTokens, "lease_preferences = '[[+region=aws-eu-central-1]]'")
	_, voters, _ := strings.Cut(frankfurtTokens, "voter_constraints = '")
	voters, _, _ = strings.Cut(voters, "'")
	assert.NotContains(t, voters, "us-")
}

func TestSuperFollowerPlacementOneSuperRegion(t *testing.T) {
	t.Parallel()
	regions := []cockroachRegion{{"E", "aws-eu-central-1"}, {"K", "aws-eu-west-2"}, {"D", "aws-eu-west-1"}}
	supers := map[string]string{"E": "eu", "K": "eu", "D": "eu"}
	assert.Empty(t, superFollowerPlacement(regions, supers), "no other residency, nothing to copy")
}
