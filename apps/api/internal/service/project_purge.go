package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
)

// JobNameProjectsPurge is the periodic job that deletes the rows of the
// projects deleteProject marked.
const JobNameProjectsPurge = "projects.purge"

// ProjectsPurgePeriod is how often projects.purge looks for marked projects.
const ProjectsPurgePeriod = time.Minute

// projectsPurgeBatchSize bounds how many rows a statement of the purge
// deletes, besides what cascades from them, so none holds its locks for long.
const projectsPurgeBatchSize = 1000

// ProjectsPurge deletes the rows of the projects marked deleted. It emits no
// events: project.deleted was emitted with the mark, and stands for
// everything in the project.
type ProjectsPurge struct {
	pool StatementPool
}

func NewProjectsPurge(pool StatementPool) *ProjectsPurge {
	return &ProjectsPurge{pool: pool}
}

// Perform purges every marked project. One that fails does not stop the
// others, and keeps its mark, so the next run goes on where this one stopped.
func (p *ProjectsPurge) Perform(ctx context.Context) error {
	ids, err := p.pool.Statements().ListDeletedProjectIDs(ctx)
	if err != nil {
		return fmt.Errorf("projects.purge list deleted projects: %w", err)
	}
	var failed []error
	for _, id := range ids {
		if err := p.purge(ctx, id); err != nil {
			failed = append(failed, fmt.Errorf("projects.purge %s: %w", id, err))
		}
	}
	return errors.Join(failed...)
}

// purge empties the project's large tables in batches, each committed on its
// own, and then deletes its row, which cascades to the rest.
func (p *ProjectsPurge) purge(ctx context.Context, projectID string) error {
	stmts := p.pool.Statements()
	total := int64(0)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		deleted, err := stmts.DeleteDeletedProjectRows(ctx, projectID, projectsPurgeBatchSize)
		if err != nil {
			return err
		}
		if deleted == 0 {
			break
		}
		total += deleted
	}
	if _, err := stmts.DeleteProjectByID(ctx, projectID); err != nil {
		return err
	}
	zlog.Info(ctx, "projects.purge: purged a deleted project",
		slog.String("project_id", projectID), slog.Int64("batched_rows", total))
	return nil
}
