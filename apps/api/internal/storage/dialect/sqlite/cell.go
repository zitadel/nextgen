package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	createCellStmt = `INSERT INTO cells (id, jurisdiction, url, state, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`

	createCellJoinTokenStmt = `INSERT INTO cell_join_tokens (cell_id, token_hash, expires_at, used_at, created_at) VALUES (?, ?, ?, ?, ?)`

	cellQuery = `SELECT id, jurisdiction, url, state, created_at, updated_at FROM cells`

	getCellStmt   = cellQuery + ` WHERE id = ?`
	listCellsStmt = cellQuery + ` ORDER BY created_at, id`

	getCellJoinTokenStmt = `SELECT cell_id, token_hash, expires_at, used_at, created_at FROM cell_join_tokens WHERE cell_id = ?`

	useCellJoinTokenStmt = `UPDATE cell_join_tokens SET used_at = ?
WHERE cell_id = ? AND token_hash = ? AND used_at IS NULL AND expires_at > ?`

	replaceCellJoinTokenStmt = `UPDATE cell_join_tokens SET token_hash = ?, expires_at = ?, created_at = ?
WHERE cell_id = ? AND used_at IS NULL`

	setCellStateStmt = `UPDATE cells SET state = ?, updated_at = ? WHERE id = ? AND state = ?`

	addCellKeyStmt = `INSERT INTO cell_keys (cell_id, key_id, public_key, not_before, retire_after, created_at) VALUES (?, ?, ?, ?, ?, ?)`

	getCellKeyStmt = `SELECT cell_id, key_id, public_key, not_before, retire_after, created_at FROM cell_keys WHERE cell_id = ? AND key_id = ?`

	retireCellKeysStmt = `UPDATE cell_keys SET retire_after = ?
WHERE cell_id = ? AND key_id <> ? AND (retire_after IS NULL OR retire_after > ?)`

	deleteExpiredCellAssertionJTIsStmt = `DELETE FROM cell_assertion_jtis WHERE cell_id = ? AND expires_at < ?`
	insertCellAssertionJTIStmt         = `INSERT INTO cell_assertion_jtis (cell_id, jti_hash, expires_at) VALUES (?, ?, ?)
ON CONFLICT (cell_id, jti_hash) DO NOTHING`

	createCellSigningKeyStmt = `INSERT INTO cell_signing_keys (cell_id, key_id, key, state, created_at) VALUES (?, ?, ?, ?, ?)`

	cellSigningKeyQuery = `SELECT cell_id, key_id, key, state, created_at FROM cell_signing_keys`

	listCellSigningKeysStmt = cellSigningKeyQuery + ` WHERE cell_id = ? ORDER BY created_at, key_id`

	listEveryCellSigningKeyStmt = cellSigningKeyQuery + ` ORDER BY cell_id, created_at, key_id`

	updateCellSigningKeyStmt = `UPDATE cell_signing_keys SET key = ? WHERE cell_id = ? AND key_id = ?`

	setCellSigningKeyStateStmt = `UPDATE cell_signing_keys SET state = ? WHERE cell_id = ? AND key_id = ?`
)

type cellStatements struct{ statement }

func newCellStatements(client queryExecutor) cellStatements {
	return cellStatements{statement{client: client}}
}

var (
	_ service.CellStatements           = (*cellStatements)(nil)
	_ service.CellSigningKeyStatements = (*cellStatements)(nil)
)

// CreateCell implements [service.CellStatements].
func (s cellStatements) CreateCell(ctx context.Context, c *domain.Cell, token *domain.CellJoinToken) error {
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, createCellStmt, c.ID, c.Jurisdiction, c.URL, string(c.State), c.CreatedAt.UnixNano(), c.UpdatedAt.UnixNano()); err != nil {
			return wrapError(err)
		}
		_, err := tx.Exec(ctx, createCellJoinTokenStmt, token.CellID, token.TokenHash, token.ExpiresAt.UnixNano(), nullUnixNano(token.UsedAt), token.CreatedAt.UnixNano())
		return wrapError(err)
	})
}

// GetCell implements [service.CellStatements].
func (s cellStatements) GetCell(ctx context.Context, cellID string) (*domain.Cell, error) {
	rows, err := s.client.Query(ctx, getCellStmt, cellID)
	if err != nil {
		return nil, wrapError(err)
	}
	c, err := collectExactlyOneRow(rows, scanCell)
	if err != nil {
		return nil, wrapError(err)
	}
	return c, nil
}

// ListCells implements [service.CellStatements].
func (s cellStatements) ListCells(ctx context.Context) ([]*domain.Cell, error) {
	rows, err := s.client.Query(ctx, listCellsStmt)
	if err != nil {
		return nil, wrapError(err)
	}
	cells, err := collectRows(rows, scanCell)
	if err != nil {
		return nil, wrapError(err)
	}
	return cells, nil
}

func scanCell(rows *sql.Rows) (*domain.Cell, error) {
	var (
		c                    domain.Cell
		state                string
		createdNano, updated int64
	)
	if err := rows.Scan(&c.ID, &c.Jurisdiction, &c.URL, &state, &createdNano, &updated); err != nil {
		return nil, err
	}
	c.State = cell.CellState(state)
	c.CreatedAt = timeFromUnixNano(createdNano)
	c.UpdatedAt = timeFromUnixNano(updated)
	return &c, nil
}

// GetCellJoinToken implements [service.CellStatements].
func (s cellStatements) GetCellJoinToken(ctx context.Context, cellID string) (*domain.CellJoinToken, error) {
	rows, err := s.client.Query(ctx, getCellJoinTokenStmt, cellID)
	if err != nil {
		return nil, wrapError(err)
	}
	token, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (*domain.CellJoinToken, error) {
		var (
			t                    domain.CellJoinToken
			expiresNano, created int64
			used                 sql.NullInt64
		)
		if err := rows.Scan(&t.CellID, &t.TokenHash, &expiresNano, &used, &created); err != nil {
			return nil, err
		}
		t.ExpiresAt = timeFromUnixNano(expiresNano)
		t.CreatedAt = timeFromUnixNano(created)
		if used.Valid {
			usedAt := timeFromUnixNano(used.Int64)
			t.UsedAt = &usedAt
		}
		return &t, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return token, nil
}

// UseCellJoinToken implements [service.CellStatements].
func (s cellStatements) UseCellJoinToken(ctx context.Context, cellID, tokenHash string, now time.Time) (bool, error) {
	res, err := s.client.Exec(ctx, useCellJoinTokenStmt, now.UnixNano(), cellID, tokenHash, now.UnixNano())
	return oneRowAffected(res, err)
}

// ReplaceCellJoinToken implements [service.CellStatements].
func (s cellStatements) ReplaceCellJoinToken(ctx context.Context, token *domain.CellJoinToken) (bool, error) {
	res, err := s.client.Exec(ctx, replaceCellJoinTokenStmt, token.TokenHash, token.ExpiresAt.UnixNano(), token.CreatedAt.UnixNano(), token.CellID)
	return oneRowAffected(res, err)
}

// SetCellState implements [service.CellStatements].
func (s cellStatements) SetCellState(ctx context.Context, cellID string, from, to cell.CellState, now time.Time) (bool, error) {
	res, err := s.client.Exec(ctx, setCellStateStmt, string(to), now.UnixNano(), cellID, string(from))
	return oneRowAffected(res, err)
}

// oneRowAffected reports whether a write changed exactly one row.
func oneRowAffected(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, wrapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, wrapError(err)
	}
	return n == 1, nil
}

// AddCellKey implements [service.CellStatements].
func (s cellStatements) AddCellKey(ctx context.Context, key *domain.CellKey) error {
	_, err := s.client.Exec(ctx, addCellKeyStmt, key.CellID, key.KeyID, []byte(key.PublicKey),
		key.NotBefore.UnixNano(), nullUnixNano(key.RetireAfter), key.CreatedAt.UnixNano())
	return wrapError(err)
}

// GetCellKey implements [service.CellStatements].
func (s cellStatements) GetCellKey(ctx context.Context, cellID, keyID string) (*domain.CellKey, error) {
	rows, err := s.client.Query(ctx, getCellKeyStmt, cellID, keyID)
	if err != nil {
		return nil, wrapError(err)
	}
	key, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (*domain.CellKey, error) {
		var (
			k                      domain.CellKey
			public                 []byte
			notBeforeNano, created int64
			retire                 sql.NullInt64
		)
		if err := rows.Scan(&k.CellID, &k.KeyID, &public, &notBeforeNano, &retire, &created); err != nil {
			return nil, err
		}
		k.PublicKey = public
		k.NotBefore = timeFromUnixNano(notBeforeNano)
		k.CreatedAt = timeFromUnixNano(created)
		if retire.Valid {
			retireAfter := timeFromUnixNano(retire.Int64)
			k.RetireAfter = &retireAfter
		}
		return &k, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return key, nil
}

// RetireCellKeys implements [service.CellStatements].
func (s cellStatements) RetireCellKeys(ctx context.Context, cellID, exceptKeyID string, retireAfter time.Time) error {
	_, err := s.client.Exec(ctx, retireCellKeysStmt, retireAfter.UnixNano(), cellID, exceptKeyID, retireAfter.UnixNano())
	return wrapError(err)
}

// UseCellAssertionJTI implements [service.CellStatements].
func (s cellStatements) UseCellAssertionJTI(ctx context.Context, cellID, jtiHash string, expiresAt, now time.Time) (bool, error) {
	var used bool
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, deleteExpiredCellAssertionJTIsStmt, cellID, now.UnixNano()); err != nil {
			return wrapError(err)
		}
		res, err := tx.Exec(ctx, insertCellAssertionJTIStmt, cellID, jtiHash, expiresAt.UnixNano())
		used, err = oneRowAffected(res, err)
		return err
	})
	return used, err
}

// CreateCellSigningKey implements [service.CellSigningKeyStatements].
func (s cellStatements) CreateCellSigningKey(ctx context.Context, key *domain.CellSigningKey) error {
	_, err := s.client.Exec(ctx, createCellSigningKeyStmt, key.CellID, key.KeyID, key.Key, string(key.State), key.CreatedAt.UnixNano())
	return wrapError(err)
}

// ListCellSigningKeys implements [service.CellSigningKeyStatements].
func (s cellStatements) ListCellSigningKeys(ctx context.Context, cellID string) ([]*domain.CellSigningKey, error) {
	return s.querySigningKeys(ctx, listCellSigningKeysStmt, cellID)
}

// ListEveryCellSigningKey implements [service.CellSigningKeyStatements].
func (s cellStatements) ListEveryCellSigningKey(ctx context.Context) ([]*domain.CellSigningKey, error) {
	return s.querySigningKeys(ctx, listEveryCellSigningKeyStmt)
}

func (s cellStatements) querySigningKeys(ctx context.Context, stmt string, args ...any) ([]*domain.CellSigningKey, error) {
	rows, err := s.client.Query(ctx, stmt, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	keys, err := collectRows(rows, func(rows *sql.Rows) (*domain.CellSigningKey, error) {
		var (
			k       domain.CellSigningKey
			state   string
			created int64
		)
		if err := rows.Scan(&k.CellID, &k.KeyID, &k.Key, &state, &created); err != nil {
			return nil, err
		}
		k.State = domain.CellSigningKeyState(state)
		k.CreatedAt = timeFromUnixNano(created)
		return &k, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return keys, nil
}

// UpdateCellSigningKey implements [service.CellSigningKeyStatements].
func (s cellStatements) UpdateCellSigningKey(ctx context.Context, cellID, keyID, key string) error {
	_, err := s.client.Exec(ctx, updateCellSigningKeyStmt, key, cellID, keyID)
	return wrapError(err)
}

// SetCellSigningKeyState implements [service.CellSigningKeyStatements].
func (s cellStatements) SetCellSigningKeyState(ctx context.Context, cellID, keyID string, state domain.CellSigningKeyState) error {
	_, err := s.client.Exec(ctx, setCellSigningKeyStateStmt, string(state), cellID, keyID)
	return wrapError(err)
}
