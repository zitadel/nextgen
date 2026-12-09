package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// JobNameDecisionsLapse is the periodic job that ends decisions whose time
// ran out: an allowed one without an outcome becomes unknown, a pending
// approval expires.
const JobNameDecisionsLapse = "decisions.lapse"

// DecisionsLapsePeriod is how often the job runs.
const DecisionsLapsePeriod = time.Minute

// decisionsLapseBatch is how many decisions one transaction ends.
const decisionsLapseBatch = 100

// DecisionsLapse is the decisions.lapse Perform handler. A gap shows up as
// an event, not as silence: an allowed decision nobody reported on is
// authz.outcome.unknown.
type DecisionsLapse struct {
	pool StatementPool
	now  func() time.Time
}

// NewDecisionsLapse builds the job.
func NewDecisionsLapse(pool StatementPool) *DecisionsLapse {
	return &DecisionsLapse{pool: pool, now: time.Now}
}

// Perform ends lapsed decisions in batches until none is left or ctx ends.
// Idempotent under at-least-once: each row moves only from the status it was
// read in.
func (j *DecisionsLapse) Perform(ctx context.Context) error {
	total := 0
	for _, status := range []domain.DecisionStatus{domain.DecisionStatusAllowed, domain.DecisionStatusPending} {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, err := j.batch(ctx, status)
			if err != nil {
				return err
			}
			total += n
			if n < decisionsLapseBatch {
				break
			}
		}
	}
	if total > 0 {
		zlog.Info(ctx, "decisions.lapse: ended decisions", slog.Int("ended", total))
	}
	return nil
}

func (j *DecisionsLapse) batch(ctx context.Context, status domain.DecisionStatus) (int, error) {
	now := j.now().UTC()
	var n int
	err := j.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		n = 0
		stmts := tx.Statements()
		lapsed, err := stmts.ListLapsedDecisions(ctx, status, now, decisionsLapseBatch)
		if err != nil {
			return fmt.Errorf("decisions.lapse list: %w", err)
		}
		for _, d := range lapsed {
			n++
			from, fromApproval := d.Status, d.ApprovalStatus
			expiredAt := d.ExpiresAt
			lapse(d, now)
			err := stmts.UpdateDecision(ctx, d, from, fromApproval)
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				continue // answered or reported meanwhile
			}
			if err != nil {
				return fmt.Errorf("decisions.lapse update: %w", err)
			}
			// The job reads the decision as its carrier, outside a request.
			ectx := audit.CarrierContext(ctx, d.ID)
			if from == domain.DecisionStatusAllowed {
				err = emitOutcomeUnknown(ectx, stmts, d, expiredAt)
			} else {
				err = emitApprovalClosed(ectx, stmts, d, true)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}
