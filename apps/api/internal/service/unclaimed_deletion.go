package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	slogctx "github.com/veqryn/slog-context"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// JobNameUnclaimedDeletion is the periodic job that deletes a cell's
// projects whose claim window closed while no team held them (ADR 046,
// amendment of 2026-12-16).
const JobNameUnclaimedDeletion = "cell.unclaimed_deletion"

// UnclaimedDeletionConfig configures the cell.unclaimed_deletion job:
// cell.unclaimed_deletion in the configuration, NEXTGEN_CELL_UNCLAIMED_DELETION_*
// in the environment.
type UnclaimedDeletionConfig struct {
	// Window is how long after its creation an unclaimed project is
	// deleted. Never shorter than domain.ClaimWindow, so no project is
	// deleted while it can still be claimed; 14 days by default.
	Window time.Duration `mapstructure:"window"`
	// Period is how often the job runs; one hour by default.
	Period time.Duration `mapstructure:"period"`
	// BatchSize is how many projects one read of the job lists; 100 by
	// default.
	BatchSize int `mapstructure:"batch_size"`
	// DryRun has the job only log the projects it would delete, and delete
	// nothing.
	DryRun bool `mapstructure:"dry_run"`
}

// DefaultUnclaimedDeletionConfig is the job's configuration when nothing
// else is set.
func DefaultUnclaimedDeletionConfig() UnclaimedDeletionConfig {
	return UnclaimedDeletionConfig{
		Window:    domain.ClaimWindow,
		Period:    time.Hour,
		BatchSize: 100,
	}
}

// ApplyUnclaimedDeletionDefaults fills the zero values of cfg from
// [DefaultUnclaimedDeletionConfig].
func ApplyUnclaimedDeletionDefaults(cfg UnclaimedDeletionConfig) UnclaimedDeletionConfig {
	def := DefaultUnclaimedDeletionConfig()
	if cfg.Window == 0 {
		cfg.Window = def.Window
	}
	if cfg.Period <= 0 {
		cfg.Period = def.Period
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = def.BatchSize
	}
	return cfg
}

// Validate refuses a window shorter than the claim window: a project must
// never be deleted while its claim_deadline has not passed.
func (c UnclaimedDeletionConfig) Validate() error {
	if c.Window != 0 && c.Window < domain.ClaimWindow {
		return fmt.Errorf("cell.unclaimed_deletion.window (NEXTGEN_CELL_UNCLAIMED_DELETION_WINDOW) %s is shorter than the claim window, %s: a project would be deleted while it can still be claimed", c.Window, domain.ClaimWindow)
	}
	if c.Period < 0 {
		return errors.New("cell.unclaimed_deletion.period (NEXTGEN_CELL_UNCLAIMED_DELETION_PERIOD) must not be negative")
	}
	if c.BatchSize < 0 {
		return errors.New("cell.unclaimed_deletion.batch_size (NEXTGEN_CELL_UNCLAIMED_DELETION_BATCH_SIZE) must not be negative")
	}
	return nil
}

// UnclaimedDeletionReport is what one run of the job did: the projects it
// deleted, or, in a dry run, would have deleted.
type UnclaimedDeletionReport struct {
	DryRun  bool
	Deleted []domain.UnclaimedProject
	// Skipped counts the projects a team came to hold, or another run
	// deleted, between the read and the deletion.
	Skipped int
}

// UnclaimedDeletion deletes the projects of a cell that no team holds once
// the window after their creation has passed (ADR 046, amendment of
// 2026-12-16): the handler of [JobNameUnclaimedDeletion], which only a cell
// runs, the platform's built-in one included. An `all` server keeps its
// unclaimed projects: it has nothing to claim them on.
//
// Each project goes in a transaction of its own that checks again that no
// team holds it, deletes it and its registry entry, records project.expired
// with the system as actor, and queues the deletion for the platform
// (PlatformSync). A project deleted already is skipped, so two runs at once,
// or one run again after a failure, delete each project once.
type UnclaimedDeletion struct {
	pool   StatementPool
	sync   PlatformSync
	access PlatformAccess
	cellID string
	cfg    UnclaimedDeletionConfig
	now    func() time.Time
}

// NewUnclaimedDeletion deletes the unclaimed projects of cellID in pool,
// telling sync of each deletion.
func NewUnclaimedDeletion(pool StatementPool, sync PlatformSync, cellID string, cfg UnclaimedDeletionConfig) *UnclaimedDeletion {
	return NewUnclaimedDeletionWithClock(pool, sync, cellID, cfg, time.Now)
}

// NewUnclaimedDeletionWithClock is NewUnclaimedDeletion with another clock,
// for tests.
func NewUnclaimedDeletionWithClock(pool StatementPool, sync PlatformSync, cellID string, cfg UnclaimedDeletionConfig, now func() time.Time) *UnclaimedDeletion {
	if sync == nil {
		sync = NoPlatformSync{}
	}
	return &UnclaimedDeletion{
		pool:   pool,
		sync:   sync,
		access: NewPlatformAccess(domain.PlatformProjectID),
		cellID: cellID,
		cfg:    ApplyUnclaimedDeletionDefaults(cfg),
		now:    now,
	}
}

// Perform deletes, or in a dry run lists, every project of the cell created
// more than the window ago that no team holds, reading them a batch at a
// time until a short batch or ctx ends. It fails when the projects cannot be
// read, or when a deletion failed; the projects it could delete stay
// deleted.
func (d *UnclaimedDeletion) Perform(ctx context.Context) (_ *UnclaimedDeletionReport, err error) {
	ctx, end := startSpan(ctx, "UnclaimedDeletion.Perform")
	defer end(&err)

	now := d.now()
	createdBefore := now.Add(-d.cfg.Window)
	report := &UnclaimedDeletionReport{DryRun: d.cfg.DryRun}
	var (
		after  domain.UnclaimedProject
		failed []error
	)
	for {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		batch, err := d.pool.Statements().ListUnclaimedProjects(ctx, d.cellID, createdBefore, after, d.cfg.BatchSize)
		if err != nil {
			return report, fmt.Errorf("cell.unclaimed_deletion: read the unclaimed projects: %w", err)
		}
		for _, project := range batch {
			if d.cfg.DryRun {
				slog.InfoContext(ctx, "cell.unclaimed_deletion: would delete an unclaimed project (dry run)",
					slog.String("project_id", project.ProjectID), slog.Time("created_at", project.CreatedAt),
					slog.Time("claim_deadline", domain.ClaimDeadline(project.CreatedAt)))
				report.Deleted = append(report.Deleted, project)
				continue
			}
			deleted, err := d.delete(ctx, project, now)
			switch {
			case err != nil:
				slog.WarnContext(ctx, "cell.unclaimed_deletion: could not delete an unclaimed project; the next run tries again",
					slog.String("project_id", project.ProjectID), slogctx.Err(err))
				failed = append(failed, fmt.Errorf("delete %s: %w", project.ProjectID, err))
			case deleted:
				report.Deleted = append(report.Deleted, project)
			default:
				report.Skipped++
			}
		}
		if len(batch) < d.cfg.BatchSize {
			break
		}
		after = batch[len(batch)-1]
	}
	slog.InfoContext(ctx, "cell.unclaimed_deletion: done",
		slog.Bool("dry_run", d.cfg.DryRun), slog.Int("deleted", len(report.Deleted)),
		slog.Int("skipped", report.Skipped), slog.Int("failed", len(failed)),
		slog.Duration("window", d.cfg.Window))
	if len(failed) > 0 {
		return report, fmt.Errorf("cell.unclaimed_deletion: %w", errors.Join(failed...))
	}
	return report, nil
}

// delete deletes project unless a team came to hold it or it is gone
// already: deleted reports whether it did.
func (d *UnclaimedDeletion) delete(ctx context.Context, project domain.UnclaimedProject, now time.Time) (deleted bool, err error) {
	if project.ProjectID == domain.PlatformProjectID {
		return false, nil
	}
	err = d.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		deleted = false
		stmts := tx.Statements()
		if err := stmts.LockProject(ctx, project.ProjectID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return nil
			}
			return fmt.Errorf("lock the project: %w", err)
		}
		held, err := d.held(ctx, stmts, project.ProjectID)
		if err != nil || held {
			return err
		}
		changed, err := stmts.DeleteProjectByID(ctx, project.ProjectID)
		if err != nil {
			return fmt.Errorf("delete the project: %w", err)
		}
		if !changed {
			return nil
		}
		if _, err := stmts.DeleteProjectRegistryEntry(ctx, project.ProjectID); err != nil {
			return fmt.Errorf("remove the project from the registry of projects: %w", err)
		}
		if err := d.sync.ProjectDeleted(ctx, stmts, project.ProjectID, now); err != nil {
			return err
		}
		if err := emitProjectExpired(ctx, stmts, project); err != nil {
			return err
		}
		deleted = true
		return nil
	})
	return deleted, err
}

// held reports whether a team holds projectID now: an owning-team grant (an
// `all` database, or the platform's built-in cell, which shares the
// platform's) or a holding team in its registry entry (any cell). A project
// with no entry is left alone.
func (d *UnclaimedDeletion) held(ctx context.Context, stmts AllStatements, projectID string) (bool, error) {
	if _, err := d.access.HoldingTeam(ctx, stmts, projectID); err == nil {
		return true, nil
	} else if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return false, fmt.Errorf("read the project's holding team: %w", err)
	}
	entry, err := stmts.GetProjectRegistryEntry(ctx, projectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return true, nil
		}
		return false, fmt.Errorf("read the project's registry entry: %w", err)
	}
	return entry.HoldingTeamID != "", nil
}

// emitProjectExpired records project.expired for project, with the system as
// actor, after its row is gone: events outlive their project.
func emitProjectExpired(ctx context.Context, stmts EventStatements, project domain.UnclaimedProject) error {
	system := domain.EventActorTypeSystem
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeProjectExpired,
		Category:   domain.EventCategoryEntity,
		ProjectID:  project.ProjectID,
		EntityType: "project",
		EntityID:   project.ProjectID,
		ActorType:  &system,
		Payload:    domain.ProjectExpiredPayload{ClaimDeadline: domain.ClaimDeadline(project.CreatedAt)},
	})
}
