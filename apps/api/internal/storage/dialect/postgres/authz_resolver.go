package postgres

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/singleflight"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
)

func postgresAuthzEnv() authz.Env {
	return authz.Env{
		Schema: "zitadel_nextgen.",
		Now:    func(w authz.ArgWriter) { w.WriteString("now()") },
		TextArg: func(w authz.ArgWriter, v string) {
			w.WriteArg(v)
			w.WriteString("::TEXT")
		},
	}
}

type authzResolverStatements struct{ statement }

func newAuthzResolverStatements(client queryExecutor) authzResolverStatements {
	return authzResolverStatements{statement: statement{client: client}}
}

// ActiveSystemCatalogID implements [service.AuthzResolverStatements].
func (s authzResolverStatements) ActiveSystemCatalogID(ctx context.Context) (string, error) {
	var c statementCompiler
	authz.WriteActiveSystemCatalogID(&c, postgresAuthzEnv())
	var id string
	err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", database.NewNoRowFoundError(nil)
		}
		return "", wrapError(err)
	}
	return id, nil
}

// HasAuthzProjectFoothold implements [service.AuthzResolverStatements].
func (s authzResolverStatements) HasAuthzProjectFoothold(ctx context.Context, projectID, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) (bool, error) {
	var c statementCompiler
	env := s.envFor(ctx, principalType, domain.AuthzHomeProjectID(homeProjectID, projectID), principalID)
	authz.WriteHasAuthzProjectFoothold(&c, env, projectID, homeProjectID, principalType, principalID)
	return s.checkFollowerRead(ctx, &c, principalID, projectID)
}

// catalogIndexes holds the catalogs checks have asked for, by id, each for
// catalogIndexTTL. Migrations change the system catalog in place without a
// new id or version, so an entry is read again after the TTL: a process that
// outlives a migration (an older deployment still serving) picks up the new
// rules within that time, and a read torn by a migration running alongside
// it is dropped as well.
var (
	catalogIndexes    sync.Map // catalog id -> catalogIndexEntry
	catalogIndexLoads singleflight.Group
	catalogIndexTTL   = time.Minute
	catalogIndexNow   = time.Now
)

type catalogIndexEntry struct {
	idx    *authz.CatalogIndex
	loaded time.Time
}

// catalogIndex returns the index of catalogID, reading the catalog when it
// has none younger than catalogIndexTTL. It returns nil when it cannot; the
// check then joins the catalog tables itself, as before. Inside a
// transaction it only uses a cached index: what the transaction sees of the
// catalog may never commit.
func (s authzResolverStatements) catalogIndex(ctx context.Context, catalogID string) *authz.CatalogIndex {
	if catalogID == "" {
		return nil
	}
	if e, ok := catalogIndexes.Load(catalogID); ok && catalogIndexNow().Sub(e.(catalogIndexEntry).loaded) < catalogIndexTTL {
		return e.(catalogIndexEntry).idx
	}
	if _, inTx := untraced(s.client).(pgx.Tx); inTx {
		return nil
	}
	idx, _, _ := catalogIndexLoads.Do(catalogID, func() (any, error) {
		catalog, err := newAuthzCatalogStatements(s.client).GetAuthzCatalog(ctx, catalogID)
		if err != nil {
			return (*authz.CatalogIndex)(nil), nil
		}
		idx := authz.NewCatalogIndex(catalog)
		catalogIndexes.Store(catalogID, catalogIndexEntry{idx: idx, loaded: catalogIndexNow()})
		return idx, nil
	})
	return idx.(*authz.CatalogIndex)
}

// CheckAuthz implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckAuthz(ctx context.Context, params domain.AuthzCheckParams) (bool, bool, error) {
	var c statementCompiler
	env := s.envFor(ctx, params.PrincipalType, params.HomeProjectID(), params.PrincipalID)
	env.Catalog = s.catalogIndex(ctx, params.CatalogID)
	authz.WriteCheckAuthz(&c, env, params)
	var allowed, foothold bool
	// A grant from the last seconds may be missing from a follower read:
	// only an allow it finds is taken, a deny is asked again current, or,
	// when the caller allows a stale deny (domain.WithStaleDeny), reported
	// as one for the caller to ask again once its other paths denied too.
	if followerRead(s.client, params.PrincipalID, params.ProjectID) {
		err := s.client.QueryRow(ctx, asOfFollowerRead(c.String()), c.args...).Scan(&allowed, &foothold)
		if err != nil {
			return false, false, wrapError(err)
		}
		if allowed {
			return allowed, foothold, nil
		}
		if stale := domain.StaleDenyFrom(ctx); stale != nil {
			*stale = true
			return false, foothold, nil
		}
	}
	err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&allowed, &foothold)
	if err != nil {
		return false, false, wrapError(err)
	}
	return allowed, foothold, nil
}

// CheckAuthzProjects implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckAuthzProjects(ctx context.Context, params domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error) {
	results := make([]domain.AuthzCheckResult, len(projectIDs))
	if len(projectIDs) == 0 {
		return results, nil
	}
	var c statementCompiler
	authz.WriteCheckAuthzProjects(&c, s.envFor(ctx, params.PrincipalType, params.HomeProjectID(), params.PrincipalID), params, projectIDs)
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var arm int
		var result domain.AuthzCheckResult
		if err := rows.Scan(&arm, &result.Allowed, &result.Foothold); err != nil {
			return nil, wrapError(err)
		}
		results[arm] = result
	}
	return results, wrapError(rows.Err())
}

// CheckPlatformOperator implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckPlatformOperator(ctx context.Context, params domain.AuthzPlatformCheckParams) (bool, error) {
	var c statementCompiler
	authz.WriteCheckPlatformOperator(&c, s.envFor(ctx, domain.AuthzPrincipalTypeUser, params.PlatformProjectID, params.UserID), params)
	return s.checkFollowerRead(ctx, &c, params.UserID, params.PlatformProjectID)
}

// CheckSessionUser implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckSessionUser(ctx context.Context, params domain.AuthzSessionUserParams) (bool, error) {
	var c statementCompiler
	authz.WriteCheckSessionUser(&c, s.envFor(ctx, domain.AuthzPrincipalTypeUser, params.ProjectID, params.UserID), params)
	return s.checkFollowerRead(ctx, &c, params.UserID, params.SessionID)
}

// ListAuthzObjectIDs implements [service.AuthzResolverStatements].
func (s authzResolverStatements) ListAuthzObjectIDs(ctx context.Context, params domain.AuthzListObjectsParams) ([]string, error) {
	var c statementCompiler
	authz.WriteListAuthzObjectIDs(&c, s.envFor(ctx, params.PrincipalType, params.HomeProjectID(), params.PrincipalID), params)
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	ids, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var id string
		return id, row.Scan(&id)
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return ids, nil
}

// checkFollowerRead runs a check that answers one boolean. When the rows it
// reads are homed in another region it asks the nearest replica first
// (CockroachDB POC, [followerRead]); a grant from the last seconds may be
// missing there, so only a true is taken, a false is asked again current.
func (s authzResolverStatements) checkFollowerRead(ctx context.Context, c *statementCompiler, homedWith ...string) (bool, error) {
	var ok bool
	if followerRead(s.client, homedWith...) {
		if err := s.client.QueryRow(ctx, asOfFollowerRead(c.String()), c.args...).Scan(&ok); err != nil {
			return false, wrapError(err)
		}
		if ok {
			return true, nil
		}
	}
	if err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&ok); err != nil {
		return false, wrapError(err)
	}
	return ok, nil
}

// envFor returns the statement env for a check of a principal homed in
// projectID. When the principal is a user homed in another region
// (CockroachDB POC) and ctx carries a request's memo
// (domain.PrincipalStatusMemo), the user's status is read once, from the
// local copy first, and the checks of the request skip that read: every
// statement would otherwise read the row in its home region, or its stale
// copy and then the home region on a deny, once or twice each. Inside a
// transaction, in the home region, or without a memo, each statement reads
// the status itself, as before. A failed status read leaves that to the
// statement too.
func (s authzResolverStatements) envFor(ctx context.Context, principalType domain.AuthzPrincipalType, projectID, userID string) authz.Env {
	env := postgresAuthzEnv()
	if principalType != domain.AuthzPrincipalTypeUser || projectID == "" || userID == "" {
		return env
	}
	memo := domain.PrincipalStatusMemoFrom(ctx)
	if memo == nil || !followerRead(s.client, projectID) {
		return env
	}
	active, known := memo.Lookup(projectID, userID)
	if !known {
		var c statementCompiler
		authz.WriteUserActive(&c, env, projectID, userID)
		// The users row has a non-voting copy in every region (zone
		// override, cockroachFollowerReadTables): an active status from the
		// copy, at most about 4 s old, is taken; anything else is asked
		// again current, as the checks do with a deny.
		err := s.client.QueryRow(ctx, asOfFollowerRead(c.String()), c.args...).Scan(&active)
		if err != nil || !active {
			if err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&active); err != nil {
				return env
			}
		}
		memo.Store(projectID, userID, active)
	}
	if active {
		env.ActiveUser = &authz.ActiveUser{ProjectID: projectID, UserID: userID}
	}
	return env
}

// memoAuthzEnv is postgresAuthzEnv with the user's status taken from the
// request's memo when a check of this request already read it (envFor); it
// reads nothing itself. List and search statements use it, so that after
// their access check they read only the authorization tables.
func memoAuthzEnv(ctx context.Context, principalType domain.AuthzPrincipalType, projectID, userID string) authz.Env {
	env := postgresAuthzEnv()
	if principalType != domain.AuthzPrincipalTypeUser || projectID == "" || userID == "" {
		return env
	}
	if memo := domain.PrincipalStatusMemoFrom(ctx); memo != nil {
		if active, known := memo.Lookup(projectID, userID); known && active {
			env.ActiveUser = &authz.ActiveUser{ProjectID: projectID, UserID: userID}
		}
	}
	return env
}

var _ service.AuthzResolverStatements = (*authzResolverStatements)(nil)
