package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/region"
	"github.com/zitadel/nextgen/internal/storage/database"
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

func TestProjectHomeConjunct(t *testing.T) {
	t.Setenv(region.Env, "E=aws-eu-central-1,N=aws-us-east-1,A=aws-ap-southeast-1")
	region.Reload()
	t.Cleanup(region.Reload)
	wasRegional := uniqueClaims.Load()
	uniqueClaims.Store(true)
	t.Cleanup(func() { uniqueClaims.Store(wasRegional) })

	apProject, err := managedIDs.NewIn("proj", "A")
	require.NoError(t, err)
	byProject := database.And[domain.EventField](
		database.Equal(database.Col(domain.EventFieldProjectID), apProject),
		database.Equal(database.Col(domain.EventFieldEventType), "request.api"),
	)
	assert.Equal(t, []string{"home_region = 'aws-ap-southeast-1'"},
		projectHomeConjunct[domain.EventField](byProject, domain.EventFieldProjectID, ""))
	nested := database.And[domain.EventField](byProject, database.Equal(database.Col(domain.EventFieldEntityID), "x"))
	assert.Equal(t, []string{"s.home_region = 'aws-ap-southeast-1'"},
		projectHomeConjunct[domain.EventField](nested, domain.EventFieldProjectID, "s"))
	assert.Equal(t, []string{"home_region = 'aws-eu-central-1'"},
		projectHomeConjunct[domain.EventField](database.Equal(database.Col(domain.EventFieldProjectID), "proj_platform"), domain.EventFieldProjectID, ""),
		"a short id lives in E's region, as the schema computes it")

	assert.Nil(t, projectHomeConjunct[domain.EventField](database.Equal(database.Col(domain.EventFieldEventType), "x"), domain.EventFieldProjectID, ""), "no project")
	assert.Nil(t, projectHomeConjunct[domain.EventField](nil, domain.EventFieldProjectID, ""), "no filter")

	uniqueClaims.Store(false)
	assert.Nil(t, projectHomeConjunct[domain.EventField](byProject, domain.EventFieldProjectID, ""), "not the regional schema")
}

func TestScopeRegionOf(t *testing.T) {
	t.Setenv(region.Env, "E=aws-eu-central-1,N=aws-us-east-1,A=aws-ap-southeast-1")
	region.Reload()
	t.Cleanup(region.Reload)
	wasRegional := uniqueClaims.Load()
	uniqueClaims.Store(true)
	t.Cleanup(func() { uniqueClaims.Store(wasRegional) })

	apUser, err := managedIDs.NewIn("user", "A")
	require.NoError(t, err)
	assert.Equal(t, "aws-ap-southeast-1", scopeRegionOf(apUser), "a generated id names its project's region")
	for _, id := range []string{"user_platformadmin", "https://example.com/person.json", "person", ""} {
		assert.Empty(t, scopeRegionOf(id), "%q: an id the server did not mint is looked up everywhere", id)
	}

	uniqueClaims.Store(false)
	assert.Empty(t, scopeRegionOf(apUser), "not the regional schema")
}
