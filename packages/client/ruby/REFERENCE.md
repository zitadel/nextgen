# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `get_application`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.applications.get_application('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `get_application_revision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```ruby file
require 'zitadel_client'

def call(client)
  client.applications.get_application_revision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'apprev_01KWH3B72K7M7F0N9WD3P2E4YN')
end
```

### `publish_application`

`POST /projects/{project_id}/applications`

Publish an application

```ruby file
require 'zitadel_client'

def call(client, create_application_request)
  client.applications.publish_application('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', create_application_request)
end
```

### `query_applications`

`POST /projects/{project_id}/applications/query`

Query applications

```ruby file
require 'zitadel_client'

def call(client)
  client.applications.query_applications('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::QueryApplicationsRequest.new)
end
```

### `rotate_application_client_secret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```ruby file
require 'zitadel_client'

def call(client)
  client.applications.rotate_application_client_secret('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'app_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::RotateClientSecretRequest.new(client: 'web', previous_secrets: ZitadelClient::Models::RotateClientSecretRequest::PreviousSecretsEnum::KEEP_ONE_DAY))
end
```

## `client.authentication_attempts`

### `create_auth_attempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```ruby file
require 'zitadel_client'

def call(client)
  client.authentication_attempts.create_auth_attempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateAuthAttemptRequest.new)
end
```

### `create_auth_attempt_challenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```ruby file
require 'zitadel_client'

def call(client)
  client.authentication_attempts.create_auth_attempt_challenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', ZitadelClient::Models::IssueChallengeRequest.new(_method: ZitadelClient::Models::ChallengeMethod::PASSWORD))
end
```

### `create_auth_attempt_handoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```ruby file
require 'zitadel_client'

def call(client)
  client.authentication_attempts.create_auth_attempt_handoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
end
```

### `get_auth_attempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.authentication_attempts.get_auth_attempt('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
end
```

### `verify_auth_attempt_challenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```ruby file
require 'zitadel_client'

def call(client, verify_challenge_request)
  client.authentication_attempts.verify_auth_attempt_challenge('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', verify_challenge_request)
end
```

## `client.branding`

### `get_branding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.branding.get_branding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'brnd_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_branding`

`GET /projects/{project_id}/branding`

List branding revisions

```ruby file
require 'zitadel_client'

def call(client)
  client.branding.list_branding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `publish_branding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```ruby file
require 'zitadel_client'

def call(client)
  client.branding.publish_branding('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::Branding.new)
end
```

## `client.connections`

### `get_connection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.connections.get_connection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `get_connection_revision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```ruby file
require 'zitadel_client'

def call(client)
  client.connections.get_connection_revision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'connrev_01KWH3B72K7M7F0N9WD3P2E4YN')
end
```

### `list_connection_revisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```ruby file
require 'zitadel_client'

def call(client)
  client.connections.list_connection_revisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'conn_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `publish_connection`

`POST /projects/{project_id}/connections`

Publish a connection

```ruby file
require 'zitadel_client'

def call(client)
  client.connections.publish_connection('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::PublishConnectionRequest.new(connection: ZitadelClient::Models::Connection.new(slug: 'google', display_name: 'example')))
end
```

### `query_connections`

`POST /projects/{project_id}/connections/query`

Query connections

```ruby file
require 'zitadel_client'

def call(client)
  client.connections.query_connections('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::QueryConnectionsRequest.new)
end
```

## `client.delegations`

### `get_delegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.delegations.get_delegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `query_delegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```ruby file
require 'zitadel_client'

def call(client)
  client.delegations.query_delegations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::QueryDelegationsRequest.new)
end
```

### `revoke_delegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```ruby file
require 'zitadel_client'

def call(client)
  client.delegations.revoke_delegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

## `client.deployments`

### `create_deployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```ruby file
require 'zitadel_client'

def call(client)
  client.deployments.create_deployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateDeploymentRequest.new(targets: ZitadelClient::Models::DeploymentPrimaryTarget::PRIMARY))
end
```

### `get_deployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.deployments.get_deployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
end
```

### `list_deployment_variables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```ruby file
require 'zitadel_client'

def call(client)
  client.deployments.list_deployment_variables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
end
```

### `list_deployments`

`GET /projects/{project_id}/deployments`

List deployments

```ruby file
require 'zitadel_client'

def call(client)
  client.deployments.list_deployments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `rollback_deployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```ruby file
require 'zitadel_client'

def call(client)
  client.deployments.rollback_deployment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
end
```

## `client.events`

### `get_event`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.events.get_event('evt_01HZYABCDEFGHJKMNPQRSTVWXY', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_events`

`GET /projects/{project_id}/events`

List events

```ruby file
require 'zitadel_client'

def call(client)
  client.events.list_events('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

## `client.flow_definitions`

### `get_flow_definition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.flow_definitions.get_flow_definition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6')
end
```

### `list_flow_definitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```ruby file
require 'zitadel_client'

def call(client)
  client.flow_definitions.list_flow_definitions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `publish_flow_definition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```ruby file
require 'zitadel_client'

def call(client)
  client.flow_definitions.publish_flow_definition('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateFlowDefinitionRequest.new(flow_definition: ZitadelClient::Models::FlowDefinition.new(name: 'standard-login', user_schema: 'human-user', purposes: { 'key' => 'example' }, steps: [ZitadelClient::Models::FlowDefinitionStep.new(name: 'login')])))
end
```

## `client.flows`

### `create_flow`

`POST /projects/{project_id}/flows`

Start a flow

```ruby file
require 'zitadel_client'

def call(client)
  client.flows.create_flow('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateFlowRequest.new(purpose: ZitadelClient::Models::CreateFlowRequest::PurposeEnum::LOGIN))
end
```

### `get_flow_step`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```ruby file
require 'zitadel_client'

def call(client)
  client.flows.get_flow_step('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7')
end
```

### `submit_flow_step`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```ruby file
require 'zitadel_client'

def call(client)
  client.flows.submit_flow_step('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', ZitadelClient::Models::FlowSubmitRequest.new(action: 'example'))
end
```

## `client.invitations`

### `accept_invitation`

`POST /platform/invitations/accept`

Accept an invitation

```ruby file
require 'zitadel_client'

def call(client)
  client.invitations.accept_invitation(ZitadelClient::Models::InvitationTokenRequest.new(token: 'example'))
end
```

### `cancel_invitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```ruby file
require 'zitadel_client'

def call(client)
  client.invitations.cancel_invitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `create_invitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```ruby file
require 'zitadel_client'

def call(client)
  client.invitations.create_invitation('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateInvitationProjectMemberRequest.new(type: ZitadelClient::Models::CreateInvitationProjectMemberRequest::TypeEnum::PROJECT_MEMBER, project_member: ZitadelClient::Models::InvitationProjectMemberPayload.new(role: ZitadelClient::Models::InvitationProjectMemberPayload::RoleEnum::VIEWER)))
end
```

### `get_invitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```ruby file
require 'zitadel_client'

def call(client)
  client.invitations.get_invitation('inv_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_invitations`

`GET /projects/{project_id}/invitations`

List invitations

```ruby file
require 'zitadel_client'

def call(client)
  client.invitations.list_invitations('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `lookup_invitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```ruby file
require 'zitadel_client'

def call(client)
  client.invitations.lookup_invitation(ZitadelClient::Models::InvitationTokenRequest.new(token: 'example'))
end
```

### `reject_invitation`

`POST /platform/invitations/reject`

Reject an invitation

```ruby file
require 'zitadel_client'

def call(client)
  client.invitations.reject_invitation(ZitadelClient::Models::InvitationTokenRequest.new(token: 'example'))
end
```

## `client.o_auth_settings`

### `get_o_auth_settings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.o_auth_settings.get_o_auth_settings('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM')
end
```

## `client.platform`

### `add_platform_origin`

`POST /platform/origins`

Add an origin pattern on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.add_platform_origin(ZitadelClient::Models::ProjectOrigin.new(pattern: 'example', kind: ZitadelClient::Models::ProjectOrigin::KindEnum::PRIMARY))
end
```

### `build_platform_release`

`POST /platform/releases/build`

Build a release from files on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.build_platform_release(ZitadelClient::Models::BuildReleaseRequest.new(bundle: ZitadelClient::Models::ConfigurationBundle.new))
end
```

### `create_platform_admin`

`POST /platform/admins`

Make a user a platform admin

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.create_platform_admin(ZitadelClient::Models::CreatePlatformAdminRequest.new(user_id: 'user_01JQ8B4M6V5H2T9X0K3N7R1C4D'))
end
```

### `create_platform_auth_attempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.create_platform_auth_attempt(ZitadelClient::Models::CreateAuthAttemptRequest.new)
end
```

### `create_platform_auth_attempt_challenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.create_platform_auth_attempt_challenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', ZitadelClient::Models::IssueChallengeRequest.new(_method: ZitadelClient::Models::ChallengeMethod::PASSWORD))
end
```

### `create_platform_auth_attempt_handoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.create_platform_auth_attempt_handoff('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
end
```

### `create_platform_deployment`

`POST /platform/deployments`

Create a deployment on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.create_platform_deployment(ZitadelClient::Models::CreateDeploymentRequest.new(targets: ZitadelClient::Models::DeploymentPrimaryTarget::PRIMARY))
end
```

### `create_platform_flow`

`POST /platform/flows`

Start a flow on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.create_platform_flow(ZitadelClient::Models::CreateFlowRequest.new(purpose: ZitadelClient::Models::CreateFlowRequest::PurposeEnum::LOGIN))
end
```

### `create_platform_release`

`POST /platform/releases`

Create a release on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.create_platform_release(ZitadelClient::Models::CreateReleaseRequest.new(pointers: [ZitadelClient::Models::CreateReleasePointer.new(kind: ZitadelClient::Models::ReleasePointerKind::SCHEMA, revision_id: 'https://example.com/schemas/default-human-user.json')]))
end
```

### `delete_platform_admin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.delete_platform_admin('user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `delete_platform_variable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.delete_platform_variable('GITHUB_CLIENT_ID')
end
```

### `evaluate_platform_policy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.evaluate_platform_policy(ZitadelClient::Models::ClientAdmitEvaluateRequest.new(policy: ZitadelClient::Models::ClientAdmissionPolicyName::CLIENT_ADMISSION, config: ZitadelClient::Models::ClientAdmitConfig.new, input: ZitadelClient::Models::ClientAdmitEvaluateInput.new(client_id: 'example')))
end
```

### `get_platform`

`GET /platform`

Get the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform
end
```

### `get_platform_application`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_application('app_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `get_platform_application_revision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_application_revision('apprev_01KWH3B72K7M7F0N9WD3P2E4YN')
end
```

### `get_platform_auth_attempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_auth_attempt('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
end
```

### `get_platform_branding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_branding('brnd_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_platform_connection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_connection('conn_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `get_platform_connection_revision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_connection_revision('connrev_01KWH3B72K7M7F0N9WD3P2E4YN')
end
```

### `get_platform_delegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_delegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8')
end
```

### `get_platform_deployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_deployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
end
```

### `get_platform_event`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_event('evt_01HZYABCDEFGHJKMNPQRSTVWXY')
end
```

### `get_platform_flow_definition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_flow_definition('flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6')
end
```

### `get_platform_flow_step`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_flow_step('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7')
end
```

### `get_platform_o_auth_settings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_o_auth_settings('oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM')
end
```

### `get_platform_policy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_policy('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5')
end
```

### `get_platform_policy_revision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_policy_revision('polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6')
end
```

### `get_platform_release`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_release('rel_01KX3RG8A7F0N9WD3P2E4YM5C1')
end
```

### `get_platform_schema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_schema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM')
end
```

### `get_platform_variable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.get_platform_variable('GITHUB_CLIENT_ID')
end
```

### `list_platform_admins`

`GET /platform/admins`

List the platform admins

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_admins
end
```

### `list_platform_branding`

`GET /platform/branding`

List branding revisions on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_branding
end
```

### `list_platform_connection_revisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_connection_revisions('conn_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `list_platform_deployment_variables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_deployment_variables('dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
end
```

### `list_platform_deployments`

`GET /platform/deployments`

List deployments on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_deployments
end
```

### `list_platform_events`

`GET /platform/events`

List events on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_events
end
```

### `list_platform_flow_definitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_flow_definitions
end
```

### `list_platform_policies`

`GET /platform/policies`

List policies on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_policies
end
```

### `list_platform_policy_revisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_policy_revisions('pol_01KXA4F3Q8R7F0N9WD3P2E4YM5')
end
```

### `list_platform_previews`

`GET /platform/previews`

List a project's previews on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_previews
end
```

### `list_platform_releases`

`GET /platform/releases`

List releases on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_releases
end
```

### `list_platform_schemas`

`GET /platform/schemas`

List schemas on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_schemas
end
```

### `list_platform_variables`

`GET /platform/variables`

List a project's variables on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.list_platform_variables
end
```

### `publish_platform_application`

`POST /platform/applications`

Publish an application on the platform

```ruby file
require 'zitadel_client'

def call(client, create_application_request)
  client.platform.publish_platform_application(create_application_request)
end
```

### `publish_platform_branding`

`POST /platform/branding`

Publish a branding revision on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.publish_platform_branding(ZitadelClient::Models::Branding.new)
end
```

### `publish_platform_connection`

`POST /platform/connections`

Publish a connection on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.publish_platform_connection(ZitadelClient::Models::PublishConnectionRequest.new(connection: ZitadelClient::Models::Connection.new(slug: 'google', display_name: 'example')))
end
```

### `publish_platform_flow_definition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.publish_platform_flow_definition(ZitadelClient::Models::CreateFlowDefinitionRequest.new(flow_definition: ZitadelClient::Models::FlowDefinition.new(name: 'standard-login', user_schema: 'human-user', purposes: { 'key' => 'example' }, steps: [ZitadelClient::Models::FlowDefinitionStep.new(name: 'login')])))
end
```

### `publish_platform_policy`

`POST /platform/policies`

Publish a policy on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.publish_platform_policy(ZitadelClient::Models::AuthenticationPolicyInput.new(policy: ZitadelClient::Models::AuthenticationPolicyName::AUTHENTICATION, config: ZitadelClient::Models::AuthenticationConfig.new))
end
```

### `publish_platform_schema`

`POST /platform/schemas`

Publish a schema on the platform

```ruby file
require 'zitadel_client'

def call(client, publish_schema_request)
  client.platform.publish_platform_schema(publish_schema_request)
end
```

### `query_platform_applications`

`POST /platform/applications/query`

Query applications on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.query_platform_applications(ZitadelClient::Models::QueryApplicationsRequest.new)
end
```

### `query_platform_connections`

`POST /platform/connections/query`

Query connections on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.query_platform_connections(ZitadelClient::Models::QueryConnectionsRequest.new)
end
```

### `query_platform_delegations`

`POST /platform/delegations/query`

Query delegations on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.query_platform_delegations(ZitadelClient::Models::QueryDelegationsRequest.new)
end
```

### `remove_platform_origin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.remove_platform_origin(ZitadelClient::Models::RemoveProjectOriginRequest.new(pattern: 'https://app.example.com'))
end
```

### `remove_platform_preview`

`POST /platform/previews/remove`

Remove a preview on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.remove_platform_preview(ZitadelClient::Models::RemovePreviewRequest.new(origin: 'https://app.acme.com'))
end
```

### `revoke_platform_delegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.revoke_platform_delegation('dlg_01KWH9D4R2V7F0N9WD3P2E4YM8')
end
```

### `revoke_platform_release`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.revoke_platform_release('rel_01KX3RG8A7F0N9WD3P2E4YM5C1')
end
```

### `rollback_platform_deployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.rollback_platform_deployment('dep_01KX4SB9C8E1F0N9WD3P2E4YM5')
end
```

### `rotate_platform_application_client_secret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.rotate_platform_application_client_secret('app_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::RotateClientSecretRequest.new(client: 'web', previous_secrets: ZitadelClient::Models::RotateClientSecretRequest::PreviousSecretsEnum::KEEP_ONE_DAY))
end
```

### `set_platform_variables`

`PATCH /platform/variables`

Set a project's variables on the platform

```ruby file
require 'zitadel_client'

def call(client, request_body_param)
  client.platform.set_platform_variables(request_body_param)
end
```

### `submit_platform_flow_step`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.submit_platform_flow_step('flow_01KWH8Q5NZT7F0N9WD3P2E4YM7', ZitadelClient::Models::FlowSubmitRequest.new(action: 'example'))
end
```

### `update_platform`

`PATCH /platform`

Update the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform.update_platform(ZitadelClient::Models::PatchProjectRequest.new)
end
```

### `verify_platform_auth_attempt_challenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```ruby file
require 'zitadel_client'

def call(client, verify_challenge_request)
  client.platform.verify_platform_auth_attempt_challenge('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', verify_challenge_request)
end
```

## `client.platform_accounts`

### `complete_my_platform_passkey_registration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```ruby file
require 'zitadel_client'

def call(client, complete_my_passkey_registration_request)
  client.platform_accounts.complete_my_platform_passkey_registration('att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', complete_my_passkey_registration_request)
end
```

### `complete_platform_user_passkey_registration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```ruby file
require 'zitadel_client'

def call(client, finish_user_passkey_registration_request)
  client.platform_accounts.complete_platform_user_passkey_registration('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', finish_user_passkey_registration_request)
end
```

### `create_my_platform_passkey_registration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.create_my_platform_passkey_registration(ZitadelClient::Models::CreateMyPasskeyRegistrationRequest.new(auth_attempt_id: 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), ZitadelClient::Api::Options::CreateMyPlatformPasskeyRegistrationOptions.new(origin: 'https://www.acme.com'))
end
```

### `create_platform_session`

`POST /platform/sessions`

Create an anonymous session on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.create_platform_session(ZitadelClient::Models::CreateSessionRequest.new)
end
```

### `create_platform_team`

`POST /platform/teams`

Create a team on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.create_platform_team(ZitadelClient::Models::CreateTeamRequest.new(name: 'example'))
end
```

### `create_platform_team_membership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.create_platform_team_membership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', ZitadelClient::Models::CreateTeamMembershipRequest.new(user_id: 'user_01KWH3B72K7M7F0N9WD3P2E4YM'))
end
```

### `create_platform_user`

`POST /platform/users`

Create a user on the platform

```ruby file
require 'zitadel_client'

def call(client, create_user_request)
  client.platform_accounts.create_platform_user(create_user_request)
end
```

### `create_platform_user_passkey_registration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.create_platform_user_passkey_registration('user_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::BeginUserPasskeyRegistrationRequest.new(rp_id: 'example.com', rp_origins: ['https://example.com']))
end
```

### `deactivate_platform_team`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.deactivate_platform_team('team_01KZZY8PX8K8ATNVDSMRCZY4N1')
end
```

### `delete_my_platform_identity_link`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.delete_my_platform_identity_link('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD')
end
```

### `delete_my_platform_passkey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.delete_my_platform_passkey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD')
end
```

### `delete_platform_team_membership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.delete_platform_team_membership('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `delete_platform_team_role`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.delete_platform_team_role('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `delete_platform_user`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.delete_platform_user('user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `delete_platform_user_passkey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.delete_platform_user_passkey('user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD')
end
```

### `exchange_platform_handoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.exchange_platform_handoff(ZitadelClient::Models::ExchangeRequest.new(handoff_token: 'handoff_abc123def456xyz'))
end
```

### `get_my_platform_password_state`

`GET /platform/users/me/password`

Get my password state on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_my_platform_password_state
end
```

### `get_my_platform_session`

`GET /platform/sessions/me`

Get my session on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_my_platform_session
end
```

### `get_my_platform_session_csrf_token`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_my_platform_session_csrf_token
end
```

### `get_my_platform_user`

`GET /platform/users/me`

Get my user information on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_my_platform_user
end
```

### `get_my_platform_user_schema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_my_platform_user_schema
end
```

### `get_platform_session`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_platform_session('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
end
```

### `get_platform_team`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_platform_team('team_01KZZY8PX8K8ATNVDSMRCZY4N1')
end
```

### `get_platform_team_role`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_platform_team_role('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `get_platform_user`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_platform_user('user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `get_platform_user_password_state`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.get_platform_user_password_state('user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `list_my_platform_consents`

`GET /platform/users/me/consents`

List my consents on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.list_my_platform_consents
end
```

### `list_my_platform_identity_links`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.list_my_platform_identity_links
end
```

### `list_my_platform_passkeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.list_my_platform_passkeys
end
```

### `list_my_platform_sessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.list_my_platform_sessions
end
```

### `list_my_platform_teams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.list_my_platform_teams
end
```

### `list_platform_user_identity_links`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.list_platform_user_identity_links('user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `list_platform_user_passkeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.list_platform_user_passkeys('user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `list_platform_user_teams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.list_platform_user_teams('user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `query_platform_sessions`

`POST /platform/sessions/query`

Query sessions on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.query_platform_sessions(ZitadelClient::Models::QuerySessionsRequest.new)
end
```

### `query_platform_teams`

`POST /platform/teams/query`

Query teams on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.query_platform_teams(ZitadelClient::Models::QueryTeamsRequest.new)
end
```

### `query_platform_users`

`POST /platform/users/query`

Query users on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.query_platform_users(ZitadelClient::Models::QueryUsersRequest.new)
end
```

### `revoke_my_platform_consent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.revoke_my_platform_consent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E')
end
```

### `revoke_my_platform_consents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.revoke_my_platform_consents
end
```

### `revoke_my_platform_session`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.revoke_my_platform_session
end
```

### `revoke_platform_session`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.revoke_platform_session('sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
end
```

### `revoke_platform_user_consents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.revoke_platform_user_consents('user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `set_platform_team_role`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.set_platform_team_role('team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::SetTeamRoleRequest.new(role: ZitadelClient::Models::TeamRoleName::ADMIN))
end
```

### `set_platform_user_password`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.set_platform_user_password('user_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::SetUserPasswordRequest.new(password: 'example'))
end
```

### `update_my_platform_passkey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.update_my_platform_passkey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', ZitadelClient::Models::UpdateMyPasskeyRequest.new(name: 'Work laptop'))
end
```

### `update_my_platform_user`

`PATCH /platform/users/me`

Update my user information on the platform

```ruby file
require 'zitadel_client'

def call(client, patch_my_user_request)
  client.platform_accounts.update_my_platform_user(patch_my_user_request)
end
```

### `update_platform_team`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.update_platform_team('team_01KZZY8PX8K8ATNVDSMRCZY4N1', ZitadelClient::Models::UpdateTeamRequest.new)
end
```

### `update_platform_user`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```ruby file
require 'zitadel_client'

def call(client)
  client.platform_accounts.update_platform_user('user_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::PatchUserRequest.new)
end
```

## `client.policies`

### `evaluate_policy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```ruby file
require 'zitadel_client'

def call(client)
  client.policies.evaluate_policy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::ClientAdmitEvaluateRequest.new(policy: ZitadelClient::Models::ClientAdmissionPolicyName::CLIENT_ADMISSION, config: ZitadelClient::Models::ClientAdmitConfig.new, input: ZitadelClient::Models::ClientAdmitEvaluateInput.new(client_id: 'example')))
end
```

### `get_policy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.policies.get_policy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5')
end
```

### `get_policy_revision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.policies.get_policy_revision('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6')
end
```

### `list_policies`

`GET /projects/{project_id}/policies`

List policies

```ruby file
require 'zitadel_client'

def call(client)
  client.policies.list_policies('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_policy_revisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```ruby file
require 'zitadel_client'

def call(client)
  client.policies.list_policy_revisions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'pol_01KXA4F3Q8R7F0N9WD3P2E4YM5')
end
```

### `publish_policy`

`POST /projects/{project_id}/policies`

Publish a policy

```ruby file
require 'zitadel_client'

def call(client)
  client.policies.publish_policy('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::AuthenticationPolicyInput.new(policy: ZitadelClient::Models::AuthenticationPolicyName::AUTHENTICATION, config: ZitadelClient::Models::AuthenticationConfig.new))
end
```

## `client.previews`

### `list_project_previews`

`GET /projects/{project_id}/previews`

List a project's previews

```ruby file
require 'zitadel_client'

def call(client)
  client.previews.list_project_previews('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `remove_project_preview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```ruby file
require 'zitadel_client'

def call(client)
  client.previews.remove_project_preview('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::RemovePreviewRequest.new(origin: 'https://app.acme.com'))
end
```

## `client.projects`

### `add_project_origin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.add_project_origin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::ProjectOrigin.new(pattern: 'example', kind: ZitadelClient::Models::ProjectOrigin::KindEnum::PRIMARY))
end
```

### `complete_project_claim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.complete_project_claim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CompleteClaimRequest.new(challenge_id: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'))
end
```

### `create_project`

`POST /projects`

Create a project

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.create_project(ZitadelClient::Models::CreateProjectRequest.new(name: 'example'))
end
```

### `create_project_claim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.create_project_claim('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_project`

`GET /projects/{project_id}`

Get a project by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.get_project('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_project_claim_status`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.get_project_claim_status('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Api::Options::GetProjectClaimStatusOptions.new(challenge_id: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'))
end
```

### `get_project_claim_window`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.get_project_claim_window('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Api::Options::GetProjectClaimWindowOptions.new(challenge_id: 'ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'))
end
```

### `list_my_projects`

`GET /platform/users/me/projects`

List the projects I can act on

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.list_my_projects
end
```

### `list_project_members`

`GET /projects/{project_id}/members`

List the members of a project

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.list_project_members('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `query_projects`

`POST /projects/query`

Query projects

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.query_projects(ZitadelClient::Models::QueryProjectsRequest.new)
end
```

### `remove_project_origin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.remove_project_origin('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::RemoveProjectOriginRequest.new(pattern: 'https://app.example.com'))
end
```

### `update_project`

`PATCH /projects/{project_id}`

Update a project

```ruby file
require 'zitadel_client'

def call(client)
  client.projects.update_project('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::PatchProjectRequest.new)
end
```

## `client.releases`

### `build_release`

`POST /projects/{project_id}/releases/build`

Build a release from files

```ruby file
require 'zitadel_client'

def call(client)
  client.releases.build_release('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::BuildReleaseRequest.new(bundle: ZitadelClient::Models::ConfigurationBundle.new))
end
```

### `create_release`

`POST /projects/{project_id}/releases`

Create a release

```ruby file
require 'zitadel_client'

def call(client)
  client.releases.create_release('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateReleaseRequest.new(pointers: [ZitadelClient::Models::CreateReleasePointer.new(kind: ZitadelClient::Models::ReleasePointerKind::SCHEMA, revision_id: 'https://example.com/schemas/default-human-user.json')]))
end
```

### `get_release`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.releases.get_release('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1')
end
```

### `list_releases`

`GET /projects/{project_id}/releases`

List releases

```ruby file
require 'zitadel_client'

def call(client)
  client.releases.list_releases('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `revoke_release`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```ruby file
require 'zitadel_client'

def call(client)
  client.releases.revoke_release('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'rel_01KX3RG8A7F0N9WD3P2E4YM5C1')
end
```

## `client.role_assignments`

### `create_role_assignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```ruby file
require 'zitadel_client'

def call(client)
  client.role_assignments.create_role_assignment('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateRoleAssignmentRequest.new(role: ZitadelClient::Models::CreateRoleAssignmentRequest::RoleEnum::VIEWER))
end
```

### `delete_role_assignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```ruby file
require 'zitadel_client'

def call(client)
  client.role_assignments.delete_role_assignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_role_assignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.role_assignments.get_role_assignment('asgn_01KWH9D4R2V7F0N9WD3P2E4YM8', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `query_role_assignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```ruby file
require 'zitadel_client'

def call(client)
  client.role_assignments.query_role_assignments('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::QueryRoleAssignmentsRequest.new)
end
```

## `client.schemas`

### `get_schema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.schemas.get_schema('sch_01KWHF2XY6RN7F0N9WD3P2E4YM', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_schemas`

`GET /projects/{project_id}/schemas`

List schemas

```ruby file
require 'zitadel_client'

def call(client)
  client.schemas.list_schemas('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `publish_schema`

`POST /projects/{project_id}/schemas`

Publish a schema

```ruby file
require 'zitadel_client'

def call(client, publish_schema_request)
  client.schemas.publish_schema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', publish_schema_request)
end
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```ruby file
require 'zitadel_client'

def call(client)
  client.search.search(ZitadelClient::Models::SearchRequest.new(query: 'ann@example.com', types: Set[ZitadelClient::Models::SearchResultType::USER]))
end
```

## `client.sessions`

### `create_session`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```ruby file
require 'zitadel_client'

def call(client)
  client.sessions.create_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateSessionRequest.new)
end
```

### `exchange_handoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```ruby file
require 'zitadel_client'

def call(client)
  client.sessions.exchange_handoff('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::ExchangeRequest.new(handoff_token: 'handoff_abc123def456xyz'))
end
```

### `get_my_session`

`GET /projects/{project_id}/sessions/me`

Get my session

```ruby file
require 'zitadel_client'

def call(client)
  client.sessions.get_my_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_my_session_csrf_token`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```ruby file
require 'zitadel_client'

def call(client)
  client.sessions.get_my_session_csrf_token('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_session`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.sessions.get_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
end
```

### `query_sessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```ruby file
require 'zitadel_client'

def call(client)
  client.sessions.query_sessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::QuerySessionsRequest.new)
end
```

### `revoke_my_session`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```ruby file
require 'zitadel_client'

def call(client)
  client.sessions.revoke_my_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `revoke_session`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```ruby file
require 'zitadel_client'

def call(client)
  client.sessions.revoke_session('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C')
end
```

## `client.sign_in`

### `create_sign_in`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```ruby file
require 'zitadel_client'

def call(client)
  client.sign_in.create_sign_in('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateSignInRequest.new(origin: 'https://shop.example.com'))
end
```

### `create_sign_up`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```ruby file
require 'zitadel_client'

def call(client)
  client.sign_in.create_sign_up('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateSignUpRequest.new(origin: 'https://shop.example.com'))
end
```

### `verify_sign_in`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```ruby file
require 'zitadel_client'

def call(client)
  client.sign_in.verify_sign_in('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', ZitadelClient::Models::VerifySignInRequest.new(origin: 'https://shop.example.com'))
end
```

## `client.system`

### `get_live`

`GET /livez`

Check the server's liveness

```ruby file
require 'zitadel_client'

def call(client)
  client.system.get_live
end
```

### `get_ready`

`GET /readyz`

Check the server's readiness

```ruby file
require 'zitadel_client'

def call(client)
  client.system.get_ready
end
```

## `client.teams`

### `create_team`

`POST /projects/{project_id}/teams`

Create a team

```ruby file
require 'zitadel_client'

def call(client)
  client.teams.create_team('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateTeamRequest.new(name: 'example'))
end
```

### `create_team_membership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```ruby file
require 'zitadel_client'

def call(client)
  client.teams.create_team_membership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', ZitadelClient::Models::CreateTeamMembershipRequest.new(user_id: 'user_01KWH3B72K7M7F0N9WD3P2E4YM'))
end
```

### `deactivate_team`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```ruby file
require 'zitadel_client'

def call(client)
  client.teams.deactivate_team('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1')
end
```

### `delete_team_membership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```ruby file
require 'zitadel_client'

def call(client)
  client.teams.delete_team_membership('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `get_team`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.teams.get_team('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1')
end
```

### `query_teams`

`POST /projects/{project_id}/teams/query`

Query teams

```ruby file
require 'zitadel_client'

def call(client)
  client.teams.query_teams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::QueryTeamsRequest.new)
end
```

### `update_team`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```ruby file
require 'zitadel_client'

def call(client)
  client.teams.update_team('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'team_01KZZY8PX8K8ATNVDSMRCZY4N1', ZitadelClient::Models::UpdateTeamRequest.new)
end
```

## `client.users`

### `complete_my_passkey_registration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```ruby file
require 'zitadel_client'

def call(client, complete_my_passkey_registration_request)
  client.users.complete_my_passkey_registration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', complete_my_passkey_registration_request)
end
```

### `complete_user_passkey_registration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```ruby file
require 'zitadel_client'

def call(client, finish_user_passkey_registration_request)
  client.users.complete_user_passkey_registration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C', finish_user_passkey_registration_request)
end
```

### `create_my_passkey_registration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```ruby file
require 'zitadel_client'

def call(client)
  client.users.create_my_passkey_registration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::CreateMyPasskeyRegistrationRequest.new(auth_attempt_id: 'att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C'), ZitadelClient::Api::Options::CreateMyPasskeyRegistrationOptions.new(origin: 'https://www.acme.com'))
end
```

### `create_my_personal_access_token`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```ruby file
require 'zitadel_client'

def call(client)
  client.users.create_my_personal_access_token(ZitadelClient::Models::CreatePersonalAccessTokenRequest.new(name: 'Deploy from CI', scopes: Set['example'], expires_at: Time.iso8601('2027-03-02T10:00Z')))
end
```

### `create_user`

`POST /projects/{project_id}/users`

Create a user

```ruby file
require 'zitadel_client'

def call(client, create_user_request)
  client.users.create_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', create_user_request)
end
```

### `create_user_passkey_registration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```ruby file
require 'zitadel_client'

def call(client)
  client.users.create_user_passkey_registration('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::BeginUserPasskeyRegistrationRequest.new(rp_id: 'example.com', rp_origins: ['https://example.com']))
end
```

### `delete_my_identity_link`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```ruby file
require 'zitadel_client'

def call(client)
  client.users.delete_my_identity_link('connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `delete_my_passkey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```ruby file
require 'zitadel_client'

def call(client)
  client.users.delete_my_passkey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `delete_user`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.users.delete_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `delete_user_passkey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```ruby file
require 'zitadel_client'

def call(client)
  client.users.delete_user_passkey('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', 'upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD')
end
```

### `get_my_password_state`

`GET /projects/{project_id}/users/me/password`

Get my password state

```ruby file
require 'zitadel_client'

def call(client)
  client.users.get_my_password_state('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_my_user`

`GET /projects/{project_id}/users/me`

Get my user information

```ruby file
require 'zitadel_client'

def call(client)
  client.users.get_my_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_my_user_schema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```ruby file
require 'zitadel_client'

def call(client)
  client.users.get_my_user_schema('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `get_user`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.users.get_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `get_user_password_state`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```ruby file
require 'zitadel_client'

def call(client)
  client.users.get_user_password_state('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `list_my_consents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_my_consents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_my_identity_links`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_my_identity_links('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_my_passkeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_my_passkeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_my_personal_access_tokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_my_personal_access_tokens
end
```

### `list_my_sessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_my_sessions('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_my_teams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_my_teams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `list_user_identity_links`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_user_identity_links('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `list_user_passkeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_user_passkeys('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `list_user_teams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```ruby file
require 'zitadel_client'

def call(client)
  client.users.list_user_teams('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `query_users`

`POST /projects/{project_id}/users/query`

Query users

```ruby file
require 'zitadel_client'

def call(client)
  client.users.query_users('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::QueryUsersRequest.new)
end
```

### `revoke_my_consent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```ruby file
require 'zitadel_client'

def call(client)
  client.users.revoke_my_consent('consent_01JD3B7K2M9P4R6T8V0X2Z4C6E', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `revoke_my_consents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```ruby file
require 'zitadel_client'

def call(client)
  client.users.revoke_my_consents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `revoke_my_personal_access_token`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```ruby file
require 'zitadel_client'

def call(client)
  client.users.revoke_my_personal_access_token('tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E')
end
```

### `revoke_user_consents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```ruby file
require 'zitadel_client'

def call(client)
  client.users.revoke_user_consents('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM')
end
```

### `set_user_password`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```ruby file
require 'zitadel_client'

def call(client)
  client.users.set_user_password('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::SetUserPasswordRequest.new(password: 'example'))
end
```

### `update_my_passkey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```ruby file
require 'zitadel_client'

def call(client)
  client.users.update_my_passkey('upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD', 'proj_01KWH1P4MYS7F0N9WD3P2E4YM5', ZitadelClient::Models::UpdateMyPasskeyRequest.new(name: 'Work laptop'))
end
```

### `update_my_user`

`PATCH /projects/{project_id}/users/me`

Update my user information

```ruby file
require 'zitadel_client'

def call(client, patch_my_user_request)
  client.users.update_my_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', patch_my_user_request)
end
```

### `update_user`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```ruby file
require 'zitadel_client'

def call(client)
  client.users.update_user('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'user_01KWH3B72K7M7F0N9WD3P2E4YM', ZitadelClient::Models::PatchUserRequest.new)
end
```

## `client.variables`

### `delete_variable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```ruby file
require 'zitadel_client'

def call(client)
  client.variables.delete_variable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID')
end
```

### `get_variable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```ruby file
require 'zitadel_client'

def call(client)
  client.variables.get_variable('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', 'GITHUB_CLIENT_ID')
end
```

### `list_variables`

`GET /projects/{project_id}/variables`

List a project's variables

```ruby file
require 'zitadel_client'

def call(client)
  client.variables.list_variables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5')
end
```

### `set_variables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```ruby file
require 'zitadel_client'

def call(client, request_body_param)
  client.variables.set_variables('proj_01KWH1P4MYS7F0N9WD3P2E4YM5', request_body_param)
end
```
