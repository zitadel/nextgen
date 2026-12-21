//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// TestCellOutboxStatements pins a cell's outbox (ADR 103 §4): items come out
// in order once due, a newer item of a key replaces the waiting one under a
// new revision, a failed attempt defers it, and only the revision read is
// deleted. The outbox belongs to no project, so the test runs alone.
func TestCellOutboxStatements(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		now := time.Now().UTC().Truncate(time.Millisecond)
		// Far in the future, so items other runs left due earlier sort first
		// and are none of this test's.
		at := now.Add(1000 * time.Hour)
		project := "proj_tcell_" + uniqueCellID()
		item := func(kind domain.CellOutboxKind, key string, payload any) *domain.CellOutboxItem {
			t.Helper()
			i, err := domain.NewCellOutboxItem(kind, key, project, payload, at)
			require.NoError(t, err)
			return i
		}
		var mine []*domain.CellOutboxItem
		t.Cleanup(func() {
			for _, i := range mine {
				_, _ = d.stmts.DeleteCellOutbox(context.Background(), i.Seq, i.Revision+10)
			}
		})
		list := func(now time.Time) []*domain.CellOutboxItem {
			t.Helper()
			due, err := d.stmts.ListDueCellOutbox(ctx, now, 1000)
			require.NoError(t, err)
			var own []*domain.CellOutboxItem
			for _, i := range due {
				if i.ProjectID == project {
					own = append(own, i)
				}
			}
			return own
		}

		summary := item(domain.CellOutboxSummary, project, map[string]string{"name": "first"})
		require.NoError(t, d.stmts.EnqueueCellOutbox(ctx, summary))
		event := item(domain.CellOutboxEvent, "evt_1"+project, map[string]string{"id": "evt_1"})
		require.NoError(t, d.stmts.EnqueueCellOutbox(ctx, event))
		mine = append(mine, summary, event)
		assert.Positive(t, summary.Seq)
		assert.Greater(t, event.Seq, summary.Seq)
		assert.Equal(t, int64(1), summary.Revision)

		assert.Empty(t, list(at.Add(-time.Second)), "nothing is due before its time")
		due := list(at)
		require.Len(t, due, 2)
		assert.Equal(t, []int64{summary.Seq, event.Seq}, []int64{due[0].Seq, due[1].Seq})
		assert.Equal(t, domain.CellOutboxSummary, due[0].Kind)
		assert.JSONEq(t, `{"name":"first"}`, string(due[0].Payload))
		assert.Equal(t, at, due[0].NextAttemptAt.UTC())

		// A failed attempt defers the item.
		require.NoError(t, d.stmts.DeferCellOutbox(ctx, summary.Seq, summary.Revision, at.Add(time.Minute), "the platform answered 502"))
		due = list(at)
		require.Len(t, due, 1)
		assert.Equal(t, event.Seq, due[0].Seq)
		due = list(at.Add(time.Minute))
		require.Len(t, due, 2)
		assert.Equal(t, 1, due[0].Attempts)
		assert.Equal(t, "the platform answered 502", due[0].LastError)

		// A newer summary replaces it while a send of the old one is under
		// way: that send's delete leaves the newer one.
		newer := item(domain.CellOutboxSummary, project, map[string]string{"name": "second"})
		require.NoError(t, d.stmts.EnqueueCellOutbox(ctx, newer))
		assert.Equal(t, summary.Seq, newer.Seq)
		assert.Equal(t, int64(2), newer.Revision)
		deleted, err := d.stmts.DeleteCellOutbox(ctx, summary.Seq, summary.Revision)
		require.NoError(t, err)
		assert.False(t, deleted)
		due = list(at)
		require.Len(t, due, 2)
		var payload map[string]string
		require.NoError(t, json.Unmarshal(due[0].Payload, &payload))
		assert.Equal(t, "second", payload["name"])
		assert.Zero(t, due[0].Attempts, "a replaced item starts over")
		assert.Empty(t, due[0].LastError)

		for _, i := range []*domain.CellOutboxItem{newer, event} {
			deleted, err := d.stmts.DeleteCellOutbox(ctx, i.Seq, i.Revision)
			require.NoError(t, err)
			assert.True(t, deleted)
		}
		assert.Empty(t, list(at.Add(time.Hour)))
	})
}
