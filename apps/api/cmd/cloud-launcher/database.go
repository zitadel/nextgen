package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zitadel/nextgen/internal/storage/dialect/postgres/migration"
)

// The database contract, the same variable names in both Vercel targets:
//
//   - CLOUD_DATABASE_URL is the URL the server serves from: pooled
//     (PgBouncer, port 6432), or the direct endpoint with
//     CLOUD_DATABASE_POOLER=none where the database has no pooler (Aurora).
//   - CLOUD_MIGRATOR_DATABASE_URL is the direct URL (port 5432) the build
//     migrates through: migrations hold a session advisory lock, which a
//     transaction pooler cannot keep.
//
// In production both name the production database. In a preview both name
// the preview cluster's base database (postgres) with a role that may create
// databases, and the launcher swaps in the preview's own database: one per
// Git branch, created by the build when it is missing.
//
// With cells, every service of the Vercel project has its own cluster: the
// control plane's (CLOUD_*), each cell's (CLOUD_<CELL>_*, applyCell). Each
// service's build creates the branch's database on its own cluster, under the
// same name, and a cell reads the control plane's branch database through
// NEXTGEN_CELL_PLATFORM_DSN and _PRIMARY_DSN (previewPlatformDSNs).
const (
	databaseURLVar         = "CLOUD_DATABASE_URL"
	migratorDatabaseURLVar = "CLOUD_MIGRATOR_DATABASE_URL"
)

// buildRef is the Git branch the binary was built from, stamped in by
// build-launcher.sh. A CLI deployment carries no Git metadata at runtime,
// so the serving function would otherwise not know its preview database;
// with the stamp, the build and the function always agree on it.
var buildRef string

// gitRef is the branch this deployment was built from.
func gitRef() string {
	if buildRef != "" {
		return buildRef
	}
	return os.Getenv("VERCEL_GIT_COMMIT_REF")
}

var notIdentifierChar = regexp.MustCompile(`[^a-z0-9_]+`)

// previewSchemaEpoch is mixed into the preview database name hash. Bump it
// when sticky preview databases cannot remigrate (goose out-of-order or a
// renumber that left columns/tables applied under a previous version) so the
// next deploy gets a fresh empty database. The orphaned name is left for later
// cleanup. Prefer extending shouldRecreatePreviewOnMigrateError before bumping.
const previewSchemaEpoch = "3"

// previewDatabaseName is the database of a preview: one per Git branch, so a
// branch keeps its data across pushes and from before its pull request
// exists. Postgres names hold 63 bytes; the readable part is cut short and a
// hash of the full branch name keeps two long names apart.
func previewDatabaseName(ref string) (string, error) {
	if ref == "" {
		return "", errors.New("a preview needs its Git branch (VERCEL_GIT_COMMIT_REF) to pick its database")
	}
	slug := strings.Trim(notIdentifierChar.ReplaceAllString(strings.ToLower(ref), "_"), "_")
	if len(slug) > 40 {
		slug = strings.TrimRight(slug[:40], "_")
	}
	sum := sha256.Sum256([]byte(previewSchemaEpoch + "\n" + ref))
	hash := hex.EncodeToString(sum[:4])
	if slug == "" {
		return "preview_" + hash, nil
	}
	return "preview_" + slug + "_" + hash, nil
}

// withDatabase points a postgres:// URL at another database on the same
// server, keeping the credentials and parameters.
func withDatabase(dsn, name string) (string, error) {
	u, err := parsePostgresURL(dsn)
	if err != nil {
		return "", err
	}
	u.Path = "/" + name
	u.RawPath = ""
	return u.String(), nil
}

func parsePostgresURL(dsn string) (*url.URL, error) {
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return nil, errors.New("database URLs must be postgres:// or postgresql:// URLs")
	}
	return u, nil
}

// checkServedThroughPooler fails a build whose serving URL reaches the same
// endpoint as its migrator URL, which is the direct port: a burst starts new
// instances, every instance holds its own connections, and without the
// pooler a burst exhausts the cluster's connection slots within seconds.
// Instances that find none fail to start.
//
// A deployment whose database has no pooler in front (Aurora, RDS) says so
// with CLOUD_DATABASE_POOLER=none, and serves from the direct endpoint: the
// function's pool stays small (servingParams) and the cluster's
// max_connections has to cover the instances a burst starts.
func checkServedThroughPooler(servingDSN, migratorDSN string) error {
	if noPooler() {
		return nil
	}
	serving, err := url.Parse(servingDSN)
	if err != nil || servingDSN == "" {
		return nil // prepareServer reports a missing or malformed URL
	}
	migrator, err := url.Parse(migratorDSN)
	if err != nil {
		return nil
	}
	if serving.Host != "" && serving.Host == migrator.Host {
		return fmt.Errorf("%s reaches %s like %s: serve through PgBouncer (PlanetScale: port 6432), migrate on the direct port (5432)",
			databaseURLVar, serving.Host, migratorDatabaseURLVar)
	}
	return nil
}

// poolerVar says whether the serving URL goes through a pooler: "none" for
// a database served directly (Aurora, RDS), anything else or unset for
// PgBouncer.
const poolerVar = "CLOUD_DATABASE_POOLER"

func noPooler() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(poolerVar)), "none")
}

// previewPlatformDSNs points a preview cell at its branch's database on the
// control plane's clusters: the control plane's build creates and migrates a
// database of the preview's name there (as every service's build does on its
// own cluster), and its global database replicates it to the cell's region
// under the same name. NEXTGEN_CELL_PLATFORM_DSN and
// NEXTGEN_CELL_PLATFORM_PRIMARY_DSN name the cluster's base database in the
// Preview environment; the branch's name replaces it here. Nothing outside a
// preview.
func previewPlatformDSNs(env string) error {
	if env != "preview" {
		return nil
	}
	name, err := previewDatabaseName(gitRef())
	if err != nil {
		return err
	}
	for _, key := range []string{"NEXTGEN_CELL_PLATFORM_DSN", "NEXTGEN_CELL_PLATFORM_PRIMARY_DSN"} {
		v := os.Getenv(key)
		if v == "" {
			continue
		}
		swapped, err := withDatabase(v, name)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if err := os.Setenv(key, swapped); err != nil {
			return err
		}
	}
	return nil
}

// ensureDatabase is ensurePreviewDatabase; tests replace it.
var ensureDatabase = ensurePreviewDatabase

// dropDatabase is dropPreviewDatabases; tests replace it.
var dropDatabase = dropPreviewDatabases

// listDatabases is listPreviewDatabases; tests replace it.
var listDatabases = listPreviewDatabases

// connectPreviewCluster opens one connection through a preview's base URL.
func connectPreviewCluster(ctx context.Context, baseDSN string) (*pgx.Conn, error) {
	conn, err := connectDirect(ctx, baseDSN)
	if err != nil {
		return nil, fmt.Errorf("connect to the preview cluster: %w", err)
	}
	return conn, nil
}

// connectDirect opens one connection through a direct URL
// (CLOUD_MIGRATOR_DATABASE_URL, or a database beside the one it names).
func connectDirect(ctx context.Context, dsn string) (*pgx.Conn, error) {
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", migratorDatabaseURLVar, err)
	}
	// A pgxpool parameter would reach Postgres as an unknown setting.
	for key := range config.RuntimeParams {
		if strings.HasPrefix(key, "pool_") {
			delete(config.RuntimeParams, key)
		}
	}
	return pgx.ConnectConfig(ctx, config)
}

// seedLockID keys the session advisory lock a build holds on a deployment's
// database while it seeds it: "zitaseed" in hex. It is a one-key lock, as the
// migrations' is under a key of its own. The two-key form is the event
// writers' in this database, who key theirs by project, and whoever reads
// which events have settled reads those locks.
const seedLockID = int64(0x7a69746173656564)

// seedLockWait bounds how long a build waits for another build's seeding of
// the same database, which takes seconds.
const seedLockWait = 5 * time.Minute

// withSeedLock is seedUnderLock; tests replace it.
var withSeedLock = seedUnderLock

// seedUnderLock runs seed while it holds the seeding lock of the database dsn
// names, so builds that deploy to one database seed it one after another. The
// lock is a session's, so it needs the direct URL, as the migrations' own
// does; seed itself may reach the database any way it likes. Closing the
// connection releases the lock, whatever became of seed.
func seedUnderLock(ctx context.Context, dsn string, seed func() error) error {
	lockCtx, cancel := context.WithTimeout(ctx, seedLockWait)
	defer cancel()
	conn, err := connectDirect(lockCtx, dsn)
	if err != nil {
		return fmt.Errorf("connect to lock the seeding: %w", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(lockCtx, "SELECT pg_advisory_lock($1)", seedLockID); err != nil {
		return fmt.Errorf("lock the seeding: %w", err)
	}
	return seed()
}

// previewLockClass is the first key of the session advisory lock held on a
// preview database's name while ensurePreviewDatabase looks at and stamps it
// and while a drop rereads its stamp and drops it: "prev" in hex. The second
// key is the name's hashtext; two names that share one only wait for each
// other. Advisory locks are per database, and both sides connect to the
// preview cluster's base database through the same URL.
const previewLockClass = 0x70726576

// lockPreviewDatabase takes the lock on name for the connection's session and
// returns what releases it. It needs the direct URL, as the migrations' own
// lock does: a transaction pooler could hand the session's later statements
// to another server connection.
func lockPreviewDatabase(ctx context.Context, conn *pgx.Conn, name string) (func(), error) {
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1::int, hashtext($2::text))", previewLockClass, name); err != nil {
		return nil, fmt.Errorf("lock preview database %s: %w", name, err)
	}
	return func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1::int, hashtext($2::text))", previewLockClass, name)
	}, nil
}

// ensurePreviewDatabase creates the preview's database unless it exists and
// stamps it with the branch and the time of this deployment, so a cleanup can
// later drop what no deployment touched for a while. The connecting role
// needs CREATEDB or membership in PlanetScale's default role (see
// createDatabase); either way it may change the database, which the
// migrations need (they set options on it). A failed stamp is logged, not
// fatal: it only feeds the cleanup.
//
// It holds the database's lock throughout, so an idle sweep either drops the
// database before this looks (and this creates it again) or reads the new
// stamp and keeps it.
func ensurePreviewDatabase(ctx context.Context, baseDSN, name, ref string, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	conn, err := connectPreviewCluster(ctx, baseDSN)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	unlock, err := lockPreviewDatabase(ctx, conn, name)
	if err != nil {
		return err
	}
	defer unlock()

	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return fmt.Errorf("look up preview database %s: %w", name, err)
	}
	identifier := pgx.Identifier{name}.Sanitize()
	if !exists {
		err := createDatabase(ctx, conn, identifier)
		var pgErr *pgconn.PgError
		switch {
		case err == nil:
			fmt.Fprintf(os.Stderr, "launcher: created preview database %s\n", name)
		case errors.As(err, &pgErr) && pgErr.Code == "42P04":
			// duplicate_database: a concurrent build of the same branch won.
		default:
			return fmt.Errorf("create preview database %s: %w", name, err)
		}
	}

	stamp, err := json.Marshal(map[string]string{"branch": ref, "deployed_at": now.UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, "COMMENT ON DATABASE "+identifier+" IS "+quoteLiteral(string(stamp))); err != nil {
		fmt.Fprintf(os.Stderr, "launcher: could not stamp preview database %s: %v\n", name, err)
	}
	return nil
}

// dropPreviewDatabases drops the preview databases named that exist, through
// one connection. runMigrate drops one so the next ensurePreviewDatabase call
// recreates it empty, when goose refuses to migrate because the sticky
// preview still carries an older version set (for example after a migration
// was renumbered on the branch); runDropPreview drops a merged branch's, or
// every idle one, for good. Production never calls this. A failed drop does
// not stop the others; the errors come back together.
//
// With a non-zero idleBefore, a database goes only if its stamp, read again
// under the lock ensurePreviewDatabase holds, is still older than that: a
// deployment that stamped it after the sweep listed it keeps it.
//
// Preview databases are owned by adminRole, which createDatabase acts as, or,
// made before it did, by the role that created them, so DROP runs as adminRole
// first and then as the connecting role.
func dropPreviewDatabases(ctx context.Context, baseDSN string, idleBefore time.Time, names ...string) error {
	connectCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	conn, err := connectPreviewCluster(connectCtx, baseDSN)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if err := checkPreviewClusterBase(connectCtx, conn); err != nil {
		return err
	}

	var errs []error
	for _, name := range names {
		if err := dropPreviewDatabase(ctx, conn, name, idleBefore); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func dropPreviewDatabase(ctx context.Context, conn *pgx.Conn, name string, idleBefore time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	unlock, err := lockPreviewDatabase(ctx, conn, name)
	if err != nil {
		return err
	}
	defer unlock()

	var stamp string
	err = conn.QueryRow(ctx, "SELECT coalesce(shobj_description(oid, 'pg_database'), '') FROM pg_database WHERE datname = $1", name).Scan(&stamp)
	if errors.Is(err, pgx.ErrNoRows) {
		fmt.Fprintf(os.Stderr, "launcher: no preview database %s to drop\n", name)
		return nil
	}
	if err != nil {
		return fmt.Errorf("look up preview database %s: %w", name, err)
	}
	if !idleBefore.IsZero() {
		if _, deployedAt, ok := parseStamp(stamp); !ok || !deployedAt.Before(idleBefore) {
			fmt.Fprintf(os.Stderr, "launcher: keeping preview database %s: its stamp changed since the sweep listed it\n", name)
			return nil
		}
	}
	identifier := pgx.Identifier{name}.Sanitize()
	if err := dropDatabaseAsConnectingOrAdmin(ctx, conn, identifier); err != nil {
		return fmt.Errorf("drop preview database %s: %w", name, err)
	}
	fmt.Fprintf(os.Stderr, "launcher: dropped preview database %s\n", name)
	return nil
}

// previewDatabase is a preview database and the stamp its last deployment
// left (ensurePreviewDatabase), empty when it has none.
type previewDatabase struct {
	name, stamp string
}

// parseStamp reads what ensurePreviewDatabase stamped. ok is false for a
// stamp without a deployment time, which a failed stamp leaves.
func parseStamp(stamp string) (branch string, deployedAt time.Time, ok bool) {
	var s struct {
		Branch     string    `json:"branch"`
		DeployedAt time.Time `json:"deployed_at"`
	}
	if json.Unmarshal([]byte(stamp), &s) != nil || s.DeployedAt.IsZero() {
		return "", time.Time{}, false
	}
	return s.Branch, s.DeployedAt, true
}

// listPreviewDatabases lists the preview cluster's preview databases with
// their stamps, after the same check a drop makes.
func listPreviewDatabases(ctx context.Context, baseDSN string) ([]previewDatabase, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	conn, err := connectPreviewCluster(ctx, baseDSN)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if err := checkPreviewClusterBase(ctx, conn); err != nil {
		return nil, err
	}

	rows, err := conn.Query(ctx, `SELECT datname, coalesce(shobj_description(oid, 'pg_database'), '')
		FROM pg_database WHERE datname LIKE 'preview\_%' ORDER BY datname`)
	if err != nil {
		return nil, fmt.Errorf("list preview databases: %w", err)
	}
	databases, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (previewDatabase, error) {
		var db previewDatabase
		err := row.Scan(&db.name, &db.stamp)
		return db, err
	})
	if err != nil {
		return nil, fmt.Errorf("list preview databases: %w", err)
	}
	return databases, nil
}

// checkPreviewClusterBase refuses a connection to a database that holds the
// server's schema, before anything is listed or dropped through it. A drop has to
// connect to the preview cluster's base database, which holds no deployment;
// production's database holds its schema. The value is easy to take from
// the wrong place: Vercel's Production and Preview targets name the variable
// alike, and the PlanetScale database `preview` has a production branch of
// its own (`main`), which is still the preview cluster.
func checkPreviewClusterBase(ctx context.Context, conn *pgx.Conn) error {
	var deployment bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)", migration.SchemaName).Scan(&deployment); err != nil {
		return fmt.Errorf("look up the %s schema: %w", migration.SchemaName, err)
	}
	if deployment {
		return fmt.Errorf("%s reaches database %s, which holds the %s schema: it must name the preview cluster's base database (on Vercel, the Preview value), never production's",
			migratorDatabaseURLVar, conn.Config().Database, migration.SchemaName)
	}
	return nil
}

func dropDatabaseAsConnectingOrAdmin(ctx context.Context, conn *pgx.Conn, identifier string) error {
	drop := "DROP DATABASE IF EXISTS " + identifier + " WITH (FORCE)"
	// adminRole first: it owns what createDatabase makes. A database made
	// before createDatabase acted as adminRole is the connecting role's.
	if _, setErr := conn.Exec(ctx, "SET ROLE "+pgx.Identifier{adminRole}.Sanitize()); setErr == nil {
		_, err := conn.Exec(ctx, drop)
		_, _ = conn.Exec(context.WithoutCancel(ctx), "RESET ROLE")
		if err == nil {
			return nil
		}
		// Fall through and try as the connecting role.
	}
	_, err := conn.Exec(ctx, drop)
	return err
}

// adminRole is PlanetScale's default role. A dashboard role that inherits it
// may create databases through that membership.
const adminRole = "postgres"

// createDatabase runs CREATE DATABASE as adminRole, so adminRole owns the
// result and every role that inherits it may drop it: the preview builds'
// role, the cleanup workflow's and an operator's alike. Owned by the role
// that happened to create it, a database could be dropped only with that
// role's credentials, since PlanetScale grants no superuser and makes no role
// a member of another dashboard role. The connecting role still reaches what
// adminRole owns through the same inheritance, so it stamps and migrates it.
//
// A role that cannot act as adminRole, or acts as one that may not create
// databases, creates it as itself and then needs CREATEDB of its own. Postgres
// never passes that attribute on through membership. Only that role can drop
// such a database, so the build log says so.
func createDatabase(ctx context.Context, conn *pgx.Conn, identifier string) error {
	create := "CREATE DATABASE " + identifier
	if _, setErr := conn.Exec(ctx, "SET ROLE "+pgx.Identifier{adminRole}.Sanitize()); setErr == nil {
		_, err := conn.Exec(ctx, create)
		_, _ = conn.Exec(context.WithoutCancel(ctx), "RESET ROLE")
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" { // insufficient_privilege
			return err
		}
	}
	if _, err := conn.Exec(ctx, create); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "launcher: warning: created %s as %s, not as %s: only %s can drop it, the preview cleanup cannot (docs/runbooks/cloud.md, \"Database\")\n",
		identifier, conn.Config().User, adminRole, conn.Config().User)
	return nil
}

// quoteLiteral quotes a string as a SQL literal for a statement that takes no
// parameters, such as COMMENT. Postgres reads backslashes literally under
// standard_conforming_strings, its default since 9.1.
func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
