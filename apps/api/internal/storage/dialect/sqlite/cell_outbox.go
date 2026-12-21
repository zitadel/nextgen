package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	enqueueCellOutboxStmt = `INSERT INTO cell_outbox (kind, item_key, project_id, payload, next_attempt_at, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (item_key) DO UPDATE SET
	payload = excluded.payload, revision = cell_outbox.revision + 1,
	attempts = 0, next_attempt_at = excluded.next_attempt_at, last_error = NULL
RETURNING seq, revision`

	listDueCellOutboxStmt = `SELECT seq, kind, item_key, project_id, payload, revision, attempts, next_attempt_at, COALESCE(last_error, ''), created_at
FROM cell_outbox WHERE next_attempt_at <= ? ORDER BY seq LIMIT ?`

	deleteCellOutboxStmt = `DELETE FROM cell_outbox WHERE seq = ? AND revision = ?`

	deferCellOutboxStmt = `UPDATE cell_outbox
SET attempts = attempts + 1, next_attempt_at = ?, last_error = ? WHERE seq = ? AND revision = ?`
)

type cellOutboxStatements struct{ statement }

func newCellOutboxStatements(client queryExecutor) cellOutboxStatements {
	return cellOutboxStatements{statement{client: client}}
}

var _ service.CellOutboxStatements = (*cellOutboxStatements)(nil)

// EnqueueCellOutbox implements [service.CellOutboxStatements].
func (s cellOutboxStatements) EnqueueCellOutbox(ctx context.Context, item *domain.CellOutboxItem) error {
	return wrapError(s.client.QueryRow(ctx, enqueueCellOutboxStmt,
		string(item.Kind), item.Key, item.ProjectID, string(item.Payload), item.NextAttemptAt.UnixNano(), item.CreatedAt.UnixNano(),
	).Scan(&item.Seq, &item.Revision))
}

// ListDueCellOutbox implements [service.CellOutboxStatements].
func (s cellOutboxStatements) ListDueCellOutbox(ctx context.Context, now time.Time, limit int) ([]*domain.CellOutboxItem, error) {
	rows, err := s.client.Query(ctx, listDueCellOutboxStmt, now.UnixNano(), limit)
	if err != nil {
		return nil, wrapError(err)
	}
	items, err := collectRows(rows, func(rows *sql.Rows) (*domain.CellOutboxItem, error) {
		var (
			item              domain.CellOutboxItem
			kind, payload     string
			nextAt, createdAt int64
		)
		if err := rows.Scan(&item.Seq, &kind, &item.Key, &item.ProjectID, &payload, &item.Revision,
			&item.Attempts, &nextAt, &item.LastError, &createdAt); err != nil {
			return nil, err
		}
		item.Kind = domain.CellOutboxKind(kind)
		item.Payload = []byte(payload)
		item.NextAttemptAt = timeFromUnixNano(nextAt)
		item.CreatedAt = timeFromUnixNano(createdAt)
		return &item, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return items, nil
}

// DeleteCellOutbox implements [service.CellOutboxStatements].
func (s cellOutboxStatements) DeleteCellOutbox(ctx context.Context, seq, revision int64) (bool, error) {
	res, err := s.client.Exec(ctx, deleteCellOutboxStmt, seq, revision)
	if err != nil {
		return false, wrapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, wrapError(err)
	}
	return n > 0, nil
}

// DeferCellOutbox implements [service.CellOutboxStatements].
func (s cellOutboxStatements) DeferCellOutbox(ctx context.Context, seq, revision int64, next time.Time, lastError string) error {
	_, err := s.client.Exec(ctx, deferCellOutboxStmt, next.UnixNano(), lastError, seq, revision)
	return wrapError(err)
}
