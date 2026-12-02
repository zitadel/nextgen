package domain

import (
	"crypto/rand"
	"crypto/subtle"
	"hash/crc32"
	"math/big"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// PersonalAccessTokenPrefix starts every personal access token (ADR 095 §4),
// so secret scanners and the server tell one from other bearers.
const PersonalAccessTokenPrefix = "zpat_"

// PersonalAccessTokenMaxLifetime is the longest a personal access token may
// live from its creation (ADR 095 §3). It is one constant until it becomes a
// policy setting; raising it then breaks nobody, lowering it would.
const PersonalAccessTokenMaxLifetime = 90 * 24 * time.Hour

// PersonalAccessTokenMaxLive is how many PATs a person holds that have not
// expired: a credential that is only ever added to is one nobody reviews.
const PersonalAccessTokenMaxLive = 50

// PersonalAccessTokenSignInWindow is how long after a sign-in a Console
// session may create a PAT (ADR 095 §5): the person proved a credential in
// that session no longer ago than this. Like the lifetime, it is one constant
// until it becomes a policy setting.
const PersonalAccessTokenSignInWindow = 15 * time.Minute

// ScopePersonalAccessTokenCreate is the scope a person's token needs to
// create a PAT. A PAT never holds it, so no PAT creates another (ADR 095 §5).
const ScopePersonalAccessTokenCreate = "personal_access_token.create"

const (
	// personalAccessTokenNameMaxLength bounds a PAT's name, in characters.
	personalAccessTokenNameMaxLength = 200
	// personalAccessTokenSecretLength is the secret's length in base62
	// characters: 43 of them carry 256 bits.
	personalAccessTokenSecretLength = 43
	// personalAccessTokenChecksumLength is the CRC-32 in base62 characters.
	personalAccessTokenChecksumLength = 6
	base62Alphabet                    = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

// ErrPersonalAccessTokenInvalid refuses a PAT whose name, scopes or expiry
// cannot be accepted. Its message says which.
func ErrPersonalAccessTokenInvalid() Error {
	return newError(TokenPrefix.ErrorCodePrefix("pat_invalid"), "the personal access token request is invalid", nil, nil)
}

// ErrPersonalAccessTokenOwnerNotPlatform refuses a PAT to a person who is not
// homed in the platform project: only the people who sign in to the Console
// hold one (ADR 095 §1).
func ErrPersonalAccessTokenOwnerNotPlatform() Error {
	return newError(TokenPrefix.ErrorCodePrefix("pat_owner_not_platform"), "only a person homed in the platform project can hold a personal access token", nil, nil)
}

// ErrPersonalAccessTokenNotFound answers a PAT the caller does not have,
// whether it does not exist or is someone else's.
func ErrPersonalAccessTokenNotFound() Error {
	return newError(TokenPrefix.ErrorCodePrefix("pat_not_found"), "personal access token not found", nil, nil)
}

// PersonalAccessTokenSignInSkew is how much earlier than the person's
// password a sign-in may read and still count as made with it. The two
// times are stamped by different clocks: a registration writes the password
// and the first sign-in in one transaction, where Postgres stamps one at the
// transaction's start and the other at the statement, and SQLite and Spanner
// stamp a factor by the server's clock and a password by the database's.
const PersonalAccessTokenSignInSkew = 5 * time.Second

// ErrPersonalAccessTokenSignInRequired refuses a PAT to a credential whose
// sign-in does not hold: a Console session whose person last proved a
// credential longer ago than [PersonalAccessTokenSignInWindow], or any
// credential of a session that signed in before the person's current
// password was set. Someone else's hold on a session has no recent sign-in,
// and does not outlive a new password. The session itself stays valid, so
// this is no 401.
func ErrPersonalAccessTokenSignInRequired() Error {
	return newError(TokenPrefix.ErrorCodePrefix("pat_sign_in_required"), "Sign in again, then create the personal access token.", nil, nil)
}

// Why a sign-in does not hold, as the refusal's details name it.
const (
	// SignInTooOld: the session's sign-in is older than the window.
	SignInTooOld = "sign_in_too_old"
	// SignInBeforePassword: the session signed in before the person's
	// current password was set.
	SignInBeforePassword = "password_set_after_sign_in"
)

// PersonalAccessTokenSignInRequiredDetails tells a client why the sign-in
// does not hold and, for the window, how recent it must be.
type PersonalAccessTokenSignInRequiredDetails struct {
	Reason        string `json:"reason"`
	MaxAgeSeconds int    `json:"max_age_seconds,omitempty"`
}

// PersonalAccessTokenSignInRequired is [ErrPersonalAccessTokenSignInRequired]
// as a refused request answers it, with reason and, for [SignInTooOld], the
// window in its details.
func PersonalAccessTokenSignInRequired(reason string) Error {
	if reason == SignInBeforePassword {
		return ErrPersonalAccessTokenSignInRequired().
			WithMessage("Sign in again, then create the personal access token: your password was set after this sign-in.").
			WithDetails(PersonalAccessTokenSignInRequiredDetails{Reason: reason})
	}
	return ErrPersonalAccessTokenSignInRequired().
		WithMessage("Sign in again, then create the personal access token: a session creates one only within 15 minutes of a sign-in.").
		WithDetails(PersonalAccessTokenSignInRequiredDetails{
			Reason:        SignInTooOld,
			MaxAgeSeconds: int(PersonalAccessTokenSignInWindow / time.Second),
		})
}

// SignedInRecently reports whether the person of session proved a credential
// in it within [PersonalAccessTokenSignInWindow] before now.
func SignedInRecently(session *Session, now time.Time) bool {
	at := session.AuthenticatedAt()
	return !at.IsZero() && now.Sub(at) <= PersonalAccessTokenSignInWindow
}

// SignedInWithPassword reports whether the person of session last proved a
// credential in it no earlier than their current password was set, give or
// take [PersonalAccessTokenSignInSkew]: a credential from before a new
// password creates no PAT (ADR 095 §3).
func SignedInWithPassword(session *Session, passwordSetAt time.Time) bool {
	at := session.AuthenticatedAt()
	return !at.IsZero() && !at.Before(passwordSetAt.Add(-PersonalAccessTokenSignInSkew))
}

// NewPersonalAccessTokenInput is what a person asks a PAT for, and what the
// credential they ask with may give.
type NewPersonalAccessTokenInput struct {
	// ProjectID is the project the person is homed in; UserID is the person.
	ProjectID, UserID string
	Name              string
	Scopes            []string
	ExpiresAt         time.Time
	// Allowed are the scopes a token issued for a person can be used with.
	Allowed []string
	// Ceiling, when Limited, are the scopes of the token the request came
	// with: the PAT holds none it lacks. A Console session is not limited.
	Ceiling []string
	Limited bool
	// ClientID is the client of that token, recorded on the PAT; empty for a
	// Console session.
	ClientID string
}

// NewPersonalAccessToken is the record of a PAT a person creates now, and its
// secret, which only the token answered once carries. The record stores the
// secret's hash; its id is minted when it is stored, after which
// [PersonalAccessTokenString] spells the token.
func NewPersonalAccessToken(input NewPersonalAccessTokenInput, now time.Time) (*Token, string, error) {
	name := strings.TrimSpace(input.Name)
	switch {
	case name == "":
		return nil, "", ErrPersonalAccessTokenInvalid().WithMessage("The name must not be empty.")
	case utf8.RuneCountInString(name) > personalAccessTokenNameMaxLength:
		return nil, "", ErrPersonalAccessTokenInvalid().WithMessage("The name must be at most 200 characters.")
	case len(input.Scopes) == 0:
		return nil, "", ErrPersonalAccessTokenInvalid().WithMessage("A personal access token needs at least one scope.")
	case !input.ExpiresAt.After(now):
		return nil, "", ErrPersonalAccessTokenInvalid().WithMessage("expires_at must be in the future.")
	case input.ExpiresAt.Sub(now) > PersonalAccessTokenMaxLifetime:
		return nil, "", ErrPersonalAccessTokenInvalid().WithMessage("expires_at must be at most 90 days from now.")
	}
	held := make([]string, 0, len(input.Scopes))
	for _, scope := range input.Scopes {
		switch {
		case scope == ScopePersonalAccessTokenCreate:
			return nil, "", ErrPersonalAccessTokenInvalid().WithMessage("A personal access token cannot hold " + ScopePersonalAccessTokenCreate + ": it never creates another.")
		case !slices.Contains(input.Allowed, scope):
			return nil, "", ErrPersonalAccessTokenInvalid().WithMessage("The scope " + scope + " cannot be used by a token issued for a person.")
		case input.Limited && !slices.Contains(input.Ceiling, scope):
			return nil, "", ErrPersonalAccessTokenInvalid().WithMessage("The token that creates it was not issued with the scope " + scope + ", so the personal access token cannot hold it.")
		}
		if !slices.Contains(held, scope) {
			held = append(held, scope)
		}
	}
	slices.Sort(held)
	secret, err := randomBase62(personalAccessTokenSecretLength)
	if err != nil {
		return nil, "", ErrInternal(err).WithMessage("failed to generate the personal access token")
	}
	expires := input.ExpiresAt.UTC()
	return &Token{
		ProjectID:  input.ProjectID,
		UserID:     input.UserID,
		Type:       TokenTypePersonalAccessToken,
		Name:       name,
		Scope:      held,
		ExpiresAt:  &expires,
		SecretHash: HashSecret(secret),
		ClientID:   input.ClientID,
	}, secret, nil
}

// PersonalAccessTokenString spells the PAT of the stored record tokenID with
// secret: `zpat_<id>_<secret><checksum>`, the id without its `tkn_` prefix.
func PersonalAccessTokenString(tokenID, secret string) string {
	body := PersonalAccessTokenPrefix + strings.TrimPrefix(tokenID, string(TokenPrefix)+"_") + "_" + secret
	return body + personalAccessTokenChecksum(body)
}

// ParsePersonalAccessToken reads a presented PAT into the id of its record
// and its secret. Anything that is not a well-formed PAT, a wrong checksum
// included, is [ErrInvalidToken], before any lookup.
func ParsePersonalAccessToken(token string) (tokenID, secret string, err error) {
	rest, ok := strings.CutPrefix(token, PersonalAccessTokenPrefix)
	if !ok {
		return "", "", ErrInvalidToken()
	}
	cut := strings.LastIndexByte(rest, '_')
	if cut <= 0 {
		return "", "", ErrInvalidToken()
	}
	id, tail := rest[:cut], rest[cut+1:]
	if len(id) > 64 || !onlyIDCharacters(id) ||
		len(tail) != personalAccessTokenSecretLength+personalAccessTokenChecksumLength || !onlyBase62(tail) {
		return "", "", ErrInvalidToken()
	}
	body, checksum := token[:len(token)-personalAccessTokenChecksumLength], tail[personalAccessTokenSecretLength:]
	if subtle.ConstantTimeCompare([]byte(checksum), []byte(personalAccessTokenChecksum(body))) != 1 {
		return "", "", ErrInvalidToken()
	}
	return string(TokenPrefix) + "_" + id, tail[:personalAccessTokenSecretLength], nil
}

// PersonalAccessTokenSecretMatches reports, in constant time, whether secret
// is the one whose hash a PAT's record stores.
func PersonalAccessTokenSecretMatches(record *Token, secret string) bool {
	return record.SecretHash != "" &&
		subtle.ConstantTimeCompare([]byte(record.SecretHash), []byte(HashSecret(secret))) == 1
}

// personalAccessTokenChecksum is the CRC-32 of body in fixed-width base62.
func personalAccessTokenChecksum(body string) string {
	sum := uint64(crc32.ChecksumIEEE([]byte(body)))
	out := make([]byte, personalAccessTokenChecksumLength)
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = base62Alphabet[sum%62]
		sum /= 62
	}
	return string(out)
}

// randomBase62 draws n characters uniformly from the base62 alphabet.
func randomBase62(n int) (string, error) {
	out := make([]byte, n)
	limit := big.NewInt(int64(len(base62Alphabet)))
	for i := range out {
		v, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		out[i] = base62Alphabet[v.Int64()]
	}
	return string(out), nil
}

func onlyBase62(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !strings.ContainsRune(base62Alphabet, r) }) < 0
}

// onlyIDCharacters reports whether s can be the opaque part of a stored id:
// a ULID or a UUID (ADR 047), so letters, digits and hyphens.
func onlyIDCharacters(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r != '-' && !strings.ContainsRune(base62Alphabet, r) }) < 0
}
