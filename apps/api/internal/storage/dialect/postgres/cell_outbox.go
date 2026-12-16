package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	enqueueCellOutboxStmt = `INSERT INTO zitadel_nextgen.cell_outbox (kind, item_key, project_id, payload, next_attempt_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (item_key) DO UPDATE SET
	payload = EXCLUDED.payload, revision = zitadel_nextgen.cell_outbox.revision + 1,
	attempts = 0, next_attempt_at = EXCLUDED.next_attempt_at, last_error = NULL
RETURNING seq, revision`

	listDueCellOutboxStmt = `SELECT seq, kind, item_key, project_id, payload, revision, attempts, next_attempt_at, COALESCE(last_error, ''), created_at
FROM zitadel_nextgen.cell_outbox WHERE next_attempt_at <= $1 ORDER BY seq LIMIT $2`

	deleteCellOutboxStmt = `DELETE FROM zitadel_nextgen.cell_outbox WHERE seq = $1 AND revision = $2`

	deferCellOutboxStmt = `UPDATE zitadel_nextgen.cell_outbox
SET attempts = attempts + 1, next_attempt_at = $3, last_error = $4 WHERE seq = $1 AND revision = $2`
)

type cellOutboxStatements struct{ statement }

func newCellOutboxStatements(client queryExecutor) cellOutboxStatements {
	return cellOutboxStatements{statement{client: client}}
}

var _ service.CellOutboxStatements = (*cellOutboxStatements)(nil)

// EnqueueCellOutbox implements [service.CellOutboxStatements].
func (s cellOutboxStatements) EnqueueCellOutbox(ctx context.Context, item *domain.CellOutboxItem) error {
	return wrapError(s.client.QueryRow(ctx, enqueueCellOutboxStmt,
		string(item.Kind), item.Key, item.ProjectID, json.RawMessage(item.Payload), item.NextAttemptAt, item.CreatedAt,
	).Scan(&item.Seq, &item.Revision))
}

// ListDueCellOutbox implements [service.CellOutboxStatements].
func (s cellOutboxStatements) ListDueCellOutbox(ctx context.Context, now time.Time, limit int) ([]*domain.CellOutboxItem, error) {
	rows, err := s.client.Query(ctx, listDueCellOutboxStmt, now, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*domain.CellOutboxItem, error) {
		var (
			item domain.CellOutboxItem
			kind string
		)
		if err := row.Scan(&item.Seq, &kind, &item.Key, &item.ProjectID, &item.Payload, &item.Revision,
			&item.Attempts, &item.NextAttemptAt, &item.LastError, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Kind = domain.CellOutboxKind(kind)
		return &item, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return items, nil
}

// DeleteCellOutbox implements [service.CellOutboxStatements].
func (s cellOutboxStatements) DeleteCellOutbox(ctx context.Context, seq, revision int64) (bool, error) {
	tag, err := s.client.Exec(ctx, deleteCellOutboxStmt, seq, revision)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// DeferCellOutbox implements [service.CellOutboxStatements].
func (s cellOutboxStatements) DeferCellOutbox(ctx context.Context, seq, revision int64, next time.Time, lastError string) error {
	_, err := s.client.Exec(ctx, deferCellOutboxStmt, seq, revision, next, lastError)
	return wrapError(err)
}
