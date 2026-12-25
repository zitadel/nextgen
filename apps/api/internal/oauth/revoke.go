package oauth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/go-jose/go-jose/v4"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
)

// unsupportedTokenType refuses to revoke a kind of token this server does
// not revoke (RFC 7009 §2.2.1). The library has no constructor for it.
const unsupportedTokenType = "unsupported_token_type"

// Revocation ends the grant of a refresh token its client presents (RFC
// 7009), and with it every access token issued from the grant, since each
// checks its grant on every call (ADR 082, amendment of 2026-12-03).
// VerifyClient has opened the token and authenticated the client the grant
// was given to, through the deployment that serves it now.
//
// Text that is no refresh token of the project is answered as revoked
// (RFC 7009 §2.2): there is nothing to end, and the answer tells the caller
// nothing. An access token the project signed is refused as
// unsupported_token_type: it is not stored (ADR 037), and a client ends what
// it reaches by revoking the refresh token. The token_type_hint decides
// neither: it is only a hint (§2.1).
func (s opServer) Revocation(ctx context.Context, r *op.ClientRequest[oidc.RevocationRequest]) (_ *op.Response, err error) {
	defer func() { keepError(ctx, err) }()
	c := r.Client.(*client)
	token := c.refreshing
	if token == nil {
		signed, err := s.signedAccessToken(ctx, c.projectID, r.Data.Token)
		if err != nil {
			return nil, err
		}
		if signed {
			return nil, op.NewStatusError(
				(&oidc.Error{ErrorType: unsupportedTokenType}).WithDescription("only a refresh token can be revoked; revoke the refresh token of its grant"),
				http.StatusBadRequest,
			)
		}
		return op.NewResponse(nil), nil
	}
	// RFC 7009 §2.1: the token must have been issued to the client that
	// revokes it. The caller holds the token already, so saying so tells it
	// nothing it did not know.
	if token.ClientID != c.id {
		return nil, op.NewStatusError(
			oidc.ErrInvalidGrant().WithDescription("the token was not issued to this client"),
			http.StatusBadRequest,
		)
	}
	if err := s.endGrant(ctx, token, domain.AuthTokenRevokedReasonClientRevoked); err != nil {
		return nil, err
	}
	return op.NewResponse(nil), nil
}

// endGrant ends the grant token belongs to for reason. Its error is the
// answer to the client.
func (s opServer) endGrant(ctx context.Context, token *domain.RefreshToken, reason string) error {
	err := s.refreshTokens.Revoke(ctx, token, reason)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrUnavailable()):
		return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	}
	return op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
}

// signedAccessToken says whether text is a JWS that one of the project's
// token signing keys signed, as its access tokens are; a refresh token is a
// JWE of five parts. Anything else, two dots or not, is no token of the
// project's. A server that cannot read the keys says so rather than guess:
// a client that reads 200 for an access token believes it ended.
func (s opServer) signedAccessToken(ctx context.Context, projectID, text string) (bool, error) {
	if strings.Count(text, ".") != 2 || s.signingKeys == nil {
		return false, nil
	}
	keys, err := s.signingKeys.GetProjectPublicSigningKeys(ctx, projectID, domain.SigningKeyPurposeToken)
	if errors.Is(err, domain.ErrUnavailable()) {
		return false, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	}
	if err != nil {
		return false, op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	}
	algorithms := make([]jose.SignatureAlgorithm, 0, len(keys))
	for _, key := range keys {
		if key.Algorithm != "" && !slices.Contains(algorithms, jose.SignatureAlgorithm(key.Algorithm)) {
			algorithms = append(algorithms, jose.SignatureAlgorithm(key.Algorithm))
		}
	}
	if len(algorithms) == 0 {
		return false, nil
	}
	signed, err := jose.ParseSigned(text, algorithms)
	if err != nil {
		return false, nil
	}
	set := jose.JSONWebKeySet{Keys: keys}
	for _, signature := range signed.Signatures {
		for _, key := range set.Key(signature.Header.KeyID) {
			if _, err := signed.Verify(key); err == nil {
				return true, nil
			}
		}
	}
	return false, nil
}
