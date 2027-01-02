// Package credential holds secrets, tokens, the sealer, and the ways the
// application proves who it is.
package credential

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"

	"go.zitadel.com/auth/internal/fail"
)

const redacted = "[redacted]"

// ZitadelSecret is a secret value. Every formatting, logging and serialization
// path prints [redacted]. Only Reveal returns the value.
type ZitadelSecret struct{ value string }

// NewSecret refuses an empty value.
func NewSecret(value string) (ZitadelSecret, error) {
	if value == "" {
		return ZitadelSecret{}, fail.ConfigInvalid("secret")
	}
	return ZitadelSecret{value: value}, nil
}

// Reveal returns the value.
func (s ZitadelSecret) Reveal() string { return s.value }

// IsZero reports whether no value is set.
func (s ZitadelSecret) IsZero() bool { return s.value == "" }

// String returns the redacted marker.
func (ZitadelSecret) String() string { return redacted }

// Format writes the redacted marker for every verb.
func (ZitadelSecret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

// LogValue keeps the value out of logs.
func (ZitadelSecret) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalJSON writes the redacted marker.
func (ZitadelSecret) MarshalJSON() ([]byte, error) { return json.Marshal(redacted) }

// ZitadelAccessToken is an access token, hidden like a secret.
type ZitadelAccessToken struct{ ZitadelSecret }

// ZitadelRefreshToken is a refresh token, hidden like a secret.
type ZitadelRefreshToken struct{ ZitadelSecret }

// ZitadelIDToken is an ID token, hidden like a secret.
type ZitadelIDToken struct{ ZitadelSecret }

// NewAccessToken refuses an empty value.
func NewAccessToken(value string) (ZitadelAccessToken, error) {
	s, err := NewSecret(value)
	return ZitadelAccessToken{s}, err
}

// NewRefreshToken refuses an empty value.
func NewRefreshToken(value string) (ZitadelRefreshToken, error) {
	s, err := NewSecret(value)
	return ZitadelRefreshToken{s}, err
}

// NewIDToken refuses an empty value.
func NewIDToken(value string) (ZitadelIDToken, error) {
	s, err := NewSecret(value)
	return ZitadelIDToken{s}, err
}
