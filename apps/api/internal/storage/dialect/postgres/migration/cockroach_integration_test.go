//go:build cockroach_integration

package migration

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The regions of a local test cluster started like the Cloud one: nine
// regions, three super regions (see cockroach/sql/README.md).
const (
	testCockroachRegions = "E=aws-eu-central-1,D=aws-eu-west-1,K=aws-eu-west-2,N=aws-us-east-1,H=aws-us-east-2,W=aws-us-west-2,A=aws-ap-southeast-1,J=aws-ap-southeast-3,M=aws-ap-south-1"
	testCockroachSupers  = "eu=E+K+D,us=N+H+W,ap=A+J+M"
)

// freshCockroachDatabase creates an empty database on the cluster
// COCKROACH_TEST_DSN names and returns a pool on it.
func freshCockroachDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("COCKROACH_TEST_DSN")
	if dsn == "" {
		t.Skip("COCKROACH_TEST_DSN names no cluster")
	}
	admin, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	name := fmt.Sprintf("migrate_test_%d", time.Now().UnixNano())
	_, err = admin.ExecContext(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE IF EXISTS " + name + " CASCADE") })
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	u.Path = "/" + name
	db, err := sql.Open("pgx", u.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// A fresh database gets the clean baseline in one go, the goose versions it
// stands for, and every table where the baseline places it; a second run
// changes nothing.
func TestCockroachCleanBaseline(t *testing.T) {
	t.Setenv(cockroachRegionsEnv, testCockroachRegions)
	t.Setenv("ZITADEL_CRDB_SUPER_REGIONS", testCockroachSupers)
	t.Setenv(cockroachRehomeEnv, "")
	db := freshCockroachDatabase(t)

	start := time.Now()
	require.NoError(t, Migrate(t.Context(), db))
	t.Logf("fresh migrate took %s", time.Since(start))

	var newest int64
	require.NoError(t, db.QueryRow("SELECT max(version_id) FROM "+SchemaName+".goose_db_version").Scan(&newest))
	assert.Equal(t, cockroachBaselineVersion, newest)

	// One catalog read instead of a SHOW CREATE TABLE per table: on a local
	// nine-node cluster each SHOW CREATE TABLE takes 15-25 s.
	creates := map[string]string{}
	rows, err := db.Query("SELECT descriptor_name, create_statement FROM crdb_internal.create_statements WHERE database_name = current_database() AND schema_name = $1", SchemaName)
	require.NoError(t, err)
	for rows.Next() {
		var name, create string
		require.NoError(t, rows.Scan(&name, &create))
		creates[name] = create
	}
	require.NoError(t, rows.Err())
	for table, want := range map[string]string{
		"releases":               "LOCALITY REGIONAL BY ROW AS home_region",
		"deployments":            "LOCALITY REGIONAL BY ROW AS home_region",
		"policies":               "LOCALITY REGIONAL BY ROW AS home_region",
		"resource_scope_index":   "LOCALITY REGIONAL BY ROW AS home_region",
		"authz_assignments":      "LOCALITY GLOBAL",
		"authz_membership_edges": "LOCALITY GLOBAL",
		"projects":               "LOCALITY GLOBAL",
		"claim_challenges":       "PRIMARY KEY (project_id ASC, id ASC)",
		"invitations":            "skip_unique_checks=true",
	} {
		assert.Contains(t, creates[table], want, table)
	}

	start = time.Now()
	require.NoError(t, Migrate(t.Context(), db))
	t.Logf("second migrate took %s", time.Since(start))
}

// A deploy whose regions differ from the database's fails before it
// changes anything.
func TestCockroachRegionChangeRefused(t *testing.T) {
	t.Setenv(cockroachRegionsEnv, testCockroachRegions)
	t.Setenv("ZITADEL_CRDB_SUPER_REGIONS", testCockroachSupers)
	t.Setenv(cockroachRehomeEnv, "")
	db := freshCockroachDatabase(t)
	require.NoError(t, Migrate(t.Context(), db))

	six := strings.Join(strings.Split(testCockroachRegions, ",")[:6], ",")
	t.Setenv(cockroachRegionsEnv, six)
	t.Setenv("ZITADEL_CRDB_SUPER_REGIONS", "eu=E+K+D,us=N+H+W")
	err := Migrate(t.Context(), db)
	require.Error(t, err)
	t.Logf("refused: %v", err)
	var regions int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM [SHOW REGIONS FROM DATABASE]").Scan(&regions))
	assert.Equal(t, 9, regions)
}
