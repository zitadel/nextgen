package platform

import (
	"context"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CheckRoot fails when the configured root account (ADR 098 §2) is not a user
// of the platform project. The seed runs it after its user import, and every
// server when it starts, so a deployment never serves with a root id that
// names nobody, or a user of another project. A deployment without a root
// account passes.
func CheckRoot(ctx context.Context, pool service.StatementPool, root domain.RootAccount) error {
	if root.UserID == "" {
		return nil
	}
	exists, err := userExists(ctx, pool.Statements(), root.ProjectID, root.UserID)
	if err != nil {
		return fmt.Errorf("look up the root account %q: %w", root.UserID, err)
	}
	if !exists {
		return fmt.Errorf("platform.root_user_id %q is not a user of the platform project %q: "+
			"a bootstrap user file the seed imports creates it", root.UserID, root.ProjectID)
	}
	return nil
}
