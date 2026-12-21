package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	jobColumns = `id, name, payload, unique_key, run_at, not_after, lease_until, lease_by, lease_token,` +
		` attempt, max_attempts, last_error, status, completed_at`
	// Qualified for UPDATE…FROM CTE RETURNING: bare "id" is ambiguous with picked.id.
	jobColumnsJ = `j.id, j.name, j.payload, j.unique_key, j.run_at, j.not_after, j.lease_until, j.lease_by, j.lease_token,` +
		` j.attempt, j.max_attempts, j.last_error, j.status, j.completed_at`
	jobScheduleColumns  = `id, name, period, run_at, lease_until, lease_by, lease_token, last_error, attempt`
	jobScheduleColumnsS = `s.id, s.name, s.period, s.run_at, s.lease_until, s.lease_by, s.lease_token, s.last_error, s.attempt`

	insertJobStmt = `INSERT INTO zitadel_nextgen.jobs` +
		` (id, name, payload, unique_key, run_at, not_after, attempt, max_attempts, status)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)` +
		` RETURNING ` + jobColumns

	insertJobUniqueStmt = `INSERT INTO zitadel_nextgen.jobs` +
		` (id, name, payload, unique_key, run_at, not_after, attempt, max_attempts, status)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)` +
		` ON CONFLICT (unique_key) WHERE unique_key IS NOT NULL AND status IN ('pending', 'leased') DO NOTHING` +
		` RETURNING ` + jobColumns

	getLiveJobByUniqueKeyStmt = `SELECT ` + jobColumns + ` FROM zitadel_nextgen.jobs` +
		` WHERE unique_key = $1 AND status IN ('pending', 'leased') LIMIT 1`

	insertJobScheduleStmt = `INSERT INTO zitadel_nextgen.job_schedules` +
		` (id, name, period, run_at, attempt)` +
		` VALUES ($1, $2, $3::INTERVAL, $4, 0)` +
		` ON CONFLICT (name) DO UPDATE SET` +
		` period = EXCLUDED.period,` +
		// A shorter period takes effect now: the next run is never later
		// than one new period away. A run already due keeps its place.
		` run_at = LEAST(zitadel_nextgen.job_schedules.run_at, EXCLUDED.run_at)` +
		` RETURNING ` + jobScheduleColumns

	// Single-statement Take: reads DB clock, expires past-not_after pending/unleased
	// jobs, picks up to $2 remaining due jobs/schedules in shared (run_at, kind, id)
	// order with FOR UPDATE SKIP LOCKED, and leases them atomically in 1 RTT.
	// Always returns at least 1 row (from clock) so dbNow is populated even when idle.
	//
	// locked_jobs and locked_scheds each lock up to $2 rows, because FOR UPDATE
	// cannot apply to the UNION that orders them; chosen claims only $2 of the
	// up to 2×$2. The rows it does not claim stay locked until the statement
	// ends, and a Take running at that moment skips them and may return less
	// work than is due; its next poll finds them. Accepted: Take runs outside
	// any transaction, so the window is one statement long, and locking only
	// the claimed rows would need a second round trip.
	takeWorkStmt = `
WITH clock AS (
    SELECT NOW() AS now
),
expired_picked AS (
    SELECT id FROM zitadel_nextgen.jobs
    WHERE status IN ('pending', 'leased')
      AND not_after IS NOT NULL AND not_after <= (SELECT now FROM clock)
      AND (status = 'pending' OR lease_until IS NULL OR lease_until <= (SELECT now FROM clock))
    ORDER BY run_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT $2
),
expired AS (
    UPDATE zitadel_nextgen.jobs j SET
        status = 'dead',
        completed_at = (SELECT now FROM clock),
        lease_until = NULL,
        lease_by = NULL,
        lease_token = NULL,
        last_error = COALESCE(j.last_error, 'not_after')
    FROM expired_picked p
    WHERE j.id = p.id
    RETURNING ` + jobColumnsJ + `
),
expired_count AS (
    SELECT count(*)::int AS n FROM expired
),
locked_jobs AS (
    SELECT id, run_at, 'job'::text AS kind FROM zitadel_nextgen.jobs
    WHERE cardinality($1::text[]) > 0
      AND name = ANY($1)
      AND status IN ('pending', 'leased')
      AND run_at <= (SELECT now FROM clock)
      AND (not_after IS NULL OR not_after > (SELECT now FROM clock))
      AND (status = 'pending' OR lease_until IS NULL OR lease_until <= (SELECT now FROM clock))
      AND (SELECT n FROM expired_count) < $2
    ORDER BY run_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT $2
),
locked_scheds AS (
    SELECT id, run_at, 'sched'::text AS kind FROM zitadel_nextgen.job_schedules
    WHERE cardinality($1::text[]) > 0
      AND name = ANY($1)
      AND run_at <= (SELECT now FROM clock)
      AND (lease_until IS NULL OR lease_until <= (SELECT now FROM clock))
      AND (SELECT n FROM expired_count) < $2
    ORDER BY run_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT $2
),
chosen AS (
    SELECT id, kind FROM (
        SELECT id, run_at, kind FROM locked_jobs
        UNION ALL
        SELECT id, run_at, kind FROM locked_scheds
    ) u
    ORDER BY run_at, kind, id
    LIMIT GREATEST(0, $2 - (SELECT n FROM expired_count))
),
claimed_jobs AS (
    UPDATE zitadel_nextgen.jobs j SET
        status = 'leased',
        lease_until = (SELECT now FROM clock) + $3::INTERVAL,
        lease_by = $4,
        lease_token = encode(gen_random_bytes(16), 'hex')
    FROM chosen c
    WHERE c.kind = 'job' AND j.id = c.id
    RETURNING ` + jobColumnsJ + `
),
claimed_scheds AS (
    UPDATE zitadel_nextgen.job_schedules s SET
        lease_until = (SELECT now FROM clock) + $3::INTERVAL,
        lease_by = $4,
        lease_token = encode(gen_random_bytes(16), 'hex')
    FROM chosen c
    WHERE c.kind = 'sched' AND s.id = c.id
    RETURNING ` + jobScheduleColumnsS + `
),
results AS (
    SELECT 0 AS sort_ord, 'dead'::text AS row_kind,
           id, name, payload, unique_key, run_at, not_after, lease_until, lease_by, lease_token,
           attempt, max_attempts, last_error, status, completed_at, NULL::interval AS period
    FROM expired
    UNION ALL
    SELECT 1 AS sort_ord, 'job'::text AS row_kind,
           id, name, payload, unique_key, run_at, not_after, lease_until, lease_by, lease_token,
           attempt, max_attempts, last_error, status, completed_at, NULL::interval AS period
    FROM claimed_jobs
    UNION ALL
    SELECT 1 AS sort_ord, 'sched'::text AS row_kind,
           id, name, NULL::bytea, NULL::text, run_at, NULL::timestamptz, lease_until, lease_by, lease_token,
           attempt, NULL::int, last_error, NULL::text, NULL::timestamptz, period
    FROM claimed_scheds
)
SELECT c.now, r.row_kind, r.id, r.name, r.payload, r.unique_key, r.run_at, r.not_after,
       r.lease_until, r.lease_by, r.lease_token, r.attempt, r.max_attempts, r.last_error,
       r.status, r.completed_at, r.period
FROM clock c
LEFT JOIN results r ON TRUE
ORDER BY r.sort_ord, r.run_at, r.row_kind, r.id`

	// Live lease required (lease_until > now) so late Heartbeat/Complete/Fail
	// after expiry are no-ops until Take rotates the token (ADR 065).
	heartbeatJobStmt = `UPDATE zitadel_nextgen.jobs` +
		` SET lease_until = NOW() + $3::INTERVAL` +
		` WHERE id = $1 AND lease_token = $2 AND status = 'leased'` +
		` AND lease_until IS NOT NULL AND lease_until > NOW()`

	heartbeatScheduleStmt = `UPDATE zitadel_nextgen.job_schedules` +
		` SET lease_until = NOW() + $3::INTERVAL` +
		` WHERE id = $1 AND lease_token = $2` +
		` AND lease_until IS NOT NULL AND lease_until > NOW()`

	completeJobStmt = `UPDATE zitadel_nextgen.jobs SET` +
		` status = 'done', completed_at = NOW(), attempt = 0,` +
		` lease_until = NULL, lease_by = NULL, lease_token = NULL, last_error = NULL` +
		` WHERE id = $1 AND lease_token = $2 AND status = 'leased'` +
		` AND lease_until IS NOT NULL AND lease_until > NOW()`

	completeScheduleStmt = `UPDATE zitadel_nextgen.job_schedules SET` +
		` run_at = NOW() + period, attempt = 0,` +
		` lease_until = NULL, lease_by = NULL, lease_token = NULL, last_error = NULL` +
		` WHERE id = $1 AND lease_token = $2` +
		` AND lease_until IS NOT NULL AND lease_until > NOW()`

	failJobStmt = `UPDATE zitadel_nextgen.jobs SET` +
		` status = CASE` +
		`   WHEN (max_attempts > 0 AND attempt + 1 >= max_attempts)` +
		`     OR (not_after IS NOT NULL AND NOW() + $3::INTERVAL >= not_after)` +
		`   THEN 'dead' ELSE 'pending' END,` +
		` completed_at = CASE` +
		`   WHEN (max_attempts > 0 AND attempt + 1 >= max_attempts)` +
		`     OR (not_after IS NOT NULL AND NOW() + $3::INTERVAL >= not_after)` +
		`   THEN NOW() ELSE completed_at END,` +
		` run_at = CASE` +
		`   WHEN (max_attempts > 0 AND attempt + 1 >= max_attempts)` +
		`     OR (not_after IS NOT NULL AND NOW() + $3::INTERVAL >= not_after)` +
		`   THEN run_at ELSE NOW() + $3::INTERVAL END,` +
		` attempt = attempt + 1,` +
		` last_error = $4,` +
		` lease_until = NULL, lease_by = NULL, lease_token = NULL` +
		` WHERE id = $1 AND lease_token = $2 AND status = 'leased'` +
		` AND lease_until IS NOT NULL AND lease_until > NOW()`

	failScheduleStmt = `UPDATE zitadel_nextgen.job_schedules SET` +
		` run_at = NOW() + period, attempt = attempt + 1, last_error = $3,` +
		` lease_until = NULL, lease_by = NULL, lease_token = NULL` +
		` WHERE id = $1 AND lease_token = $2` +
		` AND lease_until IS NOT NULL AND lease_until > NOW()`

	deleteCompletedJobsStmt = `DELETE FROM zitadel_nextgen.jobs` +
		` WHERE status IN ('done', 'dead') AND completed_at IS NOT NULL AND completed_at < $1`
)

type jobStatements struct{ statement }

func newJobStatements(client queryExecutor) jobStatements {
	return jobStatements{client: client}
}

// Enqueue implements [service.JobStatements].
func (s jobStatements) Enqueue(ctx context.Context, job *domain.Job) (*domain.Job, error) {
	if job == nil {
		return nil, fmt.Errorf("jobs: enqueue nil job")
	}
	if job.Name == "" {
		return nil, fmt.Errorf("jobs: enqueue requires name")
	}
	if err := ensureManagedID(&job.ID, domain.PrefixJob); err != nil {
		return nil, err
	}
	if job.Payload == nil {
		job.Payload = []byte{}
	}
	if job.RunAt.IsZero() {
		job.RunAt = time.Now().UTC()
	}
	// ADR 065: when Enqueue omits max_attempts, persist the default ceiling
	// (same as jobs.max_attempts) so Fail does not treat 0 as unlimited.
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = domain.JobDefaultMaxAttempts
	}
	status := domain.JobStatusPending
	args := []any{
		job.ID, job.Name, job.Payload, nullString(job.UniqueKey),
		job.RunAt.UTC(), nullTime(job.NotAfter),
		job.Attempt, job.MaxAttempts, string(status),
	}

	var inserted *domain.Job
	var err error
	// Every non-nil unique_key (including "") uses the live-key conflict path;
	// nil means independent inserts.
	if job.UniqueKey != nil {
		key := *job.UniqueKey
		for range 3 {
			inserted, err = s.queryJob(ctx, insertJobUniqueStmt, args...)
			if err != nil || inserted != nil {
				return inserted, err
			}
			existing, err := s.queryJob(ctx, getLiveJobByUniqueKeyStmt, key)
			if err != nil || existing != nil {
				return existing, err
			}
			// Live unique_key row finished between insert-skip and lookup; retry.
		}
		return nil, fmt.Errorf("jobs: enqueue %q: live unique_key row changed concurrently", key)
	}
	inserted, err = s.queryJob(ctx, insertJobStmt, args...)
	if err != nil {
		return nil, err
	}
	return inserted, nil
}

// SetPeriodic implements [service.JobStatements].
func (s jobStatements) SetPeriodic(ctx context.Context, name string, period time.Duration, opts domain.PeriodicOpts) (*domain.JobSchedule, error) {
	if name == "" {
		return nil, fmt.Errorf("jobs: SetPeriodic requires name")
	}
	if period <= 0 {
		return nil, fmt.Errorf("jobs: SetPeriodic requires positive period")
	}
	id := ""
	if err := ensureManagedID(&id, domain.PrefixJobSchedule); err != nil {
		return nil, err
	}
	runAt := time.Now().UTC().Add(period)
	if opts.RunAt != nil {
		runAt = opts.RunAt.UTC()
	}
	return s.querySchedule(ctx, insertJobScheduleStmt, id, name, period, runAt)
}

// Take implements [service.JobStatements].
func (s jobStatements) Take(ctx context.Context, limit int, leaseBy string, leaseFor time.Duration, names []string) ([]domain.TakeResult, time.Time, error) {
	if limit <= 0 {
		return nil, time.Time{}, nil
	}
	if names == nil {
		names = []string{}
	}
	rows, err := s.client.Query(ctx, takeWorkStmt, names, limit, leaseFor, leaseBy)
	if err != nil {
		return nil, time.Time{}, wrapError(err)
	}
	defer rows.Close()

	var out []domain.TakeResult
	var dbNow time.Time
	for rows.Next() {
		var (
			now                                                   time.Time
			rowKind, id, name, uniqueKey, leaseByCol, leaseTokCol sql.NullString
			lastError, st                                         sql.NullString
			payload                                               []byte
			runAt, notAfter, leaseUntil, completedAt              sql.NullTime
			attempt, maxAttempts                                  sql.NullInt32
			period                                                *time.Duration
		)
		if err := rows.Scan(
			&now, &rowKind, &id, &name, &payload, &uniqueKey, &runAt, &notAfter,
			&leaseUntil, &leaseByCol, &leaseTokCol, &attempt, &maxAttempts, &lastError,
			&st, &completedAt, &period,
		); err != nil {
			return nil, time.Time{}, wrapError(err)
		}
		dbNow = now
		if !rowKind.Valid {
			continue
		}
		switch rowKind.String {
		case "dead", "job":
			j := &domain.Job{
				ID:          id.String,
				Name:        name.String,
				Payload:     payload,
				UniqueKey:   nullStringPtr(uniqueKey),
				RunAt:       runAt.Time,
				LeaseBy:     nullStringPtr(leaseByCol),
				LeaseToken:  nullStringPtr(leaseTokCol),
				Attempt:     int(attempt.Int32),
				MaxAttempts: int(maxAttempts.Int32),
				LastError:   nullStringPtr(lastError),
				Status:      domain.JobStatus(st.String),
			}
			if j.Payload == nil {
				j.Payload = []byte{}
			}
			if notAfter.Valid {
				t := notAfter.Time
				j.NotAfter = &t
			}
			if leaseUntil.Valid {
				t := leaseUntil.Time
				j.LeaseUntil = &t
			}
			if completedAt.Valid {
				t := completedAt.Time
				j.CompletedAt = &t
			}
			res := domain.TakeResult{Job: j, DeadOnTake: rowKind.String == "dead"}
			if !res.DeadOnTake && j.LeaseToken != nil {
				res.LeaseToken = *j.LeaseToken
			}
			out = append(out, res)
		case "sched":
			sch := &domain.JobSchedule{
				ID:         id.String,
				Name:       name.String,
				RunAt:      runAt.Time,
				LeaseBy:    nullStringPtr(leaseByCol),
				LeaseToken: nullStringPtr(leaseTokCol),
				LastError:  nullStringPtr(lastError),
				Attempt:    int(attempt.Int32),
			}
			if period != nil {
				sch.Period = *period
			}
			if leaseUntil.Valid {
				t := leaseUntil.Time
				sch.LeaseUntil = &t
			}
			out = append(out, domain.TakeResult{
				Schedule:   sch,
				LeaseToken: leaseTokCol.String,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, time.Time{}, wrapError(err)
	}
	return out, dbNow.UTC(), nil
}

// Heartbeat implements [service.JobStatements].
func (s jobStatements) Heartbeat(ctx context.Context, id, leaseToken string, leaseFor time.Duration) (bool, error) {
	stmt := heartbeatJobStmt
	if domain.PrefixJobSchedule.Matches(id) {
		stmt = heartbeatScheduleStmt
	}
	tag, err := s.client.Exec(ctx, stmt, id, leaseToken, leaseFor)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// Complete implements [service.JobStatements].
func (s jobStatements) Complete(ctx context.Context, id, leaseToken string) (bool, error) {
	stmt := completeJobStmt
	if domain.PrefixJobSchedule.Matches(id) {
		stmt = completeScheduleStmt
	}
	tag, err := s.client.Exec(ctx, stmt, id, leaseToken)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// Fail implements [service.JobStatements].
func (s jobStatements) Fail(ctx context.Context, id, leaseToken string, cause error, backoff time.Duration) (bool, error) {
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	if domain.PrefixJobSchedule.Matches(id) {
		tag, err := s.client.Exec(ctx, failScheduleStmt, id, leaseToken, msg)
		if err != nil {
			return false, wrapError(err)
		}
		return tag.RowsAffected() > 0, nil
	}
	tag, err := s.client.Exec(ctx, failJobStmt, id, leaseToken, backoff, msg)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// DeleteCompleted implements [service.JobStatements].
func (s jobStatements) DeleteCompleted(ctx context.Context, completedBefore time.Time) (int64, error) {
	tag, err := s.client.Exec(ctx, deleteCompletedJobsStmt, completedBefore.UTC())
	if err != nil {
		return 0, wrapError(err)
	}
	return tag.RowsAffected(), nil
}

func (s jobStatements) queryJob(ctx context.Context, stmt string, args ...any) (*domain.Job, error) {
	rows, err := s.client.Query(ctx, stmt, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	job, err := pgx.CollectOneRow(rows, scanJob)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, wrapError(err)
	}
	return job, nil
}

func (s jobStatements) querySchedule(ctx context.Context, stmt string, args ...any) (*domain.JobSchedule, error) {
	rows, err := s.client.Query(ctx, stmt, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	sch, err := pgx.CollectExactlyOneRow(rows, scanJobSchedule)
	if err != nil {
		return nil, wrapError(err)
	}
	return sch, nil
}

func scanJob(row pgx.CollectableRow) (*domain.Job, error) {
	var (
		j                                             domain.Job
		uniqueKey, leaseBy, leaseToken, lastError, st sql.NullString
		notAfter, leaseUntil, completedAt             sql.NullTime
		payload                                       []byte
	)
	err := row.Scan(
		&j.ID, &j.Name, &payload, &uniqueKey, &j.RunAt, &notAfter,
		&leaseUntil, &leaseBy, &leaseToken, &j.Attempt, &j.MaxAttempts,
		&lastError, &st, &completedAt,
	)
	if err != nil {
		return nil, err
	}
	j.Payload = payload
	if j.Payload == nil {
		j.Payload = []byte{}
	}
	j.UniqueKey = nullStringPtr(uniqueKey)
	j.LeaseBy = nullStringPtr(leaseBy)
	j.LeaseToken = nullStringPtr(leaseToken)
	j.LastError = nullStringPtr(lastError)
	j.Status = domain.JobStatus(st.String)
	if notAfter.Valid {
		t := notAfter.Time
		j.NotAfter = &t
	}
	if leaseUntil.Valid {
		t := leaseUntil.Time
		j.LeaseUntil = &t
	}
	if completedAt.Valid {
		t := completedAt.Time
		j.CompletedAt = &t
	}
	return &j, nil
}

func scanJobSchedule(row pgx.CollectableRow) (*domain.JobSchedule, error) {
	var (
		sch                            domain.JobSchedule
		leaseBy, leaseToken, lastError sql.NullString
		leaseUntil                     sql.NullTime
	)
	err := row.Scan(
		&sch.ID, &sch.Name, &sch.Period, &sch.RunAt,
		&leaseUntil, &leaseBy, &leaseToken, &lastError, &sch.Attempt,
	)
	if err != nil {
		return nil, err
	}
	sch.LeaseBy = nullStringPtr(leaseBy)
	sch.LeaseToken = nullStringPtr(leaseToken)
	sch.LastError = nullStringPtr(lastError)
	if leaseUntil.Valid {
		t := leaseUntil.Time
		sch.LeaseUntil = &t
	}
	return &sch, nil
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC()
}

var _ service.JobStatements = (*jobStatements)(nil)
