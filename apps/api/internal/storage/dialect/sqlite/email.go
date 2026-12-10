package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/emailsettings"
)

const (
	emailSettingsQuery       = `SELECT project_id, id, created_at, definition FROM email_settings`
	createEmailSettingsStmt  = `INSERT INTO email_settings (project_id, id, definition, created_at) VALUES (?, ?, ?, ?)`
	getEmailSettingsStmt     = emailSettingsQuery + ` WHERE project_id = ? AND id = ?`
	listEmailSettingsStmt    = emailSettingsQuery + ` WHERE project_id = ? ORDER BY created_at DESC, id DESC LIMIT ?`
	devMessageColumns        = `project_id, id, user_id, template, sender, recipient, subject, text_body, html_body, code, link, created_at`
	createDevMessageStmt     = `INSERT INTO dev_inbox_messages (` + devMessageColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	deleteExpiredDevMessages = `DELETE FROM dev_inbox_messages WHERE project_id = ? AND created_at < ?`
	listDevMessagesStmt      = `SELECT ` + devMessageColumns + ` FROM dev_inbox_messages WHERE project_id = ? AND created_at >= ? ORDER BY created_at DESC, id DESC LIMIT ?`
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
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createEmailSettingsStmt, entity.ProjectID, entity.ID, string(definition), now); err != nil {
		return wrapError(err)
	}
	entity.CreatedAt = timeFromUnixNano(now)
	return nil
}

// GetEmailSettings implements [service.EmailStatements].
func (s emailStatements) GetEmailSettings(ctx context.Context, projectID, id string) (*domain.EmailSettings, error) {
	rows, err := s.client.Query(ctx, getEmailSettingsStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	entity, err := collectExactlyOneRow(rows, scanEmailSettings)
	return entity, wrapError(err)
}

// ListEmailSettings implements [service.EmailStatements].
func (s emailStatements) ListEmailSettings(ctx context.Context, projectID string, limit int) ([]*domain.EmailSettings, error) {
	rows, err := s.client.Query(ctx, listEmailSettingsStmt, projectID, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	items, err := collectRows(rows, scanEmailSettings)
	return items, wrapError(err)
}

func scanEmailSettings(rows *sql.Rows) (*domain.EmailSettings, error) {
	var (
		projectID, id, definition string
		createdAt                 int64
	)
	if err := rows.Scan(&projectID, &id, &createdAt, &definition); err != nil {
		return nil, err
	}
	return emailsettings.ToDomain(projectID, id, timeFromUnixNano(createdAt), []byte(definition))
}

// CreateDevMessage implements [service.EmailStatements].
func (s emailStatements) CreateDevMessage(ctx context.Context, m *domain.DevMessage, expiredBefore time.Time) error {
	if err := ensureManagedID(&m.ID, domain.PrefixDevMessage); err != nil {
		return err
	}
	if _, err := s.client.Exec(ctx, deleteExpiredDevMessages, m.ProjectID, expiredBefore.UnixNano()); err != nil {
		return wrapError(err)
	}
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createDevMessageStmt, m.ProjectID, m.ID, m.UserID, m.Template, m.From, m.To,
		m.Subject, m.Text, m.HTML, m.Code, m.Link, now); err != nil {
		return wrapError(err)
	}
	m.CreatedAt = timeFromUnixNano(now)
	return nil
}

// ListDevMessages implements [service.EmailStatements].
func (s emailStatements) ListDevMessages(ctx context.Context, projectID string, since time.Time, limit int) ([]*domain.DevMessage, error) {
	rows, err := s.client.Query(ctx, listDevMessagesStmt, projectID, since.UnixNano(), limit)
	if err != nil {
		return nil, wrapError(err)
	}
	items, err := collectRows(rows, func(rows *sql.Rows) (*domain.DevMessage, error) {
		var (
			m         domain.DevMessage
			createdAt int64
		)
		if err := rows.Scan(&m.ProjectID, &m.ID, &m.UserID, &m.Template, &m.From, &m.To, &m.Subject,
			&m.Text, &m.HTML, &m.Code, &m.Link, &createdAt); err != nil {
			return nil, err
		}
		m.CreatedAt = timeFromUnixNano(createdAt)
		return &m, nil
	})
	return items, wrapError(err)
}

const (
	setUserVerifiedEmailStmt = `INSERT INTO user_verified_emails (project_id, user_id, email, verified_at) VALUES (?, ?, ?, ?)` +
		` ON CONFLICT (project_id, user_id) DO UPDATE SET email = excluded.email, verified_at = excluded.verified_at`
	getUserVerifiedEmailStmt = `SELECT email FROM user_verified_emails WHERE project_id = ? AND user_id = ?`
)

// SetUserVerifiedEmail implements [service.EmailStatements].
func (s emailStatements) SetUserVerifiedEmail(ctx context.Context, projectID, userID, email string) error {
	_, err := s.client.Exec(ctx, setUserVerifiedEmailStmt, projectID, userID, email, nowUnixNano())
	return wrapError(err)
}

// GetUserVerifiedEmail implements [service.EmailStatements].
func (s emailStatements) GetUserVerifiedEmail(ctx context.Context, projectID, userID string) (string, error) {
	var email string
	err := s.client.QueryRow(ctx, getUserVerifiedEmailStmt, projectID, userID).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return email, wrapError(err)
}

var _ service.EmailStatements = (*emailStatements)(nil)
