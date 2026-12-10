package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ResendBaseURL is Resend's API. The server config can point it elsewhere
// (a test server); a project cannot.
const ResendBaseURL = "https://api.resend.com"

// Resend sends through Resend's HTTP API (POST /emails) with the customer's
// API key.
type Resend struct {
	// Client is the hardened egress client (ADR 061).
	Client *http.Client
	// BaseURL is ResendBaseURL unless the operator configured another.
	BaseURL string
	APIKey  string
}

type resendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html,omitempty"`
	Text    string   `json:"text,omitempty"`
}

// Send implements [Sender].
func (r Resend) Send(ctx context.Context, msg Message) error {
	if err := msg.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(resendRequest{From: msg.From, To: []string{msg.To}, Subject: msg.Subject, HTML: msg.HTML, Text: msg.Text})
	if err != nil {
		return err
	}
	base := strings.TrimSuffix(r.BaseURL, "/")
	if base == "" {
		base = ResendBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "zitadel")
	resp, err := r.Client.Do(req)
	if err != nil {
		return fmt.Errorf("email: resend: %w", err)
	}
	defer resp.Body.Close()
	detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode/100 != 2 {
		return &ProviderError{Provider: "resend", Status: resp.StatusCode, Detail: resendMessage(detail)}
	}
	return nil
}

// resendMessage is the message of a Resend error body, or the body itself.
func resendMessage(body []byte) string {
	var answer struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &answer) == nil && answer.Message != "" {
		return answer.Message
	}
	return strings.TrimSpace(string(body))
}
