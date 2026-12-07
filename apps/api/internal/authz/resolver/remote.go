package resolver

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// Remote answers a Check's grant questions somewhere else than the request's
// own database: a cell asks the control plane's grants (its region's copy of
// the control plane's database), which hold the platform's people, teams and
// their grants on every project. The questions
// are the storage ones (CheckAuthz, CheckAuthzProjects, CheckPlatformOperator),
// so the resolver's own logic (session relations, the sk_team allowlist, the
// operator fallback, request memo) stays where it is.
type Remote interface {
	CheckAuthz(ctx context.Context, params domain.AuthzCheckParams) (allowed, foothold bool, err error)
	CheckAuthzProjects(ctx context.Context, params domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error)
	CheckPlatformOperator(ctx context.Context, params domain.AuthzPlatformCheckParams) (bool, error)
	// GrantScopes is where the principal holds the relation in the project:
	// what a list narrows the local resource index by.
	GrantScopes(ctx context.Context, params domain.AuthzCheckParams) (domain.AuthzGrantScopes, error)
}

// RemoteCatalogID stands in for the catalog of a Check a Remote answers: the
// remote side resolves its own active catalog. A list predicate built with it
// on the local database matches nothing, so a list the local grants would
// have to narrow fails closed.
const RemoteCatalogID = "remote"

// ErrRemoteList is the answer to a list a Remote cannot take: one without a
// project to ask the grants of.
var ErrRemoteList = errors.New("resolver: listing objects is not answered remotely")

type remoteKey struct{}

// WithRemote makes every Check made with ctx ask r its grant questions.
func WithRemote(ctx context.Context, r Remote) context.Context {
	return context.WithValue(ctx, remoteKey{}, r)
}

// RemoteFrom is the Remote WithRemote set on ctx.
func RemoteFrom(ctx context.Context) (Remote, bool) {
	r, ok := ctx.Value(remoteKey{}).(Remote)
	return r, ok && r != nil
}

// remoteStatements are stmts with the grant questions sent to remote. What
// is about the local database's own rows (a session's user) stays local.
type remoteStatements struct {
	service.AuthzResolverStatements
	remote Remote
}

func (s remoteStatements) ActiveSystemCatalogID(context.Context) (string, error) {
	return RemoteCatalogID, nil
}

func (s remoteStatements) CheckAuthz(ctx context.Context, params domain.AuthzCheckParams) (bool, bool, error) {
	params.CatalogID = ""
	return s.remote.CheckAuthz(ctx, params)
}

func (s remoteStatements) CheckAuthzProjects(ctx context.Context, params domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error) {
	params.CatalogID = ""
	return s.remote.CheckAuthzProjects(ctx, params, projectIDs)
}

func (s remoteStatements) CheckPlatformOperator(ctx context.Context, params domain.AuthzPlatformCheckParams) (bool, error) {
	params.CatalogID = ""
	return s.remote.CheckPlatformOperator(ctx, params)
}

func (s remoteStatements) HasAuthzProjectFoothold(ctx context.Context, projectID, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) (bool, error) {
	_, foothold, err := s.remote.CheckAuthz(ctx, domain.AuthzCheckParams{
		ProjectID: projectID, PrincipalHomeProjectID: homeProjectID,
		PrincipalType: principalType, PrincipalID: principalID,
		ObjectType: "project", Relation: domain.ProjectRoleViewer,
	})
	return foothold, err
}

// ListAuthzObjectIDs asks the Remote where the principal holds the relation,
// then lists the local resource index by that.
func (s remoteStatements) ListAuthzObjectIDs(ctx context.Context, params domain.AuthzListObjectsParams) ([]string, error) {
	if params.ProjectID == "" {
		return nil, ErrRemoteList
	}
	if params.Scopes == nil {
		params.CatalogID = ""
		scopes, err := s.remote.GrantScopes(ctx, params.AuthzCheckParams)
		if err != nil {
			return nil, err
		}
		params.Scopes = &scopes
	}
	return s.AuthzResolverStatements.ListAuthzObjectIDs(ctx, params)
}

// ListFilterScopes are the grant scopes a list filter narrows by when ctx
// asks a Remote (a cell): the local grant tables do not hold the
// principal's grants there. nil without a Remote: the filter joins the local
// grants as usual.
func ListFilterScopes(ctx context.Context, params domain.AuthzCheckParams) (*domain.AuthzGrantScopes, error) {
	r, ok := RemoteFrom(ctx)
	if !ok {
		return nil, nil
	}
	params.CatalogID = ""
	scopes, err := r.GrantScopes(ctx, params)
	if err != nil {
		return nil, err
	}
	return &scopes, nil
}

// statementsFor is stmts, or stmts asking ctx's Remote its grant questions.
func statementsFor(ctx context.Context, stmts service.AuthzResolverStatements) service.AuthzResolverStatements {
	if _, already := stmts.(remoteStatements); already {
		return stmts
	}
	if r, ok := RemoteFrom(ctx); ok {
		return remoteStatements{AuthzResolverStatements: stmts, remote: r}
	}
	return stmts
}
