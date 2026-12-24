package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	slogctx "github.com/veqryn/slog-context"

	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/domain"
)

// ErrNoCellKey is a cell that has not joined yet: it has no active key.
var ErrNoCellKey = errors.New("the cell has no active signing key: it has not joined the platform")

// CellKeyService keeps a cell's own Ed25519 signing keys (ADR 103 §7): the
// seed encrypted with the deployment's master key, as a project's key
// encryption key is, in the cell's database. A key is pending until the
// platform accepts it, then active; the key it replaces is retired.
type CellKeyService struct {
	db     *DB
	keys   KeyService
	cellID string

	mu     sync.Mutex
	active *assertion.Key
}

// NewCellKeyService keeps the keys of cellID in db, encrypted with keys'
// master key.
func NewCellKeyService(db *DB, keys KeyService, cellID string) *CellKeyService {
	return &CellKeyService{db: db, keys: keys, cellID: cellID}
}

// HasKey reports whether the cell has an active key, that is, has joined.
func (s *CellKeyService) HasKey(ctx context.Context) (_ bool, err error) {
	ctx, end := startSpan(ctx, "CellKeyService.HasKey")
	defer end(&err)

	_, err = s.SigningKey(ctx)
	if errors.Is(err, ErrNoCellKey) {
		return false, nil
	}
	return err == nil, err
}

// SigningKey implements [assertion.KeySource]: the cell's active key,
// decrypted once and kept in memory. A cell without one is [ErrNoCellKey].
func (s *CellKeyService) SigningKey(ctx context.Context) (_ assertion.Key, err error) {
	ctx, end := startSpan(ctx, "CellKeyService.SigningKey")
	defer end(&err)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil {
		return *s.active, nil
	}

	stored, err := s.stored(ctx, domain.CellSigningKeyActive)
	if err != nil {
		return assertion.Key{}, err
	}
	if stored == nil {
		return assertion.Key{}, ErrNoCellKey
	}
	key, err := s.decrypt(ctx, stored)
	if err != nil {
		return assertion.Key{}, err
	}
	s.active = &key
	return key, nil
}

// PendingKey returns the cell's pending key, making and storing one when it
// has none: the key a join or a rotation offers the platform. Stored before
// it is offered, so a cell that loses the platform's answer offers it again.
func (s *CellKeyService) PendingKey(ctx context.Context) (_ assertion.Key, err error) {
	ctx, end := startSpan(ctx, "CellKeyService.PendingKey")
	defer end(&err)

	stored, err := s.stored(ctx, domain.CellSigningKeyPending)
	if err != nil {
		return assertion.Key{}, err
	}
	if stored == nil {
		masterKey, err := s.keys.GetMasterKeyCrypter(ctx)
		if err != nil {
			return assertion.Key{}, err
		}
		made, _, err := domain.NewCellSigningKey(s.cellID, masterKey, time.Now())
		if err != nil {
			return assertion.Key{}, err
		}
		if err := s.db.Statements().CreateCellSigningKey(ctx, made); err != nil {
			return assertion.Key{}, cellError(err, "failed to store the cell's signing key")
		}
		stored = made
	}
	return s.decrypt(ctx, stored)
}

// Activate makes keyID, a pending key the platform accepted, the key the
// cell signs with, and retires the one it replaces.
func (s *CellKeyService) Activate(ctx context.Context, keyID string) (err error) {
	ctx, end := startSpan(ctx, "CellKeyService.Activate")
	defer end(&err)

	s.mu.Lock()
	defer s.mu.Unlock()
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		keys, err := stmts.ListCellSigningKeys(ctx, s.cellID)
		if err != nil {
			return err
		}
		found := false
		for _, key := range keys {
			switch {
			case key.KeyID == keyID:
				found = true
				if err := stmts.SetCellSigningKeyState(ctx, s.cellID, key.KeyID, domain.CellSigningKeyActive); err != nil {
					return err
				}
			case key.State == domain.CellSigningKeyActive:
				if err := stmts.SetCellSigningKeyState(ctx, s.cellID, key.KeyID, domain.CellSigningKeyRetired); err != nil {
					return err
				}
			}
		}
		if !found {
			return domain.ErrInternal(nil).WithMessage("the cell has no signing key " + keyID)
		}
		return nil
	})
	s.active = nil
	if err != nil {
		return cellError(err, "failed to activate the cell's signing key")
	}
	return nil
}

// stored is the cell's newest key in state, or nil.
func (s *CellKeyService) stored(ctx context.Context, state domain.CellSigningKeyState) (*domain.CellSigningKey, error) {
	keys, err := s.db.Statements().ListCellSigningKeys(ctx, s.cellID)
	if err != nil {
		return nil, cellError(err, "failed to read the cell's signing keys")
	}
	var found *domain.CellSigningKey
	for _, key := range keys {
		if key.State == state {
			found = key
		}
	}
	return found, nil
}

func (s *CellKeyService) decrypt(ctx context.Context, stored *domain.CellSigningKey) (assertion.Key, error) {
	masterKey, err := s.keys.GetMasterKeyCrypter(ctx)
	if err != nil {
		return assertion.Key{}, err
	}
	private, err := stored.PrivateKey(masterKey)
	if err != nil {
		// Logged here, as the error a start ends with names neither key.
		masterKeyID := ""
		if header, err := domain.DecodeJWEHeader(stored.Key); err == nil {
			masterKeyID = header.KeyID
		}
		getLoggingContext(ctx, "cell_key").Error("failed to decrypt the cell's signing key",
			slog.String("key_id", stored.KeyID),
			slog.String("master_key_id", masterKeyID),
			slogctx.Err(err))
		return assertion.Key{}, err
	}
	return assertion.Key{ID: stored.KeyID, Private: private}, nil
}
