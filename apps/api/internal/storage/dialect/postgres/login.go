package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/loginstore"
)

const (
	createLoginStmt = `INSERT INTO zitadel_nextgen.logins ` +
		`(project_id, id, slug) VALUES ($1, $2, $3) RETURNING created_at`

	// The first revision takes the column default now(), the login row's
	// transaction timestamp, so a login nobody revised has CreatedAt ==
	// UpdatedAt.
	createLoginRevisionStmt = `INSERT INTO zitadel_nextgen.login_revisions ` +
		`(project_id, id, login_id, body, created_by, created_by_type) VALUES ($1, $2, $3, $4, $5, $6) RETURNING created_at`

	// clock_timestamp() rather than now(); see revisePolicyStmt.
	reviseLoginStmt = `INSERT INTO zitadel_nextgen.login_revisions ` +
		`(project_id, id, login_id, body, created_by, created_by_type, created_at)` +
		` VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp()) RETURNING created_at`

	lockLoginStmt = `SELECT id FROM zitadel_nextgen.logins WHERE project_id = $1 AND id = $2 FOR UPDATE`

	loginSelect = `SELECT l.project_id, l.id, l.slug, r.id, r.body, r.created_by, r.created_by_type, l.created_at, r.created_at
FROM zitadel_nextgen.logins l
JOIN zitadel_nextgen.login_revisions r
  ON r.project_id = l.project_id AND r.login_id = l.id`

	newestLoginRevision = ` AND NOT EXISTS (SELECT 1 FROM zitadel_nextgen.login_revisions newer` +
		` WHERE newer.project_id = r.project_id AND newer.login_id = r.login_id AND newer.created_at > r.created_at)`

	getLoginStmt         = loginSelect + ` WHERE l.project_id = $1 AND l.slug = $2` + newestLoginRevision
	getLoginRevisionStmt = loginSelect + ` WHERE r.project_id = $1 AND r.id = $2`
	listLoginsStmt       = loginSelect + ` WHERE l.project_id = $1` + newestLoginRevision + ` ORDER BY l.slug`
	listLoginRevisions   = loginSelect + ` WHERE r.project_id = $1 AND r.login_id = $2 ORDER BY r.created_at DESC, r.id DESC LIMIT $3`
)

type loginStatements struct{ statement }

func newLoginStatements(client queryExecutor) loginStatements {
	return loginStatements{statement: statement{client: client}}
}

// CreateLogin implements [service.LoginStatements].
func (s loginStatements) CreateLogin(ctx context.Context, entity *domain.Login) error {
	if err := ensureManagedID(&entity.ID, domain.PrefixLogin); err != nil {
		return err
	}
	if err := ensureManagedID(&entity.RevisionID, domain.PrefixLoginRevision); err != nil {
		return err
	}
	body, err := loginstore.MarshalBody(entity.Body)
	if err != nil {
		return err
	}
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, createLoginStmt, entity.ProjectID, entity.ID, entity.Slug).Scan(&entity.CreatedAt); err != nil {
			return wrapError(err)
		}
		return wrapError(tx.QueryRow(ctx, createLoginRevisionStmt,
			entity.ProjectID, entity.RevisionID, entity.ID, body, entity.CreatedBy, loginstore.ActorType(entity.CreatedByType),
		).Scan(&entity.UpdatedAt))
	})
}

// ReviseLogin implements [service.LoginStatements].
func (s loginStatements) ReviseLogin(ctx context.Context, entity *domain.Login) error {
	revisionID, err := managedIDs.New(string(domain.PrefixLoginRevision))
	if err != nil {
		return err
	}
	body, err := loginstore.MarshalBody(entity.Body)
	if err != nil {
		return err
	}
	if err := s.client.QueryRow(ctx, reviseLoginStmt,
		entity.ProjectID, revisionID, entity.ID, body, entity.CreatedBy, loginstore.ActorType(entity.CreatedByType),
	).Scan(&entity.UpdatedAt); err != nil {
		return loginstore.ReviseNotFound(wrapError(err))
	}
	entity.RevisionID = revisionID
	return nil
}

// LockLogin implements [service.LoginStatements].
func (s loginStatements) LockLogin(ctx context.Context, projectID, id string) error {
	var locked string
	return wrapError(s.client.QueryRow(ctx, lockLoginStmt, projectID, id).Scan(&locked))
}

// GetLogin implements [service.LoginStatements].
func (s loginStatements) GetLogin(ctx context.Context, projectID, slug string) (*domain.Login, error) {
	return s.one(ctx, getLoginStmt, projectID, slug)
}

// GetLoginRevision implements [service.LoginStatements].
func (s loginStatements) GetLoginRevision(ctx context.Context, projectID, revisionID string) (*domain.Login, error) {
	return s.one(ctx, getLoginRevisionStmt, projectID, revisionID)
}

// ListLogins implements [service.LoginStatements].
func (s loginStatements) ListLogins(ctx context.Context, projectID string) ([]*domain.Login, error) {
	return s.many(ctx, listLoginsStmt, projectID)
}

// ListLoginRevisions implements [service.LoginStatements].
func (s loginStatements) ListLoginRevisions(ctx context.Context, projectID, loginID string, limit uint32) ([]*domain.Login, error) {
	return s.many(ctx, listLoginRevisions, projectID, loginID, int64(limit))
}

func (s loginStatements) one(ctx context.Context, query string, args ...any) (*domain.Login, error) {
	rows, err := s.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	entity, err := pgx.CollectExactlyOneRow(rows, scanLogin)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
}

func (s loginStatements) many(ctx context.Context, query string, args ...any) ([]*domain.Login, error) {
	rows, err := s.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	items, err := pgx.CollectRows(rows, scanLogin)
	if err != nil {
		return nil, wrapError(err)
	}
	return items, nil
}

func scanLogin(row pgx.CollectableRow) (*domain.Login, error) {
	var (
		entity    domain.Login
		body      []byte
		actorType *string
	)
	if err := row.Scan(
		&entity.ProjectID,
		&entity.ID,
		&entity.Slug,
		&entity.RevisionID,
		&body,
		&entity.CreatedBy,
		&actorType,
		&entity.CreatedAt,
		&entity.UpdatedAt,
	); err != nil {
		return nil, err
	}
	decoded, err := loginstore.UnmarshalBody(body)
	if err != nil {
		return nil, err
	}
	entity.Body = decoded
	entity.CreatedByType = loginstore.ParseActorType(actorType)
	return &entity, nil
}

var _ service.LoginStatements = (*loginStatements)(nil)
