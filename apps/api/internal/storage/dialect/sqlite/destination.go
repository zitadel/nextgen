package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	destinationColumns = `project_id, id, name, type, url, encrypted_secret, created_at,` +
		` cursor_created_at, cursor_event_id, last_delivered_at, last_error, last_error_at,` +
		` failing_since, attempts, next_attempt_at, paused_at`
	destinationQuery      = `SELECT ` + destinationColumns + ` FROM destinations`
	createDestinationStmt = `INSERT INTO destinations` +
		` (project_id, id, name, type, url, encrypted_secret, created_at, cursor_created_at)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	getDestinationStmt     = destinationQuery + ` WHERE project_id = ? AND id = ?`
	listDestinationsStmt   = destinationQuery + ` WHERE project_id = ? ORDER BY created_at, id`
	deleteDestinationStmt  = `DELETE FROM destinations WHERE project_id = ? AND id = ?`
	listDueDestinationStmt = destinationQuery +
		` WHERE paused_at IS NULL AND (next_attempt_at IS NULL OR next_attempt_at <= ?)` +
		` ORDER BY next_attempt_at NULLS FIRST, project_id, id LIMIT ?`
	updateDestinationDeliveryStmt = `UPDATE destinations SET` +
		` cursor_created_at = ?, cursor_event_id = ?, last_delivered_at = ?, last_error = ?,` +
		` last_error_at = ?, failing_since = ?, attempts = ?, next_attempt_at = ?, paused_at = ?` +
		` WHERE project_id = ? AND id = ?`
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
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createDestinationStmt,
		d.ProjectID, d.ID, d.Name, string(d.Type), d.URL, nullIfEmpty(d.EncryptedSecret), now, now,
	); err != nil {
		return wrapError(err)
	}
	d.CreatedAt = timeFromUnixNano(now)
	d.Delivery.CursorCreatedAt = d.CreatedAt
	return nil
}

// GetDestination implements [service.DestinationStatements].
func (s destinationStatements) GetDestination(ctx context.Context, projectID, id string) (*domain.Destination, error) {
	rows, err := s.client.Query(ctx, getDestinationStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	d, err := collectExactlyOneRow(rows, scanDestination)
	return d, wrapError(err)
}

// ListDestinations implements [service.DestinationStatements].
func (s destinationStatements) ListDestinations(ctx context.Context, projectID string) ([]*domain.Destination, error) {
	return s.list(ctx, listDestinationsStmt, projectID)
}

// ListDueDestinations implements [service.DestinationStatements].
func (s destinationStatements) ListDueDestinations(ctx context.Context, now time.Time, limit int) ([]*domain.Destination, error) {
	return s.list(ctx, listDueDestinationStmt, now.UnixNano(), limit)
}

func (s destinationStatements) list(ctx context.Context, query string, args ...any) ([]*domain.Destination, error) {
	rows, err := s.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	out := []*domain.Destination{}
	for rows.Next() {
		d, err := scanDestination(rows)
		if err != nil {
			return nil, wrapError(err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return out, nil
}

// DeleteDestination implements [service.DestinationStatements].
func (s destinationStatements) DeleteDestination(ctx context.Context, projectID, id string) (bool, error) {
	n, err := execAffected(ctx, s.client, deleteDestinationStmt, projectID, id)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// UpdateDestinationDelivery implements [service.DestinationStatements].
func (s destinationStatements) UpdateDestinationDelivery(ctx context.Context, projectID, id string, d domain.DestinationDelivery) (bool, error) {
	n, err := execAffected(ctx, s.client, updateDestinationDeliveryStmt,
		d.CursorCreatedAt.UnixNano(), d.CursorEventID, unixNanoOrNil(d.LastDeliveredAt), nullIfEmpty(d.LastError),
		unixNanoOrNil(d.LastErrorAt), unixNanoOrNil(d.FailingSince), d.Attempts, unixNanoOrNil(d.NextAttemptAt),
		unixNanoOrNil(d.PausedAt), projectID, id)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func unixNanoOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixNano()
}

func timeOrNil(n sql.NullInt64) *time.Time {
	if !n.Valid {
		return nil
	}
	t := timeFromUnixNano(n.Int64)
	return &t
}

func scanDestination(rows *sql.Rows) (*domain.Destination, error) {
	var (
		d                                                                 domain.Destination
		typ                                                               string
		secret, lastError                                                 sql.NullString
		created, cursor                                                   int64
		lastDelivered, lastErrorAt, failingSince, nextAttempt, pausedNano sql.NullInt64
	)
	if err := rows.Scan(&d.ProjectID, &d.ID, &d.Name, &typ, &d.URL, &secret, &created,
		&cursor, &d.Delivery.CursorEventID, &lastDelivered, &lastError,
		&lastErrorAt, &failingSince, &d.Delivery.Attempts, &nextAttempt, &pausedNano); err != nil {
		return nil, err
	}
	d.Type = domain.DestinationType(typ)
	d.EncryptedSecret = secret.String
	d.CreatedAt = timeFromUnixNano(created)
	d.Delivery.CursorCreatedAt = timeFromUnixNano(cursor)
	d.Delivery.LastDeliveredAt = timeOrNil(lastDelivered)
	d.Delivery.LastError = lastError.String
	d.Delivery.LastErrorAt = timeOrNil(lastErrorAt)
	d.Delivery.FailingSince = timeOrNil(failingSince)
	d.Delivery.NextAttemptAt = timeOrNil(nextAttempt)
	d.Delivery.PausedAt = timeOrNil(pausedNano)
	return &d, nil
}

var _ service.DestinationStatements = (*destinationStatements)(nil)
