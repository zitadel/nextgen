package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/project"
)

const (
	projectDomainColumns    = `project_id, id, hostname, verification_token, created_at, verified_at`
	createProjectDomainStmt = `INSERT INTO project_domains (project_id, id, hostname, verification_token, created_at)` +
		` VALUES (?, ?, ?, ?, ?)`
	getProjectDomainStmt    = `SELECT ` + projectDomainColumns + ` FROM project_domains WHERE project_id = ? AND id = ?`
	getVerifiedDomainStmt   = `SELECT ` + projectDomainColumns + ` FROM project_domains WHERE hostname = ? AND verified_at IS NOT NULL`
	listProjectDomainsStmt  = `SELECT ` + projectDomainColumns + ` FROM project_domains`
	verifyProjectDomainStmt = `UPDATE project_domains SET verified_at = ?3` +
		` WHERE project_id = ?1 AND id = ?2 AND verified_at IS NULL RETURNING ` + projectDomainColumns
	deleteDomainsOfProjectStmt = `DELETE FROM project_domains WHERE project_id = ?`
	deleteProjectDomainStmt    = `DELETE FROM project_domains WHERE project_id = ? AND id = ? RETURNING ` + projectDomainColumns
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
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createProjectDomainStmt,
		projectDomain.ProjectID,
		projectDomain.ID,
		projectDomain.Hostname,
		projectDomain.VerificationToken,
		now,
	); err != nil {
		return wrapError(err)
	}
	projectDomain.CreatedAt = timeFromUnixNano(now)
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
		defer rows.Close()
		domains, err := collectRows(rows, scanProjectDomain)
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
	var (
		projectDomain *domain.ProjectDomain
		verified      bool
	)
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		rows, err := tx.Query(ctx, verifyProjectDomainStmt, projectID, id, now.UnixNano())
		if err != nil {
			return wrapError(err)
		}
		updated, err := collectRows(rows, scanProjectDomain)
		if err != nil {
			return wrapError(err)
		}
		if len(updated) == 1 {
			projectDomain, verified = updated[0], true
			return nil
		}
		// Unknown, or verified already: the read says which.
		projectDomain, verified = nil, false
		projectDomain, err = projectDomainStatements{client: tx}.GetProjectDomain(ctx, projectID, id)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return projectDomain, verified, nil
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
	defer rows.Close()
	projectDomain, err := collectExactlyOneRow(rows, scanProjectDomain)
	if err != nil {
		return nil, wrapError(err)
	}
	return projectDomain, nil
}

func scanProjectDomain(rows *sql.Rows) (*domain.ProjectDomain, error) {
	var (
		projectDomain = new(domain.ProjectDomain)
		createdNano   int64
		verifiedNano  sql.NullInt64
	)
	if err := rows.Scan(
		&projectDomain.ProjectID,
		&projectDomain.ID,
		&projectDomain.Hostname,
		&projectDomain.VerificationToken,
		&createdNano,
		&verifiedNano,
	); err != nil {
		return nil, err
	}
	projectDomain.CreatedAt = timeFromUnixNano(createdNano)
	if verifiedNano.Valid {
		projectDomain.VerifiedAt = new(timeFromUnixNano(verifiedNano.Int64))
	}
	return projectDomain, nil
}

var _ service.ProjectDomainStatements = (*projectDomainStatements)(nil)
