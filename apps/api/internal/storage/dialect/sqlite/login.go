package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	loginsTable     = "logins"
	createLoginStmt = `INSERT INTO ` + loginsTable + ` (project_id, slug, origins, flows, created_at) VALUES (?, ?, json(?), json(?), ?)`
	loginQuery      = `SELECT project_id, slug, origins, flows, created_at FROM ` + loginsTable
	getLoginStmt    = loginQuery + ` WHERE project_id = ? AND slug = ?`
	listLoginsStmt  = loginQuery + ` WHERE project_id = ? ORDER BY slug`

	// loginDeploymentSelect reads the primary deployments whose targets are
	// exactly the origins of a Login, with their releases. A condition on the
	// Login and the order follow it.
	loginDeploymentSelect = `SELECT d.project_id, d.id, d.release_id, d.origin_kind, d.metadata, d.deployed_at,` +
		` COALESCE((SELECT json_group_array(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = d.project_id AND t.deployment_id = d.id), '[]'), ` +
		releaseJoinedColumns +
		` FROM ` + deploymentsTable + ` d` +
		` JOIN releases r ON r.project_id = d.project_id AND r.id = d.release_id` +
		` JOIN ` + loginsTable + ` l ON l.project_id = d.project_id` +
		` WHERE d.project_id = ?1 AND d.origin_kind = 'primary'` +
		` AND COALESCE((SELECT json_group_array(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = d.project_id AND t.deployment_id = d.id), '[]') = l.origins AND `
	loginDeploymentNewest       = ` ORDER BY d.deployed_at DESC, d.id DESC LIMIT 1`
	loginDeploymentStmt         = loginDeploymentSelect + `l.slug = ?2` + loginDeploymentNewest
	loginDeploymentOfOriginStmt = loginDeploymentSelect + `EXISTS (SELECT 1 FROM json_each(l.origins) WHERE value = ?2)` + loginDeploymentNewest
)

type loginStatements struct{ statement }

func newLoginStatements(client queryExecutor) loginStatements {
	return loginStatements{client: client}
}

// CreateLogin implements [service.LoginStatements].
func (ls loginStatements) CreateLogin(ctx context.Context, entity *domain.Login) error {
	origins, err := encodeJSON(entity.Origins)
	if err != nil {
		return err
	}
	flows, err := encodeJSON(entity.Flows)
	if err != nil {
		return err
	}
	_, err = ls.client.Exec(ctx, createLoginStmt, entity.ProjectID, entity.Slug, origins, flows, entity.CreatedAt.UnixNano())
	return wrapError(err)
}

// GetLogin implements [service.LoginStatements].
func (ls loginStatements) GetLogin(ctx context.Context, projectID, slug string) (*domain.Login, error) {
	rows, err := ls.client.Query(ctx, getLoginStmt, projectID, slug)
	if err != nil {
		return nil, wrapError(err)
	}
	entity, err := collectExactlyOneRow(rows, scanLogin)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
}

// ListLogins implements [service.LoginStatements].
func (ls loginStatements) ListLogins(ctx context.Context, projectID string) ([]*domain.Login, error) {
	rows, err := ls.client.Query(ctx, listLoginsStmt, projectID)
	if err != nil {
		return nil, wrapError(err)
	}
	entities, err := collectRows(rows, scanLogin)
	if err != nil {
		return nil, wrapError(err)
	}
	return entities, nil
}

// GetLoginDeployment implements [service.LoginStatements].
func (ls loginStatements) GetLoginDeployment(ctx context.Context, projectID, slug string) (*domain.Deployment, *domain.Release, error) {
	return newDeploymentStatements(ls.client).getOneWithRelease(ctx, loginDeploymentStmt, projectID, slug)
}

// GetLoginDeploymentOfOrigin implements [service.LoginStatements].
func (ls loginStatements) GetLoginDeploymentOfOrigin(ctx context.Context, projectID, origin string) (*domain.Deployment, *domain.Release, error) {
	return newDeploymentStatements(ls.client).getOneWithRelease(ctx, loginDeploymentOfOriginStmt, projectID, origin)
}

func scanLogin(rows *sql.Rows) (*domain.Login, error) {
	var (
		entity         domain.Login
		origins, flows string
		createdNano    int64
	)
	if err := rows.Scan(&entity.ProjectID, &entity.Slug, &origins, &flows, &createdNano); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(origins), &entity.Origins); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(flows), &entity.Flows); err != nil {
		return nil, err
	}
	entity.CreatedAt = timeFromUnixNano(createdNano)
	return &entity, nil
}

var _ service.LoginStatements = (*loginStatements)(nil)
