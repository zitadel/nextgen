// Package migration applies SQLite schema migrations using goose.
package migration

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"strings"

	"github.com/pressly/goose/v3"

	"github.com/zitadel/nextgen/internal/storage/database"
)

//go:embed sql
var sqlFS embed.FS

// PragmaQuery is the DSN query every dialect connection opens with. It lives
// here, below the dialect, so this package's tests open the database the way
// the dialect does.
//
// _txlock=immediate acquires the write lock at BEGIN so deferred read
// transactions cannot upgrade into SQLITE_BUSY_SNAPSHOT after another writer
// commits. busy_timeout covers remaining lock waits if MaxOpenConns is raised.
// Pragmas are applied via DSN so every opened connection gets them.
const PragmaQuery = "_txlock=immediate&_pragma=busy_timeout(30000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=case_sensitive_like(1)"

// FileURI returns the SQLite URI for an absolute, slash-separated path with
// the connection pragmas as its query. A Windows drive path ("D:/x") gets the
// leading slash a URI path needs, or the drive letter reads as the authority
// ("file://D:/x" fails with "invalid uri authority: D:").
func FileURI(slashPath string) string {
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	u := &url.URL{Scheme: "file", Path: slashPath, RawQuery: PragmaQuery}
	return u.String()
}

// Migrate applies all pending migrations to db.
func Migrate(ctx context.Context, sqlDB *sql.DB) error {
	p, err := newProvider(sqlDB)
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

// CheckCurrent returns an error when sqlDB lacks a migration this build
// embeds. It reads goose's version table and nothing else: no writes, not
// even the table itself when it is missing.
func CheckCurrent(ctx context.Context, sqlDB *sql.DB) error {
	p, err := newProvider(sqlDB)
	if err != nil {
		return err
	}
	var tables int
	if err := sqlDB.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'").Scan(&tables); err != nil {
		return fmt.Errorf("read the applied migrations: %w", err)
	}
	var applied []int64
	if tables > 0 {
		applied, err = appliedVersions(ctx, sqlDB)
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
func appliedVersions(ctx context.Context, sqlDB *sql.DB) ([]int64, error) {
	rows, err := sqlDB.QueryContext(ctx, "SELECT version_id FROM goose_db_version")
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
func newProvider(sqlDB *sql.DB) (*goose.Provider, error) {
	sub, err := fs.Sub(sqlFS, "sql")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, sqlDB, sub)
}
