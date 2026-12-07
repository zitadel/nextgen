package api

import (
	"context"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CellAuthzAnswerer is the control plane's Check for its cells (cell POC):
// the same storage questions the resolver asks of its own database, answered
// from the control plane's grants. A cell asks only about people: what a
// project secret or a team key may do is the cell's own to decide.
func CellAuthzAnswerer(db *service.DB) cell.Answerer {
	return func(ctx context.Context, q cell.CheckQuestion) (cell.CheckAnswer, error) {
		answer := cell.CheckAnswer{Revision: time.Now().UnixMilli()}
		p, err := q.Params()
		if err != nil {
			return answer, err
		}
		if p.PrincipalType != domain.AuthzPrincipalTypeUser {
			return answer, errors.New("cell authz: a cell asks only about people")
		}
		stmts := db.Statements()
		p.CatalogID, err = stmts.ActiveSystemCatalogID(ctx)
		if err != nil {
			return answer, err
		}
		switch q.Kind {
		case "check":
			answer.Allowed, answer.Foothold, err = stmts.CheckAuthz(ctx, p)
		case "batch_check":
			answer.Results, err = stmts.CheckAuthzProjects(ctx, p, q.ProjectIDs)
		case "platform_operator":
			if p.PlatformOperatorEligible() {
				answer.Allowed, err = stmts.CheckPlatformOperator(ctx, p.PlatformCheckParams())
			}
		default:
			err = errors.New("cell authz: unknown kind")
		}
		return answer, err
	}
}
