package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	delegationColumns    = `project_id, id, type, user_id, client_id, grantor, idp_connection_id, resource, scopes, issuer, created_at, expires_at, revoked_at, revoked_reason`
	createDelegationStmt = `INSERT INTO delegations` +
		` (project_id, id, type, user_id, client_id, grantor, idp_connection_id, resource, scopes, issuer, created_at, expires_at)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	getDelegationStmt                = `SELECT ` + delegationColumns + ` FROM delegations WHERE project_id = ? AND id = ?`
	getDelegationForVerificationStmt = `SELECT d.project_id, d.id, d.type, d.user_id, d.client_id, d.grantor, d.idp_connection_id,` +
		` d.resource, d.scopes, d.issuer, d.created_at, d.expires_at, d.revoked_at, d.revoked_reason,` +
		` COALESCE(u.status = 'active', 0)` +
		` FROM delegations d` +
		` LEFT JOIN users u ON u.project_id = d.project_id AND u.id = d.user_id` +
		` WHERE d.project_id = ? AND d.id = ?`
	listDelegationsStmt  = `SELECT ` + delegationColumns + ` FROM delegations`
	revokeDelegationStmt = `UPDATE delegations SET revoked_at = ?3, revoked_reason = ?4` +
		` WHERE project_id = ?1 AND id = ?2 AND revoked_at IS NULL` +
		` RETURNING ` + delegationColumns
	revokeIDPDelegationsStmt = `UPDATE delegations SET revoked_at = ?3, revoked_reason = ?4` +
		` WHERE project_id = ?1 AND idp_connection_id = ?2 AND revoked_at IS NULL AND expires_at > ?3` +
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
		delegation.IDPConnectionID,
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

// GetDelegationForVerification implements [service.DelegationStatements].
func (s delegationStatements) GetDelegationForVerification(ctx context.Context, projectID, id string) (*domain.Delegation, bool, error) {
	rows, err := s.client.Query(ctx, getDelegationForVerificationStmt, projectID, id)
	if err != nil {
		return nil, false, wrapError(err)
	}
	defer rows.Close()
	type result struct {
		delegation *domain.Delegation
		userActive bool
	}
	got, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (result, error) {
		var userActive bool
		delegation, err := scanDelegationWith(rows, &userActive)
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
		defer rows.Close()
		delegations, err := collectRows(rows, scanDelegation)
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

// RevokeIDPDelegations implements [service.DelegationStatements].
func (s delegationStatements) RevokeIDPDelegations(ctx context.Context, projectID, connectionID string, now time.Time, reason string) ([]*domain.Delegation, error) {
	rows, err := s.client.Query(ctx, revokeIDPDelegationsStmt, projectID, connectionID, now.UnixNano(), reason)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	delegations, err := collectRows(rows, scanDelegation)
	if err != nil {
		return nil, wrapError(err)
	}
	return delegations, nil
}

func scanDelegation(rows *sql.Rows) (*domain.Delegation, error) {
	return scanDelegationWith(rows)
}

func scanDelegationWith(rows *sql.Rows, extra ...any) (*domain.Delegation, error) {
	var (
		delegation               domain.Delegation
		kind, scopes             string
		createdNano, expiresNano int64
		revokedNano              sql.NullInt64
	)
	if err := rows.Scan(append([]any{
		&delegation.ProjectID,
		&delegation.ID,
		&kind,
		&delegation.UserID,
		&delegation.ClientID,
		&delegation.Grantor,
		&delegation.IDPConnectionID,
		&delegation.Resource,
		&scopes,
		&delegation.Issuer,
		&createdNano,
		&expiresNano,
		&revokedNano,
		&delegation.RevokedReason,
	}, extra...)...); err != nil {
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
