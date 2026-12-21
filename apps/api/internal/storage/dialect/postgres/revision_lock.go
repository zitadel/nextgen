package postgres

import "context"

// lockRevisionHandleStmt serializes the publishes of one handle until the
// transaction ends, so the next publish's insert sees the first one's resource.
const lockRevisionHandleStmt = `SELECT pg_advisory_xact_lock(hashtextextended($1 || ':' || $2 || ':' || $3, 0))`

// lockRevisionHandle takes the lock before the insert, in its own statement:
// at READ COMMITTED the insert's snapshot starts after the wait.
func lockRevisionHandle(ctx context.Context, tx queryExecutor, kind, projectID, handle string) error {
	_, err := tx.Exec(ctx, lockRevisionHandleStmt, kind, projectID, handle)
	return wrapError(err)
}
