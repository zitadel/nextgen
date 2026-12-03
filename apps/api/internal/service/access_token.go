package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// AccessTokenType is the `typ` of an access token (RFC 9068 §2.1).
const AccessTokenType = "at+jwt"

// AccessTokenSessionClaim names the session an access token was issued in.
// The management API reads it to check that session on every call
// (ADR 036, amendment of 2026-11-25), so a token ends when its session does,
// unless it names a grant ([AccessTokenGrantClaim]).
const AccessTokenSessionClaim = "sid"

// AccessTokenGrantClaim names the lasting refresh grant a token its refresh
// issued stands on. The management API checks that grant, and not the
// session, on every call: such a token ends when its grant does, and
// outlives the session the grant was given in (ADR 082, amendment of
// 2026-12-03). A session-bound grant's tokens name only their session.
const AccessTokenGrantClaim = "grant_id"

// AccessToken is a verified access token a client presents for a person.
type AccessToken struct {
	// ProjectID is the project whose issuer signed the token: the person's
	// home project.
	ProjectID string
	TokenID   string
	UserID    string
	ClientID  string
	// Audience is what the token was issued for. The verifier does not judge
	// it: which audience a request needs depends on where it arrived.
	Audience []string
	// Scopes are the scopes the token was issued with: a ceiling on what the
	// person's own grants allow, never a grant.
	Scopes []string
	// ExpiresAt is the token's own expiry.
	ExpiresAt time.Time
	// Session is the active session a token that names no grant was issued
	// in, and nil for one that names a grant.
	Session *domain.Session
	// GrantID is the refresh grant the token stands on, empty for a token
	// that stands on its session.
	GrantID string
}

// SessionToken is the credential a handler reads as a session cookie's: the
// same person. A token that stands on its session gives that session's
// token. One that stands on a grant gives a token that names no session and
// ends with the access token: an operation that needs a session, or a recent
// sign-in in one, refuses it.
func (t *AccessToken) SessionToken() *domain.Token {
	if t.Session == nil {
		grantID, expiresAt := t.GrantID, t.ExpiresAt
		return &domain.Token{
			ProjectID:     t.ProjectID,
			TokenID:       t.TokenID,
			UserID:        t.UserID,
			Type:          domain.TokenTypeOIDCAccessToken,
			OIDCSessionID: &grantID,
			ExpiresAt:     &expiresAt,
		}
	}
	sessionID := t.Session.ID
	expiresAt := t.Session.ExpiresAt
	return &domain.Token{
		ProjectID: t.ProjectID,
		TokenID:   t.Session.TokenID,
		UserID:    t.UserID,
		Type:      domain.TokenTypeSessionToken,
		SessionID: &sessionID,
		CreatedAt: t.Session.CreatedAt,
		ExpiresAt: &expiresAt,
	}
}

// AccessTokenVerifier verifies the access tokens of one issuer.
type AccessTokenVerifier interface {
	// Verify checks token's signature, type, issuer and expiry. A token that
	// names a grant needs that grant to exist for its subject and client and
	// its subject to be an active user; any other token needs the session it
	// names to be active and to belong to its subject. A token it refuses is
	// [domain.ErrInvalidToken], and one whose grant or session ended is
	// [domain.ErrTokenRevoked]. Any other error is a server fault: the
	// verifier could not decide.
	Verify(ctx context.Context, token string) (*AccessToken, error)
}

type accessTokenVerifier struct {
	keys      KeyService
	db        StatementPool
	projectID string
	issuer    string
	now       func() time.Time
}

// NewAccessTokenVerifier verifies the access tokens projectID's issuer
// signs. issuer is the exact `iss` they carry. The keys are the project's
// own, so another project's token cannot pass as one of these, whatever
// issuer it names.
func NewAccessTokenVerifier(keys KeyService, db StatementPool, projectID, issuer string) AccessTokenVerifier {
	return &accessTokenVerifier{keys: keys, db: db, projectID: projectID, issuer: issuer, now: time.Now}
}

// accessTokenClaims are the claims the token endpoint signs
// ([AuthRequestService.RedeemCode]).
type accessTokenClaims struct {
	Issuer    string           `json:"iss"`
	Subject   string           `json:"sub"`
	Audience  jwt.Audience     `json:"aud"`
	Expiry    *jwt.NumericDate `json:"exp"`
	ID        string           `json:"jti"`
	ClientID  string           `json:"client_id"`
	Scope     string           `json:"scope"`
	SessionID string           `json:"sid"`
	GrantID   string           `json:"grant_id"`
}

// accessTokenAlgorithms are the algorithms a project's token signing key may
// use (ADR 082 §7). A token that names another is refused before any key is
// read.
var accessTokenAlgorithms = []jose.SignatureAlgorithm{jose.EdDSA}

// Verify implements [AccessTokenVerifier].
func (v *accessTokenVerifier) Verify(ctx context.Context, token string) (_ *AccessToken, err error) {
	ctx, end := startSpan(ctx, "AccessTokenVerifier.Verify")
	defer end(&err)
	start := time.Now()
	defer func() {
		metrics.RecordCredentialValidation(ctx, credentialResult(err), time.Since(start))
	}()

	parsed, err := jwt.ParseSigned(token, accessTokenAlgorithms)
	if err != nil {
		return nil, domain.ErrInvalidToken().WithParent(err)
	}
	if len(parsed.Headers) != 1 {
		return nil, domain.ErrInvalidToken()
	}
	header := parsed.Headers[0]
	if typ, _ := header.ExtraHeaders[jose.HeaderType].(string); !strings.EqualFold(strings.TrimPrefix(typ, "application/"), AccessTokenType) {
		return nil, domain.ErrInvalidToken()
	}

	keys, err := v.keys.GetProjectPublicSigningKeys(ctx, v.projectID, domain.SigningKeyPurposeToken)
	if err != nil {
		return nil, verifierFault(err, "failed to read the issuer's signing keys")
	}
	index := slices.IndexFunc(keys, func(key jose.JSONWebKey) bool { return key.KeyID != "" && key.KeyID == header.KeyID })
	if index < 0 {
		return nil, domain.ErrInvalidToken()
	}
	var claims accessTokenClaims
	if err := parsed.Claims(keys[index].Key, &claims); err != nil {
		return nil, domain.ErrInvalidToken().WithParent(err)
	}
	now := v.now()
	switch {
	case claims.Issuer != v.issuer,
		claims.Subject == "",
		claims.SessionID == "" && claims.GrantID == "",
		claims.Expiry == nil || !now.Before(claims.Expiry.Time()):
		return nil, domain.ErrInvalidToken()
	}

	verified := &AccessToken{
		ProjectID: v.projectID,
		TokenID:   claims.ID,
		UserID:    claims.Subject,
		ClientID:  claims.ClientID,
		Audience:  claims.Audience,
		Scopes:    strings.Fields(claims.Scope),
		ExpiresAt: claims.Expiry.Time(),
	}
	revocation := metrics.RevocationError
	defer func() { metrics.RecordRevocationCheck(ctx, revocation) }()
	if claims.GrantID != "" {
		active, err := v.grantActive(ctx, claims, now)
		if err != nil {
			return nil, err
		}
		if !active {
			revocation = metrics.RevocationRevoked
			return nil, domain.ErrTokenRevoked()
		}
		revocation = metrics.RevocationActive
		verified.GrantID = claims.GrantID
		return verified, nil
	}

	session, err := v.db.Statements().GetSessionByID(ctx, v.projectID, claims.SessionID)
	if errors.Is(err, domain.ErrSessionNotFound()) {
		revocation = metrics.RevocationRevoked
		return nil, domain.ErrTokenRevoked()
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		revocation = metrics.RevocationRevoked
		return nil, domain.ErrTokenRevoked()
	}
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's session")
	}
	if session.State() != domain.SessionStateActive || session.UserID == nil || *session.UserID != claims.Subject ||
		(!session.ExpiresAt.IsZero() && !now.Before(session.ExpiresAt)) {
		revocation = metrics.RevocationRevoked
		return nil, domain.ErrTokenRevoked()
	}
	revocation = metrics.RevocationActive
	verified.Session = session
	return verified, nil
}

// grantActive reports whether the grant a token names still stands for the
// token's subject and client, and the subject is an active user: what a
// refresh of that grant would ask (refresh), checked on every call so a
// revoked consent, a password set or a deactivated user ends the grant's
// access tokens with it.
func (v *accessTokenVerifier) grantActive(ctx context.Context, claims accessTokenClaims, now time.Time) (bool, error) {
	stmts := v.db.Statements()
	grant, err := stmts.GetRefreshGrant(ctx, v.projectID, claims.GrantID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return false, nil
	}
	if err != nil {
		return false, verifierFault(err, "failed to read the token's grant")
	}
	// Only a lasting grant's refresh names the grant; a session-bound grant
	// never stands in for its session.
	if !grant.Lasting || grant.UserID != claims.Subject || grant.ClientID != claims.ClientID || !now.Before(grant.ExpiresAt) {
		return false, nil
	}
	user, err := activeUser(ctx, stmts, v.projectID, claims.Subject)
	if err != nil {
		return false, verifierFault(err, "failed to read the token's user")
	}
	return user != nil, nil
}

// verifierFault keeps a failure a failure: a store that is unavailable
// answers 503 and anything else 500, never a refusal, which would tell a
// client its token is dead during an outage.
func verifierFault(err error, message string) error {
	if mapped := mapStorageError(err); mapped != err {
		return mapped
	}
	if e, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(e) {
		return err
	}
	return domain.ErrInternal(err).WithMessage(message)
}

var _ AccessTokenVerifier = (*accessTokenVerifier)(nil)
