package migration

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/zitadel/nextgen/internal/storage/database"
)

//go:embed sql/*.sql
var sqlFiles embed.FS

// SchemaName is the schema the migrations create and the server's tables live
// in: a database that holds it is a deployment's.
const SchemaName = "zitadel_nextgen"

// migrationLockID keys the session advisory lock that serializes Migrate
// across all connections and processes sharing one database. Arbitrary but
// stable: "zitadel" in hex.
const migrationLockID = int64(0x7a69746164656c)

// Migrate applies all pending migrations to db. It is idempotent: already-applied
// migrations are skipped. The zitadel_nextgen schema is created if it does not exist,
// since the goose tracking table lives there.
//
// Concurrent callers — parallel test packages sharing one database, or several
// nodes starting at once — are serialized with the same session advisory lock
// for schema creation and goose's run: two concurrent goose runs can each see
// a migration as pending and race its DDL (CREATE TYPE has no IF NOT EXISTS, so
// the loser fails on pg_type's unique index). Goose runs SQL migrations on the
// locked connection, so single-connection pools remain supported.
func Migrate(ctx context.Context, db *sql.DB) (err error) {
	if err := createSchema(ctx, db, migrationSessionLocker{}); err != nil {
		return err
	}

	p, err := newProvider(db)
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

// CheckCurrent returns an error when db lacks a migration this build embeds.
// It reads goose's version table and nothing else: no lock, no writes, not
// even the table itself when it is missing, so a server may call it while a
// release job migrates, under a role that may not change the schema.
// Versions in db that the build does not know are fine: they are a newer
// release's, and the previous release keeps serving on them.
func CheckCurrent(ctx context.Context, db *sql.DB) error {
	p, err := newProvider(db)
	if err != nil {
		return err
	}
	table := SchemaName + ".goose_db_version"
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
		return fmt.Errorf("read the applied migrations: %w", err)
	}
	var applied []int64
	if exists {
		applied, err = appliedVersions(ctx, db, "SELECT version_id FROM "+table)
		if err != nil {
			return err
		}
	}
	sources := p.ListSources()
	embedded := make([]int64, len(sources))
	for i, s := range sources {
		embedded[i] = s.Version
	}
	return database.CompareMigrations(embedded, applied)
}

// appliedVersions reads the versions goose recorded. Goose counts every row
// as applied (a down migration deletes its row), and so does this.
func appliedVersions(ctx context.Context, db *sql.DB, query string) ([]int64, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read the applied migrations: %w", err)
	}
	defer rows.Close()
	var versions []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("read the applied migrations: %w", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the applied migrations: %w", err)
	}
	return versions, nil
}

// ErrBehind marks a database that lacks migrations the build embeds.
var ErrBehind = database.ErrSchemaBehind

// newProvider builds the goose provider over the embedded migrations. Shared
// with the round-trip test, which walks the Down direction too.
func newProvider(db *sql.DB) (*goose.Provider, error) {
	sqlFS, err := fs.Sub(sqlFiles, "sql")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectPostgres, db, sqlFS,
		goose.WithTableName(SchemaName+".goose_db_version"),
		goose.WithSessionLocker(migrationSessionLocker{}),
	)
}

// createSchema bootstraps the schema under the same advisory lock goose uses.
// It releases the connection before goose acquires its migration connection,
// which lets a pool limited to one open connection make progress.
func createSchema(ctx context.Context, db *sql.DB, locker migrationSessionLocker) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	if err := locker.SessionLock(ctx, conn); err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, locker.SessionUnlock(context.WithoutCancel(ctx), conn))
	}()

	if _, err := conn.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+SchemaName); err != nil {
		return err
	}
	return nil
}

// migrationSessionLocker lets goose hold the advisory lock on the same
// *sql.Conn it uses for version checks and SQL migrations.
type migrationSessionLocker struct{}

func (migrationSessionLocker) SessionLock(ctx context.Context, conn *sql.Conn) error {
	// A blocking pg_advisory_lock holds a transaction open while it waits.
	// CREATE INDEX CONCURRENTLY in the lock holder can wait on that transaction,
	// deadlocking both migrators. End each probe before waiting in Go instead.
	retry := time.NewTicker(100 * time.Millisecond)
	defer retry.Stop()
	for {
		var locked bool
		if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", migrationLockID).Scan(&locked); err != nil {
			return fmt.Errorf("acquire migration advisory lock: %w", err)
		}
		if locked {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("acquire migration advisory lock: %w", ctx.Err())
		case <-retry.C:
		}
	}
}

func (migrationSessionLocker) SessionUnlock(ctx context.Context, conn *sql.Conn) error {
	var unlocked bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_advisory_unlock($1)", migrationLockID).Scan(&unlocked); err != nil {
		return fmt.Errorf("release migration advisory lock: %w", err)
	}
	if !unlocked {
		return errors.New("release migration advisory lock: lock was not held by this session")
	}
	return nil
}
