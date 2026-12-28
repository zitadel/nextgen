# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `getApplication`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.applications.getApplication('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getApplicationRevision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.applications.getApplicationRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'apprev_01KWH3B72K7M7F0N9WD3P2E4YN');
}
```

### `publishApplication`

`POST /projects/{project_id}/applications`

Publish an application

```typescript file
import { Client, CreateApplicationRequest } from 'zitadel-client';

async function call(client: Client, createApplicationRequest: CreateApplicationRequest): Promise<void> {
  await client.applications.publishApplication('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', createApplicationRequest);
}
```

### `queryApplications`

`POST /projects/{project_id}/applications/query`

Query applications

```typescript file
import { Client, QueryApplicationsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.applications.queryApplications('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryApplicationsRequest());
}
```

### `rotateApplicationClientSecret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```typescript file
import { Client, RotateClientSecretRequest, RotateClientSecretRequestPreviousSecretsEnum } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.applications.rotateApplicationClientSecret('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM', new RotateClientSecretRequest({ client: 'web', previous_secrets: RotateClientSecretRequestPreviousSecretsEnum.KeepOneDay }));
}
```

## `client.authenticationAttempts`

### `createAuthAttempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```typescript file
import { Client, CreateAuthAttemptRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.authenticationAttempts.createAuthAttempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateAuthAttemptRequest());
}
```

### `createAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```typescript file
import { Client, ChallengeMethod, IssueChallengeRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.authenticationAttempts.createAuthAttemptChallenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', new IssueChallengeRequest({ method: ChallengeMethod.Password }));
}
```

### `createAuthAttemptHandoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.authenticationAttempts.createAuthAttemptHandoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `getAuthAttempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.authenticationAttempts.getAuthAttempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `verifyAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```typescript file
import { Client, VerifyChallengeRequest } from 'zitadel-client';

async function call(client: Client, verifyChallengeRequest: VerifyChallengeRequest): Promise<void> {
  await client.authenticationAttempts.verifyAuthAttemptChallenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', verifyChallengeRequest);
}
```

## `client.branding`

### `getBranding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.branding.getBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'brnd_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listBranding`

`GET /projects/{project_id}/branding`

List branding revisions

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.branding.listBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `publishBranding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```typescript file
import { Client, Branding } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.branding.publishBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new Branding());
}
```

## `client.connections`

### `getConnection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.connections.getConnection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getConnectionRevision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.connections.getConnectionRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'connrev_01KWH3B72K7M7F0N9WD3P2E4YN');
}
```

### `listConnectionRevisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.connections.listConnectionRevisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `publishConnection`

`POST /projects/{project_id}/connections`

Publish a connection

```typescript file
import { Client, Connection, PublishConnectionRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.connections.publishConnection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new PublishConnectionRequest({ connection: new Connection({ slug: 'google', display_name: 'example' }) }));
}
```

### `queryConnections`

`POST /projects/{project_id}/connections/query`

Query connections

```typescript file
import { Client, QueryConnectionsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.connections.queryConnections('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryConnectionsRequest());
}
```

## `client.delegations`

### `getDelegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.delegations.getDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `queryDelegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```typescript file
import { Client, QueryDelegationsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.delegations.queryDelegations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryDelegationsRequest());
}
```

### `revokeDelegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.delegations.revokeDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

## `client.deployments`

### `createDeployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```typescript file
import { Client, CreateDeploymentRequest, DeploymentPrimaryTarget } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.deployments.createDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateDeploymentRequest({ targets: DeploymentPrimaryTarget.Primary }));
}
```

### `getDeployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.deployments.getDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `listDeploymentVariables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.deployments.listDeploymentVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `listDeployments`

`GET /projects/{project_id}/deployments`

List deployments

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.deployments.listDeployments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `rollbackDeployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.deployments.rollbackDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

## `client.events`

### `getEvent`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.events.getEvent('evt_01HZYABCDEFGHJKMNPQRSTVWXY', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listEvents`

`GET /projects/{project_id}/events`

List events

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.events.listEvents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

## `client.flowDefinitions`

### `getFlowDefinition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.flowDefinitions.getFlowDefinition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6');
}
```

### `listFlowDefinitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.flowDefinitions.listFlowDefinitions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `publishFlowDefinition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```typescript file
import { Client, CreateFlowDefinitionRequest, FlowDefinition, FlowDefinitionStep } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.flowDefinitions.publishFlowDefinition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateFlowDefinitionRequest({ flow_definition: new FlowDefinition({ name: 'standard-login', user_schema: 'human-user', purposes: { 'key': 'example' }, steps: [new FlowDefinitionStep({ name: 'login' })] }) }));
}
```

## `client.flows`

### `createFlow`

`POST /projects/{project_id}/flows`

Start a flow

```typescript file
import { Client, CreateFlowRequest, CreateFlowRequestPurposeEnum } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.flows.createFlow('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateFlowRequest({ purpose: CreateFlowRequestPurposeEnum.Login }));
}
```

### `getFlowStep`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.flows.getFlowStep('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7');
}
```

### `submitFlowStep`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```typescript file
import { Client, FlowSubmitRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.flows.submitFlowStep('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', new FlowSubmitRequest({ action: 'example' }));
}
```

## `client.invitations`

### `acceptInvitation`

`POST /platform/invitations/accept`

Accept an invitation

```typescript file
import { Client, InvitationTokenRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.invitations.acceptInvitation(new InvitationTokenRequest({ token: 'example' }));
}
```

### `cancelInvitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.invitations.cancelInvitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `createInvitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```typescript file
import { Client, CreateInvitationProjectMemberRequest, CreateInvitationProjectMemberRequestTypeEnum, CreateInvitationRequest, InvitationProjectMemberPayload, InvitationProjectMemberPayloadRoleEnum } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.invitations.createInvitation('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateInvitationRequest(new CreateInvitationProjectMemberRequest({ type: CreateInvitationProjectMemberRequestTypeEnum.ProjectMember, project_member: new InvitationProjectMemberPayload({ role: InvitationProjectMemberPayloadRoleEnum.Viewer }) })));
}
```

### `getInvitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.invitations.getInvitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listInvitations`

`GET /projects/{project_id}/invitations`

List invitations

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.invitations.listInvitations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `lookupInvitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```typescript file
import { Client, InvitationTokenRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.invitations.lookupInvitation(new InvitationTokenRequest({ token: 'example' }));
}
```

### `rejectInvitation`

`POST /platform/invitations/reject`

Reject an invitation

```typescript file
import { Client, InvitationTokenRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.invitations.rejectInvitation(new InvitationTokenRequest({ token: 'example' }));
}
```

## `client.oAuthSettings`

### `getOAuthSettings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.oAuthSettings.getOAuthSettings('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM');
}
```

## `client.platform`

### `addPlatformOrigin`

`POST /platform/origins`

Add an origin pattern on the platform

```typescript file
import { Client, ProjectOrigin, ProjectOriginKindEnum } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.addPlatformOrigin(new ProjectOrigin({ pattern: 'example', kind: ProjectOriginKindEnum.Primary }));
}
```

### `buildPlatformRelease`

`POST /platform/releases/build`

Build a release from files on the platform

```typescript file
import { Client, BuildReleaseRequest, ConfigurationBundle } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.buildPlatformRelease(new BuildReleaseRequest({ bundle: new ConfigurationBundle() }));
}
```

### `createPlatformAdmin`

`POST /platform/admins`

Make a user a platform admin

```typescript file
import { Client, CreatePlatformAdminRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.createPlatformAdmin(new CreatePlatformAdminRequest({ user_id: 'user_01JQ8B4M6V5H2T9X0K3N7R1C4D' }));
}
```

### `createPlatformAuthAttempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```typescript file
import { Client, CreateAuthAttemptRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.createPlatformAuthAttempt(new CreateAuthAttemptRequest());
}
```

### `createPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```typescript file
import { Client, ChallengeMethod, IssueChallengeRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.createPlatformAuthAttemptChallenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', new IssueChallengeRequest({ method: ChallengeMethod.Password }));
}
```

### `createPlatformAuthAttemptHandoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.createPlatformAuthAttemptHandoff('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `createPlatformDeployment`

`POST /platform/deployments`

Create a deployment on the platform

```typescript file
import { Client, CreateDeploymentRequest, DeploymentPrimaryTarget } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.createPlatformDeployment(new CreateDeploymentRequest({ targets: DeploymentPrimaryTarget.Primary }));
}
```

### `createPlatformFlow`

`POST /platform/flows`

Start a flow on the platform

```typescript file
import { Client, CreateFlowRequest, CreateFlowRequestPurposeEnum } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.createPlatformFlow(new CreateFlowRequest({ purpose: CreateFlowRequestPurposeEnum.Login }));
}
```

### `createPlatformRelease`

`POST /platform/releases`

Create a release on the platform

```typescript file
import { Client, CreateReleasePointer, CreateReleaseRequest, ReleasePointerKind } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.createPlatformRelease(new CreateReleaseRequest({ pointers: [new CreateReleasePointer({ kind: ReleasePointerKind.Schema, revision_id: 'https://example.com/schemas/default-human-user.json' })] }));
}
```

### `deletePlatformAdmin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.deletePlatformAdmin('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deletePlatformVariable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.deletePlatformVariable('GITHUB_CLIENT_ID');
}
```

### `evaluatePlatformPolicy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```typescript file
import { Client, ClientAdmissionPolicyName, ClientAdmitConfig, ClientAdmitEvaluateInput, ClientAdmitEvaluateRequest, EvaluatePolicyRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.evaluatePlatformPolicy(new EvaluatePolicyRequest(new ClientAdmitEvaluateRequest({ policy: ClientAdmissionPolicyName.ClientAdmission, config: new ClientAdmitConfig(), input: new ClientAdmitEvaluateInput({ client_id: 'example' }) })));
}
```

### `getPlatform`

`GET /platform`

Get the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatform();
}
```

### `getPlatformApplication`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformApplication('app_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getPlatformApplicationRevision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformApplicationRevision('apprev_01KWH3B72K7M7F0N9WD3P2E4YN');
}
```

### `getPlatformAuthAttempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformAuthAttempt('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `getPlatformBranding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformBranding('brnd_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getPlatformConnection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformConnection('conn_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getPlatformConnectionRevision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformConnectionRevision('connrev_01KWH3B72K7M7F0N9WD3P2E4YN');
}
```

### `getPlatformDelegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8');
}
```

### `getPlatformDeployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformDeployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `getPlatformEvent`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformEvent('evt_01HZYABCDEFGHJKMNPQRSTVWXY');
}
```

### `getPlatformFlowDefinition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformFlowDefinition('flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6');
}
```

### `getPlatformFlowStep`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformFlowStep('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7');
}
```

### `getPlatformOAuthSettings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformOAuthSettings('oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM');
}
```

### `getPlatformPolicy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformPolicy('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5');
}
```

### `getPlatformPolicyRevision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformPolicyRevision('polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6');
}
```

### `getPlatformRelease`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformRelease('rel_01KX3RG8A7F0N9WD3P2E4YM5C1');
}
```

### `getPlatformSchema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformSchema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM');
}
```

### `getPlatformVariable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.getPlatformVariable('GITHUB_CLIENT_ID');
}
```

### `listPlatformAdmins`

`GET /platform/admins`

List the platform admins

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformAdmins();
}
```

### `listPlatformBranding`

`GET /platform/branding`

List branding revisions on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformBranding();
}
```

### `listPlatformConnectionRevisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformConnectionRevisions('conn_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listPlatformDeploymentVariables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformDeploymentVariables('dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `listPlatformDeployments`

`GET /platform/deployments`

List deployments on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformDeployments();
}
```

### `listPlatformEvents`

`GET /platform/events`

List events on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformEvents();
}
```

### `listPlatformFlowDefinitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformFlowDefinitions();
}
```

### `listPlatformPolicies`

`GET /platform/policies`

List policies on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformPolicies();
}
```

### `listPlatformPolicyRevisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformPolicyRevisions('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5');
}
```

### `listPlatformPreviews`

`GET /platform/previews`

List a project's previews on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformPreviews();
}
```

### `listPlatformReleases`

`GET /platform/releases`

List releases on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformReleases();
}
```

### `listPlatformSchemas`

`GET /platform/schemas`

List schemas on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformSchemas();
}
```

### `listPlatformVariables`

`GET /platform/variables`

List a project's variables on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.listPlatformVariables();
}
```

### `publishPlatformApplication`

`POST /platform/applications`

Publish an application on the platform

```typescript file
import { Client, CreateApplicationRequest } from 'zitadel-client';

async function call(client: Client, createApplicationRequest: CreateApplicationRequest): Promise<void> {
  await client.platform.publishPlatformApplication(createApplicationRequest);
}
```

### `publishPlatformBranding`

`POST /platform/branding`

Publish a branding revision on the platform

```typescript file
import { Client, Branding } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.publishPlatformBranding(new Branding());
}
```

### `publishPlatformConnection`

`POST /platform/connections`

Publish a connection on the platform

```typescript file
import { Client, Connection, PublishConnectionRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.publishPlatformConnection(new PublishConnectionRequest({ connection: new Connection({ slug: 'google', display_name: 'example' }) }));
}
```

### `publishPlatformFlowDefinition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```typescript file
import { Client, CreateFlowDefinitionRequest, FlowDefinition, FlowDefinitionStep } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.publishPlatformFlowDefinition(new CreateFlowDefinitionRequest({ flow_definition: new FlowDefinition({ name: 'standard-login', user_schema: 'human-user', purposes: { 'key': 'example' }, steps: [new FlowDefinitionStep({ name: 'login' })] }) }));
}
```

### `publishPlatformPolicy`

`POST /platform/policies`

Publish a policy on the platform

```typescript file
import { Client, AuthenticationConfig, AuthenticationPolicyInput, AuthenticationPolicyName, PublishPolicyRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.publishPlatformPolicy(new PublishPolicyRequest(new AuthenticationPolicyInput({ policy: AuthenticationPolicyName.Authentication, config: new AuthenticationConfig() })));
}
```

### `publishPlatformSchema`

`POST /platform/schemas`

Publish a schema on the platform

```typescript file
import { Client, PublishSchemaRequest } from 'zitadel-client';

async function call(client: Client, publishSchemaRequest: PublishSchemaRequest): Promise<void> {
  await client.platform.publishPlatformSchema(publishSchemaRequest);
}
```

### `queryPlatformApplications`

`POST /platform/applications/query`

Query applications on the platform

```typescript file
import { Client, QueryApplicationsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.queryPlatformApplications(new QueryApplicationsRequest());
}
```

### `queryPlatformConnections`

`POST /platform/connections/query`

Query connections on the platform

```typescript file
import { Client, QueryConnectionsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.queryPlatformConnections(new QueryConnectionsRequest());
}
```

### `queryPlatformDelegations`

`POST /platform/delegations/query`

Query delegations on the platform

```typescript file
import { Client, QueryDelegationsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.queryPlatformDelegations(new QueryDelegationsRequest());
}
```

### `removePlatformOrigin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```typescript file
import { Client, RemoveProjectOriginRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.removePlatformOrigin(new RemoveProjectOriginRequest({ pattern: 'https://app.example.com' }));
}
```

### `removePlatformPreview`

`POST /platform/previews/remove`

Remove a preview on the platform

```typescript file
import { Client, RemovePreviewRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.removePlatformPreview(new RemovePreviewRequest({ origin: 'https://app.acme.com' }));
}
```

### `revokePlatformDelegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.revokePlatformDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8');
}
```

### `revokePlatformRelease`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.revokePlatformRelease('rel_01KX3RG8A7F0N9WD3P2E4YM5C1');
}
```

### `rollbackPlatformDeployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.rollbackPlatformDeployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `rotatePlatformApplicationClientSecret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```typescript file
import { Client, RotateClientSecretRequest, RotateClientSecretRequestPreviousSecretsEnum } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.rotatePlatformApplicationClientSecret('app_01KWH3B72K7M7F0N9WD3P2E4YM', new RotateClientSecretRequest({ client: 'web', previous_secrets: RotateClientSecretRequestPreviousSecretsEnum.KeepOneDay }));
}
```

### `setPlatformVariables`

`PATCH /platform/variables`

Set a project's variables on the platform

```typescript file
import { Client, VariableInput } from 'zitadel-client';

async function call(client: Client, requestBodyParam: { [key: string]: VariableInput }): Promise<void> {
  await client.platform.setPlatformVariables(requestBodyParam);
}
```

### `submitPlatformFlowStep`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```typescript file
import { Client, FlowSubmitRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.submitPlatformFlowStep('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', new FlowSubmitRequest({ action: 'example' }));
}
```

### `updatePlatform`

`PATCH /platform`

Update the platform

```typescript file
import { Client, PatchProjectRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platform.updatePlatform(new PatchProjectRequest());
}
```

### `verifyPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```typescript file
import { Client, VerifyChallengeRequest } from 'zitadel-client';

async function call(client: Client, verifyChallengeRequest: VerifyChallengeRequest): Promise<void> {
  await client.platform.verifyPlatformAuthAttemptChallenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', verifyChallengeRequest);
}
```

## `client.platformAccounts`

### `completeMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```typescript file
import { Client, CompleteMyPasskeyRegistrationRequest } from 'zitadel-client';

async function call(client: Client, completeMyPasskeyRegistrationRequest: CompleteMyPasskeyRegistrationRequest): Promise<void> {
  await client.platformAccounts.completeMyPlatformPasskeyRegistration('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', completeMyPasskeyRegistrationRequest);
}
```

### `completePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```typescript file
import { Client, FinishUserPasskeyRegistrationRequest } from 'zitadel-client';

async function call(client: Client, finishUserPasskeyRegistrationRequest: FinishUserPasskeyRegistrationRequest): Promise<void> {
  await client.platformAccounts.completePlatformUserPasskeyRegistration('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', finishUserPasskeyRegistrationRequest);
}
```

### `createMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```typescript file
import { Client, CreateMyPasskeyRegistrationRequest, URI } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.createMyPlatformPasskeyRegistration(new CreateMyPasskeyRegistrationRequest({ auth_attempt_id: 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C' }), { origin: 'https://www.acme.com' as URI });
}
```

### `createPlatformSession`

`POST /platform/sessions`

Create an anonymous session on the platform

```typescript file
import { Client, CreateSessionRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.createPlatformSession(new CreateSessionRequest());
}
```

### `createPlatformTeam`

`POST /platform/teams`

Create a team on the platform

```typescript file
import { Client, CreateTeamRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.createPlatformTeam(new CreateTeamRequest({ name: 'example' }));
}
```

### `createPlatformTeamMembership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```typescript file
import { Client, CreateTeamMembershipRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.createPlatformTeamMembership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', new CreateTeamMembershipRequest({ user_id: 'user_01KWH3B72K7M7F0N9WD3P2E4YM' }));
}
```

### `createPlatformUser`

`POST /platform/users`

Create a user on the platform

```typescript file
import { Client, CreateUserRequest } from 'zitadel-client';

async function call(client: Client, createUserRequest: CreateUserRequest): Promise<void> {
  await client.platformAccounts.createPlatformUser(createUserRequest);
}
```

### `createPlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```typescript file
import { Client, BeginUserPasskeyRegistrationRequest, URI } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.createPlatformUserPasskeyRegistration('user_01KWH3B72K7M7F0N9WD3P2E4YM', new BeginUserPasskeyRegistrationRequest({ rp_id: 'example.com', rp_origins: ['https://example.com' as URI] }));
}
```

### `deactivatePlatformTeam`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.deactivatePlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1');
}
```

### `deleteMyPlatformIdentityLink`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.deleteMyPlatformIdentityLink('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD');
}
```

### `deleteMyPlatformPasskey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.deleteMyPlatformPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD');
}
```

### `deletePlatformTeamMembership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.deletePlatformTeamMembership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deletePlatformTeamRole`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.deletePlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deletePlatformUser`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.deletePlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deletePlatformUserPasskey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.deletePlatformUserPasskey('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD');
}
```

### `exchangePlatformHandoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```typescript file
import { Client, ExchangeRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.exchangePlatformHandoff(new ExchangeRequest({ handoff_token: 'handoff_abc123def456xyz' }));
}
```

### `getMyPlatformPasswordState`

`GET /platform/users/me/password`

Get my password state on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getMyPlatformPasswordState();
}
```

### `getMyPlatformSession`

`GET /platform/sessions/me`

Get my session on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getMyPlatformSession();
}
```

### `getMyPlatformSessionCsrfToken`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getMyPlatformSessionCsrfToken();
}
```

### `getMyPlatformUser`

`GET /platform/users/me`

Get my user information on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getMyPlatformUser();
}
```

### `getMyPlatformUserSchema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getMyPlatformUserSchema();
}
```

### `getPlatformSession`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getPlatformSession('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `getPlatformTeam`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getPlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1');
}
```

### `getPlatformTeamRole`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getPlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getPlatformUser`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getPlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getPlatformUserPasswordState`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.getPlatformUserPasswordState('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listMyPlatformConsents`

`GET /platform/users/me/consents`

List my consents on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.listMyPlatformConsents();
}
```

### `listMyPlatformIdentityLinks`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.listMyPlatformIdentityLinks();
}
```

### `listMyPlatformPasskeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.listMyPlatformPasskeys();
}
```

### `listMyPlatformSessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.listMyPlatformSessions();
}
```

### `listMyPlatformTeams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.listMyPlatformTeams();
}
```

### `listPlatformUserIdentityLinks`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.listPlatformUserIdentityLinks('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listPlatformUserPasskeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.listPlatformUserPasskeys('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listPlatformUserTeams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.listPlatformUserTeams('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `queryPlatformSessions`

`POST /platform/sessions/query`

Query sessions on the platform

```typescript file
import { Client, QuerySessionsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.queryPlatformSessions(new QuerySessionsRequest());
}
```

### `queryPlatformTeams`

`POST /platform/teams/query`

Query teams on the platform

```typescript file
import { Client, QueryTeamsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.queryPlatformTeams(new QueryTeamsRequest());
}
```

### `queryPlatformUsers`

`POST /platform/users/query`

Query users on the platform

```typescript file
import { Client, QueryUsersRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.queryPlatformUsers(new QueryUsersRequest());
}
```

### `revokeMyPlatformConsent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.revokeMyPlatformConsent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E');
}
```

### `revokeMyPlatformConsents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.revokeMyPlatformConsents();
}
```

### `revokeMyPlatformSession`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.revokeMyPlatformSession();
}
```

### `revokePlatformSession`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.revokePlatformSession('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `revokePlatformUserConsents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.revokePlatformUserConsents('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `setPlatformTeamRole`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```typescript file
import { Client, SetTeamRoleRequest, TeamRoleName } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.setPlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', new SetTeamRoleRequest({ role: TeamRoleName.Admin }));
}
```

### `setPlatformUserPassword`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```typescript file
import { Client, SetUserPasswordRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.setPlatformUserPassword('user_01KWH3B72K7M7F0N9WD3P2E4YM', new SetUserPasswordRequest({ password: 'example' }));
}
```

### `updateMyPlatformPasskey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```typescript file
import { Client, UpdateMyPasskeyRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.updateMyPlatformPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', new UpdateMyPasskeyRequest({ name: 'Work laptop' }));
}
```

### `updateMyPlatformUser`

`PATCH /platform/users/me`

Update my user information on the platform

```typescript file
import { Client, PatchMyUserRequest } from 'zitadel-client';

async function call(client: Client, patchMyUserRequest: PatchMyUserRequest): Promise<void> {
  await client.platformAccounts.updateMyPlatformUser(patchMyUserRequest);
}
```

### `updatePlatformTeam`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```typescript file
import { Client, UpdateTeamRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.updatePlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1', new UpdateTeamRequest());
}
```

### `updatePlatformUser`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```typescript file
import { Client, PatchUserRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.platformAccounts.updatePlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM', new PatchUserRequest());
}
```

## `client.policies`

### `evaluatePolicy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```typescript file
import { Client, ClientAdmissionPolicyName, ClientAdmitConfig, ClientAdmitEvaluateInput, ClientAdmitEvaluateRequest, EvaluatePolicyRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.policies.evaluatePolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new EvaluatePolicyRequest(new ClientAdmitEvaluateRequest({ policy: ClientAdmissionPolicyName.ClientAdmission, config: new ClientAdmitConfig(), input: new ClientAdmitEvaluateInput({ client_id: 'example' }) })));
}
```

### `getPolicy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.policies.getPolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5');
}
```

### `getPolicyRevision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.policies.getPolicyRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6');
}
```

### `listPolicies`

`GET /projects/{project_id}/policies`

List policies

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.policies.listPolicies('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listPolicyRevisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.policies.listPolicyRevisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5');
}
```

### `publishPolicy`

`POST /projects/{project_id}/policies`

Publish a policy

```typescript file
import { Client, AuthenticationConfig, AuthenticationPolicyInput, AuthenticationPolicyName, PublishPolicyRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.policies.publishPolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new PublishPolicyRequest(new AuthenticationPolicyInput({ policy: AuthenticationPolicyName.Authentication, config: new AuthenticationConfig() })));
}
```

## `client.previews`

### `listProjectPreviews`

`GET /projects/{project_id}/previews`

List a project's previews

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.previews.listProjectPreviews('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `removeProjectPreview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```typescript file
import { Client, RemovePreviewRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.previews.removeProjectPreview('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new RemovePreviewRequest({ origin: 'https://app.acme.com' }));
}
```

## `client.projects`

### `addProjectOrigin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```typescript file
import { Client, ProjectOrigin, ProjectOriginKindEnum } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.addProjectOrigin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new ProjectOrigin({ pattern: 'example', kind: ProjectOriginKindEnum.Primary }));
}
```

### `completeProjectClaim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```typescript file
import { Client, CompleteClaimRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.completeProjectClaim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CompleteClaimRequest({ challenge_id: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C' }));
}
```

### `createProject`

`POST /projects`

Create a project

```typescript file
import { Client, CreateProjectRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.createProject(new CreateProjectRequest({ name: 'example' }));
}
```

### `createProjectClaim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.createProjectClaim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getProject`

`GET /projects/{project_id}`

Get a project by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.getProject('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getProjectClaimStatus`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.getProjectClaimStatus('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', { challengeId: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C' });
}
```

### `getProjectClaimWindow`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.getProjectClaimWindow('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', { challengeId: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C' });
}
```

### `listMyProjects`

`GET /platform/users/me/projects`

List the projects I can act on

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.listMyProjects();
}
```

### `listProjectMembers`

`GET /projects/{project_id}/members`

List the members of a project

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.listProjectMembers('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `queryProjects`

`POST /projects/query`

Query projects

```typescript file
import { Client, QueryProjectsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.queryProjects(new QueryProjectsRequest());
}
```

### `removeProjectOrigin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```typescript file
import { Client, RemoveProjectOriginRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.removeProjectOrigin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new RemoveProjectOriginRequest({ pattern: 'https://app.example.com' }));
}
```

### `updateProject`

`PATCH /projects/{project_id}`

Update a project

```typescript file
import { Client, PatchProjectRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.projects.updateProject('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new PatchProjectRequest());
}
```

## `client.releases`

### `buildRelease`

`POST /projects/{project_id}/releases/build`

Build a release from files

```typescript file
import { Client, BuildReleaseRequest, ConfigurationBundle } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.releases.buildRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new BuildReleaseRequest({ bundle: new ConfigurationBundle() }));
}
```

### `createRelease`

`POST /projects/{project_id}/releases`

Create a release

```typescript file
import { Client, CreateReleasePointer, CreateReleaseRequest, ReleasePointerKind } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.releases.createRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateReleaseRequest({ pointers: [new CreateReleasePointer({ kind: ReleasePointerKind.Schema, revision_id: 'https://example.com/schemas/default-human-user.json' })] }));
}
```

### `getRelease`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.releases.getRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1');
}
```

### `listReleases`

`GET /projects/{project_id}/releases`

List releases

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.releases.listReleases('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `revokeRelease`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.releases.revokeRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1');
}
```

## `client.roleAssignments`

### `createRoleAssignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```typescript file
import { Client, CreateRoleAssignmentRequest, CreateRoleAssignmentRequestRoleEnum } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.roleAssignments.createRoleAssignment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateRoleAssignmentRequest({ role: CreateRoleAssignmentRequestRoleEnum.Viewer }));
}
```

### `deleteRoleAssignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.roleAssignments.deleteRoleAssignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getRoleAssignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.roleAssignments.getRoleAssignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `queryRoleAssignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```typescript file
import { Client, QueryRoleAssignmentsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.roleAssignments.queryRoleAssignments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryRoleAssignmentsRequest());
}
```

## `client.schemas`

### `getSchema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.schemas.getSchema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listSchemas`

`GET /projects/{project_id}/schemas`

List schemas

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.schemas.listSchemas('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `publishSchema`

`POST /projects/{project_id}/schemas`

Publish a schema

```typescript file
import { Client, PublishSchemaRequest } from 'zitadel-client';

async function call(client: Client, publishSchemaRequest: PublishSchemaRequest): Promise<void> {
  await client.schemas.publishSchema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', publishSchemaRequest);
}
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```typescript file
import { Client, SearchRequest, SearchResultType } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.search.search(new SearchRequest({ query: 'ann@example.com', types: new Set([SearchResultType.User]) }));
}
```

## `client.sessions`

### `createSession`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```typescript file
import { Client, CreateSessionRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.sessions.createSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateSessionRequest());
}
```

### `exchangeHandoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```typescript file
import { Client, ExchangeRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.sessions.exchangeHandoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new ExchangeRequest({ handoff_token: 'handoff_abc123def456xyz' }));
}
```

### `getMySession`

`GET /projects/{project_id}/sessions/me`

Get my session

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.sessions.getMySession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getMySessionCsrfToken`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.sessions.getMySessionCsrfToken('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getSession`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.sessions.getSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `querySessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```typescript file
import { Client, QuerySessionsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.sessions.querySessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QuerySessionsRequest());
}
```

### `revokeMySession`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.sessions.revokeMySession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `revokeSession`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.sessions.revokeSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

## `client.signIn`

### `createSignIn`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```typescript file
import { Client, CreateSignInRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.signIn.createSignIn('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateSignInRequest({ origin: 'https://shop.example.com' }));
}
```

### `createSignUp`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```typescript file
import { Client, CreateSignUpRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.signIn.createSignUp('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateSignUpRequest({ origin: 'https://shop.example.com' }));
}
```

### `verifySignIn`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```typescript file
import { Client, VerifySignInRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.signIn.verifySignIn('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', new VerifySignInRequest({ origin: 'https://shop.example.com' }));
}
```

## `client.system`

### `getLive`

`GET /livez`

Check the server's liveness

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.system.getLive();
}
```

### `getReady`

`GET /readyz`

Check the server's readiness

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.system.getReady();
}
```

## `client.teams`

### `createTeam`

`POST /projects/{project_id}/teams`

Create a team

```typescript file
import { Client, CreateTeamRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.teams.createTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateTeamRequest({ name: 'example' }));
}
```

### `createTeamMembership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```typescript file
import { Client, CreateTeamMembershipRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.teams.createTeamMembership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', new CreateTeamMembershipRequest({ user_id: 'user_01KWH3B72K7M7F0N9WD3P2E4YM' }));
}
```

### `deactivateTeam`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.teams.deactivateTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1');
}
```

### `deleteTeamMembership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.teams.deleteTeamMembership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getTeam`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.teams.getTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1');
}
```

### `queryTeams`

`POST /projects/{project_id}/teams/query`

Query teams

```typescript file
import { Client, QueryTeamsRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.teams.queryTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryTeamsRequest());
}
```

### `updateTeam`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```typescript file
import { Client, UpdateTeamRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.teams.updateTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', new UpdateTeamRequest());
}
```

## `client.users`

### `completeMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```typescript file
import { Client, CompleteMyPasskeyRegistrationRequest } from 'zitadel-client';

async function call(client: Client, completeMyPasskeyRegistrationRequest: CompleteMyPasskeyRegistrationRequest): Promise<void> {
  await client.users.completeMyPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', completeMyPasskeyRegistrationRequest);
}
```

### `completeUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```typescript file
import { Client, FinishUserPasskeyRegistrationRequest } from 'zitadel-client';

async function call(client: Client, finishUserPasskeyRegistrationRequest: FinishUserPasskeyRegistrationRequest): Promise<void> {
  await client.users.completeUserPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', finishUserPasskeyRegistrationRequest);
}
```

### `createMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```typescript file
import { Client, CreateMyPasskeyRegistrationRequest, URI } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.createMyPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateMyPasskeyRegistrationRequest({ auth_attempt_id: 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C' }), { origin: 'https://www.acme.com' as URI });
}
```

### `createMyPersonalAccessToken`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```typescript file
import { Client, CreatePersonalAccessTokenRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.createMyPersonalAccessToken(new CreatePersonalAccessTokenRequest({ name: 'Deploy from CI', scopes: new Set(['example']), expires_at: new Date('2027-03-02T10:00:00.000+00:00') }));
}
```

### `createUser`

`POST /projects/{project_id}/users`

Create a user

```typescript file
import { Client, CreateUserRequest } from 'zitadel-client';

async function call(client: Client, createUserRequest: CreateUserRequest): Promise<void> {
  await client.users.createUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', createUserRequest);
}
```

### `createUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```typescript file
import { Client, BeginUserPasskeyRegistrationRequest, URI } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.createUserPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', new BeginUserPasskeyRegistrationRequest({ rp_id: 'example.com', rp_origins: ['https://example.com' as URI] }));
}
```

### `deleteMyIdentityLink`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.deleteMyIdentityLink('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `deleteMyPasskey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.deleteMyPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `deleteUser`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.deleteUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deleteUserPasskey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.deleteUserPasskey('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD');
}
```

### `getMyPasswordState`

`GET /projects/{project_id}/users/me/password`

Get my password state

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.getMyPasswordState('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getMyUser`

`GET /projects/{project_id}/users/me`

Get my user information

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.getMyUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getMyUserSchema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.getMyUserSchema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getUser`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.getUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getUserPasswordState`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.getUserPasswordState('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listMyConsents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listMyConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listMyIdentityLinks`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listMyIdentityLinks('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listMyPasskeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listMyPasskeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listMyPersonalAccessTokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listMyPersonalAccessTokens();
}
```

### `listMySessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listMySessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listMyTeams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listMyTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listUserIdentityLinks`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listUserIdentityLinks('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listUserPasskeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listUserPasskeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listUserTeams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.listUserTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `queryUsers`

`POST /projects/{project_id}/users/query`

Query users

```typescript file
import { Client, QueryUsersRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.queryUsers('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryUsersRequest());
}
```

### `revokeMyConsent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.revokeMyConsent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `revokeMyConsents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.revokeMyConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `revokeMyPersonalAccessToken`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.revokeMyPersonalAccessToken('tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E');
}
```

### `revokeUserConsents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.revokeUserConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `setUserPassword`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```typescript file
import { Client, SetUserPasswordRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.setUserPassword('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', new SetUserPasswordRequest({ password: 'example' }));
}
```

### `updateMyPasskey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```typescript file
import { Client, UpdateMyPasskeyRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.updateMyPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new UpdateMyPasskeyRequest({ name: 'Work laptop' }));
}
```

### `updateMyUser`

`PATCH /projects/{project_id}/users/me`

Update my user information

```typescript file
import { Client, PatchMyUserRequest } from 'zitadel-client';

async function call(client: Client, patchMyUserRequest: PatchMyUserRequest): Promise<void> {
  await client.users.updateMyUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', patchMyUserRequest);
}
```

### `updateUser`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```typescript file
import { Client, PatchUserRequest } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.users.updateUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', new PatchUserRequest());
}
```

## `client.variables`

### `deleteVariable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.variables.deleteVariable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID');
}
```

### `getVariable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.variables.getVariable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID');
}
```

### `listVariables`

`GET /projects/{project_id}/variables`

List a project's variables

```typescript file
import { Client } from 'zitadel-client';

async function call(client: Client): Promise<void> {
  await client.variables.listVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `setVariables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```typescript file
import { Client, VariableInput } from 'zitadel-client';

async function call(client: Client, requestBodyParam: { [key: string]: VariableInput }): Promise<void> {
  await client.variables.setVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', requestBodyParam);
}
```
