package domain

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
)

const (
	// PrefixRefreshGrant prefixes the id of a grant a client renews with
	// refresh tokens (ADR 047). It is not `grant`: that names the role
	// grants of the authorization model in error codes.
	PrefixRefreshGrant ResourcePrefix = "refresh"
	// RefreshGrantIdleTTL is how long a grant lasts without a refresh: a
	// refresh token can be used this long after it was issued, and each
	// rotation starts it anew (ADR 082, amendment of 2026-12-03).
	RefreshGrantIdleTTL = 30 * 24 * time.Hour
	// RefreshGrantAbsoluteTTL is how long a grant lasts after it was given,
	// however often it is refreshed. It matches how long a consent is
	// remembered, so the person answers again on the same cadence (ADR 082,
	// amendment of 2026-12-03).
	RefreshGrantAbsoluteTTL = 90 * 24 * time.Hour
	// RefreshTokenReuseGrace is how long the token a rotation replaced is
	// still answered (ADR 037, amendment of 2026-12-01). A client whose
	// response was lost, or two processes that share one grant, send the
	// same token twice within moments; later than this the second use is a
	// stolen token's.
	RefreshTokenReuseGrace = time.Minute
	// refreshTokenUse marks what a sealed refresh token is, so that no other
	// text the same key sealed is read as one.
	refreshTokenUse = "refresh_token"
)

// ErrRefreshTokenInvalid refuses a refresh token that is unknown, expired,
// already replaced or revoked, or that the caller may not use. The client
// learns no more than that it must ask the user again.
func ErrRefreshTokenInvalid() Error {
	return newError(PrefixRefreshGrant.ErrorCodePrefix("token_invalid"), "refresh grant: the refresh token is invalid", nil, nil)
}

// ErrRefreshScopeNotGranted refuses a refresh that asks for a scope the grant
// does not hold (RFC 6749 §6).
func ErrRefreshScopeNotGranted() Error {
	return newError(PrefixRefreshGrant.ErrorCodePrefix("scope_not_granted"), "refresh grant: a requested scope was not granted", nil, nil)
}

// RefreshGrant is the stored side of the refresh tokens one authorization
// issued: which token is current, and which one it replaced. What the grant
// is for is sealed in the token ([RefreshToken]); the row holds what the
// server looks a grant up by, and what ends it (ADR 037).
type RefreshGrant struct {
	ProjectID string
	ID        string
	// TokenID is the id of the grant's current token, empty for a grant
	// given on an assertion, which has no refresh token.
	TokenID string
	// PreviousTokenID is the token the current one replaced, at RotatedAt.
	// Both are empty until the first rotation.
	PreviousTokenID string
	RotatedAt       *time.Time
	ClientID        string
	UserID          string
	// SessionID is the session the grant was given in, kept for audit and
	// events. The grant outlives it (ADR 082, amendment of 2026-12-03). Empty
	// for a grant given on an assertion, which no session gave.
	SessionID string
	// AssertionIssuer is the trusted issuer whose identity assertion gave the
	// grant (ADR 082, amendment of 2026-12-04), empty for a grant given at a
	// sign-in. Such a grant has no session and no refresh token: the client
	// presents a new assertion for each access token, and every one of them
	// reuses the grant of its person, client and issuer.
	AssertionIssuer string
	CreatedAt       time.Time
	ExpiresAt       time.Time
}

// FromAssertion reports whether an identity assertion gave the grant, rather
// than a person at a sign-in.
func (g *RefreshGrant) FromAssertion() bool {
	return g.AssertionIssuer != ""
}

// RefreshUse is what a grant makes of a token presented to it.
type RefreshUse uint8

const (
	// RefreshUseReused is a token the grant replaced longer ago than
	// [RefreshTokenReuseGrace], or never issued: the grant is revoked.
	RefreshUseReused RefreshUse = iota
	// RefreshUseCurrent is the grant's current token: it is rotated.
	RefreshUseCurrent
	// RefreshUseRepeated is the token the grant just replaced: the caller
	// gets the current one again, and nothing is rotated.
	RefreshUseRepeated
)

// Use reports what presenting the token with tokenID at now is.
func (g *RefreshGrant) Use(tokenID string, now time.Time) RefreshUse {
	switch {
	case tokenID == "":
		return RefreshUseReused
	case tokenID == g.TokenID:
		return RefreshUseCurrent
	case tokenID == g.PreviousTokenID && g.RotatedAt != nil && !now.After(g.RotatedAt.Add(RefreshTokenReuseGrace)):
		return RefreshUseRepeated
	}
	return RefreshUseReused
}

// RefreshToken is what a refresh token says: the grant it belongs to, and
// what that grant is for. It is sealed with the project's token key, so a
// client reads none of it and the server trusts all of it (ADR 037).
type RefreshToken struct {
	Use       string `json:"use"`
	ProjectID string `json:"project_id"`
	GrantID   string `json:"grant_id"`
	TokenID   string `json:"jti"`
	ClientID  string `json:"client_id"`
	UserID    string `json:"sub"`
	SessionID string `json:"sid"`
	// Issuer is the issuer the grant was given at. A refresh keeps it
	// (ADR 081 §10).
	Issuer string `json:"iss"`
	// Resource is the API the grant's access tokens are for, empty for a
	// grant whose tokens are for the client.
	Resource string `json:"resource,omitempty"`
	// Scopes are the granted scopes, `offline_access` among them.
	Scopes []string `json:"scopes"`
}

// Seal encrypts the token for the client to hold.
func (t RefreshToken) Seal(encrypter op.Encrypter) (string, error) {
	t.Use = refreshTokenUse
	payload, err := json.Marshal(t)
	if err != nil {
		return "", ErrInternal(err).WithMessage("failed to serialize the refresh token")
	}
	sealed, err := encrypter.Encrypt(string(payload))
	if err != nil {
		return "", ErrInternal(err).WithMessage("failed to encrypt the refresh token")
	}
	return sealed, nil
}

// OpenRefreshToken reads what a sealed refresh token says. Anything that is
// not a refresh token this server sealed is [ErrRefreshTokenInvalid].
func OpenRefreshToken(sealed string, decrypter op.Decrypter) (*RefreshToken, error) {
	payload, err := decrypter.Decrypt(sealed)
	if err != nil {
		return nil, ErrRefreshTokenInvalid().WithParent(err)
	}
	token := new(RefreshToken)
	if err := json.Unmarshal([]byte(payload), token); err != nil {
		return nil, ErrRefreshTokenInvalid().WithParent(err)
	}
	if token.Use != refreshTokenUse || token.ProjectID == "" || token.GrantID == "" || token.TokenID == "" {
		return nil, ErrRefreshTokenInvalid()
	}
	return token, nil
}

// APIScopes are the scopes of the grant's access tokens: the granted ones
// without `offline_access`, which asks for the refresh token itself.
func APIScopes(granted []string) []string {
	return slices.DeleteFunc(slices.Clone(granted), func(scope string) bool { return scope == oidc.ScopeOfflineAccess })
}
