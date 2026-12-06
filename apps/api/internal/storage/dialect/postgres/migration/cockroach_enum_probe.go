package migration

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"time"
)

// probeCockroachEnumBump is a one-off experiment (CockroachDB POC, Dec 2026),
// to be removed once read: a schema change that adds a region-typed column
// writes the region enum's descriptor too, and from the build it has hung
// waiting for every SQL pod to drop the enum's old version, while the same
// change from the Cloud console takes under a second. It adds and drops such
// a column on a throwaway table outside the app's schema, through the hung-
// step guard, so the build log shows how long each took, the gateway region,
// and, if one hangs, who holds the old version. Nothing reads the table; a
// failure is logged and never fails the build. It runs only in a build (CI
// set, as Vercel sets it), never when a server migrates at start.
func probeCockroachEnumBump(ctx context.Context, db *sql.DB, conn *sql.Conn) {
	if os.Getenv("CI") == "" {
		return
	}
	const table = "defaultdb.public.zitadel_nextgen_enum_probe"
	col := fmt.Sprintf("build_%d", time.Now().Unix())
	for _, stmt := range []string{
		"CREATE TABLE IF NOT EXISTS " + table + " (id INT8 PRIMARY KEY)",
		"ALTER TABLE " + table + " ADD COLUMN " + col + " public.crdb_internal_region",
		"ALTER TABLE " + table + " DROP COLUMN " + col,
	} {
		start := time.Now()
		err := execCockroachStep(ctx, db, conn, stmt)
		slog.WarnContext(ctx, "cockroach enum probe", "statement", stmt, "duration", time.Since(start).String(), "error", fmt.Sprint(err))
		if err != nil {
			return
		}
	}
}
