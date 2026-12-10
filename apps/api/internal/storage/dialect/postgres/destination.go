package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/muhlemmer/gu"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	destinationColumns = `project_id, id, name, type, url, encrypted_secret, created_at,` +
		` cursor_created_at, cursor_event_id, last_delivered_at, last_error, last_error_at,` +
		` failing_since, attempts, next_attempt_at, paused_at`
	destinationQuery      = `SELECT ` + destinationColumns + ` FROM zitadel_nextgen.destinations`
	createDestinationStmt = `INSERT INTO zitadel_nextgen.destinations` +
		` (project_id, id, name, type, url, encrypted_secret, cursor_created_at)` +
		` VALUES ($1, $2, $3, $4, $5, $6, now()) RETURNING created_at, cursor_created_at`
	getDestinationStmt     = destinationQuery + ` WHERE project_id = $1 AND id = $2`
	listDestinationsStmt   = destinationQuery + ` WHERE project_id = $1 ORDER BY created_at, id`
	deleteDestinationStmt  = `DELETE FROM zitadel_nextgen.destinations WHERE project_id = $1 AND id = $2`
	listDueDestinationStmt = destinationQuery +
		` WHERE paused_at IS NULL AND (next_attempt_at IS NULL OR next_attempt_at <= $1)` +
		` ORDER BY next_attempt_at NULLS FIRST, project_id, id LIMIT $2`
	updateDestinationDeliveryStmt = `UPDATE zitadel_nextgen.destinations SET` +
		` cursor_created_at = $3, cursor_event_id = $4, last_delivered_at = $5, last_error = $6,` +
		` last_error_at = $7, failing_since = $8, attempts = $9, next_attempt_at = $10, paused_at = $11` +
		` WHERE project_id = $1 AND id = $2`
)

type destinationStatements struct{ statement }

func newDestinationStatements(client queryExecutor) destinationStatements {
	return destinationStatements{client: client}
}

// CreateDestination implements [service.DestinationStatements].
func (s destinationStatements) CreateDestination(ctx context.Context, d *domain.Destination) error {
	if err := ensureManagedID(&d.ID, domain.PrefixDestination); err != nil {
		return err
	}
	err := s.client.QueryRow(ctx, createDestinationStmt,
		d.ProjectID, d.ID, d.Name, string(d.Type), d.URL, nullIfEmpty(d.EncryptedSecret),
	).Scan(&d.CreatedAt, &d.Delivery.CursorCreatedAt)
	return wrapError(err)
}

// GetDestination implements [service.DestinationStatements].
func (s destinationStatements) GetDestination(ctx context.Context, projectID, id string) (*domain.Destination, error) {
	rows, err := s.client.Query(ctx, getDestinationStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDestination)
	return d, wrapError(err)
}

// ListDestinations implements [service.DestinationStatements].
func (s destinationStatements) ListDestinations(ctx context.Context, projectID string) ([]*domain.Destination, error) {
	return s.list(ctx, listDestinationsStmt, projectID)
}

// ListDueDestinations implements [service.DestinationStatements].
func (s destinationStatements) ListDueDestinations(ctx context.Context, now time.Time, limit int) ([]*domain.Destination, error) {
	return s.list(ctx, listDueDestinationStmt, now, limit)
}

func (s destinationStatements) list(ctx context.Context, query string, args ...any) ([]*domain.Destination, error) {
	rows, err := s.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	out, err := pgx.CollectRows(rows, scanDestination)
	if err != nil {
		return nil, wrapError(err)
	}
	return out, nil
}

// DeleteDestination implements [service.DestinationStatements].
func (s destinationStatements) DeleteDestination(ctx context.Context, projectID, id string) (bool, error) {
	tag, err := s.client.Exec(ctx, deleteDestinationStmt, projectID, id)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// UpdateDestinationDelivery implements [service.DestinationStatements].
func (s destinationStatements) UpdateDestinationDelivery(ctx context.Context, projectID, id string, d domain.DestinationDelivery) (bool, error) {
	var lastError *string
	if d.LastError != "" {
		lastError = &d.LastError
	}
	tag, err := s.client.Exec(ctx, updateDestinationDeliveryStmt, projectID, id,
		d.CursorCreatedAt, d.CursorEventID, d.LastDeliveredAt, lastError, d.LastErrorAt,
		d.FailingSince, d.Attempts, d.NextAttemptAt, d.PausedAt)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

func scanDestination(row pgx.CollectableRow) (*domain.Destination, error) {
	var (
		d         domain.Destination
		typ       string
		secret    *string
		lastError *string
	)
	if err := row.Scan(&d.ProjectID, &d.ID, &d.Name, &typ, &d.URL, &secret, &d.CreatedAt,
		&d.Delivery.CursorCreatedAt, &d.Delivery.CursorEventID, &d.Delivery.LastDeliveredAt, &lastError,
		&d.Delivery.LastErrorAt, &d.Delivery.FailingSince, &d.Delivery.Attempts, &d.Delivery.NextAttemptAt,
		&d.Delivery.PausedAt); err != nil {
		return nil, err
	}
	d.Type = domain.DestinationType(typ)
	d.EncryptedSecret = gu.Value(secret)
	d.Delivery.LastError = gu.Value(lastError)
	return &d, nil
}

var _ service.DestinationStatements = (*destinationStatements)(nil)
