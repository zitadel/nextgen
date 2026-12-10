package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	delegationColumns    = `project_id, id, type, user_id, client_id, grantor, parent_id, resource, scopes, session_id, created_at, expires_at, revoked_at, revoked_reason, login_config_version, issuer, idp_id`
	createDelegationStmt = `INSERT INTO delegations` +
		` (project_id, id, type, user_id, client_id, grantor, parent_id, resource, scopes, session_id, created_at, expires_at, login_config_version, issuer, idp_id)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	getDelegationStmt    = `SELECT ` + delegationColumns + ` FROM delegations WHERE project_id = ? AND id = ?`
	listDelegationsBase  = `SELECT ` + delegationColumns + ` FROM delegations WHERE project_id = `
	updateDelegationStmt = `UPDATE delegations SET scopes = ?, session_id = ?, expires_at = ?, login_config_version = ?` +
		` WHERE project_id = ? AND id = ? AND revoked_at IS NULL`
	// revokeDelegationsStmt walks the chain from the root down its children;
	// see the postgres peer.
	revokeDelegationsStmt = `WITH RECURSIVE chain (id) AS (` +
		`SELECT id FROM delegations WHERE project_id = ?1 AND id = ?2` +
		` UNION SELECT d.id FROM delegations d JOIN chain ON d.project_id = ?1 AND d.parent_id = chain.id` +
		`) UPDATE delegations SET revoked_at = ?3,` +
		` revoked_reason = CASE WHEN id = ?2 THEN ?4 ELSE ?5 END` +
		` WHERE project_id = ?1 AND revoked_at IS NULL AND id IN (SELECT id FROM chain)` +
		` RETURNING ` + delegationColumns
	listDelegationsByVersionStmt = `SELECT ` + delegationColumns + ` FROM delegations` +
		` WHERE project_id = ? AND login_config_version = ? AND revoked_at IS NULL ORDER BY id`
	revokeIssuerDelegationsStmt = `UPDATE delegations SET revoked_at = ?3, revoked_reason = ?4` +
		` WHERE project_id = ?1 AND issuer = ?2 AND type = 'id_jag' AND revoked_at IS NULL` +
		` RETURNING ` + delegationColumns
	revokeUserDelegationsStmt = `UPDATE delegations SET revoked_at = ?3, revoked_reason = ?4` +
		` WHERE project_id = ?1 AND user_id = ?2 AND revoked_at IS NULL` +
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
		delegation.ParentID,
		delegation.Resource,
		scopes,
		delegation.SessionID,
		now,
		delegation.ExpiresAt.UnixNano(),
		delegation.LoginConfigVersion,
		delegation.Issuer,
		delegation.IDPID,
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

// UpdateDelegation implements [service.DelegationStatements].
func (s delegationStatements) UpdateDelegation(ctx context.Context, delegation *domain.Delegation) error {
	scopes, err := encodeJSON(consentScopes(delegation.Scopes))
	if err != nil {
		return wrapError(err)
	}
	result, err := s.client.Exec(ctx, updateDelegationStmt,
		scopes,
		delegation.SessionID,
		delegation.ExpiresAt.UnixNano(),
		delegation.LoginConfigVersion,
		delegation.ProjectID,
		delegation.ID,
	)
	if err != nil {
		return wrapError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return wrapError(err)
	}
	if affected == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// RevokeDelegations implements [service.DelegationStatements].
func (s delegationStatements) RevokeDelegations(ctx context.Context, projectID, id string, now time.Time, reason string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, revokeDelegationsStmt, projectID, id, now.UnixNano(), reason, domain.DelegationRevokedReasonParent)
	if err != nil {
		return nil, wrapError(err)
	}
	revoked, err := collectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return revoked, nil
}

// RevokeUserDelegations implements [service.DelegationStatements].
func (s delegationStatements) RevokeUserDelegations(ctx context.Context, projectID, userID string, now time.Time, reason string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, revokeUserDelegationsStmt, projectID, userID, now.UnixNano(), reason)
	if err != nil {
		return nil, wrapError(err)
	}
	revoked, err := collectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return revoked, nil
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

// ListDelegationsByLoginConfigVersion implements [service.DelegationStatements].
func (s delegationStatements) ListDelegationsByLoginConfigVersion(ctx context.Context, projectID, version string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, listDelegationsByVersionStmt, projectID, version)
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
		&delegation.ParentID,
		&delegation.Resource,
		&scopes,
		&delegation.SessionID,
		&createdNano,
		&expiresNano,
		&revokedNano,
		&delegation.RevokedReason,
		&delegation.LoginConfigVersion,
		&delegation.Issuer,
		&delegation.IDPID,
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
