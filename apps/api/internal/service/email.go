package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/email"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// resolveOrCreateEmailSettings reuses the newest revision whose content
// matches prepared, otherwise inserts it and records email_settings.created.
func resolveOrCreateEmailSettings(ctx context.Context, stmts AllStatements, projectID string, prepared *domain.EmailSettings) (*domain.EmailSettings, error) {
	existing, err := stmts.ListEmailSettings(ctx, projectID, maxHistoricalRevisions)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list email settings")
	}
	for _, item := range existing {
		if prepared.Equal(item) {
			return item, nil
		}
	}
	if err := stmts.CreateEmailSettings(ctx, prepared); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to store email settings")
	}
	payload := domain.EmailSettingsPayload{Provider: string(prepared.Provider), From: prepared.From}
	if prepared.SMTP != nil {
		payload.SMTPHost, payload.SMTPPort = prepared.SMTP.Host, prepared.SMTP.Port
	}
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeEmailSettingsCreated,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  projectID,
		EntityType: "email_settings",
		EntityID:   prepared.ID,
		Payload:    payload,
	}); err != nil {
		return nil, err
	}
	return prepared, nil
}

// MailerConfig is what the operator decides about sending mail.
type MailerConfig struct {
	// Egress is the hardened egress policy every provider connection follows
	// (ADR 061).
	Egress httputil.ClientConfig
	// ResendBaseURL is Resend's API, email.ResendBaseURL unless a test
	// points it elsewhere.
	ResendBaseURL string
	// PlatformProjectID is the platform project, which is never unclaimed.
	PlatformProjectID string
}

// liveReleaseReader reads what serves a project now.
type liveReleaseReader interface {
	Live(ctx context.Context, projectID string) (LiveConfig, error)
}

// Mailer sends a project's mail (on-ramp.md §4). An unclaimed project, and a
// claimed one whose login config names no `email`, sends nothing: the
// message lands in the project's dev inbox. Otherwise it goes out through
// the project's provider, with the secrets its settings name read when it
// is sent. Each message records email.sent or email.failed.
type Mailer struct {
	pool      *DB
	live      liveReleaseReader
	variables VariableService
	config    MailerConfig
	client    *http.Client
	dial      httputil.DialFunc
	now       func() time.Time
}

// NewMailer builds the mailer. It fails on an egress policy that does not
// parse, as the server's own egress client does.
func NewMailer(pool *DB, live liveReleaseReader, variables VariableService, config MailerConfig) (*Mailer, error) {
	client, err := config.Egress.NewClient()
	if err != nil {
		return nil, fmt.Errorf("mailer: egress client: %w", err)
	}
	dial, err := config.Egress.NewDialer()
	if err != nil {
		return nil, fmt.Errorf("mailer: egress dialer: %w", err)
	}
	return &Mailer{pool: pool, live: live, variables: variables, config: config, client: client, dial: dial, now: time.Now}, nil
}

// Mail is one message to send.
type Mail struct {
	ProjectID string
	// UserID is the user the message is for; empty for a person who is no
	// user yet (an invitee).
	UserID   string
	To       string
	Template email.Template
	Content  email.Content
}

// MailOutcome says where a message went.
type MailOutcome struct {
	// DevInbox is true when the message was kept in the dev inbox.
	DevInbox bool
}

// devInboxSender is the sender of a message no provider sends.
const devInboxSender = "Zitadel dev inbox <dev-inbox@zitadel.invalid>"

// Send renders and sends a message, or keeps it in the dev inbox. A
// provider that does not take it answers [domain.ErrEmailNotSent].
func (m *Mailer) Send(ctx context.Context, mail Mail) (_ MailOutcome, err error) {
	ctx, end := startSpan(ctx, "Mailer.Send")
	defer end(&err)

	stmts := m.pool.Statements()
	project, err := stmts.GetProjectByID(ctx, mail.ProjectID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return MailOutcome{}, domain.ErrDevInboxNotFound()
		}
		return MailOutcome{}, domain.ErrInternal(err).WithMessage("failed to read the project")
	}
	settings, err := m.settings(ctx, stmts, mail.ProjectID)
	if err != nil {
		return MailOutcome{}, err
	}
	content := mail.Content
	if content.Name == "" {
		content.Name = project.Name
	}
	subject, text, html, err := email.Render(mail.Template, content)
	if err != nil {
		return MailOutcome{}, domain.ErrInternal(err)
	}
	if settings == nil {
		message := &domain.DevMessage{
			ProjectID: mail.ProjectID,
			UserID:    mail.UserID,
			Template:  string(mail.Template),
			From:      devInboxSender,
			To:        mail.To,
			Subject:   subject,
			Text:      text,
			HTML:      html,
			Code:      content.Code,
			Link:      content.Link,
		}
		if err := stmts.CreateDevMessage(ctx, message, m.now().Add(-domain.DevInboxRetention)); err != nil {
			return MailOutcome{}, domain.ErrInternal(err).WithMessage("failed to keep the message in the dev inbox")
		}
		return MailOutcome{DevInbox: true}, m.emitEmailEvent(ctx, stmts, mail, domain.EventTypeEmailSent, domain.EmailPayload{Provider: "dev_inbox", Template: string(mail.Template)})
	}

	sender, err := m.sender(ctx, settings)
	if err == nil {
		err = sender.Send(ctx, email.Message{From: settings.From, To: mail.To, Subject: subject, Text: text, HTML: html})
	}
	if err != nil {
		payload := domain.EmailPayload{Provider: string(settings.Provider), Template: string(mail.Template), Reason: failureReason(err)}
		var refused *email.ProviderError
		if errors.As(err, &refused) {
			payload.Status = refused.Status
		}
		if emitErr := m.emitEmailEvent(ctx, stmts, mail, domain.EventTypeEmailFailed, payload); emitErr != nil {
			return MailOutcome{}, emitErr
		}
		return MailOutcome{}, domain.ErrEmailNotSent(err)
	}
	return MailOutcome{}, m.emitEmailEvent(ctx, stmts, mail, domain.EventTypeEmailSent, domain.EmailPayload{Provider: string(settings.Provider), Template: string(mail.Template)})
}

// settings returns the email settings the project's live login config pins,
// or nil when its mail goes to the dev inbox: it is unclaimed, or names none.
func (m *Mailer) settings(ctx context.Context, stmts AllStatements, projectID string) (*domain.EmailSettings, error) {
	claimed, err := projectIsClaimedOrExempt(ctx, stmts, m.config.PlatformProjectID, projectID)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, nil
	}
	live, err := m.live.Live(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if live.Release == nil {
		return nil, nil
	}
	pin, ok := live.Release.Pins(domain.ReleasePointerKindEmail)[domain.ReleaseEmailHandle]
	if !ok {
		return nil, nil
	}
	settings, err := stmts.GetEmailSettings(ctx, projectID, pin.RevisionID)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("pinned email settings revision is missing")
	}
	return settings, nil
}

// sender builds the provider's sender with its secrets read now.
func (m *Mailer) sender(ctx context.Context, settings *domain.EmailSettings) (email.Sender, error) {
	secrets, err := m.secrets(ctx, settings)
	if err != nil {
		return nil, err
	}
	switch settings.Provider {
	case domain.EmailProviderResend:
		return email.Resend{Client: m.client, BaseURL: m.config.ResendBaseURL, APIKey: secrets[settings.APIKey]}, nil
	case domain.EmailProviderSMTP:
		return email.SMTP{
			Dial:     m.dial,
			Host:     settings.SMTP.Host,
			Port:     settings.SMTP.Port,
			Username: secrets[settings.SMTP.Username],
			Password: secrets[settings.SMTP.Password],
		}, nil
	default:
		return nil, errMissingEmailSecret(fmt.Sprintf("unknown provider %q", settings.Provider))
	}
}

// secrets maps each `${{ NAME }}` reference the settings hold to the secret
// variable's value.
func (m *Mailer) secrets(ctx context.Context, settings *domain.EmailSettings) (map[string]string, error) {
	names := settings.SecretVariables()
	values := make(map[string]string, len(names))
	if len(names) == 0 {
		return values, nil
	}
	kind := domain.DeploymentOriginKindPrimary
	read, err := m.variables.GetDecryptedVariables(ctx, domain.VariableOwner{ProjectID: settings.ProjectID}, &kind, names...)
	if err != nil {
		return nil, err
	}
	for _, variable := range read {
		value, ok := variable.Value.(string)
		if !variable.IsSecret || !ok {
			continue
		}
		values["${{ "+variable.Name+" }}"] = value
	}
	refs := []string{settings.APIKey}
	if settings.SMTP != nil {
		refs = []string{settings.SMTP.Username, settings.SMTP.Password}
	}
	for _, ref := range refs {
		if ref == "" {
			continue
		}
		name, _ := domain.VariableReferenceName(ref)
		value, ok := values["${{ "+name+" }}"]
		if !ok {
			return nil, errMissingEmailSecret(fmt.Sprintf("secret variable %q is missing, not a secret, or not a string", name))
		}
		values[ref] = value
	}
	return values, nil
}

type missingEmailSecretError struct{ msg string }

func (e *missingEmailSecretError) Error() string { return "email: " + e.msg }

func errMissingEmailSecret(msg string) error { return &missingEmailSecretError{msg: msg} }

// failureReason classifies why a message was not sent, for the event: never
// the provider's text, which may echo the address.
func failureReason(err error) string {
	var refused *email.ProviderError
	var denied *httputil.AddressDeniedError
	var missing *missingEmailSecretError
	switch {
	case errors.As(err, &refused):
		return "provider_refused"
	case errors.As(err, &denied):
		return "egress_denied"
	case errors.As(err, &missing):
		return "secret_missing"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "connection_failed"
	}
}

func (m *Mailer) emitEmailEvent(ctx context.Context, stmts AllStatements, mail Mail, eventType domain.EventType, payload domain.EmailPayload) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       eventType,
		Category:   domain.EventCategoryAuth,
		ProjectID:  mail.ProjectID,
		EntityType: "email",
		EntityID:   string(mail.Template),
		UserID:     mail.UserID,
		Payload:    payload,
	})
}

// SetUserVerifiedEmail records address as the email the user proved
// controlling: with an email code, or because the app that imported or
// vouched for them said so. The user's email is verified while their email
// attribute still holds it. stmts may be a transaction's.
func SetUserVerifiedEmail(ctx context.Context, stmts EmailStatements, projectID, userID, address string) error {
	if err := stmts.SetUserVerifiedEmail(ctx, projectID, userID, strings.TrimSpace(address)); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to record the verified email")
	}
	return nil
}

// DevInboxService reads a project's dev inbox.
type DevInboxService struct {
	pool *DB
	now  func() time.Time
}

func NewDevInboxService(pool *DB) *DevInboxService {
	return &DevInboxService{pool: pool, now: time.Now}
}

// List returns a page of the project's messages of the last 24 hours, newest
// first.
func (s *DevInboxService) List(ctx context.Context, projectID string, limit int, pageToken string) (_ []*domain.DevMessage, nextPageToken string, err error) {
	ctx, end := startSpan(ctx, "DevInboxService.List")
	defer end(&err)

	after := ""
	if pageToken != "" {
		raw, err := base64.RawURLEncoding.DecodeString(pageToken)
		if err != nil || !domain.PrefixDevMessage.Matches(string(raw)) {
			return nil, "", domain.ErrRequestInvalid().WithMessage("page_token is not valid: send the next_page_token of the previous response unchanged")
		}
		after = string(raw)
	}
	all, err := s.pool.Statements().ListDevMessages(ctx, projectID, s.now().Add(-domain.DevInboxRetention), domain.DevInboxMaxMessages)
	if err != nil {
		return nil, "", domain.ErrInternal(err).WithMessage("failed to list the dev inbox")
	}
	start := 0
	if after != "" {
		start = len(all)
		for i, message := range all {
			if message.ID == after {
				start = i + 1
				break
			}
		}
	}
	limit = normalizeLimit(limit)
	page := all[start:]
	if len(page) > limit {
		page = page[:limit]
		nextPageToken = base64.RawURLEncoding.EncodeToString([]byte(page[len(page)-1].ID))
	}
	return page, nextPageToken, nil
}
