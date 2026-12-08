package oauth

import (
	"context"
	"errors"
	"net/http"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// invalidToken is RFC 6750 §3.1's error for an access token that is
// malformed, expired, revoked or not for this endpoint. The library has no
// constructor for it.
const invalidToken = "invalid_token"

// AccessTokenVerifiers verifies the access tokens of projectID's issuers:
// issuer is the exact `iss` they carry, or empty for any of the project's
// issuers.
type AccessTokenVerifiers func(projectID, issuer string) service.AccessTokenVerifier

// UserInfo answers who an access token was issued for: `sub`, and no other
// claim, since the server releases none from the user schema yet.
// TODO(ADR 082 step 3): require `openid`, and release the claims of the
// token's scopes, once the server grants them.
//
// The token is one an issuer of the tenant's project signed without a
// `resource`, so its audience is its client (ADR 082 §5). A token for an
// API is refused: that API is its audience, not this endpoint. The token
// comes in the Authorization header or the form body (RFC 6750 §2.1 and
// §2.2), never in the URL.
func (s opServer) UserInfo(ctx context.Context, r *op.Request[oidc.UserInfoRequest]) (_ *op.Response, err error) {
	if s.accessTokens == nil {
		return s.UnimplementedServer.UserInfo(ctx, r)
	}
	defer func() { keepError(ctx, err) }()
	// RFC 6750 §2.3: a URL ends up in logs and in a browser's history.
	if r.URL.Query().Has("access_token") {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the access token must not be in the URL"), http.StatusBadRequest)
	}
	// RFC 6750 §2: a client uses one method to send the token.
	if r.PostForm.Has("access_token") && r.Header.Get("Authorization") != "" {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the access token must be sent in one way only"), http.StatusBadRequest)
	}
	if err := repeatedParameter(r.Form); err != nil {
		return nil, err
	}
	// One answer whatever is wrong with the token, so the endpoint tells
	// nobody which projects exist or why a token stopped working. The
	// cause stays in the log only.
	refused := func(cause error) error {
		return op.NewStatusError(
			(&oidc.Error{ErrorType: invalidToken}).WithDescription("the access token is invalid, expired or revoked").WithParent(cause),
			http.StatusUnauthorized,
		)
	}
	projectID, platform, err := tenantProject(op.TenantFromContext(ctx), s.platformEnabled)
	if err != nil {
		return nil, refused(err)
	}
	// The platform project has one issuer. A customer project has one per
	// origin its login is served from, and the token comes to the back
	// channel, which is none of them.
	issuer := ""
	if platform {
		issuer = s.platformIssuer
	}
	token, err := s.accessTokens(projectID, issuer).Verify(ctx, r.Data.AccessToken)
	switch {
	case err == nil:
	case errors.Is(err, domain.ErrInvalidToken()), errors.Is(err, domain.ErrTokenRevoked()):
		return nil, refused(err)
	// The client must not read an outage as its token's end and drop it.
	case errors.Is(err, domain.ErrUnavailable()):
		return nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	default:
		return nil, op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	}
	if len(token.Audience) != 1 || token.Audience[0] != token.ClientID {
		return nil, refused(errors.New("the access token was issued for an API"))
	}
	return op.NewResponse(&oidc.UserInfo{Subject: token.UserID}), nil
}
