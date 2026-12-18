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
	// Root is the deployment's root account, which no flow enrolls a
	// passkey for (ADR 098 §2).
	Root domain.RootAccount
	// Invitations marks a pending user_activation invitation accepted when
	// invite reset_credential establishes a password (ADR 086 §10). Adminz
	// for that check lives on InvitationService.
	Invitations *InvitationService
}

// NewFlowEngine builds the flow engine with the collaborators the service provides.
func NewFlowEngine(deps FlowEngineDeps) *flowengine.Runtime {
	authRequests := NewFlowAuthRequests(deps.AuthRequests, deps.Clients, deps.DB, deps.SecretScopes)
	if deps.NoConsentSkip {
		authRequests = authRequests.WithoutConsentSkip()
	}
	flowAttempts := NewFlowAuthAttempts(deps.AuthAttempts, deps.DB, deps.SchemaStore, deps.Protection)
	flowAttempts.root = deps.Root
	return flowengine.New(flowengine.Deps{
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
		ResetCredential: NewFlowResetCredentialHandler(
			deps.Hashers,
			deps.Passwords,
			deps.Users,
			deps.DB,
			deps.Invitations),
		AuthAttempts:  flowAttempts,
		SSOProviders:  NewFlowSSOProviderResolver(deps.IDPConnections),
		SSOIdentities: NewFlowSSOIdentityResolver(deps.DB, deps.IDPConnections, deps.Users, deps.SchemaStore, deps.Hashers, deps.Passwords),
		Enrollment:    NewFlowEnrollmentReader(deps.DB),
		SSORedirects:  NewFlowSSORedirectIssuer(deps.IDPConnections, deps.AuthAttempts, deps.Keys, deps.Variables, deps.HTTPClient),
		Passwords:     deps.Passwords,
		AuthRequests:  authRequests,
	})
}
