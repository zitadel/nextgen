package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/oidc/v3/pkg/crypto"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// IssuedTokens are what the token endpoint answers a grant with.
type IssuedTokens struct {
	AccessToken string
	// ExpiresIn is the access token's lifetime.
	ExpiresIn time.Duration
	// RefreshToken is empty for a grant that has none.
	RefreshToken string
	// Scopes are the scopes the answer names: the access token's, and
	// `offline_access` beside a refresh token.
	Scopes []string
}

// RefreshService renews the grants clients hold refresh tokens for (ADR 037,
// ADR 082 §2).
type RefreshService interface {
	// Open reads the refresh token a client presents at the project's token
	// endpoint, without using it. Text that is no refresh token of the
	// project is [domain.ErrRefreshTokenInvalid].
	Open(ctx context.Context, projectID, sealed string) (*domain.RefreshToken, error)
	// Refresh answers a refresh token with a new access token and the
	// refresh token that replaces it, writing auth.token.issued. The token
	// a rotation replaced gets the current one again for
	// [domain.RefreshTokenReuseGrace]; any older token ends the grant and
	// writes auth.token.revoked. A grant whose user is no longer active ends
	// too, and so does a session-bound grant whose session is no longer
	// active. A lasting grant does not ask its session (ADR 082, amendment
	// of 2026-12-03): the access token its refresh issues names the grant,
	// which the API checks on every call ([AccessTokenVerifier]), where a
	// session-bound grant's names its session. Every refusal is [domain.ErrRefreshTokenInvalid],
	// except a scope the grant does not hold, which is
	// [domain.ErrRefreshScopeNotGranted] and changes nothing.
	Refresh(ctx context.Context, input RefreshInput) (IssuedTokens, error)
}

// RefreshInput is a refresh token and what the caller may do with it.
type RefreshInput struct {
	// Token is what [RefreshService.Open] read.
	Token *domain.RefreshToken
	// ClientID is the client the caller authenticated.
	ClientID string
	// Defined are the scopes the grant's API defines now. A granted scope
	// that is no longer among them drops out of the grant, and no refresh
	// brings it back (ADR 081 §10).
	Defined []string
	// Requested narrows this answer's access token to some of the granted
	// scopes (RFC 6749 §6). Empty asks for all of them.
	Requested []string
}

// refreshGrantEntity is the entity type of the events a grant's start and
// end write. A rotation writes the event of the access token it issues.
const refreshGrantEntity = "refresh_grant"

type refreshService struct {
	db   StatementPool
	keys KeyService
}

func NewRefreshService(db StatementPool, keys KeyService) RefreshService {
	return &refreshService{db: db, keys: keys}
}

// Open implements [RefreshService].
func (s *refreshService) Open(ctx context.Context, projectID, sealed string) (_ *domain.RefreshToken, err error) {
	ctx, end := startSpan(ctx, "RefreshService.Open")
	defer end(&err)

	header, err := domain.DecodeStoredKeyJWEHeader(sealed)
	if err != nil {
		return nil, domain.ErrRefreshTokenInvalid().WithParent(err)
	}
	// The key is found by the id the caller sent, so it is checked to be the
	// project's token key: text another key sealed is no refresh token.
	key, err := s.keys.GetEncryptionKey(ctx, header.KeyID, header.EncryptionAlgorithm)
	if errors.Is(err, domain.ErrEncryptionKeyNotFound()) {
		return nil, domain.ErrRefreshTokenInvalid().WithParent(err)
	}
	if err != nil {
		return nil, err
	}
	if key.ProjectID != projectID || key.Purpose != domain.EncryptionKeyPurposeToken {
		return nil, domain.ErrRefreshTokenInvalid()
	}
	crypter, err := s.keys.GetCrypter(ctx, header.KeyID, header.EncryptionAlgorithm)
	if err != nil {
		return nil, err
	}
	token, err := domain.OpenRefreshToken(sealed, crypter)
	if err != nil {
		return nil, err
	}
	if token.ProjectID != projectID {
		return nil, domain.ErrRefreshTokenInvalid()
	}
	return token, nil
}

// Refresh implements [RefreshService].
func (s *refreshService) Refresh(ctx context.Context, input RefreshInput) (_ IssuedTokens, err error) {
	ctx, end := startSpan(ctx, "RefreshService.Refresh")
	defer end(&err)

	token := input.Token
	if token == nil {
		return IssuedTokens{}, domain.ErrInternal(nil).WithMessage("a refresh needs the token it was asked with")
	}
	signer, err := s.keys.GetProjectSigner(ctx, token.ProjectID, domain.SigningKeyPurposeToken, (&jose.SignerOptions{}).WithType("at+jwt"))
	if err != nil {
		return IssuedTokens{}, err
	}
	crypter, err := s.keys.GetProjectCrypter(ctx, token.ProjectID, domain.EncryptionKeyPurposeToken)
	if err != nil {
		return IssuedTokens{}, err
	}
	var (
		issued  IssuedTokens
		refusal error
	)
	if err := s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		issued, refusal = IssuedTokens{}, nil
		var err error
		issued, refusal, err = refresh(ctx, tx.Statements(), signer, crypter, input, time.Now())
		return err
	}); err != nil {
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return IssuedTokens{}, domain.ErrUnavailable().WithParent(err)
		}
		// A server fault the callback named already says what failed. Any
		// other domain error must not leave as a refusal, so it is wrapped.
		if _, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(err) {
			return IssuedTokens{}, err
		}
		return IssuedTokens{}, domain.ErrInternal(err).WithMessage("failed to refresh the grant")
	}
	if refusal != nil {
		return IssuedTokens{}, refusal
	}
	return issued, nil
}

// refresh is one attempt at Refresh, inside its transaction. A refusal
// returns a nil error, so what it wrote (an ended grant and its event)
// commits.
func refresh(ctx context.Context, stmts AllStatements, signer jose.Signer, encrypter op.Encrypter, input RefreshInput, now time.Time) (IssuedTokens, error, error) {
	token := input.Token
	invalid := domain.ErrRefreshTokenInvalid()
	// A rotation that lost against another request's reads the grant again:
	// its token is then the one that request just replaced.
	for attempt := 0; ; attempt++ {
		grant, err := stmts.GetRefreshGrant(ctx, token.ProjectID, token.GrantID)
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return IssuedTokens{}, invalid, nil
		}
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		// A token that names another client, user or session than its grant
		// was not issued for it. Nothing ends: the caller holds no token of
		// this grant.
		if input.ClientID != token.ClientID || grant.ClientID != token.ClientID ||
			grant.UserID != token.UserID || grant.SessionID != token.SessionID {
			return IssuedTokens{}, invalid, nil
		}
		use := grant.Use(token.TokenID, now)
		if use == domain.RefreshUseReused || now.After(grant.ExpiresAt) {
			return IssuedTokens{}, invalid, endRefreshGrant(ctx, stmts, grant)
		}
		stands, err := refreshGrantStands(ctx, stmts, grant, now)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		if !stands.ok {
			return IssuedTokens{}, invalid, endRefreshGrant(ctx, stmts, grant)
		}
		// The grant keeps the scopes its API still defines, and this answer
		// those of them the caller asks for.
		granted := slices.DeleteFunc(slices.Clone(token.Scopes), func(scope string) bool {
			return scope != oidc.ScopeOfflineAccess && !slices.Contains(input.Defined, scope)
		})
		answered := granted
		if len(input.Requested) > 0 {
			for _, scope := range input.Requested {
				if !slices.Contains(granted, scope) {
					return IssuedTokens{}, domain.ErrRefreshScopeNotGranted(), nil
				}
			}
			answered = slices.DeleteFunc(slices.Clone(granted), func(scope string) bool {
				return scope != oidc.ScopeOfflineAccess && !slices.Contains(input.Requested, scope)
			})
		}
		next := *token
		next.Scopes = granted
		next.TokenID = grant.TokenID
		if use == domain.RefreshUseCurrent {
			if next.TokenID, err = stmts.NewManagedID(string(domain.TokenPrefix)); err != nil {
				return IssuedTokens{}, nil, err
			}
			err = stmts.RotateRefreshGrant(ctx, grant.ProjectID, grant.ID, token.TokenID, next.TokenID, now, refreshExpiry(stands.session, now))
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok && attempt == 0 {
				continue
			}
			if err != nil {
				return IssuedTokens{}, nil, err
			}
		}
		refreshToken, err := next.Seal(encrypter)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		// A lasting grant's access token stands on the grant, a
		// session-bound grant's on its session and ends with it.
		issue := accessTokenGrant{
			Issuer:    token.Issuer,
			UserID:    token.UserID,
			SessionID: token.SessionID,
			ClientID:  token.ClientID,
			Resource:  token.Resource,
			Scopes:    domain.APIScopes(answered),
		}
		if grant.Lasting {
			issue.GrantID = grant.ID
		} else {
			issue.NotAfter = stands.session.ExpiresAt
		}
		accessToken, tokenID, expiresIn, err := signAccessToken(stmts, signer, issue, now)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		if err := emitAuthTokenIssued(ctx, stmts, token.ProjectID, tokenID, &token.SessionID, &token.UserID, domain.APIScopes(answered), token.ClientID); err != nil {
			return IssuedTokens{}, nil, err
		}
		return IssuedTokens{AccessToken: accessToken, ExpiresIn: expiresIn, RefreshToken: refreshToken, Scopes: answered}, nil, nil
	}
}

// startRefreshGrant stores a new grant for token and returns its first
// refresh token, writing auth.token.issued for the grant. It sets the
// token's grant and token ids. A lasting grant outlives session, the one it
// is given in; any other ends with it (ADR 082, amendment of 2026-12-03).
func startRefreshGrant(ctx context.Context, stmts AllStatements, encrypter op.Encrypter, token domain.RefreshToken, session *domain.Session, lasting bool, now time.Time) (string, error) {
	tokenID, err := stmts.NewManagedID(string(domain.TokenPrefix))
	if err != nil {
		return "", err
	}
	grant := &domain.RefreshGrant{
		ProjectID: token.ProjectID,
		TokenID:   tokenID,
		ClientID:  token.ClientID,
		UserID:    token.UserID,
		SessionID: token.SessionID,
		Lasting:   lasting,
	}
	if lasting {
		session = nil
	}
	grant.ExpiresAt = refreshExpiry(session, now)
	if err := stmts.CreateRefreshGrant(ctx, grant); err != nil {
		return "", err
	}
	token.GrantID, token.TokenID = grant.ID, tokenID
	sealed, err := token.Seal(encrypter)
	if err != nil {
		return "", err
	}
	actorType := domain.EventActorTypeHuman
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthTokenIssued,
		Category:   domain.EventCategoryAuth,
		ProjectID:  grant.ProjectID,
		EntityType: refreshGrantEntity,
		EntityID:   grant.ID,
		UserID:     grant.UserID,
		SessionID:  &grant.SessionID,
		ActorID:    &grant.UserID,
		ActorType:  &actorType,
		ClientID:   grant.ClientID,
		Payload:    domain.AuthTokenIssuedPayload{Scopes: token.Scopes, ClientID: grant.ClientID},
	}); err != nil {
		return "", err
	}
	return sealed, nil
}

// refreshExpiry is when a grant that issues a refresh token at now ends
// unless it is used again: after [domain.RefreshTokenTTL], an idle lifetime
// each rotation starts anew, or with session when that is sooner. A lasting
// grant passes no session, and a session whose ExpiresAt is zero never
// expires.
func refreshExpiry(session *domain.Session, now time.Time) time.Time {
	expiresAt := now.Add(domain.RefreshTokenTTL)
	if session != nil && !session.ExpiresAt.IsZero() && session.ExpiresAt.Before(expiresAt) {
		expiresAt = session.ExpiresAt
	}
	return expiresAt
}

// grantStanding is what refreshGrantStands found: whether the grant may be
// refreshed, and for a session-bound grant the active session it stands on.
type grantStanding struct {
	ok      bool
	session *domain.Session
}

// refreshGrantStands reports whether grant may still be refreshed: its user
// is active and, for a session-bound grant, the session it was given in is
// active and still the user's (ADR 082 §9). A lasting grant asks no session
// (ADR 082, amendment of 2026-12-03).
func refreshGrantStands(ctx context.Context, stmts AllStatements, grant *domain.RefreshGrant, now time.Time) (grantStanding, error) {
	var session *domain.Session
	if !grant.Lasting {
		var err error
		session, err = stmts.GetSessionByID(ctx, grant.ProjectID, grant.SessionID)
		if errors.Is(err, domain.ErrSessionNotFound()) {
			return grantStanding{}, nil
		}
		if err != nil {
			return grantStanding{}, err
		}
		if !sessionCarries(session, grant.UserID, now) {
			return grantStanding{}, nil
		}
	}
	user, err := activeUser(ctx, stmts, grant.ProjectID, grant.UserID)
	if err != nil || user == nil {
		return grantStanding{}, err
	}
	return grantStanding{ok: true, session: session}, nil
}

// consentStands reports whether a consent of userID for clientID and
// resource is stored, expired or not: the record that lists the client's
// grants to the person and lets them revoke the grants (listMyConsents,
// revokeMyConsent). A grant that starts while one stands lasts (ADR 082,
// amendment of 2026-12-03). A first-party client, which the consent step
// skips, leaves none, and nor does an answer that was not remembered.
func consentStands(ctx context.Context, stmts AllStatements, projectID, userID, clientID, resource string) (bool, error) {
	_, err := stmts.GetConsent(ctx, projectID, userID, clientID, resource)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// endRefreshGrant deletes the grant and writes auth.token.revoked for it.
func endRefreshGrant(ctx context.Context, stmts AllStatements, grant *domain.RefreshGrant) error {
	if err := stmts.DeleteRefreshGrant(ctx, grant.ProjectID, grant.ID); err != nil {
		return err
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthTokenRevoked,
		Category:   domain.EventCategoryAuth,
		ProjectID:  grant.ProjectID,
		EntityType: refreshGrantEntity,
		EntityID:   grant.ID,
		UserID:     grant.UserID,
		SessionID:  &grant.SessionID,
		ClientID:   grant.ClientID,
		Payload:    domain.AuthTokenRevokedPayload{},
	})
}

// endRefreshGrants deletes every grant of userID, whatever its client, and
// writes one auth.token.revoked that says why and how many ended; none when
// none did. The grants' access tokens end with them ([AccessTokenVerifier]).
func endRefreshGrants(ctx context.Context, stmts AllStatements, projectID, userID, reason string) error {
	ended, err := stmts.DeleteRefreshGrantsByUserID(ctx, projectID, userID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to end the user's OAuth grants")
	}
	if ended == 0 {
		return nil
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthTokenRevoked,
		Category:   domain.EventCategoryAuth,
		ProjectID:  projectID,
		EntityType: refreshGrantEntity,
		UserID:     userID,
		Payload: domain.AuthTokenRevokedPayload{
			Reason: reason,
			Type:   domain.AuthTokenRevokedTypeRefreshGrant,
			Count:  ended,
		},
	})
}

// accessTokenGrant is what an access token is signed for.
type accessTokenGrant struct {
	Issuer    string
	UserID    string
	SessionID string
	// GrantID is the refresh grant a refresh issues the token from. A token
	// that names one stands on that grant and not on the session.
	GrantID  string
	ClientID string
	// Resource is the API the token is for (RFC 8707), empty for a token
	// that is for the client.
	Resource string
	Scopes   []string
	// NotAfter bounds the token's expiry: the end of the session a token
	// that stands on its session was issued in. Zero bounds nothing.
	NotAfter time.Time
}

// signAccessToken signs an access token for grant and returns it with its id
// and lifetime: [domain.AccessTokenTTL], or less where grant.NotAfter is
// sooner.
func signAccessToken(stmts AllStatements, signer jose.Signer, grant accessTokenGrant, now time.Time) (token, tokenID string, expiresIn time.Duration, err error) {
	tokenID, err = stmts.NewManagedID(string(domain.TokenPrefix))
	if err != nil {
		return "", "", 0, err
	}
	expiresAt := now.Add(domain.AccessTokenTTL)
	if !grant.NotAfter.IsZero() && grant.NotAfter.Before(expiresAt) {
		expiresAt = grant.NotAfter
	}
	// The token is for the API the request named (RFC 8707), and for the
	// client when it named none (ADR 082 §5): an API must not take a token
	// that was issued for a client, nor a client's backend one for an API.
	audience := []string{grant.ClientID}
	// A token for an API names the session it was issued in and, issued by
	// a refresh, the grant it stands on. The API reads them to check, on
	// every call, the grant where the token names one and the session
	// otherwise ([AccessTokenVerifier]). A token for the client names
	// neither: its backend has no use for them.
	var private map[string]any
	if grant.Resource != "" {
		audience = []string{grant.Resource}
		private = map[string]any{AccessTokenSessionClaim: grant.SessionID}
		if grant.GrantID != "" {
			private[AccessTokenGrantClaim] = grant.GrantID
		}
	}
	scopes := grant.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	// Set field by field: oidc.NewAccessTokenClaims would add nbf.
	token, err = crypto.Sign(&oidc.AccessTokenClaims{
		TokenClaims: oidc.TokenClaims{
			Issuer:     grant.Issuer,
			Subject:    grant.UserID,
			Audience:   audience,
			ClientID:   grant.ClientID,
			IssuedAt:   oidc.FromTime(now),
			Expiration: oidc.FromTime(expiresAt),
			JWTID:      tokenID,
		},
		Scopes: scopes,
		Claims: private,
	}, signer)
	if err != nil {
		return "", "", 0, domain.ErrInternal(err).WithMessage("failed to sign the access token")
	}
	return token, tokenID, expiresAt.Sub(now), nil
}

// sessionCarries reports whether session is an active session of userID that
// still lasts at now. An access token's exp stores whole seconds, so a
// session that ends within a second would give a token with exp equal to
// iat.
func sessionCarries(session *domain.Session, userID string, now time.Time) bool {
	if session.State() != domain.SessionStateActive || session.UserID == nil || *session.UserID != userID {
		return false
	}
	return session.ExpiresAt.IsZero() || !session.ExpiresAt.Before(now.Add(time.Second))
}

// activeUser is the project's user userID, or nil when it has no such user
// or the user is not active.
func activeUser(ctx context.Context, stmts AllStatements, projectID, userID string) (*domain.User, error) {
	user, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
		database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
	), UserQueryOptions{})
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return user, nil
}
