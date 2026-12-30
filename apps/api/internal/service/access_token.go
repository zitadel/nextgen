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
// (ADR 036, amendment of 2026-11-25), so a token issued without a refresh
// grant ends when its session does.
const AccessTokenSessionClaim = "sid"

// AccessTokenGrantClaim names the refresh grant an access token was issued
// from. The API checks that grant and its user instead of the session, so
// the token outlives its session as the grant does, and ends with the grant
// (ADR 082, amendment of 2026-12-03).
const AccessTokenGrantClaim = "grant_id"

// AccessTokenDelegationClaim names the delegation a token issued on an
// identity assertion (ID-JAG) stands on: such a token names no session, and
// ends when its delegation does.
const AccessTokenDelegationClaim = "delegation_id"

// AccessToken is a verified access token a client presents for a person.
type AccessToken struct {
	// ProjectID is the project whose issuer signed the token: the person's
	// home project.
	ProjectID string
	// Issuer is the `iss` the token carries: one of the project's issuers.
	Issuer   string
	TokenID  string
	UserID   string
	ClientID string
	// Audience is what the token was issued for. The verifier does not judge
	// it: which audience a request needs depends on where it arrived.
	Audience []string
	// Scopes are the scopes the token was issued with: a ceiling on what the
	// person's own grants allow, never a grant.
	Scopes []string
	// GrantID is the refresh grant the token was issued from, empty for a
	// token issued without one.
	GrantID string
	// DelegationID is the id_jag delegation a token issued on an identity
	// assertion (ID-JAG) stands on, empty for any other token. No person
	// signed in for such a token: it has no session.
	DelegationID string
	// KeyThumbprint is the thumbprint of the key the token is bound to
	// (`cnf.jkt`, RFC 9449 §6.1), empty for a bearer token. The verifier does
	// not judge it: whoever read the request knows which key it proved.
	KeyThumbprint string
	// Session is the session the token was issued in while it is active. It
	// is nil for a token from a grant whose session has ended, and for one
	// issued on an identity assertion.
	Session *domain.Session
	// User is the token's subject as the verifier read it: active, with all
	// its attributes.
	User *domain.User
}

// SessionToken is the token of the session the access token was issued in,
// as a handler reads a session cookie's: the same person, in the same
// session.
//
// A token from a grant whose session has ended stands in no session: it
// names its own id and none, so nothing that needs a live session, such as
// creating a personal access token, takes it for one.
func (t *AccessToken) SessionToken() *domain.Token {
	if t.Session == nil {
		return &domain.Token{
			ProjectID: t.ProjectID,
			TokenID:   t.TokenID,
			UserID:    t.UserID,
			Type:      domain.TokenTypeOIDCAccessToken,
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

// AccessTokenVerifier verifies the access tokens of one issuer, or of any
// issuer of one project ([NewAccessTokenVerifier]).
type AccessTokenVerifier interface {
	// Verify checks token's signature, type, issuer and expiry, and that its
	// grant still stands and its subject is active, or, for a token issued
	// without a grant, that its session is active and belongs to its subject.
	// A token issued on an identity assertion names neither: its id_jag
	// delegation must stand and its subject be active. A token it refuses is
	// [domain.ErrInvalidToken], and one whose grant, session, delegation or
	// user ended is [domain.ErrTokenRevoked]. Any other error is a server
	// fault: the verifier could not decide. The caller checks that a token
	// bound to a key ([AccessToken.KeyThumbprint]) came with a proof of it.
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
// issuer it names. An empty issuer takes a token from any of the project's
// issuers: a customer project has one per origin that serves its login,
// and the signature already says the project issued it.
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
	// DelegationID is set, in place of sid, on a token issued on an
	// identity assertion.
	DelegationID string `json:"delegation_id"`
	Confirmation struct {
		KeyThumbprint string `json:"jkt"`
	} `json:"cnf"`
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
	case claims.Issuer == "",
		v.issuer != "" && claims.Issuer != v.issuer,
		claims.Subject == "",
		// A token stands on a session, or on a delegation, never both.
		(claims.SessionID == "") == (claims.DelegationID == ""),
		claims.DelegationID != "" && claims.GrantID != "",
		claims.Expiry == nil || !now.Before(claims.Expiry.Time()):
		return nil, domain.ErrInvalidToken()
	}

	revocation := metrics.RevocationError
	defer func() { metrics.RecordRevocationCheck(ctx, revocation) }()
	var (
		session *domain.Session
		user    *domain.User
	)
	switch {
	case claims.DelegationID != "":
		user, err = v.assertionStands(ctx, claims, now)
	case claims.GrantID != "":
		session, user, err = v.grantSession(ctx, claims, now)
	default:
		session, user, err = v.session(ctx, claims, now)
	}
	// err is checked first: building the sentinel captures a stack where
	// stack traces are on, and a valid token must not pay for one (ADR 030).
	if err != nil && errors.Is(err, domain.ErrTokenRevoked()) {
		revocation = metrics.RevocationRevoked
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	revocation = metrics.RevocationActive

	return &AccessToken{
		ProjectID:     v.projectID,
		Issuer:        claims.Issuer,
		TokenID:       claims.ID,
		UserID:        claims.Subject,
		ClientID:      claims.ClientID,
		Audience:      claims.Audience,
		Scopes:        strings.Fields(claims.Scope),
		GrantID:       claims.GrantID,
		Session:       session,
		DelegationID:  claims.DelegationID,
		User:          user,
		KeyThumbprint: claims.Confirmation.KeyThumbprint,
	}, nil
}

// assertionStands checks what a token issued on an identity assertion stands
// on, on every call: its delegation is an id_jag one of its user and client,
// neither revoked nor expired, and its user is active. A new revision of
// the Cross App Access connection it was granted on revokes the delegation.
func (v *accessTokenVerifier) assertionStands(ctx context.Context, claims accessTokenClaims, now time.Time) (*domain.User, error) {
	stmts := v.db.Statements()
	delegation, userActive, err := stmts.GetDelegationForVerification(ctx, v.projectID, claims.DelegationID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrTokenRevoked()
	}
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's delegation")
	}
	if delegation.Type != domain.DelegationTypeIDJAG || delegation.UserID != claims.Subject ||
		delegation.ClientID != claims.ClientID || !delegation.Active(now) || !userActive {
		return nil, domain.ErrTokenRevoked()
	}
	user, err := activeUser(ctx, stmts, v.projectID, claims.Subject)
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's user")
	}
	if user == nil {
		return nil, domain.ErrTokenRevoked()
	}
	return user, nil
}

// session checks the session a token issued without a grant names: it ends
// the token when it ends. Its user must be active too, since deactivating a
// user ends none of their sessions. It returns the session and the user.
func (v *accessTokenVerifier) session(ctx context.Context, claims accessTokenClaims, now time.Time) (*domain.Session, *domain.User, error) {
	stmts := v.db.Statements()
	session, err := stmts.GetSessionByID(ctx, v.projectID, claims.SessionID)
	if err != nil && errors.Is(err, domain.ErrSessionNotFound()) {
		return nil, nil, domain.ErrTokenRevoked()
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil, domain.ErrTokenRevoked()
	}
	if err != nil {
		return nil, nil, verifierFault(err, "failed to read the token's session")
	}
	if !sessionLasts(session, claims.Subject, now) {
		return nil, nil, domain.ErrTokenRevoked()
	}
	user, err := activeUser(ctx, stmts, v.projectID, claims.Subject)
	if err != nil {
		return nil, nil, verifierFault(err, "failed to read the token's user")
	}
	if user == nil {
		return nil, nil, domain.ErrTokenRevoked()
	}
	return session, user, nil
}

// grantSession checks the grant a token names: it still stands, is the
// token's, has not expired, and its user is active (ADR 082, amendment of
// 2026-12-03). The session the token was issued in ends nothing; it is
// returned while it is active, so the token stands in it as before, and nil
// once it has ended. The user is returned beside it.
func (v *accessTokenVerifier) grantSession(ctx context.Context, claims accessTokenClaims, now time.Time) (*domain.Session, *domain.User, error) {
	stmts := v.db.Statements()
	res, err := stmts.GetRefreshGrantForVerification(ctx, v.projectID, claims.GrantID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil, domain.ErrTokenRevoked()
	}
	if err != nil {
		return nil, nil, verifierFault(err, "failed to read the token's grant")
	}
	grant := res.Grant
	if grant.UserID != claims.Subject || grant.ClientID != claims.ClientID || grant.SessionID != claims.SessionID ||
		!now.Before(grant.ExpiresAt) || !res.UserActive {
		return nil, nil, domain.ErrTokenRevoked()
	}
	user, err := activeUser(ctx, stmts, v.projectID, claims.Subject)
	if err != nil {
		return nil, nil, verifierFault(err, "failed to read the token's user")
	}
	if user == nil {
		return nil, nil, domain.ErrTokenRevoked()
	}
	if res.Session == nil || !res.SessionActive || !sessionHeaderLasts(res.Session, claims.Subject, now) {
		return nil, user, nil
	}
	return res.Session, user, nil
}

// sessionHeaderLasts reports whether a lightweight session header (whose
// verified-check existence was checked in SQL) belongs to userID and has not
// expired at now.
func sessionHeaderLasts(session *domain.Session, userID string, now time.Time) bool {
	return session.UserID != nil && *session.UserID == userID &&
		(session.ExpiresAt.IsZero() || now.Before(session.ExpiresAt))
}

// sessionLasts reports whether session is an active session of userID at now.
func sessionLasts(session *domain.Session, userID string, now time.Time) bool {
	return session.State() == domain.SessionStateActive && session.UserID != nil && *session.UserID == userID &&
		(session.ExpiresAt.IsZero() || now.Before(session.ExpiresAt))
}

// verifierFault keeps a failure a failure: a store that is unavailable
// answers 503 and anything else 500, never a refusal, which would tell a
// client its token is dead during an outage.
func verifierFault(err error, message string) error {
	err = mapStorageError(err)
	if e, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(e) {
		return err
	}
	return domain.ErrInternal(err).WithMessage(message)
}

var _ AccessTokenVerifier = (*accessTokenVerifier)(nil)
