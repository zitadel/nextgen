package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
)

func sqliteAuthzEnv() authz.Env {
	return authz.Env{
		Now: func(w authz.ArgWriter) { w.WriteArg(nowUnixNano()) },
	}
}

type authzResolverStatements struct{ statement }

func newAuthzResolverStatements(client queryExecutor) authzResolverStatements {
	return authzResolverStatements{client: client}
}

// ActiveSystemCatalogID implements [service.AuthzResolverStatements].
func (s authzResolverStatements) ActiveSystemCatalogID(ctx context.Context) (string, error) {
	var c statementCompiler
	authz.WriteActiveSystemCatalogID(&c, sqliteAuthzEnv())
	var id string
	err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", database.NewNoRowFoundError(nil)
		}
		return "", wrapError(err)
	}
	return id, nil
}

// HasAuthzProjectFoothold implements [service.AuthzResolverStatements].
func (s authzResolverStatements) HasAuthzProjectFoothold(ctx context.Context, projectID, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) (bool, error) {
	var c statementCompiler
	authz.WriteHasAuthzProjectFoothold(&c, sqliteAuthzEnv(), projectID, homeProjectID, principalType, principalID)
	var ok bool
	err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&ok)
	if err != nil {
		return false, wrapError(err)
	}
	return ok, nil
}

// CheckAuthz implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckAuthz(ctx context.Context, params domain.AuthzCheckParams) (bool, bool, bool, error) {
	var c statementCompiler
	authz.WriteCheckAuthz(&c, sqliteAuthzEnv(), params)
	var allowed, foothold, platformAdmin bool
	err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&allowed, &foothold, &platformAdmin)
	if err != nil {
		return false, false, false, wrapError(err)
	}
	return allowed, foothold, platformAdmin, nil
}

// CheckAuthzProjects implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckAuthzProjects(ctx context.Context, params domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error) {
	results := make([]domain.AuthzCheckResult, len(projectIDs))
	if len(projectIDs) == 0 {
		return results, nil
	}
	var c statementCompiler
	authz.WriteCheckAuthzProjects(&c, sqliteAuthzEnv(), params, projectIDs)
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

// CheckPlatformAdmin implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckPlatformAdmin(ctx context.Context, params domain.AuthzPlatformCheckParams) (bool, error) {
	var c statementCompiler
	authz.WriteCheckPlatformAdmin(&c, sqliteAuthzEnv(), params)
	var ok bool
	err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&ok)
	if err != nil {
		return false, wrapError(err)
	}
	return ok, nil
}

// CheckSessionUser implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckSessionUser(ctx context.Context, params domain.AuthzSessionUserParams) (bool, error) {
	var c statementCompiler
	authz.WriteCheckSessionUser(&c, sqliteAuthzEnv(), params)
	var ok bool
	err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&ok)
	if err != nil {
		return false, wrapError(err)
	}
	return ok, nil
}

// ListAuthzObjectIDs implements [service.AuthzResolverStatements].
func (s authzResolverStatements) ListAuthzObjectIDs(ctx context.Context, params domain.AuthzListObjectsParams) ([]string, error) {
	var c statementCompiler
	authz.WriteListAuthzObjectIDs(&c, sqliteAuthzEnv(), params)
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	ids, err := collectRows(rows, func(row *sql.Rows) (string, error) {
		var id string
		return id, row.Scan(&id)
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return ids, nil
}

var _ service.AuthzResolverStatements = (*authzResolverStatements)(nil)

// CheckAuthzGrants implements [service.AuthzResolverStatements].
func (s authzResolverStatements) CheckAuthzGrants(ctx context.Context, params domain.AuthzCheckParams) (domain.AuthzGrantPath, error) {
	grants := params.CheckGrants(params.GrantSet().Live(time.Now()))
	if len(grants) == 0 {
		return "", nil
	}
	var c statementCompiler
	authz.WriteCheckAuthzGrants(&c, sqliteAuthzEnv(), params, grants)
	var rank sql.NullInt64
	if err := s.client.QueryRow(ctx, c.String(), c.args...).Scan(&rank); err != nil {
		return "", wrapError(err)
	}
	if !rank.Valid {
		return "", nil
	}
	return domain.AuthzGrantPathOfRank(int(rank.Int64)), nil
}

// GetAuthzGrantSet implements [service.AuthzResolverStatements].
func (s authzResolverStatements) GetAuthzGrantSet(ctx context.Context, params domain.AuthzGrantSetParams) (*domain.AuthzGrantSet, error) {
	var c statementCompiler
	authz.WriteAuthzGrantSet(&c, sqliteAuthzEnv(), params)
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	set := &domain.AuthzGrantSet{ProjectID: params.ProjectID, Grants: []domain.AuthzGrant{}}
	for rows.Next() {
		var (
			grant       domain.AuthzGrant
			path        string
			scope       string
			expiresNano sql.NullInt64
		)
		if err := rows.Scan(&grant.Relation, &path, &expiresNano, &scope, &grant.ScopeID); err != nil {
			return nil, wrapError(err)
		}
		if domain.AuthzGrantPath(path) == authz.GrantSetActiveRow {
			set.Active = true
			continue
		}
		grant.Path = domain.AuthzGrantPath(path)
		if kind := domain.AuthzScopeKind(scope); kind != domain.AuthzScopeKindProject {
			grant.ScopeKind = kind
		} else {
			grant.ScopeID = ""
		}
		if expiresNano.Valid {
			t := timeFromUnixNano(expiresNano.Int64)
			grant.ExpiresAt = &t
		}
		set.Grants = append(set.Grants, grant)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return set, nil
}
