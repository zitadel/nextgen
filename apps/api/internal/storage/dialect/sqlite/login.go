package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/loginstore"
)

const (
	createLoginStmt = `INSERT INTO logins (project_id, id, slug, created_at) VALUES (?, ?, ?, ?)`

	// Also the whole of a revise, where the foreign key on
	// (project_id, login_id) reports an unknown login.
	createLoginRevisionStmt = `INSERT INTO login_revisions ` +
		`(project_id, id, login_id, body, created_by, created_by_type, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`

	// No FOR UPDATE; see lockPolicyStmt.
	lockLoginStmt = `SELECT id FROM logins WHERE project_id = ? AND id = ?`

	loginSelect = `SELECT l.project_id, l.id, l.slug, r.id, r.body, r.created_by, r.created_by_type, l.created_at, r.created_at
FROM logins l
JOIN login_revisions r
  ON r.project_id = l.project_id AND r.login_id = l.id`

	newestLoginRevision = ` AND NOT EXISTS (SELECT 1 FROM login_revisions AS newer` +
		` WHERE newer.project_id = r.project_id AND newer.login_id = r.login_id AND newer.created_at > r.created_at)`

	getLoginStmt         = loginSelect + ` WHERE l.project_id = ? AND l.slug = ?` + newestLoginRevision
	getLoginRevisionStmt = loginSelect + ` WHERE r.project_id = ? AND r.id = ?`
	listLoginsStmt       = loginSelect + ` WHERE l.project_id = ?` + newestLoginRevision + ` ORDER BY l.slug`
	listLoginRevisions   = loginSelect + ` WHERE r.project_id = ? AND r.login_id = ? ORDER BY r.created_at DESC, r.id DESC LIMIT ?`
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
	now := nowUnixNano()
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, createLoginStmt, entity.ProjectID, entity.ID, entity.Slug, now); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, createLoginRevisionStmt,
			entity.ProjectID, entity.RevisionID, entity.ID, string(body),
			entity.CreatedBy, loginstore.ActorType(entity.CreatedByType), now,
		); err != nil {
			return wrapError(err)
		}
		entity.CreatedAt, entity.UpdatedAt = timeFromUnixNano(now), timeFromUnixNano(now)
		return nil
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
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createLoginRevisionStmt,
		entity.ProjectID, revisionID, entity.ID, string(body),
		entity.CreatedBy, loginstore.ActorType(entity.CreatedByType), now,
	); err != nil {
		return loginstore.ReviseNotFound(wrapError(err))
	}
	entity.RevisionID = revisionID
	entity.UpdatedAt = timeFromUnixNano(now)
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
	defer rows.Close()
	entity, err := collectExactlyOneRow(rows, scanLogin)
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
	defer rows.Close()
	items, err := collectRows(rows, scanLogin)
	if err != nil {
		return nil, wrapError(err)
	}
	return items, nil
}

func scanLogin(rows *sql.Rows) (*domain.Login, error) {
	var (
		entity                   domain.Login
		body                     string
		actorType                *string
		createdNano, updatedNano int64
	)
	if err := rows.Scan(
		&entity.ProjectID,
		&entity.ID,
		&entity.Slug,
		&entity.RevisionID,
		&body,
		&entity.CreatedBy,
		&actorType,
		&createdNano,
		&updatedNano,
	); err != nil {
		return nil, err
	}
	decoded, err := loginstore.UnmarshalBody([]byte(body))
	if err != nil {
		return nil, err
	}
	entity.Body = decoded
	entity.CreatedByType = loginstore.ParseActorType(actorType)
	entity.CreatedAt, entity.UpdatedAt = timeFromUnixNano(createdNano), timeFromUnixNano(updatedNano)
	return &entity, nil
}

var _ service.LoginStatements = (*loginStatements)(nil)
