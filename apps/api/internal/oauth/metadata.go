package oauth

import (
	"context"
	"net/http"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
)

// authorizationServerMetadata is the RFC 8414 §2 document of an issuer, with
// the fields of the profile this server offers: the authorization code grant
// with PKCE and the refresh token grant, for confidential and public
// clients. It is this server's own type rather than
// [oidc.DiscoveryConfiguration], which always emits the OIDC-only
// request_uri_parameter_supported; every field here is in RFC 8414's
// registry and an empty one is left out.
type authorizationServerMetadata struct {
	Issuer                            string                     `json:"issuer"`
	AuthorizationEndpoint             string                     `json:"authorization_endpoint,omitempty"`
	TokenEndpoint                     string                     `json:"token_endpoint,omitempty"`
	JWKSURI                           string                     `json:"jwks_uri,omitempty"`
	ScopesSupported                   []string                   `json:"scopes_supported,omitempty"`
	ResponseTypesSupported            []oidc.ResponseType        `json:"response_types_supported,omitempty"`
	ResponseModesSupported            []oidc.ResponseMode        `json:"response_modes_supported,omitempty"`
	GrantTypesSupported               []oidc.GrantType           `json:"grant_types_supported,omitempty"`
	TokenEndpointAuthMethodsSupported []oidc.AuthMethod          `json:"token_endpoint_auth_methods_supported,omitempty"`
	CodeChallengeMethodsSupported     []oidc.CodeChallengeMethod `json:"code_challenge_methods_supported,omitempty"`
	// RevocationEndpoint and its auth methods are RFC 8414 §2's for RFC
	// 7009: a client revokes a refresh token there, authenticated as at the
	// token endpoint.
	RevocationEndpoint                     string            `json:"revocation_endpoint,omitempty"`
	RevocationEndpointAuthMethodsSupported []oidc.AuthMethod `json:"revocation_endpoint_auth_methods_supported,omitempty"`
	// AuthorizationResponseIssParameterSupported is RFC 9207 §3's: every
	// answer of the authorization endpoint names the issuer.
	AuthorizationResponseIssParameterSupported bool `json:"authorization_response_iss_parameter_supported,omitempty"`
	// ClientIDMetadataDocumentSupported is the client ID metadata document
	// draft's: a client may present the URL of its document as its client
	// ID.
	ClientIDMetadataDocumentSupported bool `json:"client_id_metadata_document_supported,omitempty"`
	// UserinfoEndpoint is OpenID Connect Discovery's, which the RFC 8414
	// registry holds too: clients read it from either document.
	UserinfoEndpoint string `json:"userinfo_endpoint,omitempty"`
	// AuthorizationGrantProfilesSupported is the identity assertion JWT
	// authorization grant draft's: the jwt-bearer grant takes an ID-JAG.
	AuthorizationGrantProfilesSupported []string `json:"authorization_grant_profiles_supported,omitempty"`
	// DPoPSigningAlgValuesSupported is RFC 9449 §5.1's: a client that proves a
	// key at the token endpoint gets tokens bound to it.
	DPoPSigningAlgValuesSupported []string `json:"dpop_signing_alg_values_supported,omitempty"`
}

// IDJAGGrantProfile names the ID-JAG profile of the jwt-bearer grant in an
// authorization server's metadata.
const IDJAGGrantProfile = "urn:ietf:params:oauth:grant-profile:id-jag"

// ClientDocumentAdmission says whether a project's issuer admits clients that
// present a client ID metadata document (ADR 082 §9).
type ClientDocumentAdmission interface {
	AdmitsClientDocuments(ctx context.Context, projectID string) (bool, error)
}

// metadataServer answers the well-known metadata paths for every issuer. It
// serves RFC 8414 metadata for an issuer the request admitted whose project
// has OAuth enabled, and a 404 for everything else, OpenID Connect
// Discovery included until there is an OIDC layer.
type metadataServer struct {
	op.UnimplementedMetadataServer
	settings  SettingsSource
	endpoints EndpointFactory
	// platformAPI is the API the platform project's issuer signs tokens for,
	// whose scopes that issuer's document lists. Nil, it lists none.
	platformAPI *ProtectedAPI
	// clientDocuments says whether the issuer admits client documents. Nil,
	// none does.
	clientDocuments ClientDocumentAdmission
	// userinfo says whether the server serves userinfo, which the metadata
	// then names.
	userinfo bool
}

func (m metadataServer) AuthorizationServerMetadata(ctx context.Context, _ *op.Request[op.MetadataRequest]) (*op.Response, error) {
	issuer, ok := IssuerFromContext(ctx)
	if !ok {
		return nil, metadataError(issuerError(ctx))
	}
	settings, err := m.settings.Get(ctx, issuer)
	if err != nil {
		return nil, metadataError(err)
	}
	if !settings.Enabled {
		return nil, noMetadata()
	}
	// offline_access is listed because a client asks for it only when it is
	// (it is what gives a grant its refresh token), the standard scopes that
	// release claims from userinfo, and an issuer's API scopes because some
	// clients ask for exactly this list. openid waits for the ID token.
	scopes := append([]string{oidc.ScopeOfflineAccess}, domain.ClaimScopes...)
	if issuer.Platform && m.platformAPI != nil {
		defined, err := m.platformAPI.Scopes()
		if err != nil {
			return nil, metadataError(domain.ErrInternal(err))
		}
		scopes = append(scopes, defined...)
	}
	// Clients choose their document over registering only when the
	// metadata says both that it is read and that `none` authenticates.
	admitsDocuments := false
	if m.clientDocuments != nil {
		if admitsDocuments, err = m.clientDocuments.AdmitsClientDocuments(ctx, issuer.ProjectID); err != nil {
			return nil, metadataError(domain.ErrInternal(err))
		}
	}
	urls := m.endpoints.For(issuer)
	if !m.userinfo {
		urls.Userinfo = ""
	}
	grantTypes := []oidc.GrantType{oidc.GrantTypeCode, oidc.GrantTypeRefreshToken}
	var grantProfiles []string
	if issuer.Platform && m.platformAPI != nil && m.platformAPI.Asserted != "" {
		// The platform's people reach Zitadel's own MCP endpoint on an
		// identity assertion of an issuer a Cross App Access connection trusts.
		grantTypes = append(grantTypes, oidc.GrantTypeBearer)
		grantProfiles = []string{IDJAGGrantProfile}
	}
	return op.NewResponse(authorizationServerMetadata{
		Issuer:                 issuer.URL.String(),
		AuthorizationEndpoint:  urls.Authorization,
		TokenEndpoint:          urls.Token,
		JWKSURI:                urls.JWKS,
		ScopesSupported:        scopes,
		ResponseTypesSupported: []oidc.ResponseType{oidc.ResponseTypeCode},
		ResponseModesSupported: []oidc.ResponseMode{oidc.ResponseModeQuery},
		GrantTypesSupported:    grantTypes,
		// A public client authenticates with nothing (`none`).
		TokenEndpointAuthMethodsSupported:          []oidc.AuthMethod{oidc.AuthMethodBasic, oidc.AuthMethodPost, oidc.AuthMethodNone},
		CodeChallengeMethodsSupported:              []oidc.CodeChallengeMethod{oidc.CodeChallengeMethodS256},
		RevocationEndpoint:                         urls.Revocation,
		RevocationEndpointAuthMethodsSupported:     []oidc.AuthMethod{oidc.AuthMethodBasic, oidc.AuthMethodPost, oidc.AuthMethodNone},
		AuthorizationResponseIssParameterSupported: true,
		ClientIDMetadataDocumentSupported:          admitsDocuments,
		UserinfoEndpoint:                           urls.Userinfo,
		AuthorizationGrantProfilesSupported:        grantProfiles,
		DPoPSigningAlgValuesSupported:              dpop.Algorithms(),
	}), nil
}

// OpenIDConfiguration answers OpenID Connect Discovery with a 404 for every
// issuer. The server is an OAuth 2.0 authorization server only for now: it
// issues no ID token, so it cannot fill the fields Discovery requires, such
// as id_token_signing_alg_values_supported (which must list RS256) and
// subject_types_supported. Clients find the server through the RFC 8414
// document instead. This returns the document once the OIDC layer exists.
func (metadataServer) OpenIDConfiguration(context.Context, *op.Request[op.MetadataRequest]) (*op.Response, error) {
	return nil, noMetadata()
}

// noMetadata is the answer for an issuer this server does not serve
// (RFC 8414 §3.3).
func noMetadata() error {
	return op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("no authorization server at this issuer"), http.StatusNotFound)
}

// metadataError turns the reason a request has no metadata into the
// response: a server fault is a 500, because the server could not decide;
// anything else means "no" and is the 404 of an unknown issuer.
func metadataError(err error) error {
	if domain.IsServerFault(err) {
		return op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	}
	return noMetadata()
}
