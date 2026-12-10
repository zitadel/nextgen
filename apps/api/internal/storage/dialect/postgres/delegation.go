package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	delegationColumns    = `project_id, id, type, user_id, client_id, grantor, resource, scopes, issuer, created_at, expires_at, revoked_at, revoked_reason`
	createDelegationStmt = `INSERT INTO zitadel_nextgen.delegations` +
		` (project_id, id, type, user_id, client_id, grantor, resource, scopes, issuer, expires_at)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING created_at`
	getDelegationStmt   = `SELECT ` + delegationColumns + ` FROM zitadel_nextgen.delegations WHERE project_id = $1 AND id = $2`
	listDelegationsBase = `SELECT ` + delegationColumns + ` FROM zitadel_nextgen.delegations WHERE project_id = `
	// revokeDelegationStmt revokes the delegation unless it already is, and
	// answers it with whether it did: the CTE holds the row it updated, and
	// the second arm, reading the snapshot before the update, the row it
	// left as it was.
	revokeDelegationStmt = `WITH revoked AS (UPDATE zitadel_nextgen.delegations SET revoked_at = $3, revoked_reason = $4` +
		` WHERE project_id = $1 AND id = $2 AND revoked_at IS NULL RETURNING ` + delegationColumns + `)` +
		` SELECT ` + delegationColumns + `, true FROM revoked` +
		` UNION ALL SELECT ` + delegationColumns + `, false FROM zitadel_nextgen.delegations` +
		` WHERE project_id = $1 AND id = $2 AND NOT EXISTS (SELECT 1 FROM revoked)`
	revokeIssuerDelegationsStmt = `UPDATE zitadel_nextgen.delegations SET revoked_at = $3, revoked_reason = $4` +
		` WHERE project_id = $1 AND issuer = $2 AND revoked_at IS NULL` +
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
		delegation.Resource,
		consentScopesArg(delegation.Scopes),
		delegation.Issuer,
		delegation.ExpiresAt,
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

// RevokeDelegation implements [service.DelegationStatements].
func (s delegationStatements) RevokeDelegation(ctx context.Context, projectID, id string, now time.Time, reason string) (*domain.Delegation, bool, error) {
	rows, err := s.client.Query(ctx, revokeDelegationStmt, projectID, id, now, reason)
	if err != nil {
		return nil, false, wrapError(err)
	}
	var revoked bool
	delegation, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (*domain.Delegation, error) {
		return scanDelegationRow(row, &revoked)
	})
	if err != nil {
		return nil, false, wrapError(err)
	}
	return delegation, revoked, nil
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

func scanDelegation(row pgx.CollectableRow) (*domain.Delegation, error) {
	return scanDelegationRow(row)
}

// scanDelegationRow scans a delegation's columns, and into extra the
// columns a statement selects after them.
func scanDelegationRow(row pgx.CollectableRow, extra ...any) (*domain.Delegation, error) {
	var (
		delegation domain.Delegation
		kind       string
	)
	if err := row.Scan(append([]any{
		&delegation.ProjectID,
		&delegation.ID,
		&kind,
		&delegation.UserID,
		&delegation.ClientID,
		&delegation.Grantor,
		&delegation.Resource,
		&delegation.Scopes,
		&delegation.Issuer,
		&delegation.CreatedAt,
		&delegation.ExpiresAt,
		&delegation.RevokedAt,
		&delegation.RevokedReason,
	}, extra...)...); err != nil {
		return nil, err
	}
	delegation.Type = domain.DelegationType(kind)
	return &delegation, nil
}

var _ service.DelegationStatements = (*delegationStatements)(nil)
