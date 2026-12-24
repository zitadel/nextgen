package domain

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/zitadel/nextgen/internal/cell"
	nextgencrypto "github.com/zitadel/nextgen/internal/crypto"
)

// The cells the platform knows (ADR 103 §7): a platform admin adds one, which
// answers a one-time join token; the cell joins with it and its Ed25519 public
// key, and signs every call it makes to the platform with that key.

// CellJoinTokenTTL is how long a join token is good for.
const CellJoinTokenTTL = 15 * time.Minute

// CellJoinTokenPrefix starts every join token, so a scanner tells one from
// another secret.
const CellJoinTokenPrefix = "zcjt_"

// cellJoinTokenLength is the length of a join token's random part, in base62
// characters: about 256 bits.
const cellJoinTokenLength = 43

// jurisdictionPattern is the shape of a jurisdiction: a short lowercase name,
// such as eu or us.
var jurisdictionPattern = regexp.MustCompile(`^[a-z]{2,8}$`)

// Cell is a cell as the platform records it.
type Cell struct {
	ID string
	// Jurisdiction is where the cell keeps its projects' data, such as eu.
	Jurisdiction string
	// URL is where the cell is served: scheme and host, no path.
	URL       string
	State     cell.CellState
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CellJoinToken is the one-time token a cell joins with, as the platform
// stores it: its hash, never the token.
type CellJoinToken struct {
	CellID    string
	TokenHash string
	ExpiresAt time.Time
	// UsedAt is when the cell joined with it; nil while it is unused.
	UsedAt    *time.Time
	CreatedAt time.Time
}

// CellKey is one public key a cell signs its calls with. A key is accepted
// from NotBefore until RetireAfter; RetireAfter is nil for a key no newer key
// has replaced yet.
type CellKey struct {
	CellID      string
	KeyID       string
	PublicKey   ed25519.PublicKey
	NotBefore   time.Time
	RetireAfter *time.Time
	CreatedAt   time.Time
}

// ValidAt reports whether the key is accepted at t.
func (k *CellKey) ValidAt(t time.Time) bool {
	return !t.Before(k.NotBefore) && (k.RetireAfter == nil || t.Before(*k.RetireAfter))
}

// NewCell validates a cell a platform admin adds, and returns it pending,
// stamped at now.
func NewCell(id, jurisdiction, rawURL string, now time.Time) (*Cell, error) {
	if !ValidCellID(id) {
		return nil, ErrCellInvalid().WithDetails("id must be 2 to 16 lowercase letters or digits, starting with a letter, such as us1")
	}
	if !jurisdictionPattern.MatchString(jurisdiction) {
		return nil, ErrCellInvalid().WithDetails("jurisdiction must be 2 to 8 lowercase letters, such as eu or us")
	}
	u, err := NormalizeCellURL(rawURL)
	if err != nil {
		return nil, err
	}
	now = now.UTC()
	return &Cell{ID: id, Jurisdiction: jurisdiction, URL: u, State: cell.CellPending, CreatedAt: now, UpdatedAt: now}, nil
}

// NormalizeCellURL checks that raw is where a cell is served, an absolute
// http or https URL with a host and nothing after it, and returns it without
// a trailing slash.
func NormalizeCellURL(raw string) (string, error) {
	invalid := ErrCellInvalid().WithDetails("url must be an absolute http or https URL with a host and no path, query or fragment, such as https://us1.example.com")
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || (u.Path != "" && u.Path != "/") {
		return "", invalid
	}
	return u.Scheme + "://" + u.Host, nil
}

// NewCellJoinToken mints the join token of cellID, good until now plus
// [CellJoinTokenTTL]. It returns the record to store and the token, which
// is shown once and never stored.
func NewCellJoinToken(cellID string, now time.Time) (*CellJoinToken, string, error) {
	secret, err := randomBase62(cellJoinTokenLength)
	if err != nil {
		return nil, "", ErrInternal(err).WithMessage("failed to generate the join token")
	}
	token := CellJoinTokenPrefix + secret
	now = now.UTC()
	return &CellJoinToken{
		CellID:    cellID,
		TokenHash: HashSecret(token),
		ExpiresAt: now.Add(CellJoinTokenTTL),
		CreatedAt: now,
	}, token, nil
}

// CellKeyID names a cell's public key: its RFC 7638 thumbprint, base64url.
// Both sides compute it from the key alone, so nobody mints it.
func CellKeyID(public ed25519.PublicKey) (string, error) {
	if len(public) != ed25519.PublicKeySize {
		return "", fmt.Errorf("an Ed25519 public key is %d bytes, not %d", ed25519.PublicKeySize, len(public))
	}
	thumbprint, err := (&jose.JSONWebKey{Key: public}).Thumbprint(crypto.SHA256)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(thumbprint), nil
}

// CellSigningKeyState is where a cell's own signing key is in its life.
type CellSigningKeyState string

const (
	// CellSigningKeyPending: made, and not yet accepted by the platform.
	CellSigningKeyPending CellSigningKeyState = "pending"
	// CellSigningKeyActive: the key the cell signs with.
	CellSigningKeyActive CellSigningKeyState = "active"
	// CellSigningKeyRetired: replaced by a newer key.
	CellSigningKeyRetired CellSigningKeyState = "retired"
)

// CellSigningKey is a cell's own Ed25519 key, as the cell stores it: the
// seed encrypted with a master key, as a project's key encryption key is.
type CellSigningKey struct {
	KeyID  string
	CellID string
	// Key is the seed, encrypted (a JWE).
	Key       string
	State     CellSigningKeyState
	CreatedAt time.Time
}

// NewCellSigningKey makes a pending key for cellID, its seed encrypted with
// kek, and returns its public half.
func NewCellSigningKey(cellID string, kek interface{ Encrypt(string) (string, error) }, now time.Time) (*CellSigningKey, ed25519.PublicKey, error) {
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, nil, ErrInternal(err).WithMessage("failed to generate the cell's signing key")
	}
	public := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	keyID, err := CellKeyID(public)
	if err != nil {
		return nil, nil, ErrInternal(err)
	}
	encrypted, err := kek.Encrypt(string(seed))
	if err != nil {
		return nil, nil, ErrInternal(err).WithMessage("failed to encrypt the cell's signing key")
	}
	return &CellSigningKey{KeyID: keyID, CellID: cellID, Key: encrypted, State: CellSigningKeyPending, CreatedAt: now.UTC()}, public, nil
}

// PrivateKey decrypts the key with kek. The message of its error names the key
// and the cause: it stops a cell's start, whose log line holds messages only.
func (k *CellSigningKey) PrivateKey(kek interface{ Decrypt(string) (string, error) }) (ed25519.PrivateKey, error) {
	seed, err := kek.Decrypt(k.Key)
	if err != nil {
		return nil, ErrDecryptionFailed(err).
			WithMessage(fmt.Sprintf("failed to decrypt the signing key %s of cell %s: %s", k.KeyID, k.CellID, err))
	}
	if len(seed) != ed25519.SeedSize {
		return nil, ErrDecryptionFailed(nil).WithDetails(fmt.Sprintf("the cell's signing key seed is not %d bytes", ed25519.SeedSize))
	}
	return ed25519.NewKeyFromSeed([]byte(seed)), nil
}

// MigrateToNewMasterKey re-wraps the seed under newMasterKey; the key itself
// stays the same.
func (k *CellSigningKey) MigrateToNewMasterKey(oldMasterKey, newMasterKey nextgencrypto.Crypter) error {
	rewrapped, err := rewrap(k.Key, oldMasterKey, newMasterKey)
	if err != nil {
		return err
	}
	k.Key = rewrapped
	return nil
}

// ErrCellInvalid refuses a cell whose id, jurisdiction or url has the wrong
// shape.
func ErrCellInvalid() Error {
	return newError("cell.invalid", "The cell is invalid: check its id, jurisdiction and url.", nil, nil)
}

// ErrCellAlreadyExists refuses adding a cell whose id the platform knows.
func ErrCellAlreadyExists() Error {
	return newError("cell.already_exists", "A cell with this id exists: a cell id is used once.", nil, nil)
}

// ErrPlatformUnavailable is a cell's answer to a request with a platform
// credential while the platform does not answer in time (ADR 103 §6): 503
// with Retry-After, never 401 or 403, so an outage signs nobody out.
func ErrPlatformUnavailable() Error {
	return newError("platform.unavailable", "The platform did not answer in time, so the credential could not be checked. Try again shortly.", nil, nil)
}

// ErrCellNotPlaced is the platform's refusal of a cell's call about a
// project that is not placed on that cell (ADR 103 §3).
func ErrCellNotPlaced() Error {
	return newError("cell.not_placed", "The project is not placed on the calling cell.", nil, nil)
}
