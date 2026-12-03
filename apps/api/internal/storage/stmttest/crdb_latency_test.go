//go:build postgres_integration && crdb_bench

package stmttest

// CockroachDB POC: latency of the sign-in path from each region's gateway.
//
//	CRDB_BENCH_DSNS='eu=postgres://root@localhost:26306/zitadel?sslmode=disable,us=postgres://root@localhost:26300/zitadel?sslmode=disable' \
//	ZITADEL_TEST_POSTGRES_URL=<the eu DSN> \
//	go test -tags 'postgres_integration crdb_bench' -run TestCockroachLatency -v ./internal/storage/stmttest/
//
// Each gateway creates users and sessions in a project of its own and reads
// them back. With CRDB_BENCH_PIN set to a region, a second project pins its
// data there (projects.data_region, see migration/cockroach/regional.sql) and
// the run reports where its rows landed.
//
// With CRDB_BENCH_ID_REGIONS ("eu=E,us=N"), each gateway mints IDs with the
// region code of its name (see migration/cockroach/place_ids.py), as a server
// in that region would.

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	v2postgres "github.com/zitadel/nextgen/internal/storage/dialect/postgres"
)

const benchRounds = 25

func TestCockroachLatency(t *testing.T) {
	spec := os.Getenv("CRDB_BENCH_DSNS")
	if spec == "" {
		t.Skip("CRDB_BENCH_DSNS not set")
	}
	pin := os.Getenv("CRDB_BENCH_PIN")
	idRegions := map[string]string{}
	if spec := os.Getenv("CRDB_BENCH_ID_REGIONS"); spec != "" {
		for _, pair := range strings.Split(spec, ",") {
			name, code, ok := strings.Cut(pair, "=")
			require.True(t, ok, "CRDB_BENCH_ID_REGIONS entries are name=code")
			idRegions[name] = code
		}
	}
	defer func() { require.NoError(t, v2postgres.SetIDRegion("")) }()
	for _, pair := range strings.Split(spec, ",") {
		name, dsn, ok := strings.Cut(pair, "=")
		require.True(t, ok, "CRDB_BENCH_DSNS entries are name=dsn")
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			require.NoError(t, v2postgres.SetIDRegion(idRegions[name]))
			d, err := v2postgres.DecodeConfig(dsn)
			require.NoError(t, err)
			pool, err := d.Connect(ctx)
			require.NoError(t, err)
			defer pool.Close(context.Background())
			stmts := pool.(service.Pool).Statements()
			raw, err := pgxpool.New(ctx, dsn)
			require.NoError(t, err)
			defer raw.Close()

			var gateway string
			require.NoError(t, raw.QueryRow(ctx, "SELECT gateway_region()").Scan(&gateway))

			benchProject(t, stmts, raw, name+" (gateway "+gateway+", follows the user)", "")
			if pin != "" {
				benchProject(t, stmts, raw, name+" (gateway "+gateway+", pinned to "+pin+")", pin)
			}
		})
	}
}

func benchProject(t *testing.T, stmts service.AllStatements, raw *pgxpool.Pool, label, pin string) {
	ctx := t.Context()
	projectID, schemaURL := ensureUserTestProject(t, stmts)
	if pin != "" {
		_, err := raw.Exec(ctx, "UPDATE zitadel_nextgen.projects SET data_region = $1 WHERE id = $2", pin, projectID)
		require.NoError(t, err)
	}
	// Warm the pool and the plan cache.
	warm := newTestUser(t, projectID, schemaURL, "", "warm@example.com", "warm")
	require.NoError(t, stmts.CreateUser(ctx, warm))

	timings := map[string][]time.Duration{}
	measure := func(op string, fn func() error) {
		start := time.Now()
		require.NoError(t, fn(), op)
		timings[op] = append(timings[op], time.Since(start))
	}
	for i := range benchRounds {
		user := newTestUser(t, projectID, schemaURL, "", fmt.Sprintf("u%d@example.com", i), "bench")
		measure("create user", func() error { return stmts.CreateUser(ctx, user) })
		measure("find by email", func() error {
			_, err := stmts.GetUser(ctx, database.And(
				database.Equal(database.Col(domain.UserFieldProjectID), projectID),
				database.Or(database.Equal(database.Col(domain.UserFieldSchemaURL), schemaURL)),
			), service.UserQueryOptions{
				Attributes:           []domain.Attribute{{Key: "email", Value: fmt.Sprintf("u%d@example.com", i)}},
				UniqueAttributesOnly: true,
			})
			return err
		})
		measure("get user", func() error {
			_, err := stmts.GetUser(ctx, database.And(
				database.Equal(database.Col(domain.UserFieldProjectID), projectID),
				database.Equal(database.Col(domain.UserFieldID), user.ID),
			), service.UserQueryOptions{})
			return err
		})
		session, err := domain.NewSession(projectID, nil)
		require.NoError(t, err)
		measure("create session", func() error { return stmts.CreateSession(ctx, session) })
		measure("get session", func() error {
			_, err := stmts.GetSessionByID(ctx, projectID, session.ID)
			return err
		})
		measure("get project", func() error {
			_, err := stmts.GetProjectByID(ctx, projectID)
			return err
		})
	}

	t.Logf("%s", label)
	for _, op := range []string{"get project", "create user", "find by email", "get user", "create session", "get session"} {
		d := slices.Clone(timings[op])
		slices.Sort(d)
		t.Logf("  %-15s p50 %6.1f ms  p95 %6.1f ms", op, ms(d[len(d)/2]), ms(d[len(d)*95/100]))
	}

	rows, err := raw.Query(ctx, `SELECT 'users', home_region::STRING, count(*) FROM zitadel_nextgen.users WHERE project_id = $1 GROUP BY 2
		UNION ALL SELECT 'user_attributes', home_region::STRING, count(*) FROM zitadel_nextgen.user_attributes WHERE project_id = $1 GROUP BY 2
		UNION ALL SELECT 'sessions', home_region::STRING, count(*) FROM zitadel_nextgen.sessions WHERE project_id = $1 GROUP BY 2`, projectID)
	if err != nil {
		t.Logf("  placement: not regional by row (%v)", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var table, region string
		var n int
		require.NoError(t, rows.Scan(&table, &region, &n))
		t.Logf("  placement: %-15s %-14s %d rows", table, region, n)
	}
	require.NoError(t, rows.Err())
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
