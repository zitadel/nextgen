package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	delegationColumns    = `project_id, id, type, user_id, client_id, grantor, idp_connection_id, resource, scopes, issuer, created_at, expires_at, revoked_at, revoked_reason`
	createDelegationStmt = `INSERT INTO zitadel_nextgen.delegations` +
		` (project_id, id, type, user_id, client_id, grantor, idp_connection_id, resource, scopes, issuer, expires_at)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING created_at`
	getDelegationStmt                = `SELECT ` + delegationColumns + ` FROM zitadel_nextgen.delegations WHERE project_id = $1 AND id = $2`
	getDelegationForVerificationStmt = `SELECT d.project_id, d.id, d.type, d.user_id, d.client_id, d.grantor, d.idp_connection_id,` +
		` d.resource, d.scopes, d.issuer, d.created_at, d.expires_at, d.revoked_at, d.revoked_reason,` +
		` COALESCE(u.status = 'active', FALSE)` +
		` FROM zitadel_nextgen.delegations d` +
		` LEFT JOIN zitadel_nextgen.users u ON u.project_id = d.project_id AND u.id = d.user_id` +
		` WHERE d.project_id = $1 AND d.id = $2`
	listDelegationsStmt = `SELECT ` + delegationColumns + ` FROM zitadel_nextgen.delegations`
	// revokeDelegationStmt revokes the delegation unless it already is. A
	// concurrent revoke holds the row until it commits; this one then reads
	// the row again, finds it revoked, and updates nothing.
	revokeDelegationStmt = `UPDATE zitadel_nextgen.delegations SET revoked_at = $3, revoked_reason = $4` +
		` WHERE project_id = $1 AND id = $2 AND revoked_at IS NULL RETURNING ` + delegationColumns
	revokeIDPDelegationsStmt = `UPDATE zitadel_nextgen.delegations SET revoked_at = $3, revoked_reason = $4` +
		` WHERE project_id = $1 AND idp_connection_id = $2 AND revoked_at IS NULL AND expires_at > $3` +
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
		delegation.IDPConnectionID,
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

// GetDelegationForVerification implements [service.DelegationStatements].
func (s delegationStatements) GetDelegationForVerification(ctx context.Context, projectID, id string) (*domain.Delegation, bool, error) {
	rows, err := s.client.Query(ctx, getDelegationForVerificationStmt, projectID, id)
	if err != nil {
		return nil, false, wrapError(err)
	}
	type result struct {
		delegation *domain.Delegation
		userActive bool
	}
	got, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (result, error) {
		var userActive bool
		delegation, err := scanDelegationWith(row, &userActive)
		return result{delegation: delegation, userActive: userActive}, err
	})
	if err != nil {
		return nil, false, wrapError(err)
	}
	return got.delegation, got.userActive, nil
}

// ListDelegations implements [service.DelegationStatements].
func (s delegationStatements) ListDelegations(ctx context.Context, opts *database.ListOptions[domain.DelegationField]) (*database.ListResult[*domain.Delegation], error) {
	delegations, nextCursor, err := pagination.Page(opts.Pagination, authz.DelegationSchema, func(limit uint32) ([]*domain.Delegation, error) {
		opts := opts.WithLimit(limit)
		var compiler statementCompiler
		if err := compileList(ctx, &compiler, listDelegationsStmt, opts, authz.DelegationSchema, "", ""); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		delegations, err := pgx.CollectRows(rows, scanDelegation)
		if err != nil {
			return nil, wrapError(err)
		}
		return delegations, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Delegation]{Items: delegations, NextCursor: nextCursor}, nil
}

// RevokeDelegation implements [service.DelegationStatements].
func (s delegationStatements) RevokeDelegation(ctx context.Context, projectID, id string, now time.Time, reason string) (*domain.Delegation, bool, error) {
	rows, err := s.client.Query(ctx, revokeDelegationStmt, projectID, id, now, reason)
	if err != nil {
		return nil, false, wrapError(err)
	}
	updated, err := pgx.CollectRows(rows, scanDelegation)
	if err != nil {
		return nil, false, wrapError(err)
	}
	if len(updated) == 1 {
		return updated[0], true, nil
	}
	// Unknown, or revoked already. A statement of its own reads the row as
	// committed now, a concurrent revoke's included.
	delegation, err := s.GetDelegation(ctx, projectID, id)
	if err != nil {
		return nil, false, err
	}
	return delegation, false, nil
}

// RevokeIDPDelegations implements [service.DelegationStatements].
func (s delegationStatements) RevokeIDPDelegations(ctx context.Context, projectID, connectionID string, now time.Time, reason string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, revokeIDPDelegationsStmt, projectID, connectionID, now, reason)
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
	return scanDelegationWith(row)
}

func scanDelegationWith(row pgx.CollectableRow, extra ...any) (*domain.Delegation, error) {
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
		&delegation.IDPConnectionID,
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
