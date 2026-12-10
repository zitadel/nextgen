package service

import (
	"net/http"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
)

// FlowEngineDeps are the services the flow engine's collaborators are built from.
type FlowEngineDeps struct {
	DB *DB
	// Schemas resolves the schemas the engine renders and validates against.
	Schemas domain.SchemaResolver
	// SchemaStore is the store the collaborators create and resolve users with.
	SchemaStore  domain.JSONSchemaStore
	AuthAttempts AuthAttemptService
	// AuthRequests issues the code of an authorization request a flow
	// answers.
	AuthRequests AuthRequestService
	// Clients finds the client such a request names, for its consent.
	Clients RequestClients
	// SecretScopes names the scopes a consent never remembers; nil
	// remembers every scope.
	SecretScopes SecretScopesOf
	// NoConsentSkip asks every client for consent, a remembered answer only
	// ticking the step (ADR 082, amendment of 2026-12-02).
	NoConsentSkip  bool
	Users          UserService
	IDPConnections IDPConnectionService
	Keys           KeyService
	Variables      VariableService
	Hashers        ProjectHasherResolver
	Passwords      *PasswordPolicy
	Protection     SignupProtection
	// HTTPClient makes the IdP calls of an SSO redirect.
	HTTPClient *http.Client
	// TeamConnections serves teams' own connections; nil, steps with
	// team_connections offer none.
	TeamConnections *TeamConnectionService
	// Mailer sends the codes of email_code steps.
	Mailer *Mailer
}

// NewFlowEngine builds the flow engine with the collaborators the service provides.
func NewFlowEngine(deps FlowEngineDeps) *flowengine.Runtime {
	authRequests := NewFlowAuthRequests(deps.AuthRequests, deps.Clients, deps.DB, deps.SecretScopes)
	if deps.NoConsentSkip {
		authRequests = authRequests.WithoutConsentSkip()
	}
	engineDeps := flowengine.Deps{
		Schemas: deps.Schemas,
		// The raw statements: the engine only hands this store to the
		// resolver, which follows the namespace itself, so the aliasing wrapper
		// would only double the reads of a miss.
		SchemaStore: deps.DB.Statements(),
		Fields:      domain.NewSchemaFieldResolver(),
		CreateUser: NewFlowCreateUserHandler(
			deps.Hashers,
			deps.Passwords,
			deps.Users,
			deps.SchemaStore,
			deps.DB,
			deps.Protection),
		SetPassword: NewFlowSetPasswordHandler(
			deps.Hashers,
			deps.Passwords,
			deps.Users,
			deps.DB),
		AuthAttempts: NewFlowAuthAttempts(deps.AuthAttempts, deps.DB, deps.SchemaStore, deps.Protection, deps.Keys, deps.Mailer),
		SSOProviders: NewFlowSSOProviderResolver(deps.IDPConnections),
		SSOIdentities: NewFlowSSOIdentityResolver(deps.DB, deps.IDPConnections, deps.Users, deps.SchemaStore, deps.Hashers, deps.Passwords).
			WithTeamConnections(deps.TeamConnections),
		SSORedirects: NewFlowSSORedirectIssuer(deps.IDPConnections, deps.AuthAttempts, deps.Keys, deps.Variables, deps.HTTPClient).
			WithTeamConnections(deps.TeamConnections),
		Passwords:    deps.Passwords,
		AuthRequests: authRequests,
		Vouches:      NewFlowVoucher(deps.DB, deps.Users, deps.SchemaStore),
	}
	// A nil service left in the interface would not read as nil.
	if deps.TeamConnections != nil {
		engineDeps.TeamConnections = deps.TeamConnections
	}
	return flowengine.New(engineDeps)
}
