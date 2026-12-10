package service

import (
	"cmp"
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
	// writes auth.token.revoked. A grant past its idle or absolute end, or
	// whose user is no longer active, ends too; its session ending does not
	// (ADR 082, amendment of 2026-12-03). Every refusal is [domain.ErrRefreshTokenInvalid],
	// except a scope the grant does not hold, which is
	// [domain.ErrRefreshScopeNotGranted] and changes nothing.
	Refresh(ctx context.Context, input RefreshInput) (IssuedTokens, error)
	// Revoke ends the grant token belongs to, at the request of the client
	// it was issued to (RFC 7009), writing auth.token.revoked with reason
	// client_revoked. Any token of the grant ends it, the current one or one
	// a rotation replaced, since only the server sealed it. A grant that is
	// gone, or that token names another client, user or session than, ends
	// nothing and is no error: the client holds no live token of it.
	Revoke(ctx context.Context, token *domain.RefreshToken) error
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
	// Lifetime is how long the grant's API's access tokens live; zero is
	// [domain.AccessTokenTTL].
	Lifetime time.Duration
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

// Revoke implements [RefreshService].
func (s *refreshService) Revoke(ctx context.Context, token *domain.RefreshToken) (err error) {
	ctx, end := startSpan(ctx, "RefreshService.Revoke")
	defer end(&err)

	if token == nil {
		return domain.ErrInternal(nil).WithMessage("a revocation needs the token it was asked with")
	}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		grant, err := stmts.GetRefreshGrant(ctx, token.ProjectID, token.GrantID)
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil
		}
		if err != nil {
			return err
		}
		if grant.ClientID != token.ClientID || grant.UserID != token.UserID || grant.SessionID != token.SessionID {
			return nil
		}
		return endRefreshGrant(ctx, stmts, grant, domain.AuthTokenRevokedReasonClientRevoked)
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return domain.ErrUnavailable().WithParent(err)
		}
		if _, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(err) {
			return err
		}
		return domain.ErrInternal(err).WithMessage("failed to revoke the grant")
	}
	return nil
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
			return IssuedTokens{}, invalid, endRefreshGrant(ctx, stmts, grant, "")
		}
		// The grant outlives the session it was given in, and ends with its
		// user (ADR 082, amendment of 2026-12-03).
		user, err := activeUser(ctx, stmts, grant.ProjectID, grant.UserID)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		if user == nil {
			return IssuedTokens{}, invalid, endRefreshGrant(ctx, stmts, grant, "")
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
			err = stmts.RotateRefreshGrant(ctx, grant.ProjectID, grant.ID, token.TokenID, next.TokenID, now, refreshExpiry(grant.CreatedAt, now))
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
		delegation, err := consentDelegation(ctx, stmts, token.ProjectID, token.UserID, token.ClientID, token.Resource, now)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		appSub, err := appSubject(ctx, stmts, token.ProjectID, "", token.Resource, token.UserID)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		accessToken, tokenID, expiresIn, err := signAccessToken(stmts, signer, accessTokenGrant{
			Issuer:       token.Issuer,
			UserID:       token.UserID,
			SessionID:    token.SessionID,
			GrantID:      token.GrantID,
			ClientID:     token.ClientID,
			Resource:     token.Resource,
			Scopes:       domain.APIScopes(answered),
			Lifetime:     input.Lifetime,
			DelegationID: delegationIDOf(delegation),
			AppSubject:   appSub,
		}, nil, now)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		if err := emitAuthTokenIssued(ctx, stmts, token.ProjectID, tokenID, &token.SessionID, &token.UserID, domain.APIScopes(answered), token.ClientID, "refresh_token", delegation); err != nil {
			return IssuedTokens{}, nil, err
		}
		return IssuedTokens{AccessToken: accessToken, ExpiresIn: expiresIn, RefreshToken: refreshToken, Scopes: answered}, nil, nil
	}
}

// startRefreshGrant stores a new grant for token and returns its first
// refresh token and the grant's id, writing auth.token.issued for the grant.
// loginConfigVersion is the release the grant is given under (the
// authorization request's), which an undo of it ends.
func startRefreshGrant(ctx context.Context, stmts AllStatements, encrypter op.Encrypter, token domain.RefreshToken, loginConfigVersion string, now time.Time) (string, string, error) {
	tokenID, err := stmts.NewManagedID(string(domain.TokenPrefix))
	if err != nil {
		return "", "", err
	}
	grant := &domain.RefreshGrant{
		ProjectID: token.ProjectID,
		TokenID:   tokenID,
		ClientID:  token.ClientID,
		UserID:    token.UserID,
		SessionID: token.SessionID,
		ExpiresAt: refreshExpiry(now, now),

		LoginConfigVersion: loginConfigVersion,
	}
	if err := stmts.CreateRefreshGrant(ctx, grant); err != nil {
		return "", "", err
	}
	token.GrantID, token.TokenID = grant.ID, tokenID
	sealed, err := token.Seal(encrypter)
	if err != nil {
		return "", "", err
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
		return "", "", err
	}
	return sealed, grant.ID, nil
}

// refreshExpiry is when a refresh token issued at now, for a grant given at
// givenAt, ends: after [domain.RefreshGrantIdleTTL], or when the grant
// reaches [domain.RefreshGrantAbsoluteTTL], whichever is sooner. The session
// the grant was given in ends nothing (ADR 082, amendment of 2026-12-03).
func refreshExpiry(givenAt, now time.Time) time.Time {
	expiresAt := now.Add(domain.RefreshGrantIdleTTL)
	if absolute := givenAt.Add(domain.RefreshGrantAbsoluteTTL); absolute.Before(expiresAt) {
		expiresAt = absolute
	}
	return expiresAt
}

// endRefreshGrant deletes the grant and writes auth.token.revoked for it,
// with reason when one is given. A concurrent revoke that already deleted
// the row writes nothing: the event must name a grant that ended here.
func endRefreshGrant(ctx context.Context, stmts AllStatements, grant *domain.RefreshGrant, reason string) error {
	deleted, err := stmts.DeleteRefreshGrant(ctx, grant.ProjectID, grant.ID)
	if err != nil {
		return err
	}
	if !deleted {
		return nil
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
		Payload:    domain.AuthTokenRevokedPayload{Reason: reason},
	})
}

// accessTokenGrant is what an access token is signed for.
type accessTokenGrant struct {
	Issuer    string
	UserID    string
	SessionID string
	// GrantID is the refresh grant the token is issued from, empty for a
	// token issued without one. A token from a grant outlives its session.
	GrantID  string
	ClientID string
	// Resource is the API the token is for (RFC 8707), empty for a token
	// that is for the client.
	Resource string
	Scopes   []string
	// Lifetime is how long the token lives before its session or grant
	// shortens it; zero is [domain.AccessTokenTTL].
	Lifetime time.Duration
	// NotAfter, when set, is when the token must end at the latest: the end
	// of the delegation it is issued under.
	NotAfter time.Time
	// DelegationID is the delegation the token is issued under, and Actor
	// who acts for the user (RFC 8693 §4.1); both empty for a token the
	// client gets for the person who signed in.
	DelegationID string
	Actor        *domain.Actor
	// AppSubject is the application's own id of the user, set on a token for
	// an API of an application that links the user ([appSubject]).
	AppSubject string
}

// signAccessToken signs an access token for grant and returns it with its id
// and lifetime. A token issued without a refresh grant never outlives
// session, whose zero ExpiresAt never expires; one issued from a grant
// ignores the session, which may be nil.
func signAccessToken(stmts AllStatements, signer jose.Signer, grant accessTokenGrant, session *domain.Session, now time.Time) (token, tokenID string, expiresIn time.Duration, err error) {
	tokenID, err = stmts.NewManagedID(string(domain.TokenPrefix))
	if err != nil {
		return "", "", 0, err
	}
	expiresAt := now.Add(cmp.Or(grant.Lifetime, domain.AccessTokenTTL))
	if grant.GrantID == "" && session != nil && !session.ExpiresAt.IsZero() && session.ExpiresAt.Before(expiresAt) {
		expiresAt = session.ExpiresAt
	}
	if !grant.NotAfter.IsZero() && grant.NotAfter.Before(expiresAt) {
		expiresAt = grant.NotAfter
	}
	// The token is for the API the request named (RFC 8707), and for the
	// client when it named none (ADR 082 §5): an API must not take a token
	// that was issued for a client, nor a client's backend one for an API.
	audience := []string{grant.ClientID}
	if grant.Resource != "" {
		audience = []string{grant.Resource}
	}
	// Every token of a user's session names that session and the grant it
	// was issued from, which an API reads to check that grant, or the
	// session when there is none, on every call ([AccessTokenVerifier]),
	// and which a token exchange checks still stand (agent-authority
	// contracts §1, §2).
	// A token a client gets in its own name (client_credentials) has no
	// user: its subject is the client, and it names no session.
	subject := grant.UserID
	private := map[string]any{}
	// A token issued on an identity assertion (ID-JAG) has a user and no
	// session: its delegation is what ends it.
	if subject == "" {
		subject = grant.ClientID
	} else if grant.SessionID != "" {
		private[AccessTokenSessionClaim] = grant.SessionID
	}
	if grant.GrantID != "" {
		private[AccessTokenGrantClaim] = grant.GrantID
	}
	if grant.DelegationID != "" {
		private[AccessTokenDelegationClaim] = grant.DelegationID
	}
	if grant.AppSubject != "" && grant.UserID != "" {
		private[AccessTokenAppSubjectClaim] = grant.AppSubject
	}
	scopes := grant.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	// Set field by field: oidc.NewAccessTokenClaims would add nbf.
	token, err = crypto.Sign(&oidc.AccessTokenClaims{
		Issuer:     grant.Issuer,
		Subject:    subject,
		Actor:      actorClaims(grant.Actor),
		Audience:   audience,
		ClientID:   grant.ClientID,
		IssuedAt:   oidc.FromTime(now),
		Expiration: oidc.FromTime(expiresAt),
		JWTID:      tokenID,
		Scopes:     scopes,
		Claims:     private,
	}, signer)
	if err != nil {
		return "", "", 0, domain.ErrInternal(err).WithMessage("failed to sign the access token")
	}
	return token, tokenID, expiresAt.Sub(now), nil
}

// actorClaims is actor as the act claim nests it (RFC 8693 §4.1).
func actorClaims(actor *domain.Actor) *oidc.ActorClaims {
	if actor == nil {
		return nil
	}
	return &oidc.ActorClaims{Subject: actor.Subject, Actor: actorClaims(actor.Actor)}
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
