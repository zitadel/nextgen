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
		` period = EXCLUDED.period` +
		` RETURNING ` + jobScheduleColumns

	expireJobsStmt = `
WITH picked AS (
    SELECT id FROM zitadel_nextgen.jobs
    WHERE status IN ('pending', 'leased')
      AND not_after IS NOT NULL AND not_after <= NOW()
      AND (status = 'pending' OR lease_until IS NULL OR lease_until <= NOW())
    ORDER BY run_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT $1
)
UPDATE zitadel_nextgen.jobs j SET
    status = 'dead',
    completed_at = NOW(),
    lease_until = NULL,
    lease_by = NULL,
    lease_token = NULL,
    last_error = COALESCE(j.last_error, 'not_after')
FROM picked
WHERE j.id = picked.id
RETURNING ` + jobColumnsJ

	// Merged due candidates across jobs + schedules (ADR shared run_at order).
	// $3 excludes ids already skipped (SKIP LOCKED / raced) so Take advances.
	takeCandidatesStmt = `
(
    SELECT id, run_at, 'job'::text AS kind FROM zitadel_nextgen.jobs
    WHERE name = ANY($1)
      AND NOT (id = ANY($3))
      AND status IN ('pending', 'leased')
      AND run_at <= NOW()
      AND (not_after IS NULL OR not_after > NOW())
      AND (status = 'pending' OR lease_until IS NULL OR lease_until <= NOW())
)
UNION ALL
(
    SELECT id, run_at, 'sched'::text AS kind FROM zitadel_nextgen.job_schedules
    WHERE name = ANY($1)
      AND NOT (id = ANY($3))
      AND run_at <= NOW()
      AND (lease_until IS NULL OR lease_until <= NOW())
)
ORDER BY run_at, kind, id
LIMIT $2`

	claimJobsByIDsStmt = `
WITH picked AS (
    SELECT id FROM zitadel_nextgen.jobs
    WHERE id = ANY($1)
      AND status IN ('pending', 'leased')
      AND run_at <= NOW()
      AND (not_after IS NULL OR not_after > NOW())
      AND (status = 'pending' OR lease_until IS NULL OR lease_until <= NOW())
    FOR UPDATE SKIP LOCKED
)
UPDATE zitadel_nextgen.jobs j SET
    status = 'leased',
    lease_until = NOW() + $2::INTERVAL,
    lease_by = $3,
    lease_token = encode(gen_random_bytes(16), 'hex')
FROM picked
WHERE j.id = picked.id
RETURNING ` + jobColumnsJ

	claimSchedulesByIDsStmt = `
WITH picked AS (
    SELECT id FROM zitadel_nextgen.job_schedules
    WHERE id = ANY($1)
      AND run_at <= NOW()
      AND (lease_until IS NULL OR lease_until <= NOW())
    FOR UPDATE SKIP LOCKED
)
UPDATE zitadel_nextgen.job_schedules s SET
    lease_until = NOW() + $2::INTERVAL,
    lease_by = $3,
    lease_token = encode(gen_random_bytes(16), 'hex')
FROM picked
WHERE s.id = picked.id
RETURNING ` + jobScheduleColumnsS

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

	// PrepareDispatch for queued jobs: lost / expired (fence dead) / runnable.
	// Distinct from Take's expireJobs (which skips live leases).
	prepareDispatchJobStmt = `
WITH live AS (
    SELECT id, not_after FROM zitadel_nextgen.jobs
    WHERE id = $1 AND lease_token = $2 AND status = 'leased'
      AND lease_until IS NOT NULL AND lease_until > NOW()
    FOR UPDATE
),
expired AS (
    UPDATE zitadel_nextgen.jobs j SET
        status = 'dead',
        completed_at = NOW(),
        lease_until = NULL,
        lease_by = NULL,
        lease_token = NULL,
        last_error = COALESCE(j.last_error, 'not_after')
    FROM live
    WHERE j.id = live.id
      AND live.not_after IS NOT NULL AND live.not_after <= NOW()
    RETURNING j.id
)
SELECT CASE
    WHEN EXISTS (SELECT 1 FROM expired) THEN 'expired'
    WHEN EXISTS (SELECT 1 FROM live) THEN 'runnable'
    ELSE 'lost'
END`

	prepareDispatchScheduleStmt = `
SELECT CASE
    WHEN EXISTS (
        SELECT 1 FROM zitadel_nextgen.job_schedules
        WHERE id = $1 AND lease_token = $2
          AND lease_until IS NOT NULL AND lease_until > NOW()
    ) THEN 'runnable'
    ELSE 'lost'
END`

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

	failJobRetryStmt = `UPDATE zitadel_nextgen.jobs SET` +
		` status = 'pending', attempt = attempt + 1,` +
		` run_at = NOW() + $3::INTERVAL, last_error = $4,` +
		` lease_until = NULL, lease_by = NULL, lease_token = NULL` +
		` WHERE id = $1 AND lease_token = $2 AND status = 'leased'` +
		` AND lease_until IS NOT NULL AND lease_until > NOW()` +
		` AND (max_attempts <= 0 OR attempt + 1 < max_attempts)` +
		` AND (not_after IS NULL OR NOW() + $3::INTERVAL < not_after)`

	failJobDeadStmt = `UPDATE zitadel_nextgen.jobs SET` +
		` status = 'dead', completed_at = NOW(), attempt = attempt + 1,` +
		` last_error = $3,` +
		` lease_until = NULL, lease_by = NULL, lease_token = NULL` +
		` WHERE id = $1 AND lease_token = $2 AND status = 'leased'` +
		` AND lease_until IS NOT NULL AND lease_until > NOW()` +
		` AND (` +
		`   (max_attempts > 0 AND attempt + 1 >= max_attempts)` +
		`   OR (not_after IS NOT NULL AND NOW() + $4::INTERVAL >= not_after)` +
		` )`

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
	return jobStatements{statement: statement{client: client}}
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
func (s jobStatements) Take(ctx context.Context, limit int, leaseBy string, leaseFor time.Duration, names []string) ([]domain.TakeResult, error) {
	if limit <= 0 {
		return nil, nil
	}
	var out []domain.TakeResult
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		js := jobStatements{statement: statement{client: tx}}
		expired, err := js.expireJobs(ctx, limit)
		if err != nil {
			return err
		}
		out = append(out, expired...)
		remaining := limit - len(out)
		if remaining <= 0 || len(names) == 0 {
			return nil
		}
		// Fill by shared run_at order across jobs + schedules. SKIP LOCKED or a
		// race may drop a candidate; exclude it and advance rather than stopping
		// while unlocked later work remains.
		var skip []string
		for remaining > 0 {
			cands, err := js.takeCandidates(ctx, names, remaining, skip)
			if err != nil {
				return err
			}
			if len(cands) == 0 {
				return nil
			}
			before := len(out)
			for _, c := range cands {
				var claimed []domain.TakeResult
				switch c.kind {
				case "job":
					claimed, err = js.claimJobsByIDs(ctx, []string{c.id}, leaseBy, leaseFor)
				case "sched":
					claimed, err = js.claimSchedulesByIDs(ctx, []string{c.id}, leaseBy, leaseFor)
				default:
					continue
				}
				if err != nil {
					return err
				}
				if len(claimed) == 0 {
					skip = append(skip, c.id)
					continue
				}
				out = append(out, claimed...)
				if len(out) >= limit {
					return nil
				}
			}
			if len(out) == before {
				// Entire window was locked/raced; loop with skip to fetch the next ids.
				continue
			}
			remaining = limit - len(out)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type takeCandidate struct {
	id   string
	kind string
}

func (s jobStatements) takeCandidates(ctx context.Context, names []string, limit int, skip []string) ([]takeCandidate, error) {
	if skip == nil {
		skip = []string{}
	}
	rows, err := s.client.Query(ctx, takeCandidatesStmt, names, limit, skip)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	var ordered []takeCandidate
	for rows.Next() {
		var id, kind string
		var runAt time.Time
		if err := rows.Scan(&id, &runAt, &kind); err != nil {
			return nil, wrapError(err)
		}
		ordered = append(ordered, takeCandidate{id: id, kind: kind})
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return ordered, nil
}

func (s jobStatements) expireJobs(ctx context.Context, limit int) ([]domain.TakeResult, error) {
	rows, err := s.client.Query(ctx, expireJobsStmt, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	jobs, err := pgx.CollectRows(rows, scanJob)
	if err != nil {
		return nil, wrapError(err)
	}
	out := make([]domain.TakeResult, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, domain.TakeResult{Job: j, DeadOnTake: true})
	}
	return out, nil
}

func (s jobStatements) claimJobsByIDs(ctx context.Context, ids []string, leaseBy string, leaseFor time.Duration) ([]domain.TakeResult, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.client.Query(ctx, claimJobsByIDsStmt, ids, leaseFor, leaseBy)
	if err != nil {
		return nil, wrapError(err)
	}
	jobs, err := pgx.CollectRows(rows, scanJob)
	if err != nil {
		return nil, wrapError(err)
	}
	out := make([]domain.TakeResult, 0, len(jobs))
	for _, j := range jobs {
		tok := ""
		if j.LeaseToken != nil {
			tok = *j.LeaseToken
		}
		out = append(out, domain.TakeResult{Job: j, LeaseToken: tok})
	}
	return out, nil
}

func (s jobStatements) claimSchedulesByIDs(ctx context.Context, ids []string, leaseBy string, leaseFor time.Duration) ([]domain.TakeResult, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.client.Query(ctx, claimSchedulesByIDsStmt, ids, leaseFor, leaseBy)
	if err != nil {
		return nil, wrapError(err)
	}
	schedules, err := pgx.CollectRows(rows, scanJobSchedule)
	if err != nil {
		return nil, wrapError(err)
	}
	out := make([]domain.TakeResult, 0, len(schedules))
	for _, sch := range schedules {
		tok := ""
		if sch.LeaseToken != nil {
			tok = *sch.LeaseToken
		}
		out = append(out, domain.TakeResult{Schedule: sch, LeaseToken: tok})
	}
	return out, nil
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

// PrepareDispatch implements [service.JobStatements].
func (s jobStatements) PrepareDispatch(ctx context.Context, id, leaseToken string) (domain.DispatchGate, error) {
	stmt := prepareDispatchJobStmt
	if domain.PrefixJobSchedule.Matches(id) {
		stmt = prepareDispatchScheduleStmt
	}
	var gate string
	err := s.client.QueryRow(ctx, stmt, id, leaseToken).Scan(&gate)
	if err != nil {
		return "", wrapError(err)
	}
	switch domain.DispatchGate(gate) {
	case domain.DispatchRunnable, domain.DispatchExpired, domain.DispatchLost:
		return domain.DispatchGate(gate), nil
	default:
		return "", fmt.Errorf("jobs: unexpected PrepareDispatch gate %q", gate)
	}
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
	var applied bool
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		tag, err := tx.Exec(ctx, failJobRetryStmt, id, leaseToken, backoff, msg)
		if err != nil {
			return wrapError(err)
		}
		if tag.RowsAffected() > 0 {
			applied = true
			return nil
		}
		tag, err = tx.Exec(ctx, failJobDeadStmt, id, leaseToken, msg, backoff)
		if err != nil {
			return wrapError(err)
		}
		applied = tag.RowsAffected() > 0
		return nil
	})
	return applied, err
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
