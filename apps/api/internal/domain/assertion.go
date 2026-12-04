package domain

import "time"

// AssertionAccessTokenTTL is how long an access token issued on an identity
// assertion lasts (RFC 7523 §2.1, ADR 082, amendment of 2026-12-04). Such a
// token has no refresh token: the client asks for a new assertion instead.
// It becomes a setting of the token policy (ADR 066).
const AssertionAccessTokenTTL = 30 * time.Minute

// AssertionClockSkew is how far an assertion's exp and iat may be off the
// server's clock. A jti is remembered until the assertion's exp plus this,
// past which the assertion is refused on its exp.
const AssertionClockSkew = 60 * time.Second
