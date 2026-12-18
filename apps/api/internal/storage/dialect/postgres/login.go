package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	loginsTable      = "zitadel_nextgen.logins"
	createLoginStmt  = `INSERT INTO ` + loginsTable + ` (project_id, slug, name, created_at) VALUES ($1, $2, $3, $4)`
	setLoginNameStmt = `UPDATE ` + loginsTable + ` SET name = $1 WHERE project_id = $2 AND slug = $3`
	loginQuery       = `SELECT project_id, slug, name, created_at FROM ` + loginsTable
	getLoginStmt     = loginQuery + ` WHERE project_id = $1 AND slug = $2`
	listLoginsStmt   = loginQuery + ` WHERE project_id = $1 ORDER BY slug`

	loginVersionsTable      = "zitadel_nextgen.login_versions"
	createLoginVersionStmt  = `INSERT INTO ` + loginVersionsTable + ` (project_id, id, login, release_id, deployment_id, created_at) VALUES ($1, $2, $3, $4, $5, $6)`
	loginVersionQuery       = `SELECT project_id, id, login, release_id, deployment_id, created_at FROM ` + loginVersionsTable
	getLiveLoginVersionStmt = loginVersionQuery + ` WHERE project_id = $1 AND login = $2 ORDER BY created_at DESC, id DESC LIMIT 1`
	getLoginVersionStmt     = loginVersionQuery + ` WHERE project_id = $1 AND login = $2 AND id = $3`

	applicationLoginsTable  = "zitadel_nextgen.application_logins"
	setApplicationLoginStmt = `INSERT INTO ` + applicationLoginsTable + ` (project_id, application_id, login, origins) VALUES ($1, $2, $3, $4)` +
		` ON CONFLICT (project_id, application_id) DO UPDATE SET login = excluded.login, origins = excluded.origins`
	applicationLoginQuery = `SELECT s.project_id, s.application_id, a.slug, s.login, s.origins FROM ` + applicationLoginsTable + ` s` +
		` JOIN zitadel_nextgen.applications a ON a.project_id = s.project_id AND a.id = s.application_id`
	getApplicationLoginStmt         = applicationLoginQuery + ` WHERE s.project_id = $1 AND s.application_id = $2`
	getApplicationLoginOfOriginStmt = applicationLoginQuery + ` WHERE s.project_id = $1 AND s.origins @> to_jsonb($2::text)`
	listApplicationLoginsStmt       = applicationLoginQuery + ` WHERE s.project_id = $1 ORDER BY a.slug`
)

type loginStatements struct{ statement }

func newLoginStatements(client queryExecutor) loginStatements {
	return loginStatements{client: client}
}

// CreateLogin implements [service.LoginStatements].
func (ls loginStatements) CreateLogin(ctx context.Context, entity *domain.Login) error {
	_, err := ls.client.Exec(ctx, createLoginStmt, entity.ProjectID, entity.Slug, entity.Name, entity.CreatedAt)
	return wrapError(err)
}

// SetLoginName implements [service.LoginStatements].
func (ls loginStatements) SetLoginName(ctx context.Context, projectID, slug, name string) error {
	_, err := ls.client.Exec(ctx, setLoginNameStmt, name, projectID, slug)
	return wrapError(err)
}

// GetLogin implements [service.LoginStatements].
func (ls loginStatements) GetLogin(ctx context.Context, projectID, slug string) (*domain.Login, error) {
	return queryOne(ctx, ls.client, scanLogin, getLoginStmt, projectID, slug)
}

// ListLogins implements [service.LoginStatements].
func (ls loginStatements) ListLogins(ctx context.Context, projectID string) ([]*domain.Login, error) {
	return queryAll(ctx, ls.client, scanLogin, listLoginsStmt, projectID)
}

// CreateLoginVersion implements [service.LoginStatements].
func (ls loginStatements) CreateLoginVersion(ctx context.Context, entity *domain.LoginVersion) error {
	if err := ensureManagedID(&entity.ID, domain.PrefixLoginVersion); err != nil {
		return err
	}
	_, err := ls.client.Exec(ctx, createLoginVersionStmt,
		entity.ProjectID, entity.ID, entity.Login, entity.ReleaseID, entity.DeploymentID, entity.CreatedAt)
	return wrapError(err)
}

// GetLiveLoginVersion implements [service.LoginStatements].
func (ls loginStatements) GetLiveLoginVersion(ctx context.Context, projectID, login string) (*domain.LoginVersion, error) {
	return queryOne(ctx, ls.client, scanLoginVersion, getLiveLoginVersionStmt, projectID, login)
}

// GetLoginVersion implements [service.LoginStatements].
func (ls loginStatements) GetLoginVersion(ctx context.Context, projectID, login, id string) (*domain.LoginVersion, error) {
	return queryOne(ctx, ls.client, scanLoginVersion, getLoginVersionStmt, projectID, login, id)
}

// SetApplicationLogin implements [service.LoginStatements].
func (ls loginStatements) SetApplicationLogin(ctx context.Context, entity *domain.ApplicationLogin) error {
	origins, err := json.Marshal(entity.Origins)
	if err != nil {
		return err
	}
	_, err = ls.client.Exec(ctx, setApplicationLoginStmt, entity.ProjectID, entity.ApplicationID, entity.Login, origins)
	return wrapError(err)
}

// GetApplicationLogin implements [service.LoginStatements].
func (ls loginStatements) GetApplicationLogin(ctx context.Context, projectID, applicationID string) (*domain.ApplicationLogin, error) {
	return queryOne(ctx, ls.client, scanApplicationLogin, getApplicationLoginStmt, projectID, applicationID)
}

// GetApplicationLoginOfOrigin implements [service.LoginStatements].
func (ls loginStatements) GetApplicationLoginOfOrigin(ctx context.Context, projectID, origin string) (*domain.ApplicationLogin, error) {
	return queryOne(ctx, ls.client, scanApplicationLogin, getApplicationLoginOfOriginStmt, projectID, origin)
}

// ListApplicationLogins implements [service.LoginStatements].
func (ls loginStatements) ListApplicationLogins(ctx context.Context, projectID string) ([]*domain.ApplicationLogin, error) {
	return queryAll(ctx, ls.client, scanApplicationLogin, listApplicationLoginsStmt, projectID)
}

func queryOne[T any](ctx context.Context, client queryExecutor, scan pgx.RowToFunc[*T], stmt string, args ...any) (*T, error) {
	rows, err := client.Query(ctx, stmt, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	entity, err := pgx.CollectExactlyOneRow(rows, scan)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
}

func queryAll[T any](ctx context.Context, client queryExecutor, scan pgx.RowToFunc[*T], stmt string, args ...any) ([]*T, error) {
	rows, err := client.Query(ctx, stmt, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	entities, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, wrapError(err)
	}
	return entities, nil
}

func scanLogin(row pgx.CollectableRow) (*domain.Login, error) {
	var (
		entity domain.Login
	)
	if err := row.Scan(&entity.ProjectID, &entity.Slug, &entity.Name, &entity.CreatedAt); err != nil {
		return nil, err
	}
	return &entity, nil
}

func scanLoginVersion(row pgx.CollectableRow) (*domain.LoginVersion, error) {
	var entity domain.LoginVersion
	if err := row.Scan(&entity.ProjectID, &entity.ID, &entity.Login, &entity.ReleaseID, &entity.DeploymentID, &entity.CreatedAt); err != nil {
		return nil, err
	}
	return &entity, nil
}

func scanApplicationLogin(row pgx.CollectableRow) (*domain.ApplicationLogin, error) {
	var (
		entity  domain.ApplicationLogin
		origins []byte
	)
	if err := row.Scan(&entity.ProjectID, &entity.ApplicationID, &entity.Slug, &entity.Login, &origins); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(origins, &entity.Origins); err != nil {
		return nil, err
	}
	return &entity, nil
}

var _ service.LoginStatements = (*loginStatements)(nil)
