package postgres

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
)

// What a login config version issued, for an undo of that version to end
// (agent-authority.md §7).

const (
	deleteSessionsByLoginConfigVersionStmt = `DELETE FROM zitadel_nextgen.sessions WHERE project_id = $1 AND login_config_version = $2 RETURNING project_id, id, user_id`
	deleteAuthAttemptsByReleaseStmt        = `DELETE FROM zitadel_nextgen.auth_attempts WHERE project_id = $1 AND release_id = $2`
	deleteAuthRequestsByReleaseStmt        = `DELETE FROM zitadel_nextgen.auth_requests WHERE project_id = $1 AND release_id = $2`
)

// DeleteSessionsByLoginConfigVersion implements [service.SessionStatements].
func (ss sessionStatements) DeleteSessionsByLoginConfigVersion(ctx context.Context, projectID, version string) ([]*domain.Session, error) {
	deleted := []*domain.Session{}
	err := withTransaction(ctx, ss.client, func(ctx context.Context, tx queryExecutor) error {
		deleted = deleted[:0]
		rows, err := tx.Query(ctx, deleteSessionsByLoginConfigVersionStmt, projectID, version)
		if err != nil {
			return wrapError(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s domain.Session
			if err := rows.Scan(&s.ProjectID, &s.ID, &s.UserID); err != nil {
				return wrapError(err)
			}
			deleted = append(deleted, &s)
		}
		if err := rows.Err(); err != nil {
			return wrapError(err)
		}
		rows.Close()
		tokens := newTokenStatements(tx)
		rsi := newResourceScopeStatements(tx)
		for _, s := range deleted {
			if err := tokens.DeleteTokensBySessionID(ctx, s.ProjectID, s.ID); err != nil {
				return err
			}
			if err := rsi.DeleteResourceScope(ctx, domain.ResourceKindSession, s.ProjectID, s.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return deleted, nil
}

// DeleteAuthAttemptsByRelease implements [service.AuthAttemptStatements].
func (as authAttemptStatements) DeleteAuthAttemptsByRelease(ctx context.Context, projectID, releaseID string) error {
	_, err := as.client.Exec(ctx, deleteAuthAttemptsByReleaseStmt, projectID, releaseID)
	return wrapError(err)
}

// DeleteAuthRequestsByRelease implements [service.AuthRequestStatements].
func (s authRequestStatements) DeleteAuthRequestsByRelease(ctx context.Context, projectID, releaseID string) error {
	_, err := s.client.Exec(ctx, deleteAuthRequestsByReleaseStmt, projectID, releaseID)
	return wrapError(err)
}
