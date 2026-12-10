// Package email sends a project's mail through the customer's own provider
// (on-ramp.md §4): Resend over its HTTP API, or an SMTP server. Both go
// through the hardened egress path of ADR 061, because the host is the
// customer's choice. The package renders the messages too, so a code or a
// link is written in one place.
//
// What decides whether a message goes to a provider or to the project's dev
// inbox is the service's (internal/service/mailer.go); this package only
// sends.
package email

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
)

// Message is one mail to one recipient.
type Message struct {
	// From is the sender, as RFC 5322 writes it.
	From string
	// To is the recipient's address.
	To      string
	Subject string
	Text    string
	HTML    string
}

// Validate refuses a message no provider could send, and header injection
// through any field that becomes a header.
func (m Message) Validate() error {
	if _, err := mail.ParseAddress(m.From); err != nil {
		return fmt.Errorf("email: from: %w", err)
	}
	if _, err := mail.ParseAddress(m.To); err != nil {
		return fmt.Errorf("email: to: %w", err)
	}
	if strings.ContainsAny(m.Subject, "\r\n") {
		return errors.New("email: subject holds a line break")
	}
	if m.Text == "" && m.HTML == "" {
		return errors.New("email: no body")
	}
	return nil
}

// Sender delivers a message through one provider.
type Sender interface {
	// Send delivers msg. An error says the provider did not take it; its
	// text names the cause and never holds a credential.
	Send(ctx context.Context, msg Message) error
}

// ProviderError is a provider's refusal: a status or reply code and the
// first part of what it said.
type ProviderError struct {
	Provider string
	Status   int
	Detail   string
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("email: %s refused the message (%d): %s", e.Provider, e.Status, e.Detail)
}
