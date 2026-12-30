package oauth

import (
	"net/http"
	"net/url"
	"time"

	"github.com/rs/cors"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

// Config builds the handlers of the OAuth server.
type Config struct {
	// PublicBase is the server's own address, its origin spelled as a
	// browser does: it hosts the back-channel endpoints of every issuer
	// and the platform project's issuer.
	PublicBase *url.URL
	// PlatformEnabled says whether the deployment has a platform project,
	// whose issuer is the empty tenant.
	PlatformEnabled bool
	Admission       Admission
	// Projects finds the project of a back-channel request, which no
	// Admission sees.
	Projects projectReader
	Settings SettingsSource
	Clients  ClientResolver
	// ClientDocuments says whether a project's issuer admits clients that
	// present a client ID metadata document, which its metadata then says
	// too. Nil, none does.
	ClientDocuments ClientDocumentAdmission
	AuthRequests    AuthRequestStore
	// RefreshTokens renews grants. Nil, the refresh grant is not served.
	RefreshTokens RefreshStore
	// AccessTokens verifies the access tokens userinfo is called with. Nil,
	// userinfo is not served.
	AccessTokens AccessTokenVerifiers
	// UserSchemas reads the user schemas whose x-claim annotations userinfo
	// releases claims by. Userinfo needs it beside AccessTokens.
	UserSchemas UserSchemaReader
	SigningKeys SigningKeys
	// JWKSMaxAge is how long a verifier may cache a project's JWKS: the
	// propagation window of ADR 039 §1.
	JWKSMaxAge time.Duration
	// PlatformLoginPath is the path of the platform project's login page on
	// the public base's origin: the Console's sign-in. The platform issuer is
	// never reached through an app's proxy, so no request names it. Empty,
	// the issuer sends a browser to the default path.
	PlatformLoginPath string
	// PlatformAPI is the API the platform project's issuer signs tokens for:
	// the server's own (ADR 036, amendment of 2026-11-25). Nil, no request
	// may name a resource.
	PlatformAPI *ProtectedAPI
	// Assertions and IssuerKeys serve the jwt-bearer grant with identity
	// assertions (ID-JAG) of the issuers the platform project's id_jag
	// connections trust,
	// for PlatformAPI.Asserted. Nil, it is not served.
	Assertions AssertionGrants
	IssuerKeys IssuerKeys
	// Proofs remembers the DPoP proofs of token requests, and ProofWindow is
	// how far the time of one may be from the server's.
	Proofs      ProofStore
	ProofWindow time.Duration
}

// Handlers are the two handlers of the OAuth server. Metadata answers the
// well-known paths and OP the endpoints; Mount puts both on a mux.
type Handlers struct {
	Metadata *op.MetadataHandler
	OP       http.Handler
	// CLIClient serves the CLI's client document on the platform issuer.
	// Nil, the server has no platform project.
	CLIClient http.Handler
}

// server holds what the issuer middleware shares between the handlers.
type server struct {
	platformEnabled bool
	publicBase      *url.URL
	admission       Admission
	// servesUserinfo is whether userinfo answers, rather than 404.
	servesUserinfo bool
}

// opServer is the OP behind the endpoints. It answers 404, with the error
// page for a browser, at every endpoint not implemented yet.
type opServer struct {
	op.UnimplementedServer
	platformEnabled bool
	projects        projectReader
	settings        SettingsSource
	clients         ClientResolver
	authRequests    AuthRequestStore
	refreshTokens   RefreshStore
	accessTokens    AccessTokenVerifiers
	userSchemas     UserSchemaReader
	// platformIssuer is the `iss` of the platform project's tokens; empty
	// without a public base.
	platformIssuer string
	signingKeys    SigningKeys
	jwksMaxAge     time.Duration
	platformAPI    *ProtectedAPI
	platformLogin  string
	assertions     AssertionGrants
	issuerKeys     IssuerKeys
	endpoints      EndpointFactory
	proofs         ProofStore
	proofWindow    time.Duration
}

// New builds the handlers. Both take the same tenant prefix and the same
// issuer middleware, so a request to an issuer's well-known path and one
// to its endpoints derive the same issuer.
func New(cfg Config) *Handlers {
	s := &server{
		platformEnabled: cfg.PlatformEnabled,
		publicBase:      cfg.PublicBase,
		admission:       cfg.Admission,
		servesUserinfo:  cfg.AccessTokens != nil,
	}
	metadata := op.RegisterMetadataServer(
		metadataServer{
			settings:        cfg.Settings,
			endpoints:       NewEndpointFactory(cfg.PublicBase),
			platformAPI:     cfg.PlatformAPI,
			clientDocuments: cfg.ClientDocuments,
			userinfo:        cfg.AccessTokens != nil,
		},
		op.WithTenantPrefix(Prefix),
		op.WithHTTPMiddleware(httputil.WithForwardedNoStore, s.withIssuer),
		op.WithServerCORSOptions(corsOptions()),
	)
	platformIssuer := ""
	if cfg.PublicBase != nil {
		platformIssuer = PlatformIssuer(cfg.PublicBase)
	}
	ops := opServer{
		platformEnabled: cfg.PlatformEnabled,
		projects:        cfg.Projects,
		settings:        cfg.Settings,
		clients:         cfg.Clients,
		authRequests:    cfg.AuthRequests,
		refreshTokens:   cfg.RefreshTokens,
		accessTokens:    cfg.AccessTokens,
		userSchemas:     cfg.UserSchemas,
		platformIssuer:  platformIssuer,
		signingKeys:     cfg.SigningKeys,
		jwksMaxAge:      cfg.JWKSMaxAge,
		platformAPI:     cfg.PlatformAPI,
		platformLogin:   cfg.PlatformLoginPath,
		assertions:      cfg.Assertions,
		issuerKeys:      cfg.IssuerKeys,
		endpoints:       NewEndpointFactory(cfg.PublicBase),
		proofs:          cfg.Proofs,
		proofWindow:     cfg.ProofWindow,
	}
	opHandler := op.RegisterServer(ops, opEndpoints(),
		op.WithTenantPrefix(Prefix),
		op.WithHTTPMiddleware(httputil.WithForwardedNoStore, withoutLoggedState, s.withErrorPages, s.withIssuer, withIssuerInRefusals, withCrossSitePostAsGet),
		op.WithServerCORSOptions(corsOptions()),
	)
	handlers := &Handlers{Metadata: metadata, OP: opHandler}
	if cfg.PlatformEnabled && cfg.PublicBase != nil {
		handlers.CLIClient = cliClientDocument(CLIClientID(cfg.PublicBase))
	}
	return handlers
}

// Mount registers the handlers on mux, each through wrap. Every pattern is
// explicit, so a root catch-all registered beside them does not swallow
// them: the well-known paths of RFC 8414 at the root, the OpenID Connect
// Discovery form under each issuer, and the endpoints under Prefix. The OP
// handler receives the full path and strips the tenant itself.
func (h *Handlers) Mount(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	metadata := wrap(h.Metadata)
	mux.Handle("/.well-known/", metadata)
	mux.Handle(Prefix+"/{tenant}"+oidc.DiscoveryEndpoint, metadata)
	mux.Handle(Prefix+oidc.DiscoveryEndpoint, metadata)
	if h.CLIClient != nil {
		mux.Handle(http.MethodGet+" "+Prefix+domain.CLIClientDocumentPath, wrap(h.CLIClient))
	}
	// Every endpoint has a pattern of its own, under a project's issuer and
	// under the platform project's, so a request's server span and log line
	// name the endpoint (http.route "/oauth/{tenant}/token") instead of the
	// catch-all, which would put every token, authorize and JWKS request
	// under one route. The OP handler still receives the full path; the
	// catch-all keeps what no endpoint names.
	endpoints := wrap(h.OP)
	for _, path := range opEndpointPaths() {
		mux.Handle(Prefix+"/{tenant}"+path, endpoints)
		mux.Handle(Prefix+path, endpoints)
	}
	mux.Handle(Prefix+"/", endpoints)
}

// corsOptions let a browser on any origin read the metadata and call the
// endpoints without credentials (ADR 081 §6): the public client's requests
// carry no cookie, and the confidential client's never come from a
// browser. A public client in a browser may prove a key.
func corsOptions() *cors.Options {
	return &cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowCredentials: false,
		AllowedMethods:   []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodOptions},
		AllowedHeaders:   []string{"Authorization", "Content-Type", oidc.DPoPHeader},
	}
}
