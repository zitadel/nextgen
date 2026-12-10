package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"slices"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/oidc/v3/pkg/oidc"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// AuthRequestService stores the authorization requests the OAuth endpoint
// hands to the login (ADR 081 §8).
type AuthRequestService interface {
	// Create stores request with a new binding and an expiry, and returns the
	// nonce the browser's binding cookie holds.
	Create(ctx context.Context, request *domain.AuthRequest) (bindingNonce string, err error)
	// IssueCode gives the request its authorization code, for the user and
	// session the login signed in. The code names the request's deployment
	// first ([domain.NewAuthCode]). A request gets one code; an unknown
	// request, an expired one, or one that already has a code returns
	// [domain.ErrAuthCodeNotIssued]. A non-nil scopes narrows the request
	// to the scopes the person granted on the consent step, in the same write
	// that stores the code: it must be a subset of the requested ones, or
	// the code is not issued ([domain.ErrFlowConsentScopesInvalid]). Nil
	// keeps the requested scopes.
	IssueCode(ctx context.Context, projectID, authRequestID, userID, sessionID string, scopes []string) (code string, err error)
	// RedeemCode consumes a code and returns the tokens it is exchanged for,
	// writing auth.token.issued: an access token, and a refresh token when
	// the request was granted `offline_access`. Neither outlives the
	// session's ExpiresAt. A refused code is consumed too and writes
	// auth.request.exchange.failed with the reason; an unknown code writes
	// nothing. A server fault leaves the code redeemable.
	RedeemCode(ctx context.Context, input RedeemCodeInput) (IssuedTokens, error)
}

// RedeemCodeInput is what a client presents to redeem a code.
type RedeemCodeInput struct {
	ProjectID string
	// ClientID is the client the caller authenticated. A refusal records it in
	// the auth.request.exchange.failed event.
	ClientID     string
	Code         string
	RedirectURI  string
	CodeVerifier string
	// Resource is the `resource` the token request names, empty when it
	// names none. It must be the one the authorization request named.
	Resource string
}

type authRequestService struct {
	db   StatementPool
	keys KeyService
}

func NewAuthRequestService(db StatementPool, keys KeyService) AuthRequestService {
	return &authRequestService{db: db, keys: keys}
}

// Create implements [AuthRequestService].
func (s *authRequestService) Create(ctx context.Context, request *domain.AuthRequest) (_ string, err error) {
	ctx, end := startSpan(ctx, "AuthRequestService.Create")
	defer end(&err)

	nonce, hash, err := domain.NewAuthRequestBinding()
	if err != nil {
		return "", err
	}
	request.BindingHash = hash
	request.ExpiresAt = time.Now().Add(domain.AuthRequestTTL)
	// The request is a carrier: the flow created for it and the redemption of
	// its code reach the sign-in's chain through it.
	if request.CorrelationID, err = audit.EnsureCorrelation(ctx); err != nil {
		return "", err
	}
	if err := s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().CreateAuthRequest(ctx, request); err != nil {
			return err
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthRequestCreated,
			Category:   domain.EventCategoryAuth,
			ProjectID:  request.ProjectID,
			EntityType: "auth_request",
			EntityID:   request.ID,
			ClientID:   request.ClientID,
			Payload:    domain.AuthRequestCreatedPayload{ClientID: request.ClientID},
		})
	}); err != nil {
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return "", domain.ErrUnavailable().WithParent(err)
		}
		return "", domain.ErrInternal(err).WithMessage("failed to store the authorization request")
	}
	return nonce, nil
}

// IssueCode implements [AuthRequestService].
func (s *authRequestService) IssueCode(ctx context.Context, projectID, authRequestID, userID, sessionID string, scopes []string) (_ string, err error) {
	ctx, end := startSpan(ctx, "AuthRequestService.IssueCode")
	defer end(&err)

	if userID == "" || sessionID == "" {
		return "", domain.ErrInternal(nil).WithMessage("an authorization code needs a user and a session")
	}
	// The code names the request's deployment, so the token endpoint can
	// authenticate a client that deployment declares.
	request, err := s.db.Statements().GetAuthRequest(ctx, projectID, authRequestID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return "", domain.ErrAuthCodeNotIssued()
		}
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return "", domain.ErrUnavailable().WithParent(err)
		}
		return "", domain.ErrInternal(err).WithMessage("failed to read the authorization request")
	}
	audit.JoinCorrelation(ctx, request.CorrelationID)
	// A request gets one code: once it has one, its scopes are the ones that
	// code was issued for, and no grant is checked against them.
	if request.CodeHash != "" {
		return "", domain.ErrAuthCodeNotIssued()
	}
	granted := request.Scopes
	if scopes != nil {
		// The engine checked the choice against the request it read; this
		// is the request the code is issued for.
		if granted, err = domain.ConsentGrant(request.Scopes, scopes); err != nil {
			return "", err
		}
	}
	code, hash, err := domain.NewAuthCode(request.DeploymentID)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	if err := s.db.Statements().SetAuthRequestCode(ctx, &domain.AuthRequest{
		ProjectID:     projectID,
		ID:            authRequestID,
		CodeHash:      hash,
		UserID:        userID,
		SessionID:     sessionID,
		Scopes:        granted,
		CodeExpiresAt: new(now.Add(domain.AuthCodeTTL)),
	}, now); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return "", domain.ErrAuthCodeNotIssued()
		}
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return "", domain.ErrUnavailable().WithParent(err)
		}
		return "", domain.ErrInternal(err).WithMessage("failed to store the authorization code")
	}
	return code, nil
}

// RedeemCode implements [AuthRequestService].
func (s *authRequestService) RedeemCode(ctx context.Context, input RedeemCodeInput) (_ IssuedTokens, err error) {
	ctx, end := startSpan(ctx, "AuthRequestService.RedeemCode")
	defer end(&err)

	signer, err := s.keys.GetProjectSigner(ctx, input.ProjectID, domain.SigningKeyPurposeToken, (&jose.SignerOptions{}).WithType("at+jwt"))
	if err != nil {
		return IssuedTokens{}, err
	}
	// Read before the transaction, which on SQLite holds the one connection:
	// whether the request asks for a refresh token is only known inside it.
	crypter, err := s.keys.GetProjectCrypter(ctx, input.ProjectID, domain.EncryptionKeyPurposeToken)
	if err != nil {
		return IssuedTokens{}, err
	}
	codeHash := domain.HashSecret(input.Code)
	var (
		issued  IssuedTokens
		refusal error
	)
	if err := s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		issued, refusal = IssuedTokens{}, nil
		now := time.Now()
		stmts := tx.Statements()
		request, err := stmts.RedeemAuthRequestCode(ctx, input.ProjectID, codeHash)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				refusal = domain.ErrAuthCodeInvalid()
				return nil
			}
			return err
		}
		// The token endpoint's call names no flow and no session of its own:
		// it reaches the sign-in's chain through the request its code
		// belongs to. Joined before the first emit.
		audit.JoinCorrelation(ctx, request.CorrelationID)
		reason, session, err := redemptionRefusal(ctx, stmts, request, input, now)
		if err != nil {
			return err
		}
		if reason != "" {
			refusal = refusalError(reason)
			// A refusal returns nil, so the consumed code and its event commit
			// together; a failed emit rolls both back.
			return audit.Emit(ctx, stmts, audit.EmitSpec{
				Type:       domain.EventTypeAuthRequestExchangeFailed,
				Category:   domain.EventCategoryAuth,
				ProjectID:  request.ProjectID,
				EntityType: "auth_request",
				EntityID:   request.ID,
				UserID:     request.UserID,
				SessionID:  &request.SessionID,
				ClientID:   input.ClientID,
				Payload:    domain.AuthRequestExchangeFailedPayload{ClientID: input.ClientID, Reason: reason},
			})
		}
		// `offline_access` asks for the refresh token; the access token
		// carries the API's scopes.
		scopes := domain.APIScopes(request.Scopes)
		// A request granted `offline_access` starts a grant first, so the
		// access token names the grant it belongs to and outlives the
		// session as the grant does.
		var grantID string
		issued.Scopes = request.Scopes
		if slices.Contains(request.Scopes, oidc.ScopeOfflineAccess) {
			issued.RefreshToken, grantID, err = startRefreshGrant(ctx, stmts, crypter, domain.RefreshToken{
				ProjectID: request.ProjectID,
				ClientID:  request.ClientID,
				UserID:    request.UserID,
				SessionID: request.SessionID,
				Issuer:    request.Issuer,
				Resource:  request.Resource,
				Scopes:    request.Scopes,
			}, request.ReleaseID, now)
			if err != nil {
				return err
			}
		}
		lifetime, err := requestAPILifetime(ctx, stmts, request)
		if err != nil {
			return err
		}
		// A client the person consented to acts under the consent's
		// delegation; its token names it.
		delegation, err := consentDelegation(ctx, stmts, request.ProjectID, request.UserID, request.ClientID, request.Resource, now)
		if err != nil {
			return err
		}
		var tokenID string
		appSub, err := appSubject(ctx, stmts, request.ProjectID, request.ReleaseID, request.Resource, request.UserID)
		if err != nil {
			return err
		}
		issued.AccessToken, tokenID, issued.ExpiresIn, err = signAccessToken(stmts, signer, accessTokenGrant{
			Issuer:       request.Issuer,
			UserID:       request.UserID,
			SessionID:    request.SessionID,
			GrantID:      grantID,
			ClientID:     request.ClientID,
			Resource:     request.Resource,
			Scopes:       scopes,
			Lifetime:     lifetime,
			DelegationID: delegationIDOf(delegation),
			AppSubject:   appSub,
		}, session, now)
		if err != nil {
			return err
		}
		return emitAuthTokenIssued(ctx, stmts, request.ProjectID, tokenID, &request.SessionID, &request.UserID, scopes, request.ClientID, "authorization_code", delegation)
	}); err != nil {
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return IssuedTokens{}, domain.ErrUnavailable().WithParent(err)
		}
		// A server fault the callback named already says what failed. Any
		// other domain error must not leave as a refusal, so it is wrapped.
		if _, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(err) {
			return IssuedTokens{}, err
		}
		return IssuedTokens{}, domain.ErrInternal(err).WithMessage("failed to redeem the authorization code")
	}
	if refusal != nil {
		return IssuedTokens{}, refusal
	}
	return issued, nil
}

// redemptionRefusal checks, in order, whether input may redeem the request
// its code consumed. It returns the reason of the refusal, or the request's
// active session when the request passes, or an error for a server fault.
func redemptionRefusal(ctx context.Context, stmts AllStatements, request *domain.AuthRequest, input RedeemCodeInput, now time.Time) (reason string, session *domain.Session, err error) {
	if input.ClientID != request.ClientID {
		return domain.AuthRequestExchangeReasonClientMismatch, nil, nil
	}
	if request.CodeExpiresAt == nil || now.After(*request.CodeExpiresAt) {
		return domain.AuthRequestExchangeReasonCodeExpired, nil, nil
	}
	if input.RedirectURI != request.RedirectURI {
		return domain.AuthRequestExchangeReasonRedirectURIMismatch, nil, nil
	}
	switch {
	case request.CodeChallenge == "" && input.CodeVerifier != "":
		return domain.AuthRequestExchangeReasonCodeVerifierUnexpected, nil, nil
	case request.CodeChallenge == "":
	case input.CodeVerifier == "":
		return domain.AuthRequestExchangeReasonCodeVerifierMissing, nil, nil
	case subtle.ConstantTimeCompare([]byte(oidc.NewSHACodeChallenge(input.CodeVerifier)), []byte(request.CodeChallenge)) != 1:
		return domain.AuthRequestExchangeReasonCodeVerifierInvalid, nil, nil
	}
	if input.Resource != "" && input.Resource != request.Resource {
		return domain.AuthRequestExchangeReasonResourceMismatch, nil, nil
	}
	if request.ReleaseID != "" {
		release, err := stmts.GetReleaseByID(ctx, request.ProjectID, request.ReleaseID)
		if err != nil {
			return "", nil, err
		}
		if release.Revoked() {
			return domain.AuthRequestExchangeReasonReleaseRevoked, nil, nil
		}
	}
	session, err = stmts.GetSessionByID(ctx, request.ProjectID, request.SessionID)
	if errors.Is(err, domain.ErrSessionNotFound()) {
		return domain.AuthRequestExchangeReasonSessionNotActive, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if !sessionCarries(session, request.UserID, now) {
		return domain.AuthRequestExchangeReasonSessionNotActive, nil, nil
	}
	user, err := activeUser(ctx, stmts, request.ProjectID, request.UserID)
	if err != nil {
		return "", nil, err
	}
	if user == nil {
		return domain.AuthRequestExchangeReasonUserNotActive, nil, nil
	}
	return "", session, nil
}

// refusalError is the error a redemption refused for reason answers with.
// The client learns the cause only for what it sent; the rest is one error.
func refusalError(reason string) error {
	switch reason {
	case domain.AuthRequestExchangeReasonRedirectURIMismatch:
		return domain.ErrAuthCodeRedirectURIMismatch()
	case domain.AuthRequestExchangeReasonCodeVerifierMissing:
		return domain.ErrAuthCodeVerifierMissing()
	case domain.AuthRequestExchangeReasonCodeVerifierInvalid:
		return domain.ErrAuthCodeVerifierInvalid()
	case domain.AuthRequestExchangeReasonCodeVerifierUnexpected:
		return domain.ErrAuthCodeVerifierUnexpected()
	case domain.AuthRequestExchangeReasonResourceMismatch:
		return domain.ErrAuthCodeResourceMismatch()
	}
	return domain.ErrAuthCodeInvalid()
}

// requestAPILifetime is how long an access token for the API request names
// lives, as the release that served the request declares it: zero, the
// default, for a request that names none and on the platform project's
// issuer, whose API is the server's own.
func requestAPILifetime(ctx context.Context, stmts AllStatements, request *domain.AuthRequest) (time.Duration, error) {
	if request.Resource == "" || request.ProjectID == domain.PlatformProjectID || request.ReleaseID == "" {
		return 0, nil
	}
	release, err := stmts.GetReleaseByID(ctx, request.ProjectID, request.ReleaseID)
	if err != nil {
		return 0, err
	}
	served, err := releaseAPI(ctx, stmts, request.ProjectID, release, request.Resource)
	if errors.Is(err, domain.ErrApplicationAPINotFound()) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return served.API.Lifetime(), nil
}
