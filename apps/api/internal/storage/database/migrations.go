package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrSchemaBehind marks a database that lacks migrations the build embeds.
var ErrSchemaBehind = errors.New("the database lacks migrations this build ships")

// CompareMigrations returns ErrSchemaBehind when a version the build embeds
// is not among the applied ones, a gap below the newest included. Applied
// versions the build does not know are fine: a newer release migrated them,
// and the release before it keeps serving on them.
func CompareMigrations(embedded, applied []int64) error {
	done := make(map[int64]bool, len(applied))
	var current int64
	for _, v := range applied {
		done[v] = true
		current = max(current, v)
	}
	var missing []string
	var target int64
	for _, v := range embedded {
		target = max(target, v)
		if !done[v] {
			missing = append(missing, strconv.FormatInt(v, 10))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if len(missing) > 5 {
		missing = append(missing[:5], "...")
	}
	return fmt.Errorf("%w: it is at migration %d and lacks %s, this build needs %d; run the migrate command first",
		ErrSchemaBehind, current, strings.Join(missing, ", "), target)
}

// AppliedMigrations reads the versions goose recorded with query, which
// selects version_id from the dialect's version table. Goose counts every
// row as applied (a down migration deletes its row), and so does this.
func AppliedMigrations(ctx context.Context, db *sql.DB, query string) ([]int64, error) {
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
