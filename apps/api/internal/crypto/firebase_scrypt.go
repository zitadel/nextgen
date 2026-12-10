package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/scrypt"

	"github.com/zitadel/passwap/verifier"
)

// Firebase Authentication hashes passwords with its own scrypt: the derived
// key encrypts the project's signer key, and the result is the stored hash
// (https://github.com/firebase/scrypt). Verifying one needs the project's hash
// parameters beside the user's salt and hash, so an imported Firebase hash
// carries them all in one string:
//
//	$firebase-scrypt$mem_cost=14,rounds=8$<signer key>$<salt separator>$<salt>$<hash>
//
// mem_cost and rounds are the values of the Firebase project's password hash
// parameters; signer key and salt separator are its base64_signer_key and
// base64_salt_separator; salt and hash are the user's salt and passwordHash
// from `firebase auth:export`. All four are base64 as Firebase gives them.
// Zitadel only verifies such a hash: the first sign-in that matches stores a
// new hash with the project's own method (ADR 038).
const (
	FirebaseScryptIdentifier = "firebase-scrypt"
	FirebaseScryptPrefix     = "$" + FirebaseScryptIdentifier + "$"
)

// HashNameFirebaseScrypt verifies Firebase's modified scrypt; verify only.
const HashNameFirebaseScrypt HashName = "firebase_scrypt"

type firebaseScryptHash struct {
	memCost, rounds int
	signerKey       []byte
	saltSeparator   []byte
	salt            []byte
	hash            []byte
}

// parseFirebaseScrypt reads an encoded Firebase hash. It answers
// [verifier.ErrNoMatch] for a string in another format.
func parseFirebaseScrypt(encoded string) (*firebaseScryptHash, error) {
	rest, ok := strings.CutPrefix(encoded, FirebaseScryptPrefix)
	if !ok {
		return nil, verifier.ErrNoMatch
	}
	parts := strings.Split(rest, "$")
	if len(parts) != 5 {
		return nil, fmt.Errorf("firebase-scrypt: want parameters, signer key, salt separator, salt and hash, got %d parts", len(parts))
	}
	h := &firebaseScryptHash{memCost: -1, rounds: -1}
	for param := range strings.SplitSeq(parts[0], ",") {
		name, value, _ := strings.Cut(param, "=")
		n, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("firebase-scrypt: parameter %q: %w", name, err)
		}
		switch name {
		case "mem_cost":
			h.memCost = n
		case "rounds":
			h.rounds = n
		default:
			return nil, fmt.Errorf("firebase-scrypt: unknown parameter %q", name)
		}
	}
	if h.memCost < 1 || h.rounds < 1 {
		return nil, fmt.Errorf("firebase-scrypt: mem_cost and rounds must both be set and positive")
	}
	fields := []*[]byte{&h.signerKey, &h.saltSeparator, &h.salt, &h.hash}
	names := []string{"signer key", "salt separator", "salt", "hash"}
	for i, part := range parts[1:] {
		b, err := decodeBase64Any(part)
		if err != nil {
			return nil, fmt.Errorf("firebase-scrypt: %s: %w", names[i], err)
		}
		*fields[i] = b
	}
	if len(h.signerKey) == 0 || len(h.hash) == 0 {
		return nil, fmt.Errorf("firebase-scrypt: signer key and hash must not be empty")
	}
	return h, nil
}

// decodeBase64Any takes standard or URL base64, padded or not: exports and
// consoles differ, and a person copying them should not have to convert.
func decodeBase64Any(s string) ([]byte, error) {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("not base64")
}

// firebaseScryptVerifier verifies Firebase hashes within the deployment's
// scrypt limits: mem_cost is scrypt's log2 N, rounds its r, and p is 1.
type firebaseScryptVerifier struct {
	limits ScryptLimitsConfig
}

func (v firebaseScryptVerifier) checkBounds(h *firebaseScryptHash) error {
	if h.memCost < v.limits.MinLN || h.memCost > v.limits.MaxLN {
		return &verifier.BoundsError{Algorithm: FirebaseScryptIdentifier, Param: "mem_cost", Min: v.limits.MinLN, Max: v.limits.MaxLN, Actual: h.memCost}
	}
	if h.rounds < v.limits.MinR || h.rounds > v.limits.MaxR {
		return &verifier.BoundsError{Algorithm: FirebaseScryptIdentifier, Param: "rounds", Min: v.limits.MinR, Max: v.limits.MaxR, Actual: h.rounds}
	}
	return nil
}

func (v firebaseScryptVerifier) Validate(encoded string) (verifier.Result, error) {
	h, err := parseFirebaseScrypt(encoded)
	if errors.Is(err, verifier.ErrNoMatch) {
		return verifier.Skip, nil
	}
	if err != nil {
		return verifier.Fail, err
	}
	if err := v.checkBounds(h); err != nil {
		return verifier.Fail, err
	}
	return verifier.OK, nil
}

func (v firebaseScryptVerifier) Verify(encoded, password string) (verifier.Result, error) {
	h, err := parseFirebaseScrypt(encoded)
	if errors.Is(err, verifier.ErrNoMatch) {
		return verifier.Skip, nil
	}
	if err != nil {
		return verifier.Fail, err
	}
	// Bounds hold at verify too: a stored string that slipped past them would
	// otherwise cost whatever it names.
	if err := v.checkBounds(h); err != nil {
		return verifier.Fail, err
	}
	got, err := firebaseScryptKey([]byte(password), h)
	if err != nil {
		return verifier.Fail, err
	}
	if subtle.ConstantTimeCompare(got, h.hash) != 1 {
		return verifier.Fail, nil
	}
	return verifier.OK, nil
}

// firebaseScryptKey is Firebase's hash of password: scrypt over the salt and
// the separator gives an AES-256 key, which encrypts the signer key in CTR
// mode with a zero IV.
func firebaseScryptKey(password []byte, h *firebaseScryptHash) ([]byte, error) {
	salt := make([]byte, 0, len(h.salt)+len(h.saltSeparator))
	salt = append(append(salt, h.salt...), h.saltSeparator...)
	key, err := scrypt.Key(password, salt, 1<<h.memCost, h.rounds, 1, 32)
	if err != nil {
		return nil, fmt.Errorf("firebase-scrypt: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("firebase-scrypt: %w", err)
	}
	out := make([]byte, len(h.signerKey))
	cipher.NewCTR(block, make([]byte, aes.BlockSize)).XORKeyStream(out, h.signerKey)
	return out, nil
}
