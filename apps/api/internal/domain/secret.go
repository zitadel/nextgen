package domain

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
)

// Secret is a value the server holds in plain text because it must hand it
// on: a client secret or a token shown to the caller once, or a secret it
// sends to an upstream provider. Unlike a [Hashed], the plain text is needed,
// so [Secret.Reveal] gives it back, and every other way of printing it gives
// [Redacted]: it prints, formats, logs and marshals to JSON as [Redacted].
//
// Reveal is called where the value leaves the server: a response field, a
// request to a provider, an encrypter. A new Reveal anywhere else is a review
// finding (apps/api/REVIEW.md, "Secrets in logs").
//
// A Secret has no [database/sql/driver.Valuer] and no JSON unmarshaler, so it
// can neither be stored nor read back as plain text: what a store keeps is
// its hash or its ciphertext.
//
// The value sits behind a pointer, so even where fmt cannot call the methods
// above (a Secret in an unexported field of another struct), %v prints an
// address and not the value. The zero value is no secret.
type Secret struct {
	value *string
}

// NewSecret wraps plain.
func NewSecret(plain string) Secret {
	if plain == "" {
		return Secret{}
	}
	return Secret{value: &plain}
}

// Reveal is the plain text, empty for no secret.
func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

// IsZero reports whether s holds no secret.
func (s Secret) IsZero() bool { return s.value == nil }

// Equal reports, in constant time, whether s and other hold the same secret.
// Two zero values are not equal: a missing secret matches nothing. The
// comparison takes time that depends on the lengths, so a secret checked
// against a caller's guess goes through [Hashed.Matches] instead.
func (s Secret) Equal(other Secret) bool {
	if s.IsZero() || other.IsZero() {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(*s.value), []byte(*other.value)) == 1
}

// Hash is the [HashOf] digest of s, for comparing a caller's secret with it.
// No secret hashes to no hash.
func (s Secret) Hash() Hashed {
	if s.IsZero() {
		return Hashed{}
	}
	return HashOf(*s.value)
}

// String implements [fmt.Stringer].
func (s Secret) String() string { return s.redacted() }

// GoString implements [fmt.GoStringer], for %#v.
func (s Secret) GoString() string { return s.redacted() }

// Format implements [fmt.Formatter], so every verb prints [Redacted].
func (s Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, s.redacted()) }

// LogValue implements [slog.LogValuer].
func (s Secret) LogValue() slog.Value { return slog.StringValue(s.redacted()) }

// MarshalJSON writes [Redacted]. A response that carries the secret sets its
// field from [Secret.Reveal].
func (s Secret) MarshalJSON() ([]byte, error) { return json.Marshal(s.redacted()) }

// redacted is what s prints: [Redacted], or empty for no secret, so a log line
// still tells a missing secret from a present one.
func (s Secret) redacted() string {
	if s.IsZero() {
		return ""
	}
	return Redacted
}
