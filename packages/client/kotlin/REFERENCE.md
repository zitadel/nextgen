# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `getApplication`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.applications.getApplication("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "app_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getApplicationRevision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.applications.getApplicationRevision("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "apprev_01KWH3B72K7M7F0N9WD3P2E4YN")
}
```

### `publishApplication`

`POST /projects/{project_id}/applications`

Publish an application

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateApplicationRequest

suspend fun call(client: Client, createApplicationRequest: CreateApplicationRequest) {
    client.applications.publishApplication("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createApplicationRequest)
}
```

### `queryApplications`

`POST /projects/{project_id}/applications/query`

Query applications

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryApplicationsRequest

suspend fun call(client: Client) {
    client.applications.queryApplications("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryApplicationsRequest())
}
```

### `rotateApplicationClientSecret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.RotateClientSecretRequest

suspend fun call(client: Client) {
    client.applications.rotateApplicationClientSecret("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "app_01KWH3B72K7M7F0N9WD3P2E4YM", RotateClientSecretRequest(client = "web", previousSecrets = RotateClientSecretRequest.PreviousSecretsEnum.KEEP_ONE_DAY))
}
```

## `client.authenticationAttempts`

### `createAuthAttempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateAuthAttemptRequest

suspend fun call(client: Client) {
    client.authenticationAttempts.createAuthAttempt("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateAuthAttemptRequest())
}
```

### `createAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.ChallengeMethod
import com.zitadel.client.model.IssueChallengeRequest

suspend fun call(client: Client) {
    client.authenticationAttempts.createAuthAttemptChallenge("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", IssueChallengeRequest(method = ChallengeMethod.PASSWORD))
}
```

### `createAuthAttemptHandoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.authenticationAttempts.createAuthAttemptHandoff("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `getAuthAttempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.authenticationAttempts.getAuthAttempt("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `verifyAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.VerifyChallengeRequest

suspend fun call(client: Client, verifyChallengeRequest: VerifyChallengeRequest) {
    client.authenticationAttempts.verifyAuthAttemptChallenge("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest)
}
```

## `client.branding`

### `getBranding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.branding.getBranding("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listBranding`

`GET /projects/{project_id}/branding`

List branding revisions

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.branding.listBranding("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `publishBranding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.Branding

suspend fun call(client: Client) {
    client.branding.publishBranding("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", Branding())
}
```

## `client.connections`

### `getConnection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.connections.getConnection("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "conn_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getConnectionRevision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.connections.getConnectionRevision("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "connrev_01KWH3B72K7M7F0N9WD3P2E4YN")
}
```

### `listConnectionRevisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.connections.listConnectionRevisions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "conn_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `publishConnection`

`POST /projects/{project_id}/connections`

Publish a connection

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.Connection
import com.zitadel.client.model.PublishConnectionRequest

suspend fun call(client: Client) {
    client.connections.publishConnection("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", PublishConnectionRequest(connection = Connection(slug = "google", displayName = "example")))
}
```

### `queryConnections`

`POST /projects/{project_id}/connections/query`

Query connections

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryConnectionsRequest

suspend fun call(client: Client) {
    client.connections.queryConnections("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryConnectionsRequest())
}
```

## `client.delegations`

### `getDelegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.delegations.getDelegation("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `queryDelegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryDelegationsRequest

suspend fun call(client: Client) {
    client.delegations.queryDelegations("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryDelegationsRequest())
}
```

### `revokeDelegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.delegations.revokeDelegation("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

## `client.deployments`

### `createDeployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateDeploymentRequest
import com.zitadel.client.model.DeploymentPrimaryTarget
import com.zitadel.client.model.DeploymentTargetsRequest

suspend fun call(client: Client) {
    client.deployments.createDeployment("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateDeploymentRequest(targets = DeploymentTargetsRequest.fromDeploymentPrimaryTarget(DeploymentPrimaryTarget.PRIMARY)))
}
```

### `getDeployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.deployments.getDeployment("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `listDeploymentVariables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.deployments.listDeploymentVariables("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `listDeployments`

`GET /projects/{project_id}/deployments`

List deployments

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.deployments.listDeployments("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `rollbackDeployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.deployments.rollbackDeployment("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

## `client.events`

### `getEvent`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.events.getEvent("evt_01HZYABCDEFGHJKMNPQRSTVWXY", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listEvents`

`GET /projects/{project_id}/events`

List events

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.events.listEvents("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

## `client.flowDefinitions`

### `getFlowDefinition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.flowDefinitions.getFlowDefinition("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6")
}
```

### `listFlowDefinitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.flowDefinitions.listFlowDefinitions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `publishFlowDefinition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateFlowDefinitionRequest
import com.zitadel.client.model.FlowDefinition
import com.zitadel.client.model.FlowDefinitionStep

suspend fun call(client: Client) {
    client.flowDefinitions.publishFlowDefinition("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateFlowDefinitionRequest(flowDefinition = FlowDefinition(name = "standard-login", userSchema = "human-user", purposes = mapOf("key" to "example"), steps = listOf(FlowDefinitionStep(name = "login")))))
}
```

## `client.flows`

### `createFlow`

`POST /projects/{project_id}/flows`

Start a flow

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateFlowRequest

suspend fun call(client: Client) {
    client.flows.createFlow("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateFlowRequest(purpose = CreateFlowRequest.PurposeEnum.LOGIN))
}
```

### `getFlowStep`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.flows.getFlowStep("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7")
}
```

### `submitFlowStep`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.FlowSubmitRequest

suspend fun call(client: Client) {
    client.flows.submitFlowStep("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", FlowSubmitRequest(action = "example"))
}
```

## `client.invitations`

### `acceptInvitation`

`POST /platform/invitations/accept`

Accept an invitation

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.InvitationTokenRequest

suspend fun call(client: Client) {
    client.invitations.acceptInvitation(InvitationTokenRequest(token = "example"))
}
```

### `cancelInvitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.invitations.cancelInvitation("inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `createInvitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateInvitationProjectMemberRequest
import com.zitadel.client.model.CreateInvitationRequest
import com.zitadel.client.model.InvitationProjectMemberPayload

suspend fun call(client: Client) {
    client.invitations.createInvitation("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateInvitationRequest.fromCreateInvitationProjectMemberRequest(CreateInvitationProjectMemberRequest(type = CreateInvitationProjectMemberRequest.TypeEnum.PROJECT_MEMBER, projectMember = InvitationProjectMemberPayload(role = InvitationProjectMemberPayload.RoleEnum.VIEWER))))
}
```

### `getInvitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.invitations.getInvitation("inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listInvitations`

`GET /projects/{project_id}/invitations`

List invitations

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.invitations.listInvitations("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `lookupInvitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.InvitationTokenRequest

suspend fun call(client: Client) {
    client.invitations.lookupInvitation(InvitationTokenRequest(token = "example"))
}
```

### `rejectInvitation`

`POST /platform/invitations/reject`

Reject an invitation

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.InvitationTokenRequest

suspend fun call(client: Client) {
    client.invitations.rejectInvitation(InvitationTokenRequest(token = "example"))
}
```

## `client.oAuthSettings`

### `getOAuthSettings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.oAuthSettings.getOAuthSettings("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM")
}
```

## `client.platform`

### `addPlatformOrigin`

`POST /platform/origins`

Add an origin pattern on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.ProjectOrigin

suspend fun call(client: Client) {
    client.platform.addPlatformOrigin(ProjectOrigin(pattern = "example", kind = ProjectOrigin.KindEnum.PRIMARY))
}
```

### `buildPlatformRelease`

`POST /platform/releases/build`

Build a release from files on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.BuildReleaseRequest
import com.zitadel.client.model.ConfigurationBundle

suspend fun call(client: Client) {
    client.platform.buildPlatformRelease(BuildReleaseRequest(bundle = ConfigurationBundle()))
}
```

### `createPlatformAdmin`

`POST /platform/admins`

Make a user a platform admin

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreatePlatformAdminRequest

suspend fun call(client: Client) {
    client.platform.createPlatformAdmin(CreatePlatformAdminRequest(userId = "user_01JQ8B4M6V5H2T9X0K3N7R1C4D"))
}
```

### `createPlatformAuthAttempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateAuthAttemptRequest

suspend fun call(client: Client) {
    client.platform.createPlatformAuthAttempt(CreateAuthAttemptRequest())
}
```

### `createPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.ChallengeMethod
import com.zitadel.client.model.IssueChallengeRequest

suspend fun call(client: Client) {
    client.platform.createPlatformAuthAttemptChallenge("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", IssueChallengeRequest(method = ChallengeMethod.PASSWORD))
}
```

### `createPlatformAuthAttemptHandoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.createPlatformAuthAttemptHandoff("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `createPlatformDeployment`

`POST /platform/deployments`

Create a deployment on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateDeploymentRequest
import com.zitadel.client.model.DeploymentPrimaryTarget
import com.zitadel.client.model.DeploymentTargetsRequest

suspend fun call(client: Client) {
    client.platform.createPlatformDeployment(CreateDeploymentRequest(targets = DeploymentTargetsRequest.fromDeploymentPrimaryTarget(DeploymentPrimaryTarget.PRIMARY)))
}
```

### `createPlatformFlow`

`POST /platform/flows`

Start a flow on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateFlowRequest

suspend fun call(client: Client) {
    client.platform.createPlatformFlow(CreateFlowRequest(purpose = CreateFlowRequest.PurposeEnum.LOGIN))
}
```

### `createPlatformRelease`

`POST /platform/releases`

Create a release on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateReleasePointer
import com.zitadel.client.model.CreateReleaseRequest
import com.zitadel.client.model.ReleasePointerKind

suspend fun call(client: Client) {
    client.platform.createPlatformRelease(CreateReleaseRequest(pointers = listOf(CreateReleasePointer(kind = ReleasePointerKind.SCHEMA, revisionId = "https://example.com/schemas/default-human-user.json"))))
}
```

### `deletePlatformAdmin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.deletePlatformAdmin("user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deletePlatformVariable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.deletePlatformVariable("GITHUB_CLIENT_ID")
}
```

### `evaluatePlatformPolicy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.ClientAdmissionPolicyName
import com.zitadel.client.model.ClientAdmitConfig
import com.zitadel.client.model.ClientAdmitEvaluateInput
import com.zitadel.client.model.ClientAdmitEvaluateRequest
import com.zitadel.client.model.EvaluatePolicyRequest

suspend fun call(client: Client) {
    client.platform.evaluatePlatformPolicy(EvaluatePolicyRequest.fromClientAdmitEvaluateRequest(ClientAdmitEvaluateRequest(policy = ClientAdmissionPolicyName.CLIENT_ADMISSION, config = ClientAdmitConfig(), input = ClientAdmitEvaluateInput(clientId = "example"))))
}
```

### `getPlatform`

`GET /platform`

Get the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatform()
}
```

### `getPlatformApplication`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformApplication("app_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getPlatformApplicationRevision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformApplicationRevision("apprev_01KWH3B72K7M7F0N9WD3P2E4YN")
}
```

### `getPlatformAuthAttempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformAuthAttempt("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `getPlatformBranding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformBranding("brnd_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getPlatformConnection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformConnection("conn_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getPlatformConnectionRevision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformConnectionRevision("connrev_01KWH3B72K7M7F0N9WD3P2E4YN")
}
```

### `getPlatformDelegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformDelegation("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8")
}
```

### `getPlatformDeployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformDeployment("dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `getPlatformEvent`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformEvent("evt_01HZYABCDEFGHJKMNPQRSTVWXY")
}
```

### `getPlatformFlowDefinition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformFlowDefinition("flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6")
}
```

### `getPlatformFlowStep`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformFlowStep("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7")
}
```

### `getPlatformOAuthSettings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformOAuthSettings("oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM")
}
```

### `getPlatformPolicy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformPolicy("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5")
}
```

### `getPlatformPolicyRevision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformPolicyRevision("polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6")
}
```

### `getPlatformRelease`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformRelease("rel_01KX3RG8A7F0N9WD3P2E4YM5C1")
}
```

### `getPlatformSchema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformSchema("sch_01KWHF2XY6RN7F0N9WD3P2E4YM")
}
```

### `getPlatformVariable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.getPlatformVariable("GITHUB_CLIENT_ID")
}
```

### `listPlatformAdmins`

`GET /platform/admins`

List the platform admins

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformAdmins()
}
```

### `listPlatformBranding`

`GET /platform/branding`

List branding revisions on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformBranding()
}
```

### `listPlatformConnectionRevisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformConnectionRevisions("conn_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listPlatformDeploymentVariables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformDeploymentVariables("dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `listPlatformDeployments`

`GET /platform/deployments`

List deployments on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformDeployments()
}
```

### `listPlatformEvents`

`GET /platform/events`

List events on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformEvents()
}
```

### `listPlatformFlowDefinitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformFlowDefinitions()
}
```

### `listPlatformPolicies`

`GET /platform/policies`

List policies on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformPolicies()
}
```

### `listPlatformPolicyRevisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformPolicyRevisions("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5")
}
```

### `listPlatformPreviews`

`GET /platform/previews`

List a project's previews on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformPreviews()
}
```

### `listPlatformReleases`

`GET /platform/releases`

List releases on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformReleases()
}
```

### `listPlatformSchemas`

`GET /platform/schemas`

List schemas on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformSchemas()
}
```

### `listPlatformVariables`

`GET /platform/variables`

List a project's variables on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.listPlatformVariables()
}
```

### `publishPlatformApplication`

`POST /platform/applications`

Publish an application on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateApplicationRequest

suspend fun call(client: Client, createApplicationRequest: CreateApplicationRequest) {
    client.platform.publishPlatformApplication(createApplicationRequest)
}
```

### `publishPlatformBranding`

`POST /platform/branding`

Publish a branding revision on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.Branding

suspend fun call(client: Client) {
    client.platform.publishPlatformBranding(Branding())
}
```

### `publishPlatformConnection`

`POST /platform/connections`

Publish a connection on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.Connection
import com.zitadel.client.model.PublishConnectionRequest

suspend fun call(client: Client) {
    client.platform.publishPlatformConnection(PublishConnectionRequest(connection = Connection(slug = "google", displayName = "example")))
}
```

### `publishPlatformFlowDefinition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateFlowDefinitionRequest
import com.zitadel.client.model.FlowDefinition
import com.zitadel.client.model.FlowDefinitionStep

suspend fun call(client: Client) {
    client.platform.publishPlatformFlowDefinition(CreateFlowDefinitionRequest(flowDefinition = FlowDefinition(name = "standard-login", userSchema = "human-user", purposes = mapOf("key" to "example"), steps = listOf(FlowDefinitionStep(name = "login")))))
}
```

### `publishPlatformPolicy`

`POST /platform/policies`

Publish a policy on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.AuthenticationConfig
import com.zitadel.client.model.AuthenticationPolicyInput
import com.zitadel.client.model.AuthenticationPolicyName
import com.zitadel.client.model.PublishPolicyRequest

suspend fun call(client: Client) {
    client.platform.publishPlatformPolicy(PublishPolicyRequest.fromAuthenticationPolicyInput(AuthenticationPolicyInput(policy = AuthenticationPolicyName.AUTHENTICATION, config = AuthenticationConfig())))
}
```

### `publishPlatformSchema`

`POST /platform/schemas`

Publish a schema on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.PublishSchemaRequest

suspend fun call(client: Client, publishSchemaRequest: PublishSchemaRequest) {
    client.platform.publishPlatformSchema(publishSchemaRequest)
}
```

### `queryPlatformApplications`

`POST /platform/applications/query`

Query applications on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryApplicationsRequest

suspend fun call(client: Client) {
    client.platform.queryPlatformApplications(QueryApplicationsRequest())
}
```

### `queryPlatformConnections`

`POST /platform/connections/query`

Query connections on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryConnectionsRequest

suspend fun call(client: Client) {
    client.platform.queryPlatformConnections(QueryConnectionsRequest())
}
```

### `queryPlatformDelegations`

`POST /platform/delegations/query`

Query delegations on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryDelegationsRequest

suspend fun call(client: Client) {
    client.platform.queryPlatformDelegations(QueryDelegationsRequest())
}
```

### `removePlatformOrigin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.RemoveProjectOriginRequest

suspend fun call(client: Client) {
    client.platform.removePlatformOrigin(RemoveProjectOriginRequest(pattern = "https://app.example.com"))
}
```

### `removePlatformPreview`

`POST /platform/previews/remove`

Remove a preview on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.RemovePreviewRequest

suspend fun call(client: Client) {
    client.platform.removePlatformPreview(RemovePreviewRequest(origin = "https://app.acme.com"))
}
```

### `revokePlatformDelegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.revokePlatformDelegation("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8")
}
```

### `revokePlatformRelease`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.revokePlatformRelease("rel_01KX3RG8A7F0N9WD3P2E4YM5C1")
}
```

### `rollbackPlatformDeployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platform.rollbackPlatformDeployment("dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `rotatePlatformApplicationClientSecret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.RotateClientSecretRequest

suspend fun call(client: Client) {
    client.platform.rotatePlatformApplicationClientSecret("app_01KWH3B72K7M7F0N9WD3P2E4YM", RotateClientSecretRequest(client = "web", previousSecrets = RotateClientSecretRequest.PreviousSecretsEnum.KEEP_ONE_DAY))
}
```

### `setPlatformVariables`

`PATCH /platform/variables`

Set a project's variables on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.VariableInput
import kotlin.collections.Map

suspend fun call(client: Client, requestBody: Map<String, VariableInput>) {
    client.platform.setPlatformVariables(requestBody)
}
```

### `submitPlatformFlowStep`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.FlowSubmitRequest

suspend fun call(client: Client) {
    client.platform.submitPlatformFlowStep("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", FlowSubmitRequest(action = "example"))
}
```

### `updatePlatform`

`PATCH /platform`

Update the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.PatchProjectRequest

suspend fun call(client: Client) {
    client.platform.updatePlatform(PatchProjectRequest())
}
```

### `verifyPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.VerifyChallengeRequest

suspend fun call(client: Client, verifyChallengeRequest: VerifyChallengeRequest) {
    client.platform.verifyPlatformAuthAttemptChallenge("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest)
}
```

## `client.platformAccounts`

### `completeMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CompleteMyPasskeyRegistrationRequest

suspend fun call(client: Client, completeMyPasskeyRegistrationRequest: CompleteMyPasskeyRegistrationRequest) {
    client.platformAccounts.completeMyPlatformPasskeyRegistration("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest)
}
```

### `completePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.FinishUserPasskeyRegistrationRequest

suspend fun call(client: Client, finishUserPasskeyRegistrationRequest: FinishUserPasskeyRegistrationRequest) {
    client.platformAccounts.completePlatformUserPasskeyRegistration("user_01KWH3B72K7M7F0N9WD3P2E4YM", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest)
}
```

### `createMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.api.options.CreateMyPlatformPasskeyRegistrationOptions
import com.zitadel.client.model.CreateMyPasskeyRegistrationRequest
import java.net.URI

suspend fun call(client: Client) {
    client.platformAccounts.createMyPlatformPasskeyRegistration(CreateMyPasskeyRegistrationRequest(authAttemptId = "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), options = CreateMyPlatformPasskeyRegistrationOptions(origin = URI.create("https://www.acme.com")))
}
```

### `createPlatformSession`

`POST /platform/sessions`

Create an anonymous session on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateSessionRequest

suspend fun call(client: Client) {
    client.platformAccounts.createPlatformSession(CreateSessionRequest())
}
```

### `createPlatformTeam`

`POST /platform/teams`

Create a team on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateTeamRequest

suspend fun call(client: Client) {
    client.platformAccounts.createPlatformTeam(CreateTeamRequest(name = "example"))
}
```

### `createPlatformTeamMembership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateTeamMembershipRequest

suspend fun call(client: Client) {
    client.platformAccounts.createPlatformTeamMembership("team_01KZZY8PX8K8ATNVDSMRCZY4N1", CreateTeamMembershipRequest(userId = "user_01KWH3B72K7M7F0N9WD3P2E4YM"))
}
```

### `createPlatformUser`

`POST /platform/users`

Create a user on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateUserRequest

suspend fun call(client: Client, createUserRequest: CreateUserRequest) {
    client.platformAccounts.createPlatformUser(createUserRequest)
}
```

### `createPlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.BeginUserPasskeyRegistrationRequest
import java.net.URI

suspend fun call(client: Client) {
    client.platformAccounts.createPlatformUserPasskeyRegistration("user_01KWH3B72K7M7F0N9WD3P2E4YM", BeginUserPasskeyRegistrationRequest(rpId = "example.com", rpOrigins = listOf(URI.create("https://example.com"))))
}
```

### `deactivatePlatformTeam`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.deactivatePlatformTeam("team_01KZZY8PX8K8ATNVDSMRCZY4N1")
}
```

### `deleteMyPlatformIdentityLink`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.deleteMyPlatformIdentityLink("connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD")
}
```

### `deleteMyPlatformPasskey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.deleteMyPlatformPasskey("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD")
}
```

### `deletePlatformTeamMembership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.deletePlatformTeamMembership("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deletePlatformTeamRole`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.deletePlatformTeamRole("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deletePlatformUser`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.deletePlatformUser("user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deletePlatformUserPasskey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.deletePlatformUserPasskey("user_01KWH3B72K7M7F0N9WD3P2E4YM", "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD")
}
```

### `exchangePlatformHandoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.ExchangeRequest

suspend fun call(client: Client) {
    client.platformAccounts.exchangePlatformHandoff(ExchangeRequest(handoffToken = "handoff_abc123def456xyz"))
}
```

### `getMyPlatformPasswordState`

`GET /platform/users/me/password`

Get my password state on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getMyPlatformPasswordState()
}
```

### `getMyPlatformSession`

`GET /platform/sessions/me`

Get my session on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getMyPlatformSession()
}
```

### `getMyPlatformSessionCsrfToken`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getMyPlatformSessionCsrfToken()
}
```

### `getMyPlatformUser`

`GET /platform/users/me`

Get my user information on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getMyPlatformUser()
}
```

### `getMyPlatformUserSchema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getMyPlatformUserSchema()
}
```

### `getPlatformSession`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getPlatformSession("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `getPlatformTeam`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getPlatformTeam("team_01KZZY8PX8K8ATNVDSMRCZY4N1")
}
```

### `getPlatformTeamRole`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getPlatformTeamRole("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getPlatformUser`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getPlatformUser("user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getPlatformUserPasswordState`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.getPlatformUserPasswordState("user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listMyPlatformConsents`

`GET /platform/users/me/consents`

List my consents on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.listMyPlatformConsents()
}
```

### `listMyPlatformIdentityLinks`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.listMyPlatformIdentityLinks()
}
```

### `listMyPlatformPasskeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.listMyPlatformPasskeys()
}
```

### `listMyPlatformSessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.listMyPlatformSessions()
}
```

### `listMyPlatformTeams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.listMyPlatformTeams()
}
```

### `listPlatformUserIdentityLinks`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.listPlatformUserIdentityLinks("user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listPlatformUserPasskeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.listPlatformUserPasskeys("user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listPlatformUserTeams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.listPlatformUserTeams("user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `queryPlatformSessions`

`POST /platform/sessions/query`

Query sessions on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QuerySessionsRequest

suspend fun call(client: Client) {
    client.platformAccounts.queryPlatformSessions(QuerySessionsRequest())
}
```

### `queryPlatformTeams`

`POST /platform/teams/query`

Query teams on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryTeamsRequest

suspend fun call(client: Client) {
    client.platformAccounts.queryPlatformTeams(QueryTeamsRequest())
}
```

### `queryPlatformUsers`

`POST /platform/users/query`

Query users on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryUsersRequest

suspend fun call(client: Client) {
    client.platformAccounts.queryPlatformUsers(QueryUsersRequest())
}
```

### `revokeMyPlatformConsent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.revokeMyPlatformConsent("consent_01JD3B7K2M9P4R6T8V0X2Z4C6E")
}
```

### `revokeMyPlatformConsents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.revokeMyPlatformConsents()
}
```

### `revokeMyPlatformSession`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.revokeMyPlatformSession()
}
```

### `revokePlatformSession`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.revokePlatformSession("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `revokePlatformUserConsents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.platformAccounts.revokePlatformUserConsents("user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `setPlatformTeamRole`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.SetTeamRoleRequest
import com.zitadel.client.model.TeamRoleName

suspend fun call(client: Client) {
    client.platformAccounts.setPlatformTeamRole("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM", SetTeamRoleRequest(role = TeamRoleName.ADMIN))
}
```

### `setPlatformUserPassword`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.SetUserPasswordRequest

suspend fun call(client: Client) {
    client.platformAccounts.setPlatformUserPassword("user_01KWH3B72K7M7F0N9WD3P2E4YM", SetUserPasswordRequest(password = "example"))
}
```

### `updateMyPlatformPasskey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.UpdateMyPasskeyRequest

suspend fun call(client: Client) {
    client.platformAccounts.updateMyPlatformPasskey("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", UpdateMyPasskeyRequest(name = "Work laptop"))
}
```

### `updateMyPlatformUser`

`PATCH /platform/users/me`

Update my user information on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.PatchMyUserRequest

suspend fun call(client: Client, patchMyUserRequest: PatchMyUserRequest) {
    client.platformAccounts.updateMyPlatformUser(patchMyUserRequest)
}
```

### `updatePlatformTeam`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.UpdateTeamRequest

suspend fun call(client: Client) {
    client.platformAccounts.updatePlatformTeam("team_01KZZY8PX8K8ATNVDSMRCZY4N1", UpdateTeamRequest())
}
```

### `updatePlatformUser`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.PatchUserRequest

suspend fun call(client: Client) {
    client.platformAccounts.updatePlatformUser("user_01KWH3B72K7M7F0N9WD3P2E4YM", PatchUserRequest())
}
```

## `client.policies`

### `evaluatePolicy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.ClientAdmissionPolicyName
import com.zitadel.client.model.ClientAdmitConfig
import com.zitadel.client.model.ClientAdmitEvaluateInput
import com.zitadel.client.model.ClientAdmitEvaluateRequest
import com.zitadel.client.model.EvaluatePolicyRequest

suspend fun call(client: Client) {
    client.policies.evaluatePolicy("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", EvaluatePolicyRequest.fromClientAdmitEvaluateRequest(ClientAdmitEvaluateRequest(policy = ClientAdmissionPolicyName.CLIENT_ADMISSION, config = ClientAdmitConfig(), input = ClientAdmitEvaluateInput(clientId = "example"))))
}
```

### `getPolicy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.policies.getPolicy("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5")
}
```

### `getPolicyRevision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.policies.getPolicyRevision("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6")
}
```

### `listPolicies`

`GET /projects/{project_id}/policies`

List policies

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.policies.listPolicies("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listPolicyRevisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.policies.listPolicyRevisions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5")
}
```

### `publishPolicy`

`POST /projects/{project_id}/policies`

Publish a policy

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.AuthenticationConfig
import com.zitadel.client.model.AuthenticationPolicyInput
import com.zitadel.client.model.AuthenticationPolicyName
import com.zitadel.client.model.PublishPolicyRequest

suspend fun call(client: Client) {
    client.policies.publishPolicy("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", PublishPolicyRequest.fromAuthenticationPolicyInput(AuthenticationPolicyInput(policy = AuthenticationPolicyName.AUTHENTICATION, config = AuthenticationConfig())))
}
```

## `client.previews`

### `listProjectPreviews`

`GET /projects/{project_id}/previews`

List a project's previews

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.previews.listProjectPreviews("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `removeProjectPreview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.RemovePreviewRequest

suspend fun call(client: Client) {
    client.previews.removeProjectPreview("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", RemovePreviewRequest(origin = "https://app.acme.com"))
}
```

## `client.projects`

### `addProjectOrigin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.ProjectOrigin

suspend fun call(client: Client) {
    client.projects.addProjectOrigin("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", ProjectOrigin(pattern = "example", kind = ProjectOrigin.KindEnum.PRIMARY))
}
```

### `completeProjectClaim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CompleteClaimRequest

suspend fun call(client: Client) {
    client.projects.completeProjectClaim("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CompleteClaimRequest(challengeId = "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"))
}
```

### `createProject`

`POST /projects`

Create a project

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateProjectRequest

suspend fun call(client: Client) {
    client.projects.createProject(CreateProjectRequest(name = "example"))
}
```

### `createProjectClaim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.projects.createProjectClaim("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getProject`

`GET /projects/{project_id}`

Get a project by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.projects.getProject("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getProjectClaimStatus`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.api.options.GetProjectClaimStatusOptions

suspend fun call(client: Client) {
    client.projects.getProjectClaimStatus("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", options = GetProjectClaimStatusOptions(challengeId = "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"))
}
```

### `getProjectClaimWindow`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.api.options.GetProjectClaimWindowOptions

suspend fun call(client: Client) {
    client.projects.getProjectClaimWindow("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", options = GetProjectClaimWindowOptions(challengeId = "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"))
}
```

### `listMyProjects`

`GET /platform/users/me/projects`

List the projects I can act on

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.projects.listMyProjects()
}
```

### `listProjectMembers`

`GET /projects/{project_id}/members`

List the members of a project

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.projects.listProjectMembers("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `queryProjects`

`POST /projects/query`

Query projects

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryProjectsRequest

suspend fun call(client: Client) {
    client.projects.queryProjects(QueryProjectsRequest())
}
```

### `removeProjectOrigin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.RemoveProjectOriginRequest

suspend fun call(client: Client) {
    client.projects.removeProjectOrigin("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", RemoveProjectOriginRequest(pattern = "https://app.example.com"))
}
```

### `updateProject`

`PATCH /projects/{project_id}`

Update a project

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.PatchProjectRequest

suspend fun call(client: Client) {
    client.projects.updateProject("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", PatchProjectRequest())
}
```

## `client.releases`

### `buildRelease`

`POST /projects/{project_id}/releases/build`

Build a release from files

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.BuildReleaseRequest
import com.zitadel.client.model.ConfigurationBundle

suspend fun call(client: Client) {
    client.releases.buildRelease("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", BuildReleaseRequest(bundle = ConfigurationBundle()))
}
```

### `createRelease`

`POST /projects/{project_id}/releases`

Create a release

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateReleasePointer
import com.zitadel.client.model.CreateReleaseRequest
import com.zitadel.client.model.ReleasePointerKind

suspend fun call(client: Client) {
    client.releases.createRelease("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateReleaseRequest(pointers = listOf(CreateReleasePointer(kind = ReleasePointerKind.SCHEMA, revisionId = "https://example.com/schemas/default-human-user.json"))))
}
```

### `getRelease`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.releases.getRelease("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "rel_01KX3RG8A7F0N9WD3P2E4YM5C1")
}
```

### `listReleases`

`GET /projects/{project_id}/releases`

List releases

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.releases.listReleases("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `revokeRelease`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.releases.revokeRelease("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "rel_01KX3RG8A7F0N9WD3P2E4YM5C1")
}
```

## `client.roleAssignments`

### `createRoleAssignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateRoleAssignmentRequest

suspend fun call(client: Client) {
    client.roleAssignments.createRoleAssignment("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateRoleAssignmentRequest(role = CreateRoleAssignmentRequest.RoleEnum.VIEWER))
}
```

### `deleteRoleAssignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.roleAssignments.deleteRoleAssignment("asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getRoleAssignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.roleAssignments.getRoleAssignment("asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `queryRoleAssignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryRoleAssignmentsRequest

suspend fun call(client: Client) {
    client.roleAssignments.queryRoleAssignments("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryRoleAssignmentsRequest())
}
```

## `client.schemas`

### `getSchema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.schemas.getSchema("sch_01KWHF2XY6RN7F0N9WD3P2E4YM", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listSchemas`

`GET /projects/{project_id}/schemas`

List schemas

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.schemas.listSchemas("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `publishSchema`

`POST /projects/{project_id}/schemas`

Publish a schema

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.PublishSchemaRequest

suspend fun call(client: Client, publishSchemaRequest: PublishSchemaRequest) {
    client.schemas.publishSchema("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishSchemaRequest)
}
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.SearchRequest
import com.zitadel.client.model.SearchResultType

suspend fun call(client: Client) {
    client.search.search(SearchRequest(query = "ann@example.com", types = setOf(SearchResultType.USER)))
}
```

## `client.sessions`

### `createSession`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateSessionRequest

suspend fun call(client: Client) {
    client.sessions.createSession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateSessionRequest())
}
```

### `exchangeHandoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.ExchangeRequest

suspend fun call(client: Client) {
    client.sessions.exchangeHandoff("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", ExchangeRequest(handoffToken = "handoff_abc123def456xyz"))
}
```

### `getMySession`

`GET /projects/{project_id}/sessions/me`

Get my session

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.sessions.getMySession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getMySessionCsrfToken`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.sessions.getMySessionCsrfToken("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getSession`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.sessions.getSession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `querySessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QuerySessionsRequest

suspend fun call(client: Client) {
    client.sessions.querySessions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QuerySessionsRequest())
}
```

### `revokeMySession`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.sessions.revokeMySession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `revokeSession`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.sessions.revokeSession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

## `client.signIn`

### `createSignIn`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateSignInRequest

suspend fun call(client: Client) {
    client.signIn.createSignIn("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateSignInRequest(origin = "https://shop.example.com"))
}
```

### `createSignUp`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateSignUpRequest

suspend fun call(client: Client) {
    client.signIn.createSignUp("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateSignUpRequest(origin = "https://shop.example.com"))
}
```

### `verifySignIn`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.VerifySignInRequest

suspend fun call(client: Client) {
    client.signIn.verifySignIn("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", VerifySignInRequest(origin = "https://shop.example.com"))
}
```

## `client.system`

### `getLive`

`GET /livez`

Check the server's liveness

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.system.getLive()
}
```

### `getReady`

`GET /readyz`

Check the server's readiness

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.system.getReady()
}
```

## `client.teams`

### `createTeam`

`POST /projects/{project_id}/teams`

Create a team

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateTeamRequest

suspend fun call(client: Client) {
    client.teams.createTeam("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateTeamRequest(name = "example"))
}
```

### `createTeamMembership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateTeamMembershipRequest

suspend fun call(client: Client) {
    client.teams.createTeamMembership("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", CreateTeamMembershipRequest(userId = "user_01KWH3B72K7M7F0N9WD3P2E4YM"))
}
```

### `deactivateTeam`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.teams.deactivateTeam("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1")
}
```

### `deleteTeamMembership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.teams.deleteTeamMembership("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getTeam`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.teams.getTeam("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1")
}
```

### `queryTeams`

`POST /projects/{project_id}/teams/query`

Query teams

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryTeamsRequest

suspend fun call(client: Client) {
    client.teams.queryTeams("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryTeamsRequest())
}
```

### `updateTeam`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.UpdateTeamRequest

suspend fun call(client: Client) {
    client.teams.updateTeam("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", UpdateTeamRequest())
}
```

## `client.users`

### `completeMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CompleteMyPasskeyRegistrationRequest

suspend fun call(client: Client, completeMyPasskeyRegistrationRequest: CompleteMyPasskeyRegistrationRequest) {
    client.users.completeMyPasskeyRegistration("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest)
}
```

### `completeUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.FinishUserPasskeyRegistrationRequest

suspend fun call(client: Client, finishUserPasskeyRegistrationRequest: FinishUserPasskeyRegistrationRequest) {
    client.users.completeUserPasskeyRegistration("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest)
}
```

### `createMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.api.options.CreateMyPasskeyRegistrationOptions
import com.zitadel.client.model.CreateMyPasskeyRegistrationRequest
import java.net.URI

suspend fun call(client: Client) {
    client.users.createMyPasskeyRegistration("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateMyPasskeyRegistrationRequest(authAttemptId = "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), options = CreateMyPasskeyRegistrationOptions(origin = URI.create("https://www.acme.com")))
}
```

### `createMyPersonalAccessToken`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreatePersonalAccessTokenRequest
import java.time.OffsetDateTime

suspend fun call(client: Client) {
    client.users.createMyPersonalAccessToken(CreatePersonalAccessTokenRequest(name = "Deploy from CI", scopes = setOf("example"), expiresAt = OffsetDateTime.parse("2027-03-02T10:00Z")))
}
```

### `createUser`

`POST /projects/{project_id}/users`

Create a user

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.CreateUserRequest

suspend fun call(client: Client, createUserRequest: CreateUserRequest) {
    client.users.createUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createUserRequest)
}
```

### `createUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.BeginUserPasskeyRegistrationRequest
import java.net.URI

suspend fun call(client: Client) {
    client.users.createUserPasskeyRegistration("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", BeginUserPasskeyRegistrationRequest(rpId = "example.com", rpOrigins = listOf(URI.create("https://example.com"))))
}
```

### `deleteMyIdentityLink`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.deleteMyIdentityLink("connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `deleteMyPasskey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.deleteMyPasskey("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `deleteUser`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.deleteUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deleteUserPasskey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.deleteUserPasskey("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD")
}
```

### `getMyPasswordState`

`GET /projects/{project_id}/users/me/password`

Get my password state

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.getMyPasswordState("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getMyUser`

`GET /projects/{project_id}/users/me`

Get my user information

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.getMyUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getMyUserSchema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.getMyUserSchema("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getUser`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.getUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getUserPasswordState`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.getUserPasswordState("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listMyConsents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listMyConsents("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listMyIdentityLinks`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listMyIdentityLinks("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listMyPasskeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listMyPasskeys("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listMyPersonalAccessTokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listMyPersonalAccessTokens()
}
```

### `listMySessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listMySessions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listMyTeams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listMyTeams("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listUserIdentityLinks`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listUserIdentityLinks("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listUserPasskeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listUserPasskeys("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listUserTeams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.listUserTeams("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `queryUsers`

`POST /projects/{project_id}/users/query`

Query users

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.QueryUsersRequest

suspend fun call(client: Client) {
    client.users.queryUsers("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryUsersRequest())
}
```

### `revokeMyConsent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.revokeMyConsent("consent_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `revokeMyConsents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.revokeMyConsents("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `revokeMyPersonalAccessToken`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.revokeMyPersonalAccessToken("tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E")
}
```

### `revokeUserConsents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.users.revokeUserConsents("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `setUserPassword`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.SetUserPasswordRequest

suspend fun call(client: Client) {
    client.users.setUserPassword("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", SetUserPasswordRequest(password = "example"))
}
```

### `updateMyPasskey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.UpdateMyPasskeyRequest

suspend fun call(client: Client) {
    client.users.updateMyPasskey("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", UpdateMyPasskeyRequest(name = "Work laptop"))
}
```

### `updateMyUser`

`PATCH /projects/{project_id}/users/me`

Update my user information

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.PatchMyUserRequest

suspend fun call(client: Client, patchMyUserRequest: PatchMyUserRequest) {
    client.users.updateMyUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", patchMyUserRequest)
}
```

### `updateUser`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.PatchUserRequest

suspend fun call(client: Client) {
    client.users.updateUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", PatchUserRequest())
}
```

## `client.variables`

### `deleteVariable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.variables.deleteVariable("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "GITHUB_CLIENT_ID")
}
```

### `getVariable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.variables.getVariable("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "GITHUB_CLIENT_ID")
}
```

### `listVariables`

`GET /projects/{project_id}/variables`

List a project's variables

```kotlin file
import com.zitadel.client.Client

suspend fun call(client: Client) {
    client.variables.listVariables("proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `setVariables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.model.VariableInput
import kotlin.collections.Map

suspend fun call(client: Client, requestBody: Map<String, VariableInput>) {
    client.variables.setVariables("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", requestBody)
}
```
