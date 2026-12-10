package service

import (
	"context"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ProjectRegistry is what a control plane needs of the project service to
// create projects in its cells and keep their registry entries (D94). The
// control plane names the id, its cell creates the project under it, and the
// entry turns active with the project's place in the authorization index and
// its owner, in one transaction. A reservation nobody settles is abandoned by
// the sweeper.
type ProjectRegistry interface {
	// CheckCanOwn refuses a person who could not own a new project (no
	// personal team), before the project's cell is asked to create it.
	CheckCanOwn(ctx context.Context, platformProjectID, userID string) error
	// Reserve writes entry as a reservation, minting its id.
	Reserve(ctx context.Context, entry *domain.ProjectEntry) error
	// Activate makes the reservation active with the name and origins the
	// cell created the project with, indexes the project for authorization
	// and, when owner is set, makes owner's personal team in
	// platformProjectID own it. Returns domain.ErrUnavailable when the
	// reservation is gone (a sweeper abandoned it): a new create may succeed.
	Activate(ctx context.Context, id, name string, origins []domain.Origin, platformProjectID, owner string) (*domain.Project, error)
	// DropReservation removes a reservation the cell refused.
	DropReservation(ctx context.Context, id string) error
	// AbandonReservation marks a reservation abandoning; false when it was
	// not reserving any more (it turned active, or another sweep took it).
	AbandonReservation(ctx context.Context, id string) (bool, error)
	// Unsettled lists at most limit entries that are not active and were
	// reserved before before, oldest first, starting after the entry after
	// (in that order) or at the oldest where after is nil.
	Unsettled(ctx context.Context, before time.Time, after *domain.ProjectEntry, limit int) ([]*domain.ProjectEntry, error)
	// Describe writes the name and origins of a project a cell holds, as the
	// cell reports them.
	Describe(ctx context.Context, id, name string, origins []domain.Origin) error
}

var _ ProjectRegistry = (*projectService)(nil)

// CheckCanOwn implements [ProjectRegistry].
func (s *projectService) CheckCanOwn(ctx context.Context, platformProjectID, userID string) (err error) {
	ctx, end := startSpan(ctx, "ProjectService.CheckCanOwn")
	defer end(&err)
	if platformProjectID == "" || userID == "" {
		return domain.ErrClaimNoPersonalTeam()
	}
	stmts := s.v2Pool.Statements()
	if _, err := stmts.GetPersonalTeamForUser(ctx, platformProjectID, userID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return personalTeamRefusal(ctx, stmts, platformProjectID, userID)
		}
		return domain.ErrInternal(err).WithMessage("failed to look up the personal team")
	}
	return nil
}

// Reserve implements [ProjectRegistry].
func (s *projectService) Reserve(ctx context.Context, entry *domain.ProjectEntry) (err error) {
	ctx, end := startSpan(ctx, "ProjectService.Reserve")
	defer end(&err)
	project, err := domain.NewProject(entry.Name, entry.Origins)
	if err != nil {
		return err
	}
	if err := s.originValidator.ValidateAll(project.Origins); err != nil {
		return err
	}
	entry.Name, entry.Origins = project.Name, project.Origins
	if err := s.v2Pool.Statements().ReserveProject(ctx, entry); err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		return domain.ErrInternal(err).WithMessage("failed to reserve the project")
	}
	return nil
}

// Activate implements [ProjectRegistry].
func (s *projectService) Activate(ctx context.Context, id, name string, origins []domain.Origin, platformProjectID, owner string) (_ *domain.Project, err error) {
	ctx, end := startSpan(ctx, "ProjectService.Activate")
	defer end(&err)
	var project *domain.Project
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		entry, err := stmts.ActivateProject(ctx, id, name, origins)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				// The cell answered after the sweeper gave the reservation
				// up; the sweeper removes what the cell created. Nothing was
				// made, and a new create may succeed.
				return domain.ErrUnavailable().WithMessage("the project's region answered too late; create it again").WithParent(err)
			}
			return domain.ErrInternal(err).WithMessage("failed to activate the project")
		}
		if err := stmts.UpsertResourceScope(ctx, domain.NewProjectResourceScope(id)); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to index the project")
		}
		project = &domain.Project{
			ID:        entry.ProjectID,
			Name:      entry.Name,
			Origins:   entry.Origins,
			CreatedAt: entry.CreatedAt,
			UpdatedAt: entry.UpdatedAt,
			Cell:      entry.Cell,
		}
		if owner == "" {
			return nil
		}
		team, err := stmts.GetPersonalTeamForUser(ctx, platformProjectID, owner)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return personalTeamRefusal(ctx, stmts, platformProjectID, owner)
			}
			return err
		}
		asgn := domain.NewClaimTeamAssignment(id, team.ID)
		if err := stmts.CreateAuthzAssignment(ctx, asgn); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to attach the project to its owning team")
		}
		if err := emitRoleAssignmentCreated(ctx, stmts, asgn); err != nil {
			return err
		}
		project.OwningTeamID = team.ID
		return nil
	})
	if err != nil {
		err = mapStorageError(err)
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to commit transaction")
	}
	return project, nil
}

// DropReservation implements [ProjectRegistry].
func (s *projectService) DropReservation(ctx context.Context, id string) (err error) {
	ctx, end := startSpan(ctx, "ProjectService.DropReservation")
	defer end(&err)
	if _, err := s.v2Pool.Statements().DropProjectReservation(ctx, id); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to drop the reservation")
	}
	return nil
}

// AbandonReservation implements [ProjectRegistry].
func (s *projectService) AbandonReservation(ctx context.Context, id string) (_ bool, err error) {
	ctx, end := startSpan(ctx, "ProjectService.AbandonReservation")
	defer end(&err)
	changed, err := s.v2Pool.Statements().AbandonProjectReservation(ctx, id)
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to abandon the reservation")
	}
	return changed, nil
}

// Unsettled implements [ProjectRegistry].
func (s *projectService) Unsettled(ctx context.Context, before time.Time, after *domain.ProjectEntry, limit int) (_ []*domain.ProjectEntry, err error) {
	ctx, end := startSpan(ctx, "ProjectService.Unsettled")
	defer end(&err)
	entries, err := s.v2Pool.Statements().UnsettledProjectEntries(ctx, before, after, limit)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list reservations")
	}
	return entries, nil
}

// Describe implements [ProjectRegistry].
func (s *projectService) Describe(ctx context.Context, id, name string, origins []domain.Origin) (err error) {
	ctx, end := startSpan(ctx, "ProjectService.Describe")
	defer end(&err)
	if err := s.v2Pool.Statements().DescribeProjectEntry(ctx, id, name, domain.NormalizeOrigins(origins)); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrProjectNotFound()
		}
		return domain.ErrInternal(err).WithMessage("failed to describe the project")
	}
	return nil
}
