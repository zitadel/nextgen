package domain

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// PrefixEmailSettings is the ID namespace of an email settings revision
// (emailset_<opaque>), the resource a login config pins under `kind: email`
// (on-ramp.md §4).
const PrefixEmailSettings ResourcePrefix = "emailset"

// ReleaseEmailHandle is the handle every email settings pointer carries. A
// project has one set of email settings, like branding and OAuth settings, so
// the handle is a constant and revision_id is what varies.
const ReleaseEmailHandle = "default"

// EmailProvider is who sends a project's mail.
type EmailProvider string

const (
	// EmailProviderResend sends through Resend's HTTP API with the
	// customer's own API key.
	EmailProviderResend EmailProvider = "resend"
	// EmailProviderSMTP sends through the customer's own SMTP server.
	EmailProviderSMTP EmailProvider = "smtp"
)

func ErrEmailSettingsInvalid(msg string) Error {
	return newError(PrefixEmailSettings.ErrorCodePrefix("invalid"), "email settings: "+msg, nil, nil)
}

// ErrEmailNotSent reports that the project's email provider did not take a
// message. The cause is on the server's line and in the email.failed event,
// never in the response: it may echo the recipient.
func ErrEmailNotSent(parent error) Error {
	return newError("email.not_sent", "email: the project's email provider did not take the message; the email.failed event says why", nil, parent)
}

func ErrEmailSettingsNotFound() Error {
	return newError(PrefixEmailSettings.ErrorCodePrefix("not_found"), "email settings: not found", nil, nil)
}

// EmailSMTP is where an `smtp` provider connects and how it signs in.
// Username and Password are `${{ NAME }}` references to secret variables, or
// both empty for a server that takes mail without signing in.
type EmailSMTP struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// EmailSettings is one immutable revision of how a project sends mail: the
// login config's `email`. A login config is the only writer; revisions are
// never updated or deleted. Secrets are references to secret variables, read
// when a message is sent, never values.
type EmailSettings struct {
	ProjectID string
	ID        string
	Provider  EmailProvider
	// From is the sender as RFC 5322 writes it: `Shop <no-reply@shop.example>`.
	From string
	// APIKey is the `resend` provider's key, a `${{ NAME }}` reference.
	APIKey    string
	SMTP      *EmailSMTP
	CreatedAt time.Time
}

// Equal reports whether s and other carry the same author-facing content.
// Identity fields (project, revision id, timestamps) are ignored.
func (s *EmailSettings) Equal(other *EmailSettings) bool {
	if s == nil || other == nil {
		return s == other
	}
	if s.Provider != other.Provider || s.From != other.From || s.APIKey != other.APIKey {
		return false
	}
	if (s.SMTP == nil) != (other.SMTP == nil) {
		return false
	}
	return s.SMTP == nil || *s.SMTP == *other.SMTP
}

// SecretVariables are the secret variables the settings name, which must
// hold a secret value for the settings to apply.
func (s *EmailSettings) SecretVariables() []string {
	var refs []string
	switch s.Provider {
	case EmailProviderResend:
		refs = []string{s.APIKey}
	case EmailProviderSMTP:
		if s.SMTP != nil {
			refs = []string{s.SMTP.Username, s.SMTP.Password}
		}
	}
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		if name, ok := VariableReferenceName(ref); ok {
			names = append(names, name)
		}
	}
	return names
}

// EmailSettingsField enumerates the fields of EmailSettings which can be used
// for filtering and ordering in list operations.
type EmailSettingsField uint8

const (
	EmailSettingsFieldUnspecified EmailSettingsField = iota
	EmailSettingsFieldProjectID
	EmailSettingsFieldID
	EmailSettingsFieldCreatedAt
)

// ValidateEmailSettings is the save gate for an email settings revision.
func ValidateEmailSettings(s *EmailSettings) error {
	if s.ProjectID == "" {
		return ErrEmailSettingsInvalid("missing project id")
	}
	if s.From == "" {
		return ErrEmailSettingsInvalid("from is required")
	}
	if _, err := mail.ParseAddress(s.From); err != nil {
		return ErrEmailSettingsInvalid(fmt.Sprintf("from must be an address such as \"Shop <no-reply@shop.example>\": %v", err))
	}
	switch s.Provider {
	case EmailProviderResend:
		if s.SMTP != nil {
			return ErrEmailSettingsInvalid("smtp is only for provider smtp")
		}
		if _, ok := VariableReferenceName(s.APIKey); !ok {
			return ErrEmailSettingsInvalid("api_key must name a secret variable as ${{ NAME }}")
		}
	case EmailProviderSMTP:
		if s.APIKey != "" {
			return ErrEmailSettingsInvalid("api_key is only for provider resend")
		}
		if s.SMTP == nil {
			return ErrEmailSettingsInvalid("smtp is required for provider smtp")
		}
		if strings.TrimSpace(s.SMTP.Host) == "" || strings.ContainsAny(s.SMTP.Host, " /:@") {
			return ErrEmailSettingsInvalid("smtp.host must be a host name")
		}
		if s.SMTP.Port < 1 || s.SMTP.Port > 65535 {
			return ErrEmailSettingsInvalid("smtp.port must be between 1 and 65535")
		}
		if (s.SMTP.Username == "") != (s.SMTP.Password == "") {
			return ErrEmailSettingsInvalid("smtp.username and smtp.password go together")
		}
		for field, ref := range map[string]string{"smtp.username": s.SMTP.Username, "smtp.password": s.SMTP.Password} {
			if ref == "" {
				continue
			}
			if _, ok := VariableReferenceName(ref); !ok {
				return ErrEmailSettingsInvalid(field + " must name a secret variable as ${{ NAME }}")
			}
		}
	default:
		return ErrEmailSettingsInvalid(fmt.Sprintf("provider must be resend or smtp, got %q", s.Provider))
	}
	return nil
}
