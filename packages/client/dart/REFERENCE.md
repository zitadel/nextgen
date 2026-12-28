# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `getApplication`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.applications.getApplication('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `getApplicationRevision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.applications.getApplicationRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'apprev_01KWH3B72K7M7F0N9WD3P2E4YN', null);
}
```

### `publishApplication`

`POST /projects/{project_id}/applications`

Publish an application

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CreateApplicationRequest createApplicationRequest) async {
  await client.applications.publishApplication('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', createApplicationRequest, null);
}
```

### `queryApplications`

`POST /projects/{project_id}/applications/query`

Query applications

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.applications.queryApplications('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryApplicationsRequest(), null);
}
```

### `rotateApplicationClientSecret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.applications.rotateApplicationClientSecret('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM', RotateClientSecretRequest(client: 'web', previousSecrets: RotateClientSecretRequestPreviousSecretsEnum.keepOneDay), null);
}
```

## `client.authenticationAttempts`

### `createAuthAttempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.authenticationAttempts.createAuthAttempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateAuthAttemptRequest(), null);
}
```

### `createAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.authenticationAttempts.createAuthAttemptChallenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', IssueChallengeRequest(method: ChallengeMethod.password), null);
}
```

### `createAuthAttemptHandoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.authenticationAttempts.createAuthAttemptHandoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', null);
}
```

### `getAuthAttempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.authenticationAttempts.getAuthAttempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', null);
}
```

### `verifyAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, VerifyChallengeRequest verifyChallengeRequest) async {
  await client.authenticationAttempts.verifyAuthAttemptChallenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', verifyChallengeRequest, null);
}
```

## `client.branding`

### `getBranding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.branding.getBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'brnd_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listBranding`

`GET /projects/{project_id}/branding`

List branding revisions

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.branding.listBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `publishBranding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.branding.publishBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', Branding(), null);
}
```

## `client.connections`

### `getConnection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.connections.getConnection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `getConnectionRevision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.connections.getConnectionRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'connrev_01KWH3B72K7M7F0N9WD3P2E4YN', null);
}
```

### `listConnectionRevisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.connections.listConnectionRevisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `publishConnection`

`POST /projects/{project_id}/connections`

Publish a connection

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.connections.publishConnection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', PublishConnectionRequest(connection: Connection(slug: 'google', displayName: 'example')), null);
}
```

### `queryConnections`

`POST /projects/{project_id}/connections/query`

Query connections

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.connections.queryConnections('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryConnectionsRequest(), null);
}
```

## `client.delegations`

### `getDelegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.delegations.getDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `queryDelegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.delegations.queryDelegations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryDelegationsRequest(), null);
}
```

### `revokeDelegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.delegations.revokeDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

## `client.deployments`

### `createDeployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CreateDeploymentRequest createDeploymentRequest) async {
  await client.deployments.createDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', createDeploymentRequest, null);
}
```

### `getDeployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.deployments.getDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5', null);
}
```

### `listDeploymentVariables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.deployments.listDeploymentVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5', null);
}
```

### `listDeployments`

`GET /projects/{project_id}/deployments`

List deployments

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.deployments.listDeployments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `rollbackDeployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.deployments.rollbackDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5', null, null);
}
```

## `client.events`

### `getEvent`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.events.getEvent('evt_01HZYABCDEFGHJKMNPQRSTVWXY', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listEvents`

`GET /projects/{project_id}/events`

List events

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.events.listEvents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

## `client.flowDefinitions`

### `getFlowDefinition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.flowDefinitions.getFlowDefinition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6', null);
}
```

### `listFlowDefinitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.flowDefinitions.listFlowDefinitions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `publishFlowDefinition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.flowDefinitions.publishFlowDefinition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateFlowDefinitionRequest(flowDefinition: FlowDefinition(name: 'standard-login', userSchema: 'human-user', purposes: <String, String>{'key': 'example'}, steps: <FlowDefinitionStep>[FlowDefinitionStep(name: 'login')])), null);
}
```

## `client.flows`

### `createFlow`

`POST /projects/{project_id}/flows`

Start a flow

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.flows.createFlow('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateFlowRequest(purpose: CreateFlowRequestPurposeEnum.login), null);
}
```

### `getFlowStep`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.flows.getFlowStep('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', null);
}
```

### `submitFlowStep`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.flows.submitFlowStep('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', FlowSubmitRequest(action: 'example'), null);
}
```

## `client.invitations`

### `acceptInvitation`

`POST /platform/invitations/accept`

Accept an invitation

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.invitations.acceptInvitation(InvitationTokenRequest(token: 'example'), null);
}
```

### `cancelInvitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.invitations.cancelInvitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `createInvitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CreateInvitationRequest createInvitationRequest) async {
  await client.invitations.createInvitation('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', createInvitationRequest, null);
}
```

### `getInvitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.invitations.getInvitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listInvitations`

`GET /projects/{project_id}/invitations`

List invitations

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.invitations.listInvitations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `lookupInvitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.invitations.lookupInvitation(InvitationTokenRequest(token: 'example'), null);
}
```

### `rejectInvitation`

`POST /platform/invitations/reject`

Reject an invitation

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.invitations.rejectInvitation(InvitationTokenRequest(token: 'example'), null);
}
```

## `client.oAuthSettings`

### `getOAuthSettings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.oAuthSettings.getOAuthSettings('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM', null);
}
```

## `client.platform`

### `addPlatformOrigin`

`POST /platform/origins`

Add an origin pattern on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.addPlatformOrigin(ProjectOrigin(pattern: 'example', kind: ProjectOriginKindEnum.primary), null);
}
```

### `buildPlatformRelease`

`POST /platform/releases/build`

Build a release from files on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.buildPlatformRelease(BuildReleaseRequest(bundle: ConfigurationBundle()), null);
}
```

### `createPlatformAdmin`

`POST /platform/admins`

Make a user a platform admin

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.createPlatformAdmin(CreatePlatformAdminRequest(userId: 'user_01JQ8B4M6V5H2T9X0K3N7R1C4D'), null);
}
```

### `createPlatformAuthAttempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.createPlatformAuthAttempt(CreateAuthAttemptRequest(), null);
}
```

### `createPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.createPlatformAuthAttemptChallenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', IssueChallengeRequest(method: ChallengeMethod.password), null);
}
```

### `createPlatformAuthAttemptHandoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.createPlatformAuthAttemptHandoff('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', null);
}
```

### `createPlatformDeployment`

`POST /platform/deployments`

Create a deployment on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CreateDeploymentRequest createDeploymentRequest) async {
  await client.platform.createPlatformDeployment(createDeploymentRequest, null);
}
```

### `createPlatformFlow`

`POST /platform/flows`

Start a flow on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.createPlatformFlow(CreateFlowRequest(purpose: CreateFlowRequestPurposeEnum.login), null);
}
```

### `createPlatformRelease`

`POST /platform/releases`

Create a release on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.createPlatformRelease(CreateReleaseRequest(pointers: <CreateReleasePointer>[CreateReleasePointer(kind: ReleasePointerKind.schema, revisionId: 'https://example.com/schemas/default-human-user.json')]), null);
}
```

### `deletePlatformAdmin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.deletePlatformAdmin('user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `deletePlatformVariable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.deletePlatformVariable('GITHUB_CLIENT_ID', null);
}
```

### `evaluatePlatformPolicy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, EvaluatePolicyRequest evaluatePolicyRequest) async {
  await client.platform.evaluatePlatformPolicy(evaluatePolicyRequest, null);
}
```

### `getPlatform`

`GET /platform`

Get the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatform(null);
}
```

### `getPlatformApplication`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformApplication('app_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `getPlatformApplicationRevision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformApplicationRevision('apprev_01KWH3B72K7M7F0N9WD3P2E4YN', null);
}
```

### `getPlatformAuthAttempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformAuthAttempt('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', null);
}
```

### `getPlatformBranding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformBranding('brnd_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getPlatformConnection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformConnection('conn_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `getPlatformConnectionRevision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformConnectionRevision('connrev_01KWH3B72K7M7F0N9WD3P2E4YN', null);
}
```

### `getPlatformDelegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', null);
}
```

### `getPlatformDeployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformDeployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5', null);
}
```

### `getPlatformEvent`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformEvent('evt_01HZYABCDEFGHJKMNPQRSTVWXY', null);
}
```

### `getPlatformFlowDefinition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformFlowDefinition('flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6', null);
}
```

### `getPlatformFlowStep`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformFlowStep('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', null);
}
```

### `getPlatformOAuthSettings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformOAuthSettings('oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM', null);
}
```

### `getPlatformPolicy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformPolicy('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5', null);
}
```

### `getPlatformPolicyRevision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformPolicyRevision('polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6', null);
}
```

### `getPlatformRelease`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformRelease('rel_01KX3RG8A7F0N9WD3P2E4YM5C1', null);
}
```

### `getPlatformSchema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformSchema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM', null);
}
```

### `getPlatformVariable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.getPlatformVariable('GITHUB_CLIENT_ID', null);
}
```

### `listPlatformAdmins`

`GET /platform/admins`

List the platform admins

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformAdmins(null);
}
```

### `listPlatformBranding`

`GET /platform/branding`

List branding revisions on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformBranding(null);
}
```

### `listPlatformConnectionRevisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformConnectionRevisions('conn_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `listPlatformDeploymentVariables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformDeploymentVariables('dep_01KX4SB9C8E1F0N9WD3P2E4YM5', null);
}
```

### `listPlatformDeployments`

`GET /platform/deployments`

List deployments on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformDeployments(null);
}
```

### `listPlatformEvents`

`GET /platform/events`

List events on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformEvents(null);
}
```

### `listPlatformFlowDefinitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformFlowDefinitions(null);
}
```

### `listPlatformPolicies`

`GET /platform/policies`

List policies on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformPolicies(null);
}
```

### `listPlatformPolicyRevisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformPolicyRevisions('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5', null);
}
```

### `listPlatformPreviews`

`GET /platform/previews`

List a project's previews on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformPreviews(null);
}
```

### `listPlatformReleases`

`GET /platform/releases`

List releases on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformReleases(null);
}
```

### `listPlatformSchemas`

`GET /platform/schemas`

List schemas on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformSchemas(null);
}
```

### `listPlatformVariables`

`GET /platform/variables`

List a project's variables on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.listPlatformVariables(null);
}
```

### `publishPlatformApplication`

`POST /platform/applications`

Publish an application on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CreateApplicationRequest createApplicationRequest) async {
  await client.platform.publishPlatformApplication(createApplicationRequest, null);
}
```

### `publishPlatformBranding`

`POST /platform/branding`

Publish a branding revision on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.publishPlatformBranding(Branding(), null);
}
```

### `publishPlatformConnection`

`POST /platform/connections`

Publish a connection on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.publishPlatformConnection(PublishConnectionRequest(connection: Connection(slug: 'google', displayName: 'example')), null);
}
```

### `publishPlatformFlowDefinition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.publishPlatformFlowDefinition(CreateFlowDefinitionRequest(flowDefinition: FlowDefinition(name: 'standard-login', userSchema: 'human-user', purposes: <String, String>{'key': 'example'}, steps: <FlowDefinitionStep>[FlowDefinitionStep(name: 'login')])), null);
}
```

### `publishPlatformPolicy`

`POST /platform/policies`

Publish a policy on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, PublishPolicyRequest publishPolicyRequest) async {
  await client.platform.publishPlatformPolicy(publishPolicyRequest, null);
}
```

### `publishPlatformSchema`

`POST /platform/schemas`

Publish a schema on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, PublishSchemaRequest publishSchemaRequest) async {
  await client.platform.publishPlatformSchema(publishSchemaRequest, null);
}
```

### `queryPlatformApplications`

`POST /platform/applications/query`

Query applications on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.queryPlatformApplications(QueryApplicationsRequest(), null);
}
```

### `queryPlatformConnections`

`POST /platform/connections/query`

Query connections on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.queryPlatformConnections(QueryConnectionsRequest(), null);
}
```

### `queryPlatformDelegations`

`POST /platform/delegations/query`

Query delegations on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.queryPlatformDelegations(QueryDelegationsRequest(), null);
}
```

### `removePlatformOrigin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.removePlatformOrigin(RemoveProjectOriginRequest(pattern: 'https://app.example.com'), null);
}
```

### `removePlatformPreview`

`POST /platform/previews/remove`

Remove a preview on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.removePlatformPreview(RemovePreviewRequest(origin: 'https://app.acme.com'), null);
}
```

### `revokePlatformDelegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.revokePlatformDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', null);
}
```

### `revokePlatformRelease`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.revokePlatformRelease('rel_01KX3RG8A7F0N9WD3P2E4YM5C1', null);
}
```

### `rollbackPlatformDeployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.rollbackPlatformDeployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5', null, null);
}
```

### `rotatePlatformApplicationClientSecret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.rotatePlatformApplicationClientSecret('app_01KWH3B72K7M7F0N9WD3P2E4YM', RotateClientSecretRequest(client: 'web', previousSecrets: RotateClientSecretRequestPreviousSecretsEnum.keepOneDay), null);
}
```

### `setPlatformVariables`

`PATCH /platform/variables`

Set a project's variables on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, Map<String, VariableInput> requestBodyParam) async {
  await client.platform.setPlatformVariables(requestBodyParam, null);
}
```

### `submitPlatformFlowStep`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.submitPlatformFlowStep('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', FlowSubmitRequest(action: 'example'), null);
}
```

### `updatePlatform`

`PATCH /platform`

Update the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platform.updatePlatform(PatchProjectRequest(), null);
}
```

### `verifyPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, VerifyChallengeRequest verifyChallengeRequest) async {
  await client.platform.verifyPlatformAuthAttemptChallenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', verifyChallengeRequest, null);
}
```

## `client.platformAccounts`

### `completeMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CompleteMyPasskeyRegistrationRequest completeMyPasskeyRegistrationRequest) async {
  await client.platformAccounts.completeMyPlatformPasskeyRegistration('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', completeMyPasskeyRegistrationRequest, null);
}
```

### `completePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, FinishUserPasskeyRegistrationRequest finishUserPasskeyRegistrationRequest) async {
  await client.platformAccounts.completePlatformUserPasskeyRegistration('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', finishUserPasskeyRegistrationRequest, null);
}
```

### `createMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.createMyPlatformPasskeyRegistration(CreateMyPasskeyRegistrationRequest(authAttemptId: 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), CreateMyPlatformPasskeyRegistrationOptions(origin: 'https://www.acme.com'));
}
```

### `createPlatformSession`

`POST /platform/sessions`

Create an anonymous session on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.createPlatformSession(CreateSessionRequest(), null);
}
```

### `createPlatformTeam`

`POST /platform/teams`

Create a team on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.createPlatformTeam(CreateTeamRequest(name: 'example'), null);
}
```

### `createPlatformTeamMembership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.createPlatformTeamMembership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', CreateTeamMembershipRequest(userId: 'user_01KWH3B72K7M7F0N9WD3P2E4YM'), null);
}
```

### `createPlatformUser`

`POST /platform/users`

Create a user on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CreateUserRequest createUserRequest) async {
  await client.platformAccounts.createPlatformUser(createUserRequest, null);
}
```

### `createPlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.createPlatformUserPasskeyRegistration('user_01KWH3B72K7M7F0N9WD3P2E4YM', BeginUserPasskeyRegistrationRequest(rpId: 'example.com', rpOrigins: <String>['https://example.com']), null);
}
```

### `deactivatePlatformTeam`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.deactivatePlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1', null);
}
```

### `deleteMyPlatformIdentityLink`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.deleteMyPlatformIdentityLink('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD', null);
}
```

### `deleteMyPlatformPasskey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.deleteMyPlatformPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', null);
}
```

### `deletePlatformTeamMembership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.deletePlatformTeamMembership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `deletePlatformTeamRole`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.deletePlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `deletePlatformUser`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.deletePlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `deletePlatformUserPasskey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.deletePlatformUserPasskey('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', null);
}
```

### `exchangePlatformHandoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.exchangePlatformHandoff(ExchangeRequest(handoffToken: 'handoff_abc123def456xyz'), null);
}
```

### `getMyPlatformPasswordState`

`GET /platform/users/me/password`

Get my password state on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getMyPlatformPasswordState(null);
}
```

### `getMyPlatformSession`

`GET /platform/sessions/me`

Get my session on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getMyPlatformSession(null);
}
```

### `getMyPlatformSessionCsrfToken`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getMyPlatformSessionCsrfToken(null);
}
```

### `getMyPlatformUser`

`GET /platform/users/me`

Get my user information on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getMyPlatformUser(null);
}
```

### `getMyPlatformUserSchema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getMyPlatformUserSchema(null);
}
```

### `getPlatformSession`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getPlatformSession('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', null);
}
```

### `getPlatformTeam`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getPlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1', null);
}
```

### `getPlatformTeamRole`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getPlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `getPlatformUser`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getPlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `getPlatformUserPasswordState`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.getPlatformUserPasswordState('user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `listMyPlatformConsents`

`GET /platform/users/me/consents`

List my consents on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.listMyPlatformConsents(null);
}
```

### `listMyPlatformIdentityLinks`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.listMyPlatformIdentityLinks(null);
}
```

### `listMyPlatformPasskeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.listMyPlatformPasskeys(null);
}
```

### `listMyPlatformSessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.listMyPlatformSessions(null);
}
```

### `listMyPlatformTeams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.listMyPlatformTeams(null);
}
```

### `listPlatformUserIdentityLinks`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.listPlatformUserIdentityLinks('user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `listPlatformUserPasskeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.listPlatformUserPasskeys('user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `listPlatformUserTeams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.listPlatformUserTeams('user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `queryPlatformSessions`

`POST /platform/sessions/query`

Query sessions on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.queryPlatformSessions(QuerySessionsRequest(), null);
}
```

### `queryPlatformTeams`

`POST /platform/teams/query`

Query teams on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.queryPlatformTeams(QueryTeamsRequest(), null);
}
```

### `queryPlatformUsers`

`POST /platform/users/query`

Query users on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.queryPlatformUsers(QueryUsersRequest(), null);
}
```

### `revokeMyPlatformConsent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.revokeMyPlatformConsent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E', null);
}
```

### `revokeMyPlatformConsents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.revokeMyPlatformConsents(null);
}
```

### `revokeMyPlatformSession`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.revokeMyPlatformSession(null);
}
```

### `revokePlatformSession`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.revokePlatformSession('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', null);
}
```

### `revokePlatformUserConsents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.revokePlatformUserConsents('user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `setPlatformTeamRole`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.setPlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', SetTeamRoleRequest(role: TeamRoleName.admin), null);
}
```

### `setPlatformUserPassword`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.setPlatformUserPassword('user_01KWH3B72K7M7F0N9WD3P2E4YM', SetUserPasswordRequest(password: 'example'), null);
}
```

### `updateMyPlatformPasskey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.updateMyPlatformPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', UpdateMyPasskeyRequest(name: 'Work laptop'), null);
}
```

### `updateMyPlatformUser`

`PATCH /platform/users/me`

Update my user information on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, PatchMyUserRequest patchMyUserRequest) async {
  await client.platformAccounts.updateMyPlatformUser(patchMyUserRequest, null);
}
```

### `updatePlatformTeam`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.updatePlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1', UpdateTeamRequest(), null);
}
```

### `updatePlatformUser`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.platformAccounts.updatePlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM', PatchUserRequest(), null);
}
```

## `client.policies`

### `evaluatePolicy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, EvaluatePolicyRequest evaluatePolicyRequest) async {
  await client.policies.evaluatePolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', evaluatePolicyRequest, null);
}
```

### `getPolicy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.policies.getPolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5', null);
}
```

### `getPolicyRevision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.policies.getPolicyRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6', null);
}
```

### `listPolicies`

`GET /projects/{project_id}/policies`

List policies

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.policies.listPolicies('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listPolicyRevisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.policies.listPolicyRevisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5', null);
}
```

### `publishPolicy`

`POST /projects/{project_id}/policies`

Publish a policy

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, PublishPolicyRequest publishPolicyRequest) async {
  await client.policies.publishPolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', publishPolicyRequest, null);
}
```

## `client.previews`

### `listProjectPreviews`

`GET /projects/{project_id}/previews`

List a project's previews

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.previews.listProjectPreviews('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `removeProjectPreview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.previews.removeProjectPreview('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', RemovePreviewRequest(origin: 'https://app.acme.com'), null);
}
```

## `client.projects`

### `addProjectOrigin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.addProjectOrigin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ProjectOrigin(pattern: 'example', kind: ProjectOriginKindEnum.primary), null);
}
```

### `completeProjectClaim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.completeProjectClaim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CompleteClaimRequest(challengeId: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), null);
}
```

### `createProject`

`POST /projects`

Create a project

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.createProject(CreateProjectRequest(name: 'example'), null);
}
```

### `createProjectClaim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.createProjectClaim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getProject`

`GET /projects/{project_id}`

Get a project by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.getProject('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getProjectClaimStatus`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.getProjectClaimStatus('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', GetProjectClaimStatusOptions(challengeId: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'));
}
```

### `getProjectClaimWindow`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.getProjectClaimWindow('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', GetProjectClaimWindowOptions(challengeId: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'));
}
```

### `listMyProjects`

`GET /platform/users/me/projects`

List the projects I can act on

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.listMyProjects(null);
}
```

### `listProjectMembers`

`GET /projects/{project_id}/members`

List the members of a project

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.listProjectMembers('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `queryProjects`

`POST /projects/query`

Query projects

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.queryProjects(QueryProjectsRequest(), null);
}
```

### `removeProjectOrigin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.removeProjectOrigin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', RemoveProjectOriginRequest(pattern: 'https://app.example.com'), null);
}
```

### `updateProject`

`PATCH /projects/{project_id}`

Update a project

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.projects.updateProject('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', PatchProjectRequest(), null);
}
```

## `client.releases`

### `buildRelease`

`POST /projects/{project_id}/releases/build`

Build a release from files

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.releases.buildRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', BuildReleaseRequest(bundle: ConfigurationBundle()), null);
}
```

### `createRelease`

`POST /projects/{project_id}/releases`

Create a release

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.releases.createRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateReleaseRequest(pointers: <CreateReleasePointer>[CreateReleasePointer(kind: ReleasePointerKind.schema, revisionId: 'https://example.com/schemas/default-human-user.json')]), null);
}
```

### `getRelease`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.releases.getRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1', null);
}
```

### `listReleases`

`GET /projects/{project_id}/releases`

List releases

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.releases.listReleases('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `revokeRelease`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.releases.revokeRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1', null);
}
```

## `client.roleAssignments`

### `createRoleAssignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.roleAssignments.createRoleAssignment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateRoleAssignmentRequest(role: CreateRoleAssignmentRequestRoleEnum.viewer), null);
}
```

### `deleteRoleAssignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.roleAssignments.deleteRoleAssignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getRoleAssignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.roleAssignments.getRoleAssignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `queryRoleAssignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.roleAssignments.queryRoleAssignments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryRoleAssignmentsRequest(), null);
}
```

## `client.schemas`

### `getSchema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.schemas.getSchema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listSchemas`

`GET /projects/{project_id}/schemas`

List schemas

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.schemas.listSchemas('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `publishSchema`

`POST /projects/{project_id}/schemas`

Publish a schema

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, PublishSchemaRequest publishSchemaRequest) async {
  await client.schemas.publishSchema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', publishSchemaRequest, null);
}
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.search.search(SearchRequest(query: 'ann@example.com', types: <SearchResultType>{SearchResultType.user}), null);
}
```

## `client.sessions`

### `createSession`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.sessions.createSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateSessionRequest(), null);
}
```

### `exchangeHandoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.sessions.exchangeHandoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ExchangeRequest(handoffToken: 'handoff_abc123def456xyz'), null);
}
```

### `getMySession`

`GET /projects/{project_id}/sessions/me`

Get my session

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.sessions.getMySession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getMySessionCsrfToken`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.sessions.getMySessionCsrfToken('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getSession`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.sessions.getSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', null);
}
```

### `querySessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.sessions.querySessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QuerySessionsRequest(), null);
}
```

### `revokeMySession`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.sessions.revokeMySession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `revokeSession`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.sessions.revokeSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', null);
}
```

## `client.signIn`

### `createSignIn`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.signIn.createSignIn('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateSignInRequest(origin: 'https://shop.example.com'), null);
}
```

### `createSignUp`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.signIn.createSignUp('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateSignUpRequest(origin: 'https://shop.example.com'), null);
}
```

### `verifySignIn`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.signIn.verifySignIn('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', VerifySignInRequest(origin: 'https://shop.example.com'), null);
}
```

## `client.system`

### `getLive`

`GET /livez`

Check the server's liveness

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.system.getLive(null);
}
```

### `getReady`

`GET /readyz`

Check the server's readiness

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.system.getReady(null);
}
```

## `client.teams`

### `createTeam`

`POST /projects/{project_id}/teams`

Create a team

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.teams.createTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateTeamRequest(name: 'example'), null);
}
```

### `createTeamMembership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.teams.createTeamMembership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', CreateTeamMembershipRequest(userId: 'user_01KWH3B72K7M7F0N9WD3P2E4YM'), null);
}
```

### `deactivateTeam`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.teams.deactivateTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', null);
}
```

### `deleteTeamMembership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.teams.deleteTeamMembership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `getTeam`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.teams.getTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', null);
}
```

### `queryTeams`

`POST /projects/{project_id}/teams/query`

Query teams

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.teams.queryTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryTeamsRequest(), null);
}
```

### `updateTeam`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.teams.updateTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', UpdateTeamRequest(), null);
}
```

## `client.users`

### `completeMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CompleteMyPasskeyRegistrationRequest completeMyPasskeyRegistrationRequest) async {
  await client.users.completeMyPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', completeMyPasskeyRegistrationRequest, null);
}
```

### `completeUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, FinishUserPasskeyRegistrationRequest finishUserPasskeyRegistrationRequest) async {
  await client.users.completeUserPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', finishUserPasskeyRegistrationRequest, null);
}
```

### `createMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.createMyPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateMyPasskeyRegistrationRequest(authAttemptId: 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), CreateMyPasskeyRegistrationOptions(origin: 'https://www.acme.com'));
}
```

### `createMyPersonalAccessToken`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.createMyPersonalAccessToken(CreatePersonalAccessTokenRequest(name: 'Deploy from CI', scopes: <String>{'example'}, expiresAt: DateTime.parse('2027-03-02T10:00Z')), null);
}
```

### `createUser`

`POST /projects/{project_id}/users`

Create a user

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, CreateUserRequest createUserRequest) async {
  await client.users.createUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', createUserRequest, null);
}
```

### `createUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.createUserPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', BeginUserPasskeyRegistrationRequest(rpId: 'example.com', rpOrigins: <String>['https://example.com']), null);
}
```

### `deleteMyIdentityLink`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.deleteMyIdentityLink('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `deleteMyPasskey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.deleteMyPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `deleteUser`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.deleteUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `deleteUserPasskey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.deleteUserPasskey('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', null);
}
```

### `getMyPasswordState`

`GET /projects/{project_id}/users/me/password`

Get my password state

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.getMyPasswordState('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getMyUser`

`GET /projects/{project_id}/users/me`

Get my user information

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.getMyUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getMyUserSchema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.getMyUserSchema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `getUser`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.getUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `getUserPasswordState`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.getUserPasswordState('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `listMyConsents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listMyConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listMyIdentityLinks`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listMyIdentityLinks('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listMyPasskeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listMyPasskeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listMyPersonalAccessTokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listMyPersonalAccessTokens(null);
}
```

### `listMySessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listMySessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listMyTeams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listMyTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `listUserIdentityLinks`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listUserIdentityLinks('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `listUserPasskeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listUserPasskeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `listUserTeams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.listUserTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `queryUsers`

`POST /projects/{project_id}/users/query`

Query users

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.queryUsers('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryUsersRequest(), null);
}
```

### `revokeMyConsent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.revokeMyConsent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `revokeMyConsents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.revokeMyConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `revokeMyPersonalAccessToken`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.revokeMyPersonalAccessToken('tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E', null);
}
```

### `revokeUserConsents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.revokeUserConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', null);
}
```

### `setUserPassword`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.setUserPassword('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', SetUserPasswordRequest(password: 'example'), null);
}
```

### `updateMyPasskey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.updateMyPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', UpdateMyPasskeyRequest(name: 'Work laptop'), null);
}
```

### `updateMyUser`

`PATCH /projects/{project_id}/users/me`

Update my user information

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, PatchMyUserRequest patchMyUserRequest) async {
  await client.users.updateMyUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', patchMyUserRequest, null);
}
```

### `updateUser`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.users.updateUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', PatchUserRequest(), null);
}
```

## `client.variables`

### `deleteVariable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.variables.deleteVariable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID', null);
}
```

### `getVariable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.variables.getVariable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID', null);
}
```

### `listVariables`

`GET /projects/{project_id}/variables`

List a project's variables

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client) async {
  await client.variables.listVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', null);
}
```

### `setVariables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> call(Client client, Map<String, VariableInput> requestBodyParam) async {
  await client.variables.setVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', requestBodyParam, null);
}
```
