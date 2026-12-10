package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	delegationColumns    = `project_id, id, type, user_id, client_id, grantor, resource, scopes, issuer, created_at, expires_at, revoked_at, revoked_reason`
	createDelegationStmt = `INSERT INTO delegations` +
		` (project_id, id, type, user_id, client_id, grantor, resource, scopes, issuer, created_at, expires_at)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	getDelegationStmt    = `SELECT ` + delegationColumns + ` FROM delegations WHERE project_id = ? AND id = ?`
	listDelegationsBase  = `SELECT ` + delegationColumns + ` FROM delegations WHERE project_id = `
	revokeDelegationStmt = `UPDATE delegations SET revoked_at = ?3, revoked_reason = ?4` +
		` WHERE project_id = ?1 AND id = ?2 AND revoked_at IS NULL` +
		` RETURNING ` + delegationColumns
	revokeIssuerDelegationsStmt = `UPDATE delegations SET revoked_at = ?3, revoked_reason = ?4` +
		` WHERE project_id = ?1 AND issuer = ?2 AND revoked_at IS NULL` +
		` RETURNING ` + delegationColumns
)

type delegationStatements struct{ statement }

func newDelegationStatements(client queryExecutor) delegationStatements {
	return delegationStatements{client: client}
}

// CreateDelegation implements [service.DelegationStatements].
func (s delegationStatements) CreateDelegation(ctx context.Context, delegation *domain.Delegation) error {
	if err := ensureManagedID(&delegation.ID, domain.PrefixDelegation); err != nil {
		return err
	}
	scopes, err := encodeJSON(consentScopes(delegation.Scopes))
	if err != nil {
		return wrapError(err)
	}
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createDelegationStmt,
		delegation.ProjectID,
		delegation.ID,
		string(delegation.Type),
		delegation.UserID,
		delegation.ClientID,
		delegation.Grantor,
		delegation.Resource,
		scopes,
		delegation.Issuer,
		now,
		delegation.ExpiresAt.UnixNano(),
	); err != nil {
		return wrapError(err)
	}
	delegation.CreatedAt = timeFromUnixNano(now)
	return nil
}

// GetDelegation implements [service.DelegationStatements].
func (s delegationStatements) GetDelegation(ctx context.Context, projectID, id string) (*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, getDelegationStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	delegation, err := collectExactlyOneRow(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return delegation, nil
}

// ListDelegations implements [service.DelegationStatements].
func (s delegationStatements) ListDelegations(ctx context.Context, filter domain.DelegationFilter, afterID string, limit int) ([]*domain.Delegation, error) {
	var c statementCompiler
	c.WriteString(listDelegationsBase)
	c.WriteArg(filter.ProjectID)
	for _, field := range []struct{ column, value string }{
		{"user_id", filter.UserID},
		{"client_id", filter.ClientID},
		{"resource", filter.Resource},
		{"type", string(filter.Type)},
		{"issuer", filter.Issuer},
	} {
		if field.value == "" {
			continue
		}
		c.WriteString(" AND ")
		c.WriteString(field.column)
		c.WriteString(" = ")
		c.WriteArg(field.value)
	}
	if filter.Active != nil {
		if *filter.Active {
			c.WriteString(" AND revoked_at IS NULL AND expires_at > ")
			c.WriteArg(filter.Now)
		} else {
			c.WriteString(" AND (revoked_at IS NOT NULL OR expires_at <= ")
			c.WriteArg(filter.Now)
			c.WriteString(")")
		}
	}
	if afterID != "" {
		c.WriteString(" AND id > ")
		c.WriteArg(afterID)
	}
	c.WriteString(" ORDER BY id LIMIT ")
	c.WriteArg(int64(limit))
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	delegations, err := collectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return delegations, nil
}

// RevokeDelegation implements [service.DelegationStatements].
func (s delegationStatements) RevokeDelegation(ctx context.Context, projectID, id string, now time.Time, reason string) (*domain.Delegation, bool, error) {
	var (
		delegation *domain.Delegation
		revoked    bool
	)
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		rows, err := tx.Query(ctx, revokeDelegationStmt, projectID, id, now.UnixNano(), reason)
		if err != nil {
			return wrapError(err)
		}
		updated, err := collectRows(rows, scanDelegation)
		if err != nil {
			return wrapError(err)
		}
		if len(updated) == 1 {
			delegation, revoked = updated[0], true
			return nil
		}
		// Unknown, or revoked already: the read says which.
		delegation, err = delegationStatements{client: tx}.GetDelegation(ctx, projectID, id)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return delegation, revoked, nil
}

// RevokeIssuerDelegations implements [service.DelegationStatements].
func (s delegationStatements) RevokeIssuerDelegations(ctx context.Context, projectID, issuer string, now time.Time, reason string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, revokeIssuerDelegationsStmt, projectID, issuer, now.UnixNano(), reason)
	if err != nil {
		return nil, wrapError(err)
	}
	delegations, err := collectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return delegations, nil
}

func scanDelegation(rows *sql.Rows) (*domain.Delegation, error) {
	var (
		delegation               domain.Delegation
		kind, scopes             string
		createdNano, expiresNano int64
		revokedNano              sql.NullInt64
	)
	if err := rows.Scan(
		&delegation.ProjectID,
		&delegation.ID,
		&kind,
		&delegation.UserID,
		&delegation.ClientID,
		&delegation.Grantor,
		&delegation.Resource,
		&scopes,
		&delegation.Issuer,
		&createdNano,
		&expiresNano,
		&revokedNano,
		&delegation.RevokedReason,
	); err != nil {
		return nil, err
	}
	var err error
	if delegation.Scopes, err = decodeJSONStrings(scopes); err != nil {
		return nil, fmt.Errorf("decode delegation scopes: %w", err)
	}
	delegation.Type = domain.DelegationType(kind)
	delegation.CreatedAt = timeFromUnixNano(createdNano)
	delegation.ExpiresAt = timeFromUnixNano(expiresNano)
	if revokedNano.Valid {
		delegation.RevokedAt = new(timeFromUnixNano(revokedNano.Int64))
	}
	return &delegation, nil
}

var _ service.DelegationStatements = (*delegationStatements)(nil)
