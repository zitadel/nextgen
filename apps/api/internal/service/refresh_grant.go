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
	AccessToken domain.Secret
	// ExpiresIn is the access token's lifetime.
	ExpiresIn time.Duration
	// RefreshToken is empty for a grant that has none.
	RefreshToken domain.Secret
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
	// [domain.ErrRefreshScopeNotGranted], and a grant bound to a key the
	// caller did not prove, which is [ErrRefreshTokenKeyNotProven]. Both
	// change nothing.
	Refresh(ctx context.Context, input RefreshInput) (IssuedTokens, error)
	// Revoke ends the grant token belongs to, writing auth.token.revoked with
	// reason: client_revoked at the request of the client it was issued to
	// (RFC 7009), client_not_admitted when that client is no client of the
	// project any more. Any token of the grant ends it, the current one or one
	// a rotation replaced, since only the server sealed it. A grant that is
	// gone, or that token names another client, user or session than, ends
	// nothing and is no error: the client holds no live token of it.
	Revoke(ctx context.Context, token *domain.RefreshToken, reason string) error
}

// RefreshInput is a refresh token and what the caller may do with it.
type RefreshInput struct {
	// Token is what [RefreshService.Open] read.
	Token *domain.RefreshToken
	// ClientID is the client the caller authenticated.
	ClientID string
	// Confidential is whether the caller authenticated with a secret.
	Confidential bool
	// Defined are the scopes the grant's API defines now. A granted scope
	// that is no longer among them drops out of the grant, and no refresh
	// brings it back (ADR 081 §10).
	Defined []string
	// Requested narrows this answer's access token to some of the granted
	// scopes (RFC 6749 §6). Empty asks for all of them.
	Requested []string
	// Key is what the tokens of this answer are bound to.
	Key KeyBinding
}

// ErrRefreshTokenKeyNotProven refuses a refresh token of a grant bound to a
// key without a proof of that key. The grant stays: the client that holds the
// key can still use it.
var ErrRefreshTokenKeyNotProven = errors.New("the refresh token is bound to a key the client did not prove")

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
func (s *refreshService) Revoke(ctx context.Context, token *domain.RefreshToken, reason string) (err error) {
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
		return endRefreshGrant(ctx, stmts, grant, reason)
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
		// Only a grant given without a secret refreshes without one, whatever
		// type the client has now. Nothing ends: the client that holds the
		// secret keeps its grant.
		if !token.Public && !input.Confidential {
			return IssuedTokens{}, invalid, nil
		}
		// Asked of any token of the grant, and before a reuse ends it: without
		// the key, whoever copied one can neither use it nor end the grant by
		// trying, even if it is from before the grant was bound.
		if grant.KeyThumbprint != "" && grant.KeyThumbprint != input.Key.Thumbprint {
			return IssuedTokens{}, ErrRefreshTokenKeyNotProven, nil
		}
		use := grant.Use(token.TokenID, now)
		if use == domain.RefreshUseReused || now.After(grant.ExpiresAt) {
			return IssuedTokens{}, invalid, endRefreshGrant(ctx, stmts, grant, "")
		}
		// The grant outlives the session it was given in, and ends with its
		// user (ADR 082, amendment of 2026-12-03).
		active, err := stmts.UserActive(ctx, grant.ProjectID, grant.UserID)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		if !active {
			return IssuedTokens{}, invalid, endRefreshGrant(ctx, stmts, grant, "")
		}
		// The grant keeps the scopes its API still defines, and this answer
		// those of them the caller asks for.
		// A scope the API renamed is held under its new name, so a grant
		// sealed before the rename keeps the access it was given.
		granted := slices.DeleteFunc(currentScopeNames(token.Scopes), func(scope string) bool {
			return scope != oidc.ScopeOfflineAccess && !slices.Contains(input.Defined, scope)
		})
		answered := granted
		requested := currentScopeNames(input.Requested)
		if len(requested) > 0 {
			for _, scope := range requested {
				if !slices.Contains(granted, scope) {
					return IssuedTokens{}, domain.ErrRefreshScopeNotGranted(), nil
				}
			}
			answered = slices.DeleteFunc(slices.Clone(granted), func(scope string) bool {
				return scope != oidc.ScopeOfflineAccess && !slices.Contains(requested, scope)
			})
		}
		next := *token
		next.Scopes = granted
		next.TokenID = grant.TokenID
		if use == domain.RefreshUseCurrent {
			if next.TokenID, err = stmts.NewManagedID(string(domain.TokenPrefix)); err != nil {
				return IssuedTokens{}, nil, err
			}
			err = stmts.RotateRefreshGrant(ctx, grant.ProjectID, grant.ID, token.TokenID, next.TokenID, input.Key.refreshThumbprint(), now, refreshExpiry(grant.CreatedAt, now))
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
		accessToken, tokenID, expiresIn, err := signAccessToken(stmts, signer, accessTokenGrant{
			Issuer:    token.Issuer,
			UserID:    token.UserID,
			SessionID: token.SessionID,
			GrantID:   token.GrantID,
			ClientID:  token.ClientID,
			Resource:  token.Resource,
			Scopes:    domain.APIScopes(answered),

			KeyThumbprint: input.Key.Thumbprint,
		}, nil, now)
		if err != nil {
			return IssuedTokens{}, nil, err
		}
		if err := emitAuthTokenIssued(ctx, stmts, token.ProjectID, tokenID, &token.SessionID, &token.UserID, domain.APIScopes(answered), token.ClientID); err != nil {
			return IssuedTokens{}, nil, err
		}
		return IssuedTokens{AccessToken: accessToken, ExpiresIn: expiresIn, RefreshToken: domain.NewSecret(refreshToken), Scopes: answered}, nil, nil
	}
}

// startRefreshGrant stores a new grant for token, bound to key, and returns
// its first refresh token, the grant's id, and the auth.token.issued event
// spec for the caller to batch with the access token's event.
func startRefreshGrant(ctx context.Context, stmts AllStatements, encrypter op.Encrypter, token domain.RefreshToken, key KeyBinding, now time.Time) (domain.Secret, string, *audit.EmitSpec, error) {
	tokenID, err := stmts.NewManagedID(string(domain.TokenPrefix))
	if err != nil {
		return domain.Secret{}, "", nil, err
	}
	grant := &domain.RefreshGrant{
		ProjectID: token.ProjectID,
		TokenID:   tokenID,
		ClientID:  token.ClientID,
		UserID:    token.UserID,
		SessionID: token.SessionID,
		ExpiresAt: refreshExpiry(now, now),

		KeyThumbprint: key.refreshThumbprint(),
	}
	if err := stmts.CreateRefreshGrant(ctx, grant); err != nil {
		return domain.Secret{}, "", nil, err
	}
	token.GrantID, token.TokenID = grant.ID, tokenID
	sealed, err := token.Seal(encrypter)
	if err != nil {
		return domain.Secret{}, "", nil, err
	}
	actorType := domain.EventActorTypeHuman
	spec := &audit.EmitSpec{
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
	}
	return domain.NewSecret(sealed), grant.ID, spec, nil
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
	// DelegationID is the delegation a token issued on an identity
	// assertion stands on, in place of a session: such a token names no
	// session and no grant, and lives as long as its delegation.
	DelegationID string
	// KeyThumbprint is the thumbprint of the key the token is bound to, empty
	// for a bearer token.
	KeyThumbprint string
}

// signAccessToken signs an access token for grant and returns it with its id
// and lifetime. A token issued without a refresh grant never outlives
// session, whose zero ExpiresAt never expires; one issued from a grant
// ignores the session, which may be nil.
func signAccessToken(stmts AllStatements, signer jose.Signer, grant accessTokenGrant, session *domain.Session, now time.Time) (_ domain.Secret, tokenID string, expiresIn time.Duration, err error) {
	tokenID, err = stmts.NewManagedID(string(domain.TokenPrefix))
	if err != nil {
		return domain.Secret{}, "", 0, err
	}
	expiresAt := now.Add(domain.AccessTokenTTL)
	if grant.GrantID == "" && session != nil && !session.ExpiresAt.IsZero() && session.ExpiresAt.Before(expiresAt) {
		expiresAt = session.ExpiresAt
	}
	// The token is for the API the request named (RFC 8707), and for the
	// client when it named none (ADR 082 §5): an API must not take a token
	// that was issued for a client, nor a client's backend one for an API.
	audience := []string{grant.ClientID}
	// A token for an API names the session it was issued in and the grant
	// it was issued from, which the API reads to check that grant, or the
	// session when there is none, on every call ([AccessTokenVerifier]). A
	// token for the client names neither: its backend has no use for them.
	private := map[string]any{}
	// A token issued on an identity assertion names its delegation instead.
	switch {
	case grant.Resource != "" && grant.DelegationID != "":
		audience = []string{grant.Resource}
		private[AccessTokenDelegationClaim] = grant.DelegationID
	case grant.Resource != "":
		audience = []string{grant.Resource}
		private[AccessTokenSessionClaim] = grant.SessionID
		if grant.GrantID != "" {
			private[AccessTokenGrantClaim] = grant.GrantID
		}
	}
	// Whoever takes the token, API or client, reads which key it is bound to
	// (RFC 9449 §6.1).
	if grant.KeyThumbprint != "" {
		private["cnf"] = map[string]any{"jkt": grant.KeyThumbprint}
	}
	scopes := grant.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	// Set field by field: oidc.NewAccessTokenClaims would add nbf.
	token, err := crypto.Sign(&oidc.AccessTokenClaims{
		Issuer:     grant.Issuer,
		Subject:    grant.UserID,
		Audience:   audience,
		ClientID:   grant.ClientID,
		IssuedAt:   oidc.FromTime(now),
		Expiration: oidc.FromTime(expiresAt),
		JWTID:      tokenID,
		Scopes:     scopes,
		Claims:     private,
	}, signer)
	if err != nil {
		return domain.Secret{}, "", 0, domain.ErrInternal(err).WithMessage("failed to sign the access token")
	}
	return domain.NewSecret(token), tokenID, expiresAt.Sub(now), nil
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

// renamedScopes maps a scope the API once defined to the name it has now:
// grants became role assignments (ADR 099). A refresh token is sealed and
// held by its client, so the rename reaches it only here.
var renamedScopes = map[string]string{
	"grant.create": "role_assignment.create",
	"grant.read":   "role_assignment.read",
	"grant.delete": "role_assignment.delete",
}

// currentScopeNames is scopes under the names the API has now, in order and
// without duplicates.
func currentScopeNames(scopes []string) []string {
	current := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		if renamed, ok := renamedScopes[scope]; ok {
			scope = renamed
		}
		if !slices.Contains(current, scope) {
			current = append(current, scope)
		}
	}
	return current
}
