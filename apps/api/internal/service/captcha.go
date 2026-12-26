package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

const (
	// ChallengeTurnstile is the sign_up policy's name for a Cloudflare
	// Turnstile widget the application shows with its own account.
	ChallengeTurnstile = "turnstile"
	// TurnstileSecretVariable is the project variable holding that account's
	// secret key. A policy setting cannot name a variable of the project's
	// choice, because a string setting lists its values (ADR 066).
	TurnstileSecretVariable = "TURNSTILE_SECRET_KEY"
	// TurnstileVerifyURL is where Cloudflare checks a token.
	TurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

	captchaVerifyTimeout = 5 * time.Second
)

// TurnstileVerifier checks tokens of a widget the customer owns.
type TurnstileVerifier struct {
	client *http.Client
	url    string
}

// NewTurnstileVerifier checks tokens at verifyURL, Cloudflare's when empty.
func NewTurnstileVerifier(client *http.Client, verifyURL string) *TurnstileVerifier {
	if verifyURL == "" {
		verifyURL = TurnstileVerifyURL
	}
	return &TurnstileVerifier{client: client, url: verifyURL}
}

// Verify spends the token. A token Cloudflare refuses is
// [domain.ErrSignUpCaptchaRefused]; a provider that cannot be asked, or fails
// to answer, is a server fault, so a sign-up is never let through unchecked.
func (v *TurnstileVerifier) Verify(ctx context.Context, secret domain.Secret, token, remoteIP string) error {
	if token == "" {
		return domain.ErrSignUpCaptchaRefused(errors.New("no captcha token"))
	}
	ctx, cancel := context.WithTimeout(ctx, captchaVerifyTimeout)
	defer cancel()
	form := url.Values{"secret": {secret.Reveal()}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.url, strings.NewReader(form.Encode()))
	if err != nil {
		return domain.ErrInternal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := v.client.Do(req)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("The captcha provider could not be reached.")
	}
	defer func() { _ = res.Body.Close() }()
	var answer struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		return domain.ErrInternal(err).WithMessage("The captcha provider's answer could not be read.")
	}
	reason := fmt.Errorf("turnstile: status %d: %s", res.StatusCode, strings.Join(answer.ErrorCodes, ", "))
	if res.StatusCode >= http.StatusInternalServerError || slices.Contains(answer.ErrorCodes, "internal-error") {
		return domain.ErrInternal(reason).WithMessage("The captcha provider could not check the token.")
	}
	if answer.Success {
		return nil
	}
	for _, code := range answer.ErrorCodes {
		// Cloudflare refusing our key says nothing about the visitor.
		if strings.HasSuffix(code, "-input-secret") {
			return domain.ErrSignUpCaptchaNotConfigured().WithMessage("The captcha provider refused the secret key in " + TurnstileSecretVariable + ".").WithParent(reason)
		}
	}
	return domain.ErrSignUpCaptchaRefused(reason)
}
