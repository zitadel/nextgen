package sqlite

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/service"
)

const (
	deleteExpiredAssertionJTIsStmt = `DELETE FROM assertion_jtis WHERE project_id = ? AND issuer = ? AND expires_at < ?`
	insertAssertionJTIStmt         = `INSERT INTO assertion_jtis (project_id, issuer, jti_hash, expires_at)` +
		` VALUES (?, ?, ?, ?) ON CONFLICT (project_id, issuer, jti_hash) DO NOTHING`
)

type assertionJTIStatements struct{ statement }

func newAssertionJTIStatements(client queryExecutor) assertionJTIStatements {
	return assertionJTIStatements{client: client}
}

// UseAssertionJTI implements [service.AssertionJTIStatements].
func (s assertionJTIStatements) UseAssertionJTI(ctx context.Context, projectID, issuer, jtiHash string, expiresAt, now time.Time) (bool, error) {
	var used bool
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, deleteExpiredAssertionJTIsStmt, projectID, issuer, now.UnixNano()); err != nil {
			return wrapError(err)
		}
		res, err := tx.Exec(ctx, insertAssertionJTIStmt, projectID, issuer, jtiHash, expiresAt.UnixNano())
		if err != nil {
			return wrapError(err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return wrapError(err)
		}
		used = n == 1
		return nil
	})
	return used, err
}

var _ service.AssertionJTIStatements = (*assertionJTIStatements)(nil)
