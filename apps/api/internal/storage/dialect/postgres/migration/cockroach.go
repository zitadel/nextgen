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
	"strconv"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/region"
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
// [cockroachRegionalBaseline]. A schema that exists is never dropped for it:
// one made for other regions is brought to these in place
// ([alignCockroachRegionColumns]), one made without regions fails the
// migration.
const cockroachRegionsEnv = "ZITADEL_CRDB_REGIONS"

// regionalCodes are the codes baseline_regional.sql has placeholders for.
var regionalCodes = region.Codes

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
	supers, err := region.ParseSuper(os.Getenv(region.SuperEnv))
	if err != nil {
		return err
	}
	if len(supers) == 0 {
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
	return ensureCockroachSuperRegions(ctx, conn, db, regions, supers)
}

// ensureCockroachSuperRegions groups the database's regions into super
// regions and makes it survive the loss of a region: a regional row's
// replicas stay in its home region's super region, spread over its regions,
// so the row stays writable from a sibling when its region is down. Survival
// of a region rejects restricted placement; super regions do the restricting.
func ensureCockroachSuperRegions(ctx context.Context, conn *sql.Conn, db string, regions []cockroachRegion, supers map[string]string) error {
	members := map[string][]string{}
	var order []string
	for _, r := range regions {
		name, ok := supers[r.code]
		if !ok {
			return fmt.Errorf("%s: region %s (%s) is in no super region", region.SuperEnv, r.code, r.name)
		}
		if _, seen := members[name]; !seen {
			order = append(order, name)
		}
		members[name] = append(members[name], `"`+r.name+`"`)
	}
	// Each of the statements below makes CockroachDB rebuild the zone
	// configs of the database, which drops the follower copies
	// (placeCockroachReplicas) until they are set again, minutes later. So
	// a statement runs only when the database differs from what it sets.
	have, err := cockroachSuperRegions(ctx, conn, db)
	if err != nil {
		return err
	}
	// A failed read runs the statement, as before these checks.
	var createStmt, survival string
	if err := conn.QueryRowContext(ctx, "SELECT create_statement FROM [SHOW CREATE DATABASE "+db+"]").Scan(&createStmt); err != nil {
		createStmt = "PLACEMENT RESTRICTED"
	}
	if err := conn.QueryRowContext(ctx, "SELECT COALESCE(survival_goal, '') FROM [SHOW DATABASES] WHERE database_name = current_database()").Scan(&survival); err != nil {
		survival = ""
	}
	var stmts []string
	if strings.Contains(createStmt, "PLACEMENT RESTRICTED") {
		stmts = append(stmts, "ALTER DATABASE "+db+" PLACEMENT DEFAULT")
	}
	for _, name := range order {
		verb := "ADD"
		if list, ok := have[name]; ok {
			if sameRegions(list, members[name]) {
				continue
			}
			verb = "ALTER"
		}
		stmts = append(stmts, "ALTER DATABASE "+db+" "+verb+` SUPER REGION "`+name+`" VALUES `+strings.Join(members[name], ", "))
	}
	if survival != "region" {
		stmts = append(stmts, "ALTER DATABASE "+db+" SURVIVE REGION FAILURE")
	}
	if len(stmts) == 0 {
		return nil
	}
	// Older versions need the session setting; newer ones ignore it.
	_, _ = conn.ExecContext(ctx, "SET enable_super_regions = 'on'")
	_, _ = conn.ExecContext(ctx, "SET alter_primary_region_super_region_override = 'on'")
	if _, err := conn.ExecContext(ctx, "SET enable_multiregion_placement_policy = on"); err != nil {
		return fmt.Errorf("enable placement policy: %w", err)
	}
	for _, stmt := range stmts {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("%s: %w", stmt, err)
		}
	}
	return nil
}

// cockroachSuperRegions returns the database's super regions and their
// regions. When the regions cannot be read, a super region maps to nil,
// which never matches, so it is altered as before.
func cockroachSuperRegions(ctx context.Context, conn *sql.Conn, db string) (map[string][]string, error) {
	have := map[string][]string{}
	rows, err := conn.QueryContext(ctx, "SELECT super_region_name, array_to_string(regions, ',') FROM [SHOW SUPER REGIONS FROM DATABASE "+db+"]")
	withRegions := err == nil
	if err != nil {
		rows, err = conn.QueryContext(ctx, "SELECT super_region_name, '' FROM [SHOW SUPER REGIONS FROM DATABASE "+db+"]")
		if err != nil {
			return nil, fmt.Errorf("show super regions: %w", err)
		}
	}
	for rows.Next() {
		var name, list string
		if err := rows.Scan(&name, &list); err != nil {
			_ = rows.Close()
			return nil, err
		}
		have[name] = nil
		if withRegions {
			have[name] = strings.Split(list, ",")
		}
	}
	return have, errors.Join(rows.Err(), rows.Close())
}

// sameRegions says whether a super region of have holds exactly the quoted
// region names of want.
func sameRegions(have, want []string) bool {
	if have == nil {
		return false
	}
	if len(have) != len(want) {
		return false
	}
	for _, w := range want {
		if !slices.Contains(have, strings.Trim(w, `"`)) {
			return false
		}
	}
	return true
}

// cockroachBaselineTable records the hash of the regional baseline a
// database's schema was made from or last brought to, beside the lock table.
// While it matches, the region columns are not read again; a mismatch never
// drops anything ([keepCockroachRegionalSchema]).
const cockroachBaselineTable = "public.zitadel_nextgen_baseline"

func baselineHash(baseline string) string {
	sum := sha256.Sum256([]byte(baseline))
	return hex.EncodeToString(sum[:])
}

// recordedRegionalBaseline returns the hash [recordRegionalBaseline] stored,
// or "" when there is none.
func recordedRegionalBaseline(ctx context.Context, conn *sql.Conn) (string, error) {
	if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+cockroachBaselineTable+" (id INT8 PRIMARY KEY, hash STRING NOT NULL)"); err != nil {
		return "", err
	}
	var hash string
	err := conn.QueryRowContext(ctx, "SELECT hash FROM "+cockroachBaselineTable+" WHERE id = 1").Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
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
	// The pool sets this timeout on every new connection, but connections
	// opened by older deployments do not have it, and an open transaction
	// there holds a table version that a schema change waits out. On the
	// role it reaches every new session. Best effort: it needs a privileged
	// user.
	if _, err := conn.ExecContext(ctx, "ALTER ROLE current_user SET idle_in_transaction_session_timeout = '30s'"); err != nil {
		slog.WarnContext(ctx, "set idle transaction timeout on the migration role", "error", err)
	}
	stopRenewing := renewCockroachLock(ctx, db)
	rehomed, baselineErr := applyCockroachBaseline(ctx, db, conn)
	if baselineErr == nil {
		probeCockroachEnumBump(ctx, db, conn)
	}
	stopRenewing()
	unlockErr := locker.SessionUnlock(context.WithoutCancel(ctx), conn)
	if unlockErr != nil {
		// A hung step cancels conn's session; release through the pool.
		if _, err := db.ExecContext(context.WithoutCancel(ctx), "DELETE FROM "+cockroachLockTable+" WHERE id = $1", migrationLockID); err == nil {
			unlockErr = nil
		}
	}
	if err := errors.Join(baselineErr, unlockErr); err != nil {
		return err
	}

	p, err := newProvider(db, locker)
	if err != nil {
		return err
	}
	applied, err := p.Up(ctx)
	if err != nil {
		return err
	}
	// Replicas are placed after the migrations, so that an index a
	// migration adds to a follower-read table is placed in this deploy
	// (table@* names the indexes that exist when the statement runs).
	if spec := os.Getenv(cockroachRegionsEnv); spec != "" {
		if regions, err := parseCockroachRegions(spec); err == nil {
			// Rehoming a table makes its indexes anew, without their overrides.
			placeCockroachReplicas(ctx, conn, regions, rehomed || len(applied) > 0)
		}
	}
	return nil
}

// applyCockroachBaseline makes the schema on a database that has none, and
// brings one that exists to the regions asked for. rehomed says the region
// columns of a schema that exists were changed.
func applyCockroachBaseline(ctx context.Context, db *sql.DB, conn *sql.Conn) (rehomed bool, err error) {
	baseline := cockroachBaseline
	var regions []cockroachRegion
	if spec := os.Getenv(cockroachRegionsEnv); spec != "" {
		var perr error
		if regions, perr = parseCockroachRegions(spec); perr != nil {
			return false, perr
		}
		// Multi-region changes refuse to overwrite a zone config set by
		// hand (cockroachFollowerReplicas) unless this is set; they then
		// overwrite it, and it is set again after the steps.
		if _, err := conn.ExecContext(ctx, "SET override_multi_region_zone_config = true"); err != nil {
			return false, fmt.Errorf("allow zone config overrides: %w", err)
		}
		if err := ensureCockroachRegions(ctx, conn, regions); err != nil {
			return false, err
		}
		baseline = regionalBaseline(regions)
	}
	regional := regions != nil

	var exists bool
	if err := conn.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = $1 AND tablename = 'goose_db_version')`,
		SchemaName,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check goose version table: %w", err)
	}
	versions := 0
	if exists {
		if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM "+SchemaName+".goose_db_version").Scan(&versions); err != nil {
			return false, fmt.Errorf("count goose versions: %w", err)
		}
	}
	switch existingCockroachSchema(exists, versions) {
	case schemaKept:
		if !regional {
			return false, nil
		}
		return keepCockroachRegionalSchema(ctx, db, conn, regions, baseline)
	case schemaUnfinished:
		if err := dropUnfinishedCockroachBaseline(ctx, conn); err != nil {
			return false, err
		}
	}
	return false, createCockroachBaseline(ctx, db, conn, baseline, regions)
}

// cockroachSchemaState is what a migration finds in the database.
type cockroachSchemaState int

const (
	// schemaAbsent: no baseline was applied; it is applied now.
	schemaAbsent cockroachSchemaState = iota
	// schemaUnfinished: a baseline did not get to record its versions. It
	// is the one schema that is dropped and made again.
	schemaUnfinished
	// schemaKept: a schema with recorded versions. It holds a deployment's
	// data and is never dropped, whatever baseline or regions are asked for.
	schemaKept
)

// existingCockroachSchema decides from the goose version table, and from
// nothing else, whether the schema is kept: no setting of the deployment may
// turn a migrated schema into one that is dropped.
func existingCockroachSchema(gooseTable bool, versions int) cockroachSchemaState {
	switch {
	case !gooseTable:
		return schemaAbsent
	case versions == 0:
		return schemaUnfinished
	}
	return schemaKept
}

// dropUnfinishedCockroachBaseline drops a schema whose baseline did not
// finish, so that it starts over. A baseline records its versions before
// anything can write a project, so a schema with a project in it is not an
// unfinished baseline, whatever its version table says, and is kept.
func dropUnfinishedCockroachBaseline(ctx context.Context, conn *sql.Conn) error {
	var projects bool
	if err := conn.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = $1 AND tablename = 'projects')`,
		SchemaName,
	).Scan(&projects); err != nil {
		return fmt.Errorf("check projects table: %w", err)
	}
	if projects {
		if err := conn.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+SchemaName+".projects)").Scan(&projects); err != nil {
			return fmt.Errorf("check for projects: %w", err)
		}
	}
	if projects {
		return fmt.Errorf("schema %s has no goose versions but holds projects: refusing to drop it; nothing was changed", SchemaName)
	}
	if _, err := conn.ExecContext(ctx, "DROP SCHEMA "+SchemaName+" CASCADE"); err != nil {
		return fmt.Errorf("drop cockroach baseline: %w", err)
	}
	return nil
}

// keepCockroachRegionalSchema brings a schema that exists to the regions
// asked for, in place. A recorded hash that differs from baseline's means
// the regions changed, or baseline_regional.sql did. The first is settled
// here; the second is left to the migrations and to cockroachRegionalSteps,
// which are what changes a schema that holds data.
func keepCockroachRegionalSchema(ctx context.Context, db *sql.DB, conn *sql.Conn, regions []cockroachRegion, baseline string) (rehomed bool, err error) {
	recorded, err := recordedRegionalBaseline(ctx, conn)
	if err != nil {
		return false, fmt.Errorf("read recorded baseline: %w", err)
	}
	if recorded != baselineHash(baseline) {
		if rehomed, err = alignCockroachRegionColumns(ctx, db, conn, regions); err != nil {
			return rehomed, fmt.Errorf("bring schema %s to the regions of %s in place (nothing was dropped; the next migration goes on from here): %w", SchemaName, cockroachRegionsEnv, err)
		}
		if !rehomed {
			slog.WarnContext(ctx, "cockroach regional baseline differs from the one the schema was made from; the schema is kept, and a change of placement needs a regional step")
		}
		if err := recordRegionalBaseline(ctx, conn, baseline); err != nil {
			return rehomed, err
		}
	}
	return rehomed, applyCockroachRegionalSteps(ctx, db, conn, regions, false)
}

// createCockroachBaseline applies baseline to a database without the schema
// and records every goose version as applied. regions is nil for a schema
// without regions.
func createCockroachBaseline(ctx context.Context, db *sql.DB, conn *sql.Conn, baseline string, regions []cockroachRegion) (err error) {
	regional := regions != nil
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
		return applyCockroachRegionalSteps(ctx, db, conn, regions, true)
	}
	return nil
}

// cockroachRegionalSteps change a regional schema in place after its
// baseline. A change to baseline_regional.sql reaches only a database that
// has no schema yet; a step reaches the ones that have. Each step runs once
// per schema, on a fresh baseline as on an existing one. New tables are
// schema-locked, which refuses a locality change, so a step unlocks the
// table first; it stays unlocked (the lock only speeds up changefeeds) so a
// step pays one schema change fewer, each waiting for every connection to
// drop the old version.
// They set a table's locality or key, ahead of what the baseline
// says, on a preview whose schema already exists. A step reads the table's
// state first and changes only what differs, so it never unlocks a table
// that is not locked: on the Cloud cluster one such unlock sat 38 minutes in
// its commit.
var cockroachRegionalSteps = []cockroachRegionalStep{
	// Authorization is read on every request by columns that do not hold the
	// row's region: a team's assignments, a project's tuplesets, the edges
	// into a team. Regional rows made each check read every region, at the
	// round trip to the farthest one, several times over. GLOBAL rows are
	// read locally in every region; grants and memberships are written
	// rarely and wait out the commit (about half a second). They link user
	// ids to teams and grants, so they are personal data copied to every
	// region: a residency-strict project needs them regional (POC only).
	localityStep("global authz_assignments", "authz_assignments", "GLOBAL"),
	localityStep("global authz_membership_edges", "authz_membership_edges", "GLOBAL"),
	// resource_scope_index first went GLOBAL with them, but every new
	// session and user writes a row there, and a GLOBAL write waits out the
	// commit (create session went from 0.2 s to 0.6 s). Its rows live in
	// their project's region, and a read by a generated id alone names the
	// region its id holds; this step takes back the GLOBAL step a preview
	// already ran, and changes nothing on a fresh baseline.
	localityStep("regional resource_scope_index", "resource_scope_index", "REGIONAL BY ROW AS home_region"),
	// claim_challenges was the one regional table keyed by id alone. Its
	// region comes from project_id, which the key did not hold, so every
	// insert checked the id's uniqueness in every region: CreateChallenge
	// took 2.4 s in Frankfurt with nine regions. Every statement on the
	// table names the project, so the key leads with it, and the check
	// stays in the row's region. Dropping and adding the key in one
	// statement keeps no unique index on id behind, which ALTER PRIMARY KEY
	// would. A fresh baseline gets it here as well.
	primaryKeyStep("claim_challenges keyed by project", "claim_challenges", "claim_challenges_pkey", "project_id", "id"),
	// An invitation is found by its token alone, from any project, so its
	// token hash stays unique across regions, and every insert checked that
	// in every region. The token is 16 random bytes: a collision is as
	// unlikely as one of gen_random_uuid(), whose checks CockroachDB skips
	// by default, so the index skips them too and stays unique per region.
	skipUniqueChecksStep("invitations token unchecked across regions", "invitations", "uq_invitations_token_hash"),
	// A project's configuration was GLOBAL: read locally in every region,
	// but every write waited out the commit, about half a second, so each
	// deploy, release build, rollback or variable change took 0.5 to 0.8 s
	// even in the project's own region. Every statement on these tables
	// names the project, and a request about a project is served in its
	// region, so its rows now live there and a write commits in tens of
	// milliseconds. Their keys, unique indexes and foreign keys all lead
	// with project_id, which the region is computed from, so no write
	// checks another region. What stays GLOBAL is read before the project
	// is known, or by every project: projects and their origins, previews,
	// keys, the authorization catalog, flow definitions and schemas.
	regionalByProjectStep("regional variables", "variables"),
	regionalByProjectStep("regional variable_sets", "variable_sets"),
	regionalByProjectStep("regional releases", "releases"),
	regionalByProjectStep("regional deployments", "deployments"),
	regionalByProjectStep("regional deployment_origins", "deployment_origins"),
	regionalByProjectStep("regional deployment_variable_sets", "deployment_variable_sets"),
	regionalByProjectStep("regional policies", "policies"),
	regionalByProjectStep("regional policy_revisions", "policy_revisions"),
}

// cockroachRegionalStep is one change of a regional schema in place. placed
// is a LIKE pattern on the table's SHOW CREATE TABLE that matches once the
// change is there; stmts are the schema changes that make it, in order,
// each safe to run again after the ones before it. A statement may hold
// regionDefinitionToken, which stands for the definition of a region
// column computed from project_id for the deployment's regions.
type cockroachRegionalStep struct {
	name, table, placed string
	stmts               []string
}

// regionDefinitionToken stands for the column definition place_ids.py gives
// a region column read from project_id, for the regions of the deployment.
const regionDefinitionToken = "@REGION_FROM_PROJECT_ID@"

// regionalByProjectStep makes a GLOBAL table REGIONAL BY ROW, homed by the
// region code in its project_id like the baseline's regional tables. The
// column comes first, in a statement of its own: CockroachDB refuses a
// locality change alongside other changes. alignCockroachRegionColumns keeps
// the column's mapping in step with the regions from then on, as it does
// for the baseline's columns.
func regionalByProjectStep(name, table string) cockroachRegionalStep {
	t := SchemaName + "." + table
	return cockroachRegionalStep{
		name:   name,
		table:  table,
		placed: "%LOCALITY REGIONAL BY ROW AS " + regionColumn + ";",
		stmts: []string{
			"ALTER TABLE " + t + " ADD COLUMN IF NOT EXISTS " + regionColumn + " " + regionDefinitionToken,
			"ALTER TABLE " + t + " SET LOCALITY REGIONAL BY ROW AS " + regionColumn,
		},
	}
}

// localityStep sets a table's locality.
func localityStep(name, table, locality string) cockroachRegionalStep {
	return cockroachRegionalStep{
		name:   name,
		table:  table,
		placed: "%LOCALITY " + locality + ";",
		stmts:  []string{"ALTER TABLE " + SchemaName + "." + table + " SET LOCALITY " + locality},
	}
}

// primaryKeyStep gives a table the primary key of columns, under the name
// constraint.
func primaryKeyStep(name, table, constraint string, columns ...string) cockroachRegionalStep {
	shown := make([]string, len(columns))
	for i, c := range columns {
		shown[i] = c + " ASC"
	}
	return cockroachRegionalStep{
		name:   name,
		table:  table,
		placed: "%CONSTRAINT " + constraint + " PRIMARY KEY (" + strings.Join(shown, ", ") + ")%",
		stmts: []string{"ALTER TABLE " + SchemaName + "." + table + " DROP CONSTRAINT " + constraint +
			", ADD CONSTRAINT " + constraint + " PRIMARY KEY (" + strings.Join(columns, ", ") + ")"},
	}
}

// skipUniqueChecksStep turns off the cross-region uniqueness check of a
// unique index on a regional table, for values the application keeps
// unique on its own.
func skipUniqueChecksStep(name, table, index string) cockroachRegionalStep {
	return cockroachRegionalStep{
		name:   name,
		table:  table,
		placed: "%INDEX " + index + " (%skip_unique_checks%true%",
		stmts:  []string{"ALTER INDEX " + SchemaName + "." + table + "@" + index + " SET (skip_unique_checks = true)"},
	}
}

// cockroachFollowerReadTables are the regional tables the request path reads
// from every region: tokens, sessions, the user row (ids, status, no
// personal data), the scope index and memberships, and the deployment and
// release a sign-in runs (they were GLOBAL, copied to every region, until
// they moved to their project's region). Their rows stay homed
// with their user, so writes and foreign keys stay in one region, but each
// other region holds a non-voting copy that serves stale reads (AS OF
// SYSTEM TIME follower_read_timestamp(), about 4 s behind). Every other
// regional table, the personal data, keeps the restricted placement: all
// replicas in its home region.
var cockroachFollowerReadTables = []string{
	"tokens", "users", "sessions", "resource_scope_index", "team_memberships", "refresh_grants",
	"deployments", "deployment_origins", "releases",
}

// placeCockroachReplicas gives cockroachFollowerReadTables a non-voting
// replica in each other region, and spreads the voters of GLOBAL tables
// over the regions, so that losing the primary region does not take the
// configuration every request reads with it. Both override what the
// multi-region settings place, which a change of those settings undoes, so
// they are checked on every deploy, after the migrations. A refusal is
// logged and the deploy goes on: the data stays where restricted
// placement puts it, and reads stay correct, only slower.
func placeCockroachReplicas(ctx context.Context, conn *sql.Conn, regions []cockroachRegion, force bool) {
	var names []string
	for _, r := range regions {
		if !slices.Contains(names, r.name) {
			names = append(names, r.name)
		}
	}
	if len(names) < 2 {
		return
	}
	if supers, _ := region.ParseSuper(os.Getenv(region.SuperEnv)); len(supers) > 0 {
		// The check reads only the primary index: after a migration, which
		// may add an index, every statement runs.
		var stmts []string
		for _, f := range superFollowerPlacements(regions, supers) {
			if !force && f.inPlace(ctx, conn) {
				continue
			}
			stmts = append(stmts, f.sql())
		}
		slog.InfoContext(ctx, "cockroach replica placement", "changed", len(stmts))
		runPlacement(ctx, conn, stmts)
		return
	}
	var each []string
	for _, n := range names {
		each = append(each, "+region="+n+": 1")
	}
	constraints := "{" + strings.Join(each, ", ") + "}"
	// Zone survival keeps three voters in the home region; one non-voter
	// in each other region comes on top.
	replicas := 3 + len(names) - 1
	// A change to a zone config extension (the GLOBAL one below) makes
	// CockroachDB rebuild the zone configs of every table in the database,
	// which drops the partition overrides. The extension goes first so
	// the overrides are set last.
	var stmts []string
	if len(names) == 3 && !globalVotersSpread(ctx, conn, names) {
		var dbName string
		if err := conn.QueryRowContext(ctx, "SELECT current_database()").Scan(&dbName); err == nil {
			db := `"` + strings.ReplaceAll(dbName, `"`, `""`) + `"`
			stmts = append(stmts, fmt.Sprintf(
				`ALTER DATABASE %s ALTER LOCALITY GLOBAL CONFIGURE ZONE USING num_replicas = 5, num_voters = 5, voter_constraints = '{+region=%s: 2, +region=%s: 2, +region=%s: 1}'`,
				db, names[0], names[1], names[2]))
		}
	}
	for _, table := range cockroachFollowerReadTables {
		for _, n := range names {
			stmts = append(stmts, fmt.Sprintf(
				`ALTER PARTITION "%s" OF INDEX %s.%s@* CONFIGURE ZONE USING num_replicas = %d, constraints = '%s'`,
				n, SchemaName, table, replicas, constraints))
		}
	}
	runPlacement(ctx, conn, stmts)
}

func runPlacement(ctx context.Context, conn *sql.Conn, stmts []string) {
	for _, stmt := range stmts {
		start := time.Now()
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			slog.WarnContext(ctx, "cockroach replica placement refused", "statement", stmt, "error", err)
			continue
		}
		slog.InfoContext(ctx, "cockroach replica placement", "statement", stmt, "duration", time.Since(start))
	}
}

// superFollowerPlacement gives each partition of cockroachFollowerReadTables
// a non-voting replica in every region outside its super region (a decision
// of 2026-12-05 for the POC): a credential check served in the other
// residency then reads the token, session and user row from a local copy,
// about 4 s stale, instead of crossing the ocean. The voters stay where the
// super region puts them, pinned by voter_constraints, so a write still
// commits inside the residency; a non-voter never votes and never slows
// one. The copies hold every column of these tables: ids, status, timestamps,
// scopes, client ids, token secret hashes and token names, but none of a
// user's profile attributes.
// ALTER SUPER REGION drops these overrides, so every deploy checks them and
// sets the ones that are missing.
func superFollowerPlacement(regions []cockroachRegion, supers map[string]string) []string {
	var stmts []string
	for _, f := range superFollowerPlacements(regions, supers) {
		stmts = append(stmts, f.sql())
	}
	return stmts
}

func superFollowerPlacements(regions []cockroachRegion, supers map[string]string) []followerPlacement {
	var names []string
	superOf := map[string]string{}
	for _, r := range regions {
		if _, seen := superOf[r.name]; seen {
			continue
		}
		names = append(names, r.name)
		superOf[r.name] = supers[r.code]
	}
	var out []followerPlacement
	for _, home := range names {
		if superOf[home] == "" {
			continue
		}
		var siblings, others []string
		for _, n := range names {
			switch {
			case n == home:
			case superOf[n] == superOf[home]:
				siblings = append(siblings, n)
			default:
				others = append(others, n)
			}
		}
		// REGION survival needs three regions per super region; with fewer
		// the database is not what this placement was made for, so it is
		// left as CockroachDB placed it rather than guessed at.
		if len(others) == 0 || len(siblings) < 2 {
			continue
		}
		// Siblings in name order, as CockroachDB orders them for the super
		// region's own zone configs: the override then keeps the voters
		// where they already are, and a deploy moves none of them.
		slices.Sort(siblings)
		voters, numVoters := map[string]int{home: 2}, 5
		for i := 0; i < 3; i++ {
			voters[siblings[i%len(siblings)]]++
		}
		var voterSpec, allSpec []string
		for _, n := range append([]string{home}, siblings...) {
			if voters[n] > 0 {
				voterSpec = append(voterSpec, fmt.Sprintf("+region=%s: %d", n, voters[n]))
			}
		}
		allSpec = append(allSpec, voterSpec...)
		for _, n := range others {
			allSpec = append(allSpec, "+region="+n+": 1")
		}
		for _, table := range cockroachFollowerReadTables {
			out = append(out, followerPlacement{
				home: home, table: table, replicas: numVoters + len(others), voters: numVoters,
				voterSpec: voterSpec, allSpec: allSpec,
			})
		}
	}
	return out
}

// followerPlacement is the zone override of one home region's partition of
// one follower-read table (superFollowerPlacements).
type followerPlacement struct {
	home, table        string
	replicas, voters   int
	voterSpec, allSpec []string
}

func (f followerPlacement) sql() string {
	return fmt.Sprintf(
		`ALTER PARTITION "%s" OF INDEX %s.%s@* CONFIGURE ZONE USING num_replicas = %d, num_voters = %d, voter_constraints = '{%s}', constraints = '{%s}', lease_preferences = '[[+region=%s]]'`,
		f.home, SchemaName, f.table, f.replicas, f.voters,
		strings.Join(f.voterSpec, ", "), strings.Join(f.allSpec, ", "), f.home)
}

// inPlace says whether the partition's primary index already has this
// placement. Each statement takes 5 to 15 s and moves replicas, so an
// unchanged one is skipped. A failed read counts as not in place.
func (f followerPlacement) inPlace(ctx context.Context, conn *sql.Conn) bool {
	var raw string
	q := fmt.Sprintf(`SELECT raw_config_sql FROM [SHOW ZONE CONFIGURATION FROM PARTITION "%s" OF INDEX %s.%s@%s_pkey]`, f.home, SchemaName, f.table, f.table)
	if err := conn.QueryRowContext(ctx, q).Scan(&raw); err != nil {
		return false
	}
	return f.matches(raw)
}

// matches compares the settings of a zone config's raw SQL with f. The
// order of the constraints does not matter.
func (f followerPlacement) matches(raw string) bool {
	got := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), " = ")
		if !ok {
			continue
		}
		got[k] = strings.TrimSuffix(v, ",")
	}
	spec := func(v string) []string {
		v = strings.TrimSuffix(strings.TrimPrefix(v, "'{"), "}'")
		parts := strings.Split(v, ", ")
		slices.Sort(parts)
		return parts
	}
	sorted := func(in []string) []string {
		out := slices.Clone(in)
		slices.Sort(out)
		return out
	}
	return got["num_replicas"] == strconv.Itoa(f.replicas) &&
		got["num_voters"] == strconv.Itoa(f.voters) &&
		slices.Equal(spec(got["voter_constraints"]), sorted(f.voterSpec)) &&
		slices.Equal(spec(got["constraints"]), sorted(f.allSpec)) &&
		got["lease_preferences"] == "'[[+region="+f.home+"]]'"
}

// globalVotersSpread says whether the GLOBAL tables already have their
// voters spread over names 2/2/1. Setting the extension again would rebuild
// every zone config and drop the non-voters for a while, on every deploy.
func globalVotersSpread(ctx context.Context, conn *sql.Conn, names []string) bool {
	var raw string
	if err := conn.QueryRowContext(ctx, "SELECT raw_config_sql FROM [SHOW ZONE CONFIGURATION FROM TABLE "+SchemaName+".unique_attribute_claims]").Scan(&raw); err != nil {
		return false
	}
	want := []string{"num_voters = 5", "+region=" + names[0] + ": 2", "+region=" + names[1] + ": 2", "+region=" + names[2] + ": 1"}
	for _, w := range want {
		if !strings.Contains(raw, w) {
			return false
		}
	}
	return true
}

// cockroachStepTimeout bounds one statement of a regional step.
var cockroachStepTimeout = 5 * time.Minute

const cockroachStepsTable = "public.zitadel_nextgen_regional_steps"

// applyCockroachRegionalSteps runs the steps the schema has not seen. fresh
// says the baseline was just applied, so steps recorded for a schema it
// replaced run again. db is the pool conn came from, used to look at and
// cancel conn's session when a statement hangs.
func applyCockroachRegionalSteps(ctx context.Context, db *sql.DB, conn *sql.Conn, regions []cockroachRegion, fresh bool) error {
	fill := strings.NewReplacer(regionDefinitionToken, wantedRegionMapping("project_id", regions).definition())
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
		table := SchemaName + "." + step.table
		var locked, placed bool
		if err := conn.QueryRowContext(ctx,
			"SELECT create_statement LIKE '%schema_locked = true%', create_statement LIKE $1 FROM [SHOW CREATE TABLE "+table+"]",
			step.placed,
		).Scan(&locked, &placed); err != nil {
			return fmt.Errorf("read state of %s: %w", table, err)
		}
		var stmts []string
		if !placed {
			if locked {
				stmts = append(stmts, "ALTER TABLE "+table+" SET (schema_locked = false)")
			}
			for _, stmt := range step.stmts {
				stmts = append(stmts, fill.Replace(stmt))
			}
		}
		for _, stmt := range stmts {
			if err := execCockroachStep(ctx, db, conn, stmt); err != nil {
				return fmt.Errorf("regional step %q: %w", step.name, err)
			}
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO "+cockroachStepsTable+" (name) VALUES ($1)", step.name); err != nil {
			return fmt.Errorf("record regional step %q: %w", step.name, err)
		}
	}
	return nil
}

// execCockroachStep runs one schema change on conn and logs how long it
// took. A statement that runs past cockroachStepTimeout is looked at from
// another connection, its session, transaction, the table's leases and
// jobs go to the log, and the session is cancelled, so the build fails with
// the evidence instead of hanging. The step is not recorded and runs again
// on the next deploy.
func execCockroachStep(ctx context.Context, db *sql.DB, conn *sql.Conn, stmt string) error {
	var sessionID string
	if err := conn.QueryRowContext(ctx, "SHOW session_id").Scan(&sessionID); err != nil {
		return fmt.Errorf("read session id: %w", err)
	}
	var gateway string
	if err := conn.QueryRowContext(ctx, "SELECT gateway_region()").Scan(&gateway); err != nil {
		gateway = "unknown: " + err.Error()
	}
	// execCtx is cancelled too when the step hangs, so the wait for the
	// statement below ends even if CANCEL SESSION does not reach it.
	execCtx, cancelExec := context.WithCancel(ctx)
	defer cancelExec()
	start := time.Now()
	done := make(chan error, 1)
	go func() {
		_, err := conn.ExecContext(execCtx, stmt)
		done <- err
	}()
	timer := time.NewTimer(cockroachStepTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("%s after %s: %w", stmt, time.Since(start).Round(time.Second), err)
		}
		slog.InfoContext(ctx, "cockroach regional step", "statement", stmt, "duration", time.Since(start), "gateway_region", gateway, "session", sessionID)
		return nil
	case <-timer.C:
	}
	slog.WarnContext(ctx, "cockroach regional step hung", "statement", stmt, "gateway_region", gateway, "session", sessionID)
	logCockroachHang(ctx, db, sessionID, stmt)
	if _, err := db.ExecContext(ctx, "CANCEL SESSION IF EXISTS $1", sessionID); err != nil {
		slog.WarnContext(ctx, "cancel hung cockroach session", "session", sessionID, "error", err)
	}
	cancelExec()
	err := <-done
	return fmt.Errorf("%s hung for %s and was cancelled: %w", stmt, time.Since(start).Round(time.Second), err)
}

// logCockroachHang logs what a hung schema change could be waiting on. Each
// query is best effort: an error is logged in its place.
func logCockroachHang(ctx context.Context, db *sql.DB, sessionID, stmt string) {
	queries := []struct{ what, query string }{
		{"session", "SELECT s.node_id, s.status, s.kv_txn, t.start, t.num_stmts, t.num_retries, t.num_auto_retries, t.last_auto_retry_reason " +
			"FROM crdb_internal.cluster_sessions s LEFT JOIN crdb_internal.cluster_transactions t ON t.session_id = s.session_id WHERE s.session_id = $1"},
		// Any descriptor leased at two versions, not only this schema's
		// tables: a schema change also writes the types and schemas it
		// touches, such as the region enum a home_region column is typed
		// with, which every SQL pod in every region holds a lease on.
		{"leases", "SELECT l.desc_id, n.name, l.version, l.sql_instance_id, i.locality::STRING, crdb_internal.sql_liveness_is_alive(l.session_id) " +
			"FROM system.lease l LEFT JOIN system.sql_instances i ON i.id = l.sql_instance_id LEFT JOIN system.namespace n ON n.id = l.desc_id " +
			"WHERE l.desc_id IN (SELECT desc_id FROM system.lease GROUP BY desc_id HAVING count(DISTINCT version) > 1)"},
		{"internal statements", "SELECT node_id, session_id, start, application_name, phase, query FROM [SHOW ALL CLUSTER STATEMENTS] " +
			"WHERE application_name LIKE '$ internal%' AND start < now() - '30 seconds'::INTERVAL"},
		{"open transactions", "SELECT node_id, session_id, start, application_name, num_stmts, txn_string FROM crdb_internal.cluster_transactions WHERE start < now() - '1 minute'::INTERVAL"},
		{"jobs", "SELECT job_id, job_type, status, running_status, description FROM crdb_internal.jobs WHERE status NOT IN ('succeeded', 'failed', 'canceled') AND job_type IN ('SCHEMA CHANGE', 'NEW SCHEMA CHANGE')"},
	}
	for _, q := range queries {
		var rows *sql.Rows
		var err error
		if strings.Contains(q.query, "$1") {
			rows, err = db.QueryContext(ctx, q.query, sessionID)
		} else {
			rows, err = db.QueryContext(ctx, q.query)
		}
		if err != nil {
			slog.WarnContext(ctx, "cockroach hang diagnostics", "statement", stmt, "what", q.what, "error", err)
			continue
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				break
			}
			attrs := []any{"statement", stmt, "what", q.what}
			for i, c := range cols {
				attrs = append(attrs, c, fmt.Sprint(vals[i]))
			}
			slog.WarnContext(ctx, "cockroach hang diagnostics", attrs...)
		}
		_ = rows.Close()
	}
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
