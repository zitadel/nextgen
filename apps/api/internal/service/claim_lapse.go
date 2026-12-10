package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
)

// JobNameClaimsLapse is the periodic job that deletes a project nobody
// claimed: its claim window ended, it was stopped, and the grace period after
// that passed too (docs/design/api/on-ramp.md §1).
const JobNameClaimsLapse = "claims.lapse"

// ClaimsLapsePeriod is how often the job runs. A stopped project waits days
// for it, so an hour late costs nothing.
const ClaimsLapsePeriod = time.Hour

// claimsLapseBatch is how many projects one transaction deletes.
const claimsLapseBatch = 50

// ClaimsLapse is the claims.lapse Perform handler.
type ClaimsLapse struct {
	pool StatementPool
	now  func() time.Time
}

// NewClaimsLapse builds the job.
func NewClaimsLapse(pool StatementPool) *ClaimsLapse {
	return &ClaimsLapse{pool: pool, now: time.Now}
}

// WithClock replaces the job's clock, for tests that move time forward.
func (j *ClaimsLapse) WithClock(now func() time.Time) *ClaimsLapse {
	j.now = now
	return j
}

// Perform deletes every lapsed project, in batches, until none is left or ctx
// ends. Idempotent under at-least-once: a project another run deleted first
// is skipped, and only its first delete writes project.deleted.
func (j *ClaimsLapse) Perform(ctx context.Context) error {
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := j.batch(ctx)
		if err != nil {
			return err
		}
		total += n
		if n < claimsLapseBatch {
			break
		}
	}
	if total > 0 {
		zlog.Info(ctx, "claims.lapse: deleted unclaimed projects", slog.Int("deleted", total))
	}
	return nil
}

func (j *ClaimsLapse) batch(ctx context.Context) (int, error) {
	// A project's window ended ClaimGrace before the cut-off, so it has been
	// stopped for the whole grace period.
	cutoff := j.now().UTC().Add(-domain.ClaimGrace)
	var n int
	err := j.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		n = 0
		stmts := tx.Statements()
		ids, err := stmts.ListLapsedProjectIDs(ctx, cutoff, claimsLapseBatch)
		if err != nil {
			return fmt.Errorf("claims.lapse list: %w", err)
		}
		for _, id := range ids {
			n++
			deleted, err := stmts.DeleteProjectByID(ctx, id)
			if err != nil {
				return fmt.Errorf("claims.lapse delete: %w", err)
			}
			if !deleted {
				continue
			}
			// The events outlive the project: events.project_id has no FK.
			if err := audit.EmitSystem(audit.CarrierContext(ctx, id), stmts, audit.EmitSpec{
				Type:       domain.EventTypeProjectDeleted,
				Category:   domain.EventCategoryEntity,
				ProjectID:  id,
				EntityType: "project",
				EntityID:   id,
				Payload:    domain.ProjectDeletedPayload{Reason: domain.ProjectDeletedReasonClaimWindowLapsed},
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}
