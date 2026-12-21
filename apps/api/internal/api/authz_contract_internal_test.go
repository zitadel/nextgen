package api

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The gate contract: for every operation that asks the resolver, which
// relation it asks, about which target, with which home, and what a denial
// answers. The stub other gate tests use answers every relation alike and
// ignores the target and the home, so only this table notices a handler that
// asks the wrong relation or a gate that stops forwarding the resource's team
// or the credential's project. It pins today's behavior; a row the catalog
// contradicts says so in `open` and stays as it is until that is decided.
// The operations that ask no gate are classed in
// authz_ungated_contract_internal_test.go, and the checks a handler asks after
// its gate in authz_later_checks_internal_test.go.

const (
	viewer = "viewer"
	editor = "editor"
	admin  = "admin"
)

// gateTarget is what an operation's Check names as its target.
type gateTarget int

const (
	// onProject: the project the request names, project-wide.
	onProject gateTarget = iota
	// onOwnProject: the credential's own project, whatever the request names.
	onOwnProject
	// onResource: the path id, located through resource_scope_index first;
	// the Check names the row's project, the id and the row's team.
	onResource
	// onTarget: the path id, with no index row to locate it, in the project
	// the request names.
	onTarget
)

// gateRow is one gated operation's contract.
type gateRow struct {
	// op is the operation's ogen name: the spec's operationId, capitalized.
	op string
	// variant names the branch when one operation gates differently by what
	// it finds before the gate.
	variant string
	// cookie pins whether the spec lets the Console session cookie call it.
	cookie bool
	// object is the catalog type the Check names when it is not the project:
	// a resource with relations of its own (ADR 094 §1), asked by id.
	object   string
	relation string
	// why explains a relation that is not the one the operation implies
	// (impliedRelation); it must be empty on a row that follows the rule.
	why    string
	target gateTarget
	// idField is the params field that carries the path id (onResource, onTarget).
	idField string
	// kind is the resource_scope_index kind the route expects (onResource).
	kind domain.ResourceKind
	// list marks a list gate: a foothold that does not cover the project
	// narrows the list instead of refusing it, so only NotFound is a denial.
	list bool
	// denied answers a Check that finds a foothold but no grant (403); miss
	// answers one that finds none (404 or the create's invalid project).
	denied, miss string
	// setup wires what the handler reads before its gate.
	setup func(*testing.T, *gateFixture, gateCall)
	// rsiID is the id the index lookup is asked for, when it is not the path id.
	rsiID string
	// open records where the catalog contradicts the relation asked. It is a
	// decision for the owners of the catalog, not a test expectation.
	open string
}

// onThePlatform makes the project the run names the platform project, which
// a team role operation names no project for and holds its lookups to.
func onThePlatform(_ *testing.T, f *gateFixture, c gateCall) {
	f.handler.platformProjectID = c.project
}

// platformTeamConfers is teamConfers for a team role operation, on the
// platform of the project the run names.
func platformTeamConfers(owning *domain.AuthzAssignment) func(*testing.T, *gateFixture, gateCall) {
	confers := teamConfers(owning)
	return func(t *testing.T, f *gateFixture, c gateCall) {
		confers(t, f, c)
		onThePlatform(t, f, c)
	}
}

// teamConfers makes the team one of the platform project, the only teams
// whose grants the rule reads (cover.go), and serves its grants, read when
// the admin Check refused with a foothold: an owning-team grant when owning
// is set.
func teamConfers(owning *domain.AuthzAssignment) func(*testing.T, *gateFixture, gateCall) {
	return func(_ *testing.T, f *gateFixture, c gateCall) {
		f.handler.platformProjectID = contractTarget
		var grants []*domain.AuthzAssignment
		if owning != nil {
			grant := *owning
			grant.PrincipalType, grant.PrincipalID = domain.AuthzPrincipalTypeTeam, c.id
			grants = append(grants, &grant)
		}
		f.stmts.MockAllStatements.EXPECT().ListActiveAuthzAssignmentsByPrincipal(gomock.Any(), domain.AuthzPrincipalTypeTeam, c.id).Return(grants, nil).AnyTimes()
	}
}

// gateCodes are one resource's answers.
type gateCodes struct{ denied, readMiss, writeMiss string }

var (
	brandingCodes    = gateCodes{domain.ErrBrandingPermissionDenied().Code, domain.ErrBrandingNotFound().Code, domain.ErrBrandingInvalid("", nil).Code}
	deploymentCodes  = gateCodes{domain.ErrDeploymentPermissionDenied().Code, domain.ErrDeploymentNotFound().Code, domain.ErrEnvironmentProjectNotFound().Code}
	eventCodes       = gateCodes{domain.ErrEventPermissionDenied().Code, domain.ErrEventNotFound().Code, domain.ErrEventNotFound().Code}
	flowDefCodes     = gateCodes{domain.ErrFlowDefinitionPermissionDenied().Code, domain.ErrFlowDefinitionNotFound().Code, domain.ErrFlowDefinitionInvalid("", nil).Code}
	grantCodes       = gateCodes{domain.ErrRoleAssignmentPermissionDenied().Code, domain.ErrRoleAssignmentNotFound().Code, domain.ErrRoleAssignmentNotFound().Code}
	delegationCodes  = gateCodes{domain.ErrDelegationPermissionDenied().Code, domain.ErrDelegationNotFound().Code, domain.ErrDelegationNotFound().Code}
	applicationCodes = gateCodes{domain.ErrApplicationPermissionDenied().Code, domain.ErrApplicationNotFound().Code, domain.ErrApplicationNotFound().Code}
	idpCodes         = gateCodes{domain.ErrIDPConnectionPermissionDenied().Code, domain.ErrIDPConnectionNotFound().Code, domain.ErrIDPConnectionNotFound().Code}
	invitationCodes  = gateCodes{domain.ErrInvitationPermissionDenied().Code, domain.ErrInvitationNotFound().Code, domain.ErrInvitationNotFound().Code}
	originCodes      = gateCodes{domain.ErrOriginPermissionDenied().Code, domain.ErrOriginNotFound().Code, domain.ErrOriginNotFound().Code}
	policyCodes      = gateCodes{domain.ErrPolicyPermissionDenied().Code, domain.ErrPolicyNotFound().Code, domain.ErrPolicyInvalid(nil, nil).Code}
	projectCodes     = gateCodes{domain.ErrProjectPermissionDenied().Code, domain.ErrProjectNotFound().Code, domain.ErrProjectNotFound().Code}
	releaseCodes     = gateCodes{domain.ErrReleasePermissionDenied().Code, domain.ErrReleaseNotFound().Code, domain.ErrReleaseProjectNotFound().Code}
	schemaCodes      = gateCodes{domain.ErrJSONSchemaPermissionDenied().Code, domain.ErrJSONSchemaNotFound().Code, domain.ErrJSONSchemaInvalid().Code}
	sessionCodes     = gateCodes{domain.ErrSessionPermissionDenied().Code, domain.ErrSessionNotFound().Code, domain.ErrSessionNotFound().Code}
	teamCodes        = gateCodes{domain.ErrTeamPermissionDenied().Code, domain.ErrTeamNotFound().Code, domain.ErrTeamProjectNotFound().Code}
	userCodes        = gateCodes{domain.ErrUserPermissionDenied().Code, domain.ErrUserNotFound().Code, domain.ErrUserInvalid().Code}
	variableCodes    = gateCodes{domain.ErrVariablePermissionDenied().Code, domain.ErrVariableNotFound().Code, domain.ErrVariableNotFound().Code}
	oauthSetCodes    = gateCodes{domain.ErrOAuthSettingsPermissionDenied().Code, domain.ErrOAuthSettingsNotFound().Code, domain.ErrOAuthSettingsNotFound().Code}
)

// Open decisions: relations the catalog (docs/design/api/system-permission-catalog.md)
// contradicts. Each stays as the handler asks it until someone decides.
const (
	openWriteIsNotDelete = "the catalog says write never implies delete (system-permission-catalog.md:53), but this removal asks editor"
	openInvitationRead   = "ADR 086 asks admin for every invitation operation, reads included; the catalog gives project invitations the grant scopes, and role_assignment.read is in the viewer bundle: reading grants asks only viewer"
)

// Why a relation is not the one its operation implies.
const (
	whyQuery                = "a query sent as POST: it reads"
	whyGrantEscalation      = "a role assignment can carry any role up to admin, so an editor minting one could escalate itself (role_assignment.go)"
	whyInvitationGrant      = "an invitation offers a project role, so it asks what creating a role assignment asks (ADR 086)"
	whyMembershipEscalation = "a membership in the team that owns the project, or in a team with an admin role assignment, carries admin, so an editor adding one could raise its own role"
	whyInvitationRead       = "ADR 086 asks admin for every invitation operation, reads included"
	whyEvaluate             = "evaluates a policy against the request's input and changes nothing"
	whyPreviewRemoval       = "ends a preview early and keeps its deployments in the history; the spec scopes it to deployment.write"
	whyReleaseRevoke        = "marks the release revoked and keeps it; the spec scopes it to release.write"
	whyVariableDelete       = "a variable is configuration: whoever may overwrite one can already destroy it (variable.go)"
	whySessionList          = "each session records the IP and user agent its user signed in from, so only the project's admins list them; a person lists their own with listMySessions (ADR 094 §3)"
	whyDelegationRead       = "who acts for which user is the project's record of authority, which its admins manage"
	whyCredentialTier       = "sets or adds another user's sign-in factor, which is account takeover by another name: admin, then the cover check (ADR 094 §4)"
)

// gateRows is the contract table, one row per gated operation (two for an
// operation that gates by branch), grouped by resource.
var gateRows = []gateRow{
	// Branding.
	{op: "ListBranding", cookie: true, relation: viewer, target: onProject, list: true, miss: brandingCodes.readMiss},
	{op: "PublishBranding", relation: editor, target: onProject, denied: brandingCodes.denied, miss: brandingCodes.writeMiss},
	{op: "GetBranding", cookie: true, relation: viewer, target: onResource, idField: "BrandingID", kind: domain.ResourceKindBranding, denied: brandingCodes.denied, miss: brandingCodes.readMiss},
	// A revision is gated on its branding, an unknown one on its own id as
	// the target (#2112).
	{op: "ListBrandingRevisions", cookie: true, relation: viewer, target: onResource, idField: "BrandingID", kind: domain.ResourceKindBranding, denied: brandingCodes.denied, miss: brandingCodes.readMiss},
	{
		op: "GetBrandingRevision", variant: "revision found", cookie: true, relation: viewer, target: onResource,
		idField: "RevisionID", kind: domain.ResourceKindBranding, rsiID: "brnd_of_revision",
		denied: brandingCodes.denied, miss: brandingCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.stmts.EXPECT().GetBrandingRevision(gomock.Any(), c.project, c.id).Return(&domain.Branding{ID: "brnd_of_revision"}, nil)
		},
	},
	{
		op: "GetBrandingRevision", variant: "revision unknown", cookie: true, relation: viewer, target: onTarget,
		idField: "RevisionID", denied: brandingCodes.denied, miss: brandingCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.stmts.EXPECT().GetBrandingRevision(gomock.Any(), c.project, c.id).Return(nil, &database.NoRowFoundError{})
		},
	},
	{op: "GetOAuthSettings", cookie: true, relation: viewer, target: onResource, idField: "OAuthSettingsID", kind: domain.ResourceKindOAuthSettings, denied: oauthSetCodes.denied, miss: oauthSetCodes.readMiss},

	// Deployments and previews.
	{op: "ListDeployments", cookie: true, relation: viewer, target: onProject, list: true, miss: deploymentCodes.readMiss},
	{op: "CreateDeployment", cookie: true, relation: editor, target: onProject, denied: deploymentCodes.denied, miss: deploymentCodes.writeMiss},
	{op: "GetDeployment", cookie: true, relation: viewer, target: onProject, denied: deploymentCodes.denied, miss: deploymentCodes.readMiss},
	{op: "RollbackDeployment", cookie: true, relation: editor, target: onProject, denied: deploymentCodes.denied, miss: deploymentCodes.writeMiss},
	{op: "ListDeploymentVariables", relation: viewer, target: onProject, denied: deploymentCodes.denied, miss: deploymentCodes.readMiss},
	{op: "ListProjectPreviews", relation: viewer, target: onProject, denied: deploymentCodes.denied, miss: deploymentCodes.readMiss},
	{op: "RemoveProjectPreview", relation: editor, why: whyPreviewRemoval, target: onProject, denied: deploymentCodes.denied, miss: deploymentCodes.writeMiss, open: openWriteIsNotDelete},

	// Events.
	{op: "ListEvents", cookie: true, relation: viewer, target: onProject, denied: eventCodes.denied, miss: eventCodes.readMiss},
	{op: "GetEvent", cookie: true, relation: viewer, target: onProject, denied: eventCodes.denied, miss: eventCodes.readMiss},

	// Flow definitions.
	{op: "ListFlowDefinitions", cookie: true, relation: viewer, target: onProject, list: true, miss: flowDefCodes.readMiss},
	{op: "PublishFlowDefinition", relation: editor, target: onProject, denied: flowDefCodes.denied, miss: flowDefCodes.writeMiss},
	{op: "GetFlowDefinition", cookie: true, relation: viewer, target: onResource, idField: "FlowDefinitionID", kind: domain.ResourceKindFlowDefinition, denied: flowDefCodes.denied, miss: flowDefCodes.readMiss},
	{op: "ListFlowDefinitionRevisions", cookie: true, relation: viewer, target: onResource, idField: "FlowDefinitionID", kind: domain.ResourceKindFlowDefinition, denied: flowDefCodes.denied, miss: flowDefCodes.readMiss},
	{
		op: "GetFlowDefinitionRevision", variant: "revision found", cookie: true, relation: viewer, target: onResource,
		idField: "RevisionID", kind: domain.ResourceKindFlowDefinition, rsiID: "flowdef_of_revision",
		denied: flowDefCodes.denied, miss: flowDefCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.stmts.EXPECT().GetFlowDefinitionRevision(gomock.Any(), c.project, c.id).Return(&domain.FlowDefinition{ID: "flowdef_of_revision"}, nil)
		},
	},
	{
		op: "GetFlowDefinitionRevision", variant: "revision unknown", cookie: true, relation: viewer, target: onTarget,
		idField: "RevisionID", denied: flowDefCodes.denied, miss: flowDefCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.stmts.EXPECT().GetFlowDefinitionRevision(gomock.Any(), c.project, c.id).Return(nil, &database.NoRowFoundError{})
		},
	},

	// Grants.
	{op: "CreateRoleAssignment", cookie: true, relation: admin, why: whyGrantEscalation, target: onProject, denied: grantCodes.denied, miss: grantCodes.readMiss},
	{op: "QueryRoleAssignments", cookie: true, relation: viewer, why: whyQuery, target: onProject, denied: grantCodes.denied, miss: grantCodes.readMiss},
	{op: "GetRoleAssignment", cookie: true, relation: viewer, target: onProject, denied: grantCodes.denied, miss: grantCodes.readMiss},
	{op: "DeleteRoleAssignment", cookie: true, relation: admin, target: onProject, denied: grantCodes.denied, miss: grantCodes.readMiss},

	// Delegations: read and revoked by the project's admins.
	{op: "QueryDelegations", relation: admin, why: whyDelegationRead, target: onProject, denied: delegationCodes.denied, miss: delegationCodes.readMiss},
	{op: "GetDelegation", relation: admin, why: whyDelegationRead, target: onProject, denied: delegationCodes.denied, miss: delegationCodes.readMiss},
	{op: "RevokeDelegation", relation: admin, target: onProject, denied: delegationCodes.denied, miss: delegationCodes.readMiss},

	// Identity provider connections.
	{op: "PublishConnection", relation: editor, target: onProject, denied: idpCodes.denied, miss: idpCodes.writeMiss},
	{op: "QueryConnections", cookie: true, relation: viewer, why: whyQuery, target: onProject, list: true, miss: idpCodes.readMiss},
	{op: "GetConnection", cookie: true, relation: viewer, target: onResource, idField: "ConnectionID", kind: domain.ResourceKindIDPConnection, denied: idpCodes.denied, miss: idpCodes.readMiss},
	{op: "ListConnectionRevisions", relation: viewer, target: onResource, idField: "ConnectionID", kind: domain.ResourceKindIDPConnection, denied: idpCodes.denied, miss: idpCodes.readMiss},
	// The revision is read before the gate: a found revision is checked on
	// its connection, an unknown one on its own id as the target (#2112).
	{
		op: "GetConnectionRevision", variant: "revision found", cookie: true, relation: viewer, target: onResource,
		idField: "RevisionID", kind: domain.ResourceKindIDPConnection, rsiID: "idp_of_revision",
		denied: idpCodes.denied, miss: idpCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.idps.EXPECT().GetRevision(gomock.Any(), c.project, c.id).Return(&domain.IDPConnection{ID: "idp_of_revision"}, nil)
		},
	},
	{
		op: "GetConnectionRevision", variant: "revision unknown", cookie: true, relation: viewer, target: onTarget,
		idField: "RevisionID", denied: idpCodes.denied, miss: idpCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.idps.EXPECT().GetRevision(gomock.Any(), c.project, c.id).Return(nil, domain.ErrIDPConnectionNotFound())
		},
	},

	{op: "QueryApplications", cookie: true, relation: viewer, why: whyQuery, target: onProject, list: true, miss: applicationCodes.readMiss},
	{op: "RotateApplicationClientSecret", relation: editor, target: onProject, denied: applicationCodes.denied, miss: applicationCodes.writeMiss},
	// An application revision is gated on its application, an unknown one on
	// its own id as the target (#2112).
	{
		op: "GetApplicationRevision", variant: "revision found", cookie: true, relation: viewer, target: onResource,
		idField: "RevisionID", kind: domain.ResourceKindApplication, rsiID: "app_of_revision",
		denied: applicationCodes.denied, miss: applicationCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.applications.EXPECT().GetRevision(gomock.Any(), c.project, c.id).Return(&domain.Application{ID: "app_of_revision"}, nil)
		},
	},
	{
		op: "GetApplicationRevision", variant: "revision unknown", cookie: true, relation: viewer, target: onTarget,
		idField: "RevisionID", denied: applicationCodes.denied, miss: applicationCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.applications.EXPECT().GetRevision(gomock.Any(), c.project, c.id).Return(nil, domain.ErrApplicationNotFound())
		},
	},

	// Invitations.
	{op: "CreateInvitation", cookie: true, relation: admin, why: whyInvitationGrant, target: onProject, denied: invitationCodes.denied, miss: invitationCodes.readMiss},
	{op: "ListInvitations", cookie: true, relation: admin, why: whyInvitationRead, target: onProject, denied: invitationCodes.denied, miss: invitationCodes.readMiss, open: openInvitationRead},
	{op: "GetInvitation", cookie: true, relation: admin, why: whyInvitationRead, target: onProject, denied: invitationCodes.denied, miss: invitationCodes.readMiss, open: openInvitationRead},
	{op: "CancelInvitation", cookie: true, relation: admin, target: onProject, denied: invitationCodes.denied, miss: invitationCodes.readMiss},

	// Operation policies.
	{op: "ListPolicies", cookie: true, relation: viewer, target: onProject, list: true, miss: policyCodes.readMiss},
	{op: "PublishPolicy", relation: editor, target: onProject, denied: policyCodes.denied, miss: policyCodes.writeMiss},
	{op: "EvaluatePolicy", cookie: true, relation: viewer, why: whyEvaluate, target: onProject, denied: policyCodes.denied, miss: policyCodes.readMiss},
	{op: "GetPolicyRevision", cookie: true, relation: viewer, target: onProject, denied: policyCodes.denied, miss: policyCodes.readMiss},
	{op: "GetPolicy", cookie: true, relation: viewer, target: onResource, idField: "PolicyID", kind: domain.ResourceKindPolicy, denied: policyCodes.denied, miss: policyCodes.readMiss},
	{op: "ListPolicyRevisions", cookie: true, relation: viewer, target: onResource, idField: "PolicyID", kind: domain.ResourceKindPolicy, denied: policyCodes.denied, miss: policyCodes.readMiss},

	// Projects, their members, claim and origins.
	{op: "QueryProjects", relation: viewer, why: whyQuery, target: onOwnProject, denied: projectCodes.denied, miss: projectCodes.readMiss},
	{op: "GetProject", cookie: true, relation: viewer, target: onProject, denied: projectCodes.denied, miss: projectCodes.readMiss},
	{op: "UpdateProject", cookie: true, relation: editor, target: onProject, denied: projectCodes.denied, miss: projectCodes.writeMiss},
	{op: "ListProjectMembers", cookie: true, relation: viewer, target: onProject, denied: projectCodes.denied, miss: projectCodes.readMiss},
	{op: "CreateProjectClaim", relation: editor, target: onProject, denied: projectCodes.denied, miss: projectCodes.writeMiss},
	{op: "GetProjectClaimStatus", relation: viewer, target: onProject, denied: projectCodes.denied, miss: projectCodes.readMiss},
	{op: "AddProjectOrigin", cookie: true, relation: editor, target: onProject, denied: originCodes.denied, miss: originCodes.writeMiss},
	{op: "RemoveProjectOrigin", cookie: true, relation: admin, target: onProject, denied: originCodes.denied, miss: originCodes.readMiss},

	// Releases.
	{op: "ListReleases", cookie: true, relation: viewer, target: onProject, list: true, miss: releaseCodes.readMiss},
	{op: "CreateRelease", relation: editor, target: onProject, denied: releaseCodes.denied, miss: releaseCodes.writeMiss},
	{op: "BuildRelease", relation: editor, target: onProject, denied: releaseCodes.denied, miss: releaseCodes.writeMiss},
	{op: "GetRelease", cookie: true, relation: viewer, target: onProject, denied: releaseCodes.denied, miss: releaseCodes.readMiss},
	{op: "RevokeRelease", cookie: true, relation: editor, why: whyReleaseRevoke, target: onProject, denied: releaseCodes.denied, miss: releaseCodes.writeMiss, open: openWriteIsNotDelete},

	// User schemas.
	{op: "ListSchemas", cookie: true, relation: viewer, target: onProject, list: true, miss: schemaCodes.readMiss},
	{op: "PublishSchema", relation: editor, target: onProject, denied: schemaCodes.denied, miss: schemaCodes.writeMiss},
	{op: "GetSchema", cookie: true, relation: viewer, target: onResource, idField: "SchemaID", kind: domain.ResourceKindSchema, denied: schemaCodes.denied, miss: schemaCodes.readMiss},
	{op: "ListSchemaRevisions", cookie: true, relation: viewer, target: onResource, idField: "SchemaID", kind: domain.ResourceKindSchema, denied: schemaCodes.denied, miss: schemaCodes.readMiss},
	{
		op: "GetSchemaRevision", variant: "revision found", cookie: true, relation: viewer, target: onResource,
		idField: "RevisionID", kind: domain.ResourceKindSchema, rsiID: "sch_of_revision",
		denied: schemaCodes.denied, miss: schemaCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.stmts.EXPECT().GetJSONSchemaRevision(gomock.Any(), c.project, c.id).Return(&domain.JSONSchema{ID: "sch_of_revision"}, nil)
		},
	},
	{
		op: "GetSchemaRevision", variant: "revision unknown", cookie: true, relation: viewer, target: onTarget,
		idField: "RevisionID", denied: schemaCodes.denied, miss: schemaCodes.readMiss,
		setup: func(_ *testing.T, f *gateFixture, c gateCall) {
			f.stmts.EXPECT().GetJSONSchemaRevision(gomock.Any(), c.project, c.id).Return(nil, &database.NoRowFoundError{})
		},
	},

	// Search answers for the project before it reads any type.
	{op: "Search", cookie: true, relation: viewer, why: whyQuery, target: onProject, list: true, miss: projectCodes.readMiss},

	// Sessions (ADR 094 §3): read and ended by the session's own user, an
	// admin of its project and operators; listed to the project's admins.
	{op: "QuerySessions", relation: admin, why: whySessionList, target: onProject, denied: sessionCodes.denied, miss: sessionCodes.readMiss},
	{op: "GetSession", object: domain.AuthzObjectTypeSession, relation: domain.AuthzRelationSessionReader, target: onResource, idField: "SessionID", kind: domain.ResourceKindSession, denied: sessionCodes.denied, miss: sessionCodes.readMiss},
	{op: "RevokeSession", cookie: true, object: domain.AuthzObjectTypeSession, relation: domain.AuthzRelationSessionRevoker, target: onResource, idField: "SessionID", kind: domain.ResourceKindSession, denied: sessionCodes.denied, miss: sessionCodes.readMiss},

	// Teams. A refused delete is team.permission_denied, whatever the Check
	// answered (requireTeamDelete).
	{op: "CreateTeam", cookie: true, relation: editor, target: onProject, denied: teamCodes.denied, miss: teamCodes.writeMiss},
	{op: "QueryTeams", cookie: true, relation: viewer, why: whyQuery, target: onProject, list: true, miss: teamCodes.readMiss},
	{op: "GetTeam", cookie: true, relation: viewer, target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss},
	{op: "UpdateTeam", cookie: true, relation: editor, target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss},
	{op: "DeactivateTeam", relation: admin, target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.denied},
	// Adding or removing a member reads what the team confers once the admin
	// Check found a foothold: a team that owns a project lets its own active
	// members act instead (ADR 094 §7), which no principal here is, so both
	// answer alike. The rule itself is TestCoverCheck's, end to end, and
	// TestTeamRuleHoldsWhatTheTeamConfers's.
	{
		op: "CreateTeamMembership", variant: "a team that owns no project", cookie: true, relation: admin, why: whyMembershipEscalation,
		target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: teamConfers(nil),
	},
	{
		op: "CreateTeamMembership", variant: "a team that owns a project", cookie: true, relation: admin, why: whyMembershipEscalation,
		target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: teamConfers(&domain.AuthzAssignment{ProjectID: "proj_owned", ObjectType: "project", Relation: "team"}),
	},
	{
		op: "DeleteTeamMembership", variant: "a team that owns no project", cookie: true, relation: admin,
		target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: teamConfers(nil),
	},
	{
		op: "DeleteTeamMembership", variant: "a team that owns a project", cookie: true, relation: admin,
		target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: teamConfers(&domain.AuthzAssignment{ProjectID: "proj_owned", ObjectType: "project", Relation: "team"}),
	},

	// A member's role on a team of the platform is read as the team is, and
	// changed under the rule adding a member is held to (ADR 099 §2). Team
	// roles are the platform's: the operations name no project.
	{
		op: "GetPlatformTeamRole", cookie: true, relation: viewer, target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: onThePlatform,
	},
	{
		op: "SetPlatformTeamRole", variant: "a team that owns no project", cookie: true, relation: admin, why: whyMembershipEscalation,
		target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: platformTeamConfers(nil),
	},
	{
		op: "SetPlatformTeamRole", variant: "a team that owns a project", cookie: true, relation: admin, why: whyMembershipEscalation,
		target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: platformTeamConfers(&domain.AuthzAssignment{ProjectID: "proj_owned", ObjectType: "project", Relation: "team"}),
	},
	{
		op: "DeletePlatformTeamRole", variant: "a team that owns no project", cookie: true, relation: admin,
		target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: platformTeamConfers(nil),
	},
	{
		op: "DeletePlatformTeamRole", variant: "a team that owns a project", cookie: true, relation: admin,
		target: onResource, idField: "TeamID", kind: domain.ResourceKindTeam, denied: teamCodes.denied, miss: teamCodes.readMiss,
		setup: platformTeamConfers(&domain.AuthzAssignment{ProjectID: "proj_owned", ObjectType: "project", Relation: "team"}),
	},
	// Users.
	{op: "CreateUser", cookie: true, relation: editor, target: onProject, denied: userCodes.denied, miss: userCodes.writeMiss},
	{op: "QueryUsers", cookie: true, relation: viewer, why: whyQuery, target: onProject, list: true, miss: userCodes.readMiss},
	{op: "GetUser", cookie: true, relation: viewer, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "UpdateUser", cookie: true, relation: editor, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "DeleteUser", cookie: true, relation: admin, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "ListUserIdentityLinks", cookie: true, relation: viewer, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "ListUserPasskeys", cookie: true, relation: viewer, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "DeleteUserPasskey", cookie: true, relation: admin, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "ListUserTeams", cookie: true, relation: viewer, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "GetUserPasswordState", cookie: true, relation: viewer, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "SetUserPassword", cookie: true, relation: admin, why: whyCredentialTier, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "RevokeUserConsents", relation: admin, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "CreateUserPasskeyRegistration", relation: admin, why: whyCredentialTier, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},
	{op: "CompleteUserPasskeyRegistration", relation: admin, why: whyCredentialTier, target: onResource, idField: "UserID", kind: domain.ResourceKindUser, denied: userCodes.denied, miss: userCodes.readMiss},

	// Variables and secrets.
	{op: "ListVariables", cookie: true, relation: viewer, target: onProject, denied: variableCodes.denied, miss: variableCodes.readMiss},
	{op: "GetVariable", cookie: true, relation: viewer, target: onProject, denied: variableCodes.denied, miss: variableCodes.readMiss},
	{op: "SetVariables", relation: editor, target: onProject, denied: variableCodes.denied, miss: variableCodes.writeMiss},
	{op: "DeleteVariable", relation: editor, why: whyVariableDelete, target: onProject, denied: variableCodes.denied, miss: variableCodes.writeMiss, open: openWriteIsNotDelete},
}

const (
	contractHome      = "proj_home"
	contractTarget    = "proj_target"
	contractElsewhere = "proj_elsewhere"
	contractTeam      = "team_of_resource"
	contractPathID    = "path_id"
)

// gateCall is what one run of a row puts in the request.
type gateCall struct {
	project string // the project_id the request names
	id      string // the path id
}

// gatePrincipal is a credential as the security handler mints it.
type gatePrincipal struct {
	name   string
	scheme string // the spec security scheme it arrives by
	scope  ScopeContext
}

// The principals: a Console session homed in one project, which can reach
// another, and a project secret, which is confined to its own project for
// path ids but may name another one (credentialCeiling).
var (
	sessionPrincipal = gatePrincipal{name: "session", scheme: "sessionCookie", scope: ScopeContext{
		ProjectID:     contractHome,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   "user_alice",
	}}
	secretPrincipal = gatePrincipal{name: "project secret", scheme: "oauth2", scope: ScopeContext{
		ProjectID:     contractHome,
		Scope:         []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   contractHome,
	}}
	gatePrincipals = []gatePrincipal{sessionPrincipal, secretPrincipal}
)

// recordingAuthzStmts answers the gate's statements and records what each
// was asked. The i-th Check allows when answers[i] does and denies otherwise,
// with or without a foothold. Every other statement goes to a gomock with no
// expectations, so a denied request that reaches storage fails the test.
type recordingAuthzStmts struct {
	*servicemocks.MockAllStatements
	answers  []bool
	foothold bool
	rsi      map[string]domain.ResourceScope

	// sessionUser answers CheckSessionUser.
	sessionUser bool
	// operator answers CheckPlatformAdmin.
	operator bool

	mu           sync.Mutex
	checks       []domain.AuthzCheckParams
	operators    []domain.AuthzPlatformCheckParams
	sessionUsers []domain.AuthzSessionUserParams
}

func (s *recordingAuthzStmts) CheckSessionUser(_ context.Context, params domain.AuthzSessionUserParams) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessionUsers = append(s.sessionUsers, params)
	return s.sessionUser, nil
}

func (s *recordingAuthzStmts) ActiveSystemCatalogID(context.Context) (string, error) {
	return domain.SystemCatalogID, nil
}

func (s *recordingAuthzStmts) CheckAuthz(_ context.Context, params domain.AuthzCheckParams) (bool, bool, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	allowed := len(s.checks) < len(s.answers) && s.answers[len(s.checks)]
	s.checks = append(s.checks, params)
	platformOp := false
	if !allowed && params.PlatformAdminEligible() {
		s.operators = append(s.operators, params.PlatformCheckParams())
		platformOp = s.operator
	}
	return allowed, s.foothold, platformOp, nil
}

func (s *recordingAuthzStmts) CheckPlatformAdmin(_ context.Context, params domain.AuthzPlatformCheckParams) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.operators = append(s.operators, params)
	return s.operator, nil
}

func (s *recordingAuthzStmts) GetResourceScope(_ context.Context, resourceID string) (*domain.ResourceScope, error) {
	row, ok := s.rsi[resourceID]
	if !ok {
		return nil, new(database.NoRowFoundError)
	}
	return &row, nil
}

func (s *recordingAuthzStmts) GetResourceScopeInProject(ctx context.Context, kind domain.ResourceKind, projectID, resourceID string) (*domain.ResourceScope, error) {
	row, err := s.GetResourceScopeByIDInProject(ctx, projectID, resourceID)
	if err != nil {
		return nil, err
	}
	if row.ResourceKind != kind {
		return nil, new(database.NoRowFoundError)
	}
	return row, nil
}

func (s *recordingAuthzStmts) GetResourceScopeByIDInProject(ctx context.Context, projectID, resourceID string) (*domain.ResourceScope, error) {
	row, err := s.GetResourceScope(ctx, resourceID)
	if err != nil {
		return nil, err
	}
	if row.ProjectID != projectID {
		return nil, new(database.NoRowFoundError)
	}
	return row, nil
}

func (s *recordingAuthzStmts) LookupResourceScopeInProject(ctx context.Context, _ domain.ResourceKind, projectID, resourceID string) (*domain.ResourceScope, error) {
	return s.GetResourceScopeByIDInProject(ctx, projectID, resourceID)
}

// recordedChecks is a copy of the Checks asked so far.
func (s *recordingAuthzStmts) recordedChecks() []domain.AuthzCheckParams {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.checks)
}

// gateFixture is a Handler over recordingAuthzStmts whose services are
// gomocks with no expectations, recording fakes, or real services over the
// same statements. The services with none of these stay nil: reaching one
// panics, which callOperation reports.
type gateFixture struct {
	handler      *Handler
	stmts        *recordingAuthzStmts
	idps         *servicemocks.MockIDPConnectionService
	applications *servicemocks.MockApplicationService
	sessions     *servicemocks.MockSessionService
	users        *recordingUserService
	attempts     *recordingAuthAttempts
}

func newGateFixture(t *testing.T, foothold bool, answers ...bool) *gateFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	stmts := &recordingAuthzStmts{
		MockAllStatements: servicemocks.NewMockAllStatements(ctrl),
		answers:           answers,
		foothold:          foothold,
		rsi:               map[string]domain.ResourceScope{},
	}
	pool := servicemocks.NewMockPool(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	db := service.NewPool(pool)
	f := &gateFixture{
		stmts:        stmts,
		idps:         servicemocks.NewMockIDPConnectionService(ctrl),
		applications: servicemocks.NewMockApplicationService(ctrl),
		sessions:     servicemocks.NewMockSessionService(ctrl),
		users:        &recordingUserService{},
		attempts:     &recordingAuthAttempts{},
	}
	variables := servicemocks.NewMockVariableService(ctrl)
	f.handler = &Handler{
		pool:                  db,
		projectService:        servicemocks.NewMockProjectService(ctrl),
		sessionService:        f.sessions,
		userService:           f.users,
		authAttemptService:    f.attempts,
		releaseService:        servicemocks.NewMockReleaseService(ctrl),
		variableService:       variables,
		idpConnectionService:  f.idps,
		applicationService:    f.applications,
		claimService:          servicemocks.NewMockClaimService(ctrl),
		tokenService:          servicemocks.NewMockTokenService(ctrl),
		keyService:            servicemocks.NewMockKeyService(ctrl),
		schemaService:         service.NewSchemaService(db, nil, nil, domain.BuiltinSchemaBases{}),
		teamService:           service.NewTeamService(db),
		brandingService:       service.NewBrandingService(db),
		flowDefinitionService: service.NewFlowDefinitionService(db, nil, nil, domain.BuiltinSchemaBases{}),
		eventService:          service.NewEventService(db, ""),
		roleAssignmentService: service.NewRoleAssignmentService(db, nil, ""),
		policyService:         service.NewPolicyService(db, nil),
		deploymentService:     service.NewDeploymentService(db, variables),
	}
	return f
}

// assertNoFakeReached fails when a request reached a recording fake.
func (f *gateFixture) assertNoFakeReached(t *testing.T) {
	t.Helper()
	assert.Empty(t, f.users.calls, "the request reached the user service")
	assert.Empty(t, f.attempts.projects, "the request reached the auth attempt service")
}

// errReachedService stops a request at the fake service it reached.
var errReachedService = domain.ErrInternal(nil).WithMessage("test: reached the service")

// recordingUserService records the user service methods a request reaches
// after its checks, and stops it there. Any other method panics.
type recordingUserService struct {
	service.UserService
	calls []string
}

func (s *recordingUserService) ListUsers(context.Context, service.ListUsersInput) (*service.ListUsersOutput, error) {
	s.calls = append(s.calls, "ListUsers")
	return nil, errReachedService
}

func (s *recordingUserService) UnlinkMyIdentity(context.Context, service.UnlinkMyIdentityInput) error {
	s.calls = append(s.calls, "UnlinkMyIdentity")
	return nil
}

func (s *recordingUserService) DeletePasskey(context.Context, service.DeletePasskeyInput) error {
	s.calls = append(s.calls, "DeletePasskey")
	return errReachedService
}

func (s *recordingUserService) GetUserByID(context.Context, service.GetUserInput) (*domain.User, error) {
	s.calls = append(s.calls, "GetUserByID")
	return nil, errReachedService
}

func (s *recordingUserService) ListUserTeams(context.Context, service.ListUserTeamsInput) (*service.ListUserTeamsOutput, error) {
	s.calls = append(s.calls, "ListUserTeams")
	return nil, errReachedService
}

// TestGateContract runs every row's operation, for every principal its spec
// lets in, against Checks that deny: once with a foothold (403) and once
// without (404), and asserts the one Check the gate asked and the answer.
// A by-id row whose request names a project runs once more for a session
// with the index row in another project.
func TestGateContract(t *testing.T) {
	t.Parallel()
	ops := bundledOperations(t)

	for _, row := range gateRows {
		spec, ok := ops[row.op]
		require.True(t, ok, "row %s names no operation in the spec", row.op)
		ran := false
		for _, p := range gatePrincipals {
			if !spec.schemes[p.scheme] {
				continue
			}
			ran = true
			for _, foothold := range []bool{true, false} {
				if foothold && row.list {
					// A foothold narrows a list (TestRequireProjectListAccess):
					// the request goes on to the service with a filter.
					continue
				}
				t.Run(fmt.Sprintf("%s/%s/foothold=%t", rowName(row), p.name, foothold), func(t *testing.T) {
					t.Parallel()
					runGateRow(t, row, p, foothold)
				})
			}
		}
		assert.True(t, ran, "%s: no principal of this test reaches it through the spec's security schemes", rowName(row))

		if row.target != onResource || !namesProject(t, row) {
			continue
		}
		for _, p := range gatePrincipals {
			if !spec.schemes[p.scheme] {
				continue
			}
			t.Run(rowName(row)+"/"+p.name+"/index row in another project", func(t *testing.T) {
				t.Parallel()
				runIndexRowElsewhere(t, row, p)
			})
		}
	}
}

func runGateRow(t *testing.T, row gateRow, p gatePrincipal, foothold bool) {
	f := newGateFixture(t, foothold)
	call, want := prepareGateCall(t, f, row, p)

	err := callOperation(t, f.handler, row.op, buildArgs(t, row, call), p.scope, nil)

	checks := f.stmts.recordedChecks()
	if row.kind == domain.ResourceKindTeam && row.target == onResource && p.scope.PrincipalType == domain.AuthzPrincipalTypeUser {
		// A refused project role asks the team's own roles next (ADR 099
		// §1): the same question of the team object.
		require.Len(t, checks, 2, "the gate asks the project, then the team, before it refuses")
		team := want
		team.ObjectType = domain.AuthzObjectTypeTeam
		assert.Equal(t, team, checks[1], "the team Check the gate asked")
		checks = checks[:1]
	}
	require.Len(t, checks, 1, "the gate asks one Check before it refuses")
	assert.Equal(t, want, checks[0], "the Check the gate asked")
	assert.Empty(t, f.stmts.operators, "a principal outside the platform project is never asked the operator question")
	assert.Empty(t, f.stmts.sessionUsers, "a principal homed outside the session's project is never asked whether it is the session's user")
	f.assertNoFakeReached(t)
	wantCode := row.miss
	if foothold {
		wantCode = row.denied
	}
	assertDomainCode(t, err, wantCode)
}

// runIndexRowElsewhere names one project while the path id's index row lives
// in another: for a session, a third project its lookup is bounded to miss;
// for a project secret, its own, which it looks in whatever it names. Either
// way the request is the miss before any Check is asked.
func runIndexRowElsewhere(t *testing.T, row gateRow, p gatePrincipal) {
	f := newGateFixture(t, true)
	call := gateCall{project: contractTarget, id: contractPathID}
	rsiProject := contractElsewhere
	if p.scope.PrincipalType != domain.AuthzPrincipalTypeUser {
		rsiProject = p.scope.ProjectID
	}
	rsiID := row.rsiID
	if rsiID == "" {
		rsiID = call.id
	}
	f.stmts.rsi[rsiID] = domain.ResourceScope{ResourceID: rsiID, ResourceKind: row.kind, ProjectID: rsiProject, TeamID: new(contractTeam)}
	if row.setup != nil {
		row.setup(t, f, call)
	}

	err := callOperation(t, f.handler, row.op, buildArgs(t, row, call), p.scope, nil)

	assert.Empty(t, f.stmts.recordedChecks(), "a path id outside the named project asks no Check")
	f.assertNoFakeReached(t)
	assertDomainCode(t, err, row.miss)
}

// prepareGateCall decides what a run of row by p names, serves the path id's
// index row where the Check should find it, wires the row's setup, and
// returns the Check the gate should ask.
func prepareGateCall(t *testing.T, f *gateFixture, row gateRow, p gatePrincipal) (gateCall, domain.AuthzCheckParams) {
	t.Helper()
	// A project secret looks a path id up in its own project only, so its
	// by-id runs name that project; a session reaches the target one. Every
	// other run names the target project, which only the Check may refuse.
	call := gateCall{project: contractTarget, id: contractPathID}
	if row.target == onResource && p.scope.PrincipalType != domain.AuthzPrincipalTypeUser {
		call.project = p.scope.ProjectID
	}
	want := domain.AuthzCheckParams{
		ProjectID:              call.project,
		PrincipalHomeProjectID: p.scope.ProjectID,
		PrincipalType:          p.scope.PrincipalType,
		PrincipalID:            p.scope.PrincipalID,
		ObjectType:             "project",
		Relation:               row.relation,
	}
	switch row.target {
	case onOwnProject:
		want.ProjectID = p.scope.ProjectID
	case onResource:
		rsiID := row.rsiID
		if rsiID == "" {
			rsiID = call.id
		}
		f.stmts.rsi[rsiID] = domain.ResourceScope{
			ResourceID:   rsiID,
			ResourceKind: row.kind,
			ProjectID:    call.project,
			TeamID:       new(contractTeam),
		}
		want.ResourceID = rsiID
		want.ResourceTeamID = contractTeam
	case onTarget:
		want.ResourceID = call.id
	}
	if row.object != "" {
		// The resolver answers an object relation from the object's row and
		// then the project: storage is asked the admin half (sessionArms).
		want = sessionArms(t, row, want)
	}
	if row.setup != nil {
		row.setup(t, f, call)
	}
	return call, want
}

// sessionArms is the project Check a session relation becomes (ADR 094 §2):
// reader and revoker close from admin on the session's project, which storage
// is asked once the caller is not the session's own user.
func sessionArms(t *testing.T, row gateRow, projectCheck domain.AuthzCheckParams) domain.AuthzCheckParams {
	t.Helper()
	require.Equal(t, domain.AuthzObjectTypeSession, row.object, "%s: only the session has relations of its own", row.op)
	return projectCheck.SessionAdminParams()
}

// opArgs are an operation's arguments after the context: a zero request body
// and params whose project_id and path id carry the call.
type opArgs struct {
	values []reflect.Value
	// namedProject and namedID report whether a ProjectID field and the path
	// id field were found to carry the call.
	namedProject, namedID bool
	// pathProject is the project the path names, as the router puts it in
	// the context (withPathProjects): every ProjectID param is a path param.
	pathProject string
}

// buildArgs builds row's arguments for call, and fails when the call cannot
// be carried: no field to name the project in, or none for the path id.
func buildArgs(t *testing.T, row gateRow, call gateCall) opArgs {
	t.Helper()
	args := buildOpArgs(t, row.op, row.idField, call)
	if row.target == onProject || row.target == onTarget {
		require.True(t, args.namedProject, "%s: no ProjectID field to name the project in", row.op)
	}
	if row.idField != "" {
		require.True(t, args.namedID, "%s: no %s field to carry the path id", row.op, row.idField)
	}
	return args
}

// namesProject reports whether row's request carries a project_id.
func namesProject(t *testing.T, row gateRow) bool {
	t.Helper()
	return buildOpArgs(t, row.op, row.idField, gateCall{project: contractTarget, id: contractPathID}).namedProject
}

func buildOpArgs(t *testing.T, op, idField string, call gateCall) opArgs {
	t.Helper()
	method, ok := reflect.TypeFor[*Handler]().MethodByName(op)
	require.True(t, ok, "Handler has no method %s", op)
	mt := method.Type // the receiver is In(0)
	require.GreaterOrEqual(t, mt.NumIn(), 2)
	require.Equal(t, reflect.TypeFor[context.Context](), mt.In(1), "%s takes a context first", op)

	var args opArgs
	for i := 2; i < mt.NumIn(); i++ {
		arg, struc := zeroArg(mt.In(i))
		if struc.IsValid() {
			if setStringField(struc, "ProjectID", call.project) {
				args.namedProject = true
				args.pathProject = call.project
			}
			if idField != "" {
				args.namedID = setStringField(struc, idField, call.id) || args.namedID
			}
		}
		args.values = append(args.values, arg)
	}
	return args
}

// argOf returns a pointer to the argument of type T, so a test can set what
// the zero request leaves out.
func argOf[T any](t *testing.T, args opArgs) *T {
	t.Helper()
	for _, arg := range args.values {
		switch arg.Type() {
		case reflect.TypeFor[*T]():
			return arg.Interface().(*T)
		case reflect.TypeFor[T]():
			return arg.Addr().Interface().(*T)
		}
	}
	t.Fatalf("no argument of type %v", reflect.TypeFor[T]())
	return nil
}

// callOperation calls op on h by name with args, under scope and, for a
// self-service operation, the session cookie and the token it carried, as
// HandleSessionCookie stores them.
func callOperation(t *testing.T, h *Handler, op string, args opArgs, scope ScopeContext, token *domain.Token) error {
	t.Helper()
	ctx := WithScopeContext(t.Context(), scope)
	if args.pathProject != "" {
		ctx = withPathProject(ctx, args.pathProject)
	}
	if token != nil {
		ctx = context.WithValue(ctx, sessionTokenKey{}, token)
		ctx = context.WithValue(ctx, sessionCookieKey{}, "raw-session-cookie")
	}
	method := reflect.ValueOf(h).MethodByName(op)
	require.True(t, method.IsValid(), "Handler has no method %s", op)

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s reached an unwired service: %v", op, r)
		}
	}()
	out := method.Call(append([]reflect.Value{reflect.ValueOf(ctx)}, args.values...))
	if last := out[len(out)-1]; !last.IsNil() {
		return last.Interface().(error)
	}
	return nil
}

// zeroArg is a zero value of t, allocated if t is a pointer, and the struct it
// holds, if any, so its fields can be set.
func zeroArg(t reflect.Type) (arg, struc reflect.Value) {
	if t.Kind() == reflect.Pointer {
		arg = reflect.New(t.Elem())
		if t.Elem().Kind() == reflect.Struct {
			struc = arg.Elem()
		}
		return arg, struc
	}
	arg = reflect.New(t).Elem()
	if t.Kind() == reflect.Struct {
		struc = arg
	}
	return arg, struc
}

// setStringField sets a string-kinded field, or an ogen optional (Value and
// Set) of one, and reports whether s has it.
func setStringField(s reflect.Value, name, value string) bool {
	field := s.FieldByName(name)
	if !field.IsValid() {
		return false
	}
	if field.Kind() == reflect.String {
		field.SetString(value)
		return true
	}
	if field.Kind() == reflect.Struct {
		v, set := field.FieldByName("Value"), field.FieldByName("Set")
		if v.IsValid() && v.Kind() == reflect.String && set.IsValid() && set.Kind() == reflect.Bool {
			v.SetString(value)
			set.SetBool(value != "")
			return true
		}
	}
	return false
}

func rowName(row gateRow) string {
	if row.variant == "" {
		return row.op
	}
	return row.op + "/" + row.variant
}

// TestGateContractCoversEveryOperation fails when the spec gains an
// operation that is neither a gate row nor in exactly one ungated class, or
// when a row or an entry outlives its operation. It also pins the plane:
// whether each gated operation accepts the Console session cookie.
func TestGateContractCoversEveryOperation(t *testing.T) {
	t.Parallel()
	ops := bundledOperations(t)
	handler := reflect.TypeFor[api.Handler]()

	classes := map[string][]string{} // operation → the classes it is in
	seen := map[string]bool{}
	for _, row := range gateRows {
		key := rowName(row)
		assert.False(t, seen[key], "duplicate gate row %s", key)
		seen[key] = true
		if !slices.Contains(classes[row.op], "gated") {
			classes[row.op] = append(classes[row.op], "gated")
		}
		assert.NotEmpty(t, row.relation, "%s: no relation", key)
		assert.NotEmpty(t, row.miss, "%s: no miss code", key)
		if !row.list {
			assert.NotEmpty(t, row.denied, "%s: no denied code", key)
		}
		if row.target == onResource {
			assert.NotEmpty(t, row.kind, "%s: a by-id gate needs the index kind", key)
		}
		spec, ok := ops[row.op]
		if !assert.True(t, ok, "gate row %s names no operation in the spec", key) {
			continue
		}
		assert.Equal(t, spec.schemes["sessionCookie"], row.cookie,
			"%s %s: the row and the spec disagree on whether the Console session cookie may call it; change the plane deliberately and the row with it", spec.method, spec.path)
	}
	for op, class := range ungatedClasses() {
		classes[op] = append(classes[op], class...)
	}
	for op, in := range classes {
		_, ok := ops[op]
		assert.True(t, ok, "%s is classed (%v) but names no operation in the spec", op, in)
		assert.Len(t, in, 1, "%s must be in exactly one class, is in %v", op, in)
	}
	for op, spec := range ops {
		assert.NotEmpty(t, classes[op],
			"%s %s (%s) has no gate row and no ungated class: add it to gateRows, or to one class in authz_ungated_contract_internal_test.go", spec.method, spec.path, op)
		_, ok := handler.MethodByName(op)
		assert.True(t, ok, "%s is not a method of the generated Handler: the operation name rule changed", op)
	}
}

// removalVerb matches an operation name that removes something, whatever its
// method: a removal can travel as POST when what it names does not fit a path
// (an origin, a preview's URL) or when it keeps a record (a revoked release).
var removalVerb = regexp.MustCompile(`^(Delete|Remove|Revoke|Cancel)([A-Z]|$)`)

// impliedRelation is the relation an operation implies by what it does: a
// removal (DELETE, or a removal verb) asks admin, any other read (GET) viewer,
// anything else editor. A session is read by its reader and ended by its
// revoker (ADR 094 §3).
func impliedRelation(op, object string, spec specOperation) string {
	removal := spec.method == "DELETE" || removalVerb.MatchString(op)
	if object == domain.AuthzObjectTypeSession {
		if removal {
			return domain.AuthzRelationSessionRevoker
		}
		return domain.AuthzRelationSessionReader
	}
	switch {
	case spec.method == "DELETE" || removalVerb.MatchString(op):
		return admin
	case spec.method == "GET":
		return viewer
	default:
		return editor
	}
}

// TestGateRelationsFollowTheOperation makes every relation that is not the one
// its operation implies say why, and fails a why that no longer explains one.
func TestGateRelationsFollowTheOperation(t *testing.T) {
	t.Parallel()
	ops := bundledOperations(t)

	for _, row := range gateRows {
		spec, ok := ops[row.op]
		if !ok {
			continue // TestGateContractCoversEveryOperation reports it
		}
		rule := impliedRelation(row.op, row.object, spec)
		if row.relation == rule {
			assert.Empty(t, row.why, "%s: %s %s asks %s, as it implies, so its why is stale", rowName(row), spec.method, spec.path, rule)
			continue
		}
		assert.NotEmpty(t, row.why, "%s: %s %s asks %s, where it implies %s: say why in the row",
			rowName(row), spec.method, spec.path, row.relation, rule)
	}
}

// credentialTierOperations set, add or remove a credential of another user, or end
// the grants the user's credentials gave apps (revokeUserConsents). Each asks
// admin on the user's project and runs the cover check (ADR 094 §4,
// TestCredentialTierOperationsRunTheCoverCheck), so the credential plane is no
// longer what keeps a platform-project editor off an operator's credential.
var credentialTierOperations = []string{
	"SetUserPassword",
	"RevokeUserConsents",
	"CreateUserPasskeyRegistration",
	"CompleteUserPasskeyRegistration",
	"DeleteUserPasskey",
}

// credentialTierPath matches a management route that writes another user's
// sign-in factor, the shape a future factor reset would take.
var credentialTierPath = regexp.MustCompile(`^/users/\{user_id\}/(password|passkeys|totp|otp|recovery_codes|factors|mfa)(/|$)`)

// TestCredentialTierOperationsAskAdmin pins that every credential-tier
// operation asks admin, and keeps the Console cookie off them but
// setUserPassword and deleteUserPasskey, which ADR 098 §3's own-session class
// opens: the passkey registrations stay on the application plane for good.
func TestCredentialTierOperationsAskAdmin(t *testing.T) {
	t.Parallel()
	ops := bundledOperations(t)

	for _, op := range credentialTierOperations {
		spec, ok := ops[op]
		if !assert.True(t, ok, "credential-tier operation %s is not in the spec", op) {
			continue
		}
		assert.Equal(t, admin, soleGateRow(t, op).relation, "%s %s: the credential tier asks admin", spec.method, spec.path)
		// ADR 098 §3 opens both to the Console session: a platform admin sets
		// a platform-project user's password, or removes their passkey, only
		// from it. The passkey registrations stay on the application plane.
		assert.Equal(t, op == "SetUserPassword" || op == "DeleteUserPasskey", spec.schemes["sessionCookie"],
			"%s %s: only setUserPassword and deleteUserPasskey take the Console session cookie (ADR 094 §5, ADR 098 §3)", spec.method, spec.path)
	}
	for op, spec := range ops {
		if spec.method == "GET" || !credentialTierPath.MatchString(spec.path) {
			continue
		}
		assert.True(t, slices.Contains(credentialTierOperations, op),
			"%s %s (%s) writes another user's sign-in factor: list it in credentialTierOperations", spec.method, spec.path, op)
	}
}

// specOperation is one operation of the bundled spec.
type specOperation struct {
	method, path string
	// schemes are the security schemes any of its requirements names; none
	// for a public operation.
	schemes map[string]bool
	// scopes are the scopes its oauth2 requirement names.
	scopes []string
	// anonymous says one of its requirements is empty: it also takes a
	// request that carries no credential.
	anonymous bool
	// readOnly says the operation changes nothing: a GET, or a POST the spec
	// marks x-zitadel-read-only.
	readOnly bool
	// self says it reads or acts on the person who calls it
	// (x-zitadel-self), which no project secret is.
	self bool
}

var bundledOperationsOnce = sync.OnceValues(func() (map[string]specOperation, error) {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(openapibundled.Reader()).Decode(&doc); err != nil {
		return nil, err
	}
	ops := map[string]specOperation{}
	for path, item := range doc.Paths {
		for method, raw := range item {
			switch method {
			case "get", "put", "post", "delete", "patch", "head", "options", "trace":
			default:
				continue // parameters and the like
			}
			var op struct {
				OperationID string                `json:"operationId"`
				Security    []map[string][]string `json:"security"`
				ReadOnly    bool                  `json:"x-zitadel-read-only"`
				Self        bool                  `json:"x-zitadel-self"`
				PlatformOf  string                `json:"x-zitadel-platform-of"`
			}
			if err := json.Unmarshal(raw, &op); err != nil {
				return nil, fmt.Errorf("%s %s: %w", method, path, err)
			}
			// A /platform twin is never routed: the router puts its request
			// on the platform project's path (platform_paths.go), and
			// TestPlatformTwinsMirrorTheirProjectOperation checks it.
			if op.PlatformOf != "" {
				continue
			}
			if op.OperationID == "" {
				return nil, fmt.Errorf("%s %s has no operationId", method, path)
			}
			// ogen names an operation after its operationId, capitalized.
			name := strings.ToUpper(op.OperationID[:1]) + op.OperationID[1:]
			if _, dup := ops[name]; dup {
				return nil, fmt.Errorf("operation %s appears twice", name)
			}
			schemes := map[string]bool{}
			var scopes []string
			anonymous := false
			for _, requirement := range op.Security {
				anonymous = anonymous || len(requirement) == 0
				for scheme, named := range requirement {
					schemes[scheme] = true
					if scheme == "oauth2" {
						scopes = named
					}
				}
			}
			ops[name] = specOperation{
				method: strings.ToUpper(method), path: path, schemes: schemes, scopes: scopes, anonymous: anonymous,
				readOnly: method == "get" || op.ReadOnly,
				self:     op.Self,
			}
		}
	}
	return ops, nil
})

func bundledOperations(t *testing.T) map[string]specOperation {
	t.Helper()
	ops, err := bundledOperationsOnce()
	require.NoError(t, err)
	return ops
}
