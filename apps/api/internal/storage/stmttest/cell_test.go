//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// uniqueCellID is a cell id no other test uses: cells belong to no project,
// so each test keeps to its own.
func uniqueCellID() string {
	return "t" + strings.ToLower(rand.Text()[:12])
}

// createTestCell records a pending cell and its join token, and deletes the
// cell's rows when the test ends.
func createTestCell(t *testing.T, d dialect, now time.Time) (*domain.Cell, string) {
	t.Helper()
	c, err := domain.NewCell(uniqueCellID(), "us", "https://cell.example.com", now)
	require.NoError(t, err)
	token, plain, err := domain.NewCellJoinToken(c.ID, now)
	require.NoError(t, err)
	require.NoError(t, d.stmts.CreateCell(t.Context(), c, token))
	t.Cleanup(func() { deleteTestCell(d, c.ID) })
	return c, plain
}

// deleteTestCell retires the cell so the next test's list stays small; no
// statement deletes a cell, and the rows of a retired one harm nothing.
func deleteTestCell(d dialect, cellID string) {
	ctx := context.Background()
	for _, from := range []cell.CellState{cell.CellPending, cell.CellActive, cell.CellDraining} {
		_, _ = d.stmts.SetCellState(ctx, cellID, from, cell.CellRetired, time.Now())
	}
}

func newTestCellKey(t *testing.T, cellID string, notBefore time.Time) *domain.CellKey {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keyID, err := domain.CellKeyID(public)
	require.NoError(t, err)
	return &domain.CellKey{CellID: cellID, KeyID: keyID, PublicKey: public, NotBefore: notBefore, CreatedAt: notBefore}
}

func TestCellStatements_CreateGetList(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		now := time.Now().UTC().Truncate(time.Millisecond)
		c, _ := createTestCell(t, d, now)

		got, err := d.stmts.GetCell(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, c.ID, got.ID)
		assert.Equal(t, "us", got.Jurisdiction)
		assert.Equal(t, "https://cell.example.com", got.URL)
		assert.Equal(t, cell.CellPending, got.State)
		assert.True(t, got.CreatedAt.Equal(now), "%s != %s", got.CreatedAt, now)

		_, err = d.stmts.GetCell(ctx, uniqueCellID())
		_, none := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, none, "an unknown cell is no row: %v", err)

		// A cell id is used once.
		again, err := domain.NewCell(c.ID, "eu", "https://other.example.com", now)
		require.NoError(t, err)
		token, _, err := domain.NewCellJoinToken(c.ID, now)
		require.NoError(t, err)
		err = d.stmts.CreateCell(ctx, again, token)
		_, unique := errors.AsType[*database.UniqueError](err)
		assert.True(t, unique, "a second cell of the id is a unique error: %v", err)

		cells, err := d.stmts.ListCells(ctx)
		require.NoError(t, err)
		var found bool
		for _, listed := range cells {
			found = found || listed.ID == c.ID
		}
		assert.True(t, found)
	})
}

func TestCellStatements_JoinTokenAndState(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		now := time.Now().UTC().Truncate(time.Millisecond)
		c, plain := createTestCell(t, d, now)

		token, err := d.stmts.GetCellJoinToken(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.HashSecret(plain), token.TokenHash)
		assert.Nil(t, token.UsedAt)
		assert.True(t, token.ExpiresAt.Equal(now.Add(domain.CellJoinTokenTTL)))

		used, err := d.stmts.UseCellJoinToken(ctx, c.ID, domain.HashSecret("zcjt_wrong"), now)
		require.NoError(t, err)
		assert.False(t, used, "a wrong token burns nothing")
		used, err = d.stmts.UseCellJoinToken(ctx, c.ID, token.TokenHash, now.Add(domain.CellJoinTokenTTL))
		require.NoError(t, err)
		assert.False(t, used, "an expired token burns nothing")
		used, err = d.stmts.UseCellJoinToken(ctx, c.ID, token.TokenHash, now.Add(time.Minute))
		require.NoError(t, err)
		assert.True(t, used)
		used, err = d.stmts.UseCellJoinToken(ctx, c.ID, token.TokenHash, now.Add(2*time.Minute))
		require.NoError(t, err)
		assert.False(t, used, "a token is used once")
		token, err = d.stmts.GetCellJoinToken(ctx, c.ID)
		require.NoError(t, err)
		require.NotNil(t, token.UsedAt)

		moved, err := d.stmts.SetCellState(ctx, c.ID, cell.CellActive, cell.CellDraining, now)
		require.NoError(t, err)
		assert.False(t, moved, "the cell is not active")
		moved, err = d.stmts.SetCellState(ctx, c.ID, cell.CellPending, cell.CellActive, now.Add(time.Minute))
		require.NoError(t, err)
		assert.True(t, moved)
		got, err := d.stmts.GetCell(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, cell.CellActive, got.State)
		assert.True(t, got.UpdatedAt.Equal(now.Add(time.Minute)))
	})
}

func TestCellStatements_ReplaceJoinToken(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		now := time.Now().UTC().Truncate(time.Millisecond)
		c, first := createTestCell(t, d, now)
		other, _ := createTestCell(t, d, now)
		untouched, err := d.stmts.GetCellJoinToken(ctx, other.ID)
		require.NoError(t, err)

		// The first token has expired; the new one takes its place.
		later := now.Add(domain.CellJoinTokenTTL + time.Minute)
		second, _, err := domain.NewCellJoinToken(c.ID, later)
		require.NoError(t, err)
		replaced, err := d.stmts.ReplaceCellJoinToken(ctx, second)
		require.NoError(t, err)
		assert.True(t, replaced)
		got, err := d.stmts.GetCellJoinToken(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, second.TokenHash, got.TokenHash)
		assert.True(t, got.ExpiresAt.Equal(second.ExpiresAt), "%s != %s", got.ExpiresAt, second.ExpiresAt)
		assert.True(t, got.CreatedAt.Equal(later), "%s != %s", got.CreatedAt, later)
		got, err = d.stmts.GetCellJoinToken(ctx, other.ID)
		require.NoError(t, err)
		assert.Equal(t, untouched, got, "another cell keeps its token")

		used, err := d.stmts.UseCellJoinToken(ctx, c.ID, domain.HashSecret(first), now)
		require.NoError(t, err)
		assert.False(t, used, "the replaced token works no more")
		used, err = d.stmts.UseCellJoinToken(ctx, c.ID, second.TokenHash, later)
		require.NoError(t, err)
		assert.True(t, used)

		// A used token stays, as the record of the join.
		third, _, err := domain.NewCellJoinToken(c.ID, later)
		require.NoError(t, err)
		replaced, err = d.stmts.ReplaceCellJoinToken(ctx, third)
		require.NoError(t, err)
		assert.False(t, replaced)
		got, err = d.stmts.GetCellJoinToken(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, second.TokenHash, got.TokenHash)

		unknown, _, err := domain.NewCellJoinToken(uniqueCellID(), now)
		require.NoError(t, err)
		replaced, err = d.stmts.ReplaceCellJoinToken(ctx, unknown)
		require.NoError(t, err)
		assert.False(t, replaced, "a cell that does not exist has no token to replace")
	})
}

func TestCellStatements_Keys(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		now := time.Now().UTC().Truncate(time.Millisecond)
		c, _ := createTestCell(t, d, now)

		first := newTestCellKey(t, c.ID, now)
		require.NoError(t, d.stmts.AddCellKey(ctx, first))
		err := d.stmts.AddCellKey(ctx, first)
		_, unique := errors.AsType[*database.UniqueError](err)
		assert.True(t, unique, "a key is added once: %v", err)

		got, err := d.stmts.GetCellKey(ctx, c.ID, first.KeyID)
		require.NoError(t, err)
		assert.Equal(t, first.PublicKey, got.PublicKey)
		assert.Nil(t, got.RetireAfter)
		assert.True(t, got.NotBefore.Equal(now))
		_, err = d.stmts.GetCellKey(ctx, c.ID, "unknown")
		_, none := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, none, "%v", err)

		second := newTestCellKey(t, c.ID, now.Add(time.Minute))
		require.NoError(t, d.stmts.AddCellKey(ctx, second))
		retire := now.Add(time.Hour)
		require.NoError(t, d.stmts.RetireCellKeys(ctx, c.ID, second.KeyID, retire))
		got, err = d.stmts.GetCellKey(ctx, c.ID, first.KeyID)
		require.NoError(t, err)
		require.NotNil(t, got.RetireAfter)
		assert.True(t, got.RetireAfter.Equal(retire))
		got, err = d.stmts.GetCellKey(ctx, c.ID, second.KeyID)
		require.NoError(t, err)
		assert.Nil(t, got.RetireAfter, "the newer key does not retire")

		// A later retirement never extends an earlier one.
		require.NoError(t, d.stmts.RetireCellKeys(ctx, c.ID, second.KeyID, now.Add(2*time.Hour)))
		got, err = d.stmts.GetCellKey(ctx, c.ID, first.KeyID)
		require.NoError(t, err)
		assert.True(t, got.RetireAfter.Equal(retire))
	})
}

func TestCellStatements_UseCellAssertionJTI(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		now := time.Now().UTC().Truncate(time.Second)
		c, _ := createTestCell(t, d, now)
		hashA, hashB := domain.HashSecret("jti-a"), domain.HashSecret("jti-b")

		used, err := d.stmts.UseCellAssertionJTI(ctx, c.ID, hashA, now.Add(time.Minute), now)
		require.NoError(t, err)
		assert.True(t, used)
		used, err = d.stmts.UseCellAssertionJTI(ctx, c.ID, hashA, now.Add(time.Minute), now.Add(10*time.Second))
		require.NoError(t, err)
		assert.False(t, used, "a jti is used once until it expires")
		used, err = d.stmts.UseCellAssertionJTI(ctx, c.ID, hashB, now.Add(2*time.Minute), now.Add(10*time.Second))
		require.NoError(t, err)
		assert.True(t, used)

		// Once expired, its row is deleted and the hash may come again.
		after := now.Add(90 * time.Second)
		used, err = d.stmts.UseCellAssertionJTI(ctx, c.ID, hashA, after.Add(time.Minute), after)
		require.NoError(t, err)
		assert.True(t, used)
		used, err = d.stmts.UseCellAssertionJTI(ctx, c.ID, hashB, after.Add(time.Minute), after)
		require.NoError(t, err)
		assert.False(t, used, "an unexpired jti stays")
	})
}

func TestCellSigningKeyStatements(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		now := time.Now().UTC().Truncate(time.Millisecond)
		cellID := uniqueCellID()
		first := &domain.CellSigningKey{KeyID: "k1-" + cellID, CellID: cellID, Key: "jwe-1", State: domain.CellSigningKeyPending, CreatedAt: now}
		second := &domain.CellSigningKey{KeyID: "k2-" + cellID, CellID: cellID, Key: "jwe-2", State: domain.CellSigningKeyPending, CreatedAt: now.Add(time.Second)}
		require.NoError(t, d.stmts.CreateCellSigningKey(ctx, second))
		require.NoError(t, d.stmts.CreateCellSigningKey(ctx, first))
		require.NoError(t, d.stmts.SetCellSigningKeyState(ctx, cellID, first.KeyID, domain.CellSigningKeyActive))

		keys, err := d.stmts.ListCellSigningKeys(ctx, cellID)
		require.NoError(t, err)
		require.Len(t, keys, 2)
		assert.Equal(t, first.KeyID, keys[0].KeyID, "oldest first")
		assert.Equal(t, domain.CellSigningKeyActive, keys[0].State)
		assert.Equal(t, "jwe-1", keys[0].Key)
		assert.Equal(t, domain.CellSigningKeyPending, keys[1].State)

		other := &domain.CellSigningKey{KeyID: first.KeyID, CellID: uniqueCellID(), Key: "jwe-other", State: domain.CellSigningKeyActive, CreatedAt: now}
		require.NoError(t, d.stmts.CreateCellSigningKey(ctx, other))
		require.NoError(t, d.stmts.UpdateCellSigningKey(ctx, cellID, first.KeyID, "jwe-1-rewrapped"))
		every, err := d.stmts.ListEveryCellSigningKey(ctx)
		require.NoError(t, err)
		seeds := map[string]string{}
		for _, key := range every {
			seeds[key.CellID+"/"+key.KeyID] = key.Key
		}
		assert.Equal(t, "jwe-1-rewrapped", seeds[cellID+"/"+first.KeyID])
		assert.Equal(t, "jwe-2", seeds[cellID+"/"+second.KeyID])
		assert.Equal(t, "jwe-other", seeds[other.CellID+"/"+other.KeyID], "another cell's key of the same id")

		keys, err = d.stmts.ListCellSigningKeys(ctx, uniqueCellID())
		require.NoError(t, err)
		assert.Empty(t, keys)
	})
}
