package api

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CellAuthzAnswerer is the control plane's Check for its cells (cell POC):
// the same storage questions the resolver asks of its own database, answered
// from the control plane's grants. A cell asks only about people: what a
// project secret or a team key may do is the cell's own to decide.
//
// The platform project is the control plane's own, never the cell's word:
// the operator path is asked only for a person homed there.
func CellAuthzAnswerer(db *service.DB, platformProjectID string) cell.Answerer {
	return func(ctx context.Context, q cell.CheckQuestion) (cell.CheckAnswer, error) {
		// Taken before the grants are read: the answer saw every write
		// stamped at or before it.
		answer := cell.CheckAnswer{Revision: cell.Revision(ctx)}
		p, err := q.Params()
		if err != nil {
			return answer, err
		}
		if p.PrincipalType != domain.AuthzPrincipalTypeUser {
			return answer, errors.New("cell authz: a cell asks only about people")
		}
		p.PlatformProjectID = ""
		if platformProjectID != "" && p.PrincipalHomeProjectID == platformProjectID {
			p.PlatformProjectID = platformProjectID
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
		case "grant_scopes":
			lister, ok := stmts.(service.AuthzGrantScopesLister)
			if !ok {
				return answer, errors.New("cell authz: this database lists no grant scopes")
			}
			var scopes domain.AuthzGrantScopes
			scopes, err = lister.ListAuthzGrantScopes(ctx, p)
			answer.Scopes = &scopes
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
