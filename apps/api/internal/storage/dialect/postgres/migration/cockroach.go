package migration

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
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
	baselineErr := applyCockroachBaseline(ctx, db, conn)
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
		if versions > 0 {
			return nil
		}
		// A baseline that never recorded its versions did not finish: start
		// over. Nothing but an unfinished baseline leaves the table empty.
		if _, err := conn.ExecContext(ctx, "DROP SCHEMA "+SchemaName+" CASCADE"); err != nil {
			return fmt.Errorf("drop unfinished cockroach baseline: %w", err)
		}
	}

	// One transaction: tables created in it need no schema-change jobs, which
	// on a multi-region cluster take seconds each (40 s instead of 11 min for
	// the baseline on a simulated 3-region cluster). CREATE TRIGGER needs the
	// declarative schema changer, which does not run inside such a
	// transaction, so triggers follow the commit.
	var body, triggers []string
	for _, stmt := range splitSQL(cockroachBaseline) {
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

func (cockroachSessionLocker) SessionUnlock(ctx context.Context, conn *sql.Conn) error {
	_, err := conn.ExecContext(ctx, "DELETE FROM "+cockroachLockTable+" WHERE id = $1", migrationLockID)
	if err != nil {
		return fmt.Errorf("release cockroach migration lock: %w", err)
	}
	return nil
}
