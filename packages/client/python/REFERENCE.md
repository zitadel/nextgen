# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `get_application`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.applications.get_application('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `get_application_revision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.applications.get_application_revision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'apprev_01KWH3B72K7M7F0N9WD3P2E4YN')
```

### `publish_application`

`POST /projects/{project_id}/applications`

Publish an application

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateApplicationRequest

async def call(client: Client, create_application_request: CreateApplicationRequest) -> None:
    await client.applications.publish_application('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', create_application_request)
```

### `query_applications`

`POST /projects/{project_id}/applications/query`

Query applications

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryApplicationsRequest

async def call(client: Client) -> None:
    await client.applications.query_applications('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryApplicationsRequest())
```

### `rotate_application_client_secret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```python file
from zitadel_client.client import Client
from zitadel_client.models import RotateClientSecretRequest
from zitadel_client.models.rotate_client_secret_request import RotateClientSecretRequestPreviousSecretsEnum

async def call(client: Client) -> None:
    await client.applications.rotate_application_client_secret('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM', RotateClientSecretRequest(client='web', previous_secrets=RotateClientSecretRequestPreviousSecretsEnum.KEEP_ONE_DAY))
```

## `client.authentication_attempts`

### `create_auth_attempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateAuthAttemptRequest

async def call(client: Client) -> None:
    await client.authentication_attempts.create_auth_attempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateAuthAttemptRequest())
```

### `create_auth_attempt_challenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```python file
from zitadel_client.client import Client
from zitadel_client.models import ChallengeMethod
from zitadel_client.models import IssueChallengeRequest

async def call(client: Client) -> None:
    await client.authentication_attempts.create_auth_attempt_challenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', IssueChallengeRequest(method=ChallengeMethod.PASSWORD))
```

### `create_auth_attempt_handoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.authentication_attempts.create_auth_attempt_handoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
```

### `get_auth_attempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.authentication_attempts.get_auth_attempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
```

### `verify_auth_attempt_challenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```python file
from zitadel_client.client import Client
from zitadel_client.models import VerifyChallengeRequest

async def call(client: Client, verify_challenge_request: VerifyChallengeRequest) -> None:
    await client.authentication_attempts.verify_auth_attempt_challenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', verify_challenge_request)
```

## `client.branding`

### `get_branding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.branding.get_branding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'brnd_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_branding`

`GET /projects/{project_id}/branding`

List branding revisions

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.branding.list_branding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `publish_branding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```python file
from zitadel_client.client import Client
from zitadel_client.models import Branding

async def call(client: Client) -> None:
    await client.branding.publish_branding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', Branding())
```

## `client.connections`

### `get_connection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.connections.get_connection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `get_connection_revision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.connections.get_connection_revision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'connrev_01KWH3B72K7M7F0N9WD3P2E4YN')
```

### `list_connection_revisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.connections.list_connection_revisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `publish_connection`

`POST /projects/{project_id}/connections`

Publish a connection

```python file
from zitadel_client.client import Client
from zitadel_client.models import Connection
from zitadel_client.models import PublishConnectionRequest

async def call(client: Client) -> None:
    await client.connections.publish_connection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', PublishConnectionRequest(connection=Connection(slug='google', display_name='example')))
```

### `query_connections`

`POST /projects/{project_id}/connections/query`

Query connections

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryConnectionsRequest

async def call(client: Client) -> None:
    await client.connections.query_connections('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryConnectionsRequest())
```

## `client.delegations`

### `get_delegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.delegations.get_delegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `query_delegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryDelegationsRequest

async def call(client: Client) -> None:
    await client.delegations.query_delegations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryDelegationsRequest())
```

### `revoke_delegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.delegations.revoke_delegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

## `client.deployments`

### `create_deployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateDeploymentRequest

async def call(client: Client, create_deployment_request: CreateDeploymentRequest) -> None:
    await client.deployments.create_deployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', create_deployment_request)
```

### `get_deployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.deployments.get_deployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
```

### `list_deployment_variables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.deployments.list_deployment_variables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
```

### `list_deployments`

`GET /projects/{project_id}/deployments`

List deployments

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.deployments.list_deployments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `rollback_deployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.deployments.rollback_deployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
```

## `client.events`

### `get_event`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.events.get_event('evt_01HZYABCDEFGHJKMNPQRSTVWXY', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_events`

`GET /projects/{project_id}/events`

List events

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.events.list_events('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

## `client.flow_definitions`

### `get_flow_definition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.flow_definitions.get_flow_definition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6')
```

### `list_flow_definitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.flow_definitions.list_flow_definitions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `publish_flow_definition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateFlowDefinitionRequest
from zitadel_client.models import FlowDefinition
from zitadel_client.models import FlowDefinitionStep

async def call(client: Client) -> None:
    await client.flow_definitions.publish_flow_definition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateFlowDefinitionRequest(flow_definition=FlowDefinition(name='standard-login', user_schema='human-user', purposes={'key': 'example'}, steps=[FlowDefinitionStep(name='login')])))
```

## `client.flows`

### `create_flow`

`POST /projects/{project_id}/flows`

Start a flow

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateFlowRequest
from zitadel_client.models.create_flow_request import CreateFlowRequestPurposeEnum

async def call(client: Client) -> None:
    await client.flows.create_flow('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateFlowRequest(purpose=CreateFlowRequestPurposeEnum.LOGIN))
```

### `get_flow_step`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.flows.get_flow_step('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7')
```

### `submit_flow_step`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```python file
from zitadel_client.client import Client
from zitadel_client.models import FlowSubmitRequest

async def call(client: Client) -> None:
    await client.flows.submit_flow_step('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', FlowSubmitRequest(action='example'))
```

## `client.invitations`

### `accept_invitation`

`POST /platform/invitations/accept`

Accept an invitation

```python file
from zitadel_client.client import Client
from zitadel_client.models import InvitationTokenRequest

async def call(client: Client) -> None:
    await client.invitations.accept_invitation(InvitationTokenRequest(token='example'))
```

### `cancel_invitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.invitations.cancel_invitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `create_invitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateInvitationRequest

async def call(client: Client, create_invitation_request: CreateInvitationRequest) -> None:
    await client.invitations.create_invitation('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', create_invitation_request)
```

### `get_invitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.invitations.get_invitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_invitations`

`GET /projects/{project_id}/invitations`

List invitations

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.invitations.list_invitations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `lookup_invitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```python file
from zitadel_client.client import Client
from zitadel_client.models import InvitationTokenRequest

async def call(client: Client) -> None:
    await client.invitations.lookup_invitation(InvitationTokenRequest(token='example'))
```

### `reject_invitation`

`POST /platform/invitations/reject`

Reject an invitation

```python file
from zitadel_client.client import Client
from zitadel_client.models import InvitationTokenRequest

async def call(client: Client) -> None:
    await client.invitations.reject_invitation(InvitationTokenRequest(token='example'))
```

## `client.o_auth_settings`

### `get_o_auth_settings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.o_auth_settings.get_o_auth_settings('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM')
```

## `client.platform`

### `add_platform_origin`

`POST /platform/origins`

Add an origin pattern on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import ProjectOrigin
from zitadel_client.models.project_origin import ProjectOriginKindEnum

async def call(client: Client) -> None:
    await client.platform.add_platform_origin(ProjectOrigin(pattern='example', kind=ProjectOriginKindEnum.PRIMARY))
```

### `build_platform_release`

`POST /platform/releases/build`

Build a release from files on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import BuildReleaseRequest
from zitadel_client.models import ConfigurationBundle

async def call(client: Client) -> None:
    await client.platform.build_platform_release(BuildReleaseRequest(bundle=ConfigurationBundle()))
```

### `create_platform_admin`

`POST /platform/admins`

Make a user a platform admin

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreatePlatformAdminRequest

async def call(client: Client) -> None:
    await client.platform.create_platform_admin(CreatePlatformAdminRequest(user_id='user_01JQ8B4M6V5H2T9X0K3N7R1C4D'))
```

### `create_platform_auth_attempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateAuthAttemptRequest

async def call(client: Client) -> None:
    await client.platform.create_platform_auth_attempt(CreateAuthAttemptRequest())
```

### `create_platform_auth_attempt_challenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import ChallengeMethod
from zitadel_client.models import IssueChallengeRequest

async def call(client: Client) -> None:
    await client.platform.create_platform_auth_attempt_challenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', IssueChallengeRequest(method=ChallengeMethod.PASSWORD))
```

### `create_platform_auth_attempt_handoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.create_platform_auth_attempt_handoff('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
```

### `create_platform_deployment`

`POST /platform/deployments`

Create a deployment on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateDeploymentRequest

async def call(client: Client, create_deployment_request: CreateDeploymentRequest) -> None:
    await client.platform.create_platform_deployment(create_deployment_request)
```

### `create_platform_flow`

`POST /platform/flows`

Start a flow on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateFlowRequest
from zitadel_client.models.create_flow_request import CreateFlowRequestPurposeEnum

async def call(client: Client) -> None:
    await client.platform.create_platform_flow(CreateFlowRequest(purpose=CreateFlowRequestPurposeEnum.LOGIN))
```

### `create_platform_release`

`POST /platform/releases`

Create a release on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateReleasePointer
from zitadel_client.models import CreateReleaseRequest
from zitadel_client.models import ReleasePointerKind

async def call(client: Client) -> None:
    await client.platform.create_platform_release(CreateReleaseRequest(pointers=[CreateReleasePointer(kind=ReleasePointerKind.SCHEMA, revision_id='https://example.com/schemas/default-human-user.json')]))
```

### `delete_platform_admin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.delete_platform_admin('user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `delete_platform_variable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.delete_platform_variable('GITHUB_CLIENT_ID')
```

### `evaluate_platform_policy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import EvaluatePolicyRequest

async def call(client: Client, evaluate_policy_request: EvaluatePolicyRequest) -> None:
    await client.platform.evaluate_platform_policy(evaluate_policy_request)
```

### `get_platform`

`GET /platform`

Get the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform()
```

### `get_platform_application`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_application('app_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `get_platform_application_revision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_application_revision('apprev_01KWH3B72K7M7F0N9WD3P2E4YN')
```

### `get_platform_auth_attempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_auth_attempt('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
```

### `get_platform_branding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_branding('brnd_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_platform_connection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_connection('conn_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `get_platform_connection_revision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_connection_revision('connrev_01KWH3B72K7M7F0N9WD3P2E4YN')
```

### `get_platform_delegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_delegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8')
```

### `get_platform_deployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_deployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
```

### `get_platform_event`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_event('evt_01HZYABCDEFGHJKMNPQRSTVWXY')
```

### `get_platform_flow_definition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_flow_definition('flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6')
```

### `get_platform_flow_step`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_flow_step('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7')
```

### `get_platform_o_auth_settings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_o_auth_settings('oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM')
```

### `get_platform_policy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_policy('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5')
```

### `get_platform_policy_revision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_policy_revision('polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6')
```

### `get_platform_release`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_release('rel_01KX3RG8A7F0N9WD3P2E4YM5C1')
```

### `get_platform_schema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_schema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM')
```

### `get_platform_variable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.get_platform_variable('GITHUB_CLIENT_ID')
```

### `list_platform_admins`

`GET /platform/admins`

List the platform admins

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_admins()
```

### `list_platform_branding`

`GET /platform/branding`

List branding revisions on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_branding()
```

### `list_platform_connection_revisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_connection_revisions('conn_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `list_platform_deployment_variables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_deployment_variables('dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
```

### `list_platform_deployments`

`GET /platform/deployments`

List deployments on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_deployments()
```

### `list_platform_events`

`GET /platform/events`

List events on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_events()
```

### `list_platform_flow_definitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_flow_definitions()
```

### `list_platform_policies`

`GET /platform/policies`

List policies on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_policies()
```

### `list_platform_policy_revisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_policy_revisions('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5')
```

### `list_platform_previews`

`GET /platform/previews`

List a project's previews on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_previews()
```

### `list_platform_releases`

`GET /platform/releases`

List releases on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_releases()
```

### `list_platform_schemas`

`GET /platform/schemas`

List schemas on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_schemas()
```

### `list_platform_variables`

`GET /platform/variables`

List a project's variables on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.list_platform_variables()
```

### `publish_platform_application`

`POST /platform/applications`

Publish an application on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateApplicationRequest

async def call(client: Client, create_application_request: CreateApplicationRequest) -> None:
    await client.platform.publish_platform_application(create_application_request)
```

### `publish_platform_branding`

`POST /platform/branding`

Publish a branding revision on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import Branding

async def call(client: Client) -> None:
    await client.platform.publish_platform_branding(Branding())
```

### `publish_platform_connection`

`POST /platform/connections`

Publish a connection on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import Connection
from zitadel_client.models import PublishConnectionRequest

async def call(client: Client) -> None:
    await client.platform.publish_platform_connection(PublishConnectionRequest(connection=Connection(slug='google', display_name='example')))
```

### `publish_platform_flow_definition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateFlowDefinitionRequest
from zitadel_client.models import FlowDefinition
from zitadel_client.models import FlowDefinitionStep

async def call(client: Client) -> None:
    await client.platform.publish_platform_flow_definition(CreateFlowDefinitionRequest(flow_definition=FlowDefinition(name='standard-login', user_schema='human-user', purposes={'key': 'example'}, steps=[FlowDefinitionStep(name='login')])))
```

### `publish_platform_policy`

`POST /platform/policies`

Publish a policy on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import PublishPolicyRequest

async def call(client: Client, publish_policy_request: PublishPolicyRequest) -> None:
    await client.platform.publish_platform_policy(publish_policy_request)
```

### `publish_platform_schema`

`POST /platform/schemas`

Publish a schema on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import PublishSchemaRequest

async def call(client: Client, publish_schema_request: PublishSchemaRequest) -> None:
    await client.platform.publish_platform_schema(publish_schema_request)
```

### `query_platform_applications`

`POST /platform/applications/query`

Query applications on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryApplicationsRequest

async def call(client: Client) -> None:
    await client.platform.query_platform_applications(QueryApplicationsRequest())
```

### `query_platform_connections`

`POST /platform/connections/query`

Query connections on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryConnectionsRequest

async def call(client: Client) -> None:
    await client.platform.query_platform_connections(QueryConnectionsRequest())
```

### `query_platform_delegations`

`POST /platform/delegations/query`

Query delegations on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryDelegationsRequest

async def call(client: Client) -> None:
    await client.platform.query_platform_delegations(QueryDelegationsRequest())
```

### `remove_platform_origin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import RemoveProjectOriginRequest

async def call(client: Client) -> None:
    await client.platform.remove_platform_origin(RemoveProjectOriginRequest(pattern='https://app.example.com'))
```

### `remove_platform_preview`

`POST /platform/previews/remove`

Remove a preview on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import RemovePreviewRequest

async def call(client: Client) -> None:
    await client.platform.remove_platform_preview(RemovePreviewRequest(origin='https://app.acme.com'))
```

### `revoke_platform_delegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.revoke_platform_delegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8')
```

### `revoke_platform_release`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.revoke_platform_release('rel_01KX3RG8A7F0N9WD3P2E4YM5C1')
```

### `rollback_platform_deployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform.rollback_platform_deployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
```

### `rotate_platform_application_client_secret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import RotateClientSecretRequest
from zitadel_client.models.rotate_client_secret_request import RotateClientSecretRequestPreviousSecretsEnum

async def call(client: Client) -> None:
    await client.platform.rotate_platform_application_client_secret('app_01KWH3B72K7M7F0N9WD3P2E4YM', RotateClientSecretRequest(client='web', previous_secrets=RotateClientSecretRequestPreviousSecretsEnum.KEEP_ONE_DAY))
```

### `set_platform_variables`

`PATCH /platform/variables`

Set a project's variables on the platform

```python file
from zitadel_client.client import Client
from typing import Dict
from zitadel_client.models import VariableInput

async def call(client: Client, request_body: Dict[str, VariableInput]) -> None:
    await client.platform.set_platform_variables(request_body)
```

### `submit_platform_flow_step`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import FlowSubmitRequest

async def call(client: Client) -> None:
    await client.platform.submit_platform_flow_step('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', FlowSubmitRequest(action='example'))
```

### `update_platform`

`PATCH /platform`

Update the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import PatchProjectRequest

async def call(client: Client) -> None:
    await client.platform.update_platform(PatchProjectRequest())
```

### `verify_platform_auth_attempt_challenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import VerifyChallengeRequest

async def call(client: Client, verify_challenge_request: VerifyChallengeRequest) -> None:
    await client.platform.verify_platform_auth_attempt_challenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', verify_challenge_request)
```

## `client.platform_accounts`

### `complete_my_platform_passkey_registration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CompleteMyPasskeyRegistrationRequest

async def call(client: Client, complete_my_passkey_registration_request: CompleteMyPasskeyRegistrationRequest) -> None:
    await client.platform_accounts.complete_my_platform_passkey_registration('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', complete_my_passkey_registration_request)
```

### `complete_platform_user_passkey_registration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import FinishUserPasskeyRegistrationRequest

async def call(client: Client, finish_user_passkey_registration_request: FinishUserPasskeyRegistrationRequest) -> None:
    await client.platform_accounts.complete_platform_user_passkey_registration('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', finish_user_passkey_registration_request)
```

### `create_my_platform_passkey_registration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.api.options import CreateMyPlatformPasskeyRegistrationOptions
from zitadel_client.models import CreateMyPasskeyRegistrationRequest

async def call(client: Client) -> None:
    await client.platform_accounts.create_my_platform_passkey_registration(CreateMyPasskeyRegistrationRequest(auth_attempt_id='att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), options=CreateMyPlatformPasskeyRegistrationOptions(origin='https://www.acme.com'))
```

### `create_platform_session`

`POST /platform/sessions`

Create an anonymous session on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateSessionRequest

async def call(client: Client) -> None:
    await client.platform_accounts.create_platform_session(CreateSessionRequest())
```

### `create_platform_team`

`POST /platform/teams`

Create a team on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateTeamRequest

async def call(client: Client) -> None:
    await client.platform_accounts.create_platform_team(CreateTeamRequest(name='example'))
```

### `create_platform_team_membership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateTeamMembershipRequest

async def call(client: Client) -> None:
    await client.platform_accounts.create_platform_team_membership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', CreateTeamMembershipRequest(user_id='user_01KWH3B72K7M7F0N9WD3P2E4YM'))
```

### `create_platform_user`

`POST /platform/users`

Create a user on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateUserRequest

async def call(client: Client, create_user_request: CreateUserRequest) -> None:
    await client.platform_accounts.create_platform_user(create_user_request)
```

### `create_platform_user_passkey_registration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import BeginUserPasskeyRegistrationRequest

async def call(client: Client) -> None:
    await client.platform_accounts.create_platform_user_passkey_registration('user_01KWH3B72K7M7F0N9WD3P2E4YM', BeginUserPasskeyRegistrationRequest(rp_id='example.com', rp_origins=['https://example.com']))
```

### `deactivate_platform_team`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.deactivate_platform_team('team_01KZZY8PX8K8ATNVDSMRCZY4N1')
```

### `delete_my_platform_identity_link`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.delete_my_platform_identity_link('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD')
```

### `delete_my_platform_passkey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.delete_my_platform_passkey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD')
```

### `delete_platform_team_membership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.delete_platform_team_membership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `delete_platform_team_role`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.delete_platform_team_role('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `delete_platform_user`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.delete_platform_user('user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `delete_platform_user_passkey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.delete_platform_user_passkey('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD')
```

### `exchange_platform_handoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import ExchangeRequest

async def call(client: Client) -> None:
    await client.platform_accounts.exchange_platform_handoff(ExchangeRequest(handoff_token='handoff_abc123def456xyz'))
```

### `get_my_platform_password_state`

`GET /platform/users/me/password`

Get my password state on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_my_platform_password_state()
```

### `get_my_platform_session`

`GET /platform/sessions/me`

Get my session on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_my_platform_session()
```

### `get_my_platform_session_csrf_token`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_my_platform_session_csrf_token()
```

### `get_my_platform_user`

`GET /platform/users/me`

Get my user information on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_my_platform_user()
```

### `get_my_platform_user_schema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_my_platform_user_schema()
```

### `get_platform_session`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_platform_session('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
```

### `get_platform_team`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_platform_team('team_01KZZY8PX8K8ATNVDSMRCZY4N1')
```

### `get_platform_team_role`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_platform_team_role('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `get_platform_user`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_platform_user('user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `get_platform_user_password_state`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.get_platform_user_password_state('user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `list_my_platform_consents`

`GET /platform/users/me/consents`

List my consents on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.list_my_platform_consents()
```

### `list_my_platform_identity_links`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.list_my_platform_identity_links()
```

### `list_my_platform_passkeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.list_my_platform_passkeys()
```

### `list_my_platform_sessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.list_my_platform_sessions()
```

### `list_my_platform_teams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.list_my_platform_teams()
```

### `list_platform_user_identity_links`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.list_platform_user_identity_links('user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `list_platform_user_passkeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.list_platform_user_passkeys('user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `list_platform_user_teams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.list_platform_user_teams('user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `query_platform_sessions`

`POST /platform/sessions/query`

Query sessions on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import QuerySessionsRequest

async def call(client: Client) -> None:
    await client.platform_accounts.query_platform_sessions(QuerySessionsRequest())
```

### `query_platform_teams`

`POST /platform/teams/query`

Query teams on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryTeamsRequest

async def call(client: Client) -> None:
    await client.platform_accounts.query_platform_teams(QueryTeamsRequest())
```

### `query_platform_users`

`POST /platform/users/query`

Query users on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryUsersRequest

async def call(client: Client) -> None:
    await client.platform_accounts.query_platform_users(QueryUsersRequest())
```

### `revoke_my_platform_consent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.revoke_my_platform_consent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E')
```

### `revoke_my_platform_consents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.revoke_my_platform_consents()
```

### `revoke_my_platform_session`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.revoke_my_platform_session()
```

### `revoke_platform_session`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.revoke_platform_session('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
```

### `revoke_platform_user_consents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.platform_accounts.revoke_platform_user_consents('user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `set_platform_team_role`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import SetTeamRoleRequest
from zitadel_client.models import TeamRoleName

async def call(client: Client) -> None:
    await client.platform_accounts.set_platform_team_role('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', SetTeamRoleRequest(role=TeamRoleName.ADMIN))
```

### `set_platform_user_password`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import SetUserPasswordRequest

async def call(client: Client) -> None:
    await client.platform_accounts.set_platform_user_password('user_01KWH3B72K7M7F0N9WD3P2E4YM', SetUserPasswordRequest(password='example'))
```

### `update_my_platform_passkey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import UpdateMyPasskeyRequest

async def call(client: Client) -> None:
    await client.platform_accounts.update_my_platform_passkey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', UpdateMyPasskeyRequest(name='Work laptop'))
```

### `update_my_platform_user`

`PATCH /platform/users/me`

Update my user information on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import PatchMyUserRequest

async def call(client: Client, patch_my_user_request: PatchMyUserRequest) -> None:
    await client.platform_accounts.update_my_platform_user(patch_my_user_request)
```

### `update_platform_team`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import UpdateTeamRequest

async def call(client: Client) -> None:
    await client.platform_accounts.update_platform_team('team_01KZZY8PX8K8ATNVDSMRCZY4N1', UpdateTeamRequest())
```

### `update_platform_user`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```python file
from zitadel_client.client import Client
from zitadel_client.models import PatchUserRequest

async def call(client: Client) -> None:
    await client.platform_accounts.update_platform_user('user_01KWH3B72K7M7F0N9WD3P2E4YM', PatchUserRequest())
```

## `client.policies`

### `evaluate_policy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```python file
from zitadel_client.client import Client
from zitadel_client.models import EvaluatePolicyRequest

async def call(client: Client, evaluate_policy_request: EvaluatePolicyRequest) -> None:
    await client.policies.evaluate_policy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', evaluate_policy_request)
```

### `get_policy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.policies.get_policy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5')
```

### `get_policy_revision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.policies.get_policy_revision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6')
```

### `list_policies`

`GET /projects/{project_id}/policies`

List policies

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.policies.list_policies('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_policy_revisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.policies.list_policy_revisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5')
```

### `publish_policy`

`POST /projects/{project_id}/policies`

Publish a policy

```python file
from zitadel_client.client import Client
from zitadel_client.models import PublishPolicyRequest

async def call(client: Client, publish_policy_request: PublishPolicyRequest) -> None:
    await client.policies.publish_policy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', publish_policy_request)
```

## `client.previews`

### `list_project_previews`

`GET /projects/{project_id}/previews`

List a project's previews

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.previews.list_project_previews('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `remove_project_preview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```python file
from zitadel_client.client import Client
from zitadel_client.models import RemovePreviewRequest

async def call(client: Client) -> None:
    await client.previews.remove_project_preview('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', RemovePreviewRequest(origin='https://app.acme.com'))
```

## `client.projects`

### `add_project_origin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```python file
from zitadel_client.client import Client
from zitadel_client.models import ProjectOrigin
from zitadel_client.models.project_origin import ProjectOriginKindEnum

async def call(client: Client) -> None:
    await client.projects.add_project_origin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ProjectOrigin(pattern='example', kind=ProjectOriginKindEnum.PRIMARY))
```

### `complete_project_claim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```python file
from zitadel_client.client import Client
from zitadel_client.models import CompleteClaimRequest

async def call(client: Client) -> None:
    await client.projects.complete_project_claim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CompleteClaimRequest(challenge_id='ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'))
```

### `create_project`

`POST /projects`

Create a project

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateProjectRequest

async def call(client: Client) -> None:
    await client.projects.create_project(CreateProjectRequest(name='example'))
```

### `create_project_claim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.projects.create_project_claim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_project`

`GET /projects/{project_id}`

Get a project by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.projects.get_project('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_project_claim_status`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```python file
from zitadel_client.client import Client
from zitadel_client.api.options import GetProjectClaimStatusOptions

async def call(client: Client) -> None:
    await client.projects.get_project_claim_status('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', options=GetProjectClaimStatusOptions(challenge_id='ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'))
```

### `get_project_claim_window`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```python file
from zitadel_client.client import Client
from zitadel_client.api.options import GetProjectClaimWindowOptions

async def call(client: Client) -> None:
    await client.projects.get_project_claim_window('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', options=GetProjectClaimWindowOptions(challenge_id='ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'))
```

### `list_my_projects`

`GET /platform/users/me/projects`

List the projects I can act on

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.projects.list_my_projects()
```

### `list_project_members`

`GET /projects/{project_id}/members`

List the members of a project

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.projects.list_project_members('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `query_projects`

`POST /projects/query`

Query projects

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryProjectsRequest

async def call(client: Client) -> None:
    await client.projects.query_projects(QueryProjectsRequest())
```

### `remove_project_origin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```python file
from zitadel_client.client import Client
from zitadel_client.models import RemoveProjectOriginRequest

async def call(client: Client) -> None:
    await client.projects.remove_project_origin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', RemoveProjectOriginRequest(pattern='https://app.example.com'))
```

### `update_project`

`PATCH /projects/{project_id}`

Update a project

```python file
from zitadel_client.client import Client
from zitadel_client.models import PatchProjectRequest

async def call(client: Client) -> None:
    await client.projects.update_project('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', PatchProjectRequest())
```

## `client.releases`

### `build_release`

`POST /projects/{project_id}/releases/build`

Build a release from files

```python file
from zitadel_client.client import Client
from zitadel_client.models import BuildReleaseRequest
from zitadel_client.models import ConfigurationBundle

async def call(client: Client) -> None:
    await client.releases.build_release('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', BuildReleaseRequest(bundle=ConfigurationBundle()))
```

### `create_release`

`POST /projects/{project_id}/releases`

Create a release

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateReleasePointer
from zitadel_client.models import CreateReleaseRequest
from zitadel_client.models import ReleasePointerKind

async def call(client: Client) -> None:
    await client.releases.create_release('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateReleaseRequest(pointers=[CreateReleasePointer(kind=ReleasePointerKind.SCHEMA, revision_id='https://example.com/schemas/default-human-user.json')]))
```

### `get_release`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.releases.get_release('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1')
```

### `list_releases`

`GET /projects/{project_id}/releases`

List releases

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.releases.list_releases('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `revoke_release`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.releases.revoke_release('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1')
```

## `client.role_assignments`

### `create_role_assignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateRoleAssignmentRequest
from zitadel_client.models.create_role_assignment_request import CreateRoleAssignmentRequestRoleEnum

async def call(client: Client) -> None:
    await client.role_assignments.create_role_assignment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateRoleAssignmentRequest(role=CreateRoleAssignmentRequestRoleEnum.VIEWER))
```

### `delete_role_assignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.role_assignments.delete_role_assignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_role_assignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.role_assignments.get_role_assignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `query_role_assignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryRoleAssignmentsRequest

async def call(client: Client) -> None:
    await client.role_assignments.query_role_assignments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryRoleAssignmentsRequest())
```

## `client.schemas`

### `get_schema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.schemas.get_schema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_schemas`

`GET /projects/{project_id}/schemas`

List schemas

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.schemas.list_schemas('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `publish_schema`

`POST /projects/{project_id}/schemas`

Publish a schema

```python file
from zitadel_client.client import Client
from zitadel_client.models import PublishSchemaRequest

async def call(client: Client, publish_schema_request: PublishSchemaRequest) -> None:
    await client.schemas.publish_schema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', publish_schema_request)
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```python file
from zitadel_client.client import Client
from zitadel_client.models import SearchRequest
from zitadel_client.models import SearchResultType

async def call(client: Client) -> None:
    await client.search.search(SearchRequest(query='ann@example.com', types={SearchResultType.USER}))
```

## `client.sessions`

### `create_session`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateSessionRequest

async def call(client: Client) -> None:
    await client.sessions.create_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateSessionRequest())
```

### `exchange_handoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```python file
from zitadel_client.client import Client
from zitadel_client.models import ExchangeRequest

async def call(client: Client) -> None:
    await client.sessions.exchange_handoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ExchangeRequest(handoff_token='handoff_abc123def456xyz'))
```

### `get_my_session`

`GET /projects/{project_id}/sessions/me`

Get my session

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.sessions.get_my_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_my_session_csrf_token`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.sessions.get_my_session_csrf_token('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_session`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.sessions.get_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
```

### `query_sessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```python file
from zitadel_client.client import Client
from zitadel_client.models import QuerySessionsRequest

async def call(client: Client) -> None:
    await client.sessions.query_sessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QuerySessionsRequest())
```

### `revoke_my_session`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.sessions.revoke_my_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `revoke_session`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.sessions.revoke_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
```

## `client.sign_in`

### `create_sign_in`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateSignInRequest

async def call(client: Client) -> None:
    await client.sign_in.create_sign_in('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateSignInRequest(origin='https://shop.example.com'))
```

### `create_sign_up`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateSignUpRequest

async def call(client: Client) -> None:
    await client.sign_in.create_sign_up('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateSignUpRequest(origin='https://shop.example.com'))
```

### `verify_sign_in`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```python file
from zitadel_client.client import Client
from zitadel_client.models import VerifySignInRequest

async def call(client: Client) -> None:
    await client.sign_in.verify_sign_in('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', VerifySignInRequest(origin='https://shop.example.com'))
```

## `client.system`

### `get_live`

`GET /livez`

Check the server's liveness

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.system.get_live()
```

### `get_ready`

`GET /readyz`

Check the server's readiness

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.system.get_ready()
```

## `client.teams`

### `create_team`

`POST /projects/{project_id}/teams`

Create a team

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateTeamRequest

async def call(client: Client) -> None:
    await client.teams.create_team('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateTeamRequest(name='example'))
```

### `create_team_membership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateTeamMembershipRequest

async def call(client: Client) -> None:
    await client.teams.create_team_membership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', CreateTeamMembershipRequest(user_id='user_01KWH3B72K7M7F0N9WD3P2E4YM'))
```

### `deactivate_team`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.teams.deactivate_team('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1')
```

### `delete_team_membership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.teams.delete_team_membership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `get_team`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.teams.get_team('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1')
```

### `query_teams`

`POST /projects/{project_id}/teams/query`

Query teams

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryTeamsRequest

async def call(client: Client) -> None:
    await client.teams.query_teams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryTeamsRequest())
```

### `update_team`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```python file
from zitadel_client.client import Client
from zitadel_client.models import UpdateTeamRequest

async def call(client: Client) -> None:
    await client.teams.update_team('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', UpdateTeamRequest())
```

## `client.users`

### `complete_my_passkey_registration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```python file
from zitadel_client.client import Client
from zitadel_client.models import CompleteMyPasskeyRegistrationRequest

async def call(client: Client, complete_my_passkey_registration_request: CompleteMyPasskeyRegistrationRequest) -> None:
    await client.users.complete_my_passkey_registration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', complete_my_passkey_registration_request)
```

### `complete_user_passkey_registration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```python file
from zitadel_client.client import Client
from zitadel_client.models import FinishUserPasskeyRegistrationRequest

async def call(client: Client, finish_user_passkey_registration_request: FinishUserPasskeyRegistrationRequest) -> None:
    await client.users.complete_user_passkey_registration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', finish_user_passkey_registration_request)
```

### `create_my_passkey_registration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```python file
from zitadel_client.client import Client
from zitadel_client.api.options import CreateMyPasskeyRegistrationOptions
from zitadel_client.models import CreateMyPasskeyRegistrationRequest

async def call(client: Client) -> None:
    await client.users.create_my_passkey_registration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', CreateMyPasskeyRegistrationRequest(auth_attempt_id='att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), options=CreateMyPasskeyRegistrationOptions(origin='https://www.acme.com'))
```

### `create_my_personal_access_token`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreatePersonalAccessTokenRequest
import datetime

async def call(client: Client) -> None:
    await client.users.create_my_personal_access_token(CreatePersonalAccessTokenRequest(name='Deploy from CI', scopes={'example'}, expires_at=datetime.datetime.fromisoformat("2027-03-02T10:00:00.000+00:00")))
```

### `create_user`

`POST /projects/{project_id}/users`

Create a user

```python file
from zitadel_client.client import Client
from zitadel_client.models import CreateUserRequest

async def call(client: Client, create_user_request: CreateUserRequest) -> None:
    await client.users.create_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', create_user_request)
```

### `create_user_passkey_registration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```python file
from zitadel_client.client import Client
from zitadel_client.models import BeginUserPasskeyRegistrationRequest

async def call(client: Client) -> None:
    await client.users.create_user_passkey_registration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', BeginUserPasskeyRegistrationRequest(rp_id='example.com', rp_origins=['https://example.com']))
```

### `delete_my_identity_link`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.delete_my_identity_link('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `delete_my_passkey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.delete_my_passkey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `delete_user`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.delete_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `delete_user_passkey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.delete_user_passkey('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD')
```

### `get_my_password_state`

`GET /projects/{project_id}/users/me/password`

Get my password state

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.get_my_password_state('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_my_user`

`GET /projects/{project_id}/users/me`

Get my user information

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.get_my_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_my_user_schema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.get_my_user_schema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `get_user`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.get_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `get_user_password_state`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.get_user_password_state('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `list_my_consents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_my_consents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_my_identity_links`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_my_identity_links('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_my_passkeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_my_passkeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_my_personal_access_tokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_my_personal_access_tokens()
```

### `list_my_sessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_my_sessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_my_teams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_my_teams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `list_user_identity_links`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_user_identity_links('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `list_user_passkeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_user_passkeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `list_user_teams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.list_user_teams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `query_users`

`POST /projects/{project_id}/users/query`

Query users

```python file
from zitadel_client.client import Client
from zitadel_client.models import QueryUsersRequest

async def call(client: Client) -> None:
    await client.users.query_users('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', QueryUsersRequest())
```

### `revoke_my_consent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.revoke_my_consent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `revoke_my_consents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.revoke_my_consents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `revoke_my_personal_access_token`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.revoke_my_personal_access_token('tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E')
```

### `revoke_user_consents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.users.revoke_user_consents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
```

### `set_user_password`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```python file
from zitadel_client.client import Client
from zitadel_client.models import SetUserPasswordRequest

async def call(client: Client) -> None:
    await client.users.set_user_password('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', SetUserPasswordRequest(password='example'))
```

### `update_my_passkey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```python file
from zitadel_client.client import Client
from zitadel_client.models import UpdateMyPasskeyRequest

async def call(client: Client) -> None:
    await client.users.update_my_passkey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', UpdateMyPasskeyRequest(name='Work laptop'))
```

### `update_my_user`

`PATCH /projects/{project_id}/users/me`

Update my user information

```python file
from zitadel_client.client import Client
from zitadel_client.models import PatchMyUserRequest

async def call(client: Client, patch_my_user_request: PatchMyUserRequest) -> None:
    await client.users.update_my_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', patch_my_user_request)
```

### `update_user`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```python file
from zitadel_client.client import Client
from zitadel_client.models import PatchUserRequest

async def call(client: Client) -> None:
    await client.users.update_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', PatchUserRequest())
```

## `client.variables`

### `delete_variable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.variables.delete_variable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID')
```

### `get_variable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.variables.get_variable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID')
```

### `list_variables`

`GET /projects/{project_id}/variables`

List a project's variables

```python file
from zitadel_client.client import Client

async def call(client: Client) -> None:
    await client.variables.list_variables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
```

### `set_variables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```python file
from zitadel_client.client import Client
from typing import Dict
from zitadel_client.models import VariableInput

async def call(client: Client, request_body: Dict[str, VariableInput]) -> None:
    await client.variables.set_variables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', request_body)
```
