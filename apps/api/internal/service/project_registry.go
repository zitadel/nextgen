package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

const (
	// JobNameProjectRegistryReconcile is the periodic job of an `all` server
	// that corrects its registry of projects ([ReconcileProjectRegistry]).
	JobNameProjectRegistryReconcile = "project_registry.reconcile"
	// ProjectRegistryReconcilePeriod is how often it runs: how long a project
	// a release without a registry creates, while it still serves beside this
	// one, can be missing from its owner's list.
	ProjectRegistryReconcilePeriod = 5 * time.Minute
)

// ReconcileProjectRegistry makes the registry of projects (ADR 103 §1) of an
// `all` server of cellID say what its projects say. A release before the
// registry wrote no entry for the projects it created, and goes on creating,
// renaming, claiming and deleting projects without one until the last of its
// servers stops, or again after a rollback. Without an entry a project works
// and is in nobody's list.
func ReconcileProjectRegistry(ctx context.Context, pool StatementPool, cellID string) (err error) {
	ctx, end := startSpan(ctx, "ReconcileProjectRegistry")
	defer end(&err)

	changed, err := pool.Statements().ReconcileProjectRegistry(ctx, cellID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to reconcile the registry of projects")
	}
	if changed > 0 {
		slog.InfoContext(ctx, "project_registry.reconcile: corrected the registry of projects", slog.Int64("changed", changed))
	}
	return nil
}
