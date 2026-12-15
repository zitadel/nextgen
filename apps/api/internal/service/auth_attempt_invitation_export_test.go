package service

import "context"

// RefuseDurableSignIn is refuseDurableSignIn, exported for unit tests that
// assert the lock-then-eligibility order without going through a full
// reset_credential handler.
func RefuseDurableSignIn(ctx context.Context, stmts AllStatements, projectID, userID string) error {
	return refuseDurableSignIn(ctx, stmts, projectID, userID)
}
