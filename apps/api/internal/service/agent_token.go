package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// AgentTokenService issues the tokens agents act with (agent-authority
// contracts §2): one a client gets in its own name (client_credentials),
// and one it gets for a user by exchanging that user's access token
// (RFC 8693).
type AgentTokenService interface {
	// ClientCredentials signs a token for the API input names, whose subject
	// is the client itself. The caller has authenticated the client and
	// checked that it may ask for the API and its scopes.
	ClientCredentials(ctx context.Context, input ClientCredentialsInput) (IssuedTokens, error)
	// Exchange trades a user's access token for one the client acts with for
	// the user, under a new delegation whose parent is the subject token's.
	// The caller has authenticated the client and checked that it may ask
	// for the API. A subject token that is no live token of a user of the
	// project is [domain.ErrDelegationSubjectInvalid]; one a client of
	// another application holds is [domain.ErrDelegationOtherApplication];
	// a scope the subject token does not hold is
	// [domain.ErrDelegationScopeNotHeld].
	Exchange(ctx context.Context, input TokenExchangeInput) (IssuedTokens, error)
}

// ClientCredentialsInput is a client_credentials request of an
// authenticated client.
type ClientCredentialsInput struct {
	ProjectID string
	// Issuer is the iss the token carries.
	Issuer   string
	ClientID string
	// Resource is the API's identifier, and Scopes the scopes of it granted.
	Resource string
	Scopes   []string
	// Lifetime is the API's access token lifetime; zero is the default.
	Lifetime time.Duration
}

// TokenExchangeInput is a token exchange request of an authenticated
// client.
type TokenExchangeInput struct {
	ProjectID string
	// ClientID is the client that will act for the user.
	ClientID     string
	SubjectToken string
	// Resource is the API's identifier; Defined the scopes it defines, and
	// Requested the scopes the request named, none for all the subject
	// token holds of them.
	Resource  string
	Defined   []string
	Requested []string
	// Lifetime is the API's access token lifetime; zero is the default.
	Lifetime time.Duration
	// SameApplication reports whether the client holding the subject token
	// belongs to the application of ClientID.
	SameApplication func(ctx context.Context, subjectClientID string) (bool, error)
}

type agentTokenService struct {
	db   StatementPool
	keys KeyService
	now  func() time.Time
}

// NewAgentTokenService issues agent tokens with the project's token signing
// keys.
func NewAgentTokenService(db StatementPool, keys KeyService) AgentTokenService {
	return &agentTokenService{db: db, keys: keys, now: time.Now}
}

func (s *agentTokenService) signer(ctx context.Context, projectID string) (jose.Signer, error) {
	return s.keys.GetProjectSigner(ctx, projectID, domain.SigningKeyPurposeToken, (&jose.SignerOptions{}).WithType(AccessTokenType))
}

// ClientCredentials implements [AgentTokenService].
func (s *agentTokenService) ClientCredentials(ctx context.Context, input ClientCredentialsInput) (_ IssuedTokens, err error) {
	ctx, end := startSpan(ctx, "AgentTokenService.ClientCredentials")
	defer end(&err)

	signer, err := s.signer(ctx, input.ProjectID)
	if err != nil {
		return IssuedTokens{}, err
	}
	issued := IssuedTokens{Scopes: nonNilScopes(input.Scopes)}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		var tokenID string
		issued.AccessToken, tokenID, issued.ExpiresIn, err = signAccessToken(stmts, signer, accessTokenGrant{
			Issuer:   input.Issuer,
			ClientID: input.ClientID,
			Resource: input.Resource,
			Scopes:   issued.Scopes,
			Lifetime: input.Lifetime,
		}, nil, s.now())
		if err != nil {
			return err
		}
		return emitAuthTokenIssued(ctx, stmts, input.ProjectID, tokenID, nil, nil, issued.Scopes, input.ClientID, "client_credentials", nil)
	})
	if err != nil {
		return IssuedTokens{}, agentTokenError(err, "failed to issue the client's token")
	}
	return issued, nil
}

// Exchange implements [AgentTokenService].
func (s *agentTokenService) Exchange(ctx context.Context, input TokenExchangeInput) (_ IssuedTokens, err error) {
	ctx, end := startSpan(ctx, "AgentTokenService.Exchange")
	defer end(&err)

	claims, err := parseAccessToken(ctx, s.keys, input.ProjectID, input.SubjectToken)
	if errors.Is(err, domain.ErrInvalidToken()) {
		return IssuedTokens{}, domain.ErrDelegationSubjectInvalid().WithParent(err)
	}
	if err != nil {
		return IssuedTokens{}, err
	}
	now := s.now()
	// A token of a user's session carries sid; a client's own token, or one
	// issued before every user token carried it, is no subject.
	if claims.Subject == "" || claims.SessionID == "" || claims.Subject == claims.ClientID ||
		claims.Expiry == nil || !now.Before(claims.Expiry.Time()) {
		return IssuedTokens{}, domain.ErrDelegationSubjectInvalid()
	}
	same, err := input.SameApplication(ctx, claims.ClientID)
	if err != nil {
		return IssuedTokens{}, err
	}
	if !same {
		return IssuedTokens{}, domain.ErrDelegationOtherApplication()
	}
	scopes, err := exchangedScopes(claims.Scope, input.Defined, input.Requested)
	if err != nil {
		return IssuedTokens{}, err
	}
	// The subject's session, grant and delegation must still stand: the
	// agent's token can be no more alive than the user's.
	checker := &accessTokenVerifier{keys: s.keys, db: s.db, projectID: input.ProjectID, now: s.now}
	var session *domain.Session
	if claims.GrantID != "" {
		session, err = checker.grantSession(ctx, claims, now)
	} else {
		session, err = checker.session(ctx, claims, now)
	}
	if err == nil && session == nil {
		err = domain.ErrTokenRevoked()
	}
	if err != nil && errors.Is(err, domain.ErrTokenRevoked()) {
		return IssuedTokens{}, domain.ErrDelegationSubjectInvalid().WithParent(err)
	}
	if err != nil {
		return IssuedTokens{}, err
	}
	parent, err := liveDelegation(ctx, s.db, input.ProjectID, claims, now)
	if err != nil && errors.Is(err, domain.ErrTokenRevoked()) {
		return IssuedTokens{}, domain.ErrDelegationSubjectInvalid().WithParent(err)
	}
	if err != nil {
		return IssuedTokens{}, err
	}

	signer, err := s.signer(ctx, input.ProjectID)
	if err != nil {
		return IssuedTokens{}, err
	}
	delegation := &domain.Delegation{
		ProjectID: input.ProjectID,
		Type:      domain.DelegationTypeExchange,
		UserID:    claims.Subject,
		ClientID:  input.ClientID,
		Grantor:   claims.Subject,
		ParentID:  claims.DelegationID,
		Resource:  input.Resource,
		Scopes:    scopes,
		SessionID: claims.SessionID,
		ExpiresAt: exchangeExpiry(session, parent, now),
	}
	if parent != nil {
		delegation.Grantor = parent.Grantor
	}
	issued := IssuedTokens{Scopes: scopes}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		delegation.ID = ""
		if err := stmts.CreateDelegation(ctx, delegation); err != nil {
			return err
		}
		if err := emitDelegationCreated(ctx, stmts, delegation); err != nil {
			return err
		}
		appSub, err := appSubject(ctx, stmts, input.ProjectID, "", input.Resource, claims.Subject)
		if err != nil {
			return err
		}
		var tokenID string
		issued.AccessToken, tokenID, issued.ExpiresIn, err = signAccessToken(stmts, signer, accessTokenGrant{
			Issuer:       claims.Issuer,
			UserID:       claims.Subject,
			SessionID:    claims.SessionID,
			ClientID:     input.ClientID,
			Resource:     input.Resource,
			Scopes:       scopes,
			Lifetime:     input.Lifetime,
			NotAfter:     delegation.ExpiresAt,
			DelegationID: delegation.ID,
			Actor:        domain.ActingFor(input.ClientID, claims.Actor),
			AppSubject:   appSub,
		}, session, now)
		if err != nil {
			return err
		}
		return audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:           domain.EventTypeAuthTokenIssued,
			Category:       domain.EventCategoryAuth,
			ProjectID:      input.ProjectID,
			EntityType:     "token",
			EntityID:       tokenID,
			UserID:         claims.Subject,
			SessionID:      &claims.SessionID,
			ClientID:       input.ClientID,
			DelegationID:   delegation.ID,
			Grantor:        delegation.Grantor,
			DelegationType: delegation.Type.EventDelegationType(),
			Payload:        domain.AuthTokenIssuedPayload{Scopes: scopes, ClientID: input.ClientID, GrantType: "urn:ietf:params:oauth:grant-type:token-exchange"},
		})
	})
	if err != nil {
		return IssuedTokens{}, agentTokenError(err, "failed to exchange the token")
	}
	return issued, nil
}

// exchangedScopes are the scopes an exchange grants: those requested, or
// with none requested every one the subject token holds, kept to the ones
// the API defines. A requested scope the subject token does not hold, or
// the API does not define, is refused: an exchange never widens.
func exchangedScopes(held string, defined, requested []string) ([]string, error) {
	holds := map[string]bool{}
	for scope := range strings.FieldsSeq(held) {
		holds[scope] = true
	}
	granted := []string{}
	if len(requested) == 0 {
		for scope := range strings.FieldsSeq(held) {
			if slices.Contains(defined, scope) && !slices.Contains(granted, scope) {
				granted = append(granted, scope)
			}
		}
		return granted, nil
	}
	for _, scope := range requested {
		if !holds[scope] || !slices.Contains(defined, scope) {
			return nil, domain.ErrDelegationScopeNotHeld()
		}
		if !slices.Contains(granted, scope) {
			granted = append(granted, scope)
		}
	}
	return granted, nil
}

// exchangeExpiry is when an exchange's delegation ends: with the subject's
// session, never later than its parent, and within
// [domain.DelegationExchangeMaxTTL] when neither ends on its own.
func exchangeExpiry(session *domain.Session, parent *domain.Delegation, now time.Time) time.Time {
	expires := now.Add(domain.DelegationExchangeMaxTTL)
	if session != nil && !session.ExpiresAt.IsZero() && session.ExpiresAt.Before(expires) {
		expires = session.ExpiresAt
	}
	if parent != nil && parent.ExpiresAt.Before(expires) {
		expires = parent.ExpiresAt
	}
	return expires
}

// agentTokenError keeps a failure a failure: a server fault named already
// leaves as it is, an unavailable store as unavailable, anything else as
// internal.
func agentTokenError(err error, message string) error {
	if _, ok := errors.AsType[*database.UnavailableError](err); ok {
		return domain.ErrUnavailable().WithParent(err)
	}
	if _, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(err) {
		return err
	}
	return domain.ErrInternal(err).WithMessage(message)
}

var _ AgentTokenService = (*agentTokenService)(nil)
