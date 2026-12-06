package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/zitadel/nextgen/internal/storage/database"
)

// CockroachDDLProbe is a one-off experiment (CockroachDB POC, 2026-12-06), to
// be removed once read. It asks why build migrations hung: it adds and drops
// a column typed with the region enum on a throwaway table next to the live
// preview (defaultdb.public.zitadel_nextgen_enum_probe), so the change waits
// for every SQL pod to drop the enum's old version, as the Dec 6 migration
// did. holdFor > 0 first opens a transaction on another connection that reads
// a regional table (so it leases the enum) and keeps it busy for that long.
// Each step is logged and written to defaultdb.public.zitadel_nextgen_ddl_probe,
// because the run outlasts the caller's HTTP timeout. Nothing reads either
// table.
// probeLabel limits labels to short slugs, so a label is safe to log.
var probeLabel = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func CockroachDDLProbe(ctx context.Context, p database.Pool, label string, holdFor time.Duration) {
	if !probeLabel.MatchString(label) {
		slog.WarnContext(ctx, "cockroach ddl probe: label must match ^[a-z0-9-]{1,32}$")
		return
	}
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		slog.WarnContext(ctx, "cockroach ddl probe: not CockroachDB")
		return
	}
	const (
		probeTable   = "defaultdb.public.zitadel_nextgen_enum_probe"
		resultsTable = "defaultdb.public.zitadel_nextgen_ddl_probe"
	)
	conn, err := pp.pool.Acquire(ctx)
	if err != nil {
		slog.WarnContext(ctx, "cockroach ddl probe: acquire", "error", err)
		return
	}
	defer conn.Release()
	var gateway string
	_ = conn.QueryRow(ctx, "SELECT gateway_region()").Scan(&gateway)
	record := func(step string, took time.Duration, err error) {
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		slog.WarnContext(ctx, "cockroach ddl probe", "label", label, "step", step, "gateway_region", gateway,
			"hold", holdFor.String(), "duration", took.String(), "error", msg)
		_, _ = pp.pool.Exec(context.WithoutCancel(ctx), "INSERT INTO "+resultsTable+
			" (label, step, gateway, hold_s, duration_ms, error) VALUES ($1, $2, $3, $4, $5, $6)",
			label, step, gateway, int(holdFor.Seconds()), took.Milliseconds(), msg)
	}
	for _, stmt := range []string{
		"CREATE TABLE IF NOT EXISTS " + resultsTable + " (at TIMESTAMPTZ NOT NULL DEFAULT now(), label STRING NOT NULL, step STRING NOT NULL, gateway STRING, hold_s INT8, duration_ms INT8, error STRING, PRIMARY KEY (label, at, step))",
		"CREATE TABLE IF NOT EXISTS " + probeTable + " (id INT8 PRIMARY KEY)",
	} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			slog.WarnContext(ctx, "cockroach ddl probe: setup", "statement", stmt, "error", err)
			return
		}
	}

	// A caller that times out may retry the request; run each label once.
	var seen bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+resultsTable+" WHERE label = $1)", label).Scan(&seen); err != nil || seen {
		slog.WarnContext(ctx, "cockroach ddl probe: label already ran", "label", label)
		return
	}
	record("start", 0, nil)

	holdDone := make(chan struct{})
	if holdFor > 0 {
		holder, err := pp.pool.Acquire(ctx)
		if err != nil {
			record("hold: acquire", 0, err)
			return
		}
		tx, err := holder.Begin(ctx)
		if err != nil {
			holder.Release()
			record("hold: begin", 0, err)
			return
		}
		// Reading a regional table resolves its home_region column, which
		// leases the region enum for the transaction's life.
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM (SELECT 1 FROM zitadel_nextgen.users WHERE home_region = 'aws-eu-central-1' LIMIT 1) AS x").Scan(&n); err != nil {
			_ = tx.Rollback(ctx)
			holder.Release()
			record("hold: read", 0, err)
			return
		}
		record("hold: started", 0, nil)
		go func() {
			defer close(holdDone)
			defer holder.Release()
			start := time.Now()
			// A statement every 5 s, so the idle-in-transaction timeout (30 s)
			// does not end it: a busy request transaction, not an idle one.
			for time.Since(start) < holdFor {
				time.Sleep(5 * time.Second)
				if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
					record("hold: kept", time.Since(start), err)
					_ = tx.Rollback(ctx)
					return
				}
			}
			err := tx.Rollback(ctx)
			record("hold: ended", time.Since(start), err)
		}()
		time.Sleep(time.Second)
	} else {
		close(holdDone)
	}

	col := fmt.Sprintf("c_%d", time.Now().UnixNano())
	for _, step := range []struct{ name, stmt string }{
		{"add region column", "ALTER TABLE " + probeTable + " ADD COLUMN " + col + " public.crdb_internal_region"},
		{"drop region column", "ALTER TABLE " + probeTable + " DROP COLUMN " + col},
		{"add text column", "ALTER TABLE " + probeTable + " ADD COLUMN " + col + "_t STRING"},
		{"drop text column", "ALTER TABLE " + probeTable + " DROP COLUMN " + col + "_t"},
	} {
		start := time.Now()
		_, err := conn.Exec(ctx, step.stmt)
		record(step.name, time.Since(start), err)
		if err != nil {
			break
		}
	}
	<-holdDone
	record("done", 0, nil)
}

// CockroachDDLProbeResults returns the probe's recorded steps, newest first.
func CockroachDDLProbeResults(ctx context.Context, p database.Pool) ([]map[string]any, error) {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return nil, fmt.Errorf("not CockroachDB")
	}
	rows, err := pp.pool.Query(ctx, "SELECT at::STRING, label, step, gateway, hold_s, duration_ms, COALESCE(error, '') FROM defaultdb.public.zitadel_nextgen_ddl_probe ORDER BY at DESC LIMIT 100")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var at, label, step, gateway, msg string
		var hold, ms int64
		if err := rows.Scan(&at, &label, &step, &gateway, &hold, &ms, &msg); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"at": at, "label": label, "step": step, "gateway": gateway, "hold_s": hold, "ms": ms, "error": msg})
	}
	return out, rows.Err()
}
