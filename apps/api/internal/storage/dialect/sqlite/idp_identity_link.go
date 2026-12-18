package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/idpidentitylink"
)

const (
	createIDPIdentityLinkStmt = `INSERT INTO idp_identity_links ` +
		`(project_id, id, connection_id, subject, user_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`

	deleteIDPIdentityLinkStmt = `DELETE FROM idp_identity_links WHERE project_id = ? AND user_id = ? AND id = ?`

	idpIdentityLinkQuery = `SELECT project_id, id, connection_id, subject, user_id, created_at
FROM idp_identity_links`

	// idpIdentityLinkNamedQuery adds the display name of the connection's
	// newest revision. The name is a seek through the unique index on
	// (project_id, connection_id, created_at), one per link on the page, so it
	// costs no extra round trip. The subquery sits in the select list, so the
	// list filter's column names stay unambiguous.
	idpIdentityLinkNamedQuery = `SELECT l.project_id, l.id, l.connection_id, l.subject, l.user_id, l.created_at,
 COALESCE((SELECT json_extract(r.document, '$.display_name')
   FROM idp_connection_revisions r
   WHERE r.project_id = l.project_id AND r.connection_id = l.connection_id
   ORDER BY r.created_at DESC LIMIT 1), '') AS connection_name
FROM idp_identity_links l`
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
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createIDPIdentityLinkStmt,
		link.ProjectID,
		link.ID,
		link.ConnectionID,
		link.Subject,
		link.UserID,
		now,
	); err != nil {
		return wrapError(err)
	}
	link.CreatedAt = timeFromUnixNano(now)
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
	defer rows.Close()
	link, err := collectExactlyOneRow(rows, scanIDPIdentityLink)
	if err != nil {
		return nil, wrapError(err)
	}
	return link, nil
}

// ListIDPIdentityLinks implements [service.IDPIdentityLinkStatements].
func (s idpIdentityLinkStatements) ListIDPIdentityLinks(ctx context.Context, filter *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
	return s.listIDPIdentityLinks(ctx, idpIdentityLinkQuery, scanIDPIdentityLink, filter)
}

// ListNamedIDPIdentityLinks implements [service.IDPIdentityLinkStatements].
func (s idpIdentityLinkStatements) ListNamedIDPIdentityLinks(ctx context.Context, filter *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
	return s.listIDPIdentityLinks(ctx, idpIdentityLinkNamedQuery, scanNamedIDPIdentityLink, filter)
}

func (s idpIdentityLinkStatements) listIDPIdentityLinks(ctx context.Context, query string, scan func(*sql.Rows) (*domain.IDPIdentityLink, error), filter *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
	links, nextCursor, err := pagination.Page(filter.Pagination, idpidentitylink.Schema, func(limit uint32) ([]*domain.IDPIdentityLink, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileRead(&compiler, idpIdentityLinkNamedQuery, filter, idpidentitylink.Schema); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		links, err := collectRows(rows, scanNamedIDPIdentityLink)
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
	n, err := execAffected(ctx, s.client, deleteIDPIdentityLinkStmt, projectID, userID, linkID)
	if err != nil {
		return err
	}
	if n == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

func scanNamedIDPIdentityLink(rows *sql.Rows) (*domain.IDPIdentityLink, error) {
	var (
		link        domain.IDPIdentityLink
		createdNano int64
	)
	if err := rows.Scan(
		&link.ProjectID,
		&link.ID,
		&link.ConnectionID,
		&link.Subject,
		&link.UserID,
		&createdNano,
		&link.ConnectionName,
	); err != nil {
		return nil, err
	}
	link.CreatedAt = timeFromUnixNano(createdNano)
	return &link, nil
}

func scanIDPIdentityLink(rows *sql.Rows) (*domain.IDPIdentityLink, error) {
	var (
		link        domain.IDPIdentityLink
		createdNano int64
	)
	if err := rows.Scan(
		&link.ProjectID,
		&link.ID,
		&link.ConnectionID,
		&link.Subject,
		&link.UserID,
		&createdNano,
	); err != nil {
		return nil, err
	}
	link.CreatedAt = timeFromUnixNano(createdNano)
	return &link, nil
}

var _ service.IDPIdentityLinkStatements = (*idpIdentityLinkStatements)(nil)
