//go:build postgres_integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// Use a fresh connection for each mode so the first query must describe on
// a cache miss. Exercise both the pgx encodings and the event argument list.
func TestPGXQueryModes(t *testing.T) {
	for _, mode := range []pgx.QueryExecMode{pgx.QueryExecModeCacheDescribe, pgx.QueryExecModeExec} {
		t.Run(mode.String(), func(t *testing.T) {
			config := testPool.pool.Config()
			config.ConnConfig.DefaultQueryExecMode = mode
			config.MaxConns = 1
			pool, err := (Config{config}).Connect(t.Context())
			require.NoError(t, err)
			defer pool.Close(t.Context())

			spanExporter.Reset()
			ctx := sampledContext(t)
			client := traced(pool.(*Pool).pool)
			const query = "SELECT $1::text[], $2::jsonb[], $3::bytea[], $4::jsonb IS NULL, $5::timestamptz"
			keys := []string{"a,b", "quoted\"key"}
			values := []json.RawMessage{json.RawMessage(`{"key":"a,b"}`), json.RawMessage(`"雪"`)}
			hashes := [][]byte{{0, 255, 92}, nil}
			now := time.Now().UTC().Truncate(time.Microsecond)
			for range 2 {
				var gotKeys []string
				var gotValues []json.RawMessage
				var gotHashes [][]byte
				var null bool
				var stamp time.Time
				require.NoError(t, client.QueryRow(ctx, query, keys, values, hashes, json.RawMessage(nil), now).
					Scan(&gotKeys, &gotValues, &gotHashes, &null, &stamp))
				assert.Equal(t, keys, gotKeys)
				require.Len(t, gotValues, len(values))
				for i := range values {
					assert.JSONEq(t, string(values[i]), string(gotValues[i]))
				}
				assert.Equal(t, hashes, gotHashes)
				assert.True(t, null)
				assert.Equal(t, now, stamp)
			}
			var prepares, queries int
			for _, s := range spanExporter.GetSpans() {
				switch s.Name {
				case "pgx.prepare":
					prepares++
				case "pgx.query":
					queries++
				}
			}
			assert.Equal(t, 2, queries)
			if mode == pgx.QueryExecModeExec {
				assert.Zero(t, prepares)
			} else {
				assert.Equal(t, 1, prepares)
			}

			rollback := errors.New("discard fixture")
			err = withTransaction(ctx, client, func(ctx context.Context, tx queryExecutor) error {
				stmts := newStatements(tx)
				project := newTestProject(uniqueProjectID(t))
				if err := stmts.CreateProject(ctx, project); err != nil {
					return err
				}
				event := &domain.Event{
					ProjectID: project.ID, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity,
					Payload: json.RawMessage(`{"items":[null,"雪"]}`), Metadata: json.RawMessage(`{"count":1}`),
				}
				if err := stmts.InsertEvent(ctx, event); err != nil {
					return err
				}
				got, err := stmts.GetEventByID(ctx, project.ID, event.ID)
				if err != nil {
					return err
				}
				assert.JSONEq(t, string(event.Payload), string(got.Payload))
				assert.JSONEq(t, string(event.Metadata), string(got.Metadata))
				return rollback
			})
			require.ErrorIs(t, err, rollback)
		})
	}
}
