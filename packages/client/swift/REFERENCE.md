# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `getApplication`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.applications.getApplication(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", applicationId: "app_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getApplicationRevision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.applications.getApplicationRevision(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", revisionId: "apprev_01KWH3B72K7M7F0N9WD3P2E4YN")
}
```

### `publishApplication`

`POST /projects/{project_id}/applications`

Publish an application

```swift file
import ZitadelClient

func call(client: Client, createApplicationRequest: CreateApplicationRequest) async throws {
    _ = try await client.applications.publishApplication(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createApplicationRequest: createApplicationRequest)
}
```

### `queryApplications`

`POST /projects/{project_id}/applications/query`

Query applications

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.applications.queryApplications(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", queryApplicationsRequest: QueryApplicationsRequest())
}
```

### `rotateApplicationClientSecret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.applications.rotateApplicationClientSecret(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", applicationId: "app_01KWH3B72K7M7F0N9WD3P2E4YM", rotateClientSecretRequest: RotateClientSecretRequest(client: "web", previousSecrets: RotateClientSecretRequestPreviousSecretsEnum.keepOneDay))
}
```

## `client.authenticationAttempts`

### `createAuthAttempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.authenticationAttempts.createAuthAttempt(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createAuthAttemptRequest: CreateAuthAttemptRequest())
}
```

### `createAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.authenticationAttempts.createAuthAttemptChallenge(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", issueChallengeRequest: IssueChallengeRequest(method: ChallengeMethod.password))
}
```

### `createAuthAttemptHandoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.authenticationAttempts.createAuthAttemptHandoff(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `getAuthAttempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.authenticationAttempts.getAuthAttempt(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `verifyAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```swift file
import ZitadelClient

func call(client: Client, verifyChallengeRequest: VerifyChallengeRequest) async throws {
    _ = try await client.authenticationAttempts.verifyAuthAttemptChallenge(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", challengeId: "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest: verifyChallengeRequest)
}
```

## `client.branding`

### `getBranding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.branding.getBranding(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", brandingId: "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listBranding`

`GET /projects/{project_id}/branding`

List branding revisions

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.branding.listBranding(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `publishBranding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.branding.publishBranding(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", branding: Branding())
}
```

## `client.connections`

### `getConnection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.connections.getConnection(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", connectionId: "conn_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getConnectionRevision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.connections.getConnectionRevision(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", revisionId: "connrev_01KWH3B72K7M7F0N9WD3P2E4YN")
}
```

### `listConnectionRevisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.connections.listConnectionRevisions(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", connectionId: "conn_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `publishConnection`

`POST /projects/{project_id}/connections`

Publish a connection

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.connections.publishConnection(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishConnectionRequest: PublishConnectionRequest(connection: Connection(slug: "google", displayName: "example")))
}
```

### `queryConnections`

`POST /projects/{project_id}/connections/query`

Query connections

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.connections.queryConnections(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", queryConnectionsRequest: QueryConnectionsRequest())
}
```

## `client.delegations`

### `getDelegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.delegations.getDelegation(delegationId: "dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `queryDelegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.delegations.queryDelegations(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", queryDelegationsRequest: QueryDelegationsRequest())
}
```

### `revokeDelegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.delegations.revokeDelegation(delegationId: "dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

## `client.deployments`

### `createDeployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```swift file
import ZitadelClient

func call(client: Client, createDeploymentRequest: CreateDeploymentRequest) async throws {
    _ = try await client.deployments.createDeployment(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createDeploymentRequest: createDeploymentRequest)
}
```

### `getDeployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.deployments.getDeployment(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", deploymentId: "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `listDeploymentVariables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.deployments.listDeploymentVariables(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", deploymentId: "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `listDeployments`

`GET /projects/{project_id}/deployments`

List deployments

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.deployments.listDeployments(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `rollbackDeployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.deployments.rollbackDeployment(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", deploymentId: "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

## `client.events`

### `getEvent`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.events.getEvent(eventId: "evt_01HZYABCDEFGHJKMNPQRSTVWXY", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listEvents`

`GET /projects/{project_id}/events`

List events

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.events.listEvents(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

## `client.flowDefinitions`

### `getFlowDefinition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.flowDefinitions.getFlowDefinition(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", flowDefinitionId: "flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6")
}
```

### `listFlowDefinitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.flowDefinitions.listFlowDefinitions(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `publishFlowDefinition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.flowDefinitions.publishFlowDefinition(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createFlowDefinitionRequest: CreateFlowDefinitionRequest(flowDefinition: FlowDefinition(name: "standard-login", userSchema: "human-user", purposes: ["key": "example"], steps: [FlowDefinitionStep(name: "login")])))
}
```

## `client.flows`

### `createFlow`

`POST /projects/{project_id}/flows`

Start a flow

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.flows.createFlow(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createFlowRequest: CreateFlowRequest(purpose: CreateFlowRequestPurposeEnum.login))
}
```

### `getFlowStep`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.flows.getFlowStep(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", flowId: "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7")
}
```

### `submitFlowStep`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.flows.submitFlowStep(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", flowId: "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", flowSubmitRequest: FlowSubmitRequest(action: "example"))
}
```

## `client.invitations`

### `acceptInvitation`

`POST /platform/invitations/accept`

Accept an invitation

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.invitations.acceptInvitation(invitationTokenRequest: InvitationTokenRequest(token: "example"))
}
```

### `cancelInvitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.invitations.cancelInvitation(invitationId: "inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `createInvitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```swift file
import ZitadelClient

func call(client: Client, createInvitationRequest: CreateInvitationRequest) async throws {
    _ = try await client.invitations.createInvitation(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createInvitationRequest: createInvitationRequest)
}
```

### `getInvitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.invitations.getInvitation(invitationId: "inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listInvitations`

`GET /projects/{project_id}/invitations`

List invitations

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.invitations.listInvitations(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `lookupInvitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.invitations.lookupInvitation(invitationTokenRequest: InvitationTokenRequest(token: "example"))
}
```

### `rejectInvitation`

`POST /platform/invitations/reject`

Reject an invitation

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.invitations.rejectInvitation(invitationTokenRequest: InvitationTokenRequest(token: "example"))
}
```

## `client.oAuthSettings`

### `getOAuthSettings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.oAuthSettings.getOAuthSettings(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", oauthSettingsId: "oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM")
}
```

## `client.platform`

### `addPlatformOrigin`

`POST /platform/origins`

Add an origin pattern on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.addPlatformOrigin(projectOrigin: ProjectOrigin(pattern: "example", kind: ProjectOriginKindEnum.primary))
}
```

### `buildPlatformRelease`

`POST /platform/releases/build`

Build a release from files on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.buildPlatformRelease(buildReleaseRequest: BuildReleaseRequest(bundle: ConfigurationBundle()))
}
```

### `createPlatformAdmin`

`POST /platform/admins`

Make a user a platform admin

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.createPlatformAdmin(createPlatformAdminRequest: CreatePlatformAdminRequest(userId: "user_01JQ8B4M6V5H2T9X0K3N7R1C4D"))
}
```

### `createPlatformAuthAttempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.createPlatformAuthAttempt(createAuthAttemptRequest: CreateAuthAttemptRequest())
}
```

### `createPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.createPlatformAuthAttemptChallenge(attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", issueChallengeRequest: IssueChallengeRequest(method: ChallengeMethod.password))
}
```

### `createPlatformAuthAttemptHandoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.createPlatformAuthAttemptHandoff(attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `createPlatformDeployment`

`POST /platform/deployments`

Create a deployment on the platform

```swift file
import ZitadelClient

func call(client: Client, createDeploymentRequest: CreateDeploymentRequest) async throws {
    _ = try await client.platform.createPlatformDeployment(createDeploymentRequest: createDeploymentRequest)
}
```

### `createPlatformFlow`

`POST /platform/flows`

Start a flow on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.createPlatformFlow(createFlowRequest: CreateFlowRequest(purpose: CreateFlowRequestPurposeEnum.login))
}
```

### `createPlatformRelease`

`POST /platform/releases`

Create a release on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.createPlatformRelease(createReleaseRequest: CreateReleaseRequest(pointers: [CreateReleasePointer(kind: ReleasePointerKind.schema, revisionId: "https://example.com/schemas/default-human-user.json")]))
}
```

### `deletePlatformAdmin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platform.deletePlatformAdmin(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deletePlatformVariable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platform.deletePlatformVariable(variableName: "GITHUB_CLIENT_ID")
}
```

### `evaluatePlatformPolicy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```swift file
import ZitadelClient

func call(client: Client, evaluatePolicyRequest: EvaluatePolicyRequest) async throws {
    _ = try await client.platform.evaluatePlatformPolicy(evaluatePolicyRequest: evaluatePolicyRequest)
}
```

### `getPlatform`

`GET /platform`

Get the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatform()
}
```

### `getPlatformApplication`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformApplication(applicationId: "app_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getPlatformApplicationRevision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformApplicationRevision(revisionId: "apprev_01KWH3B72K7M7F0N9WD3P2E4YN")
}
```

### `getPlatformAuthAttempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformAuthAttempt(attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `getPlatformBranding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformBranding(brandingId: "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getPlatformConnection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformConnection(connectionId: "conn_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getPlatformConnectionRevision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformConnectionRevision(revisionId: "connrev_01KWH3B72K7M7F0N9WD3P2E4YN")
}
```

### `getPlatformDelegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformDelegation(delegationId: "dlg_01KWH9D4R2V7F0N9WD3P2E4YM8")
}
```

### `getPlatformDeployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformDeployment(deploymentId: "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `getPlatformEvent`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformEvent(eventId: "evt_01HZYABCDEFGHJKMNPQRSTVWXY")
}
```

### `getPlatformFlowDefinition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformFlowDefinition(flowDefinitionId: "flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6")
}
```

### `getPlatformFlowStep`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformFlowStep(flowId: "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7")
}
```

### `getPlatformOAuthSettings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformOAuthSettings(oauthSettingsId: "oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM")
}
```

### `getPlatformPolicy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformPolicy(policyId: "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5")
}
```

### `getPlatformPolicyRevision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformPolicyRevision(revisionId: "polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6")
}
```

### `getPlatformRelease`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformRelease(releaseId: "rel_01KX3RG8A7F0N9WD3P2E4YM5C1")
}
```

### `getPlatformSchema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformSchema(schemaId: "sch_01KWHF2XY6RN7F0N9WD3P2E4YM")
}
```

### `getPlatformVariable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.getPlatformVariable(variableName: "GITHUB_CLIENT_ID")
}
```

### `listPlatformAdmins`

`GET /platform/admins`

List the platform admins

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformAdmins()
}
```

### `listPlatformBranding`

`GET /platform/branding`

List branding revisions on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformBranding()
}
```

### `listPlatformConnectionRevisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformConnectionRevisions(connectionId: "conn_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listPlatformDeploymentVariables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformDeploymentVariables(deploymentId: "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `listPlatformDeployments`

`GET /platform/deployments`

List deployments on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformDeployments()
}
```

### `listPlatformEvents`

`GET /platform/events`

List events on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformEvents()
}
```

### `listPlatformFlowDefinitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformFlowDefinitions()
}
```

### `listPlatformPolicies`

`GET /platform/policies`

List policies on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformPolicies()
}
```

### `listPlatformPolicyRevisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformPolicyRevisions(policyId: "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5")
}
```

### `listPlatformPreviews`

`GET /platform/previews`

List a project's previews on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformPreviews()
}
```

### `listPlatformReleases`

`GET /platform/releases`

List releases on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformReleases()
}
```

### `listPlatformSchemas`

`GET /platform/schemas`

List schemas on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformSchemas()
}
```

### `listPlatformVariables`

`GET /platform/variables`

List a project's variables on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.listPlatformVariables()
}
```

### `publishPlatformApplication`

`POST /platform/applications`

Publish an application on the platform

```swift file
import ZitadelClient

func call(client: Client, createApplicationRequest: CreateApplicationRequest) async throws {
    _ = try await client.platform.publishPlatformApplication(createApplicationRequest: createApplicationRequest)
}
```

### `publishPlatformBranding`

`POST /platform/branding`

Publish a branding revision on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.publishPlatformBranding(branding: Branding())
}
```

### `publishPlatformConnection`

`POST /platform/connections`

Publish a connection on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.publishPlatformConnection(publishConnectionRequest: PublishConnectionRequest(connection: Connection(slug: "google", displayName: "example")))
}
```

### `publishPlatformFlowDefinition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.publishPlatformFlowDefinition(createFlowDefinitionRequest: CreateFlowDefinitionRequest(flowDefinition: FlowDefinition(name: "standard-login", userSchema: "human-user", purposes: ["key": "example"], steps: [FlowDefinitionStep(name: "login")])))
}
```

### `publishPlatformPolicy`

`POST /platform/policies`

Publish a policy on the platform

```swift file
import ZitadelClient

func call(client: Client, publishPolicyRequest: PublishPolicyRequest) async throws {
    _ = try await client.platform.publishPlatformPolicy(publishPolicyRequest: publishPolicyRequest)
}
```

### `publishPlatformSchema`

`POST /platform/schemas`

Publish a schema on the platform

```swift file
import ZitadelClient

func call(client: Client, publishSchemaRequest: PublishSchemaRequest) async throws {
    _ = try await client.platform.publishPlatformSchema(publishSchemaRequest: publishSchemaRequest)
}
```

### `queryPlatformApplications`

`POST /platform/applications/query`

Query applications on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.queryPlatformApplications(queryApplicationsRequest: QueryApplicationsRequest())
}
```

### `queryPlatformConnections`

`POST /platform/connections/query`

Query connections on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.queryPlatformConnections(queryConnectionsRequest: QueryConnectionsRequest())
}
```

### `queryPlatformDelegations`

`POST /platform/delegations/query`

Query delegations on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.queryPlatformDelegations(queryDelegationsRequest: QueryDelegationsRequest())
}
```

### `removePlatformOrigin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platform.removePlatformOrigin(removeProjectOriginRequest: RemoveProjectOriginRequest(pattern: "https://app.example.com"))
}
```

### `removePlatformPreview`

`POST /platform/previews/remove`

Remove a preview on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platform.removePlatformPreview(removePreviewRequest: RemovePreviewRequest(origin: "https://app.acme.com"))
}
```

### `revokePlatformDelegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.revokePlatformDelegation(delegationId: "dlg_01KWH9D4R2V7F0N9WD3P2E4YM8")
}
```

### `revokePlatformRelease`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.revokePlatformRelease(releaseId: "rel_01KX3RG8A7F0N9WD3P2E4YM5C1")
}
```

### `rollbackPlatformDeployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.rollbackPlatformDeployment(deploymentId: "dep_01KX4SB9C8E1F0N9WD3P2E4YM5")
}
```

### `rotatePlatformApplicationClientSecret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.rotatePlatformApplicationClientSecret(applicationId: "app_01KWH3B72K7M7F0N9WD3P2E4YM", rotateClientSecretRequest: RotateClientSecretRequest(client: "web", previousSecrets: RotateClientSecretRequestPreviousSecretsEnum.keepOneDay))
}
```

### `setPlatformVariables`

`PATCH /platform/variables`

Set a project's variables on the platform

```swift file
import ZitadelClient

func call(client: Client, requestBody: [String: VariableInput]) async throws {
    _ = try await client.platform.setPlatformVariables(requestBody: requestBody)
}
```

### `submitPlatformFlowStep`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.submitPlatformFlowStep(flowId: "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", flowSubmitRequest: FlowSubmitRequest(action: "example"))
}
```

### `updatePlatform`

`PATCH /platform`

Update the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platform.updatePlatform(patchProjectRequest: PatchProjectRequest())
}
```

### `verifyPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```swift file
import ZitadelClient

func call(client: Client, verifyChallengeRequest: VerifyChallengeRequest) async throws {
    _ = try await client.platform.verifyPlatformAuthAttemptChallenge(attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", challengeId: "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest: verifyChallengeRequest)
}
```

## `client.platformAccounts`

### `completeMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```swift file
import ZitadelClient

func call(client: Client, completeMyPasskeyRegistrationRequest: CompleteMyPasskeyRegistrationRequest) async throws {
    _ = try await client.platformAccounts.completeMyPlatformPasskeyRegistration(registrationId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest: completeMyPasskeyRegistrationRequest)
}
```

### `completePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```swift file
import ZitadelClient

func call(client: Client, finishUserPasskeyRegistrationRequest: FinishUserPasskeyRegistrationRequest) async throws {
    _ = try await client.platformAccounts.completePlatformUserPasskeyRegistration(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", registrationId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest: finishUserPasskeyRegistrationRequest)
}
```

### `createMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.createMyPlatformPasskeyRegistration(createMyPasskeyRegistrationRequest: CreateMyPasskeyRegistrationRequest(authAttemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), options: CreateMyPlatformPasskeyRegistrationOptions(origin: "https://www.acme.com"))
}
```

### `createPlatformSession`

`POST /platform/sessions`

Create an anonymous session on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.createPlatformSession(createSessionRequest: CreateSessionRequest())
}
```

### `createPlatformTeam`

`POST /platform/teams`

Create a team on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.createPlatformTeam(createTeamRequest: CreateTeamRequest(name: "example"))
}
```

### `createPlatformTeamMembership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.createPlatformTeamMembership(teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", createTeamMembershipRequest: CreateTeamMembershipRequest(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM"))
}
```

### `createPlatformUser`

`POST /platform/users`

Create a user on the platform

```swift file
import ZitadelClient

func call(client: Client, createUserRequest: CreateUserRequest) async throws {
    _ = try await client.platformAccounts.createPlatformUser(createUserRequest: createUserRequest)
}
```

### `createPlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.createPlatformUserPasskeyRegistration(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", beginUserPasskeyRegistrationRequest: BeginUserPasskeyRegistrationRequest(rpId: "example.com", rpOrigins: ["https://example.com"]))
}
```

### `deactivatePlatformTeam`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.deactivatePlatformTeam(teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1")
}
```

### `deleteMyPlatformIdentityLink`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.deleteMyPlatformIdentityLink(identityLinkId: "connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD")
}
```

### `deleteMyPlatformPasskey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.deleteMyPlatformPasskey(passkeyId: "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD")
}
```

### `deletePlatformTeamMembership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.deletePlatformTeamMembership(teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deletePlatformTeamRole`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.deletePlatformTeamRole(teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deletePlatformUser`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.deletePlatformUser(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deletePlatformUserPasskey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.deletePlatformUserPasskey(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", passkeyId: "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD")
}
```

### `exchangePlatformHandoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.exchangePlatformHandoff(exchangeRequest: ExchangeRequest(handoffToken: "handoff_abc123def456xyz"))
}
```

### `getMyPlatformPasswordState`

`GET /platform/users/me/password`

Get my password state on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getMyPlatformPasswordState()
}
```

### `getMyPlatformSession`

`GET /platform/sessions/me`

Get my session on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getMyPlatformSession()
}
```

### `getMyPlatformSessionCsrfToken`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getMyPlatformSessionCsrfToken()
}
```

### `getMyPlatformUser`

`GET /platform/users/me`

Get my user information on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getMyPlatformUser()
}
```

### `getMyPlatformUserSchema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getMyPlatformUserSchema()
}
```

### `getPlatformSession`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getPlatformSession(sessionId: "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `getPlatformTeam`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getPlatformTeam(teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1")
}
```

### `getPlatformTeamRole`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getPlatformTeamRole(teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getPlatformUser`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getPlatformUser(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getPlatformUserPasswordState`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.getPlatformUserPasswordState(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listMyPlatformConsents`

`GET /platform/users/me/consents`

List my consents on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.listMyPlatformConsents()
}
```

### `listMyPlatformIdentityLinks`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.listMyPlatformIdentityLinks()
}
```

### `listMyPlatformPasskeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.listMyPlatformPasskeys()
}
```

### `listMyPlatformSessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.listMyPlatformSessions()
}
```

### `listMyPlatformTeams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.listMyPlatformTeams()
}
```

### `listPlatformUserIdentityLinks`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.listPlatformUserIdentityLinks(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listPlatformUserPasskeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.listPlatformUserPasskeys(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listPlatformUserTeams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.listPlatformUserTeams(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `queryPlatformSessions`

`POST /platform/sessions/query`

Query sessions on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.queryPlatformSessions(querySessionsRequest: QuerySessionsRequest())
}
```

### `queryPlatformTeams`

`POST /platform/teams/query`

Query teams on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.queryPlatformTeams(queryTeamsRequest: QueryTeamsRequest())
}
```

### `queryPlatformUsers`

`POST /platform/users/query`

Query users on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.queryPlatformUsers(queryUsersRequest: QueryUsersRequest())
}
```

### `revokeMyPlatformConsent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.revokeMyPlatformConsent(consentId: "consent_01JD3B7K2M9P4R6T8V0X2Z4C6E")
}
```

### `revokeMyPlatformConsents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.revokeMyPlatformConsents()
}
```

### `revokeMyPlatformSession`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.revokeMyPlatformSession()
}
```

### `revokePlatformSession`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.revokePlatformSession(sessionId: "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `revokePlatformUserConsents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.revokePlatformUserConsents(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `setPlatformTeamRole`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.setPlatformTeamRole(teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", setTeamRoleRequest: SetTeamRoleRequest(role: TeamRoleName.admin))
}
```

### `setPlatformUserPassword`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.platformAccounts.setPlatformUserPassword(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", setUserPasswordRequest: SetUserPasswordRequest(password: "example"))
}
```

### `updateMyPlatformPasskey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.updateMyPlatformPasskey(passkeyId: "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", updateMyPasskeyRequest: UpdateMyPasskeyRequest(name: "Work laptop"))
}
```

### `updateMyPlatformUser`

`PATCH /platform/users/me`

Update my user information on the platform

```swift file
import ZitadelClient

func call(client: Client, patchMyUserRequest: PatchMyUserRequest) async throws {
    _ = try await client.platformAccounts.updateMyPlatformUser(patchMyUserRequest: patchMyUserRequest)
}
```

### `updatePlatformTeam`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.updatePlatformTeam(teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", updateTeamRequest: UpdateTeamRequest())
}
```

### `updatePlatformUser`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.platformAccounts.updatePlatformUser(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", patchUserRequest: PatchUserRequest())
}
```

## `client.policies`

### `evaluatePolicy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```swift file
import ZitadelClient

func call(client: Client, evaluatePolicyRequest: EvaluatePolicyRequest) async throws {
    _ = try await client.policies.evaluatePolicy(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", evaluatePolicyRequest: evaluatePolicyRequest)
}
```

### `getPolicy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.policies.getPolicy(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", policyId: "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5")
}
```

### `getPolicyRevision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.policies.getPolicyRevision(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", revisionId: "polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6")
}
```

### `listPolicies`

`GET /projects/{project_id}/policies`

List policies

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.policies.listPolicies(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listPolicyRevisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.policies.listPolicyRevisions(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", policyId: "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5")
}
```

### `publishPolicy`

`POST /projects/{project_id}/policies`

Publish a policy

```swift file
import ZitadelClient

func call(client: Client, publishPolicyRequest: PublishPolicyRequest) async throws {
    _ = try await client.policies.publishPolicy(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishPolicyRequest: publishPolicyRequest)
}
```

## `client.previews`

### `listProjectPreviews`

`GET /projects/{project_id}/previews`

List a project's previews

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.previews.listProjectPreviews(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `removeProjectPreview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.previews.removeProjectPreview(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", removePreviewRequest: RemovePreviewRequest(origin: "https://app.acme.com"))
}
```

## `client.projects`

### `addProjectOrigin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.addProjectOrigin(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", projectOrigin: ProjectOrigin(pattern: "example", kind: ProjectOriginKindEnum.primary))
}
```

### `completeProjectClaim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.completeProjectClaim(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", completeClaimRequest: CompleteClaimRequest(challengeId: "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"))
}
```

### `createProject`

`POST /projects`

Create a project

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.createProject(createProjectRequest: CreateProjectRequest(name: "example"))
}
```

### `createProjectClaim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.createProjectClaim(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getProject`

`GET /projects/{project_id}`

Get a project by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.getProject(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getProjectClaimStatus`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.getProjectClaimStatus(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", options: GetProjectClaimStatusOptions(challengeId: "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"))
}
```

### `getProjectClaimWindow`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.getProjectClaimWindow(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", options: GetProjectClaimWindowOptions(challengeId: "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"))
}
```

### `listMyProjects`

`GET /platform/users/me/projects`

List the projects I can act on

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.listMyProjects()
}
```

### `listProjectMembers`

`GET /projects/{project_id}/members`

List the members of a project

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.listProjectMembers(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `queryProjects`

`POST /projects/query`

Query projects

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.queryProjects(queryProjectsRequest: QueryProjectsRequest())
}
```

### `removeProjectOrigin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.projects.removeProjectOrigin(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", removeProjectOriginRequest: RemoveProjectOriginRequest(pattern: "https://app.example.com"))
}
```

### `updateProject`

`PATCH /projects/{project_id}`

Update a project

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.projects.updateProject(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", patchProjectRequest: PatchProjectRequest())
}
```

## `client.releases`

### `buildRelease`

`POST /projects/{project_id}/releases/build`

Build a release from files

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.releases.buildRelease(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", buildReleaseRequest: BuildReleaseRequest(bundle: ConfigurationBundle()))
}
```

### `createRelease`

`POST /projects/{project_id}/releases`

Create a release

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.releases.createRelease(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createReleaseRequest: CreateReleaseRequest(pointers: [CreateReleasePointer(kind: ReleasePointerKind.schema, revisionId: "https://example.com/schemas/default-human-user.json")]))
}
```

### `getRelease`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.releases.getRelease(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", releaseId: "rel_01KX3RG8A7F0N9WD3P2E4YM5C1")
}
```

### `listReleases`

`GET /projects/{project_id}/releases`

List releases

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.releases.listReleases(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `revokeRelease`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.releases.revokeRelease(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", releaseId: "rel_01KX3RG8A7F0N9WD3P2E4YM5C1")
}
```

## `client.roleAssignments`

### `createRoleAssignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.roleAssignments.createRoleAssignment(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createRoleAssignmentRequest: CreateRoleAssignmentRequest(role: CreateRoleAssignmentRequestRoleEnum.viewer))
}
```

### `deleteRoleAssignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.roleAssignments.deleteRoleAssignment(roleAssignmentId: "asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getRoleAssignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.roleAssignments.getRoleAssignment(roleAssignmentId: "asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `queryRoleAssignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.roleAssignments.queryRoleAssignments(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", queryRoleAssignmentsRequest: QueryRoleAssignmentsRequest())
}
```

## `client.schemas`

### `getSchema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.schemas.getSchema(schemaId: "sch_01KWHF2XY6RN7F0N9WD3P2E4YM", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listSchemas`

`GET /projects/{project_id}/schemas`

List schemas

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.schemas.listSchemas(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `publishSchema`

`POST /projects/{project_id}/schemas`

Publish a schema

```swift file
import ZitadelClient

func call(client: Client, publishSchemaRequest: PublishSchemaRequest) async throws {
    _ = try await client.schemas.publishSchema(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishSchemaRequest: publishSchemaRequest)
}
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.search.search(searchRequest: SearchRequest(query: "ann@example.com", types: [SearchResultType.user]))
}
```

## `client.sessions`

### `createSession`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.sessions.createSession(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createSessionRequest: CreateSessionRequest())
}
```

### `exchangeHandoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.sessions.exchangeHandoff(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", exchangeRequest: ExchangeRequest(handoffToken: "handoff_abc123def456xyz"))
}
```

### `getMySession`

`GET /projects/{project_id}/sessions/me`

Get my session

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.sessions.getMySession(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getMySessionCsrfToken`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.sessions.getMySessionCsrfToken(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getSession`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.sessions.getSession(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", sessionId: "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

### `querySessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.sessions.querySessions(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", querySessionsRequest: QuerySessionsRequest())
}
```

### `revokeMySession`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.sessions.revokeMySession(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `revokeSession`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.sessions.revokeSession(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", sessionId: "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")
}
```

## `client.signIn`

### `createSignIn`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.signIn.createSignIn(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createSignInRequest: CreateSignInRequest(origin: "https://shop.example.com"))
}
```

### `createSignUp`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.signIn.createSignUp(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createSignUpRequest: CreateSignUpRequest(origin: "https://shop.example.com"))
}
```

### `verifySignIn`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.signIn.verifySignIn(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", attemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifySignInRequest: VerifySignInRequest(origin: "https://shop.example.com"))
}
```

## `client.system`

### `getLive`

`GET /livez`

Check the server's liveness

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.system.getLive()
}
```

### `getReady`

`GET /readyz`

Check the server's readiness

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.system.getReady()
}
```

## `client.teams`

### `createTeam`

`POST /projects/{project_id}/teams`

Create a team

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.teams.createTeam(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createTeamRequest: CreateTeamRequest(name: "example"))
}
```

### `createTeamMembership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.teams.createTeamMembership(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", createTeamMembershipRequest: CreateTeamMembershipRequest(userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM"))
}
```

### `deactivateTeam`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.teams.deactivateTeam(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1")
}
```

### `deleteTeamMembership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.teams.deleteTeamMembership(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getTeam`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.teams.getTeam(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1")
}
```

### `queryTeams`

`POST /projects/{project_id}/teams/query`

Query teams

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.teams.queryTeams(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", queryTeamsRequest: QueryTeamsRequest())
}
```

### `updateTeam`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.teams.updateTeam(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", teamId: "team_01KZZY8PX8K8ATNVDSMRCZY4N1", updateTeamRequest: UpdateTeamRequest())
}
```

## `client.users`

### `completeMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```swift file
import ZitadelClient

func call(client: Client, completeMyPasskeyRegistrationRequest: CompleteMyPasskeyRegistrationRequest) async throws {
    _ = try await client.users.completeMyPasskeyRegistration(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", registrationId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest: completeMyPasskeyRegistrationRequest)
}
```

### `completeUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```swift file
import ZitadelClient

func call(client: Client, finishUserPasskeyRegistrationRequest: FinishUserPasskeyRegistrationRequest) async throws {
    _ = try await client.users.completeUserPasskeyRegistration(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", registrationId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest: finishUserPasskeyRegistrationRequest)
}
```

### `createMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.createMyPasskeyRegistration(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createMyPasskeyRegistrationRequest: CreateMyPasskeyRegistrationRequest(authAttemptId: "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), options: CreateMyPasskeyRegistrationOptions(origin: "https://www.acme.com"))
}
```

### `createMyPersonalAccessToken`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```swift file
import Foundation
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.createMyPersonalAccessToken(createPersonalAccessTokenRequest: CreatePersonalAccessTokenRequest(name: "Deploy from CI", scopes: ["example"], expiresAt: Date(timeIntervalSince1970: 1803981600)))
}
```

### `createUser`

`POST /projects/{project_id}/users`

Create a user

```swift file
import ZitadelClient

func call(client: Client, createUserRequest: CreateUserRequest) async throws {
    _ = try await client.users.createUser(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createUserRequest: createUserRequest)
}
```

### `createUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.createUserPasskeyRegistration(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", beginUserPasskeyRegistrationRequest: BeginUserPasskeyRegistrationRequest(rpId: "example.com", rpOrigins: ["https://example.com"]))
}
```

### `deleteMyIdentityLink`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.deleteMyIdentityLink(identityLinkId: "connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `deleteMyPasskey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.deleteMyPasskey(passkeyId: "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `deleteUser`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.deleteUser(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `deleteUserPasskey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.deleteUserPasskey(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", passkeyId: "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD")
}
```

### `getMyPasswordState`

`GET /projects/{project_id}/users/me/password`

Get my password state

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.getMyPasswordState(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getMyUser`

`GET /projects/{project_id}/users/me`

Get my user information

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.getMyUser(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getMyUserSchema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.getMyUserSchema(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `getUser`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.getUser(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `getUserPasswordState`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.getUserPasswordState(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listMyConsents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listMyConsents(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listMyIdentityLinks`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listMyIdentityLinks(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listMyPasskeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listMyPasskeys(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listMyPersonalAccessTokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listMyPersonalAccessTokens()
}
```

### `listMySessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listMySessions(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listMyTeams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listMyTeams(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `listUserIdentityLinks`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listUserIdentityLinks(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listUserPasskeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listUserPasskeys(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `listUserTeams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.listUserTeams(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `queryUsers`

`POST /projects/{project_id}/users/query`

Query users

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.queryUsers(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", queryUsersRequest: QueryUsersRequest())
}
```

### `revokeMyConsent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.revokeMyConsent(consentId: "consent_01JD3B7K2M9P4R6T8V0X2Z4C6E", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `revokeMyConsents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.revokeMyConsents(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `revokeMyPersonalAccessToken`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.revokeMyPersonalAccessToken(personalAccessTokenId: "tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E")
}
```

### `revokeUserConsents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.revokeUserConsents(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM")
}
```

### `setUserPassword`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.users.setUserPassword(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", setUserPasswordRequest: SetUserPasswordRequest(password: "example"))
}
```

### `updateMyPasskey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.updateMyPasskey(passkeyId: "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", updateMyPasskeyRequest: UpdateMyPasskeyRequest(name: "Work laptop"))
}
```

### `updateMyUser`

`PATCH /projects/{project_id}/users/me`

Update my user information

```swift file
import ZitadelClient

func call(client: Client, patchMyUserRequest: PatchMyUserRequest) async throws {
    _ = try await client.users.updateMyUser(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", patchMyUserRequest: patchMyUserRequest)
}
```

### `updateUser`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.users.updateUser(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", userId: "user_01KWH3B72K7M7F0N9WD3P2E4YM", patchUserRequest: PatchUserRequest())
}
```

## `client.variables`

### `deleteVariable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```swift file
import ZitadelClient

func call(client: Client) async throws {
    try await client.variables.deleteVariable(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", variableName: "GITHUB_CLIENT_ID")
}
```

### `getVariable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.variables.getVariable(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", variableName: "GITHUB_CLIENT_ID")
}
```

### `listVariables`

`GET /projects/{project_id}/variables`

List a project's variables

```swift file
import ZitadelClient

func call(client: Client) async throws {
    _ = try await client.variables.listVariables(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5")
}
```

### `setVariables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```swift file
import ZitadelClient

func call(client: Client, requestBody: [String: VariableInput]) async throws {
    _ = try await client.variables.setVariables(projectId: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", requestBody: requestBody)
}
```
