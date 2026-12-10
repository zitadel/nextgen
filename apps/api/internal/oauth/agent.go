package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// AgentTokens issues the tokens agents act with (agent-authority contracts
// §2). Nil, client_credentials and token exchange are not served.
type AgentTokens interface {
	ClientCredentials(ctx context.Context, input service.ClientCredentialsInput) (service.IssuedTokens, error)
	Exchange(ctx context.Context, input service.TokenExchangeInput) (service.IssuedTokens, error)
}

// ClientCredentialsExchange gives a confidential client a token for one API
// in its own name: sub is the client, and it acts for nobody. The library
// has authenticated the client, refused a public one, and checked that it
// may use the grant.
func (s opServer) ClientCredentialsExchange(ctx context.Context, r *op.ClientRequest[oidc.ClientCredentialsRequest]) (_ *op.Response, err error) {
	defer func() { keepError(ctx, err) }()
	c := r.Client.(*client)
	if s.agentTokens == nil || c.projectID == domain.PlatformProjectID {
		return nil, oidc.ErrUnsupportedGrantType()
	}
	resource := r.Form.Get("resource")
	if resource == "" {
		return nil, oidc.ErrInvalidRequest().WithDescription("resource is required")
	}
	api, err := s.apiFor(ctx, c.projectID, c.deploymentID, resource, c)
	if err != nil {
		return nil, err
	}
	scopes, err := requestedAPIScopes(r.Data.Scope, api.scopes)
	if err != nil {
		return nil, err
	}
	tokens, err := s.agentTokens.ClientCredentials(ctx, service.ClientCredentialsInput{
		ProjectID: c.projectID,
		Issuer:    s.agentIssuer(ctx, c.projectID),
		ClientID:  c.id,
		Resource:  resource,
		Scopes:    scopes,
		Lifetime:  api.lifetime,
	})
	if err != nil {
		return nil, agentGrantError(err)
	}
	return tokenResponse(tokens), nil
}

// TokenExchange trades a user's access token for one the client acts with
// for the user (RFC 8693): act names the client, nested under the subject
// token's own act, under a new delegation. In the MVP the subject token's
// client must belong to the client's application.
func (s opServer) TokenExchange(ctx context.Context, r *op.ClientRequest[oidc.TokenExchangeRequest]) (_ *op.Response, err error) {
	defer func() { keepError(ctx, err) }()
	c := r.Client.(*client)
	if s.agentTokens == nil || c.public || c.projectID == domain.PlatformProjectID {
		return nil, oidc.ErrUnsupportedGrantType()
	}
	if r.Data.SubjectTokenType != oidc.AccessTokenType {
		return nil, oidc.ErrInvalidRequest().WithDescription("subject_token_type must be urn:ietf:params:oauth:token-type:access_token")
	}
	if r.Data.ActorToken != "" || r.Data.ActorTokenType != "" {
		return nil, oidc.ErrInvalidRequest().WithDescription("actor_token is not supported: the authenticated client is the actor")
	}
	if r.Data.RequestedTokenType != "" && r.Data.RequestedTokenType != oidc.AccessTokenType {
		return nil, oidc.ErrInvalidRequest().WithDescription("requested_token_type must be urn:ietf:params:oauth:token-type:access_token")
	}
	if len(r.Data.Resource) > 1 || len(r.Data.Audience) > 0 {
		return nil, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("name exactly one resource and no audience")
	}
	if len(r.Data.Resource) == 0 || r.Data.Resource[0] == "" {
		return nil, oidc.ErrInvalidRequest().WithDescription("resource is required")
	}
	resource := r.Data.Resource[0]
	api, err := s.apiFor(ctx, c.projectID, c.deploymentID, resource, c)
	if err != nil {
		return nil, err
	}
	tokens, err := s.agentTokens.Exchange(ctx, service.TokenExchangeInput{
		ProjectID:    c.projectID,
		ClientID:     c.id,
		SubjectToken: r.Data.SubjectToken,
		Resource:     resource,
		Defined:      api.scopes,
		Requested:    r.Data.Scopes,
		Lifetime:     api.lifetime,
		SameApplication: func(ctx context.Context, subjectClientID string) (bool, error) {
			return s.sameApplication(ctx, c, subjectClientID)
		},
	})
	if err != nil {
		return nil, agentGrantError(err)
	}
	return op.NewResponse(&oidc.TokenExchangeResponse{
		AccessToken:     tokens.AccessToken,
		IssuedTokenType: oidc.AccessTokenType,
		TokenType:       oidc.BearerToken,
		ExpiresIn:       uint64(tokens.ExpiresIn.Seconds()),
		Scopes:          tokens.Scopes,
	}), nil
}

// sameApplication reports whether subjectClientID is a client of c's
// application. A client of no application (one with a metadata document,
// the CLI) shares none.
func (s opServer) sameApplication(ctx context.Context, c *client, subjectClientID string) (bool, error) {
	if s.apis == nil {
		return false, nil
	}
	own, err := s.apis.ApplicationOf(ctx, c.projectID, c.deploymentID, c.id)
	if err != nil {
		return false, err
	}
	// A token of the approval page is never the subject of an exchange
	// (docs/design/api/agent-authority.md §4).
	if own == "" || (s.approvalClient != "" && subjectClientID == s.approvalClient) {
		return false, nil
	}
	if subjectClientID == c.id {
		return true, nil
	}
	other, err := s.apis.ApplicationOf(ctx, c.projectID, c.deploymentID, subjectClientID)
	if errors.Is(err, domain.ErrApplicationClientNotFound()) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return other == own, nil
}

// agentIssuer is the iss of a client's own token: the issuer the request
// derived when it came through an admitted origin, otherwise the project's
// back-channel issuer, the base every jwks_uri of the project sits under
// (agent-authority contracts §2).
func (s opServer) agentIssuer(ctx context.Context, projectID string) string {
	if issuer, ok := IssuerFromContext(ctx); ok {
		return issuer.URL.String()
	}
	return BackChannelIssuer(s.publicBase, projectID)
}

// BackChannelIssuer is the issuer of a project's tokens that no origin
// issued: the public base, Prefix and the project. It serves no metadata.
func BackChannelIssuer(publicBase *url.URL, projectID string) string {
	if publicBase == nil {
		return ""
	}
	issuer := *publicBase
	issuer.Path = strings.TrimSuffix(issuer.Path, "/") + Prefix + "/" + projectID
	issuer.RawQuery, issuer.Fragment = "", ""
	return issuer.String()
}

// requestedAPIScopes are the scopes of the API a request asked for, which
// must all be the API's; none asked is none granted.
func requestedAPIScopes(requested, defined []string) ([]string, error) {
	granted := []string{}
	for _, scope := range requested {
		if !slices.Contains(defined, scope) {
			// The scope is not echoed: it is the client's own text.
			return nil, oidc.ErrInvalidScope().WithDescription("a requested scope is not one of the API's")
		}
		if !slices.Contains(granted, scope) {
			granted = append(granted, scope)
		}
	}
	return granted, nil
}

// agentGrantError is the answer to an agent grant that failed with err.
func agentGrantError(err error) error {
	switch {
	case errors.Is(err, domain.ErrDelegationSubjectInvalid()):
		return oidc.ErrInvalidGrant().WithDescription("the subject token is invalid, expired or revoked").WithParent(err)
	case errors.Is(err, domain.ErrDelegationOtherApplication()):
		return oidc.ErrInvalidGrant().WithDescription("the subject token belongs to a client of another application").WithParent(err)
	case errors.Is(err, domain.ErrDelegationScopeNotHeld()):
		return oidc.ErrInvalidScope().WithDescription("a requested scope is not held by the subject token").WithParent(err)
	case errors.Is(err, domain.ErrUnavailable()):
		return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	}
	return oidc.ErrServerError().WithParent(err)
}
