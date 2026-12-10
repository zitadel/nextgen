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

// AccessTokenDelegationClaim names the delegation a token was issued under
// (agent-authority contracts §1): the token ends when the delegation does.
const AccessTokenDelegationClaim = "delegation_id"

// AccessTokenAppSubjectClaim carries the application's own id of the user
// (docs/design/api/on-ramp.md §2): on a token for an API of an application
// that vouched for or imported the user, the subject of the user's
// `app:<slug>` identity link.
const AccessTokenAppSubjectClaim = "app_sub"

// AccessTokenActorClaim names who acts for the token's subject (RFC 8693
// §4.1), nested for each exchange of a chain.
const AccessTokenActorClaim = "act"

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
	// GrantID is the refresh grant the token was issued from, empty for a
	// token issued without one.
	GrantID string
	// DelegationID is the delegation the token was issued under, and
	// Grantor the user who granted it; both empty for none.
	DelegationID string
	Grantor      string
	// Actor is who acts for the user, nil when the client acts as itself
	// for the person who signed in.
	Actor *domain.Actor
	// Asserted reports that the token was issued on an identity assertion
	// (ID-JAG): no person signed in for it, and it stands on its id_jag
	// delegation alone.
	Asserted bool
	// Session is the session the token was issued in while it is active. It
	// is nil for a token from a grant whose session has ended, and for one
	// issued on an identity assertion, which has none.
	Session *domain.Session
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

// AccessTokenVerifier verifies the access tokens of one issuer.
type AccessTokenVerifier interface {
	// Verify checks token's signature, type, issuer and expiry, and that the
	// grant it names still stands and its subject is active, or, for a token
	// issued without a grant, that the session it names is active and belongs
	// to its subject. A token issued on an identity assertion names neither:
	// its id_jag delegation must stand and its subject be active. A token
	// it refuses is [domain.ErrInvalidToken], and one
	// whose grant or session ended is [domain.ErrTokenRevoked]. Any other error is a server fault: the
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
	// DelegationID is set on a token issued under a delegation: a token
	// exchange (with Actor), an identity assertion grant or a consent.
	DelegationID string        `json:"delegation_id"`
	Actor        *domain.Actor `json:"act"`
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

	claims, err := parseAccessToken(ctx, v.keys, v.projectID, token)
	if err != nil {
		return nil, err
	}
	now := v.now()
	switch {
	case claims.Issuer != v.issuer,
		claims.Subject == "",
		claims.SessionID == "" && !assertionClaims(claims),
		claims.Expiry == nil || !now.Before(claims.Expiry.Time()):
		return nil, domain.ErrInvalidToken()
	}

	revocation := metrics.RevocationError
	defer func() { metrics.RecordRevocationCheck(ctx, revocation) }()
	var (
		session    *domain.Session
		delegation *domain.Delegation
	)
	switch {
	case claims.SessionID == "":
		// A token issued on an identity assertion stands in no session:
		// its id_jag delegation and its user are checked instead.
		delegation, err = assertionStands(ctx, v.db, v.projectID, claims, now)
	case claims.GrantID != "":
		session, err = v.grantSession(ctx, claims, now)
	default:
		session, err = v.session(ctx, claims, now)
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
	if delegation == nil {
		delegation, err = liveDelegation(ctx, v.db, v.projectID, claims, now)
	}
	if err != nil && errors.Is(err, domain.ErrTokenRevoked()) {
		revocation = metrics.RevocationRevoked
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	revocation = metrics.RevocationActive

	verified := &AccessToken{
		ProjectID:    v.projectID,
		TokenID:      claims.ID,
		UserID:       claims.Subject,
		ClientID:     claims.ClientID,
		Audience:     claims.Audience,
		Scopes:       strings.Fields(claims.Scope),
		GrantID:      claims.GrantID,
		DelegationID: claims.DelegationID,
		Actor:        claims.Actor,
		Asserted:     claims.SessionID == "",
		Session:      session,
	}
	if delegation != nil {
		verified.Grantor = delegation.Grantor
	}
	return verified, nil
}

// parseAccessToken checks token's type and signature with one of the
// project's token signing keys and returns its claims. Whatever fails is
// [domain.ErrInvalidToken], except reading the keys, which is a fault.
func parseAccessToken(ctx context.Context, keyService KeyService, projectID, token string) (accessTokenClaims, error) {
	parsed, err := jwt.ParseSigned(token, accessTokenAlgorithms)
	if err != nil {
		return accessTokenClaims{}, domain.ErrInvalidToken().WithParent(err)
	}
	if len(parsed.Headers) != 1 {
		return accessTokenClaims{}, domain.ErrInvalidToken()
	}
	header := parsed.Headers[0]
	if typ, _ := header.ExtraHeaders[jose.HeaderType].(string); !strings.EqualFold(strings.TrimPrefix(typ, "application/"), AccessTokenType) {
		return accessTokenClaims{}, domain.ErrInvalidToken()
	}
	keys, err := keyService.GetProjectPublicSigningKeys(ctx, projectID, domain.SigningKeyPurposeToken)
	if err != nil {
		return accessTokenClaims{}, verifierFault(err, "failed to read the issuer's signing keys")
	}
	index := slices.IndexFunc(keys, func(key jose.JSONWebKey) bool { return key.KeyID != "" && key.KeyID == header.KeyID })
	if index < 0 {
		return accessTokenClaims{}, domain.ErrInvalidToken()
	}
	var claims accessTokenClaims
	if err := parsed.Claims(keys[index].Key, &claims); err != nil {
		return accessTokenClaims{}, domain.ErrInvalidToken().WithParent(err)
	}
	return claims, nil
}

// liveDelegation checks the delegation a token names, when it names one: it
// is the token's, of its user and client, and neither revoked nor expired.
// A dead one is [domain.ErrTokenRevoked] whose parent is
// [domain.ErrDelegationNotActive], so a decision can name why it denies.
func liveDelegation(ctx context.Context, db StatementPool, projectID string, claims accessTokenClaims, now time.Time) (*domain.Delegation, error) {
	if claims.DelegationID == "" {
		return nil, nil
	}
	delegation, err := db.Statements().GetDelegation(ctx, projectID, claims.DelegationID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrTokenRevoked().WithParent(domain.ErrDelegationNotActive())
	}
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's delegation")
	}
	if delegation.UserID != claims.Subject || delegation.ClientID != claims.ClientID || !delegation.Active(now) {
		return nil, domain.ErrTokenRevoked().WithParent(domain.ErrDelegationNotActive())
	}
	return delegation, nil
}

// session checks the session a token issued without a grant names: it ends
// the token when it ends.
func (v *accessTokenVerifier) session(ctx context.Context, claims accessTokenClaims, now time.Time) (*domain.Session, error) {
	session, err := v.db.Statements().GetSessionByID(ctx, v.projectID, claims.SessionID)
	if err != nil && errors.Is(err, domain.ErrSessionNotFound()) {
		return nil, domain.ErrTokenRevoked()
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrTokenRevoked()
	}
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's session")
	}
	if !sessionLasts(session, claims.Subject, now) {
		return nil, domain.ErrTokenRevoked()
	}
	return session, nil
}

// grantSession checks the grant a token names: it still stands, is the
// token's, has not expired, and its user is active (ADR 082, amendment of
// 2026-12-03). The session the token was issued in ends nothing; it is
// returned while it is active, so the token stands in it as before, and nil
// once it has ended.
func (v *accessTokenVerifier) grantSession(ctx context.Context, claims accessTokenClaims, now time.Time) (*domain.Session, error) {
	stmts := v.db.Statements()
	grant, err := stmts.GetRefreshGrant(ctx, v.projectID, claims.GrantID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrTokenRevoked()
	}
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's grant")
	}
	if grant.UserID != claims.Subject || grant.ClientID != claims.ClientID || grant.SessionID != claims.SessionID ||
		!now.Before(grant.ExpiresAt) {
		return nil, domain.ErrTokenRevoked()
	}
	user, err := activeUser(ctx, stmts, v.projectID, claims.Subject)
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's user")
	}
	if user == nil {
		return nil, domain.ErrTokenRevoked()
	}
	session, err := stmts.GetSessionByID(ctx, v.projectID, claims.SessionID)
	if err != nil && errors.Is(err, domain.ErrSessionNotFound()) {
		return nil, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil
	}
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's session")
	}
	if !sessionLasts(session, claims.Subject, now) {
		return nil, nil
	}
	return session, nil
}

// assertionClaims reports whether claims are those of a token issued on an
// identity assertion (agent-authority contracts §2): a user's, under a
// delegation, with no session, refresh grant or actor.
func assertionClaims(claims accessTokenClaims) bool {
	return claims.SessionID == "" && claims.GrantID == "" && claims.DelegationID != "" && claims.Actor == nil &&
		claims.Subject != "" && claims.Subject != claims.ClientID
}

// assertionStands checks what a token issued on an identity assertion
// stands on, on every call: its delegation is an id_jag one, and its user
// is active. The delegation's own liveness is [liveDelegation]'s.
func assertionStands(ctx context.Context, db StatementPool, projectID string, claims accessTokenClaims, now time.Time) (*domain.Delegation, error) {
	delegation, err := liveDelegation(ctx, db, projectID, claims, now)
	if err != nil {
		return nil, err
	}
	if delegation.Type != domain.DelegationTypeIDJAG {
		return nil, domain.ErrInvalidToken()
	}
	user, err := activeUser(ctx, db.Statements(), projectID, claims.Subject)
	if err != nil {
		return nil, verifierFault(err, "failed to read the token's user")
	}
	if user == nil {
		return nil, domain.ErrTokenRevoked()
	}
	return delegation, nil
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
	if mapped := mapStorageError(err); mapped != err {
		return mapped
	}
	if e, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(e) {
		return err
	}
	return domain.ErrInternal(err).WithMessage(message)
}

var _ AccessTokenVerifier = (*accessTokenVerifier)(nil)

// ProjectAccessToken is a verified access token of any of a project's
// issuers, as an API's backend presents it for a decision: a user's, a
// token an agent got for a user by exchange, or a client's own.
type ProjectAccessToken struct {
	ProjectID string
	TokenID   string
	Issuer    string
	// Subject is the token's sub: the user, or for a client's own token
	// (client_credentials) the client.
	Subject string
	// UserID is the user the token acts for, empty for a client's own token.
	UserID   string
	ClientID string
	Audience []string
	Scopes   []string
	// SessionID and GrantID are the session the token was issued in and the
	// refresh grant it came from; empty for a client's own token.
	SessionID string
	GrantID   string
	// DelegationID is the delegation the token was issued under, Grantor
	// the user who granted it, and Actor who acts for the user; empty when
	// nobody acts for anyone.
	DelegationID string
	Grantor      string
	Actor        *domain.Actor
}

// Delegated reports whether someone acts for the token's user.
func (t *ProjectAccessToken) Delegated() bool {
	return t.Actor != nil || t.DelegationID != ""
}

// ProjectTokenVerifier verifies the access tokens of every issuer of a
// project, with the project's signing keys: iss is copied by an exchange
// and differs by origin, so it is read, not judged.
type ProjectTokenVerifier interface {
	// Verify checks token's signature, type and expiry and that what it was
	// issued under still stands: its session or grant for a user's token,
	// and its delegation when it names one. A client's own token stands
	// until it expires. A token it refuses is [domain.ErrInvalidToken]; one
	// whose session or grant ended is [domain.ErrTokenRevoked]; one whose
	// delegation was revoked or expired is [domain.ErrTokenRevoked] that is
	// also [domain.ErrDelegationNotActive]. Any other error is a fault.
	Verify(ctx context.Context, projectID, token string) (*ProjectAccessToken, error)
}

type projectTokenVerifier struct {
	keys KeyService
	db   StatementPool
	now  func() time.Time
}

// NewProjectTokenVerifier verifies the access tokens of any project's
// issuers.
func NewProjectTokenVerifier(keys KeyService, db StatementPool) ProjectTokenVerifier {
	return &projectTokenVerifier{keys: keys, db: db, now: time.Now}
}

// Verify implements [ProjectTokenVerifier].
func (v *projectTokenVerifier) Verify(ctx context.Context, projectID, token string) (_ *ProjectAccessToken, err error) {
	ctx, end := startSpan(ctx, "ProjectTokenVerifier.Verify")
	defer end(&err)

	verified, _, err := v.verify(ctx, projectID, token)
	if err != nil {
		return nil, err
	}
	return verified, nil
}

// verify is Verify that also answers the session the token stands in, nil
// for a client's own token and for a grant's token whose session ended. When
// only the token's delegation has ended, it answers the token and its
// session with the error, so a decision can still name who asked.
func (v *projectTokenVerifier) verify(ctx context.Context, projectID, token string) (*ProjectAccessToken, *domain.Session, error) {
	claims, err := parseAccessToken(ctx, v.keys, projectID, token)
	if err != nil {
		return nil, nil, err
	}
	now := v.now()
	if claims.Subject == "" || claims.ClientID == "" || claims.Expiry == nil || !now.Before(claims.Expiry.Time()) {
		return nil, nil, domain.ErrInvalidToken()
	}
	verified := &ProjectAccessToken{
		ProjectID:    projectID,
		TokenID:      claims.ID,
		Issuer:       claims.Issuer,
		Subject:      claims.Subject,
		ClientID:     claims.ClientID,
		Audience:     claims.Audience,
		Scopes:       strings.Fields(claims.Scope),
		SessionID:    claims.SessionID,
		GrantID:      claims.GrantID,
		DelegationID: claims.DelegationID,
		Actor:        claims.Actor,
	}
	if claims.SessionID == "" {
		switch {
		// A client's own token names no session; it acts for nobody.
		case claims.Subject == claims.ClientID && claims.GrantID == "" && claims.DelegationID == "" && claims.Actor == nil:
			return verified, nil, nil
		// A token issued on an identity assertion names a user and no
		// session: its id_jag delegation stands in for one.
		case assertionClaims(claims):
			verified, err := v.assertionToken(ctx, projectID, claims, verified, now)
			return verified, nil, err
		}
		return nil, nil, domain.ErrInvalidToken()
	}
	verified.UserID = claims.Subject
	checker := &accessTokenVerifier{keys: v.keys, db: v.db, projectID: projectID, now: v.now}
	var session *domain.Session
	if claims.GrantID != "" {
		session, err = checker.grantSession(ctx, claims, now)
	} else {
		session, err = checker.session(ctx, claims, now)
	}
	if err != nil {
		return nil, nil, err
	}
	delegation, err := liveDelegation(ctx, v.db, projectID, claims, now)
	if err != nil {
		if errors.Is(err, domain.ErrDelegationNotActive()) {
			return verified, session, err
		}
		return nil, nil, err
	}
	if delegation != nil {
		verified.Grantor = delegation.Grantor
	}
	return verified, session, nil
}

// assertionToken checks a token issued on an identity assertion: its
// delegation is an id_jag one that stands, and its user is active. When the
// delegation has ended it answers the token with the error, as verify does.
func (v *projectTokenVerifier) assertionToken(ctx context.Context, projectID string, claims accessTokenClaims, verified *ProjectAccessToken, now time.Time) (*ProjectAccessToken, error) {
	delegation, err := assertionStands(ctx, v.db, projectID, claims, now)
	if err != nil {
		if errors.Is(err, domain.ErrDelegationNotActive()) {
			// As for a session's token: the token still names who asked.
			verified.UserID = claims.Subject
			return verified, err
		}
		return nil, err
	}
	verified.UserID = claims.Subject
	verified.Grantor = delegation.Grantor
	return verified, nil
}

var _ ProjectTokenVerifier = (*projectTokenVerifier)(nil)
