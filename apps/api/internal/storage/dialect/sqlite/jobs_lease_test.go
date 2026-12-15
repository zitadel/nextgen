//go:build sqlite_integration

package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// A lease-checked call that waits for the pool's only connection must judge
// the lease by the time it gets the connection, not the time it was called:
// a lease that expired meanwhile belongs to the next Take (ADR 065 §3).
func TestJobStatements_LeaseCheckedAfterConnectionWait(t *testing.T) {
	const lease = 300 * time.Millisecond
	tests := []struct {
		name string
		call func(ctx context.Context, s jobStatements, id, token string) (bool, error)
	}{
		{"Complete", func(ctx context.Context, s jobStatements, id, token string) (bool, error) {
			return s.Complete(ctx, id, token)
		}},
		{"Fail", func(ctx context.Context, s jobStatements, id, token string) (bool, error) {
			return s.Fail(ctx, id, token, errors.New("late"), time.Millisecond)
		}},
		{"Heartbeat", func(ctx context.Context, s jobStatements, id, token string) (bool, error) {
			return s.Heartbeat(ctx, id, token, time.Minute)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			dbPool, err := Config{Path: filepath.Join(t.TempDir(), "jobs.db")}.Connect(ctx)
			require.NoError(t, err)
			p := dbPool.(*Pool)
			t.Cleanup(func() { _ = p.Close(context.Background()) })
			require.NoError(t, p.Migrate(ctx))

			name := "work." + tt.name
			job, err := p.Enqueue(ctx, &domain.Job{Name: name, RunAt: time.Now().UTC().Add(-time.Second)})
			require.NoError(t, err)
			taken, _, err := p.Take(ctx, 1, "worker", lease, []string{name})
			require.NoError(t, err)
			require.Len(t, taken, 1)
			token := taken[0].LeaseToken

			// Hold the only connection while the call starts, and release it
			// once the lease has expired.
			conn, err := p.sqlDB.Conn(ctx)
			require.NoError(t, err)
			type result struct {
				applied bool
				err     error
			}
			done := make(chan result, 1)
			go func() {
				applied, err := tt.call(ctx, p.jobStatements, job.ID, token)
				done <- result{applied, err}
			}()
			time.Sleep(2 * lease)
			require.NoError(t, conn.Close())

			got := <-done
			require.NoError(t, got.err)
			assert.False(t, got.applied, "%s applied to a lease that expired while it waited for the connection", tt.name)

			again, _, err := p.Take(ctx, 1, "worker-2", time.Minute, []string{name})
			require.NoError(t, err)
			require.Len(t, again, 1, "Take must reclaim the expired lease")
			assert.Equal(t, job.ID, again[0].Job.ID)
			assert.NotEqual(t, token, again[0].LeaseToken)
		})
	}
}
