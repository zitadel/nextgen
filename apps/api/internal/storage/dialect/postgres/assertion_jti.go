package postgres

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/service"
)

const (
	// useAssertionJTIStmt prunes expired JTIs of the issuer (excluding the
	// incoming jti_hash so the DELETE and INSERT/UPDATE touch disjoint rows in
	// one snapshot) and atomically claims jti_hash if absent or already expired.
	useAssertionJTIStmt = `WITH pruned AS (
		DELETE FROM zitadel_nextgen.assertion_jtis
		WHERE project_id = $1 AND issuer = $2 AND expires_at < $5 AND jti_hash <> $3
	)
	INSERT INTO zitadel_nextgen.assertion_jtis (project_id, issuer, jti_hash, expires_at)
	VALUES ($1, $2, $3, $4)
	ON CONFLICT (project_id, issuer, jti_hash) DO UPDATE
		SET expires_at = EXCLUDED.expires_at
		WHERE zitadel_nextgen.assertion_jtis.expires_at < $5`
)

type assertionJTIStatements struct{ statement }

func newAssertionJTIStatements(client queryExecutor) assertionJTIStatements {
	return assertionJTIStatements{client: client}
}

// UseAssertionJTI implements [service.AssertionJTIStatements].
func (s assertionJTIStatements) UseAssertionJTI(ctx context.Context, projectID, issuer, jtiHash string, expiresAt, now time.Time) (bool, error) {
	tag, err := s.client.Exec(ctx, useAssertionJTIStmt, projectID, issuer, jtiHash, expiresAt, now)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() == 1, nil
}

var _ service.AssertionJTIStatements = (*assertionJTIStatements)(nil)
