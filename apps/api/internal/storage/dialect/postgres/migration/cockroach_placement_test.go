package migration

import (
	"fmt"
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
	assert.Contains(t, frankfurtTokens, "voter_constraints = '{+region=aws-eu-central-1: 2, +region=aws-eu-west-1: 2, +region=aws-eu-west-2: 1}'")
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

func TestSuperFollowerPlacementCounts(t *testing.T) {
	t.Parallel()
	// Uneven super regions: four in the EU, three in the US.
	regions := []cockroachRegion{
		{"E", "eu-c"}, {"K", "eu-w2"}, {"D", "eu-w1"}, {"P", "eu-s"},
		{"N", "us-e1"}, {"H", "us-e2"}, {"W", "us-w2"},
	}
	supers := map[string]string{"E": "eu", "K": "eu", "D": "eu", "P": "eu", "N": "us", "H": "us", "W": "us"}
	stmts := superFollowerPlacement(regions, supers)
	require.Len(t, stmts, 7*len(cockroachFollowerReadTables))
	for _, s := range stmts {
		var replicas, voters int
		_, rest, _ := strings.Cut(s, "num_replicas = ")
		_, err := fmt.Sscanf(rest, "%d, num_voters = %d", &replicas, &voters)
		require.NoError(t, err, s)
		assert.Equal(t, 5, voters, s)
		assert.Equal(t, voters, sumCounts(t, between(s, "voter_constraints = '{", "}'")), s)
		assert.Equal(t, replicas, sumCounts(t, between(s, " constraints = '{", "}'")), s)
	}
}

func TestSuperFollowerPlacementSkipsSmallSuperRegion(t *testing.T) {
	t.Parallel()
	// Two regions cannot survive a region failure: left as CockroachDB
	// placed them, never three voters at home.
	regions := []cockroachRegion{{"E", "eu-c"}, {"K", "eu-w2"}, {"N", "us-e1"}, {"H", "us-e2"}, {"W", "us-w2"}}
	supers := map[string]string{"E": "eu", "K": "eu", "N": "us", "H": "us", "W": "us"}
	for _, s := range superFollowerPlacement(regions, supers) {
		assert.NotContains(t, s, `PARTITION "eu-`, s)
	}
}

func between(s, from, to string) string {
	_, rest, _ := strings.Cut(s, from)
	out, _, _ := strings.Cut(rest, to)
	return out
}

func sumCounts(t *testing.T, spec string) int {
	t.Helper()
	total := 0
	for _, part := range strings.Split(spec, ", ") {
		_, n, ok := strings.Cut(part, ": ")
		require.True(t, ok, part)
		var v int
		_, err := fmt.Sscanf(n, "%d", &v)
		require.NoError(t, err)
		total += v
	}
	return total
}

func TestFollowerPlacementMatches(t *testing.T) {
	t.Parallel()
	regions := []cockroachRegion{
		{"E", "aws-eu-central-1"}, {"K", "aws-eu-west-2"}, {"D", "aws-eu-west-1"},
		{"N", "aws-us-east-1"}, {"H", "aws-us-east-2"}, {"W", "aws-us-west-2"},
	}
	supers := map[string]string{"E": "eu", "K": "eu", "D": "eu", "N": "us", "H": "us", "W": "us"}
	var f followerPlacement
	for _, p := range superFollowerPlacements(regions, supers) {
		if p.home == "aws-us-east-1" && p.table == "tokens" {
			f = p
		}
	}
	require.Equal(t, "tokens", f.table)
	// As SHOW ZONE CONFIGURATION prints it, constraints in another order.
	placed := "ALTER PARTITION \"aws-us-east-1\" OF INDEX zitadel_nextgen.tokens@tokens_pkey CONFIGURE ZONE USING\n" +
		"\trange_min_bytes = 134217728,\n\trange_max_bytes = 536870912,\n\tgc.ttlseconds = 4500,\n" +
		"\tnum_replicas = 8,\n\tnum_voters = 5,\n" +
		"\tconstraints = '{+region=aws-eu-central-1: 1, +region=aws-eu-west-1: 1, +region=aws-eu-west-2: 1, +region=aws-us-east-1: 2, +region=aws-us-east-2: 2, +region=aws-us-west-2: 1}',\n" +
		"\tvoter_constraints = '{+region=aws-us-east-1: 2, +region=aws-us-east-2: 2, +region=aws-us-west-2: 1}',\n" +
		"\tlease_preferences = '[[+region=aws-us-east-1]]'"
	assert.True(t, f.matches(placed))
	// What CockroachDB sets after a super region change: no copies.
	reset := "ALTER PARTITION \"aws-us-east-1\" OF INDEX zitadel_nextgen.tokens@tokens_pkey CONFIGURE ZONE USING\n" +
		"\trange_min_bytes = 134217728,\n\trange_max_bytes = 536870912,\n\tgc.ttlseconds = 4500,\n" +
		"\tnum_replicas = 5,\n\tnum_voters = 5,\n" +
		"\tconstraints = '{+region=aws-us-east-1: 2, +region=aws-us-east-2: 2, +region=aws-us-west-2: 1}',\n" +
		"\tvoter_constraints = '{+region=aws-us-east-1: 2}',\n" +
		"\tlease_preferences = '[[+region=aws-us-east-1]]'"
	assert.False(t, f.matches(reset))
	assert.False(t, f.matches(""))
}
