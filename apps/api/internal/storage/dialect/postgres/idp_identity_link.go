package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/idpidentitylink"
)

const (
	createIDPIdentityLinkStmt = `INSERT INTO zitadel_nextgen.idp_identity_links ` +
		`(project_id, id, connection_id, subject, user_id, email) VALUES ($1, $2, $3, $4, $5, NULLIF($6::text, '')) RETURNING created_at`

	deleteIDPIdentityLinkStmt = `DELETE FROM zitadel_nextgen.idp_identity_links ` +
		`WHERE project_id = $1 AND user_id = $2 AND id = $3`

	// One row per link, joined to the newest revision of its connection, whose
	// document carries the display name. The join and the newest check read the
	// connection's revisions through the unique index on (project_id,
	// connection_id, created_at), so the name costs no extra query.
	idpIdentityLinkQuery = `SELECT l.project_id, l.id, l.connection_id, l.subject, l.user_id, l.created_at,` +
		` COALESCE(r.document->>'display_name', ''), COALESCE(l.email, '')
FROM zitadel_nextgen.idp_identity_links l
JOIN zitadel_nextgen.idp_connection_revisions r
  ON r.project_id = l.project_id AND r.connection_id = l.connection_id AND ` + newestIDPRevision
)

type idpIdentityLinkStatements struct{ statement }

func newIDPIdentityLinkStatements(client queryExecutor) idpIdentityLinkStatements {
	return idpIdentityLinkStatements{client: client}
}

// CreateIDPIdentityLink implements [service.IDPIdentityLinkStatements].
func (s idpIdentityLinkStatements) CreateIDPIdentityLink(ctx context.Context, link *domain.IDPIdentityLink) error {
	if err := ensureManagedID(&link.ID, domain.PrefixIDPIdentityLink); err != nil {
		return err
	}
	if err := s.client.QueryRow(ctx, createIDPIdentityLinkStmt,
		link.ProjectID,
		link.ID,
		link.ConnectionID,
		link.Subject,
		link.UserID,
		link.Email,
	).Scan(&link.CreatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// GetIDPIdentityLink implements [service.IDPIdentityLinkStatements].
func (s idpIdentityLinkStatements) GetIDPIdentityLink(ctx context.Context, filter database.Filter[domain.IDPIdentityLinkField]) (*domain.IDPIdentityLink, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, idpIdentityLinkQuery, &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: filter,
	}, idpidentitylink.Schema); err != nil {
		return nil, err
	}

	rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	link, err := pgx.CollectExactlyOneRow(rows, scanIDPIdentityLink)
	if err != nil {
		return nil, wrapError(err)
	}
	return link, nil
}

// ListIDPIdentityLinks implements [service.IDPIdentityLinkStatements].
func (s idpIdentityLinkStatements) ListIDPIdentityLinks(ctx context.Context, filter *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
	links, nextCursor, err := pagination.Page(filter.Pagination, idpidentitylink.Schema, func(limit uint32) ([]*domain.IDPIdentityLink, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileRead(&compiler, idpIdentityLinkQuery, filter, idpidentitylink.Schema); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		links, err := pgx.CollectRows(rows, scanIDPIdentityLink)
		if err != nil {
			return nil, wrapError(err)
		}
		return links, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.IDPIdentityLink]{Items: links, NextCursor: nextCursor}, nil
}

// DeleteIDPIdentityLink implements [service.IDPIdentityLinkStatements].
func (s idpIdentityLinkStatements) DeleteIDPIdentityLink(ctx context.Context, projectID, userID, linkID string) error {
	tag, err := s.client.Exec(ctx, deleteIDPIdentityLinkStmt, projectID, userID, linkID)
	if err != nil {
		return wrapError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// LockUserSignInMethods implements [service.IDPIdentityLinkStatements]. It
// takes the lock a password change takes, so an unlink and a password change
// of one user do not run side by side.
func (s idpIdentityLinkStatements) LockUserSignInMethods(ctx context.Context, projectID, userID string) error {
	_, err := s.client.Exec(ctx, lockUserForPasswordStmt, projectID, userID)
	return wrapError(err)
}

func scanIDPIdentityLink(row pgx.CollectableRow) (*domain.IDPIdentityLink, error) {
	link := new(domain.IDPIdentityLink)
	if err := row.Scan(
		&link.ProjectID,
		&link.ID,
		&link.ConnectionID,
		&link.Subject,
		&link.UserID,
		&link.CreatedAt,
		&link.ConnectionName,
		&link.Email,
	); err != nil {
		return nil, err
	}
	return link, nil
}

var _ service.IDPIdentityLinkStatements = (*idpIdentityLinkStatements)(nil)
