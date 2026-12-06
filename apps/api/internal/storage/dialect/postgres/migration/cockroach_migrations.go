package migration

import (
	"bytes"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// cockroachBaselineVersion is the last goose version the CockroachDB
// baseline stands for: a database made from it records every version up to
// this one as applied, and runs the ones after it as migrations.
const cockroachBaselineVersion int64 = 68

//go:embed cockroach/sql
var cockroachFiles embed.FS

// crdbSameMarker in a Postgres migration says it runs unchanged on
// CockroachDB.
const crdbSameMarker = "-- crdb: same"

var migrationVersionRE = regexp.MustCompile(`^(\d+)_.*\.sql$`)

// cockroachMigrations is the goose history CockroachDB runs: the Postgres
// files up to the baseline (recorded, never run), and after it each
// version's file under cockroach/sql, or the Postgres file when it is marked
// crdbSameMarker. A later version with neither is an error, so that no
// Postgres-only DDL reaches CockroachDB unread.
func cockroachMigrations() (fs.FS, error) {
	pg, err := fs.Sub(sqlFiles, "sql")
	if err != nil {
		return nil, err
	}
	crdb, err := fs.Sub(cockroachFiles, "cockroach/sql")
	if err != nil {
		return nil, err
	}
	own := map[int64]string{}
	crdbEntries, err := fs.ReadDir(crdb, ".")
	if err != nil {
		return nil, err
	}
	for _, e := range crdbEntries {
		m := migrationVersionRE.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		v, _ := strconv.ParseInt(m[1], 10, 64)
		if v <= cockroachBaselineVersion {
			return nil, fmt.Errorf("cockroach/sql/%s: version %d is part of the baseline (%d); give it the next free version", e.Name(), v, cockroachBaselineVersion)
		}
		own[v] = e.Name()
	}
	out := fstest.MapFS{}
	pgEntries, err := fs.ReadDir(pg, ".")
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, e := range pgEntries {
		m := migrationVersionRE.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		v, _ := strconv.ParseInt(m[1], 10, 64)
		seen[v] = true
		if name, ok := own[v]; ok {
			data, err := fs.ReadFile(crdb, name)
			if err != nil {
				return nil, err
			}
			out[name] = &fstest.MapFile{Data: data}
			continue
		}
		data, err := fs.ReadFile(pg, e.Name())
		if err != nil {
			return nil, err
		}
		if v > cockroachBaselineVersion && !bytes.Contains(data, []byte(crdbSameMarker)) {
			return nil, fmt.Errorf("migration %s has no CockroachDB version: add cockroach/sql/%s, or the line %q when it runs unchanged there", e.Name(), e.Name(), crdbSameMarker)
		}
		out[e.Name()] = &fstest.MapFile{Data: data}
	}
	for v, name := range own {
		if !seen[v] {
			return nil, fmt.Errorf("cockroach/sql/%s has no Postgres migration of version %d", name, v)
		}
	}
	return out, nil
}

// newCockroachProvider is newProvider over cockroachMigrations.
func newCockroachProvider(db *sql.DB, locker lock.SessionLocker) (*goose.Provider, error) {
	migrations, err := cockroachMigrations()
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectPostgres, db, migrations,
		goose.WithTableName(SchemaName+".goose_db_version"),
		goose.WithSessionLocker(locker),
	)
}

// lintCockroachMigration reports what a migration under cockroach/sql must
// not do (cockroach/sql/README.md).
func lintCockroachMigration(name, body string) []string {
	var problems []string
	if !strings.Contains(body, "-- +goose NO TRANSACTION") {
		problems = append(problems, name+": needs -- +goose NO TRANSACTION")
	}
	up, _, _ := strings.Cut(body, "-- +goose Down")
	var stmts []string
	for _, s := range splitSQL(up) {
		if strings.TrimSpace(s) != "" {
			stmts = append(stmts, s)
		}
	}
	if len(stmts) != 1 {
		problems = append(problems, fmt.Sprintf("%s: holds %d statements in Up; one schema change per file", name, len(stmts)))
	}
	upper := strings.ToUpper(up)
	for _, forbidden := range []string{"SET LOCALITY", "ALTER PRIMARY KEY", "CRDB_INTERNAL_REGION", "ADD REGION", "DROP REGION", "SUPER REGION"} {
		if strings.Contains(upper, forbidden) && !strings.Contains(body, "-- crdb: rewrite-ok:") {
			problems = append(problems, fmt.Sprintf("%s: %s changes placement on a table that serves; make a new table, or explain with -- crdb: rewrite-ok: <reason>", name, forbidden))
		}
	}
	for _, create := range regexp.MustCompile(`(?is)CREATE TABLE.*?;`).FindAllString(up, -1) {
		if !strings.Contains(strings.ToUpper(create), "LOCALITY") {
			problems = append(problems, name+": CREATE TABLE without LOCALITY; name its placement where it is made")
		}
	}
	return problems
}
