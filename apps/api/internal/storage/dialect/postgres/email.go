package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/emailsettings"
)

const (
	emailSettingsQuery       = `SELECT project_id, id, created_at, definition FROM zitadel_nextgen.email_settings`
	createEmailSettingsStmt  = `INSERT INTO zitadel_nextgen.email_settings (project_id, id, definition) VALUES ($1, $2, $3) RETURNING created_at`
	getEmailSettingsStmt     = emailSettingsQuery + ` WHERE project_id = $1 AND id = $2`
	listEmailSettingsStmt    = emailSettingsQuery + ` WHERE project_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`
	devMessageColumns        = `project_id, id, user_id, template, sender, recipient, subject, text_body, html_body, code, link, created_at`
	createDevMessageStmt     = `INSERT INTO zitadel_nextgen.dev_inbox_messages (project_id, id, user_id, template, sender, recipient, subject, text_body, html_body, code, link) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING created_at`
	deleteExpiredDevMessages = `DELETE FROM zitadel_nextgen.dev_inbox_messages WHERE project_id = $1 AND created_at < $2`
	listDevMessagesStmt      = `SELECT ` + devMessageColumns + ` FROM zitadel_nextgen.dev_inbox_messages WHERE project_id = $1 AND created_at >= $2 ORDER BY created_at DESC, id DESC LIMIT $3`
)

type emailStatements struct{ statement }

func newEmailStatements(client queryExecutor) emailStatements {
	return emailStatements{statement{client: client}}
}

// CreateEmailSettings implements [service.EmailStatements].
func (s emailStatements) CreateEmailSettings(ctx context.Context, entity *domain.EmailSettings) error {
	if err := ensureManagedID(&entity.ID, domain.PrefixEmailSettings); err != nil {
		return err
	}
	definition, err := emailsettings.MarshalDefinition(entity)
	if err != nil {
		return err
	}
	if err := s.client.QueryRow(ctx, createEmailSettingsStmt, entity.ProjectID, entity.ID, definition).Scan(&entity.CreatedAt); err != nil {
		return wrapError(err)
	}
	entity.CreatedAt = entity.CreatedAt.UTC()
	return nil
}

// GetEmailSettings implements [service.EmailStatements].
func (s emailStatements) GetEmailSettings(ctx context.Context, projectID, id string) (*domain.EmailSettings, error) {
	rows, err := s.client.Query(ctx, getEmailSettingsStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	entity, err := pgx.CollectExactlyOneRow(rows, scanEmailSettings)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
}

// ListEmailSettings implements [service.EmailStatements].
func (s emailStatements) ListEmailSettings(ctx context.Context, projectID string, limit int) ([]*domain.EmailSettings, error) {
	rows, err := s.client.Query(ctx, listEmailSettingsStmt, projectID, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	items, err := pgx.CollectRows(rows, scanEmailSettings)
	if err != nil {
		return nil, wrapError(err)
	}
	return items, nil
}

func scanEmailSettings(row pgx.CollectableRow) (*domain.EmailSettings, error) {
	var (
		projectID, id string
		createdAt     time.Time
		definition    []byte
	)
	if err := row.Scan(&projectID, &id, &createdAt, &definition); err != nil {
		return nil, err
	}
	return emailsettings.ToDomain(projectID, id, createdAt, definition)
}

// CreateDevMessage implements [service.EmailStatements].
func (s emailStatements) CreateDevMessage(ctx context.Context, m *domain.DevMessage, expiredBefore time.Time) error {
	if err := ensureManagedID(&m.ID, domain.PrefixDevMessage); err != nil {
		return err
	}
	if _, err := s.client.Exec(ctx, deleteExpiredDevMessages, m.ProjectID, expiredBefore); err != nil {
		return wrapError(err)
	}
	if err := s.client.QueryRow(ctx, createDevMessageStmt, m.ProjectID, m.ID, m.UserID, m.Template, m.From, m.To,
		m.Subject, m.Text, m.HTML, m.Code, m.Link).Scan(&m.CreatedAt); err != nil {
		return wrapError(err)
	}
	m.CreatedAt = m.CreatedAt.UTC()
	return nil
}

// ListDevMessages implements [service.EmailStatements].
func (s emailStatements) ListDevMessages(ctx context.Context, projectID string, since time.Time, limit int) ([]*domain.DevMessage, error) {
	rows, err := s.client.Query(ctx, listDevMessagesStmt, projectID, since, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*domain.DevMessage, error) {
		var m domain.DevMessage
		if err := row.Scan(&m.ProjectID, &m.ID, &m.UserID, &m.Template, &m.From, &m.To, &m.Subject,
			&m.Text, &m.HTML, &m.Code, &m.Link, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.CreatedAt = m.CreatedAt.UTC()
		return &m, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return items, nil
}

const (
	setUserVerifiedEmailStmt = `INSERT INTO zitadel_nextgen.user_verified_emails (project_id, user_id, email) VALUES ($1, $2, $3)` +
		` ON CONFLICT (project_id, user_id) DO UPDATE SET email = EXCLUDED.email, verified_at = NOW()`
	getUserVerifiedEmailStmt = `SELECT email FROM zitadel_nextgen.user_verified_emails WHERE project_id = $1 AND user_id = $2`
)

// SetUserVerifiedEmail implements [service.EmailStatements].
func (s emailStatements) SetUserVerifiedEmail(ctx context.Context, projectID, userID, email string) error {
	_, err := s.client.Exec(ctx, setUserVerifiedEmailStmt, projectID, userID, email)
	return wrapError(err)
}

// GetUserVerifiedEmail implements [service.EmailStatements].
func (s emailStatements) GetUserVerifiedEmail(ctx context.Context, projectID, userID string) (string, error) {
	var email string
	err := s.client.QueryRow(ctx, getUserVerifiedEmailStmt, projectID, userID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return email, wrapError(err)
}

var _ service.EmailStatements = (*emailStatements)(nil)
