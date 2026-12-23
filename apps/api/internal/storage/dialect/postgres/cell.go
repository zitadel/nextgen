package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	createCellStmt = `INSERT INTO zitadel_nextgen.cells (id, jurisdiction, url, state, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6)`

	createCellJoinTokenStmt = `INSERT INTO zitadel_nextgen.cell_join_tokens (cell_id, token_hash, expires_at, used_at, created_at)
VALUES ($1, $2, $3, $4, $5)`

	cellQuery = `SELECT id, jurisdiction, url, state, created_at, updated_at FROM zitadel_nextgen.cells`

	getCellStmt   = cellQuery + ` WHERE id = $1`
	listCellsStmt = cellQuery + ` ORDER BY created_at, id`

	getCellJoinTokenStmt = `SELECT cell_id, token_hash, expires_at, used_at, created_at
FROM zitadel_nextgen.cell_join_tokens WHERE cell_id = $1`

	useCellJoinTokenStmt = `UPDATE zitadel_nextgen.cell_join_tokens SET used_at = $3
WHERE cell_id = $1 AND token_hash = $2 AND used_at IS NULL AND expires_at > $3`

	replaceCellJoinTokenStmt = `UPDATE zitadel_nextgen.cell_join_tokens SET token_hash = $2, expires_at = $3, created_at = $4
WHERE cell_id = $1 AND used_at IS NULL`

	setCellStateStmt = `UPDATE zitadel_nextgen.cells SET state = $3, updated_at = $4 WHERE id = $1 AND state = $2`

	addCellKeyStmt = `INSERT INTO zitadel_nextgen.cell_keys (cell_id, key_id, public_key, not_before, retire_after, created_at)
VALUES ($1, $2, $3, $4, $5, $6)`

	getCellKeyStmt = `SELECT cell_id, key_id, public_key, not_before, retire_after, created_at
FROM zitadel_nextgen.cell_keys WHERE cell_id = $1 AND key_id = $2`

	retireCellKeysStmt = `UPDATE zitadel_nextgen.cell_keys SET retire_after = $3
WHERE cell_id = $1 AND key_id <> $2 AND (retire_after IS NULL OR retire_after > $3)`

	// useCellAssertionJTIStmt prunes the cell's expired jtis (but the incoming
	// one, so the DELETE and the INSERT touch disjoint rows in one snapshot)
	// and claims jti_hash if absent or expired, as useAssertionJTIStmt does.
	useCellAssertionJTIStmt = `WITH pruned AS (
		DELETE FROM zitadel_nextgen.cell_assertion_jtis
		WHERE cell_id = $1 AND expires_at < $4 AND jti_hash <> $2
	)
	INSERT INTO zitadel_nextgen.cell_assertion_jtis (cell_id, jti_hash, expires_at)
	VALUES ($1, $2, $3)
	ON CONFLICT (cell_id, jti_hash) DO UPDATE
		SET expires_at = EXCLUDED.expires_at
		WHERE zitadel_nextgen.cell_assertion_jtis.expires_at < $4`

	createCellSigningKeyStmt = `INSERT INTO zitadel_nextgen.cell_signing_keys (cell_id, key_id, key, state, created_at)
VALUES ($1, $2, $3, $4, $5)`

	cellSigningKeyQuery = `SELECT cell_id, key_id, key, state, created_at FROM zitadel_nextgen.cell_signing_keys`

	listCellSigningKeysStmt = cellSigningKeyQuery + ` WHERE cell_id = $1 ORDER BY created_at, key_id`

	listEveryCellSigningKeyStmt = cellSigningKeyQuery + ` ORDER BY cell_id, created_at, key_id`

	updateCellSigningKeyStmt = `UPDATE zitadel_nextgen.cell_signing_keys SET key = $3 WHERE cell_id = $1 AND key_id = $2`

	setCellSigningKeyStateStmt = `UPDATE zitadel_nextgen.cell_signing_keys SET state = $3 WHERE cell_id = $1 AND key_id = $2`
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
		if _, err := tx.Exec(ctx, createCellStmt, c.ID, c.Jurisdiction, c.URL, string(c.State), c.CreatedAt, c.UpdatedAt); err != nil {
			return wrapError(err)
		}
		_, err := tx.Exec(ctx, createCellJoinTokenStmt, token.CellID, token.TokenHash, token.ExpiresAt, token.UsedAt, token.CreatedAt)
		return wrapError(err)
	})
}

// GetCell implements [service.CellStatements].
func (s cellStatements) GetCell(ctx context.Context, cellID string) (*domain.Cell, error) {
	rows, err := s.client.Query(ctx, getCellStmt, cellID)
	if err != nil {
		return nil, wrapError(err)
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanCell)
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
	cells, err := pgx.CollectRows(rows, scanCell)
	if err != nil {
		return nil, wrapError(err)
	}
	return cells, nil
}

func scanCell(row pgx.CollectableRow) (*domain.Cell, error) {
	var (
		c     domain.Cell
		state string
	)
	if err := row.Scan(&c.ID, &c.Jurisdiction, &c.URL, &state, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	c.State = cell.CellState(state)
	return &c, nil
}

// GetCellJoinToken implements [service.CellStatements].
func (s cellStatements) GetCellJoinToken(ctx context.Context, cellID string) (*domain.CellJoinToken, error) {
	rows, err := s.client.Query(ctx, getCellJoinTokenStmt, cellID)
	if err != nil {
		return nil, wrapError(err)
	}
	token, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (*domain.CellJoinToken, error) {
		var t domain.CellJoinToken
		if err := row.Scan(&t.CellID, &t.TokenHash, &t.ExpiresAt, &t.UsedAt, &t.CreatedAt); err != nil {
			return nil, err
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
	tag, err := s.client.Exec(ctx, useCellJoinTokenStmt, cellID, tokenHash, now)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() == 1, nil
}

// ReplaceCellJoinToken implements [service.CellStatements].
func (s cellStatements) ReplaceCellJoinToken(ctx context.Context, token *domain.CellJoinToken) (bool, error) {
	tag, err := s.client.Exec(ctx, replaceCellJoinTokenStmt, token.CellID, token.TokenHash, token.ExpiresAt, token.CreatedAt)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() == 1, nil
}

// SetCellState implements [service.CellStatements].
func (s cellStatements) SetCellState(ctx context.Context, cellID string, from, to cell.CellState, now time.Time) (bool, error) {
	tag, err := s.client.Exec(ctx, setCellStateStmt, cellID, string(from), string(to), now)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() == 1, nil
}

// AddCellKey implements [service.CellStatements].
func (s cellStatements) AddCellKey(ctx context.Context, key *domain.CellKey) error {
	_, err := s.client.Exec(ctx, addCellKeyStmt, key.CellID, key.KeyID, []byte(key.PublicKey), key.NotBefore, key.RetireAfter, key.CreatedAt)
	return wrapError(err)
}

// GetCellKey implements [service.CellStatements].
func (s cellStatements) GetCellKey(ctx context.Context, cellID, keyID string) (*domain.CellKey, error) {
	rows, err := s.client.Query(ctx, getCellKeyStmt, cellID, keyID)
	if err != nil {
		return nil, wrapError(err)
	}
	key, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (*domain.CellKey, error) {
		var (
			k      domain.CellKey
			public []byte
		)
		if err := row.Scan(&k.CellID, &k.KeyID, &public, &k.NotBefore, &k.RetireAfter, &k.CreatedAt); err != nil {
			return nil, err
		}
		k.PublicKey = public
		return &k, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return key, nil
}

// RetireCellKeys implements [service.CellStatements].
func (s cellStatements) RetireCellKeys(ctx context.Context, cellID, exceptKeyID string, retireAfter time.Time) error {
	_, err := s.client.Exec(ctx, retireCellKeysStmt, cellID, exceptKeyID, retireAfter)
	return wrapError(err)
}

// UseCellAssertionJTI implements [service.CellStatements].
func (s cellStatements) UseCellAssertionJTI(ctx context.Context, cellID, jtiHash string, expiresAt, now time.Time) (bool, error) {
	tag, err := s.client.Exec(ctx, useCellAssertionJTIStmt, cellID, jtiHash, expiresAt, now)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() == 1, nil
}

// CreateCellSigningKey implements [service.CellSigningKeyStatements].
func (s cellStatements) CreateCellSigningKey(ctx context.Context, key *domain.CellSigningKey) error {
	_, err := s.client.Exec(ctx, createCellSigningKeyStmt, key.CellID, key.KeyID, key.Key, string(key.State), key.CreatedAt)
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
	keys, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*domain.CellSigningKey, error) {
		var (
			k     domain.CellSigningKey
			state string
		)
		if err := row.Scan(&k.CellID, &k.KeyID, &k.Key, &state, &k.CreatedAt); err != nil {
			return nil, err
		}
		k.State = domain.CellSigningKeyState(state)
		return &k, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return keys, nil
}

// UpdateCellSigningKey implements [service.CellSigningKeyStatements].
func (s cellStatements) UpdateCellSigningKey(ctx context.Context, cellID, keyID, key string) error {
	_, err := s.client.Exec(ctx, updateCellSigningKeyStmt, cellID, keyID, key)
	return wrapError(err)
}

// SetCellSigningKeyState implements [service.CellSigningKeyStatements].
func (s cellStatements) SetCellSigningKeyState(ctx context.Context, cellID, keyID string, state domain.CellSigningKeyState) error {
	_, err := s.client.Exec(ctx, setCellSigningKeyStateStmt, cellID, keyID, string(state))
	return wrapError(err)
}
