# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `getApplication`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->applications->getApplication('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getApplicationRevision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->applications->getApplicationRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'apprev_01KWH3B72K7M7F0N9WD3P2E4YN');
}
```

### `publishApplication`

`POST /projects/{project_id}/applications`

Publish an application

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateApplicationRequest;

function call(Client $client, CreateApplicationRequest $createApplicationRequest): void
{
    $client->applications->publishApplication('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $createApplicationRequest);
}
```

### `queryApplications`

`POST /projects/{project_id}/applications/query`

Query applications

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryApplicationsRequest;

function call(Client $client): void
{
    $client->applications->queryApplications('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryApplicationsRequest());
}
```

### `rotateApplicationClientSecret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\RotateClientSecretRequest;
use Zitadel\Client\Models\RotateClientSecretRequestPreviousSecretsEnum;

function call(Client $client): void
{
    $client->applications->rotateApplicationClientSecret('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM', new RotateClientSecretRequest(client: 'web', previousSecrets: RotateClientSecretRequestPreviousSecretsEnum::KEEP_ONE_DAY));
}
```

## `client.authenticationAttempts`

### `createAuthAttempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateAuthAttemptRequest;

function call(Client $client): void
{
    $client->authenticationAttempts->createAuthAttempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateAuthAttemptRequest());
}
```

### `createAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\ChallengeMethod;
use Zitadel\Client\Models\IssueChallengeRequest;

function call(Client $client): void
{
    $client->authenticationAttempts->createAuthAttemptChallenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', new IssueChallengeRequest(method: ChallengeMethod::PASSWORD));
}
```

### `createAuthAttemptHandoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->authenticationAttempts->createAuthAttemptHandoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `getAuthAttempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->authenticationAttempts->getAuthAttempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `verifyAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\VerifyChallengeRequest;

function call(Client $client, VerifyChallengeRequest $verifyChallengeRequest): void
{
    $client->authenticationAttempts->verifyAuthAttemptChallenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', $verifyChallengeRequest);
}
```

## `client.branding`

### `getBranding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->branding->getBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'brnd_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listBranding`

`GET /projects/{project_id}/branding`

List branding revisions

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->branding->listBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `publishBranding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\Branding;

function call(Client $client): void
{
    $client->branding->publishBranding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new Branding());
}
```

## `client.connections`

### `getConnection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->connections->getConnection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getConnectionRevision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->connections->getConnectionRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'connrev_01KWH3B72K7M7F0N9WD3P2E4YN');
}
```

### `listConnectionRevisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->connections->listConnectionRevisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `publishConnection`

`POST /projects/{project_id}/connections`

Publish a connection

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\Connection;
use Zitadel\Client\Models\PublishConnectionRequest;

function call(Client $client): void
{
    $client->connections->publishConnection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new PublishConnectionRequest(connection: new Connection(slug: 'google', displayName: 'example')));
}
```

### `queryConnections`

`POST /projects/{project_id}/connections/query`

Query connections

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryConnectionsRequest;

function call(Client $client): void
{
    $client->connections->queryConnections('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryConnectionsRequest());
}
```

## `client.delegations`

### `getDelegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->delegations->getDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `queryDelegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryDelegationsRequest;

function call(Client $client): void
{
    $client->delegations->queryDelegations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryDelegationsRequest());
}
```

### `revokeDelegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->delegations->revokeDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

## `client.deployments`

### `createDeployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateDeploymentRequest;

function call(Client $client, CreateDeploymentRequest $createDeploymentRequest): void
{
    $client->deployments->createDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $createDeploymentRequest);
}
```

### `getDeployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->deployments->getDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `listDeploymentVariables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->deployments->listDeploymentVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `listDeployments`

`GET /projects/{project_id}/deployments`

List deployments

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->deployments->listDeployments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `rollbackDeployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->deployments->rollbackDeployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

## `client.events`

### `getEvent`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->events->getEvent('evt_01HZYABCDEFGHJKMNPQRSTVWXY', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listEvents`

`GET /projects/{project_id}/events`

List events

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->events->listEvents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

## `client.flowDefinitions`

### `getFlowDefinition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->flowDefinitions->getFlowDefinition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6');
}
```

### `listFlowDefinitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->flowDefinitions->listFlowDefinitions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `publishFlowDefinition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateFlowDefinitionRequest;
use Zitadel\Client\Models\FlowDefinition;
use Zitadel\Client\Models\FlowDefinitionStep;

function call(Client $client): void
{
    $client->flowDefinitions->publishFlowDefinition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateFlowDefinitionRequest(flowDefinition: new FlowDefinition(name: 'standard-login', userSchema: 'human-user', purposes: new \Ds\Map(['key' => 'example']), steps: new \Ds\Vector([new FlowDefinitionStep(name: 'login')]))));
}
```

## `client.flows`

### `createFlow`

`POST /projects/{project_id}/flows`

Start a flow

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateFlowRequest;
use Zitadel\Client\Models\CreateFlowRequestPurposeEnum;

function call(Client $client): void
{
    $client->flows->createFlow('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateFlowRequest(purpose: CreateFlowRequestPurposeEnum::LOGIN));
}
```

### `getFlowStep`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->flows->getFlowStep('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7');
}
```

### `submitFlowStep`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\FlowSubmitRequest;

function call(Client $client): void
{
    $client->flows->submitFlowStep('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', new FlowSubmitRequest(action: 'example'));
}
```

## `client.invitations`

### `acceptInvitation`

`POST /platform/invitations/accept`

Accept an invitation

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\InvitationTokenRequest;

function call(Client $client): void
{
    $client->invitations->acceptInvitation(new InvitationTokenRequest(token: 'example'));
}
```

### `cancelInvitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->invitations->cancelInvitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `createInvitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateInvitationRequest;

function call(Client $client, CreateInvitationRequest $createInvitationRequest): void
{
    $client->invitations->createInvitation('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $createInvitationRequest);
}
```

### `getInvitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->invitations->getInvitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listInvitations`

`GET /projects/{project_id}/invitations`

List invitations

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->invitations->listInvitations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `lookupInvitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\InvitationTokenRequest;

function call(Client $client): void
{
    $client->invitations->lookupInvitation(new InvitationTokenRequest(token: 'example'));
}
```

### `rejectInvitation`

`POST /platform/invitations/reject`

Reject an invitation

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\InvitationTokenRequest;

function call(Client $client): void
{
    $client->invitations->rejectInvitation(new InvitationTokenRequest(token: 'example'));
}
```

## `client.oAuthSettings`

### `getOAuthSettings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->oAuthSettings->getOAuthSettings('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM');
}
```

## `client.platform`

### `addPlatformOrigin`

`POST /platform/origins`

Add an origin pattern on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\ProjectOrigin;
use Zitadel\Client\Models\ProjectOriginKindEnum;

function call(Client $client): void
{
    $client->platform->addPlatformOrigin(new ProjectOrigin(pattern: 'example', kind: ProjectOriginKindEnum::PRIMARY));
}
```

### `buildPlatformRelease`

`POST /platform/releases/build`

Build a release from files on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\BuildReleaseRequest;
use Zitadel\Client\Models\ConfigurationBundle;

function call(Client $client): void
{
    $client->platform->buildPlatformRelease(new BuildReleaseRequest(bundle: new ConfigurationBundle()));
}
```

### `createPlatformAdmin`

`POST /platform/admins`

Make a user a platform admin

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreatePlatformAdminRequest;

function call(Client $client): void
{
    $client->platform->createPlatformAdmin(new CreatePlatformAdminRequest(userId: 'user_01JQ8B4M6V5H2T9X0K3N7R1C4D'));
}
```

### `createPlatformAuthAttempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateAuthAttemptRequest;

function call(Client $client): void
{
    $client->platform->createPlatformAuthAttempt(new CreateAuthAttemptRequest());
}
```

### `createPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\ChallengeMethod;
use Zitadel\Client\Models\IssueChallengeRequest;

function call(Client $client): void
{
    $client->platform->createPlatformAuthAttemptChallenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', new IssueChallengeRequest(method: ChallengeMethod::PASSWORD));
}
```

### `createPlatformAuthAttemptHandoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->createPlatformAuthAttemptHandoff('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `createPlatformDeployment`

`POST /platform/deployments`

Create a deployment on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateDeploymentRequest;

function call(Client $client, CreateDeploymentRequest $createDeploymentRequest): void
{
    $client->platform->createPlatformDeployment($createDeploymentRequest);
}
```

### `createPlatformFlow`

`POST /platform/flows`

Start a flow on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateFlowRequest;
use Zitadel\Client\Models\CreateFlowRequestPurposeEnum;

function call(Client $client): void
{
    $client->platform->createPlatformFlow(new CreateFlowRequest(purpose: CreateFlowRequestPurposeEnum::LOGIN));
}
```

### `createPlatformRelease`

`POST /platform/releases`

Create a release on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateReleasePointer;
use Zitadel\Client\Models\CreateReleaseRequest;
use Zitadel\Client\Models\ReleasePointerKind;

function call(Client $client): void
{
    $client->platform->createPlatformRelease(new CreateReleaseRequest(pointers: new \Ds\Vector([new CreateReleasePointer(kind: ReleasePointerKind::SCHEMA, revisionId: 'https://example.com/schemas/default-human-user.json')])));
}
```

### `deletePlatformAdmin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->deletePlatformAdmin('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deletePlatformVariable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->deletePlatformVariable('GITHUB_CLIENT_ID');
}
```

### `evaluatePlatformPolicy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\EvaluatePolicyRequest;

function call(Client $client, EvaluatePolicyRequest $evaluatePolicyRequest): void
{
    $client->platform->evaluatePlatformPolicy($evaluatePolicyRequest);
}
```

### `getPlatform`

`GET /platform`

Get the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatform();
}
```

### `getPlatformApplication`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformApplication('app_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getPlatformApplicationRevision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformApplicationRevision('apprev_01KWH3B72K7M7F0N9WD3P2E4YN');
}
```

### `getPlatformAuthAttempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformAuthAttempt('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `getPlatformBranding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformBranding('brnd_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getPlatformConnection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformConnection('conn_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getPlatformConnectionRevision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformConnectionRevision('connrev_01KWH3B72K7M7F0N9WD3P2E4YN');
}
```

### `getPlatformDelegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8');
}
```

### `getPlatformDeployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformDeployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `getPlatformEvent`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformEvent('evt_01HZYABCDEFGHJKMNPQRSTVWXY');
}
```

### `getPlatformFlowDefinition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformFlowDefinition('flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6');
}
```

### `getPlatformFlowStep`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformFlowStep('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7');
}
```

### `getPlatformOAuthSettings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformOAuthSettings('oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM');
}
```

### `getPlatformPolicy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformPolicy('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5');
}
```

### `getPlatformPolicyRevision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformPolicyRevision('polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6');
}
```

### `getPlatformRelease`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformRelease('rel_01KX3RG8A7F0N9WD3P2E4YM5C1');
}
```

### `getPlatformSchema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformSchema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM');
}
```

### `getPlatformVariable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->getPlatformVariable('GITHUB_CLIENT_ID');
}
```

### `listPlatformAdmins`

`GET /platform/admins`

List the platform admins

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformAdmins();
}
```

### `listPlatformBranding`

`GET /platform/branding`

List branding revisions on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformBranding();
}
```

### `listPlatformConnectionRevisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformConnectionRevisions('conn_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listPlatformDeploymentVariables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformDeploymentVariables('dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `listPlatformDeployments`

`GET /platform/deployments`

List deployments on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformDeployments();
}
```

### `listPlatformEvents`

`GET /platform/events`

List events on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformEvents();
}
```

### `listPlatformFlowDefinitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformFlowDefinitions();
}
```

### `listPlatformPolicies`

`GET /platform/policies`

List policies on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformPolicies();
}
```

### `listPlatformPolicyRevisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformPolicyRevisions('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5');
}
```

### `listPlatformPreviews`

`GET /platform/previews`

List a project's previews on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformPreviews();
}
```

### `listPlatformReleases`

`GET /platform/releases`

List releases on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformReleases();
}
```

### `listPlatformSchemas`

`GET /platform/schemas`

List schemas on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformSchemas();
}
```

### `listPlatformVariables`

`GET /platform/variables`

List a project's variables on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->listPlatformVariables();
}
```

### `publishPlatformApplication`

`POST /platform/applications`

Publish an application on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateApplicationRequest;

function call(Client $client, CreateApplicationRequest $createApplicationRequest): void
{
    $client->platform->publishPlatformApplication($createApplicationRequest);
}
```

### `publishPlatformBranding`

`POST /platform/branding`

Publish a branding revision on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\Branding;

function call(Client $client): void
{
    $client->platform->publishPlatformBranding(new Branding());
}
```

### `publishPlatformConnection`

`POST /platform/connections`

Publish a connection on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\Connection;
use Zitadel\Client\Models\PublishConnectionRequest;

function call(Client $client): void
{
    $client->platform->publishPlatformConnection(new PublishConnectionRequest(connection: new Connection(slug: 'google', displayName: 'example')));
}
```

### `publishPlatformFlowDefinition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateFlowDefinitionRequest;
use Zitadel\Client\Models\FlowDefinition;
use Zitadel\Client\Models\FlowDefinitionStep;

function call(Client $client): void
{
    $client->platform->publishPlatformFlowDefinition(new CreateFlowDefinitionRequest(flowDefinition: new FlowDefinition(name: 'standard-login', userSchema: 'human-user', purposes: new \Ds\Map(['key' => 'example']), steps: new \Ds\Vector([new FlowDefinitionStep(name: 'login')]))));
}
```

### `publishPlatformPolicy`

`POST /platform/policies`

Publish a policy on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PublishPolicyRequest;

function call(Client $client, PublishPolicyRequest $publishPolicyRequest): void
{
    $client->platform->publishPlatformPolicy($publishPolicyRequest);
}
```

### `publishPlatformSchema`

`POST /platform/schemas`

Publish a schema on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PublishSchemaRequest;

function call(Client $client, PublishSchemaRequest $publishSchemaRequest): void
{
    $client->platform->publishPlatformSchema($publishSchemaRequest);
}
```

### `queryPlatformApplications`

`POST /platform/applications/query`

Query applications on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryApplicationsRequest;

function call(Client $client): void
{
    $client->platform->queryPlatformApplications(new QueryApplicationsRequest());
}
```

### `queryPlatformConnections`

`POST /platform/connections/query`

Query connections on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryConnectionsRequest;

function call(Client $client): void
{
    $client->platform->queryPlatformConnections(new QueryConnectionsRequest());
}
```

### `queryPlatformDelegations`

`POST /platform/delegations/query`

Query delegations on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryDelegationsRequest;

function call(Client $client): void
{
    $client->platform->queryPlatformDelegations(new QueryDelegationsRequest());
}
```

### `removePlatformOrigin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\RemoveProjectOriginRequest;

function call(Client $client): void
{
    $client->platform->removePlatformOrigin(new RemoveProjectOriginRequest(pattern: 'https://app.example.com'));
}
```

### `removePlatformPreview`

`POST /platform/previews/remove`

Remove a preview on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\RemovePreviewRequest;

function call(Client $client): void
{
    $client->platform->removePlatformPreview(new RemovePreviewRequest(origin: 'https://app.acme.com'));
}
```

### `revokePlatformDelegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->revokePlatformDelegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8');
}
```

### `revokePlatformRelease`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->revokePlatformRelease('rel_01KX3RG8A7F0N9WD3P2E4YM5C1');
}
```

### `rollbackPlatformDeployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platform->rollbackPlatformDeployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5');
}
```

### `rotatePlatformApplicationClientSecret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\RotateClientSecretRequest;
use Zitadel\Client\Models\RotateClientSecretRequestPreviousSecretsEnum;

function call(Client $client): void
{
    $client->platform->rotatePlatformApplicationClientSecret('app_01KWH3B72K7M7F0N9WD3P2E4YM', new RotateClientSecretRequest(client: 'web', previousSecrets: RotateClientSecretRequestPreviousSecretsEnum::KEEP_ONE_DAY));
}
```

### `setPlatformVariables`

`PATCH /platform/variables`

Set a project's variables on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client, \Ds\Map $requestBody): void
{
    $client->platform->setPlatformVariables($requestBody);
}
```

### `submitPlatformFlowStep`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\FlowSubmitRequest;

function call(Client $client): void
{
    $client->platform->submitPlatformFlowStep('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', new FlowSubmitRequest(action: 'example'));
}
```

### `updatePlatform`

`PATCH /platform`

Update the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PatchProjectRequest;

function call(Client $client): void
{
    $client->platform->updatePlatform(new PatchProjectRequest());
}
```

### `verifyPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\VerifyChallengeRequest;

function call(Client $client, VerifyChallengeRequest $verifyChallengeRequest): void
{
    $client->platform->verifyPlatformAuthAttemptChallenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', $verifyChallengeRequest);
}
```

## `client.platformAccounts`

### `completeMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CompleteMyPasskeyRegistrationRequest;

function call(Client $client, CompleteMyPasskeyRegistrationRequest $completeMyPasskeyRegistrationRequest): void
{
    $client->platformAccounts->completeMyPlatformPasskeyRegistration('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', $completeMyPasskeyRegistrationRequest);
}
```

### `completePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\FinishUserPasskeyRegistrationRequest;

function call(Client $client, FinishUserPasskeyRegistrationRequest $finishUserPasskeyRegistrationRequest): void
{
    $client->platformAccounts->completePlatformUserPasskeyRegistration('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', $finishUserPasskeyRegistrationRequest);
}
```

### `createMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Api\Options\CreateMyPlatformPasskeyRegistrationOptions;
use Zitadel\Client\Models\CreateMyPasskeyRegistrationRequest;

function call(Client $client): void
{
    $client->platformAccounts->createMyPlatformPasskeyRegistration(new CreateMyPasskeyRegistrationRequest(authAttemptId: 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), options: new CreateMyPlatformPasskeyRegistrationOptions(origin: 'https://www.acme.com'));
}
```

### `createPlatformSession`

`POST /platform/sessions`

Create an anonymous session on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateSessionRequest;

function call(Client $client): void
{
    $client->platformAccounts->createPlatformSession(new CreateSessionRequest());
}
```

### `createPlatformTeam`

`POST /platform/teams`

Create a team on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateTeamRequest;

function call(Client $client): void
{
    $client->platformAccounts->createPlatformTeam(new CreateTeamRequest(name: 'example'));
}
```

### `createPlatformTeamMembership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateTeamMembershipRequest;

function call(Client $client): void
{
    $client->platformAccounts->createPlatformTeamMembership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', new CreateTeamMembershipRequest(userId: 'user_01KWH3B72K7M7F0N9WD3P2E4YM'));
}
```

### `createPlatformUser`

`POST /platform/users`

Create a user on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateUserRequest;

function call(Client $client, CreateUserRequest $createUserRequest): void
{
    $client->platformAccounts->createPlatformUser($createUserRequest);
}
```

### `createPlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\BeginUserPasskeyRegistrationRequest;

function call(Client $client): void
{
    $client->platformAccounts->createPlatformUserPasskeyRegistration('user_01KWH3B72K7M7F0N9WD3P2E4YM', new BeginUserPasskeyRegistrationRequest(rpId: 'example.com', rpOrigins: new \Ds\Vector(['https://example.com'])));
}
```

### `deactivatePlatformTeam`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->deactivatePlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1');
}
```

### `deleteMyPlatformIdentityLink`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->deleteMyPlatformIdentityLink('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD');
}
```

### `deleteMyPlatformPasskey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->deleteMyPlatformPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD');
}
```

### `deletePlatformTeamMembership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->deletePlatformTeamMembership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deletePlatformTeamRole`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->deletePlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deletePlatformUser`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->deletePlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deletePlatformUserPasskey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->deletePlatformUserPasskey('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD');
}
```

### `exchangePlatformHandoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\ExchangeRequest;

function call(Client $client): void
{
    $client->platformAccounts->exchangePlatformHandoff(new ExchangeRequest(handoffToken: 'handoff_abc123def456xyz'));
}
```

### `getMyPlatformPasswordState`

`GET /platform/users/me/password`

Get my password state on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getMyPlatformPasswordState();
}
```

### `getMyPlatformSession`

`GET /platform/sessions/me`

Get my session on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getMyPlatformSession();
}
```

### `getMyPlatformSessionCsrfToken`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getMyPlatformSessionCsrfToken();
}
```

### `getMyPlatformUser`

`GET /platform/users/me`

Get my user information on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getMyPlatformUser();
}
```

### `getMyPlatformUserSchema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getMyPlatformUserSchema();
}
```

### `getPlatformSession`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getPlatformSession('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `getPlatformTeam`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getPlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1');
}
```

### `getPlatformTeamRole`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getPlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getPlatformUser`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getPlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getPlatformUserPasswordState`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->getPlatformUserPasswordState('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listMyPlatformConsents`

`GET /platform/users/me/consents`

List my consents on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->listMyPlatformConsents();
}
```

### `listMyPlatformIdentityLinks`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->listMyPlatformIdentityLinks();
}
```

### `listMyPlatformPasskeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->listMyPlatformPasskeys();
}
```

### `listMyPlatformSessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->listMyPlatformSessions();
}
```

### `listMyPlatformTeams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->listMyPlatformTeams();
}
```

### `listPlatformUserIdentityLinks`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->listPlatformUserIdentityLinks('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listPlatformUserPasskeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->listPlatformUserPasskeys('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listPlatformUserTeams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->listPlatformUserTeams('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `queryPlatformSessions`

`POST /platform/sessions/query`

Query sessions on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QuerySessionsRequest;

function call(Client $client): void
{
    $client->platformAccounts->queryPlatformSessions(new QuerySessionsRequest());
}
```

### `queryPlatformTeams`

`POST /platform/teams/query`

Query teams on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryTeamsRequest;

function call(Client $client): void
{
    $client->platformAccounts->queryPlatformTeams(new QueryTeamsRequest());
}
```

### `queryPlatformUsers`

`POST /platform/users/query`

Query users on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryUsersRequest;

function call(Client $client): void
{
    $client->platformAccounts->queryPlatformUsers(new QueryUsersRequest());
}
```

### `revokeMyPlatformConsent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->revokeMyPlatformConsent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E');
}
```

### `revokeMyPlatformConsents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->revokeMyPlatformConsents();
}
```

### `revokeMyPlatformSession`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->revokeMyPlatformSession();
}
```

### `revokePlatformSession`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->revokePlatformSession('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `revokePlatformUserConsents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->platformAccounts->revokePlatformUserConsents('user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `setPlatformTeamRole`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\SetTeamRoleRequest;
use Zitadel\Client\Models\TeamRoleName;

function call(Client $client): void
{
    $client->platformAccounts->setPlatformTeamRole('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', new SetTeamRoleRequest(role: TeamRoleName::ADMIN));
}
```

### `setPlatformUserPassword`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\SetUserPasswordRequest;

function call(Client $client): void
{
    $client->platformAccounts->setPlatformUserPassword('user_01KWH3B72K7M7F0N9WD3P2E4YM', new SetUserPasswordRequest(password: 'example'));
}
```

### `updateMyPlatformPasskey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\UpdateMyPasskeyRequest;

function call(Client $client): void
{
    $client->platformAccounts->updateMyPlatformPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', new UpdateMyPasskeyRequest(name: 'Work laptop'));
}
```

### `updateMyPlatformUser`

`PATCH /platform/users/me`

Update my user information on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PatchMyUserRequest;

function call(Client $client, PatchMyUserRequest $patchMyUserRequest): void
{
    $client->platformAccounts->updateMyPlatformUser($patchMyUserRequest);
}
```

### `updatePlatformTeam`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\UpdateTeamRequest;

function call(Client $client): void
{
    $client->platformAccounts->updatePlatformTeam('team_01KZZY8PX8K8ATNVDSMRCZY4N1', new UpdateTeamRequest());
}
```

### `updatePlatformUser`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PatchUserRequest;

function call(Client $client): void
{
    $client->platformAccounts->updatePlatformUser('user_01KWH3B72K7M7F0N9WD3P2E4YM', new PatchUserRequest());
}
```

## `client.policies`

### `evaluatePolicy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\EvaluatePolicyRequest;

function call(Client $client, EvaluatePolicyRequest $evaluatePolicyRequest): void
{
    $client->policies->evaluatePolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $evaluatePolicyRequest);
}
```

### `getPolicy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->policies->getPolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5');
}
```

### `getPolicyRevision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->policies->getPolicyRevision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6');
}
```

### `listPolicies`

`GET /projects/{project_id}/policies`

List policies

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->policies->listPolicies('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listPolicyRevisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->policies->listPolicyRevisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5');
}
```

### `publishPolicy`

`POST /projects/{project_id}/policies`

Publish a policy

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PublishPolicyRequest;

function call(Client $client, PublishPolicyRequest $publishPolicyRequest): void
{
    $client->policies->publishPolicy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $publishPolicyRequest);
}
```

## `client.previews`

### `listProjectPreviews`

`GET /projects/{project_id}/previews`

List a project's previews

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->previews->listProjectPreviews('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `removeProjectPreview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\RemovePreviewRequest;

function call(Client $client): void
{
    $client->previews->removeProjectPreview('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new RemovePreviewRequest(origin: 'https://app.acme.com'));
}
```

## `client.projects`

### `addProjectOrigin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\ProjectOrigin;
use Zitadel\Client\Models\ProjectOriginKindEnum;

function call(Client $client): void
{
    $client->projects->addProjectOrigin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new ProjectOrigin(pattern: 'example', kind: ProjectOriginKindEnum::PRIMARY));
}
```

### `completeProjectClaim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CompleteClaimRequest;

function call(Client $client): void
{
    $client->projects->completeProjectClaim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CompleteClaimRequest(challengeId: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'));
}
```

### `createProject`

`POST /projects`

Create a project

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateProjectRequest;

function call(Client $client): void
{
    $client->projects->createProject(new CreateProjectRequest(name: 'example'));
}
```

### `createProjectClaim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->projects->createProjectClaim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getProject`

`GET /projects/{project_id}`

Get a project by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->projects->getProject('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getProjectClaimStatus`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Api\Options\GetProjectClaimStatusOptions;

function call(Client $client): void
{
    $client->projects->getProjectClaimStatus('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', options: new GetProjectClaimStatusOptions(challengeId: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'));
}
```

### `getProjectClaimWindow`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Api\Options\GetProjectClaimWindowOptions;

function call(Client $client): void
{
    $client->projects->getProjectClaimWindow('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', options: new GetProjectClaimWindowOptions(challengeId: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'));
}
```

### `listMyProjects`

`GET /platform/users/me/projects`

List the projects I can act on

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->projects->listMyProjects();
}
```

### `listProjectMembers`

`GET /projects/{project_id}/members`

List the members of a project

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->projects->listProjectMembers('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `queryProjects`

`POST /projects/query`

Query projects

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryProjectsRequest;

function call(Client $client): void
{
    $client->projects->queryProjects(new QueryProjectsRequest());
}
```

### `removeProjectOrigin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\RemoveProjectOriginRequest;

function call(Client $client): void
{
    $client->projects->removeProjectOrigin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new RemoveProjectOriginRequest(pattern: 'https://app.example.com'));
}
```

### `updateProject`

`PATCH /projects/{project_id}`

Update a project

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PatchProjectRequest;

function call(Client $client): void
{
    $client->projects->updateProject('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new PatchProjectRequest());
}
```

## `client.releases`

### `buildRelease`

`POST /projects/{project_id}/releases/build`

Build a release from files

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\BuildReleaseRequest;
use Zitadel\Client\Models\ConfigurationBundle;

function call(Client $client): void
{
    $client->releases->buildRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new BuildReleaseRequest(bundle: new ConfigurationBundle()));
}
```

### `createRelease`

`POST /projects/{project_id}/releases`

Create a release

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateReleasePointer;
use Zitadel\Client\Models\CreateReleaseRequest;
use Zitadel\Client\Models\ReleasePointerKind;

function call(Client $client): void
{
    $client->releases->createRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateReleaseRequest(pointers: new \Ds\Vector([new CreateReleasePointer(kind: ReleasePointerKind::SCHEMA, revisionId: 'https://example.com/schemas/default-human-user.json')])));
}
```

### `getRelease`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->releases->getRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1');
}
```

### `listReleases`

`GET /projects/{project_id}/releases`

List releases

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->releases->listReleases('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `revokeRelease`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->releases->revokeRelease('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1');
}
```

## `client.roleAssignments`

### `createRoleAssignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateRoleAssignmentRequest;
use Zitadel\Client\Models\CreateRoleAssignmentRequestRoleEnum;

function call(Client $client): void
{
    $client->roleAssignments->createRoleAssignment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateRoleAssignmentRequest(role: CreateRoleAssignmentRequestRoleEnum::VIEWER));
}
```

### `deleteRoleAssignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->roleAssignments->deleteRoleAssignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getRoleAssignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->roleAssignments->getRoleAssignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `queryRoleAssignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryRoleAssignmentsRequest;

function call(Client $client): void
{
    $client->roleAssignments->queryRoleAssignments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryRoleAssignmentsRequest());
}
```

## `client.schemas`

### `getSchema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->schemas->getSchema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listSchemas`

`GET /projects/{project_id}/schemas`

List schemas

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->schemas->listSchemas('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `publishSchema`

`POST /projects/{project_id}/schemas`

Publish a schema

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PublishSchemaRequest;

function call(Client $client, PublishSchemaRequest $publishSchemaRequest): void
{
    $client->schemas->publishSchema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $publishSchemaRequest);
}
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\SearchRequest;
use Zitadel\Client\Models\SearchResultType;

function call(Client $client): void
{
    $client->search->search(new SearchRequest(query: 'ann@example.com', types: new \Ds\Set([SearchResultType::USER])));
}
```

## `client.sessions`

### `createSession`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateSessionRequest;

function call(Client $client): void
{
    $client->sessions->createSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateSessionRequest());
}
```

### `exchangeHandoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\ExchangeRequest;

function call(Client $client): void
{
    $client->sessions->exchangeHandoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new ExchangeRequest(handoffToken: 'handoff_abc123def456xyz'));
}
```

### `getMySession`

`GET /projects/{project_id}/sessions/me`

Get my session

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->sessions->getMySession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getMySessionCsrfToken`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->sessions->getMySessionCsrfToken('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getSession`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->sessions->getSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

### `querySessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QuerySessionsRequest;

function call(Client $client): void
{
    $client->sessions->querySessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QuerySessionsRequest());
}
```

### `revokeMySession`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->sessions->revokeMySession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `revokeSession`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->sessions->revokeSession('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C');
}
```

## `client.signIn`

### `createSignIn`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateSignInRequest;

function call(Client $client): void
{
    $client->signIn->createSignIn('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateSignInRequest(origin: 'https://shop.example.com'));
}
```

### `createSignUp`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateSignUpRequest;

function call(Client $client): void
{
    $client->signIn->createSignUp('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateSignUpRequest(origin: 'https://shop.example.com'));
}
```

### `verifySignIn`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\VerifySignInRequest;

function call(Client $client): void
{
    $client->signIn->verifySignIn('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', new VerifySignInRequest(origin: 'https://shop.example.com'));
}
```

## `client.system`

### `getLive`

`GET /livez`

Check the server's liveness

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->system->getLive();
}
```

### `getReady`

`GET /readyz`

Check the server's readiness

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->system->getReady();
}
```

## `client.teams`

### `createTeam`

`POST /projects/{project_id}/teams`

Create a team

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateTeamRequest;

function call(Client $client): void
{
    $client->teams->createTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateTeamRequest(name: 'example'));
}
```

### `createTeamMembership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateTeamMembershipRequest;

function call(Client $client): void
{
    $client->teams->createTeamMembership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', new CreateTeamMembershipRequest(userId: 'user_01KWH3B72K7M7F0N9WD3P2E4YM'));
}
```

### `deactivateTeam`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->teams->deactivateTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1');
}
```

### `deleteTeamMembership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->teams->deleteTeamMembership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getTeam`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->teams->getTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1');
}
```

### `queryTeams`

`POST /projects/{project_id}/teams/query`

Query teams

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryTeamsRequest;

function call(Client $client): void
{
    $client->teams->queryTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryTeamsRequest());
}
```

### `updateTeam`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\UpdateTeamRequest;

function call(Client $client): void
{
    $client->teams->updateTeam('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', new UpdateTeamRequest());
}
```

## `client.users`

### `completeMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CompleteMyPasskeyRegistrationRequest;

function call(Client $client, CompleteMyPasskeyRegistrationRequest $completeMyPasskeyRegistrationRequest): void
{
    $client->users->completeMyPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', $completeMyPasskeyRegistrationRequest);
}
```

### `completeUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\FinishUserPasskeyRegistrationRequest;

function call(Client $client, FinishUserPasskeyRegistrationRequest $finishUserPasskeyRegistrationRequest): void
{
    $client->users->completeUserPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', $finishUserPasskeyRegistrationRequest);
}
```

### `createMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Api\Options\CreateMyPasskeyRegistrationOptions;
use Zitadel\Client\Models\CreateMyPasskeyRegistrationRequest;

function call(Client $client): void
{
    $client->users->createMyPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new CreateMyPasskeyRegistrationRequest(authAttemptId: 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), options: new CreateMyPasskeyRegistrationOptions(origin: 'https://www.acme.com'));
}
```

### `createMyPersonalAccessToken`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreatePersonalAccessTokenRequest;

function call(Client $client): void
{
    $client->users->createMyPersonalAccessToken(new CreatePersonalAccessTokenRequest(name: 'Deploy from CI', scopes: new \Ds\Set(['example']), expiresAt: new \DateTime('2027-03-02T10:00Z')));
}
```

### `createUser`

`POST /projects/{project_id}/users`

Create a user

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\CreateUserRequest;

function call(Client $client, CreateUserRequest $createUserRequest): void
{
    $client->users->createUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $createUserRequest);
}
```

### `createUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\BeginUserPasskeyRegistrationRequest;

function call(Client $client): void
{
    $client->users->createUserPasskeyRegistration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', new BeginUserPasskeyRegistrationRequest(rpId: 'example.com', rpOrigins: new \Ds\Vector(['https://example.com'])));
}
```

### `deleteMyIdentityLink`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->deleteMyIdentityLink('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `deleteMyPasskey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->deleteMyPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `deleteUser`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->deleteUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `deleteUserPasskey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->deleteUserPasskey('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD');
}
```

### `getMyPasswordState`

`GET /projects/{project_id}/users/me/password`

Get my password state

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->getMyPasswordState('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getMyUser`

`GET /projects/{project_id}/users/me`

Get my user information

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->getMyUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getMyUserSchema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->getMyUserSchema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `getUser`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->getUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `getUserPasswordState`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->getUserPasswordState('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listMyConsents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listMyConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listMyIdentityLinks`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listMyIdentityLinks('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listMyPasskeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listMyPasskeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listMyPersonalAccessTokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listMyPersonalAccessTokens();
}
```

### `listMySessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listMySessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listMyTeams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listMyTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `listUserIdentityLinks`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listUserIdentityLinks('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listUserPasskeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listUserPasskeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `listUserTeams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->listUserTeams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `queryUsers`

`POST /projects/{project_id}/users/query`

Query users

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\QueryUsersRequest;

function call(Client $client): void
{
    $client->users->queryUsers('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new QueryUsersRequest());
}
```

### `revokeMyConsent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->revokeMyConsent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `revokeMyConsents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->revokeMyConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `revokeMyPersonalAccessToken`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->revokeMyPersonalAccessToken('tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E');
}
```

### `revokeUserConsents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->users->revokeUserConsents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM');
}
```

### `setUserPassword`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\SetUserPasswordRequest;

function call(Client $client): void
{
    $client->users->setUserPassword('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', new SetUserPasswordRequest(password: 'example'));
}
```

### `updateMyPasskey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\UpdateMyPasskeyRequest;

function call(Client $client): void
{
    $client->users->updateMyPasskey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', new UpdateMyPasskeyRequest(name: 'Work laptop'));
}
```

### `updateMyUser`

`PATCH /projects/{project_id}/users/me`

Update my user information

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PatchMyUserRequest;

function call(Client $client, PatchMyUserRequest $patchMyUserRequest): void
{
    $client->users->updateMyUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $patchMyUserRequest);
}
```

### `updateUser`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Models\PatchUserRequest;

function call(Client $client): void
{
    $client->users->updateUser('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', new PatchUserRequest());
}
```

## `client.variables`

### `deleteVariable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->variables->deleteVariable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID');
}
```

### `getVariable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->variables->getVariable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID');
}
```

### `listVariables`

`GET /projects/{project_id}/variables`

List a project's variables

```php file
use Zitadel\Client\Client;

function call(Client $client): void
{
    $client->variables->listVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5');
}
```

### `setVariables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```php file
use Zitadel\Client\Client;

function call(Client $client, \Ds\Map $requestBody): void
{
    $client->variables->setVariables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', $requestBody);
}
```
