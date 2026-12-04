package spanner

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/service"
)

const (
	deleteExpiredAssertionJTIsStmt = `DELETE FROM assertion_jtis WHERE project_id = @p1 AND issuer = @p2 AND expires_at < @p3`
	// The primary key is the arbiter: Spanner ignores the row a jti of the
	// issuer already holds, and reports no row written.
	insertAssertionJTIStmt = `INSERT OR IGNORE INTO assertion_jtis (project_id, issuer, jti_hash, expires_at)` +
		` VALUES (@p1, @p2, @p3, @p4)`
)

type assertionJTIStatements struct{ statement }

func newAssertionJTIStatements(db queryExecutor) assertionJTIStatements {
	return assertionJTIStatements{statement: statement{db: db}}
}

// UseAssertionJTI implements [service.AssertionJTIStatements].
func (s assertionJTIStatements) UseAssertionJTI(ctx context.Context, projectID, issuer, jtiHash string, expiresAt, now time.Time) (bool, error) {
	var used bool
	err := withTransaction(ctx, s.db, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Update(ctx, buildStatement(deleteExpiredAssertionJTIsStmt, projectID, issuer, now).statement()); err != nil {
			return err
		}
		n, err := tx.Update(ctx, buildStatement(insertAssertionJTIStmt, projectID, issuer, jtiHash, expiresAt).statement())
		if err != nil {
			return err
		}
		used = n == 1
		return nil
	})
	return used, err
}

var _ service.AssertionJTIStatements = (*assertionJTIStatements)(nil)
