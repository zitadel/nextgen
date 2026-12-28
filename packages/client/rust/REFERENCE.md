# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `get_application`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.applications.get_application(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("app_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_application_revision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.applications.get_application_revision(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("apprev_01KWH3B72K7M7F0N9WD3P2E4YN"), None).await?;
    Ok(())
}
```

### `publish_application`

`POST /projects/{project_id}/applications`

Publish an application

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateApplicationRequest;

async fn call(client: &Client, create_application_request: CreateApplicationRequest) -> Result<(), zitadel-client::Error> {
    client.applications.publish_application(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), create_application_request, None).await?;
    Ok(())
}
```

### `query_applications`

`POST /projects/{project_id}/applications/query`

Query applications

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryApplicationsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.applications.query_applications(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), QueryApplicationsRequest::new(), None).await?;
    Ok(())
}
```

### `rotate_application_client_secret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```rust file
use zitadel-client::Client;
use zitadel-client::models::RotateClientSecretRequest;
use zitadel-client::models::RotateClientSecretRequestPreviousSecretsEnum;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.applications.rotate_application_client_secret(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("app_01KWH3B72K7M7F0N9WD3P2E4YM"), RotateClientSecretRequest::new(String::from("web"), RotateClientSecretRequestPreviousSecretsEnum::KeepOneDay), None).await?;
    Ok(())
}
```

## `client.authentication_attempts`

### `create_auth_attempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateAuthAttemptRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.authentication_attempts.create_auth_attempt(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateAuthAttemptRequest::new(), None).await?;
    Ok(())
}
```

### `create_auth_attempt_challenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```rust file
use zitadel-client::Client;
use zitadel-client::models::ChallengeMethod;
use zitadel-client::models::IssueChallengeRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.authentication_attempts.create_auth_attempt_challenge(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), IssueChallengeRequest::new(ChallengeMethod::Password), None).await?;
    Ok(())
}
```

### `create_auth_attempt_handoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.authentication_attempts.create_auth_attempt_handoff(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), None).await?;
    Ok(())
}
```

### `get_auth_attempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.authentication_attempts.get_auth_attempt(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), None).await?;
    Ok(())
}
```

### `verify_auth_attempt_challenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```rust file
use zitadel-client::Client;
use zitadel-client::models::VerifyChallengeRequest;

async fn call(client: &Client, verify_challenge_request: VerifyChallengeRequest) -> Result<(), zitadel-client::Error> {
    client.authentication_attempts.verify_auth_attempt_challenge(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), String::from("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), verify_challenge_request, None).await?;
    Ok(())
}
```

## `client.branding`

### `get_branding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.branding.get_branding(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("brnd_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_branding`

`GET /projects/{project_id}/branding`

List branding revisions

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.branding.list_branding(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `publish_branding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```rust file
use zitadel-client::Client;
use zitadel-client::models::Branding;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.branding.publish_branding(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), Branding::new(), None).await?;
    Ok(())
}
```

## `client.connections`

### `get_connection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.connections.get_connection(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("conn_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_connection_revision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.connections.get_connection_revision(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("connrev_01KWH3B72K7M7F0N9WD3P2E4YN"), None).await?;
    Ok(())
}
```

### `list_connection_revisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.connections.list_connection_revisions(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("conn_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `publish_connection`

`POST /projects/{project_id}/connections`

Publish a connection

```rust file
use zitadel-client::Client;
use zitadel-client::models::Connection;
use zitadel-client::models::PublishConnectionRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.connections.publish_connection(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), PublishConnectionRequest::new(Connection::new(String::from("google"), String::from("example"))), None).await?;
    Ok(())
}
```

### `query_connections`

`POST /projects/{project_id}/connections/query`

Query connections

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryConnectionsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.connections.query_connections(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), QueryConnectionsRequest::new(), None).await?;
    Ok(())
}
```

## `client.delegations`

### `get_delegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.delegations.get_delegation(String::from("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `query_delegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryDelegationsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.delegations.query_delegations(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), QueryDelegationsRequest::new(), None).await?;
    Ok(())
}
```

### `revoke_delegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.delegations.revoke_delegation(String::from("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

## `client.deployments`

### `create_deployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateDeploymentRequest;
use zitadel-client::models::DeploymentPrimaryTarget;
use zitadel-client::models::DeploymentTargetsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.deployments.create_deployment(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateDeploymentRequest::new(DeploymentTargetsRequest::DeploymentPrimaryTarget(DeploymentPrimaryTarget::Primary)), None).await?;
    Ok(())
}
```

### `get_deployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.deployments.get_deployment(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("dep_01KX4SB9C8E1F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_deployment_variables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.deployments.list_deployment_variables(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("dep_01KX4SB9C8E1F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_deployments`

`GET /projects/{project_id}/deployments`

List deployments

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.deployments.list_deployments(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `rollback_deployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.deployments.rollback_deployment(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("dep_01KX4SB9C8E1F0N9WD3P2E4YM5"), None, None).await?;
    Ok(())
}
```

## `client.events`

### `get_event`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.events.get_event(String::from("evt_01HZYABCDEFGHJKMNPQRSTVWXY"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_events`

`GET /projects/{project_id}/events`

List events

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.events.list_events(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

## `client.flow_definitions`

### `get_flow_definition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.flow_definitions.get_flow_definition(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6"), None).await?;
    Ok(())
}
```

### `list_flow_definitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.flow_definitions.list_flow_definitions(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `publish_flow_definition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateFlowDefinitionRequest;
use zitadel-client::models::FlowDefinition;
use zitadel-client::models::FlowDefinitionStep;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.flow_definitions.publish_flow_definition(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateFlowDefinitionRequest::new(FlowDefinition::new(String::from("standard-login"), String::from("human-user"), std::collections::HashMap::from([(String::from("key"), String::from("example"))]), vec![FlowDefinitionStep::new(String::from("login"))])), None).await?;
    Ok(())
}
```

## `client.flows`

### `create_flow`

`POST /projects/{project_id}/flows`

Start a flow

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateFlowRequest;
use zitadel-client::models::CreateFlowRequestPurposeEnum;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.flows.create_flow(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateFlowRequest::new(CreateFlowRequestPurposeEnum::Login), None).await?;
    Ok(())
}
```

### `get_flow_step`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.flows.get_flow_step(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7"), None).await?;
    Ok(())
}
```

### `submit_flow_step`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```rust file
use zitadel-client::Client;
use zitadel-client::models::FlowSubmitRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.flows.submit_flow_step(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7"), FlowSubmitRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

## `client.invitations`

### `accept_invitation`

`POST /platform/invitations/accept`

Accept an invitation

```rust file
use zitadel-client::Client;
use zitadel-client::models::InvitationTokenRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.invitations.accept_invitation(InvitationTokenRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

### `cancel_invitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.invitations.cancel_invitation(String::from("inv_01JD3B7K2M9P4R6T8V0X2Z4C6E"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `create_invitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateInvitationProjectMemberRequest;
use zitadel-client::models::CreateInvitationProjectMemberRequestTypeEnum;
use zitadel-client::models::CreateInvitationRequest;
use zitadel-client::models::InvitationProjectMemberPayload;
use zitadel-client::models::InvitationProjectMemberPayloadRoleEnum;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.invitations.create_invitation(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateInvitationRequest::CreateInvitationProjectMemberRequest(CreateInvitationProjectMemberRequest::new(CreateInvitationProjectMemberRequestTypeEnum::ProjectMember, InvitationProjectMemberPayload::new(InvitationProjectMemberPayloadRoleEnum::Viewer))), None).await?;
    Ok(())
}
```

### `get_invitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.invitations.get_invitation(String::from("inv_01JD3B7K2M9P4R6T8V0X2Z4C6E"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_invitations`

`GET /projects/{project_id}/invitations`

List invitations

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.invitations.list_invitations(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `lookup_invitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```rust file
use zitadel-client::Client;
use zitadel-client::models::InvitationTokenRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.invitations.lookup_invitation(InvitationTokenRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

### `reject_invitation`

`POST /platform/invitations/reject`

Reject an invitation

```rust file
use zitadel-client::Client;
use zitadel-client::models::InvitationTokenRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.invitations.reject_invitation(InvitationTokenRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

## `client.o_auth_settings`

### `get_o_auth_settings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.o_auth_settings.get_o_auth_settings(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

## `client.platform`

### `add_platform_origin`

`POST /platform/origins`

Add an origin pattern on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::ProjectOrigin;
use zitadel-client::models::ProjectOriginKindEnum;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.add_platform_origin(ProjectOrigin::new(String::from("example"), ProjectOriginKindEnum::Primary), None).await?;
    Ok(())
}
```

### `build_platform_release`

`POST /platform/releases/build`

Build a release from files on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::BuildReleaseRequest;
use zitadel-client::models::ConfigurationBundle;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.build_platform_release(BuildReleaseRequest::new(ConfigurationBundle::new()), None).await?;
    Ok(())
}
```

### `create_platform_admin`

`POST /platform/admins`

Make a user a platform admin

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreatePlatformAdminRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.create_platform_admin(CreatePlatformAdminRequest::new(String::from("user_01JQ8B4M6V5H2T9X0K3N7R1C4D")), None).await?;
    Ok(())
}
```

### `create_platform_auth_attempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateAuthAttemptRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.create_platform_auth_attempt(CreateAuthAttemptRequest::new(), None).await?;
    Ok(())
}
```

### `create_platform_auth_attempt_challenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::ChallengeMethod;
use zitadel-client::models::IssueChallengeRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.create_platform_auth_attempt_challenge(String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), IssueChallengeRequest::new(ChallengeMethod::Password), None).await?;
    Ok(())
}
```

### `create_platform_auth_attempt_handoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.create_platform_auth_attempt_handoff(String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), None).await?;
    Ok(())
}
```

### `create_platform_deployment`

`POST /platform/deployments`

Create a deployment on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateDeploymentRequest;
use zitadel-client::models::DeploymentPrimaryTarget;
use zitadel-client::models::DeploymentTargetsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.create_platform_deployment(CreateDeploymentRequest::new(DeploymentTargetsRequest::DeploymentPrimaryTarget(DeploymentPrimaryTarget::Primary)), None).await?;
    Ok(())
}
```

### `create_platform_flow`

`POST /platform/flows`

Start a flow on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateFlowRequest;
use zitadel-client::models::CreateFlowRequestPurposeEnum;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.create_platform_flow(CreateFlowRequest::new(CreateFlowRequestPurposeEnum::Login), None).await?;
    Ok(())
}
```

### `create_platform_release`

`POST /platform/releases`

Create a release on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateReleasePointer;
use zitadel-client::models::CreateReleaseRequest;
use zitadel-client::models::ReleasePointerKind;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.create_platform_release(CreateReleaseRequest::new(vec![CreateReleasePointer::new(ReleasePointerKind::Schema, String::from("https://example.com/schemas/default-human-user.json"))]), None).await?;
    Ok(())
}
```

### `delete_platform_admin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.delete_platform_admin(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `delete_platform_variable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.delete_platform_variable(String::from("GITHUB_CLIENT_ID"), None).await?;
    Ok(())
}
```

### `evaluate_platform_policy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::ClientAdmissionPolicyName;
use zitadel-client::models::ClientAdmitConfig;
use zitadel-client::models::ClientAdmitEvaluateInput;
use zitadel-client::models::ClientAdmitEvaluateRequest;
use zitadel-client::models::EvaluatePolicyRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.evaluate_platform_policy(EvaluatePolicyRequest::ClientAdmitEvaluateRequest(ClientAdmitEvaluateRequest::new(ClientAdmissionPolicyName::ClientAdmission, ClientAdmitConfig::new(), ClientAdmitEvaluateInput::new(String::from("example")))), None).await?;
    Ok(())
}
```

### `get_platform`

`GET /platform`

Get the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform(None).await?;
    Ok(())
}
```

### `get_platform_application`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_application(String::from("app_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_platform_application_revision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_application_revision(String::from("apprev_01KWH3B72K7M7F0N9WD3P2E4YN"), None).await?;
    Ok(())
}
```

### `get_platform_auth_attempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_auth_attempt(String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), None).await?;
    Ok(())
}
```

### `get_platform_branding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_branding(String::from("brnd_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_platform_connection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_connection(String::from("conn_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_platform_connection_revision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_connection_revision(String::from("connrev_01KWH3B72K7M7F0N9WD3P2E4YN"), None).await?;
    Ok(())
}
```

### `get_platform_delegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_delegation(String::from("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8"), None).await?;
    Ok(())
}
```

### `get_platform_deployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_deployment(String::from("dep_01KX4SB9C8E1F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_platform_event`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_event(String::from("evt_01HZYABCDEFGHJKMNPQRSTVWXY"), None).await?;
    Ok(())
}
```

### `get_platform_flow_definition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_flow_definition(String::from("flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6"), None).await?;
    Ok(())
}
```

### `get_platform_flow_step`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_flow_step(String::from("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7"), None).await?;
    Ok(())
}
```

### `get_platform_o_auth_settings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_o_auth_settings(String::from("oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_platform_policy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_policy(String::from("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_platform_policy_revision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_policy_revision(String::from("polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6"), None).await?;
    Ok(())
}
```

### `get_platform_release`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_release(String::from("rel_01KX3RG8A7F0N9WD3P2E4YM5C1"), None).await?;
    Ok(())
}
```

### `get_platform_schema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_schema(String::from("sch_01KWHF2XY6RN7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_platform_variable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.get_platform_variable(String::from("GITHUB_CLIENT_ID"), None).await?;
    Ok(())
}
```

### `list_platform_admins`

`GET /platform/admins`

List the platform admins

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_admins(None).await?;
    Ok(())
}
```

### `list_platform_branding`

`GET /platform/branding`

List branding revisions on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_branding(None).await?;
    Ok(())
}
```

### `list_platform_connection_revisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_connection_revisions(String::from("conn_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `list_platform_deployment_variables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_deployment_variables(String::from("dep_01KX4SB9C8E1F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_platform_deployments`

`GET /platform/deployments`

List deployments on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_deployments(None).await?;
    Ok(())
}
```

### `list_platform_events`

`GET /platform/events`

List events on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_events(None).await?;
    Ok(())
}
```

### `list_platform_flow_definitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_flow_definitions(None).await?;
    Ok(())
}
```

### `list_platform_policies`

`GET /platform/policies`

List policies on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_policies(None).await?;
    Ok(())
}
```

### `list_platform_policy_revisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_policy_revisions(String::from("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_platform_previews`

`GET /platform/previews`

List a project's previews on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_previews(None).await?;
    Ok(())
}
```

### `list_platform_releases`

`GET /platform/releases`

List releases on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_releases(None).await?;
    Ok(())
}
```

### `list_platform_schemas`

`GET /platform/schemas`

List schemas on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_schemas(None).await?;
    Ok(())
}
```

### `list_platform_variables`

`GET /platform/variables`

List a project's variables on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.list_platform_variables(None).await?;
    Ok(())
}
```

### `publish_platform_application`

`POST /platform/applications`

Publish an application on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateApplicationRequest;

async fn call(client: &Client, create_application_request: CreateApplicationRequest) -> Result<(), zitadel-client::Error> {
    client.platform.publish_platform_application(create_application_request, None).await?;
    Ok(())
}
```

### `publish_platform_branding`

`POST /platform/branding`

Publish a branding revision on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::Branding;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.publish_platform_branding(Branding::new(), None).await?;
    Ok(())
}
```

### `publish_platform_connection`

`POST /platform/connections`

Publish a connection on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::Connection;
use zitadel-client::models::PublishConnectionRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.publish_platform_connection(PublishConnectionRequest::new(Connection::new(String::from("google"), String::from("example"))), None).await?;
    Ok(())
}
```

### `publish_platform_flow_definition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateFlowDefinitionRequest;
use zitadel-client::models::FlowDefinition;
use zitadel-client::models::FlowDefinitionStep;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.publish_platform_flow_definition(CreateFlowDefinitionRequest::new(FlowDefinition::new(String::from("standard-login"), String::from("human-user"), std::collections::HashMap::from([(String::from("key"), String::from("example"))]), vec![FlowDefinitionStep::new(String::from("login"))])), None).await?;
    Ok(())
}
```

### `publish_platform_policy`

`POST /platform/policies`

Publish a policy on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::AuthenticationConfig;
use zitadel-client::models::AuthenticationPolicyInput;
use zitadel-client::models::AuthenticationPolicyName;
use zitadel-client::models::PublishPolicyRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.publish_platform_policy(PublishPolicyRequest::AuthenticationPolicyInput(AuthenticationPolicyInput::new(AuthenticationPolicyName::Authentication, AuthenticationConfig::new())), None).await?;
    Ok(())
}
```

### `publish_platform_schema`

`POST /platform/schemas`

Publish a schema on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::PublishSchemaRequest;

async fn call(client: &Client, publish_schema_request: PublishSchemaRequest) -> Result<(), zitadel-client::Error> {
    client.platform.publish_platform_schema(publish_schema_request, None).await?;
    Ok(())
}
```

### `query_platform_applications`

`POST /platform/applications/query`

Query applications on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryApplicationsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.query_platform_applications(QueryApplicationsRequest::new(), None).await?;
    Ok(())
}
```

### `query_platform_connections`

`POST /platform/connections/query`

Query connections on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryConnectionsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.query_platform_connections(QueryConnectionsRequest::new(), None).await?;
    Ok(())
}
```

### `query_platform_delegations`

`POST /platform/delegations/query`

Query delegations on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryDelegationsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.query_platform_delegations(QueryDelegationsRequest::new(), None).await?;
    Ok(())
}
```

### `remove_platform_origin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::RemoveProjectOriginRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.remove_platform_origin(RemoveProjectOriginRequest::new(String::from("https://app.example.com")), None).await?;
    Ok(())
}
```

### `remove_platform_preview`

`POST /platform/previews/remove`

Remove a preview on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::RemovePreviewRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.remove_platform_preview(RemovePreviewRequest::new(String::from("https://app.acme.com")), None).await?;
    Ok(())
}
```

### `revoke_platform_delegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.revoke_platform_delegation(String::from("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8"), None).await?;
    Ok(())
}
```

### `revoke_platform_release`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.revoke_platform_release(String::from("rel_01KX3RG8A7F0N9WD3P2E4YM5C1"), None).await?;
    Ok(())
}
```

### `rollback_platform_deployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.rollback_platform_deployment(String::from("dep_01KX4SB9C8E1F0N9WD3P2E4YM5"), None, None).await?;
    Ok(())
}
```

### `rotate_platform_application_client_secret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::RotateClientSecretRequest;
use zitadel-client::models::RotateClientSecretRequestPreviousSecretsEnum;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.rotate_platform_application_client_secret(String::from("app_01KWH3B72K7M7F0N9WD3P2E4YM"), RotateClientSecretRequest::new(String::from("web"), RotateClientSecretRequestPreviousSecretsEnum::KeepOneDay), None).await?;
    Ok(())
}
```

### `set_platform_variables`

`PATCH /platform/variables`

Set a project's variables on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::VariableInput;

async fn call(client: &Client, request_body_param: std::collections::HashMap<String, VariableInput>) -> Result<(), zitadel-client::Error> {
    client.platform.set_platform_variables(request_body_param, None).await?;
    Ok(())
}
```

### `submit_platform_flow_step`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::FlowSubmitRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.submit_platform_flow_step(String::from("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7"), FlowSubmitRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

### `update_platform`

`PATCH /platform`

Update the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::PatchProjectRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform.update_platform(PatchProjectRequest::new(), None).await?;
    Ok(())
}
```

### `verify_platform_auth_attempt_challenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::VerifyChallengeRequest;

async fn call(client: &Client, verify_challenge_request: VerifyChallengeRequest) -> Result<(), zitadel-client::Error> {
    client.platform.verify_platform_auth_attempt_challenge(String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), String::from("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), verify_challenge_request, None).await?;
    Ok(())
}
```

## `client.platform_accounts`

### `complete_my_platform_passkey_registration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CompleteMyPasskeyRegistrationRequest;

async fn call(client: &Client, complete_my_passkey_registration_request: CompleteMyPasskeyRegistrationRequest) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.complete_my_platform_passkey_registration(String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), complete_my_passkey_registration_request, None).await?;
    Ok(())
}
```

### `complete_platform_user_passkey_registration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::FinishUserPasskeyRegistrationRequest;

async fn call(client: &Client, finish_user_passkey_registration_request: FinishUserPasskeyRegistrationRequest) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.complete_platform_user_passkey_registration(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), finish_user_passkey_registration_request, None).await?;
    Ok(())
}
```

### `create_my_platform_passkey_registration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::api::options::CreateMyPlatformPasskeyRegistrationOptions;
use zitadel-client::models::CreateMyPasskeyRegistrationRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.create_my_platform_passkey_registration(CreateMyPasskeyRegistrationRequest::new(String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")), Some(&CreateMyPlatformPasskeyRegistrationOptions::new(String::from("https://www.acme.com")))).await?;
    Ok(())
}
```

### `create_platform_session`

`POST /platform/sessions`

Create an anonymous session on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateSessionRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.create_platform_session(CreateSessionRequest::new(), None).await?;
    Ok(())
}
```

### `create_platform_team`

`POST /platform/teams`

Create a team on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateTeamRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.create_platform_team(CreateTeamRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

### `create_platform_team_membership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateTeamMembershipRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.create_platform_team_membership(String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), CreateTeamMembershipRequest::new(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM")), None).await?;
    Ok(())
}
```

### `create_platform_user`

`POST /platform/users`

Create a user on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateUserRequest;

async fn call(client: &Client, create_user_request: CreateUserRequest) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.create_platform_user(create_user_request, None).await?;
    Ok(())
}
```

### `create_platform_user_passkey_registration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::BeginUserPasskeyRegistrationRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.create_platform_user_passkey_registration(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), BeginUserPasskeyRegistrationRequest::new(String::from("example.com"), vec![String::from("https://example.com")]), None).await?;
    Ok(())
}
```

### `deactivate_platform_team`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.deactivate_platform_team(String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), None).await?;
    Ok(())
}
```

### `delete_my_platform_identity_link`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.delete_my_platform_identity_link(String::from("connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD"), None).await?;
    Ok(())
}
```

### `delete_my_platform_passkey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.delete_my_platform_passkey(String::from("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD"), None).await?;
    Ok(())
}
```

### `delete_platform_team_membership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.delete_platform_team_membership(String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `delete_platform_team_role`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.delete_platform_team_role(String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `delete_platform_user`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.delete_platform_user(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `delete_platform_user_passkey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.delete_platform_user_passkey(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), String::from("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD"), None).await?;
    Ok(())
}
```

### `exchange_platform_handoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::ExchangeRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.exchange_platform_handoff(ExchangeRequest::new(String::from("handoff_abc123def456xyz")), None).await?;
    Ok(())
}
```

### `get_my_platform_password_state`

`GET /platform/users/me/password`

Get my password state on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_my_platform_password_state(None).await?;
    Ok(())
}
```

### `get_my_platform_session`

`GET /platform/sessions/me`

Get my session on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_my_platform_session(None).await?;
    Ok(())
}
```

### `get_my_platform_session_csrf_token`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_my_platform_session_csrf_token(None).await?;
    Ok(())
}
```

### `get_my_platform_user`

`GET /platform/users/me`

Get my user information on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_my_platform_user(None).await?;
    Ok(())
}
```

### `get_my_platform_user_schema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_my_platform_user_schema(None).await?;
    Ok(())
}
```

### `get_platform_session`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_platform_session(String::from("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), None).await?;
    Ok(())
}
```

### `get_platform_team`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_platform_team(String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), None).await?;
    Ok(())
}
```

### `get_platform_team_role`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_platform_team_role(String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_platform_user`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_platform_user(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_platform_user_password_state`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.get_platform_user_password_state(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `list_my_platform_consents`

`GET /platform/users/me/consents`

List my consents on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.list_my_platform_consents(None).await?;
    Ok(())
}
```

### `list_my_platform_identity_links`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.list_my_platform_identity_links(None).await?;
    Ok(())
}
```

### `list_my_platform_passkeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.list_my_platform_passkeys(None).await?;
    Ok(())
}
```

### `list_my_platform_sessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.list_my_platform_sessions(None).await?;
    Ok(())
}
```

### `list_my_platform_teams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.list_my_platform_teams(None).await?;
    Ok(())
}
```

### `list_platform_user_identity_links`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.list_platform_user_identity_links(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `list_platform_user_passkeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.list_platform_user_passkeys(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `list_platform_user_teams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.list_platform_user_teams(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `query_platform_sessions`

`POST /platform/sessions/query`

Query sessions on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::QuerySessionsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.query_platform_sessions(QuerySessionsRequest::new(), None).await?;
    Ok(())
}
```

### `query_platform_teams`

`POST /platform/teams/query`

Query teams on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryTeamsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.query_platform_teams(QueryTeamsRequest::new(), None).await?;
    Ok(())
}
```

### `query_platform_users`

`POST /platform/users/query`

Query users on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryUsersRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.query_platform_users(QueryUsersRequest::new(), None).await?;
    Ok(())
}
```

### `revoke_my_platform_consent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.revoke_my_platform_consent(String::from("consent_01JD3B7K2M9P4R6T8V0X2Z4C6E"), None).await?;
    Ok(())
}
```

### `revoke_my_platform_consents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.revoke_my_platform_consents(None).await?;
    Ok(())
}
```

### `revoke_my_platform_session`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.revoke_my_platform_session(None).await?;
    Ok(())
}
```

### `revoke_platform_session`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.revoke_platform_session(String::from("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), None).await?;
    Ok(())
}
```

### `revoke_platform_user_consents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.revoke_platform_user_consents(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `set_platform_team_role`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::SetTeamRoleRequest;
use zitadel-client::models::TeamRoleName;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.set_platform_team_role(String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), SetTeamRoleRequest::new(TeamRoleName::Admin), None).await?;
    Ok(())
}
```

### `set_platform_user_password`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::SetUserPasswordRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.set_platform_user_password(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), SetUserPasswordRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

### `update_my_platform_passkey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::UpdateMyPasskeyRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.update_my_platform_passkey(String::from("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD"), UpdateMyPasskeyRequest::new(String::from("Work laptop")), None).await?;
    Ok(())
}
```

### `update_my_platform_user`

`PATCH /platform/users/me`

Update my user information on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::PatchMyUserRequest;

async fn call(client: &Client, patch_my_user_request: PatchMyUserRequest) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.update_my_platform_user(patch_my_user_request, None).await?;
    Ok(())
}
```

### `update_platform_team`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::UpdateTeamRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.update_platform_team(String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), UpdateTeamRequest::new(), None).await?;
    Ok(())
}
```

### `update_platform_user`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```rust file
use zitadel-client::Client;
use zitadel-client::models::PatchUserRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.platform_accounts.update_platform_user(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), PatchUserRequest::new(), None).await?;
    Ok(())
}
```

## `client.policies`

### `evaluate_policy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```rust file
use zitadel-client::Client;
use zitadel-client::models::ClientAdmissionPolicyName;
use zitadel-client::models::ClientAdmitConfig;
use zitadel-client::models::ClientAdmitEvaluateInput;
use zitadel-client::models::ClientAdmitEvaluateRequest;
use zitadel-client::models::EvaluatePolicyRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.policies.evaluate_policy(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), EvaluatePolicyRequest::ClientAdmitEvaluateRequest(ClientAdmitEvaluateRequest::new(ClientAdmissionPolicyName::ClientAdmission, ClientAdmitConfig::new(), ClientAdmitEvaluateInput::new(String::from("example")))), None).await?;
    Ok(())
}
```

### `get_policy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.policies.get_policy(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_policy_revision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.policies.get_policy_revision(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6"), None).await?;
    Ok(())
}
```

### `list_policies`

`GET /projects/{project_id}/policies`

List policies

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.policies.list_policies(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_policy_revisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.policies.list_policy_revisions(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `publish_policy`

`POST /projects/{project_id}/policies`

Publish a policy

```rust file
use zitadel-client::Client;
use zitadel-client::models::AuthenticationConfig;
use zitadel-client::models::AuthenticationPolicyInput;
use zitadel-client::models::AuthenticationPolicyName;
use zitadel-client::models::PublishPolicyRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.policies.publish_policy(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), PublishPolicyRequest::AuthenticationPolicyInput(AuthenticationPolicyInput::new(AuthenticationPolicyName::Authentication, AuthenticationConfig::new())), None).await?;
    Ok(())
}
```

## `client.previews`

### `list_project_previews`

`GET /projects/{project_id}/previews`

List a project's previews

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.previews.list_project_previews(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `remove_project_preview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```rust file
use zitadel-client::Client;
use zitadel-client::models::RemovePreviewRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.previews.remove_project_preview(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), RemovePreviewRequest::new(String::from("https://app.acme.com")), None).await?;
    Ok(())
}
```

## `client.projects`

### `add_project_origin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```rust file
use zitadel-client::Client;
use zitadel-client::models::ProjectOrigin;
use zitadel-client::models::ProjectOriginKindEnum;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.add_project_origin(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), ProjectOrigin::new(String::from("example"), ProjectOriginKindEnum::Primary), None).await?;
    Ok(())
}
```

### `complete_project_claim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```rust file
use zitadel-client::Client;
use zitadel-client::models::CompleteClaimRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.complete_project_claim(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CompleteClaimRequest::new(String::from("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")), None).await?;
    Ok(())
}
```

### `create_project`

`POST /projects`

Create a project

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateProjectRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.create_project(CreateProjectRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

### `create_project_claim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.create_project_claim(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_project`

`GET /projects/{project_id}`

Get a project by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.get_project(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_project_claim_status`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```rust file
use zitadel-client::Client;
use zitadel-client::api::options::GetProjectClaimStatusOptions;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.get_project_claim_status(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), Some(&GetProjectClaimStatusOptions::new(String::from("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")))).await?;
    Ok(())
}
```

### `get_project_claim_window`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```rust file
use zitadel-client::Client;
use zitadel-client::api::options::GetProjectClaimWindowOptions;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.get_project_claim_window(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), Some(&GetProjectClaimWindowOptions::new(String::from("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")))).await?;
    Ok(())
}
```

### `list_my_projects`

`GET /platform/users/me/projects`

List the projects I can act on

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.list_my_projects(None).await?;
    Ok(())
}
```

### `list_project_members`

`GET /projects/{project_id}/members`

List the members of a project

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.list_project_members(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `query_projects`

`POST /projects/query`

Query projects

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryProjectsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.query_projects(QueryProjectsRequest::new(), None).await?;
    Ok(())
}
```

### `remove_project_origin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```rust file
use zitadel-client::Client;
use zitadel-client::models::RemoveProjectOriginRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.remove_project_origin(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), RemoveProjectOriginRequest::new(String::from("https://app.example.com")), None).await?;
    Ok(())
}
```

### `update_project`

`PATCH /projects/{project_id}`

Update a project

```rust file
use zitadel-client::Client;
use zitadel-client::models::PatchProjectRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.projects.update_project(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), PatchProjectRequest::new(), None).await?;
    Ok(())
}
```

## `client.releases`

### `build_release`

`POST /projects/{project_id}/releases/build`

Build a release from files

```rust file
use zitadel-client::Client;
use zitadel-client::models::BuildReleaseRequest;
use zitadel-client::models::ConfigurationBundle;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.releases.build_release(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), BuildReleaseRequest::new(ConfigurationBundle::new()), None).await?;
    Ok(())
}
```

### `create_release`

`POST /projects/{project_id}/releases`

Create a release

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateReleasePointer;
use zitadel-client::models::CreateReleaseRequest;
use zitadel-client::models::ReleasePointerKind;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.releases.create_release(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateReleaseRequest::new(vec![CreateReleasePointer::new(ReleasePointerKind::Schema, String::from("https://example.com/schemas/default-human-user.json"))]), None).await?;
    Ok(())
}
```

### `get_release`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.releases.get_release(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("rel_01KX3RG8A7F0N9WD3P2E4YM5C1"), None).await?;
    Ok(())
}
```

### `list_releases`

`GET /projects/{project_id}/releases`

List releases

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.releases.list_releases(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `revoke_release`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.releases.revoke_release(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("rel_01KX3RG8A7F0N9WD3P2E4YM5C1"), None).await?;
    Ok(())
}
```

## `client.role_assignments`

### `create_role_assignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateRoleAssignmentRequest;
use zitadel-client::models::CreateRoleAssignmentRequestRoleEnum;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.role_assignments.create_role_assignment(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateRoleAssignmentRequest::new(CreateRoleAssignmentRequestRoleEnum::Viewer), None).await?;
    Ok(())
}
```

### `delete_role_assignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.role_assignments.delete_role_assignment(String::from("asgn_01KWH9D4R2V7F0N9WD3P2E4YM8"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_role_assignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.role_assignments.get_role_assignment(String::from("asgn_01KWH9D4R2V7F0N9WD3P2E4YM8"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `query_role_assignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryRoleAssignmentsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.role_assignments.query_role_assignments(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), QueryRoleAssignmentsRequest::new(), None).await?;
    Ok(())
}
```

## `client.schemas`

### `get_schema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.schemas.get_schema(String::from("sch_01KWHF2XY6RN7F0N9WD3P2E4YM"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_schemas`

`GET /projects/{project_id}/schemas`

List schemas

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.schemas.list_schemas(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `publish_schema`

`POST /projects/{project_id}/schemas`

Publish a schema

```rust file
use zitadel-client::Client;
use zitadel-client::models::PublishSchemaRequest;

async fn call(client: &Client, publish_schema_request: PublishSchemaRequest) -> Result<(), zitadel-client::Error> {
    client.schemas.publish_schema(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), publish_schema_request, None).await?;
    Ok(())
}
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```rust file
use zitadel-client::Client;
use zitadel-client::models::SearchRequest;
use zitadel-client::models::SearchResultType;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.search.search(SearchRequest::new(String::from("ann@example.com"), std::collections::HashSet::from([SearchResultType::User])), None).await?;
    Ok(())
}
```

## `client.sessions`

### `create_session`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateSessionRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sessions.create_session(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateSessionRequest::new(), None).await?;
    Ok(())
}
```

### `exchange_handoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```rust file
use zitadel-client::Client;
use zitadel-client::models::ExchangeRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sessions.exchange_handoff(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), ExchangeRequest::new(String::from("handoff_abc123def456xyz")), None).await?;
    Ok(())
}
```

### `get_my_session`

`GET /projects/{project_id}/sessions/me`

Get my session

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sessions.get_my_session(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_my_session_csrf_token`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sessions.get_my_session_csrf_token(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_session`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sessions.get_session(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), None).await?;
    Ok(())
}
```

### `query_sessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```rust file
use zitadel-client::Client;
use zitadel-client::models::QuerySessionsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sessions.query_sessions(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), QuerySessionsRequest::new(), None).await?;
    Ok(())
}
```

### `revoke_my_session`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sessions.revoke_my_session(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `revoke_session`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sessions.revoke_session(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), None).await?;
    Ok(())
}
```

## `client.sign_in`

### `create_sign_in`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateSignInRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sign_in.create_sign_in(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateSignInRequest::new(String::from("https://shop.example.com")), None).await?;
    Ok(())
}
```

### `create_sign_up`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateSignUpRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sign_in.create_sign_up(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateSignUpRequest::new(String::from("https://shop.example.com")), None).await?;
    Ok(())
}
```

### `verify_sign_in`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```rust file
use zitadel-client::Client;
use zitadel-client::models::VerifySignInRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.sign_in.verify_sign_in(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), VerifySignInRequest::new(String::from("https://shop.example.com")), None).await?;
    Ok(())
}
```

## `client.system`

### `get_live`

`GET /livez`

Check the server's liveness

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.system.get_live(None).await?;
    Ok(())
}
```

### `get_ready`

`GET /readyz`

Check the server's readiness

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.system.get_ready(None).await?;
    Ok(())
}
```

## `client.teams`

### `create_team`

`POST /projects/{project_id}/teams`

Create a team

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateTeamRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.teams.create_team(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateTeamRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

### `create_team_membership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateTeamMembershipRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.teams.create_team_membership(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), CreateTeamMembershipRequest::new(String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM")), None).await?;
    Ok(())
}
```

### `deactivate_team`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.teams.deactivate_team(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), None).await?;
    Ok(())
}
```

### `delete_team_membership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.teams.delete_team_membership(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_team`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.teams.get_team(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), None).await?;
    Ok(())
}
```

### `query_teams`

`POST /projects/{project_id}/teams/query`

Query teams

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryTeamsRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.teams.query_teams(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), QueryTeamsRequest::new(), None).await?;
    Ok(())
}
```

### `update_team`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```rust file
use zitadel-client::Client;
use zitadel-client::models::UpdateTeamRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.teams.update_team(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("team_01KZZY8PX8K8ATNVDSMRCZY4N1"), UpdateTeamRequest::new(), None).await?;
    Ok(())
}
```

## `client.users`

### `complete_my_passkey_registration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```rust file
use zitadel-client::Client;
use zitadel-client::models::CompleteMyPasskeyRegistrationRequest;

async fn call(client: &Client, complete_my_passkey_registration_request: CompleteMyPasskeyRegistrationRequest) -> Result<(), zitadel-client::Error> {
    client.users.complete_my_passkey_registration(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), complete_my_passkey_registration_request, None).await?;
    Ok(())
}
```

### `complete_user_passkey_registration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```rust file
use zitadel-client::Client;
use zitadel-client::models::FinishUserPasskeyRegistrationRequest;

async fn call(client: &Client, finish_user_passkey_registration_request: FinishUserPasskeyRegistrationRequest) -> Result<(), zitadel-client::Error> {
    client.users.complete_user_passkey_registration(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), finish_user_passkey_registration_request, None).await?;
    Ok(())
}
```

### `create_my_passkey_registration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```rust file
use zitadel-client::Client;
use zitadel-client::api::options::CreateMyPasskeyRegistrationOptions;
use zitadel-client::models::CreateMyPasskeyRegistrationRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.create_my_passkey_registration(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), CreateMyPasskeyRegistrationRequest::new(String::from("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C")), Some(&CreateMyPasskeyRegistrationOptions::new(String::from("https://www.acme.com")))).await?;
    Ok(())
}
```

### `create_my_personal_access_token`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreatePersonalAccessTokenRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.create_my_personal_access_token(CreatePersonalAccessTokenRequest::new(String::from("Deploy from CI"), std::collections::HashSet::from([String::from("example")]), "2027-03-02T10:00Z".parse::<zitadel-client::date_time::DateTime>().expect("the value is a date-time")), None).await?;
    Ok(())
}
```

### `create_user`

`POST /projects/{project_id}/users`

Create a user

```rust file
use zitadel-client::Client;
use zitadel-client::models::CreateUserRequest;

async fn call(client: &Client, create_user_request: CreateUserRequest) -> Result<(), zitadel-client::Error> {
    client.users.create_user(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), create_user_request, None).await?;
    Ok(())
}
```

### `create_user_passkey_registration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```rust file
use zitadel-client::Client;
use zitadel-client::models::BeginUserPasskeyRegistrationRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.create_user_passkey_registration(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), BeginUserPasskeyRegistrationRequest::new(String::from("example.com"), vec![String::from("https://example.com")]), None).await?;
    Ok(())
}
```

### `delete_my_identity_link`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.delete_my_identity_link(String::from("connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `delete_my_passkey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.delete_my_passkey(String::from("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `delete_user`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.delete_user(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `delete_user_passkey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.delete_user_passkey(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), String::from("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD"), None).await?;
    Ok(())
}
```

### `get_my_password_state`

`GET /projects/{project_id}/users/me/password`

Get my password state

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.get_my_password_state(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_my_user`

`GET /projects/{project_id}/users/me`

Get my user information

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.get_my_user(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_my_user_schema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.get_my_user_schema(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `get_user`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.get_user(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `get_user_password_state`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.get_user_password_state(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `list_my_consents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_my_consents(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_my_identity_links`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_my_identity_links(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_my_passkeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_my_passkeys(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_my_personal_access_tokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_my_personal_access_tokens(None).await?;
    Ok(())
}
```

### `list_my_sessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_my_sessions(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_my_teams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_my_teams(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `list_user_identity_links`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_user_identity_links(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `list_user_passkeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_user_passkeys(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `list_user_teams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.list_user_teams(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `query_users`

`POST /projects/{project_id}/users/query`

Query users

```rust file
use zitadel-client::Client;
use zitadel-client::models::QueryUsersRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.query_users(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), QueryUsersRequest::new(), None).await?;
    Ok(())
}
```

### `revoke_my_consent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.revoke_my_consent(String::from("consent_01JD3B7K2M9P4R6T8V0X2Z4C6E"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `revoke_my_consents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.revoke_my_consents(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `revoke_my_personal_access_token`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.revoke_my_personal_access_token(String::from("tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E"), None).await?;
    Ok(())
}
```

### `revoke_user_consents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.revoke_user_consents(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), None).await?;
    Ok(())
}
```

### `set_user_password`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```rust file
use zitadel-client::Client;
use zitadel-client::models::SetUserPasswordRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.set_user_password(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), SetUserPasswordRequest::new(String::from("example")), None).await?;
    Ok(())
}
```

### `update_my_passkey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```rust file
use zitadel-client::Client;
use zitadel-client::models::UpdateMyPasskeyRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.update_my_passkey(String::from("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD"), String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), UpdateMyPasskeyRequest::new(String::from("Work laptop")), None).await?;
    Ok(())
}
```

### `update_my_user`

`PATCH /projects/{project_id}/users/me`

Update my user information

```rust file
use zitadel-client::Client;
use zitadel-client::models::PatchMyUserRequest;

async fn call(client: &Client, patch_my_user_request: PatchMyUserRequest) -> Result<(), zitadel-client::Error> {
    client.users.update_my_user(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), patch_my_user_request, None).await?;
    Ok(())
}
```

### `update_user`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```rust file
use zitadel-client::Client;
use zitadel-client::models::PatchUserRequest;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.users.update_user(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("user_01KWH3B72K7M7F0N9WD3P2E4YM"), PatchUserRequest::new(), None).await?;
    Ok(())
}
```

## `client.variables`

### `delete_variable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.variables.delete_variable(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("GITHUB_CLIENT_ID"), None).await?;
    Ok(())
}
```

### `get_variable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.variables.get_variable(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), String::from("GITHUB_CLIENT_ID"), None).await?;
    Ok(())
}
```

### `list_variables`

`GET /projects/{project_id}/variables`

List a project's variables

```rust file
use zitadel-client::Client;

async fn call(client: &Client) -> Result<(), zitadel-client::Error> {
    client.variables.list_variables(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), None).await?;
    Ok(())
}
```

### `set_variables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```rust file
use zitadel-client::Client;
use zitadel-client::models::VariableInput;

async fn call(client: &Client, request_body_param: std::collections::HashMap<String, VariableInput>) -> Result<(), zitadel-client::Error> {
    client.variables.set_variables(String::from("proj_01KWH1P4MYS7F0N9WD3P2E4YM5"), request_body_param, None).await?;
    Ok(())
}
```
