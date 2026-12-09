package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
)

// JobNameProjectReservations is the control plane's periodic job that
// settles the project reservations a create left behind (D94).
const JobNameProjectReservations = "projects.reservations"

// ProjectReservationsPeriod is how often the control plane looks for
// reservations nobody settled.
const ProjectReservationsPeriod = time.Minute

// projectReservationAge is how old a reservation must be before the sweeper
// takes it: far longer than a create waits for its cell, so a create still
// in flight is never abandoned under it.
const projectReservationAge = 5 * time.Minute

const projectReservationBatch = 50

// CellAbandoner removes, on a cell, a project its control plane reserved
// and abandoned (D94). Nothing routed to the project and nobody holds its
// secrets: the control plane never activated it.
func CellAbandoner(projects service.ProjectService) cell.Abandoner {
	return func(ctx context.Context, projectID string) error {
		return projects.Delete(ctx, projectID)
	}
}

// ProjectAbandoner asks a cell to remove a project (cell.Runtime.AbandonIn).
type ProjectAbandoner interface {
	AbandonIn(ctx context.Context, cellID, projectID string) (int, []byte, error)
}

// ProjectReservations is the control plane's sweeper of project
// reservations (D94). A create whose cell never answered, or that failed
// after the cell answered and before the entry turned active, leaves its
// reservation behind. The sweeper marks it abandoning, so a create that
// finishes late can no longer activate it, asks the cell to remove what it
// may have created, and then drops the entry. An entry whose cell cannot be
// reached stays abandoning and is tried again on the next run.
type ProjectReservations struct {
	registry service.ProjectRegistry
	cells    ProjectAbandoner
}

// NewProjectReservations builds the sweeper over the control plane's
// registry and its cells.
func NewProjectReservations(registry service.ProjectRegistry, cells ProjectAbandoner) *ProjectReservations {
	return &ProjectReservations{registry: registry, cells: cells}
}

// Perform settles the reservations older than projectReservationAge, a
// batch at a time, until a batch comes back short. It pages past what it
// could not settle, and asks a cell that failed once in a run nothing more in
// that run, so one unreachable cell neither holds up the reservations of the
// others nor costs a timeout per entry. Idempotent: a run that dies half way
// leaves entries abandoning, and the next run takes them again.
func (r *ProjectReservations) Perform(ctx context.Context) error {
	settled, left := 0, 0
	down := map[string]bool{}
	var after *domain.ProjectEntry
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := r.registry.Unsettled(ctx, time.Now().Add(-projectReservationAge), after, projectReservationBatch)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			ok, err := r.settle(ctx, entry, down)
			if err != nil {
				return err
			}
			if ok {
				settled++
			} else {
				left++
			}
		}
		if len(entries) < projectReservationBatch {
			break
		}
		after = entries[len(entries)-1]
	}
	if settled > 0 || left > 0 {
		zlog.Info(ctx, "projects.reservations: settled reservations", slog.Int("settled", settled), slog.Int("left", left))
	}
	return nil
}

// settle abandons entry and drops it once its cell holds no project under
// its id. false means the cell could not say so yet; a cell in down is not
// asked, and a cell that fails joins it.
func (r *ProjectReservations) settle(ctx context.Context, entry *domain.ProjectEntry, down map[string]bool) (bool, error) {
	if entry.State == domain.ProjectEntryReserving {
		abandoned, err := r.registry.AbandonReservation(ctx, entry.ProjectID)
		if err != nil {
			return false, err
		}
		if !abandoned {
			// It turned active since it was listed: the create finished.
			return true, nil
		}
	}
	if entry.Cell != "" {
		if down[entry.Cell] {
			return false, nil
		}
		status, body, err := r.cells.AbandonIn(ctx, entry.Cell, entry.ProjectID)
		if err != nil || status != http.StatusNoContent {
			if err == nil {
				err = fmt.Errorf("cell answered %d: %s", status, truncate(body, 200))
			}
			slog.WarnContext(ctx, "projects.reservations: the cell could not remove an abandoned project; trying again later",
				slog.String("project_id", entry.ProjectID), slog.String("cell", entry.Cell), slog.Any("err", err))
			down[entry.Cell] = true
			return false, nil
		}
	}
	if err := r.registry.DropReservation(ctx, entry.ProjectID); err != nil {
		return false, err
	}
	return true, nil
}
