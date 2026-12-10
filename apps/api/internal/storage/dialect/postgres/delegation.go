package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	delegationColumns    = `project_id, id, type, user_id, client_id, grantor, parent_id, resource, scopes, session_id, created_at, expires_at, revoked_at, revoked_reason, login_config_version, issuer, idp_id`
	createDelegationStmt = `INSERT INTO zitadel_nextgen.delegations` +
		` (project_id, id, type, user_id, client_id, grantor, parent_id, resource, scopes, session_id, expires_at, login_config_version, issuer, idp_id)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING created_at`
	getDelegationStmt    = `SELECT ` + delegationColumns + ` FROM zitadel_nextgen.delegations WHERE project_id = $1 AND id = $2`
	listDelegationsBase  = `SELECT ` + delegationColumns + ` FROM zitadel_nextgen.delegations WHERE project_id = `
	updateDelegationStmt = `UPDATE zitadel_nextgen.delegations SET scopes = $3, session_id = $4, expires_at = $5, login_config_version = $6` +
		` WHERE project_id = $1 AND id = $2 AND revoked_at IS NULL`
	// revokeDelegationsStmt walks the chain from the root down its children
	// and revokes each delegation not revoked yet. The walk passes through a
	// revoked delegation too: a child is revoked with its parent, so one left
	// standing under it is revoked now.
	revokeDelegationsStmt = `WITH RECURSIVE chain (id) AS (` +
		`SELECT id FROM zitadel_nextgen.delegations WHERE project_id = $1 AND id = $2` +
		` UNION SELECT d.id FROM zitadel_nextgen.delegations d JOIN chain ON d.project_id = $1 AND d.parent_id = chain.id` +
		`) UPDATE zitadel_nextgen.delegations SET revoked_at = $3,` +
		` revoked_reason = CASE WHEN id = $2 THEN $4 ELSE $5 END` +
		` WHERE project_id = $1 AND revoked_at IS NULL AND id IN (SELECT id FROM chain)` +
		` RETURNING ` + delegationColumns
	listDelegationsByVersionStmt = `SELECT ` + delegationColumns + ` FROM zitadel_nextgen.delegations` +
		` WHERE project_id = $1 AND login_config_version = $2 AND revoked_at IS NULL ORDER BY id`
	revokeIssuerDelegationsStmt = `UPDATE zitadel_nextgen.delegations SET revoked_at = $3, revoked_reason = $4` +
		` WHERE project_id = $1 AND issuer = $2 AND type = 'id_jag' AND revoked_at IS NULL` +
		` RETURNING ` + delegationColumns
	revokeUserDelegationsStmt = `UPDATE zitadel_nextgen.delegations SET revoked_at = $3, revoked_reason = $4` +
		` WHERE project_id = $1 AND user_id = $2 AND revoked_at IS NULL` +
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
	if err := s.client.QueryRow(ctx, createDelegationStmt,
		delegation.ProjectID,
		delegation.ID,
		string(delegation.Type),
		delegation.UserID,
		delegation.ClientID,
		delegation.Grantor,
		delegation.ParentID,
		delegation.Resource,
		consentScopesArg(delegation.Scopes),
		delegation.SessionID,
		delegation.ExpiresAt,
		delegation.LoginConfigVersion,
		delegation.Issuer,
		delegation.IDPID,
	).Scan(&delegation.CreatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// GetDelegation implements [service.DelegationStatements].
func (s delegationStatements) GetDelegation(ctx context.Context, projectID, id string) (*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, getDelegationStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	delegation, err := pgx.CollectExactlyOneRow(rows, scanDelegation)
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
		} else {
			c.WriteString(" AND (revoked_at IS NOT NULL OR expires_at <= ")
		}
		c.WriteArg(filter.Now)
		if !*filter.Active {
			c.WriteString(")")
		}
	}
	if afterID != "" {
		c.WriteString(" AND id > ")
		c.WriteArg(afterID)
	}
	c.WriteString(" ORDER BY id LIMIT ")
	c.WriteArg(limit)
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	delegations, err := pgx.CollectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return delegations, nil
}

// UpdateDelegation implements [service.DelegationStatements].
func (s delegationStatements) UpdateDelegation(ctx context.Context, delegation *domain.Delegation) error {
	tag, err := s.client.Exec(ctx, updateDelegationStmt,
		delegation.ProjectID,
		delegation.ID,
		consentScopesArg(delegation.Scopes),
		delegation.SessionID,
		delegation.ExpiresAt,
		delegation.LoginConfigVersion,
	)
	if err != nil {
		return wrapError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// RevokeDelegations implements [service.DelegationStatements].
func (s delegationStatements) RevokeDelegations(ctx context.Context, projectID, id string, now time.Time, reason string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, revokeDelegationsStmt, projectID, id, now, reason, domain.DelegationRevokedReasonParent)
	if err != nil {
		return nil, wrapError(err)
	}
	revoked, err := pgx.CollectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return revoked, nil
}

// RevokeUserDelegations implements [service.DelegationStatements].
func (s delegationStatements) RevokeUserDelegations(ctx context.Context, projectID, userID string, now time.Time, reason string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, revokeUserDelegationsStmt, projectID, userID, now, reason)
	if err != nil {
		return nil, wrapError(err)
	}
	revoked, err := pgx.CollectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return revoked, nil
}

// RevokeIssuerDelegations implements [service.DelegationStatements].
func (s delegationStatements) RevokeIssuerDelegations(ctx context.Context, projectID, issuer string, now time.Time, reason string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, revokeIssuerDelegationsStmt, projectID, issuer, now, reason)
	if err != nil {
		return nil, wrapError(err)
	}
	delegations, err := pgx.CollectRows(rows, scanDelegation)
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
	delegations, err := pgx.CollectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return delegations, nil
}

func scanDelegation(row pgx.CollectableRow) (*domain.Delegation, error) {
	var (
		delegation domain.Delegation
		kind       string
	)
	if err := row.Scan(
		&delegation.ProjectID,
		&delegation.ID,
		&kind,
		&delegation.UserID,
		&delegation.ClientID,
		&delegation.Grantor,
		&delegation.ParentID,
		&delegation.Resource,
		&delegation.Scopes,
		&delegation.SessionID,
		&delegation.CreatedAt,
		&delegation.ExpiresAt,
		&delegation.RevokedAt,
		&delegation.RevokedReason,
		&delegation.LoginConfigVersion,
		&delegation.Issuer,
		&delegation.IDPID,
	); err != nil {
		return nil, err
	}
	delegation.Type = domain.DelegationType(kind)
	return &delegation, nil
}

var _ service.DelegationStatements = (*delegationStatements)(nil)
