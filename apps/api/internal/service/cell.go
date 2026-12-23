package service

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// MaxCellKeyOverlap bounds how long a cell's old key keeps working after it
// adds a new one.
const MaxCellKeyOverlap = 7 * 24 * time.Hour

// ErrCellNotPending is a cell that has joined already, or is none of the
// platform's: it gets no join token.
var ErrCellNotPending = errors.New("the cell is not waiting to join the platform")

// CellService is the platform's record of its cells (ADR 103 §7): a platform
// admin adds one, the cell joins with its one-time token and public key, adds
// newer keys, and the platform checks the assertions it signs. Who may call
// it is the caller's to decide: the API's handler for Create and List, the
// assertion middleware for AddKey.
type CellService struct {
	db                *DB
	platformProjectID string
	now               func() time.Time
}

// NewCellService keeps the cells in db, and writes their events to the
// platform project's, platformProjectID; empty writes none.
func NewCellService(db *DB, platformProjectID string) *CellService {
	return &CellService{db: db, platformProjectID: platformProjectID, now: time.Now}
}

// NewCellServiceWithClock is NewCellService with another clock, for tests.
func NewCellServiceWithClock(db *DB, platformProjectID string, now func() time.Time) *CellService {
	return &CellService{db: db, platformProjectID: platformProjectID, now: now}
}

var _ assertion.Store = (*CellService)(nil)

// Create records a pending cell and answers its one-time join token, which
// is shown this once: the platform keeps only its hash.
func (s *CellService) Create(ctx context.Context, id, jurisdiction, url string) (_ *domain.Cell, joinToken string, err error) {
	ctx, end := startSpan(ctx, "CellService.Create")
	defer end(&err)

	now := s.now()
	c, err := domain.NewCell(id, jurisdiction, url, now)
	if err != nil {
		return nil, "", err
	}
	token, joinToken, err := domain.NewCellJoinToken(c.ID, now)
	if err != nil {
		return nil, "", err
	}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().CreateCell(ctx, c, token); err != nil {
			return err
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeCellCreated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  s.platformProjectID,
			EntityType: "cell",
			EntityID:   c.ID,
			Payload:    domain.CellCreatedPayload{CellID: c.ID, Jurisdiction: c.Jurisdiction, URL: c.URL},
		})
	})
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		return nil, "", domain.ErrCellAlreadyExists()
	}
	if err != nil {
		return nil, "", cellError(err, "failed to add the cell")
	}
	return c, joinToken, nil
}

// RenewJoinToken answers a new one-time join token for the cell id, in place
// of the one [CellService.Create] answered, which works no more. Only a cell
// that never joined gets one: for any other it is [ErrCellNotPending].
func (s *CellService) RenewJoinToken(ctx context.Context, id string) (joinToken string, err error) {
	ctx, end := startSpan(ctx, "CellService.RenewJoinToken")
	defer end(&err)

	token, joinToken, err := domain.NewCellJoinToken(id, s.now())
	if err != nil {
		return "", err
	}
	replaced, err := s.db.Statements().ReplaceCellJoinToken(ctx, token)
	if err != nil {
		return "", cellError(err, "failed to renew the cell's join token")
	}
	if !replaced {
		return "", ErrCellNotPending
	}
	return joinToken, nil
}

// List returns every cell, oldest first.
func (s *CellService) List(ctx context.Context) (_ []*domain.Cell, err error) {
	ctx, end := startSpan(ctx, "CellService.List")
	defer end(&err)

	cells, err := s.db.Statements().ListCells(ctx)
	if err != nil {
		return nil, cellError(err, "failed to list the cells")
	}
	return cells, nil
}

// Residencies are the cells a project can be created in (ADR 103 §11): the
// active ones, ordered by id. builtin is the platform's built-in cell, the
// residency of a team that names none.
func (s *CellService) Residencies(ctx context.Context, builtin string) (_ []domain.Residency, err error) {
	ctx, end := startSpan(ctx, "CellService.Residencies")
	defer end(&err)

	cells, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	return activeResidencies(cells, builtin), nil
}

// activeResidencies are the active cells of cells as residencies, ordered by
// id, builtin marked as the default.
func activeResidencies(cells []*domain.Cell, builtin string) []domain.Residency {
	out := make([]domain.Residency, 0, len(cells))
	for _, c := range cells {
		if c.State != cell.CellActive {
			continue
		}
		out = append(out, domain.Residency{CellID: c.ID, Jurisdiction: c.Jurisdiction, Default: c.ID == builtin})
	}
	slices.SortFunc(out, func(a, b domain.Residency) int { return strings.Compare(a.CellID, b.CellID) })
	return out
}

// ResidencyIDs are the cell ids of residencies, in their order.
func ResidencyIDs(residencies []domain.Residency) []string {
	ids := make([]string, len(residencies))
	for i, r := range residencies {
		ids[i] = r.CellID
	}
	return ids
}

// Join enrolls a pending cell: its join token matches, is unused and
// unexpired; the cell's public key is stored, the cell is active and the
// token burnt. Anything else about the token or the cell is
// [cell.ErrJoinRefused]. A join repeated with the same token and key after it
// succeeded is answered as it was, so a cell that lost the answer can ask
// again.
func (s *CellService) Join(ctx context.Context, req cell.JoinRequest) (_ *cell.JoinResponse, err error) {
	ctx, end := startSpan(ctx, "CellService.Join")
	defer end(&err)

	keyID, err := domain.CellKeyID(req.PublicKey)
	if err != nil {
		return nil, domain.ErrRequestInvalid().WithDetails("public_key must be an Ed25519 public key, 32 bytes")
	}
	if req.CellID == "" || req.JoinToken == "" {
		return nil, cell.ErrJoinRefused
	}
	now := s.now().UTC()
	tokenHash := domain.HashSecret(req.JoinToken)
	var answer *cell.JoinResponse
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		c, err := stmts.GetCell(ctx, req.CellID)
		if _, none := errors.AsType[*database.NoRowFoundError](err); none {
			return cell.ErrJoinRefused
		}
		if err != nil {
			return err
		}
		answer = &cell.JoinResponse{CellID: c.ID, Jurisdiction: c.Jurisdiction, State: c.State}
		if c.State != cell.CellPending {
			return s.joinedBefore(ctx, stmts, c, tokenHash, keyID)
		}
		used, err := stmts.UseCellJoinToken(ctx, c.ID, tokenHash, now)
		if err != nil {
			return err
		}
		if !used {
			return cell.ErrJoinRefused
		}
		if err := stmts.AddCellKey(ctx, &domain.CellKey{
			CellID: c.ID, KeyID: keyID, PublicKey: ed25519.PublicKey(req.PublicKey), NotBefore: now, CreatedAt: now,
		}); err != nil {
			return err
		}
		moved, err := stmts.SetCellState(ctx, c.ID, cell.CellPending, cell.CellActive, now)
		if err != nil {
			return err
		}
		if !moved {
			return cell.ErrJoinRefused
		}
		answer.State = cell.CellActive
		return audit.EmitSystem(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeCellJoined,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  s.platformProjectID,
			EntityType: "cell",
			EntityID:   c.ID,
			ActorID:    &c.ID,
			Payload:    domain.CellKeyPayload{CellID: c.ID, KeyID: keyID},
		})
	})
	if errors.Is(err, cell.ErrJoinRefused) {
		return nil, cell.ErrJoinRefused
	}
	if err != nil {
		return nil, cellError(err, "failed to join the cell")
	}
	return answer, nil
}

// joinedBefore answers a join of a cell that is no longer pending: the same
// token, burnt, and a key the cell has are a repeated join; anything else is
// refused.
func (s *CellService) joinedBefore(ctx context.Context, stmts AllStatements, c *domain.Cell, tokenHash, keyID string) error {
	if c.State != cell.CellActive {
		return cell.ErrJoinRefused
	}
	token, err := stmts.GetCellJoinToken(ctx, c.ID)
	if _, none := errors.AsType[*database.NoRowFoundError](err); none {
		return cell.ErrJoinRefused
	}
	if err != nil {
		return err
	}
	if token.UsedAt == nil || subtle.ConstantTimeCompare([]byte(token.TokenHash), []byte(tokenHash)) != 1 {
		return cell.ErrJoinRefused
	}
	_, err = stmts.GetCellKey(ctx, c.ID, keyID)
	if _, none := errors.AsType[*database.NoRowFoundError](err); none {
		return cell.ErrJoinRefused
	}
	return err
}

// AddKey adds a newer public key of cellID, which the cell signed the
// request for with a key it has; every other key of the cell retires at
// req.RetireAfter, unless it retires earlier. A key the cell has is answered
// as added.
func (s *CellService) AddKey(ctx context.Context, cellID string, req cell.RotateKeyRequest) (err error) {
	ctx, end := startSpan(ctx, "CellService.AddKey")
	defer end(&err)

	keyID, err := domain.CellKeyID(req.PublicKey)
	if err != nil {
		return domain.ErrRequestInvalid().WithDetails("public_key must be an Ed25519 public key, 32 bytes")
	}
	now := s.now().UTC()
	retireAfter := req.RetireAfter.UTC()
	if retireAfter.Before(now) || retireAfter.After(now.Add(MaxCellKeyOverlap)) {
		return domain.ErrRequestInvalid().WithDetails("retire_after must be between now and 7 days from now")
	}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		c, err := stmts.GetCell(ctx, cellID)
		if err != nil {
			return err
		}
		if !mayCall(c.State) {
			return assertion.ErrUnknownKey
		}
		_, err = stmts.GetCellKey(ctx, cellID, keyID)
		if err == nil {
			return nil
		}
		if _, none := errors.AsType[*database.NoRowFoundError](err); !none {
			return err
		}
		if err := stmts.AddCellKey(ctx, &domain.CellKey{
			CellID: cellID, KeyID: keyID, PublicKey: ed25519.PublicKey(req.PublicKey), NotBefore: now, CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := stmts.RetireCellKeys(ctx, cellID, keyID, retireAfter); err != nil {
			return err
		}
		return audit.EmitSystem(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeCellKeyAdded,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  s.platformProjectID,
			EntityType: "cell",
			EntityID:   cellID,
			ActorID:    &cellID,
			Payload:    domain.CellKeyPayload{CellID: cellID, KeyID: keyID, RetireAfter: &retireAfter},
		})
	})
	if errors.Is(err, assertion.ErrUnknownKey) {
		return assertion.ErrUnknownKey
	}
	if err != nil {
		return cellError(err, "failed to add the cell's key")
	}
	return nil
}

// PublicKey implements [assertion.Store].
func (s *CellService) PublicKey(ctx context.Context, cellID, keyID string, now time.Time) (_ ed25519.PublicKey, err error) {
	ctx, end := startSpan(ctx, "CellService.PublicKey")
	defer end(&err)

	stmts := s.db.Statements()
	c, err := stmts.GetCell(ctx, cellID)
	if _, none := errors.AsType[*database.NoRowFoundError](err); none {
		return nil, assertion.ErrUnknownKey
	}
	if err != nil {
		return nil, cellError(err, "failed to read the cell")
	}
	if !mayCall(c.State) {
		return nil, assertion.ErrUnknownKey
	}
	key, err := stmts.GetCellKey(ctx, cellID, keyID)
	if _, none := errors.AsType[*database.NoRowFoundError](err); none {
		return nil, assertion.ErrUnknownKey
	}
	if err != nil {
		return nil, cellError(err, "failed to read the cell's key")
	}
	if !key.ValidAt(now) {
		return nil, assertion.ErrUnknownKey
	}
	return key.PublicKey, nil
}

// UseJTI implements [assertion.Store].
func (s *CellService) UseJTI(ctx context.Context, cellID, jti string, expiresAt, now time.Time) (_ bool, err error) {
	ctx, end := startSpan(ctx, "CellService.UseJTI")
	defer end(&err)

	fresh, err := s.db.Statements().UseCellAssertionJTI(ctx, cellID, domain.HashSecret(jti), expiresAt, now)
	if err != nil {
		return false, cellError(err, "failed to record the assertion's jti")
	}
	return fresh, nil
}

// mayCall reports whether a cell in state may call the platform: an active
// cell, and a draining one, which still serves its projects.
func mayCall(state cell.CellState) bool {
	return state == cell.CellActive || state == cell.CellDraining
}

func cellError(err error, message string) error {
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	if mapped := mapStorageError(err); mapped != err {
		return mapped
	}
	return domain.ErrInternal(err).WithMessage(message)
}
