package cell

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPlacementFeedSkipsNoLateCommit runs against a real Postgres when
// ZITADEL_TEST_POSTGRES_URL names one. A placement whose transaction commits
// after a later one started must still reach a cell, and a cell must start
// over when the directory's epoch changes.
func TestPlacementFeedSkipsNoLateCommit(t *testing.T) {
	dsn := os.Getenv("ZITADEL_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("ZITADEL_TEST_POSTGRES_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer admin.Close()
	drop := `DROP TABLE IF EXISTS zitadel_nextgen.cell_directory, zitadel_nextgen.cell_directory_head,
		zitadel_nextgen.cell_placements, zitadel_nextgen.cell_placements_epoch;
		DROP SEQUENCE IF EXISTS zitadel_nextgen.cell_directory_seq`
	_, err = admin.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS zitadel_nextgen; `+drop)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), drop) })
	// One database holds both sides here: the control plane's directory and
	// the cell's placement copy, as each deploy's migrate makes them.
	require.NoError(t, migrate(ctx, Config{Cells: []string{"eu1"}, Directory: dsn}))
	require.NoError(t, migrate(ctx, Config{Self: "eu1", Directory: dsn}))

	dir := &Directory{dsn: dsn}
	require.NoError(t, dir.Put(ctx, "proj_a", "eu1"))

	// An unknown project is remembered as unknown, briefly, until written.
	got0, err := dir.Get(ctx, "proj_x")
	require.NoError(t, err)
	assert.Empty(t, got0)
	_, err = admin.Exec(ctx, `INSERT INTO zitadel_nextgen.cell_directory (project_id, cell, seq) VALUES ('proj_x', 'us1', 0)`)
	require.NoError(t, err)
	got0, _ = dir.Get(ctx, "proj_x")
	assert.Empty(t, got0, "a miss is not asked again within dirMissTTL")
	require.NoError(t, dir.Put(ctx, "proj_x", "eu1"))
	got0, _ = dir.Get(ctx, "proj_x")
	assert.Equal(t, "eu1", got0, "a write on this instance ends the miss")
	_, err = admin.Exec(ctx, `DELETE FROM zitadel_nextgen.cell_directory WHERE project_id = 'proj_x'`)
	require.NoError(t, err)

	// A writer that took its seq but has not committed yet, as Put does.
	tx, err := admin.Begin(ctx)
	require.NoError(t, err)
	var lateSeq int64
	require.NoError(t, tx.QueryRow(ctx, `UPDATE zitadel_nextgen.cell_directory_head SET seq = seq + 1 WHERE id RETURNING seq`).Scan(&lateSeq))
	_, err = tx.Exec(ctx, `INSERT INTO zitadel_nextgen.cell_directory (project_id, cell, jurisdiction, seq) VALUES ('proj_late', 'us1', 'US', $1)`, lateSeq)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- dir.Put(ctx, "proj_b", "us1") }()
	select {
	case err := <-done:
		t.Fatalf("a second writer went ahead of an open one: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	got, epoch, err := dir.Since(ctx, 0, feedPage)
	require.NoError(t, err)
	require.NotEmpty(t, epoch)
	assert.Equal(t, []string{"proj_a"}, projectsOf(got))
	require.NoError(t, tx.Commit(ctx))
	require.NoError(t, <-done)

	got, _, err = dir.Since(ctx, 0, feedPage)
	require.NoError(t, err)
	assert.Equal(t, []string{"proj_a", "proj_late", "proj_b"}, projectsOf(got), "seq order is commit order")

	// A cell reads the feed through the control plane's handler.
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	srv := httptest.NewServer(&controlPlane{cfg: cp, dir: dir})
	defer srv.Close()
	p := &Placements{cfg: Config{Self: "eu1", HopKey: cp.hopKey("eu1"), Base: srv.URL}, dsn: dsn, cells: map[string]Placement{}}
	pl, ok := p.Lookup(ctx, "proj_b")
	require.True(t, ok)
	assert.Equal(t, "us1", pl.Cell)
	assert.Equal(t, epoch, p.epoch)

	// The directory is made anew (restored, lower seqs): the cell starts over.
	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_directory_head SET epoch = 'restored', seq = 1;
		DELETE FROM zitadel_nextgen.cell_directory WHERE project_id = 'proj_b';
		UPDATE zitadel_nextgen.cell_directory SET seq = 1 WHERE project_id IN ('proj_a', 'proj_late')`)
	require.NoError(t, err)
	require.NoError(t, dir.Put(ctx, "proj_c", "us1"))
	p.refresh(ctx)
	assert.Equal(t, "restored", p.epoch)
	_, ok = p.cells["proj_b"]
	assert.False(t, ok, "a placement of the old directory is gone")
	assert.Equal(t, "us1", p.cells["proj_c"].Cell, "seq 2 is read although the cursor was past it")
	assert.Equal(t, "eu1", p.cells["proj_a"].Cell)
	var stored string
	require.NoError(t, admin.QueryRow(ctx, `SELECT epoch FROM zitadel_nextgen.cell_placements_epoch`).Scan(&stored))
	assert.Equal(t, "restored", stored)

	// A cold instance takes the epoch from its own database.
	cold := &Placements{cfg: p.cfg, dsn: dsn, cells: map[string]Placement{}}
	_, err = cold.open(ctx)
	require.NoError(t, err)
	assert.Equal(t, "restored", cold.epoch)
	assert.Len(t, cold.cells, 3)
}

func projectsOf(ps []Placement) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ProjectID
	}
	return out
}
