package oauth

import (
	"context"
	"time"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// ClientResolver finds a client of the project's applications (ADR 082 §3):
// a registered application at its newest revision, a declared one at the
// revision the serving release pins. An unknown client is
// [domain.ErrApplicationClientNotFound], and a client of a revoked release is
// [domain.ErrReleaseRevoked].
type ClientResolver interface {
	// Client finds the client for the release of deploymentID.
	Client(ctx context.Context, projectID, deploymentID, clientID string) (domain.ApplicationClientDocument, error)
	// AuthenticateClient finds the client when it is confidential and secret
	// is its secret: one of a registered client's stored secrets, or the
	// variable a declared client names in the deployment that serves it. That
	// deployment is the one on ctx, or else deploymentID, which a registered
	// client ignores. A public client, or a wrong or empty secret, is
	// [domain.ErrApplicationClientSecretInvalid]. A declared client with no
	// deployment is [domain.ErrReleaseNotDeployed], and one whose
	// deploymentID the project does not have is
	// [domain.ErrDeploymentNotFound].
	AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*service.ServedApplicationClient, error)
}

// client is a client as the library reads it, for one request.
type client struct {
	id string
	// projectID is the project a token request authenticated the client in.
	projectID    string
	redirectURIs []string
	grantTypes   []oidc.GrantType
	// public is whether the client holds no secret (ADR 082 §3): it proves
	// itself with PKCE and authenticates with nothing.
	public bool
	// firstParty is whether the client is the project's own (ADR 082 §3),
	// which decides the APIs of the project it may ask for.
	firstParty bool
	// deploymentID is the deployment a token request resolved the client in.
	deploymentID string
	// refreshing is the refresh token a refresh request presented, as
	// VerifyClient opened it to find the deployment that serves the client.
	refreshing *domain.RefreshToken
	// settings are the issuer's, read when the client was resolved, so
	// Authorize stores the deployment the client came from.
	settings Settings
	// requested are the scopes an authorization request asked for, as it
	// sent them: the library drops those it does not know before Authorize.
	requested []string
}

// newClient wraps doc, the client holding clientID.
func newClient(clientID string, doc domain.ApplicationClientDocument) *client {
	c := &client{id: clientID, redirectURIs: doc.RedirectURIs, public: doc.IsPublic(), firstParty: doc.IsFirstParty}
	for _, grant := range doc.GrantTypes {
		c.grantTypes = append(c.grantTypes, oidc.GrantType(grant))
	}
	return c
}

func (c *client) GetID() string                    { return c.id }
func (c *client) RedirectURIs() []string           { return c.redirectURIs }
func (c *client) PostLogoutRedirectURIs() []string { return nil }

// ApplicationType picks the library's redirect policy. A confidential client
// is a web one. A public client is a native one, so that a custom scheme and
// plain http on loopback are accepted, on any port (RFC 8252 §7.3).
func (c *client) ApplicationType() op.ApplicationType {
	if c.public {
		return op.ApplicationTypeNative
	}
	return op.ApplicationTypeWeb
}

func (c *client) AuthMethod() oidc.AuthMethod {
	if c.public {
		return oidc.AuthMethodNone
	}
	return oidc.AuthMethodBasic
}

func (c *client) ResponseTypes() []oidc.ResponseType {
	return []oidc.ResponseType{oidc.ResponseTypeCode}
}
func (c *client) GrantTypes() []oidc.GrantType                                 { return c.grantTypes }
func (c *client) AccessTokenType() op.AccessTokenType                          { return op.AccessTokenTypeBearer }
func (c *client) IDTokenLifetime() time.Duration                               { return 0 }
func (c *client) DevMode() bool                                                { return false }
func (c *client) IsScopeAllowed(string) bool                                   { return false }
func (c *client) IDTokenUserinfoClaimsAssertion() bool                         { return false }
func (c *client) ClockSkew() time.Duration                                     { return 0 }
func (c *client) RestrictAdditionalIdTokenScopes() func([]string) []string     { return nil }
func (c *client) RestrictAdditionalAccessTokenScopes() func([]string) []string { return nil }

// LoginURL is only read by the library's legacy server; Authorize builds the
// login redirect itself.
func (c *client) LoginURL(string) string { return "" }

var _ op.Client = (*client)(nil)
