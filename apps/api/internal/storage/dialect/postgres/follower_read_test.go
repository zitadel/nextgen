package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/region"
)

func TestFollowerRead(t *testing.T) {
	t.Setenv(region.Env, "E=aws-eu-central-1,N=aws-us-east-1,A=aws-ap-southeast-1")
	region.Reload()
	t.Cleanup(region.Reload)
	before := managedIDs.Region()
	require.NoError(t, SetIDRegion("N"))
	t.Cleanup(func() { _ = SetIDRegion(before) })
	wasRegional := uniqueClaims.Load()
	uniqueClaims.Store(true)
	t.Cleanup(func() { uniqueClaims.Store(wasRegional) })

	// pgxpool connects lazily: nothing is dialed here.
	pool, err := pgxpool.New(t.Context(), "postgres://probe@127.0.0.1:1/none")
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	client := traced(pool)

	euID, err := managedIDs.NewIn("tok", "E")
	require.NoError(t, err)
	usID, err := managedIDs.NewIn("tok", "N")
	require.NoError(t, err)

	assert.True(t, followerRead(client, euID), "a row homed in another region")
	assert.False(t, followerRead(client, usID), "a row homed where the request is served")
	assert.True(t, followerRead(client, usID, euID), "any id homed elsewhere")
	assert.False(t, followerRead(client, ""), "no id")

	tx := traced(fakeExecutor{})
	assert.False(t, followerRead(tx, euID), "inside a transaction")

	uniqueClaims.Store(false)
	assert.False(t, followerRead(client, euID), "not the regional schema")
}

func TestAsOfFollowerRead(t *testing.T) {
	assert.Equal(t,
		"SELECT * FROM (SELECT EXISTS (SELECT 1)) AS follower_read AS OF SYSTEM TIME follower_read_timestamp()",
		asOfFollowerRead("SELECT EXISTS (SELECT 1)"))
}

// fakeExecutor stands in for a transaction: any executor that is not the pool.
type fakeExecutor struct{ queryExecutor }
