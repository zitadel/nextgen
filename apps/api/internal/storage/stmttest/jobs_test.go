//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func uniqueJobName(t *testing.T, kind string) string {
	t.Helper()
	return fmt.Sprintf("%s.%s.%d", kind, strings.ReplaceAll(t.Name(), "/", "_"), time.Now().UnixNano())
}

func TestJobStatements_Enqueue(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "email.send")
		job, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			Payload:     []byte(`{"to":"a@b.c"}`),
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)
		require.NotNil(t, job)
		assert.True(t, domain.PrefixJob.Matches(job.ID), "id %q", job.ID)
		assert.Equal(t, domain.JobStatusPending, job.Status)
		assert.Equal(t, name, job.Name)
	})
}

func TestJobStatements_Enqueue_Rollback(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "email.send")
		err := d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			_, err := tx.Statements().Enqueue(ctx, &domain.Job{
				Name:  name,
				RunAt: time.Now().UTC().Add(-time.Second),
			})
			require.NoError(t, err)
			return errors.New("rollback")
		})
		require.Error(t, err)

		results, _, err := d.stmts.Take(t.Context(), 10, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		assert.Empty(t, results)
	})
}

func TestJobStatements_Enqueue_UniqueKeyKeepWinner(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "email.send")
		key := name + ":user-1:welcome"
		first, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			UniqueKey:   &key,
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)

		second, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			UniqueKey:   &key,
			Payload:     []byte("other"),
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)
		require.NotNil(t, second)
		assert.Equal(t, first.ID, second.ID)

		results, _, err := d.stmts.Take(t.Context(), 10, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, results, 1)
		assert.Equal(t, first.ID, results[0].Job.ID)
	})
}

func TestJobStatements_Enqueue_EmptyUniqueKeyKeepWinner(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "email.send")
		empty := ""
		first, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			UniqueKey:   &empty,
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)

		second, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			UniqueKey:   &empty,
			Payload:     []byte("other"),
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)
		require.NotNil(t, second)
		assert.Equal(t, first.ID, second.ID, "non-nil empty unique_key must keep the live winner")
	})
}

func TestJobStatements_Enqueue_UniqueKeyAfterDone(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "email.send")
		key := name + ":again"
		first, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			UniqueKey:   &key,
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)

		taken, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, taken, 1)
		applied, err := d.stmts.Complete(t.Context(), taken[0].Job.ID, taken[0].LeaseToken)
		require.NoError(t, err)
		assert.True(t, applied)

		second, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			UniqueKey:   &key,
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)
		assert.NotEqual(t, first.ID, second.ID)
		assert.Equal(t, domain.JobStatusPending, second.Status)

		n, err := d.stmts.DeleteCompleted(t.Context(), time.Now().UTC().Add(time.Hour))
		require.NoError(t, err)
		assert.GreaterOrEqual(t, n, int64(1))
	})
}

func TestJobStatements_SetPeriodic(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "sessions.gc")
		period := time.Minute
		runAt := time.Now().UTC().Add(-time.Second)
		sch, err := d.stmts.SetPeriodic(t.Context(), name, period, domain.PeriodicOpts{RunAt: &runAt})
		require.NoError(t, err)
		require.NotNil(t, sch)
		assert.True(t, domain.PrefixJobSchedule.Matches(sch.ID), "id %q", sch.ID)
		assert.Equal(t, name, sch.Name)
		assert.Equal(t, period, sch.Period)
	})
}

func TestJobStatements_SetPeriodic_NoClobberLiveLease(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "sessions.gc")
		runAt := time.Now().UTC().Add(-time.Second)
		first, err := d.stmts.SetPeriodic(t.Context(), name, time.Minute, domain.PeriodicOpts{RunAt: &runAt})
		require.NoError(t, err)

		taken, _, err := d.stmts.Take(t.Context(), 1, "worker-a", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, taken, 1)
		require.NotNil(t, taken[0].Schedule)
		leasedRunAt := taken[0].Schedule.RunAt
		leasedToken := taken[0].LeaseToken
		require.NotEmpty(t, leasedToken)

		updated, err := d.stmts.SetPeriodic(t.Context(), name, 5*time.Minute, domain.PeriodicOpts{})
		require.NoError(t, err)
		assert.Equal(t, 5*time.Minute, updated.Period)
		assert.Equal(t, first.ID, updated.ID)
		require.NotNil(t, updated.LeaseToken)
		assert.Equal(t, leasedToken, *updated.LeaseToken)
		assert.WithinDuration(t, leasedRunAt, updated.RunAt, time.Second)
	})
}

// A shorter period takes effect at once: a schedule set again with one runs
// within the new period, not at the run the old one planned. A longer one
// leaves the planned run where it was.
func TestJobStatements_SetPeriodic_ShorterPeriodMovesTheNextRun(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "cell.unclaimed_deletion")
		_, err := d.stmts.SetPeriodic(t.Context(), name, time.Hour, domain.PeriodicOpts{})
		require.NoError(t, err)

		shorter, err := d.stmts.SetPeriodic(t.Context(), name, 15*time.Second, domain.PeriodicOpts{})
		require.NoError(t, err)
		assert.WithinDuration(t, time.Now().Add(15*time.Second), shorter.RunAt, 5*time.Second)

		longer, err := d.stmts.SetPeriodic(t.Context(), name, 2*time.Hour, domain.PeriodicOpts{})
		require.NoError(t, err)
		assert.WithinDuration(t, shorter.RunAt, longer.RunAt, time.Millisecond, "a longer period keeps the planned run")
	})
}

func TestJobStatements_Take_SharedRunAtPrefersOlderSchedule(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		schedName := uniqueJobName(t, "sessions.gc")
		jobName := uniqueJobName(t, "email.send")
		older := time.Now().UTC().Add(-2 * time.Minute)
		newer := time.Now().UTC().Add(-time.Minute)

		sch, err := d.stmts.SetPeriodic(t.Context(), schedName, time.Minute, domain.PeriodicOpts{RunAt: &older})
		require.NoError(t, err)
		_, err = d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        jobName,
			RunAt:       newer,
			MaxAttempts: 5,
		})
		require.NoError(t, err)

		taken, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{schedName, jobName})
		require.NoError(t, err)
		require.Len(t, taken, 1)
		require.NotNil(t, taken[0].Schedule, "older schedule must win over newer queued job")
		assert.Equal(t, sch.ID, taken[0].Schedule.ID)
		assert.Nil(t, taken[0].Job)
	})
}

func TestJobStatements_Take_LeaseAndAllowlist(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		allowed := uniqueJobName(t, "sessions.gc")
		blocked := uniqueJobName(t, "future.job")
		_, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:  allowed,
			RunAt: time.Now().UTC().Add(-time.Second),
		})
		require.NoError(t, err)
		_, err = d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:  blocked,
			RunAt: time.Now().UTC().Add(-time.Second),
		})
		require.NoError(t, err)

		empty, _, err := d.stmts.Take(t.Context(), 10, "worker", 30*time.Second, nil)
		require.NoError(t, err)
		for _, r := range empty {
			assert.True(t, r.DeadOnTake, "empty allowlist must not lease for Perform")
		}

		taken, _, err := d.stmts.Take(t.Context(), 10, "worker", 30*time.Second, []string{allowed})
		require.NoError(t, err)
		require.Len(t, taken, 1)
		require.NotNil(t, taken[0].Job)
		assert.False(t, taken[0].DeadOnTake)
		assert.Equal(t, allowed, taken[0].Job.Name)
		assert.Equal(t, domain.JobStatusLeased, taken[0].Job.Status)
		assert.NotEmpty(t, taken[0].LeaseToken)
		require.NotNil(t, taken[0].Job.LeaseUntil)
		assert.True(t, taken[0].Job.LeaseUntil.After(time.Now().UTC()))

		still, _, err := d.stmts.Take(t.Context(), 10, "worker", 30*time.Second, []string{blocked})
		require.NoError(t, err)
		require.Len(t, still, 1)
		assert.Equal(t, blocked, still[0].Job.Name)
	})
}

func TestJobStatements_Take_ReclaimExpiredLease(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "work")
		_, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:  name,
			RunAt: time.Now().UTC().Add(-time.Second),
		})
		require.NoError(t, err)

		first, _, err := d.stmts.Take(t.Context(), 1, "worker-a", time.Millisecond, []string{name})
		require.NoError(t, err)
		require.Len(t, first, 1)
		oldToken := first[0].LeaseToken

		time.Sleep(20 * time.Millisecond)

		second, _, err := d.stmts.Take(t.Context(), 1, "worker-b", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, second, 1)
		assert.NotEqual(t, oldToken, second[0].LeaseToken)

		applied, err := d.stmts.Complete(t.Context(), second[0].Job.ID, oldToken)
		require.NoError(t, err)
		assert.False(t, applied, "wrong lease_token must be a no-op")
		applied, err = d.stmts.Complete(t.Context(), second[0].Job.ID, second[0].LeaseToken)
		require.NoError(t, err)
		assert.True(t, applied)
	})
}

func TestJobStatements_Take_NotAfterDead(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "work")
		past := time.Now().UTC().Add(-time.Minute)
		_, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:     name,
			RunAt:    past,
			NotAfter: &past,
		})
		require.NoError(t, err)

		results, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, results, 1)
		assert.True(t, results[0].DeadOnTake)
		require.NotNil(t, results[0].Job)
		assert.Equal(t, domain.JobStatusDead, results[0].Job.Status)
		require.NotNil(t, results[0].Job.CompletedAt)
	})
}

func TestJobStatements_Take_ReturnsDBNow(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "work")
		_, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:  name,
			RunAt: time.Now().UTC().Add(-time.Second),
		})
		require.NoError(t, err)

		before := time.Now().UTC().Add(-time.Second)
		taken, dbNow, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		after := time.Now().UTC().Add(time.Second)
		require.NoError(t, err)
		require.Len(t, taken, 1)
		require.False(t, dbNow.IsZero(), "Take must return the database clock")
		assert.False(t, dbNow.Before(before), "db now %v before host floor %v", dbNow, before)
		assert.False(t, dbNow.After(after), "db now %v after host ceiling %v", dbNow, after)
	})
}

func TestJobStatements_Take_IgnoresTerminalAndRespectsLimit(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "work")
		for i := 0; i < 3; i++ {
			_, err := d.stmts.Enqueue(t.Context(), &domain.Job{
				Name:  name,
				RunAt: time.Now().UTC().Add(-time.Second),
			})
			require.NoError(t, err)
		}
		first, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, first, 1)
		applied, err := d.stmts.Complete(t.Context(), first[0].Job.ID, first[0].LeaseToken)
		require.NoError(t, err)
		assert.True(t, applied)

		second, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, second, 1)
		assert.NotEqual(t, first[0].Job.ID, second[0].Job.ID)
	})
}

func TestJobStatements_Enqueue_DefaultMaxAttempts(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "email.send")
		job, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:  name,
			RunAt: time.Now().UTC().Add(-time.Second),
			// MaxAttempts omitted (0) — must persist ADR default, not unlimited.
		})
		require.NoError(t, err)
		require.NotNil(t, job)
		assert.Equal(t, domain.JobDefaultMaxAttempts, job.MaxAttempts)
	})
}

func TestJobStatements_HeartbeatCompleteFail(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "work")
		_, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)

		taken, _, err := d.stmts.Take(t.Context(), 1, "worker", time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, taken, 1)
		job := taken[0].Job
		token := taken[0].LeaseToken

		applied, err := d.stmts.Heartbeat(t.Context(), job.ID, "OLD", 30*time.Second)
		require.NoError(t, err)
		assert.False(t, applied, "wrong token must not renew")
		applied, err = d.stmts.Heartbeat(t.Context(), job.ID, token, 30*time.Second)
		require.NoError(t, err)
		assert.True(t, applied)
		applied, err = d.stmts.Complete(t.Context(), job.ID, token)
		require.NoError(t, err)
		assert.True(t, applied)

		n, err := d.stmts.DeleteCompleted(t.Context(), time.Now().UTC().Add(time.Hour))
		require.NoError(t, err)
		assert.GreaterOrEqual(t, n, int64(1))
	})
}

func TestJobStatements_ExpiredLease_TokenNoOp(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "work")
		_, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 5,
		})
		require.NoError(t, err)

		taken, _, err := d.stmts.Take(t.Context(), 1, "worker", 20*time.Millisecond, []string{name})
		require.NoError(t, err)
		require.Len(t, taken, 1)
		id, token := taken[0].Job.ID, taken[0].LeaseToken

		time.Sleep(40 * time.Millisecond)

		// Matching token after lease_until must not revive or settle (ADR 065).
		applied, err := d.stmts.Heartbeat(t.Context(), id, token, 30*time.Second)
		require.NoError(t, err)
		assert.False(t, applied, "Heartbeat after lease expiry must be a no-op")
		applied, err = d.stmts.Complete(t.Context(), id, token)
		require.NoError(t, err)
		assert.False(t, applied, "Complete after lease expiry must be a no-op")
		applied, err = d.stmts.Fail(t.Context(), id, token, errors.New("late"), time.Second)
		require.NoError(t, err)
		assert.False(t, applied, "Fail after lease expiry must be a no-op")

		// Take can reclaim with a new token.
		again, _, err := d.stmts.Take(t.Context(), 1, "worker-2", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, again, 1)
		assert.Equal(t, id, again[0].Job.ID)
		assert.NotEqual(t, token, again[0].LeaseToken)
	})
}

func TestJobStatements_Fail_RetryThenDead(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "work")
		_, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:        name,
			RunAt:       time.Now().UTC().Add(-time.Second),
			MaxAttempts: 2,
		})
		require.NoError(t, err)

		first, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, first, 1)
		applied, err := d.stmts.Fail(t.Context(), first[0].Job.ID, first[0].LeaseToken, errors.New("boom"), time.Millisecond)
		require.NoError(t, err)
		assert.True(t, applied)

		time.Sleep(5 * time.Millisecond)
		second, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, second, 1)
		assert.Equal(t, 1, second[0].Job.Attempt)
		applied, err = d.stmts.Fail(t.Context(), second[0].Job.ID, second[0].LeaseToken, errors.New("boom"), time.Millisecond)
		require.NoError(t, err)
		assert.True(t, applied)

		third, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		assert.Empty(t, third)

		n, err := d.stmts.DeleteCompleted(t.Context(), time.Now().UTC().Add(time.Hour))
		require.NoError(t, err)
		assert.GreaterOrEqual(t, n, int64(1))
	})
}

// Fail decides retry or death on the database's own clock: a job is dead
// once its backoff would end at or after not_after, whatever attempts remain.
// Postgres reads NOW() in the statement, SQLite samples the clock in Go;
// both must agree on the cutoff and on what each outcome writes.
func TestJobStatements_Fail_NotAfterCutoff(t *testing.T) {
	tests := []struct {
		name string
		// backoff derives Fail's backoff from not_after and Take's database
		// clock, which no later Fail can read earlier than.
		backoff  func(notAfter, dbNow time.Time) time.Duration
		wantDead bool
	}{
		{
			name:    "backoff ends before not_after retries",
			backoff: func(time.Time, time.Time) time.Duration { return time.Minute },
		},
		{
			// Fail's clock is at or past dbNow, so the backoff ends at
			// not_after or just after it, never before.
			name:     "backoff ends at not_after dies",
			backoff:  func(notAfter, dbNow time.Time) time.Duration { return notAfter.Sub(dbNow) },
			wantDead: true,
		},
		{
			name:     "backoff ends after not_after dies",
			backoff:  func(time.Time, time.Time) time.Duration { return 2 * time.Hour },
			wantDead: true,
		},
	}
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				name := uniqueJobName(t, "work")
				// Microseconds: Postgres keeps no finer timestamps, and an
				// interval rounded below that would move the boundary.
				notAfter := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
				enqueued, err := d.stmts.Enqueue(t.Context(), &domain.Job{
					Name:        name,
					RunAt:       time.Now().UTC().Add(-time.Second),
					NotAfter:    &notAfter,
					MaxAttempts: 10,
				})
				require.NoError(t, err)

				taken, dbNow, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
				require.NoError(t, err)
				require.Len(t, taken, 1)
				require.False(t, taken[0].DeadOnTake)

				backoff := tt.backoff(notAfter, dbNow)
				applied, err := d.stmts.Fail(t.Context(), enqueued.ID, taken[0].LeaseToken, errors.New("boom"), backoff)
				require.NoError(t, err)
				require.True(t, applied)

				got, err := d.getJob(t.Context(), enqueued.ID)
				require.NoError(t, err)
				require.NotNil(t, got)
				assert.Equal(t, 1, got.Attempt)
				require.NotNil(t, got.LastError)
				assert.Equal(t, "boom", *got.LastError)
				assert.Nil(t, got.LeaseUntil)
				assert.Nil(t, got.LeaseBy)
				assert.Nil(t, got.LeaseToken)

				if tt.wantDead {
					assert.Equal(t, domain.JobStatusDead, got.Status)
					require.NotNil(t, got.CompletedAt)
					assert.False(t, got.CompletedAt.Before(dbNow), "completed_at %s before Take's clock %s", got.CompletedAt, dbNow)
					assert.True(t, got.RunAt.Equal(enqueued.RunAt), "a dead job keeps its run_at: got %s, want %s", got.RunAt, enqueued.RunAt)
					return
				}
				assert.Equal(t, domain.JobStatusPending, got.Status)
				assert.Nil(t, got.CompletedAt)
				assert.False(t, got.RunAt.Before(dbNow.Add(backoff)), "run_at %s before Take's clock + backoff %s", got.RunAt, dbNow.Add(backoff))
				assert.True(t, got.RunAt.Before(notAfter), "a retry runs before not_after")
			})
		}
	})
}

func TestJobStatements_Periodic_CompleteAndFail(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "sessions.gc")
		period := time.Minute
		runAt := time.Now().UTC().Add(-time.Second)
		sch, err := d.stmts.SetPeriodic(t.Context(), name, period, domain.PeriodicOpts{RunAt: &runAt})
		require.NoError(t, err)

		taken, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, taken, 1)
		require.NotNil(t, taken[0].Schedule)
		beforeComplete := time.Now().UTC()
		applied, err := d.stmts.Complete(t.Context(), taken[0].Schedule.ID, taken[0].LeaseToken)
		require.NoError(t, err)
		assert.True(t, applied)

		after, err := d.stmts.SetPeriodic(t.Context(), name, period, domain.PeriodicOpts{})
		require.NoError(t, err)
		assert.Equal(t, sch.ID, after.ID)
		assert.Nil(t, after.LeaseToken)
		assert.True(t, after.RunAt.After(beforeComplete.Add(period-2*time.Second)))
		assert.True(t, after.RunAt.Before(beforeComplete.Add(period+5*time.Second)))

		// Fail on a fresh due schedule: never dead; advances run_at like Complete.
		name2 := uniqueJobName(t, "sessions.gc2")
		runAt2 := time.Now().UTC().Add(-time.Second)
		_, err = d.stmts.SetPeriodic(t.Context(), name2, period, domain.PeriodicOpts{RunAt: &runAt2})
		require.NoError(t, err)
		leased, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name2})
		require.NoError(t, err)
		require.Len(t, leased, 1)
		beforeFail := time.Now().UTC()
		applied, err = d.stmts.Fail(t.Context(), leased[0].Schedule.ID, leased[0].LeaseToken, errors.New("boom"), time.Second)
		require.NoError(t, err)
		assert.True(t, applied)

		afterFail, err := d.stmts.SetPeriodic(t.Context(), name2, period, domain.PeriodicOpts{})
		require.NoError(t, err)
		require.NotNil(t, afterFail.LastError)
		assert.Equal(t, "boom", *afterFail.LastError)
		assert.Nil(t, afterFail.LeaseToken)
		assert.True(t, afterFail.RunAt.After(beforeFail.Add(period-2*time.Second)))
	})
}

func TestJobStatements_DeleteCompleted(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		name := uniqueJobName(t, "work")
		done, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:  name,
			RunAt: time.Now().UTC().Add(-time.Second),
		})
		require.NoError(t, err)
		taken, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{name})
		require.NoError(t, err)
		require.Len(t, taken, 1)
		applied, err := d.stmts.Complete(t.Context(), taken[0].Job.ID, taken[0].LeaseToken)
		require.NoError(t, err)
		assert.True(t, applied)

		pending, err := d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:  name + ".pending",
			RunAt: time.Now().UTC().Add(time.Hour),
		})
		require.NoError(t, err)

		leasedName := name + ".leased"
		_, err = d.stmts.Enqueue(t.Context(), &domain.Job{
			Name:  leasedName,
			RunAt: time.Now().UTC().Add(-time.Second),
		})
		require.NoError(t, err)
		leased, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{leasedName})
		require.NoError(t, err)
		require.Len(t, leased, 1)

		n, err := d.stmts.DeleteCompleted(t.Context(), time.Now().UTC().Add(time.Hour))
		require.NoError(t, err)
		assert.GreaterOrEqual(t, n, int64(1))

		// Pending / leased must survive DeleteCompleted.
		stillPending, _, err := d.stmts.Take(t.Context(), 1, "worker", 30*time.Second, []string{pending.Name})
		require.NoError(t, err)
		assert.Empty(t, stillPending, "pending with future run_at must not be taken")
		assert.NotEmpty(t, done.ID)

		// Wrong lease_token is a no-op while the leased row still exists.
		applied, err = d.stmts.Complete(t.Context(), leased[0].Job.ID, "wrong-token")
		require.NoError(t, err)
		assert.False(t, applied, "wrong lease_token must be a no-op")

		// Leased row is still Completable with its token (was not deleted).
		applied, err = d.stmts.Complete(t.Context(), leased[0].Job.ID, leased[0].LeaseToken)
		require.NoError(t, err)
		assert.True(t, applied, "leased job must survive DeleteCompleted")
	})
}
