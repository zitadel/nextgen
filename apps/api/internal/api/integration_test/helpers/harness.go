//go:build postgres_integration || sqlite_integration

package helpers

import (
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/secrets"
	"github.com/zitadel/nextgen/internal/service"
)

// RootAccount is the root account RootUserID names, in the platform project;
// none without it.
func (h *Harness) RootAccount(t testing.TB) domain.RootAccount {
	t.Helper()
	if h.RootUserID == "" {
		return domain.RootAccount{}
	}
	return domain.RootAccount{ProjectID: h.platformProjectID(t), UserID: h.RootUserID}
}

type Harness struct {
	signingKey dependency[*rsa.PrivateKey]

	DB *service.DB

	// serverLog collects what the server under test logs; tests assert above
	// all what it must not contain (see Harness.ServerLog).
	serverLog serverLog

	httpClient       dependency[*http.Client]
	testServer       dependency[*httptest.Server]
	specValidator    dependency[*SpecValidator]
	hasherFactory    dependency[*crypto.HasherFactory]
	passwordPolicy   dependency[*service.PasswordPolicy]
	userCreatePolicy dependency[*service.UserCreatePolicy]
	policyService    dependency[*service.PolicyService]
	masterKeys       dependency[*domain.MasterKeys]
	secretGenerator  dependency[secrets.Generator]
	joseSigner       dependency[jose.Signer]

	apiServers      dependency[*api.Servers]
	oauthHandlers   dependency[*oauth.Handlers]
	runtimeResolver dependency[*service.RuntimeResolver]
	handler         dependency[*api.Handler]
	securityHandler dependency[*api.SecurityHandler]

	platformProject dependency[*domain.Project]

	// NoPlatformProject makes the harness a deployment without a platform
	// project: platform.project_id and platform.bootstrap_project unset, as a
	// standalone server runs by default. Every service is built without one.
	NoPlatformProject bool
	// ReservedPlatformProject makes the platform project the reserved
	// domain.PlatformProjectID, as platform.bootstrap_project creates it,
	// instead of a project with a minted id.
	ReservedPlatformProject bool
	// RootUserID makes the harness a deployment whose platform.root_user_id
	// names this user of the platform project (ADR 098 §2). Set it before
	// the first request: the services read it when they are built.
	RootUserID string
	// PlatformAuthority is how the security handler learns about a platform
	// credential: PlatformAuthorityLocal, PlatformAuthorityHTTP or
	// PlatformAuthorityLegacy. Empty reads PlatformAuthorityEnv, then local.
	PlatformAuthority string

	clientDocumentHost dependency[*ClientDocumentHost]
	assertionIssuer    dependency[*AssertionIssuer]
	clientDirectory    dependency[*service.ClientDirectory]
	// clientDocumentProjects are the projects a test opted in to client
	// documents (AdmitClientDocuments).
	clientDocumentProjects sync.Map

	schemaService         dependency[*service.SchemaService]
	sessionService        dependency[service.SessionService]
	flowService           dependency[service.FlowService]
	authAttemptService    dependency[service.AuthAttemptService]
	projectService        dependency[service.ProjectService]
	flowDefinitionService dependency[service.FlowDefinitionService]
	userService           dependency[service.UserService]
	teamService           dependency[*service.TeamService]
	brandingService       dependency[*service.BrandingService]
	oauthSettingsService  dependency[*service.OAuthSettingsService]
	releaseService        dependency[service.ReleaseService]
	deploymentService     dependency[*service.DeploymentService]
	idpConnectionService  dependency[service.IDPConnectionService]
	applicationService    dependency[service.ApplicationService]
	eventService          dependency[*service.EventService]
	keyService            dependency[service.KeyService]
	variableService       dependency[service.VariableService]
	tokenService          dependency[service.TokenService]
	roleAssignmentService dependency[*service.RoleAssignmentService]
	invitationService     dependency[*service.InvitationService]

	schemaStore     dependency[domain.JSONSchemaStore]
	schemaResolver  dependency[*domain.JSONSchemaResolver]
	schemaValidator dependency[*domain.SchemaValidator]

	testData dependency[*test_data.TestData]
}

type dependency[T any] struct {
	mutex sync.Mutex
	value T
}

func (d *dependency[T]) Get() T {
	return d.value
}
