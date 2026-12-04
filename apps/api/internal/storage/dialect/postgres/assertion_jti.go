package postgres

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/service"
)

const (
	deleteExpiredAssertionJTIsStmt = `DELETE FROM zitadel_nextgen.assertion_jtis WHERE project_id = $1 AND issuer = $2 AND expires_at < $3`
	insertAssertionJTIStmt         = `INSERT INTO zitadel_nextgen.assertion_jtis (project_id, issuer, jti_hash, expires_at)` +
		` VALUES ($1, $2, $3, $4) ON CONFLICT (project_id, issuer, jti_hash) DO NOTHING`
)

type assertionJTIStatements struct{ statement }

func newAssertionJTIStatements(client queryExecutor) assertionJTIStatements {
	return assertionJTIStatements{statement: statement{client: client}}
}

// UseAssertionJTI implements [service.AssertionJTIStatements].
func (s assertionJTIStatements) UseAssertionJTI(ctx context.Context, projectID, issuer, jtiHash string, expiresAt, now time.Time) (bool, error) {
	var used bool
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, deleteExpiredAssertionJTIsStmt, projectID, issuer, now); err != nil {
			return wrapError(err)
		}
		tag, err := tx.Exec(ctx, insertAssertionJTIStmt, projectID, issuer, jtiHash, expiresAt)
		if err != nil {
			return wrapError(err)
		}
		used = tag.RowsAffected() == 1
		return nil
	})
	return used, err
}

var _ service.AssertionJTIStatements = (*assertionJTIStatements)(nil)
