package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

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

// UserSchemaReader reads one of a project's schemas by its id: the revision
// a user was written under ([domain.User.SchemaURL]). teamID is unused.
type UserSchemaReader interface {
	GetSchema(ctx context.Context, projectID, teamID, schemaID string) (*domain.JSONSchema, error)
}

// UserInfo answers who an access token was issued for: `sub`, and the
// standard claims the token's scopes release from the user's schema
// (ADR 082 §6, [domain.StandardClaims]). The claims come from the schema
// revision the user was written under, as the user's values do.
// TODO(ADR 082 step 3): require `openid` once the server issues ID tokens.
//
// The token is one an issuer of the tenant's project signed without a
// `resource`, so its audience is its client (ADR 082 §5). A token for an
// API is refused: that API is its audience, not this endpoint. The token
// comes in the Authorization header or the form body (RFC 6750 §2.1 and
// §2.2), never in the URL. As a refresh does, userinfo resolves the newest
// deployment to the token's issuer and refuses the token once the
// authorization server is off there or its client is gone (ADR 081 §10).
func (s opServer) UserInfo(ctx context.Context, r *op.Request[oidc.UserInfoRequest]) (_ *op.Response, err error) {
	if s.accessTokens == nil {
		return s.UnimplementedServer.UserInfo(ctx, r)
	}
	defer func() { keepError(ctx, err) }()
	// The library reads a parameter's name in any case, so these checks do
	// too.
	// RFC 6750 §2.3: a URL ends up in logs and in a browser's history.
	for name := range r.URL.Query() {
		if strings.EqualFold(name, "access_token") {
			return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the access token must not be in the URL"), http.StatusBadRequest)
		}
	}
	inBody := 0
	for name, values := range r.PostForm {
		if strings.EqualFold(name, "access_token") {
			inBody += len(values)
		}
	}
	// Authorization is not a list (RFC 9110 §5.3), and the library would
	// read the first of several.
	if len(r.Header.Values("Authorization")) > 1 {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the Authorization header is repeated"), http.StatusBadRequest)
	}
	// RFC 6750 §2: a client uses one method to send the token. The library
	// reads the header only when its scheme is Bearer.
	authorization := r.Header.Get("Authorization")
	bearer := len(authorization) >= len(oidc.PrefixBearer) && strings.EqualFold(authorization[:len(oidc.PrefixBearer)], oidc.PrefixBearer)
	if inBody > 0 && bearer {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the access token must be sent in one way only"), http.StatusBadRequest)
	}
	if err := repeatedParameter(r.Form); err != nil {
		return nil, err
	}
	if inBody > 1 {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("a parameter is repeated"), http.StatusBadRequest)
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
	// Userinfo does not check DPoP proofs, so refuse bound tokens.
	if token.KeyThumbprint != "" {
		return nil, refused(errors.New("the access token is bound to a key"))
	}
	if len(token.Audience) != 1 || token.Audience[0] != token.ClientID {
		return nil, refused(errors.New("the access token was issued for an API"))
	}
	issuerURL, err := url.Parse(token.Issuer)
	if err != nil {
		return nil, op.NewStatusError(oidc.ErrServerError().WithParent(fmt.Errorf("the access token's issuer: %w", err)), http.StatusInternalServerError)
	}
	settings, err := s.settings.Get(ctx, Issuer{ProjectID: projectID, URL: issuerURL, Platform: platform})
	switch {
	case errors.Is(err, domain.ErrUnavailable()):
		return nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	case err != nil:
		return nil, op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	case !settings.Enabled:
		return nil, refused(errors.New("the authorization server is off at the token's issuer"))
	}
	_, err = s.clients.Client(ctx, projectID, settings.DeploymentID, token.ClientID)
	if answer := clientLookupFault(err); answer != nil {
		return nil, answer
	}
	if err != nil {
		return nil, refused(err)
	}
	info := &oidc.UserInfo{Subject: token.UserID}
	// A token without a scope that releases claims needs no schema.
	if !slices.ContainsFunc(token.Scopes, func(scope string) bool { return slices.Contains(domain.ClaimScopes, scope) }) {
		return op.NewResponse(info), nil
	}
	schema, err := s.userSchemas.GetSchema(ctx, projectID, "", token.User.SchemaURL)
	switch {
	case errors.Is(err, domain.ErrUnavailable()):
		return nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	case err != nil:
		return nil, op.NewStatusError(oidc.ErrServerError().WithParent(fmt.Errorf("the user's schema: %w", err)), http.StatusInternalServerError)
	}
	info.Claims = domain.StandardClaims(schema.Schema, token.User.Attributes, token.Scopes)
	return op.NewResponse(info), nil
}
