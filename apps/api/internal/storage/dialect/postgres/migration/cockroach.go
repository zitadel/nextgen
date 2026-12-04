package migration

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"
)

// CockroachDB POC support.
//
// CockroachDB speaks the Postgres wire protocol, so the Postgres dialect is
// reused. Two things differ at migration time:
//
//   - Replaying the goose history fails on Postgres-only DDL that later
//     migrations undo (declarative hash partitioning, ALTER TABLE ONLY on a
//     partitioned parent, dropping a primary-key column). Instead a fresh
//     CockroachDB database gets one baseline: the final schema, dumped from a
//     migrated Postgres and transformed by cockroach/transform.py. Every goose
//     version is then recorded as applied, so later migrations run normally.
//   - CockroachDB has no advisory locks, so the migration lock is a lease row.

//go:embed cockroach/baseline.sql
var cockroachBaseline string

// cockroachRegionalBaseline is the same schema placed across regions: each
// user's rows live in the region the code in their IDs names, configuration
// is GLOBAL (cockroach/place_ids.py). Its region names are placeholders,
// @<code>@, which [regionalBaseline] fills in.
//
//go:embed cockroach/baseline_regional.sql
var cockroachRegionalBaseline string

// cockroachRegionsEnv lists the database's regions with the code IDs carry
// for each, primary region first: "E=aws-eu-central-1,N=aws-us-east-1". When
// set, the migration makes the database multi-region and applies
// [cockroachRegionalBaseline]; a schema made without it is dropped and made
// again (POC only: there is nothing to keep).
const cockroachRegionsEnv = "ZITADEL_CRDB_REGIONS"

// regionalCodes are the codes baseline_regional.sql has placeholders for.
var regionalCodes = []string{"E", "N", "W", "A"}

type cockroachRegion struct{ code, name string }

func parseCockroachRegions(spec string) ([]cockroachRegion, error) {
	var regions []cockroachRegion
	for _, pair := range strings.Split(spec, ",") {
		code, name, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || code == "" || name == "" || strings.ContainsAny(name, `"'`) {
			return nil, fmt.Errorf("%s: %q is not code=region", cockroachRegionsEnv, pair)
		}
		if !slices.Contains(regionalCodes, code) {
			return nil, fmt.Errorf("%s: code %q is none of %v", cockroachRegionsEnv, code, regionalCodes)
		}
		regions = append(regions, cockroachRegion{code, name})
	}
	return regions, nil
}

// regionalBaseline fills the region placeholders of the regional baseline. A
// code the deployment has no region for maps to the primary region.
func regionalBaseline(regions []cockroachRegion) string {
	names := map[string]string{}
	for _, r := range regions {
		names[r.code] = r.name
	}
	var pairs []string
	for _, code := range regionalCodes {
		name, ok := names[code]
		if !ok {
			name = regions[0].name
		}
		pairs = append(pairs, "@"+code+"@", name)
	}
	return strings.NewReplacer(pairs...).Replace(cockroachRegionalBaseline)
}

// ensureCockroachRegions makes the current database multi-region with the
// given regions, the first one primary. Region changes cannot run in a
// transaction.
func ensureCockroachRegions(ctx context.Context, conn *sql.Conn, regions []cockroachRegion) error {
	var dbName string
	if err := conn.QueryRowContext(ctx, "SELECT current_database()").Scan(&dbName); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT region, \"primary\" FROM [SHOW REGIONS FROM DATABASE]")
	if err != nil {
		return fmt.Errorf("show database regions: %w", err)
	}
	have := map[string]bool{}
	primary := ""
	for rows.Next() {
		var region string
		var isPrimary bool
		if err := rows.Scan(&region, &isPrimary); err != nil {
			_ = rows.Close()
			return err
		}
		have[region] = true
		if isPrimary {
			primary = region
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	db := `"` + strings.ReplaceAll(dbName, `"`, `""`) + `"`
	if primary != regions[0].name {
		if _, err := conn.ExecContext(ctx, "ALTER DATABASE "+db+` SET PRIMARY REGION "`+regions[0].name+`"`); err != nil {
			return fmt.Errorf("set primary region %s: %w", regions[0].name, err)
		}
	}
	for _, r := range regions[1:] {
		if have[r.name] {
			continue
		}
		if _, err := conn.ExecContext(ctx, "ALTER DATABASE "+db+` ADD REGION IF NOT EXISTS "`+r.name+`"`); err != nil {
			return fmt.Errorf("add region %s: %w", r.name, err)
		}
	}
	// Restricted placement keeps every replica of a regional row in its
	// home region; by default each region also holds a non-voting copy.
	// Setting it again is a no-op (crdb_internal, where it could be read,
	// is closed on CockroachDB Cloud).
	if _, err := conn.ExecContext(ctx, "SET enable_multiregion_placement_policy = on"); err != nil {
		return fmt.Errorf("enable placement policy: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "ALTER DATABASE "+db+" PLACEMENT RESTRICTED"); err != nil {
		return fmt.Errorf("restrict placement: %w", err)
	}
	return nil
}

// cockroachBaselineTable records the hash of the regional baseline a
// database was made from, beside the lock table, so that a changed placement
// replaces the schema (POC only).
const cockroachBaselineTable = "public.zitadel_nextgen_baseline"

func baselineHash(baseline string) string {
	sum := sha256.Sum256([]byte(baseline))
	return hex.EncodeToString(sum[:])
}

// isCurrentRegionalSchema reports whether the schema was made from baseline.
func isCurrentRegionalSchema(ctx context.Context, conn *sql.Conn, baseline string) (bool, error) {
	if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+cockroachBaselineTable+" (id INT8 PRIMARY KEY, hash STRING NOT NULL)"); err != nil {
		return false, err
	}
	var hash string
	err := conn.QueryRowContext(ctx, "SELECT hash FROM "+cockroachBaselineTable+" WHERE id = 1").Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return hash == baselineHash(baseline), nil
}

func recordRegionalBaseline(ctx context.Context, conn *sql.Conn, baseline string) error {
	if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+cockroachBaselineTable+" (id INT8 PRIMARY KEY, hash STRING NOT NULL)"); err != nil {
		return err
	}
	_, err := conn.ExecContext(ctx, "UPSERT INTO "+cockroachBaselineTable+" (id, hash) VALUES (1, $1)", baselineHash(baseline))
	return err
}

// IsCockroach reports whether db is a CockroachDB cluster.
func IsCockroach(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (bool, error) {
	var v string
	if err := db.QueryRowContext(ctx, "SELECT version()").Scan(&v); err != nil {
		return false, err
	}
	return strings.Contains(v, "CockroachDB"), nil
}

func migrateCockroach(ctx context.Context, db *sql.DB) (err error) {
	if err := ensureCockroachLockTable(ctx, db); err != nil {
		return err
	}
	locker := cockroachSessionLocker{}

	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := locker.SessionLock(ctx, conn); err != nil {
		return err
	}
	stopRenewing := renewCockroachLock(ctx, db)
	baselineErr := applyCockroachBaseline(ctx, db, conn)
	stopRenewing()
	unlockErr := locker.SessionUnlock(context.WithoutCancel(ctx), conn)
	if err := errors.Join(baselineErr, unlockErr); err != nil {
		return err
	}

	p, err := newProvider(db, locker)
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

func applyCockroachBaseline(ctx context.Context, db *sql.DB, conn *sql.Conn) error {
	baseline := cockroachBaseline
	regional := false
	if spec := os.Getenv(cockroachRegionsEnv); spec != "" {
		regions, err := parseCockroachRegions(spec)
		if err != nil {
			return err
		}
		if err := ensureCockroachRegions(ctx, conn, regions); err != nil {
			return err
		}
		baseline, regional = regionalBaseline(regions), true
	}

	var exists bool
	if err := conn.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = $1 AND tablename = 'goose_db_version')`,
		SchemaName,
	).Scan(&exists); err != nil {
		return fmt.Errorf("check goose version table: %w", err)
	}
	if exists {
		var versions int
		if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM "+SchemaName+".goose_db_version").Scan(&versions); err != nil {
			return fmt.Errorf("count goose versions: %w", err)
		}
		placed := true
		var err error
		if versions > 0 && regional {
			if placed, err = isCurrentRegionalSchema(ctx, conn, baseline); err != nil {
				return fmt.Errorf("check schema placement: %w", err)
			}
		}
		if versions > 0 && placed {
			if regional {
				return applyCockroachRegionalSteps(ctx, conn, false)
			}
			return nil
		}
		// A baseline that never recorded its versions did not finish, and a
		// schema made from another baseline than the regional one asked for
		// is replaced: start over. Nothing but an unfinished baseline leaves
		// the table empty.
		if _, err := conn.ExecContext(ctx, "DROP SCHEMA "+SchemaName+" CASCADE"); err != nil {
			return fmt.Errorf("drop cockroach baseline: %w", err)
		}
	}

	// One transaction: tables created in it need no schema-change jobs, which
	// on a multi-region cluster take seconds each (40 s instead of 11 min for
	// the baseline on a simulated 3-region cluster). CREATE TRIGGER needs the
	// declarative schema changer, which does not run inside such a
	// transaction, so triggers follow the commit.
	var body, triggers []string
	for _, stmt := range splitSQL(baseline) {
		if strings.HasPrefix(stmt, "CREATE TRIGGER") {
			triggers = append(triggers, stmt)
			continue
		}
		body = append(body, stmt)
	}
	if _, err := conn.ExecContext(ctx, "SET autocommit_before_ddl = false"); err != nil {
		return err
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "RESET autocommit_before_ddl") }()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+SchemaName); err != nil {
		_ = tx.Rollback()
		return err
	}
	for i, stmt := range body {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("cockroach baseline statement %d: %w\n%s", i+1, err, stmt)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit cockroach baseline: %w", err)
	}
	for _, stmt := range triggers {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("cockroach baseline trigger: %w\n%s", err, stmt)
		}
	}

	p, err := newProvider(db, cockroachSessionLocker{})
	if err != nil {
		return err
	}
	insert := "INSERT INTO " + SchemaName + ".goose_db_version (version_id, is_applied) VALUES ($1, true)"
	if _, err := conn.ExecContext(ctx, insert, 0); err != nil {
		return fmt.Errorf("record goose version 0: %w", err)
	}
	for _, src := range p.ListSources() {
		if _, err := conn.ExecContext(ctx, insert, src.Version); err != nil {
			return fmt.Errorf("record goose version %d: %w", src.Version, err)
		}
	}
	if regional {
		if err := recordRegionalBaseline(ctx, conn, baseline); err != nil {
			return err
		}
		return applyCockroachRegionalSteps(ctx, conn, true)
	}
	return nil
}

// cockroachRegionalSteps change a regional schema in place after its
// baseline. Changing baseline_regional.sql changes its hash, which replaces
// the schema and every row in it; a step keeps the data. Each step runs once
// per schema, on a fresh baseline as on an existing one. New tables are
// schema-locked, which refuses a locality change, so a step unlocks the
// table first; it stays unlocked (the lock only speeds up changefeeds) so a
// step pays one schema change fewer, each waiting for every connection to
// drop the old version.
var cockroachRegionalSteps = []struct {
	name  string
	stmts []string
}{
	// Authorization is read on every request by columns that do not hold the
	// row's region: a team's assignments, a project's tuplesets, the edges
	// into a team. Regional rows made each check read every region, at the
	// round trip to the farthest one, several times over. GLOBAL rows are
	// read locally in every region; grants and memberships are written
	// rarely and wait out the commit (about half a second). They link user
	// ids to teams and grants, so they are personal data copied to every
	// region: a residency-strict project needs them regional (POC only).
	{"global authz_assignments", []string{
		"ALTER TABLE " + SchemaName + ".authz_assignments SET (schema_locked = false)",
		"ALTER TABLE " + SchemaName + ".authz_assignments SET LOCALITY GLOBAL",
	}},
	{"global authz_membership_edges", []string{
		"ALTER TABLE " + SchemaName + ".authz_membership_edges SET (schema_locked = false)",
		"ALTER TABLE " + SchemaName + ".authz_membership_edges SET LOCALITY GLOBAL",
	}},
	// resource_scope_index first went GLOBAL with them, but every new
	// session and user writes a row there, and a GLOBAL write waits out the
	// commit (create session went from 0.2 s to 0.6 s). Its reads name the
	// resource, whose id holds the region, so it stays regional; this step
	// takes back the GLOBAL step a preview already ran, and changes nothing
	// on a fresh baseline.
	{"regional resource_scope_index", []string{
		"ALTER TABLE " + SchemaName + ".resource_scope_index SET (schema_locked = false)",
		"ALTER TABLE " + SchemaName + ".resource_scope_index SET LOCALITY REGIONAL BY ROW AS home_region",
	}},
}

// cockroachStepTimeout bounds one statement of a regional step.
const cockroachStepTimeout = 5 * time.Minute

const cockroachStepsTable = "public.zitadel_nextgen_regional_steps"

// applyCockroachRegionalSteps runs the steps the schema has not seen. fresh
// says the baseline was just applied, so steps recorded for a schema it
// replaced run again.
func applyCockroachRegionalSteps(ctx context.Context, conn *sql.Conn, fresh bool) error {
	if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+cockroachStepsTable+" (name STRING PRIMARY KEY)"); err != nil {
		return fmt.Errorf("create regional steps table: %w", err)
	}
	if fresh {
		if _, err := conn.ExecContext(ctx, "DELETE FROM "+cockroachStepsTable+" WHERE true"); err != nil {
			return fmt.Errorf("reset regional steps: %w", err)
		}
	}
	for _, step := range cockroachRegionalSteps {
		var done bool
		if err := conn.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+cockroachStepsTable+" WHERE name = $1)", step.name).Scan(&done); err != nil {
			return fmt.Errorf("check regional step %q: %w", step.name, err)
		}
		if done {
			continue
		}
		// The time is logged per statement: a schema change waits for every
		// connection to drop the old table version, which a round trip to the
		// primary does not explain.
		for _, stmt := range step.stmts {
			// On the Cloud cluster an unlock from the build once sat in an
			// open transaction for 38 minutes while the same change from a
			// console session took 200 ms. Fail the build instead of
			// hanging it: the step is not recorded and runs again next time.
			start := time.Now()
			stmtCtx, cancel := context.WithTimeout(ctx, cockroachStepTimeout)
			_, err := conn.ExecContext(stmtCtx, stmt)
			cancel()
			if err != nil {
				return fmt.Errorf("regional step %q after %s: %w", step.name, time.Since(start).Round(time.Second), err)
			}
			slog.InfoContext(ctx, "cockroach regional step", "step", step.name, "statement", stmt, "duration", time.Since(start))
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO "+cockroachStepsTable+" (name) VALUES ($1)", step.name); err != nil {
			return fmt.Errorf("record regional step %q: %w", step.name, err)
		}
	}
	return nil
}

// splitSQL splits a pg_dump style script into statements. Statements end with
// a line ending in ';'. Dollar-quoted bodies may contain ';' and are kept whole.
func splitSQL(script string) []string {
	var (
		stmts    []string
		buf      []string
		inDollar bool
	)
	for _, line := range strings.Split(script, "\n") {
		if !inDollar && strings.HasPrefix(line, "--") {
			continue
		}
		buf = append(buf, line)
		if strings.Count(line, "$$")%2 == 1 {
			inDollar = !inDollar
		}
		if !inDollar && strings.HasSuffix(strings.TrimRight(line, " \t"), ";") {
			if s := strings.TrimSpace(strings.Join(buf, "\n")); s != "" {
				stmts = append(stmts, s)
			}
			buf = buf[:0]
		}
	}
	return stmts
}

// cockroachLockTable lives outside the nextgen schema, so that restarting an
// unfinished baseline can drop the schema while holding the lock.
const cockroachLockTable = "public.zitadel_nextgen_migration_lock"

// cockroachLockLease bounds how long a crashed migrator blocks the next one.
const cockroachLockLease = 10 * time.Minute

func ensureCockroachLockTable(ctx context.Context, db *sql.DB) error {
	var err error
	// Concurrent first runs can conflict on the schema change; retry briefly.
	for attempt := 0; attempt < 5; attempt++ {
		_, err = db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+cockroachLockTable+
			" (id INT8 PRIMARY KEY, locked_at TIMESTAMPTZ NOT NULL)")
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 200 * time.Millisecond):
		}
	}
	return fmt.Errorf("create cockroach migration lock table: %w", err)
}

// cockroachSessionLocker is a lease row standing in for pg_try_advisory_lock.
type cockroachSessionLocker struct{}

func (cockroachSessionLocker) SessionLock(ctx context.Context, conn *sql.Conn) error {
	retry := time.NewTicker(200 * time.Millisecond)
	defer retry.Stop()
	for {
		res, err := conn.ExecContext(ctx,
			"INSERT INTO "+cockroachLockTable+" (id, locked_at) VALUES ($1, now()) "+
				"ON CONFLICT (id) DO UPDATE SET locked_at = now() "+
				"WHERE zitadel_nextgen_migration_lock.locked_at < now() - $2::INTERVAL",
			migrationLockID, cockroachLockLease.String())
		if err != nil {
			return fmt.Errorf("acquire cockroach migration lock: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("acquire cockroach migration lock: %w", ctx.Err())
		case <-retry.C:
		}
	}
}

// renewCockroachLock keeps the lease row fresh until the returned func is
// called. A schema change on a multi-region cluster can run longer than the
// lease, and a second migrator would then take the lock and change the same
// tables. It writes on another connection: the locked one is busy with the
// schema change.
func renewCockroachLock(ctx context.Context, db *sql.DB) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(cockroachLockLease / 4)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if _, err := db.ExecContext(ctx, "UPDATE "+cockroachLockTable+" SET locked_at = now() WHERE id = $1", migrationLockID); err != nil && ctx.Err() == nil {
					slog.WarnContext(ctx, "renew cockroach migration lock", "error", err)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (cockroachSessionLocker) SessionUnlock(ctx context.Context, conn *sql.Conn) error {
	_, err := conn.ExecContext(ctx, "DELETE FROM "+cockroachLockTable+" WHERE id = $1", migrationLockID)
	if err != nil {
		return fmt.Errorf("release cockroach migration lock: %w", err)
	}
	return nil
}
