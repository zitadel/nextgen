package domain

import (
	"crypto/subtle"
	"strings"
)

// SessionTokenPrefix starts every session token a server mints:
// zst_<project>.<id>_<secret><checksum> (D95). The token is a random secret
// and the id of its record, which keeps only the secret's hash, the way a
// personal access token's does (ADR 095 §4). Anything that can read the
// record can check the token, and nothing that reads it can mint one: a
// cell checks a platform session in its copy of the control plane's
// database without holding a key of the control plane's. The project id is
// plain text, as a cell secret's is, so whichever server receives the token
// knows whose record to read; it grants nothing, since the record is the
// project's own.
//
// A session token minted before D95 was a JWE the project's token key sealed
// (ADR 037). It is refused: the project is pre-1.0, and a sign-in replaces it.
const SessionTokenPrefix = "zst_"

// NewSessionTokenSecret draws a session token's secret, 256 bits as a
// personal access token's, and the hash its record keeps.
func NewSessionTokenSecret() (secret, hash string, err error) {
	secret, err = randomBase62(personalAccessTokenSecretLength)
	if err != nil {
		return "", "", ErrInternal(err).WithMessage("failed to generate the session token")
	}
	return secret, HashSecret(secret), nil
}

// IsSessionTokenString reports whether token has a session token's prefix.
// It says nothing about whether the rest is well formed.
func IsSessionTokenString(token string) bool {
	return strings.HasPrefix(token, SessionTokenPrefix)
}

// SessionTokenString spells the session token of record tokenID in project
// projectID with secret, the id without its `tkn_` prefix.
func SessionTokenString(projectID, tokenID, secret string) string {
	body := SessionTokenPrefix + projectID + "." + strings.TrimPrefix(tokenID, string(TokenPrefix)+"_") + "_" + secret
	return body + personalAccessTokenChecksum(body)
}

// ParseSessionToken reads a presented session token into the project and id
// of its record and its secret. Anything that is not a well-formed session
// token, a wrong checksum included, is [ErrInvalidToken], before any lookup.
func ParseSessionToken(token string) (projectID, tokenID, secret string, err error) {
	rest, ok := strings.CutPrefix(token, SessionTokenPrefix)
	if !ok {
		return "", "", "", ErrInvalidToken()
	}
	project, rest, ok := strings.Cut(rest, ".")
	if !ok || !ValidCellSecretProject(project) {
		return "", "", "", ErrInvalidToken()
	}
	cut := strings.LastIndexByte(rest, '_')
	if cut <= 0 {
		return "", "", "", ErrInvalidToken()
	}
	id, tail := rest[:cut], rest[cut+1:]
	if len(id) > 64 || !onlyIDCharacters(id) ||
		len(tail) != personalAccessTokenSecretLength+personalAccessTokenChecksumLength || !onlyBase62(tail) {
		return "", "", "", ErrInvalidToken()
	}
	body, checksum := token[:len(token)-personalAccessTokenChecksumLength], tail[personalAccessTokenSecretLength:]
	if subtle.ConstantTimeCompare([]byte(checksum), []byte(personalAccessTokenChecksum(body))) != 1 {
		return "", "", "", ErrInvalidToken()
	}
	return project, string(TokenPrefix) + "_" + id, tail[:personalAccessTokenSecretLength], nil
}

// SessionTokenSecretMatches reports, in constant time, whether secret is the
// one whose hash a session token's record keeps.
func SessionTokenSecretMatches(record *Token, secret string) bool {
	return record.SecretHash != "" &&
		subtle.ConstantTimeCompare([]byte(record.SecretHash), []byte(HashSecret(secret))) == 1
}

// SessionTokenProject is the project a session token names, without checking
// anything else about it; empty for any other bearer.
func SessionTokenProject(token string) string {
	rest, ok := strings.CutPrefix(token, SessionTokenPrefix)
	if !ok {
		return ""
	}
	project, _, ok := strings.Cut(rest, ".")
	if !ok || !ValidCellSecretProject(project) {
		return ""
	}
	return project
}
