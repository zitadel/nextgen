package oauth

import (
	"context"
	"errors"
	"net/http"
	"strings"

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
// nothing. An access token is refused as unsupported_token_type: it is not
// stored (ADR 037), and a client ends what it reaches by revoking the
// refresh token.
func (s opServer) Revocation(ctx context.Context, r *op.ClientRequest[oidc.RevocationRequest]) (_ *op.Response, err error) {
	defer func() { keepError(ctx, err) }()
	c := r.Client.(*client)
	token := c.refreshing
	if token == nil {
		if r.Data.TokenTypeHint == "access_token" || isCompactJWS(r.Data.Token) {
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
	if err := s.refreshTokens.Revoke(ctx, token); err != nil {
		if errors.Is(err, domain.ErrUnavailable()) {
			return nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
		}
		return nil, op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	}
	return op.NewResponse(nil), nil
}

// isCompactJWS says whether text has the three parts of a signed JWT, as an
// access token does; a refresh token is a JWE of five.
func isCompactJWS(text string) bool {
	return strings.Count(text, ".") == 2
}
