package api

import (
	"encoding/json"
	"net/url"
	"sync/atomic"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

type Handler struct {
	// UnimplementedHandler is embedded to provide default "not implemented"
	// responses for all endpoints, so only implemented methods need to be defined.
	api.UnimplementedHandler

	flowService           service.FlowService
	authAttemptService    service.AuthAttemptService
	sessionService        service.SessionService
	projectService        service.ProjectService
	userService           service.UserService
	schemaService         *service.SchemaService
	flowDefinitionService service.FlowDefinitionService
	teamService           *service.TeamService
	brandingService       *service.BrandingService
	oauthSettingsService  *service.OAuthSettingsService
	policyService         *service.PolicyService
	releaseService        service.ReleaseService
	deploymentService     *service.DeploymentService
	idpConnectionService  service.IDPConnectionService
	// teamConnections serves the teams' own connections (see
	// WithTeamConnections); nil answers them not implemented.
	teamConnections    *service.TeamConnectionService
	applicationService service.ApplicationService
	eventService       *service.EventService
	tokenService       service.TokenService
	keyService         service.KeyService
	claimService       service.ClaimService
	grantService       *service.GrantService
	invitationService  *service.InvitationService
	destinationService *service.DestinationService
	devInboxService    *service.DevInboxService
	consentService     service.ConsentService
	delegationService  service.DelegationService
	trustedIssuers     *service.TrustedIssuerService
	// decisionService serves the decision operations (see
	// WithDecisionService); nil answers them not implemented.
	decisionService *service.DecisionService
	// authorizationService serves the relation operations (see
	// WithAuthorizationService); nil answers them not implemented.
	authorizationService *service.AuthorizationService
	// approvalBase is the server's public base, where approval pages are.
	approvalBase *url.URL
	// approvalService serves the approval operations.
	approvalService *service.ApprovalService
	// approvalClientID is the approval page's client on every issuer.
	approvalClientID string
	// platformIssuer is the platform project's issuer, where one of
	// Zitadel's own operations is approved.
	platformIssuer  string
	variableService service.VariableService
	// personalAccessTokens serves the /users/me/personal_access_tokens
	// operations (see WithPersonalAccessTokenService); nil answers them as on
	// a server without a platform project.
	personalAccessTokens service.PersonalAccessTokenService
	runtime              *service.RuntimeResolver
	pool                 *service.DB
	// liveConfig serves the login config operations and makes a new
	// project's default config live (see WithLiveConfig); nil answers them
	// not implemented.
	liveConfig *service.LiveConfigService

	// platformProjectID is the deployment's platform project (ADR 046 §2):
	// the reserved domain.PlatformProjectID, the only one PlatformConfig.Validate
	// admits. Tests give it a minted id so harnesses sharing a database each own
	// one. Empty means the deployment has none, so claim/complete rejects every
	// session.
	platformProjectID string
	// platformOperatorsNamed says platform.operators names an operator (ADR
	// 075 §4). Where it names none, the platform project's admins stand in
	// where ADR 094 asks for an operator (see WithPlatformOperatorsNamed).
	// Nil counts as named, so a handler built without it grants no stand-in.
	platformOperatorsNamed *atomic.Bool
	// personalTeams is optional (see WithPersonalTeamEnsurer); nil skips the
	// exchange-time ensure.
	personalTeams service.PersonalTeamEnsurer
	// builtinBases resolves a schema path id given as a built-in schema's
	// `$id` under whichever base the project stores it (see
	// WithBuiltinSchemaBases); the zero value resolves ids as written.
	builtinBases domain.BuiltinSchemaBases
	// readiness is the database /readyz pings (see WithReadinessCheck); nil
	// answers every readiness probe with 503.
	readiness Pinger
}

func NewHandler(
	flowService service.FlowService,
	authAttemptService service.AuthAttemptService,
	sessionService service.SessionService,
	projectService service.ProjectService,
	userService service.UserService,
	schemaService *service.SchemaService,
	flowDefinitionService service.FlowDefinitionService,
	teamService *service.TeamService,
	brandingService *service.BrandingService,
	releaseService service.ReleaseService,
	deploymentService *service.DeploymentService,
	idpConnectionService service.IDPConnectionService,
	applicationService service.ApplicationService,
	eventService *service.EventService,
	tokenService service.TokenService,
	keyService service.KeyService,
	claimService service.ClaimService,
	grantService *service.GrantService,
	variableService service.VariableService,
	pool *service.DB,
	platformProjectID string,
) *Handler {
	return &Handler{
		consentService:        service.NewConsentService(pool),
		delegationService:     service.NewDelegationService(pool),
		trustedIssuers:        service.NewTrustedIssuerService(pool),
		flowService:           flowService,
		authAttemptService:    authAttemptService,
		sessionService:        sessionService,
		projectService:        projectService,
		userService:           userService,
		schemaService:         schemaService,
		flowDefinitionService: flowDefinitionService,
		teamService:           teamService,
		brandingService:       brandingService,
		releaseService:        releaseService,
		deploymentService:     deploymentService,
		idpConnectionService:  idpConnectionService,
		applicationService:    applicationService,
		eventService:          eventService,
		tokenService:          tokenService,
		keyService:            keyService,
		claimService:          claimService,
		grantService:          grantService,
		variableService:       variableService,
		pool:                  pool,
		platformProjectID:     platformProjectID,
	}
}

// WithRuntimeResolver wires origin-based release resolution for public
// runtime operations. Optional so existing tests that do not exercise
// deployments keep compiling without a resolver.
func (h *Handler) WithRuntimeResolver(runtime *service.RuntimeResolver) *Handler {
	h.runtime = runtime
	return h
}

// WithPersonalTeamEnsurer wires the session-exchange self-heal for platform
// personal teams (#527). A chainable setter rather than a constructor
// parameter so the existing NewHandler call sites (tests included) stay
// untouched; without it the exchange simply skips the ensure.
func (h *Handler) WithPersonalTeamEnsurer(e service.PersonalTeamEnsurer) *Handler {
	h.personalTeams = e
	return h
}

// WithBuiltinSchemaBases wires the built-in schema namespace the schema
// routes resolve a path id through, so `GET /schemas/{schema_id}` finds a built-in
// named under another base than the one the project stores it at. Same
// chainable shape as WithPersonalTeamEnsurer, for the same reason.
func (h *Handler) WithBuiltinSchemaBases(bases domain.BuiltinSchemaBases) *Handler {
	h.builtinBases = bases
	return h
}

// WithPlatformOperatorsNamed records whether the deployment's configuration
// names a platform operator (platform.operators, ADR 075 §4). The stand-in
// ADR 094 gives a deployment without one asks the configuration, the root of
// trust, not whether an operator's grant happens to be live: an operator who
// is listed but not yet seeded, or whose account was deleted, does not make
// the platform project's admins operators.
func (h *Handler) WithPlatformOperatorsNamed(named bool) *Handler {
	if h.platformOperatorsNamed == nil {
		h.platformOperatorsNamed = new(atomic.Bool)
	}
	h.platformOperatorsNamed.Store(named)
	return h
}

var _ api.Handler = (*Handler)(nil)

// ---- Converters -------------------------------------------------------------

func convertUsingJson[T any](source any) (*T, error) {
	// unmarshalling and unmarshalling is not performant, but I don't want to write a custom converter using reflection.
	// as long https://github.com/ogen-go/ogen/issues/1313 is open, I don't see another way.
	bs, err := json.Marshal(source)
	if err != nil {
		return nil, err
	}
	target := new(T)
	err = json.Unmarshal(bs, target)
	return target, err
}
