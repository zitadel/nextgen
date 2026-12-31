package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/project"
)

const (
	projectDomainColumns    = `project_id, id, hostname, verification_token, created_at, verified_at`
	createProjectDomainStmt = `INSERT INTO zitadel_nextgen.project_domains (project_id, id, hostname, verification_token)` +
		` VALUES ($1, $2, $3, $4) RETURNING created_at`
	getProjectDomainStmt    = `SELECT ` + projectDomainColumns + ` FROM zitadel_nextgen.project_domains WHERE project_id = $1 AND id = $2`
	getVerifiedDomainStmt   = `SELECT ` + projectDomainColumns + ` FROM zitadel_nextgen.project_domains WHERE hostname = $1 AND verified_at IS NOT NULL`
	listProjectDomainsStmt  = `SELECT ` + projectDomainColumns + ` FROM zitadel_nextgen.project_domains`
	verifyProjectDomainStmt = `UPDATE zitadel_nextgen.project_domains SET verified_at = $3` +
		` WHERE project_id = $1 AND id = $2 AND verified_at IS NULL RETURNING ` + projectDomainColumns
	deleteDomainsOfProjectStmt = `DELETE FROM zitadel_nextgen.project_domains WHERE project_id = $1`
	deleteProjectDomainStmt    = `DELETE FROM zitadel_nextgen.project_domains WHERE project_id = $1 AND id = $2 RETURNING ` + projectDomainColumns
)

type projectDomainStatements struct{ statement }

func newProjectDomainStatements(client queryExecutor) projectDomainStatements {
	return projectDomainStatements{client: client}
}

// CreateProjectDomain implements [service.ProjectDomainStatements].
func (s projectDomainStatements) CreateProjectDomain(ctx context.Context, projectDomain *domain.ProjectDomain) error {
	if err := ensureManagedID(&projectDomain.ID, domain.PrefixProjectDomain); err != nil {
		return err
	}
	if err := s.client.QueryRow(ctx, createProjectDomainStmt,
		projectDomain.ProjectID,
		projectDomain.ID,
		projectDomain.Hostname,
		projectDomain.VerificationToken,
	).Scan(&projectDomain.CreatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// GetProjectDomain implements [service.ProjectDomainStatements].
func (s projectDomainStatements) GetProjectDomain(ctx context.Context, projectID, id string) (*domain.ProjectDomain, error) {
	return s.one(ctx, getProjectDomainStmt, projectID, id)
}

// GetVerifiedProjectDomain implements [service.ProjectDomainStatements].
func (s projectDomainStatements) GetVerifiedProjectDomain(ctx context.Context, hostname string) (*domain.ProjectDomain, error) {
	return s.one(ctx, getVerifiedDomainStmt, hostname)
}

// ListProjectDomains implements [service.ProjectDomainStatements].
func (s projectDomainStatements) ListProjectDomains(ctx context.Context, opts *database.ListOptions[domain.ProjectDomainField]) (*database.ListResult[*domain.ProjectDomain], error) {
	domains, nextCursor, err := pagination.Page(opts.Pagination, project.DomainSchema, func(limit uint32) ([]*domain.ProjectDomain, error) {
		opts := opts.WithLimit(limit)
		var compiler statementCompiler
		if err := compileList(ctx, &compiler, listProjectDomainsStmt, opts, project.DomainSchema, "", ""); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		domains, err := pgx.CollectRows(rows, scanProjectDomain)
		if err != nil {
			return nil, wrapError(err)
		}
		return domains, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.ProjectDomain]{Items: domains, NextCursor: nextCursor}, nil
}

// VerifyProjectDomain implements [service.ProjectDomainStatements].
func (s projectDomainStatements) VerifyProjectDomain(ctx context.Context, projectID, id string, now time.Time) (*domain.ProjectDomain, bool, error) {
	rows, err := s.client.Query(ctx, verifyProjectDomainStmt, projectID, id, now)
	if err != nil {
		return nil, false, wrapError(err)
	}
	updated, err := pgx.CollectRows(rows, scanProjectDomain)
	if err != nil {
		return nil, false, wrapError(err)
	}
	if len(updated) == 1 {
		return updated[0], true, nil
	}
	// Unknown, or verified already: the read says which.
	projectDomain, err := s.GetProjectDomain(ctx, projectID, id)
	if err != nil {
		return nil, false, err
	}
	return projectDomain, false, nil
}

// DeleteProjectDomain implements [service.ProjectDomainStatements].
func (s projectDomainStatements) DeleteProjectDomain(ctx context.Context, projectID, id string) (*domain.ProjectDomain, error) {
	return s.one(ctx, deleteProjectDomainStmt, projectID, id)
}

// DeleteDomainsOfProject implements [service.ProjectDomainStatements].
func (s projectDomainStatements) DeleteDomainsOfProject(ctx context.Context, projectID string) error {
	_, err := s.client.Exec(ctx, deleteDomainsOfProjectStmt, projectID)
	return wrapError(err)
}

func (s projectDomainStatements) one(ctx context.Context, stmt string, args ...any) (*domain.ProjectDomain, error) {
	rows, err := s.client.Query(ctx, stmt, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	projectDomain, err := pgx.CollectExactlyOneRow(rows, scanProjectDomain)
	if err != nil {
		return nil, wrapError(err)
	}
	return projectDomain, nil
}

func scanProjectDomain(row pgx.CollectableRow) (*domain.ProjectDomain, error) {
	projectDomain := new(domain.ProjectDomain)
	if err := row.Scan(
		&projectDomain.ProjectID,
		&projectDomain.ID,
		&projectDomain.Hostname,
		&projectDomain.VerificationToken,
		&projectDomain.CreatedAt,
		&projectDomain.VerifiedAt,
	); err != nil {
		return nil, err
	}
	return projectDomain, nil
}

var _ service.ProjectDomainStatements = (*projectDomainStatements)(nil)
