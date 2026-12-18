package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/invitation"
)

const (
	invitationColumns    = `project_id, id, type, payload, metadata, status, created_by, created_by_type, created_at, expires_at, journey_id, responded_by, responded_at, token_hash`
	createInvitationStmt = `INSERT INTO invitations` +
		` (project_id, id, type, payload, metadata, created_by, created_by_type, created_at, expires_at, journey_id, token_hash)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	invitationQuery              = `SELECT ` + invitationColumns + ` FROM invitations`
	getInvitationByTokenHashStmt = invitationQuery + ` WHERE token_hash = ?`
	// Accept clears the metadata; a decline keeps it for the administrators.
	changeInvitationStatusStmt = `UPDATE invitations SET status = ?, responded_by = ?, responded_at = ?,` +
		` metadata = CASE WHEN ? = 'accepted' THEN NULL ELSE metadata END` +
		` WHERE project_id = ? AND id = ? AND status = 'pending' AND expires_at > ?` +
		` RETURNING ` + invitationColumns
	deleteUnacceptedInvitationStmt = `DELETE FROM invitations` +
		` WHERE project_id = ? AND id = ? AND status <> 'accepted'`
	countPendingInvitationsStmt = `SELECT count(*) FROM invitations` +
		` WHERE project_id = ? AND status = 'pending' AND expires_at > ?`
	// Uses idx_invitations_project_type_user (project_id, type, json_extract user_id).
	hasPendingUserActivationStmt = `SELECT EXISTS (` +
		`SELECT 1 FROM invitations` +
		` WHERE project_id = ? AND type = 'user_activation' AND status = 'pending'` +
		` AND expires_at > ? AND json_extract(payload, '$.user_id') = ?)`
)

// Matches idx_invitations_project_type_user's user_id expression.
var invitationSchema = invitation.NewSchema(`json_extract(payload, '$.user_id')`)

type invitationStatements struct{ statement }

func newInvitationStatements(client queryExecutor) invitationStatements {
	return invitationStatements{client: client}
}

// CreateInvitation implements [service.InvitationStatements].
func (s invitationStatements) CreateInvitation(ctx context.Context, entity *domain.Invitation) error {
	if err := ensureManagedID(&entity.ID, domain.PrefixInvitation); err != nil {
		return err
	}
	payload, err := invitation.MarshalPayload(entity)
	if err != nil {
		return err
	}
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createInvitationStmt,
		entity.ProjectID,
		entity.ID,
		string(entity.Type),
		string(payload),
		entity.EncryptedMetadata,
		entity.CreatedBy,
		invitation.CreatedByType(entity),
		now,
		entity.ExpiresAt.UnixNano(),
		entity.JourneyID,
		entity.TokenHash,
	); err != nil {
		return wrapError(err)
	}
	entity.CreatedAt = timeFromUnixNano(now)
	entity.Status = domain.InvitationStatusPending
	return nil
}

// GetInvitationByID implements [service.InvitationStatements].
func (s invitationStatements) GetInvitationByID(ctx context.Context, projectID, id string) (*domain.Invitation, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, invitationQuery, &database.ListOptions[domain.InvitationField]{
		Filter: database.And(
			database.Equal(database.Col(domain.InvitationFieldProjectID), projectID),
			database.Equal(database.Col(domain.InvitationFieldID), id),
		),
	}, invitationSchema); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, compiler.String(), compiler.args...)
}

// GetInvitationByTokenHash implements [service.InvitationStatements].
func (s invitationStatements) GetInvitationByTokenHash(ctx context.Context, tokenHash domain.Hashed) (*domain.Invitation, error) {
	return s.queryOne(ctx, getInvitationByTokenHashStmt, tokenHash)
}

// ListInvitations implements [service.InvitationStatements].
func (s invitationStatements) ListInvitations(ctx context.Context, filter *database.ListOptions[domain.InvitationField]) (*database.ListResult[*domain.Invitation], error) {
	items, nextCursor, err := pagination.Page(filter.Pagination, invitationSchema, func(limit uint32) ([]*domain.Invitation, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileList(ctx, &compiler, invitationQuery, filter, invitationSchema, "", ""); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		items, err := collectRows(rows, scanInvitation)
		if err != nil {
			return nil, wrapError(err)
		}
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Invitation]{Items: items, NextCursor: nextCursor}, nil
}

// ChangeInvitationStatus implements [service.InvitationStatements].
func (s invitationStatements) ChangeInvitationStatus(ctx context.Context, projectID, id string, status domain.InvitationStatus, respondedBy string, now time.Time) (*domain.Invitation, error) {
	if err := invitation.StatusChange(status, respondedBy); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, changeInvitationStatusStmt,
		string(status), respondedBy, now.UnixNano(), string(status), projectID, id, now.UnixNano(),
	)
}

// DeleteUnacceptedInvitation implements [service.InvitationStatements].
func (s invitationStatements) DeleteUnacceptedInvitation(ctx context.Context, projectID, id string) error {
	return s.execOne(ctx, deleteUnacceptedInvitationStmt, projectID, id)
}

// CountPendingInvitations implements [service.InvitationStatements].
func (s invitationStatements) CountPendingInvitations(ctx context.Context, projectID string, now time.Time) (int64, error) {
	var count int64
	if err := s.client.QueryRow(ctx, countPendingInvitationsStmt, projectID, now.UnixNano()).Scan(&count); err != nil {
		return 0, wrapError(err)
	}
	return count, nil
}

// HasPendingUserActivation implements [service.InvitationStatements].
func (s invitationStatements) HasPendingUserActivation(ctx context.Context, projectID, userID string, now time.Time) (bool, error) {
	var found bool
	if err := s.client.QueryRow(ctx, hasPendingUserActivationStmt, projectID, now.UnixNano(), userID).Scan(&found); err != nil {
		return false, wrapError(err)
	}
	return found, nil
}

func (s invitationStatements) queryOne(ctx context.Context, query string, args ...any) (*domain.Invitation, error) {
	rows, err := s.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	entity, err := collectExactlyOneRow(rows, scanInvitation)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
}

func (s invitationStatements) execOne(ctx context.Context, query string, args ...any) error {
	n, err := execAffected(ctx, s.client, query, args...)
	if err != nil {
		return err
	}
	if n == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

func scanInvitation(rows *sql.Rows) (*domain.Invitation, error) {
	var (
		scanned         invitation.Row
		payload         string
		createdNano     int64
		expiresNano     int64
		respondedAtNano sql.NullInt64
	)
	if err := rows.Scan(
		&scanned.ProjectID,
		&scanned.ID,
		&scanned.Type,
		&payload,
		&scanned.EncryptedMetadata,
		&scanned.Status,
		&scanned.CreatedBy,
		&scanned.CreatedByType,
		&createdNano,
		&expiresNano,
		&scanned.JourneyID,
		&scanned.RespondedBy,
		&respondedAtNano,
		&scanned.TokenHash,
	); err != nil {
		return nil, err
	}
	scanned.Payload = []byte(payload)
	scanned.CreatedAt = timeFromUnixNano(createdNano)
	scanned.ExpiresAt = timeFromUnixNano(expiresNano)
	if respondedAtNano.Valid {
		scanned.RespondedAt = new(timeFromUnixNano(respondedAtNano.Int64))
	}
	return invitation.ToDomain(scanned)
}

var _ service.InvitationStatements = (*invitationStatements)(nil)
