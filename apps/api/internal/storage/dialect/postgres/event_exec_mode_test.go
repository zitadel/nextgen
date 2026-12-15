//go:build postgres_integration

package postgres

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// With default_query_exec_mode=exec pgx encodes arguments without the
// statement's description, so the JSON columns must go out as JSON, not as
// bytea, or PostgreSQL rejects them as invalid JSON (22P02).
func TestEventStatements_InsertEvents_execMode(t *testing.T) {
	ctx := t.Context()
	config, err := pgxpool.ParseConfig(testPool.pool.Config().ConnString())
	require.NoError(t, err)
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := Config{Config: config}.Connect(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close(context.Background()) })
	stmts := pool.(*Pool).Statements()

	projectID := "proj-evt-exec-" + uniqueSuffix(t)
	require.NoError(t, testPool.CreateProject(ctx, newTestProject(projectID)))
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })

	newEvent := func(payload string) *domain.Event {
		return &domain.Event{
			ProjectID: projectID,
			EventType: domain.EventTypeUserCreated,
			Category:  domain.EventCategoryEntity,
			Payload:   json.RawMessage(payload),
			Metadata:  json.RawMessage(`{"k":"v"}`),
		}
	}

	solo := newEvent(`{"n":0}`)
	require.NoError(t, stmts.InsertEvent(ctx, solo), "single insert")

	batch := []*domain.Event{newEvent(`{"n":1}`), newEvent(`{"n":2}`)}
	require.NoError(t, stmts.InsertEvents(ctx, batch), "batch insert")

	for _, ev := range append([]*domain.Event{solo}, batch...) {
		got, err := testPool.GetEventByID(ctx, projectID, ev.ID)
		require.NoError(t, err)
		assert.JSONEq(t, string(ev.Payload), string(got.Payload))
		assert.JSONEq(t, `{"k":"v"}`, string(got.Metadata))
	}
}
