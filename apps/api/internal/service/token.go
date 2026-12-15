package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ---- Interface -------------------------------------------------------------

type TokenService interface {
	GenerateJWE(ctx context.Context, data *domain.Token) (string, error)
	RevokeToken(ctx context.Context, projectID, tokenID string) error
	IntrospectToken(ctx context.Context, token string) (*domain.Token, error)
	GetActivePreviewToken(ctx context.Context, projectID string) (*domain.Token, error)
}

// SessionTokenIntrospector is an optional extension of TokenService that joins
// the linked session's current token_id and expires_at onto the token lookup
// so session-cookie endpoints can verify liveness in one round trip.
type SessionTokenIntrospector interface {
	IntrospectSessionToken(ctx context.Context, token string) (*domain.Token, *SessionTokenStatus, error)
}

// ---- Implementation -------------------------------------------------------------

type tokenService struct {
	keys   KeyService
	v2Pool StatementPool
}

func NewTokenService(
	keys KeyService,
	v2Pool StatementPool,
) TokenService {
	return &tokenService{
		keys:   keys,
		v2Pool: v2Pool,
	}
}

func (s *tokenService) GenerateJWE(ctx context.Context, data *domain.Token) (_ string, err error) {
	ctx, end := startSpan(ctx, "TokenService.GenerateJWE")
	defer end(&err)

	// Spanner may retry this callback after abort; CreateToken keep-if-sets
	// data.TokenID so a second attempt does not reject the minted id.
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().CreateToken(ctx, data); err != nil {
			return err
		}
		return emitAuthTokenIssued(ctx, tx.Statements(), data.ProjectID, data.TokenID, data.SessionID, tokenUserID(data), data.Scope, "")
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return "", de
		}
		return "", domain.ErrInternal(err).WithMessage(fmt.Sprintf("failed to persist token record: %v", err))
	}
	tokenCrypter, err := s.keys.GetProjectCrypter(ctx, data.ProjectID, domain.EncryptionKeyPurposeToken)
	if err != nil {
		return "", err
	}
	return data.JWE(tokenCrypter)
}

func (s *tokenService) GetActivePreviewToken(ctx context.Context, projectID string) (_ *domain.Token, err error) {
	ctx, end := startSpan(ctx, "TokenService.GetActivePreviewToken")
	defer end(&err)

	opts := &database.ListOptions[domain.TokenField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TokenFieldProjectID), projectID),
			database.Equal(database.Col(domain.TokenFieldType), domain.TokenTypeProjectPreview.String()),
		),
		Pagination: database.Page[domain.TokenField]{
			Limit: 100,
			OrderBy: database.OrderBy[domain.TokenField]{
				// token_id breaks ties so the page is deterministic.
				Columns: []database.Column[domain.TokenField]{
					database.Col(domain.TokenFieldCreatedAt),
					database.Col(domain.TokenFieldTokenID),
				},
			},
		},
	}
	result, err := s.v2Pool.Statements().ListTokens(ctx, opts)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to get token")
	}
	now := time.Now()
	for token, err := range result.Iterate(func(cursor []byte) (*database.ListResult[*domain.Token], error) {
		opts.Pagination.Cursor = cursor
		return s.v2Pool.Statements().ListTokens(ctx, opts)
	}) {
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to get token")
		}

		if token.Active(now) {
			return token, nil
		}
	}
	return nil, domain.TokenNotFound()
}

func (s *tokenService) RevokeToken(ctx context.Context, projectID, tokenID string) (err error) {
	ctx, end := startSpan(ctx, "TokenService.RevokeToken")
	defer end(&err)

	if tokenID == "" {
		return nil
	}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		// Read before the delete: the event names the user and session whose
		// token it was. A miss is the idempotent success below: no event for
		// a token that was never there.
		token, err := tx.Statements().GetTokenByID(ctx, projectID, tokenID)
		if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
			return nil
		}
		if err != nil {
			return err
		}
		deleted, err := tx.Statements().DeleteTokenByID(ctx, projectID, tokenID)
		if err != nil {
			return err
		}
		if !deleted {
			return nil
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthTokenRevoked,
			Category:   domain.EventCategoryAuth,
			ProjectID:  projectID,
			EntityType: "token",
			EntityID:   tokenID,
			UserID:     token.UserID,
			SessionID:  token.SessionID,
			Payload:    domain.AuthTokenRevokedPayload{},
		})
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to revoke token")
	}
	return nil
}

func tokenUserID(tok *domain.Token) *string {
	if tok.UserID == "" {
		return nil
	}
	uid := tok.UserID
	return &uid
}

func (s *tokenService) IntrospectToken(ctx context.Context, token string) (_ *domain.Token, err error) {
	ctx, end := startSpan(ctx, "TokenService.IntrospectToken")
	defer end(&err)
	payload, _, err := s.introspect(ctx, token, false)
	return payload, err
}

func (s *tokenService) IntrospectSessionToken(ctx context.Context, token string) (_ *domain.Token, _ *SessionTokenStatus, err error) {
	ctx, end := startSpan(ctx, "TokenService.IntrospectSessionToken")
	defer end(&err)
	return s.introspect(ctx, token, true)
}

func (s *tokenService) introspect(ctx context.Context, token string, withSession bool) (_ *domain.Token, _ *SessionTokenStatus, err error) {
	// err is the named result, so this sees every return below.
	start := time.Now()
	defer func() {
		metrics.RecordCredentialValidation(ctx, credentialResult(err), time.Since(start))
	}()

	payload, err := domain.ParseAndValidateToken(ctx, token,
		func(ctx context.Context, keyID string, algorithm jose.ContentEncryption) (op.Decrypter, error) {
			return s.keys.GetCrypter(ctx, keyID, algorithm)
		},
	)
	if err != nil {
		return nil, nil, err
	}
	if !payload.IsRevocable() {
		return payload, nil, nil
	}
	// Credentials minted before token records existed carry no `jti`. They stay
	// authentic — a token cannot be forged without the encryption key — so they
	// keep working, unrevocable, until they are reissued. HandleOAuth2 no longer
	// honors that promise for typeless (pre-#760) JWEs: TokenTypeUnspecified is
	// not a project secret, so those bearers fail the security requirement.
	if payload.TokenID == "" {
		return payload, nil, nil
	}

	var (
		record *domain.Token
		status *SessionTokenStatus
	)
	if withSession && payload.Type == domain.TokenTypeSessionToken {
		var joined SessionTokenStatus
		record, joined, err = s.v2Pool.Statements().GetTokenWithSession(ctx, payload.ProjectID, payload.TokenID)
		if err == nil {
			status = &joined
		}
	} else {
		record, err = s.v2Pool.Statements().GetTokenByID(ctx, payload.ProjectID, payload.TokenID)
	}
	revocation := metrics.RevocationError
	defer func() { metrics.RecordRevocationCheck(ctx, revocation) }()
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			revocation = metrics.RevocationRevoked
			return nil, nil, domain.ErrTokenRevoked()
		}
		// A classified failure keeps its code, so a token store that is
		// unavailable answers 503, not 500, and clients retry.
		if mapped := mapStorageError(err); mapped != err {
			return nil, nil, mapped
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to read token record")
	}
	if !record.Active(time.Now()) {
		revocation = metrics.RevocationRevoked
		return nil, nil, domain.ErrTokenRevoked()
	}
	revocation = metrics.RevocationActive

	return payload, status, nil
}
