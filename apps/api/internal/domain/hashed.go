package domain

import (
	"context"
	"crypto/subtle"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"

	"github.com/zitadel/nextgen/internal/crypto"
)

// Redacted is what a [Hashed] prints in place of its value.
const Redacted = "[redacted]"

// Hashed is a value the server keeps only as a hash: a password's encoded
// hash, or the [HashSecret] digest of a token, a client secret, a code or a
// key. The server never needs the hash itself, only to check a candidate
// against it and to store it, so nothing reveals it: it prints, formats, logs
// and marshals to JSON as [Redacted], whatever path it takes to a log line,
// an error message or a response.
//
// The hash leaves the type in three places only: [Hashed.Value], for the
// storage layer to bind it; [Hashed.Verify], for the password verifier; and
// the in-package [UserPassword.Verify]. A new caller that needs the raw value
// is a review finding (apps/api/REVIEW.md, "Secrets in logs").
//
// fmt cannot reach these methods on an unexported field, so a struct that
// holds a Hashed in one prints the hash with %+v: keep the field exported, or
// give the struct its own LogValue and Format.
//
// The zero value is no hash. It binds as the empty string, as the plain
// string fields it replaced did, and scans back from NULL or the empty string.
type Hashed struct {
	hash string
}

// A Hashed comes into being in four places only: [HashOf], for a digest;
// [HashPassword] and [UserPassword.Verify], for the project's password
// hasher; [Hashed.Scan], for a hash the storage layer reads back; and
// [ImportedPasswordHash], for a password hash another system computed. There
// is no constructor that wraps an arbitrary string.

// ImportedPasswordHash takes a password hash computed by another system, such
// as one a bootstrap user import carries. Its format may be one the project's
// hasher no longer writes (bcrypt from an older system, say): the verifier
// still checks it, and [UserPassword.Verify] moves it to the current method at
// the user's next sign-in, so a migrated user keeps their password. It is the
// only way in for such a hash; a new caller is a review finding.
func ImportedPasswordHash(encoded string) Hashed { return Hashed{hash: encoded} }

// HashOf is the [HashSecret] digest of plain, for a high-entropy secret the
// server looks up or compares by its hash.
func HashOf(plain string) Hashed { return Hashed{hash: HashSecret(plain)} }

// IsZero reports whether h holds no hash.
func (h Hashed) IsZero() bool { return h.hash == "" }

// Equal reports, in constant time, whether h and other hold the same hash.
// Two zero values are not equal: a missing hash matches nothing.
func (h Hashed) Equal(other Hashed) bool {
	if h.IsZero() || other.IsZero() {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(h.hash), []byte(other.hash)) == 1
}

// Matches reports, in constant time, whether h is the [HashOf] digest of
// plain. It is for digests only: a password hash is checked with
// [Hashed.Verify].
func (h Hashed) Matches(plain string) bool { return h.Equal(HashOf(plain)) }

// Verify checks plain against h, a password hash, with verifier.
func (h Hashed) Verify(ctx context.Context, plain string, verifier crypto.HashVerifier) error {
	return verifier.VerifyHash(ctx, h.hash, plain)
}

// String implements [fmt.Stringer].
func (h Hashed) String() string { return h.redacted() }

// Format implements [fmt.Formatter], so every verb, %#v included, prints
// [Redacted].
func (h Hashed) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, h.redacted()) }

// LogValue implements [slog.LogValuer].
func (h Hashed) LogValue() slog.Value { return slog.StringValue(h.redacted()) }

// MarshalJSON writes [Redacted]. A hash never goes into a JSON document.
func (h Hashed) MarshalJSON() ([]byte, error) { return json.Marshal(h.redacted()) }

// Value implements [driver.Valuer]: the storage layer binds the hash. A
// column that stores no hash as NULL checks [Hashed.IsZero] itself.
func (h Hashed) Value() (driver.Value, error) { return h.hash, nil }

// Scan implements [sql.Scanner] for the storage layer. NULL scans as the zero
// value.
func (h *Hashed) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*h = Hashed{}
	case string:
		*h = Hashed{hash: v}
	case []byte:
		*h = Hashed{hash: string(v)}
	default:
		return fmt.Errorf("domain.Hashed: cannot scan %T", src)
	}
	return nil
}

// redacted is what h prints: [Redacted], or empty for no hash, so a log line
// still tells a missing hash from a present one.
func (h Hashed) redacted() string {
	if h.IsZero() {
		return ""
	}
	return Redacted
}
