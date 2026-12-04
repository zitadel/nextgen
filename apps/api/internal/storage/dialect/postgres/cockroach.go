package postgres

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zitadel/nextgen/internal/storage/database"
)

// cockroach is set when the connected database is CockroachDB (POC). The
// dialect stays the Postgres one; the few statements that rely on
// Postgres-only features pick a CockroachDB variant when it is set. A process
// talks to one database, so a package-level flag is enough for the POC.
var cockroach atomic.Bool

// detectCockroach reads the crdb_version parameter CockroachDB reports at
// connection startup, so detection costs Postgres no round trip and keeps
// Connect lazy. On CockroachDB it turns generic plans off and looks for
// [uniqueClaimsTable] until it finds it. It then runs next.
func detectCockroach(next func(context.Context, *pgx.Conn) error) func(context.Context, *pgx.Conn) error {
	return func(ctx context.Context, conn *pgx.Conn) error {
		if conn.PgConn().ParameterStatus("crdb_version") != "" {
			cockroach.Store(true)
			// A generic plan is made without the placeholder values, so it
			// cannot compute the home region from an id and reads every
			// region, at the round trip to the farthest one. Under the
			// default (auto) a statement switches to it after five runs.
			// A transaction left open (a function frozen mid-request) keeps
			// its schema lease and stalls every schema change on its tables;
			// the timeout ends it.
			// New tables are schema-locked by default, and every later change
			// to one has to unlock it first. On the Cloud cluster that unlock
			// waited over half an hour for every SQL node to take the new table
			// version. The lock only speeds up changefeeds, which nextgen does
			// not use. This covers the baseline and goose migrations, which
			// run on this pool.
			for _, set := range []string{
				"SET plan_cache_mode = force_custom_plan",
				"SET idle_in_transaction_session_timeout = '30s'",
				"SET create_table_with_schema_locked = off",
			} {
				if _, err := conn.Exec(ctx, set); err != nil {
					return err
				}
			}
			if !uniqueClaims.Load() {
				var exists bool
				if err := conn.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", uniqueClaimsTable).Scan(&exists); err != nil {
					return err
				}
				uniqueClaims.Store(exists)
			}
		}
		return next(ctx, conn)
	}
}

// uniqueClaimsTable holds every unique attribute value, hashed, with its
// user (CockroachDB POC, migration/cockroach/place_ids.py). It is GLOBAL:
// every region reads it locally, so finding a user by a unique value needs
// no search across regions, and its primary key enforces uniqueness in place
// of the regional unique index on user_attributes. A trigger keeps it.
const uniqueClaimsTable = "zitadel_nextgen.unique_attribute_claims"

// uniqueClaims is set once a connection saw [uniqueClaimsTable]. Only a
// found table is remembered: a database migrated later is checked again.
var uniqueClaims atomic.Bool

// uniqueLookupTable is where a lookup by unique attribute value reads: the
// claims table where there is one, else user_attributes. Both have the
// columns project_id, user_id, key, value_hash and unique_team_id.
func uniqueLookupTable() string {
	if uniqueClaims.Load() {
		return uniqueClaimsTable
	}
	return userAttributesTable
}

// CockroachGateway returns the CockroachDB region that p's connections are
// served by, and the region code new IDs carry. Both are empty off
// CockroachDB.
func CockroachGateway(ctx context.Context, p database.Pool) (gateway, idCode string, err error) {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return "", "", nil
	}
	if err := pp.pool.QueryRow(ctx, "SELECT gateway_region()").Scan(&gateway); err != nil {
		return "", "", err
	}
	return gateway, managedIDs.Region(), nil
}

// CockroachRowRegion returns the region a regional table placed the row
// with this id in (CockroachDB POC probe). Only users and sessions.
func CockroachRowRegion(ctx context.Context, p database.Pool, table, id string) (string, error) {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return "", errors.New("not CockroachDB")
	}
	if table != "users" && table != "sessions" {
		return "", fmt.Errorf("no region read for %s", table)
	}
	var region string
	err := pp.pool.QueryRow(ctx, "SELECT home_region::STRING FROM zitadel_nextgen."+table+" WHERE id = $1", id).Scan(&region)
	return region, err
}

// IsCockroach reports whether the connected database is CockroachDB.
func IsCockroach() bool { return cockroach.Load() }

// pick returns the CockroachDB variant of a statement when connected to it.
func pick(postgres, cockroachStmt string) string {
	if cockroach.Load() {
		return cockroachStmt
	}
	return postgres
}

// pickRegional returns the variant of a statement for the regional
// CockroachDB schema (place_ids.py), which [uniqueClaimsTable] marks.
func pickRegional(postgres, regionalStmt string) string {
	if uniqueClaims.Load() {
		return regionalStmt
	}
	return postgres
}

// cockroachMaxAttempts bounds how often a transaction is re-run after a
// serialization failure.
const cockroachMaxAttempts = 10

// retryCockroach re-runs fn while it fails with SQLSTATE 40001. CockroachDB
// runs every transaction SERIALIZABLE and, where Postgres would make the later
// writer wait and then see the winner's row, aborts one of them and expects
// the client to retry. Callbacks are already re-runnable for Spanner aborts.
func retryCockroach(ctx context.Context, fn func() error) error {
	for attempt := 1; ; attempt++ {
		err := fn()
		if err == nil || attempt == cockroachMaxAttempts || !isSerializationFailure(err) {
			return err
		}
		backoff := time.Duration(attempt*attempt)*5*time.Millisecond + time.Duration(rand.Int64N(int64(5*time.Millisecond)))
		select {
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		case <-time.After(backoff):
		}
	}
}

func isSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}
