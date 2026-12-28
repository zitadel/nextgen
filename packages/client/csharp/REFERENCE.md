# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.Applications`

### `GetApplication`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetApplicationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Applications.GetApplicationAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "app_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `GetApplicationRevision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetApplicationRevisionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Applications.GetApplicationRevisionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "apprev_01KWH3B72K7M7F0N9WD3P2E4YN");
    }
}
```

### `PublishApplication`

`POST /projects/{project_id}/applications`

Publish an application

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishApplicationExample
{
    public static async Task CallAsync(Client client, CreateApplicationRequest createApplicationRequest)
    {
        await client.Applications.PublishApplicationAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createApplicationRequest);
    }
}
```

### `QueryApplications`

`POST /projects/{project_id}/applications/query`

Query applications

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryApplicationsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Applications.QueryApplicationsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new QueryApplicationsRequest());
    }
}
```

### `RotateApplicationClientSecret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RotateApplicationClientSecretExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Applications.RotateApplicationClientSecretAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "app_01KWH3B72K7M7F0N9WD3P2E4YM", new RotateClientSecretRequest { Client = "web", PreviousSecrets = RotateClientSecretRequest.PreviousSecretsEnum.KeepOneDay });
    }
}
```

## `client.AuthenticationAttempts`

### `CreateAuthAttempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateAuthAttemptExample
{
    public static async Task CallAsync(Client client)
    {
        await client.AuthenticationAttempts.CreateAuthAttemptAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateAuthAttemptRequest());
    }
}
```

### `CreateAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateAuthAttemptChallengeExample
{
    public static async Task CallAsync(Client client)
    {
        await client.AuthenticationAttempts.CreateAuthAttemptChallengeAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", new IssueChallengeRequest { Method = ChallengeMethod.Password });
    }
}
```

### `CreateAuthAttemptHandoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateAuthAttemptHandoffExample
{
    public static async Task CallAsync(Client client)
    {
        await client.AuthenticationAttempts.CreateAuthAttemptHandoffAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `GetAuthAttempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetAuthAttemptExample
{
    public static async Task CallAsync(Client client)
    {
        await client.AuthenticationAttempts.GetAuthAttemptAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `VerifyAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class VerifyAuthAttemptChallengeExample
{
    public static async Task CallAsync(Client client, VerifyChallengeRequest verifyChallengeRequest)
    {
        await client.AuthenticationAttempts.VerifyAuthAttemptChallengeAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest);
    }
}
```

## `client.Branding`

### `GetBranding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetBrandingExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Branding.GetBrandingAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListBranding`

`GET /projects/{project_id}/branding`

List branding revisions

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListBrandingExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Branding.ListBrandingAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `PublishBranding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishBrandingExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Branding.PublishBrandingAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new Branding());
    }
}
```

## `client.Connections`

### `GetConnection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetConnectionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Connections.GetConnectionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "conn_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `GetConnectionRevision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetConnectionRevisionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Connections.GetConnectionRevisionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "connrev_01KWH3B72K7M7F0N9WD3P2E4YN");
    }
}
```

### `ListConnectionRevisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListConnectionRevisionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Connections.ListConnectionRevisionsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "conn_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `PublishConnection`

`POST /projects/{project_id}/connections`

Publish a connection

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishConnectionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Connections.PublishConnectionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new PublishConnectionRequest { Connection = new Connection { Slug = "google", DisplayName = "example" } });
    }
}
```

### `QueryConnections`

`POST /projects/{project_id}/connections/query`

Query connections

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryConnectionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Connections.QueryConnectionsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new QueryConnectionsRequest());
    }
}
```

## `client.Delegations`

### `GetDelegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetDelegationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Delegations.GetDelegationAsync("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `QueryDelegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryDelegationsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Delegations.QueryDelegationsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new QueryDelegationsRequest());
    }
}
```

### `RevokeDelegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeDelegationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Delegations.RevokeDelegationAsync("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

## `client.Deployments`

### `CreateDeployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateDeploymentExample
{
    public static async Task CallAsync(Client client, CreateDeploymentRequest createDeploymentRequest)
    {
        await client.Deployments.CreateDeploymentAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createDeploymentRequest);
    }
}
```

### `GetDeployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetDeploymentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Deployments.GetDeploymentAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `ListDeploymentVariables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListDeploymentVariablesExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Deployments.ListDeploymentVariablesAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `ListDeployments`

`GET /projects/{project_id}/deployments`

List deployments

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListDeploymentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Deployments.ListDeploymentsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `RollbackDeployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RollbackDeploymentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Deployments.RollbackDeploymentAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

## `client.Events`

### `GetEvent`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetEventExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Events.GetEventAsync("evt_01HZYABCDEFGHJKMNPQRSTVWXY", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListEvents`

`GET /projects/{project_id}/events`

List events

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListEventsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Events.ListEventsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

## `client.FlowDefinitions`

### `GetFlowDefinition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetFlowDefinitionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.FlowDefinitions.GetFlowDefinitionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6");
    }
}
```

### `ListFlowDefinitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListFlowDefinitionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.FlowDefinitions.ListFlowDefinitionsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `PublishFlowDefinition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishFlowDefinitionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.FlowDefinitions.PublishFlowDefinitionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateFlowDefinitionRequest { FlowDefinition = new FlowDefinition { Name = "standard-login", UserSchema = "human-user", Purposes = new() { ["key"] = "example" }, Steps = [new FlowDefinitionStep { Name = "login" }] } });
    }
}
```

## `client.Flows`

### `CreateFlow`

`POST /projects/{project_id}/flows`

Start a flow

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateFlowExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Flows.CreateFlowAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateFlowRequest { Purpose = CreateFlowRequest.PurposeEnum.Login });
    }
}
```

### `GetFlowStep`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetFlowStepExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Flows.GetFlowStepAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7");
    }
}
```

### `SubmitFlowStep`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class SubmitFlowStepExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Flows.SubmitFlowStepAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", new FlowSubmitRequest { Action = "example" });
    }
}
```

## `client.Invitations`

### `AcceptInvitation`

`POST /platform/invitations/accept`

Accept an invitation

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class AcceptInvitationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Invitations.AcceptInvitationAsync(new InvitationTokenRequest { Token = "example" });
    }
}
```

### `CancelInvitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CancelInvitationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Invitations.CancelInvitationAsync("inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `CreateInvitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateInvitationExample
{
    public static async Task CallAsync(Client client, CreateInvitationRequest createInvitationRequest)
    {
        await client.Invitations.CreateInvitationAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createInvitationRequest);
    }
}
```

### `GetInvitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetInvitationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Invitations.GetInvitationAsync("inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListInvitations`

`GET /projects/{project_id}/invitations`

List invitations

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListInvitationsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Invitations.ListInvitationsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `LookupInvitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class LookupInvitationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Invitations.LookupInvitationAsync(new InvitationTokenRequest { Token = "example" });
    }
}
```

### `RejectInvitation`

`POST /platform/invitations/reject`

Reject an invitation

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RejectInvitationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Invitations.RejectInvitationAsync(new InvitationTokenRequest { Token = "example" });
    }
}
```

## `client.OAuthSettings`

### `GetOAuthSettings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetOAuthSettingsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.OAuthSettings.GetOAuthSettingsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM");
    }
}
```

## `client.Platform`

### `AddPlatformOrigin`

`POST /platform/origins`

Add an origin pattern on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class AddPlatformOriginExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.AddPlatformOriginAsync(new ProjectOrigin { Pattern = "example", Kind = ProjectOrigin.KindEnum.Primary });
    }
}
```

### `BuildPlatformRelease`

`POST /platform/releases/build`

Build a release from files on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class BuildPlatformReleaseExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.BuildPlatformReleaseAsync(new BuildReleaseRequest { Bundle = new ConfigurationBundle() });
    }
}
```

### `CreatePlatformAdmin`

`POST /platform/admins`

Make a user a platform admin

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformAdminExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.CreatePlatformAdminAsync(new CreatePlatformAdminRequest { UserId = "user_01JQ8B4M6V5H2T9X0K3N7R1C4D" });
    }
}
```

### `CreatePlatformAuthAttempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformAuthAttemptExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.CreatePlatformAuthAttemptAsync(new CreateAuthAttemptRequest());
    }
}
```

### `CreatePlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformAuthAttemptChallengeExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.CreatePlatformAuthAttemptChallengeAsync("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", new IssueChallengeRequest { Method = ChallengeMethod.Password });
    }
}
```

### `CreatePlatformAuthAttemptHandoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformAuthAttemptHandoffExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.CreatePlatformAuthAttemptHandoffAsync("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `CreatePlatformDeployment`

`POST /platform/deployments`

Create a deployment on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformDeploymentExample
{
    public static async Task CallAsync(Client client, CreateDeploymentRequest createDeploymentRequest)
    {
        await client.Platform.CreatePlatformDeploymentAsync(createDeploymentRequest);
    }
}
```

### `CreatePlatformFlow`

`POST /platform/flows`

Start a flow on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformFlowExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.CreatePlatformFlowAsync(new CreateFlowRequest { Purpose = CreateFlowRequest.PurposeEnum.Login });
    }
}
```

### `CreatePlatformRelease`

`POST /platform/releases`

Create a release on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformReleaseExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.CreatePlatformReleaseAsync(new CreateReleaseRequest { Pointers = [new CreateReleasePointer { Kind = ReleasePointerKind.Schema, RevisionId = "https://example.com/schemas/default-human-user.json" }] });
    }
}
```

### `DeletePlatformAdmin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeletePlatformAdminExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.DeletePlatformAdminAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `DeletePlatformVariable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeletePlatformVariableExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.DeletePlatformVariableAsync("GITHUB_CLIENT_ID");
    }
}
```

### `EvaluatePlatformPolicy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class EvaluatePlatformPolicyExample
{
    public static async Task CallAsync(Client client, EvaluatePolicyRequest evaluatePolicyRequest)
    {
        await client.Platform.EvaluatePlatformPolicyAsync(evaluatePolicyRequest);
    }
}
```

### `GetPlatform`

`GET /platform`

Get the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformAsync();
    }
}
```

### `GetPlatformApplication`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformApplicationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformApplicationAsync("app_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `GetPlatformApplicationRevision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformApplicationRevisionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformApplicationRevisionAsync("apprev_01KWH3B72K7M7F0N9WD3P2E4YN");
    }
}
```

### `GetPlatformAuthAttempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformAuthAttemptExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformAuthAttemptAsync("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `GetPlatformBranding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformBrandingExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformBrandingAsync("brnd_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetPlatformConnection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformConnectionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformConnectionAsync("conn_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `GetPlatformConnectionRevision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformConnectionRevisionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformConnectionRevisionAsync("connrev_01KWH3B72K7M7F0N9WD3P2E4YN");
    }
}
```

### `GetPlatformDelegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformDelegationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformDelegationAsync("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8");
    }
}
```

### `GetPlatformDeployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformDeploymentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformDeploymentAsync("dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `GetPlatformEvent`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformEventExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformEventAsync("evt_01HZYABCDEFGHJKMNPQRSTVWXY");
    }
}
```

### `GetPlatformFlowDefinition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformFlowDefinitionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformFlowDefinitionAsync("flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6");
    }
}
```

### `GetPlatformFlowStep`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformFlowStepExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformFlowStepAsync("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7");
    }
}
```

### `GetPlatformOAuthSettings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformOAuthSettingsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformOAuthSettingsAsync("oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM");
    }
}
```

### `GetPlatformPolicy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformPolicyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformPolicyAsync("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5");
    }
}
```

### `GetPlatformPolicyRevision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformPolicyRevisionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformPolicyRevisionAsync("polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6");
    }
}
```

### `GetPlatformRelease`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformReleaseExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformReleaseAsync("rel_01KX3RG8A7F0N9WD3P2E4YM5C1");
    }
}
```

### `GetPlatformSchema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformSchemaExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformSchemaAsync("sch_01KWHF2XY6RN7F0N9WD3P2E4YM");
    }
}
```

### `GetPlatformVariable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformVariableExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.GetPlatformVariableAsync("GITHUB_CLIENT_ID");
    }
}
```

### `ListPlatformAdmins`

`GET /platform/admins`

List the platform admins

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformAdminsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformAdminsAsync();
    }
}
```

### `ListPlatformBranding`

`GET /platform/branding`

List branding revisions on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformBrandingExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformBrandingAsync();
    }
}
```

### `ListPlatformConnectionRevisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformConnectionRevisionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformConnectionRevisionsAsync("conn_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `ListPlatformDeploymentVariables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformDeploymentVariablesExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformDeploymentVariablesAsync("dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `ListPlatformDeployments`

`GET /platform/deployments`

List deployments on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformDeploymentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformDeploymentsAsync();
    }
}
```

### `ListPlatformEvents`

`GET /platform/events`

List events on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformEventsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformEventsAsync();
    }
}
```

### `ListPlatformFlowDefinitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformFlowDefinitionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformFlowDefinitionsAsync();
    }
}
```

### `ListPlatformPolicies`

`GET /platform/policies`

List policies on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformPoliciesExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformPoliciesAsync();
    }
}
```

### `ListPlatformPolicyRevisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformPolicyRevisionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformPolicyRevisionsAsync("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5");
    }
}
```

### `ListPlatformPreviews`

`GET /platform/previews`

List a project's previews on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformPreviewsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformPreviewsAsync();
    }
}
```

### `ListPlatformReleases`

`GET /platform/releases`

List releases on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformReleasesExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformReleasesAsync();
    }
}
```

### `ListPlatformSchemas`

`GET /platform/schemas`

List schemas on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformSchemasExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformSchemasAsync();
    }
}
```

### `ListPlatformVariables`

`GET /platform/variables`

List a project's variables on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformVariablesExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.ListPlatformVariablesAsync();
    }
}
```

### `PublishPlatformApplication`

`POST /platform/applications`

Publish an application on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishPlatformApplicationExample
{
    public static async Task CallAsync(Client client, CreateApplicationRequest createApplicationRequest)
    {
        await client.Platform.PublishPlatformApplicationAsync(createApplicationRequest);
    }
}
```

### `PublishPlatformBranding`

`POST /platform/branding`

Publish a branding revision on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishPlatformBrandingExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.PublishPlatformBrandingAsync(new Branding());
    }
}
```

### `PublishPlatformConnection`

`POST /platform/connections`

Publish a connection on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishPlatformConnectionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.PublishPlatformConnectionAsync(new PublishConnectionRequest { Connection = new Connection { Slug = "google", DisplayName = "example" } });
    }
}
```

### `PublishPlatformFlowDefinition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishPlatformFlowDefinitionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.PublishPlatformFlowDefinitionAsync(new CreateFlowDefinitionRequest { FlowDefinition = new FlowDefinition { Name = "standard-login", UserSchema = "human-user", Purposes = new() { ["key"] = "example" }, Steps = [new FlowDefinitionStep { Name = "login" }] } });
    }
}
```

### `PublishPlatformPolicy`

`POST /platform/policies`

Publish a policy on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishPlatformPolicyExample
{
    public static async Task CallAsync(Client client, PublishPolicyRequest publishPolicyRequest)
    {
        await client.Platform.PublishPlatformPolicyAsync(publishPolicyRequest);
    }
}
```

### `PublishPlatformSchema`

`POST /platform/schemas`

Publish a schema on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishPlatformSchemaExample
{
    public static async Task CallAsync(Client client, PublishSchemaRequest publishSchemaRequest)
    {
        await client.Platform.PublishPlatformSchemaAsync(publishSchemaRequest);
    }
}
```

### `QueryPlatformApplications`

`POST /platform/applications/query`

Query applications on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryPlatformApplicationsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.QueryPlatformApplicationsAsync(new QueryApplicationsRequest());
    }
}
```

### `QueryPlatformConnections`

`POST /platform/connections/query`

Query connections on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryPlatformConnectionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.QueryPlatformConnectionsAsync(new QueryConnectionsRequest());
    }
}
```

### `QueryPlatformDelegations`

`POST /platform/delegations/query`

Query delegations on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryPlatformDelegationsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.QueryPlatformDelegationsAsync(new QueryDelegationsRequest());
    }
}
```

### `RemovePlatformOrigin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RemovePlatformOriginExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.RemovePlatformOriginAsync(new RemoveProjectOriginRequest { Pattern = "https://app.example.com" });
    }
}
```

### `RemovePlatformPreview`

`POST /platform/previews/remove`

Remove a preview on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RemovePlatformPreviewExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.RemovePlatformPreviewAsync(new RemovePreviewRequest { Origin = "https://app.acme.com" });
    }
}
```

### `RevokePlatformDelegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokePlatformDelegationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.RevokePlatformDelegationAsync("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8");
    }
}
```

### `RevokePlatformRelease`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokePlatformReleaseExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.RevokePlatformReleaseAsync("rel_01KX3RG8A7F0N9WD3P2E4YM5C1");
    }
}
```

### `RollbackPlatformDeployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RollbackPlatformDeploymentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.RollbackPlatformDeploymentAsync("dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `RotatePlatformApplicationClientSecret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RotatePlatformApplicationClientSecretExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.RotatePlatformApplicationClientSecretAsync("app_01KWH3B72K7M7F0N9WD3P2E4YM", new RotateClientSecretRequest { Client = "web", PreviousSecrets = RotateClientSecretRequest.PreviousSecretsEnum.KeepOneDay });
    }
}
```

### `SetPlatformVariables`

`PATCH /platform/variables`

Set a project's variables on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class SetPlatformVariablesExample
{
    public static async Task CallAsync(Client client, Dictionary<string, VariableInput> requestBody)
    {
        await client.Platform.SetPlatformVariablesAsync(requestBody);
    }
}
```

### `SubmitPlatformFlowStep`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class SubmitPlatformFlowStepExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.SubmitPlatformFlowStepAsync("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", new FlowSubmitRequest { Action = "example" });
    }
}
```

### `UpdatePlatform`

`PATCH /platform`

Update the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdatePlatformExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Platform.UpdatePlatformAsync(new PatchProjectRequest());
    }
}
```

### `VerifyPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class VerifyPlatformAuthAttemptChallengeExample
{
    public static async Task CallAsync(Client client, VerifyChallengeRequest verifyChallengeRequest)
    {
        await client.Platform.VerifyPlatformAuthAttemptChallengeAsync("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest);
    }
}
```

## `client.PlatformAccounts`

### `CompleteMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CompleteMyPlatformPasskeyRegistrationExample
{
    public static async Task CallAsync(Client client, CompleteMyPasskeyRegistrationRequest completeMyPasskeyRegistrationRequest)
    {
        await client.PlatformAccounts.CompleteMyPlatformPasskeyRegistrationAsync("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest);
    }
}
```

### `CompletePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CompletePlatformUserPasskeyRegistrationExample
{
    public static async Task CallAsync(Client client, FinishUserPasskeyRegistrationRequest finishUserPasskeyRegistrationRequest)
    {
        await client.PlatformAccounts.CompletePlatformUserPasskeyRegistrationAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest);
    }
}
```

### `CreateMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateMyPlatformPasskeyRegistrationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.CreateMyPlatformPasskeyRegistrationAsync(new CreateMyPasskeyRegistrationRequest { AuthAttemptId = "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C" }, options: new CreateMyPlatformPasskeyRegistrationOptions { Origin = new Uri("https://www.acme.com") });
    }
}
```

### `CreatePlatformSession`

`POST /platform/sessions`

Create an anonymous session on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformSessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.CreatePlatformSessionAsync(new CreateSessionRequest());
    }
}
```

### `CreatePlatformTeam`

`POST /platform/teams`

Create a team on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformTeamExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.CreatePlatformTeamAsync(new CreateTeamRequest { Name = "example" });
    }
}
```

### `CreatePlatformTeamMembership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformTeamMembershipExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.CreatePlatformTeamMembershipAsync("team_01KZZY8PX8K8ATNVDSMRCZY4N1", new CreateTeamMembershipRequest { UserId = "user_01KWH3B72K7M7F0N9WD3P2E4YM" });
    }
}
```

### `CreatePlatformUser`

`POST /platform/users`

Create a user on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformUserExample
{
    public static async Task CallAsync(Client client, CreateUserRequest createUserRequest)
    {
        await client.PlatformAccounts.CreatePlatformUserAsync(createUserRequest);
    }
}
```

### `CreatePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreatePlatformUserPasskeyRegistrationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.CreatePlatformUserPasskeyRegistrationAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM", new BeginUserPasskeyRegistrationRequest { RpId = "example.com", RpOrigins = [new Uri("https://example.com")] });
    }
}
```

### `DeactivatePlatformTeam`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeactivatePlatformTeamExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.DeactivatePlatformTeamAsync("team_01KZZY8PX8K8ATNVDSMRCZY4N1");
    }
}
```

### `DeleteMyPlatformIdentityLink`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteMyPlatformIdentityLinkExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.DeleteMyPlatformIdentityLinkAsync("connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD");
    }
}
```

### `DeleteMyPlatformPasskey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteMyPlatformPasskeyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.DeleteMyPlatformPasskeyAsync("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD");
    }
}
```

### `DeletePlatformTeamMembership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeletePlatformTeamMembershipExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.DeletePlatformTeamMembershipAsync("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `DeletePlatformTeamRole`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeletePlatformTeamRoleExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.DeletePlatformTeamRoleAsync("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `DeletePlatformUser`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeletePlatformUserExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.DeletePlatformUserAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `DeletePlatformUserPasskey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeletePlatformUserPasskeyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.DeletePlatformUserPasskeyAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM", "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD");
    }
}
```

### `ExchangePlatformHandoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ExchangePlatformHandoffExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ExchangePlatformHandoffAsync(new ExchangeRequest { HandoffToken = "handoff_abc123def456xyz" });
    }
}
```

### `GetMyPlatformPasswordState`

`GET /platform/users/me/password`

Get my password state on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMyPlatformPasswordStateExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetMyPlatformPasswordStateAsync();
    }
}
```

### `GetMyPlatformSession`

`GET /platform/sessions/me`

Get my session on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMyPlatformSessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetMyPlatformSessionAsync();
    }
}
```

### `GetMyPlatformSessionCsrfToken`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMyPlatformSessionCsrfTokenExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetMyPlatformSessionCsrfTokenAsync();
    }
}
```

### `GetMyPlatformUser`

`GET /platform/users/me`

Get my user information on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMyPlatformUserExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetMyPlatformUserAsync();
    }
}
```

### `GetMyPlatformUserSchema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMyPlatformUserSchemaExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetMyPlatformUserSchemaAsync();
    }
}
```

### `GetPlatformSession`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformSessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetPlatformSessionAsync("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `GetPlatformTeam`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformTeamExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetPlatformTeamAsync("team_01KZZY8PX8K8ATNVDSMRCZY4N1");
    }
}
```

### `GetPlatformTeamRole`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformTeamRoleExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetPlatformTeamRoleAsync("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `GetPlatformUser`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformUserExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetPlatformUserAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `GetPlatformUserPasswordState`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPlatformUserPasswordStateExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.GetPlatformUserPasswordStateAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `ListMyPlatformConsents`

`GET /platform/users/me/consents`

List my consents on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyPlatformConsentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ListMyPlatformConsentsAsync();
    }
}
```

### `ListMyPlatformIdentityLinks`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyPlatformIdentityLinksExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ListMyPlatformIdentityLinksAsync();
    }
}
```

### `ListMyPlatformPasskeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyPlatformPasskeysExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ListMyPlatformPasskeysAsync();
    }
}
```

### `ListMyPlatformSessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyPlatformSessionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ListMyPlatformSessionsAsync();
    }
}
```

### `ListMyPlatformTeams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyPlatformTeamsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ListMyPlatformTeamsAsync();
    }
}
```

### `ListPlatformUserIdentityLinks`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformUserIdentityLinksExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ListPlatformUserIdentityLinksAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `ListPlatformUserPasskeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformUserPasskeysExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ListPlatformUserPasskeysAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `ListPlatformUserTeams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPlatformUserTeamsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.ListPlatformUserTeamsAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `QueryPlatformSessions`

`POST /platform/sessions/query`

Query sessions on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryPlatformSessionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.QueryPlatformSessionsAsync(new QuerySessionsRequest());
    }
}
```

### `QueryPlatformTeams`

`POST /platform/teams/query`

Query teams on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryPlatformTeamsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.QueryPlatformTeamsAsync(new QueryTeamsRequest());
    }
}
```

### `QueryPlatformUsers`

`POST /platform/users/query`

Query users on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryPlatformUsersExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.QueryPlatformUsersAsync(new QueryUsersRequest());
    }
}
```

### `RevokeMyPlatformConsent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeMyPlatformConsentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.RevokeMyPlatformConsentAsync("consent_01JD3B7K2M9P4R6T8V0X2Z4C6E");
    }
}
```

### `RevokeMyPlatformConsents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeMyPlatformConsentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.RevokeMyPlatformConsentsAsync();
    }
}
```

### `RevokeMyPlatformSession`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeMyPlatformSessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.RevokeMyPlatformSessionAsync();
    }
}
```

### `RevokePlatformSession`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokePlatformSessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.RevokePlatformSessionAsync("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `RevokePlatformUserConsents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokePlatformUserConsentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.RevokePlatformUserConsentsAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `SetPlatformTeamRole`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class SetPlatformTeamRoleExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.SetPlatformTeamRoleAsync("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM", new SetTeamRoleRequest { Role = TeamRoleName.Admin });
    }
}
```

### `SetPlatformUserPassword`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class SetPlatformUserPasswordExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.SetPlatformUserPasswordAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM", new SetUserPasswordRequest { Password = "example" });
    }
}
```

### `UpdateMyPlatformPasskey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdateMyPlatformPasskeyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.UpdateMyPlatformPasskeyAsync("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", new UpdateMyPasskeyRequest { Name = "Work laptop" });
    }
}
```

### `UpdateMyPlatformUser`

`PATCH /platform/users/me`

Update my user information on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdateMyPlatformUserExample
{
    public static async Task CallAsync(Client client, PatchMyUserRequest patchMyUserRequest)
    {
        await client.PlatformAccounts.UpdateMyPlatformUserAsync(patchMyUserRequest);
    }
}
```

### `UpdatePlatformTeam`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdatePlatformTeamExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.UpdatePlatformTeamAsync("team_01KZZY8PX8K8ATNVDSMRCZY4N1", new UpdateTeamRequest());
    }
}
```

### `UpdatePlatformUser`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdatePlatformUserExample
{
    public static async Task CallAsync(Client client)
    {
        await client.PlatformAccounts.UpdatePlatformUserAsync("user_01KWH3B72K7M7F0N9WD3P2E4YM", new PatchUserRequest());
    }
}
```

## `client.Policies`

### `EvaluatePolicy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class EvaluatePolicyExample
{
    public static async Task CallAsync(Client client, EvaluatePolicyRequest evaluatePolicyRequest)
    {
        await client.Policies.EvaluatePolicyAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", evaluatePolicyRequest);
    }
}
```

### `GetPolicy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPolicyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Policies.GetPolicyAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5");
    }
}
```

### `GetPolicyRevision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetPolicyRevisionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Policies.GetPolicyRevisionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6");
    }
}
```

### `ListPolicies`

`GET /projects/{project_id}/policies`

List policies

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPoliciesExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Policies.ListPoliciesAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListPolicyRevisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListPolicyRevisionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Policies.ListPolicyRevisionsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5");
    }
}
```

### `PublishPolicy`

`POST /projects/{project_id}/policies`

Publish a policy

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishPolicyExample
{
    public static async Task CallAsync(Client client, PublishPolicyRequest publishPolicyRequest)
    {
        await client.Policies.PublishPolicyAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishPolicyRequest);
    }
}
```

## `client.Previews`

### `ListProjectPreviews`

`GET /projects/{project_id}/previews`

List a project's previews

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListProjectPreviewsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Previews.ListProjectPreviewsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `RemoveProjectPreview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RemoveProjectPreviewExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Previews.RemoveProjectPreviewAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new RemovePreviewRequest { Origin = "https://app.acme.com" });
    }
}
```

## `client.Projects`

### `AddProjectOrigin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class AddProjectOriginExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.AddProjectOriginAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new ProjectOrigin { Pattern = "example", Kind = ProjectOrigin.KindEnum.Primary });
    }
}
```

### `CompleteProjectClaim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CompleteProjectClaimExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.CompleteProjectClaimAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CompleteClaimRequest { ChallengeId = "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C" });
    }
}
```

### `CreateProject`

`POST /projects`

Create a project

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateProjectExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.CreateProjectAsync(new CreateProjectRequest { Name = "example" });
    }
}
```

### `CreateProjectClaim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateProjectClaimExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.CreateProjectClaimAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetProject`

`GET /projects/{project_id}`

Get a project by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetProjectExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.GetProjectAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetProjectClaimStatus`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetProjectClaimStatusExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.GetProjectClaimStatusAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", options: new GetProjectClaimStatusOptions { ChallengeId = "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C" });
    }
}
```

### `GetProjectClaimWindow`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetProjectClaimWindowExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.GetProjectClaimWindowAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", options: new GetProjectClaimWindowOptions { ChallengeId = "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C" });
    }
}
```

### `ListMyProjects`

`GET /platform/users/me/projects`

List the projects I can act on

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyProjectsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.ListMyProjectsAsync();
    }
}
```

### `ListProjectMembers`

`GET /projects/{project_id}/members`

List the members of a project

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListProjectMembersExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.ListProjectMembersAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `QueryProjects`

`POST /projects/query`

Query projects

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryProjectsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.QueryProjectsAsync(new QueryProjectsRequest());
    }
}
```

### `RemoveProjectOrigin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RemoveProjectOriginExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.RemoveProjectOriginAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new RemoveProjectOriginRequest { Pattern = "https://app.example.com" });
    }
}
```

### `UpdateProject`

`PATCH /projects/{project_id}`

Update a project

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdateProjectExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Projects.UpdateProjectAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new PatchProjectRequest());
    }
}
```

## `client.Releases`

### `BuildRelease`

`POST /projects/{project_id}/releases/build`

Build a release from files

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class BuildReleaseExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Releases.BuildReleaseAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new BuildReleaseRequest { Bundle = new ConfigurationBundle() });
    }
}
```

### `CreateRelease`

`POST /projects/{project_id}/releases`

Create a release

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateReleaseExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Releases.CreateReleaseAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateReleaseRequest { Pointers = [new CreateReleasePointer { Kind = ReleasePointerKind.Schema, RevisionId = "https://example.com/schemas/default-human-user.json" }] });
    }
}
```

### `GetRelease`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetReleaseExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Releases.GetReleaseAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "rel_01KX3RG8A7F0N9WD3P2E4YM5C1");
    }
}
```

### `ListReleases`

`GET /projects/{project_id}/releases`

List releases

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListReleasesExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Releases.ListReleasesAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `RevokeRelease`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeReleaseExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Releases.RevokeReleaseAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "rel_01KX3RG8A7F0N9WD3P2E4YM5C1");
    }
}
```

## `client.RoleAssignments`

### `CreateRoleAssignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateRoleAssignmentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.RoleAssignments.CreateRoleAssignmentAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateRoleAssignmentRequest { Role = CreateRoleAssignmentRequest.RoleEnum.Viewer });
    }
}
```

### `DeleteRoleAssignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteRoleAssignmentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.RoleAssignments.DeleteRoleAssignmentAsync("asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetRoleAssignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetRoleAssignmentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.RoleAssignments.GetRoleAssignmentAsync("asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `QueryRoleAssignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryRoleAssignmentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.RoleAssignments.QueryRoleAssignmentsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new QueryRoleAssignmentsRequest());
    }
}
```

## `client.Schemas`

### `GetSchema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetSchemaExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Schemas.GetSchemaAsync("sch_01KWHF2XY6RN7F0N9WD3P2E4YM", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListSchemas`

`GET /projects/{project_id}/schemas`

List schemas

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListSchemasExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Schemas.ListSchemasAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `PublishSchema`

`POST /projects/{project_id}/schemas`

Publish a schema

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class PublishSchemaExample
{
    public static async Task CallAsync(Client client, PublishSchemaRequest publishSchemaRequest)
    {
        await client.Schemas.PublishSchemaAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishSchemaRequest);
    }
}
```

## `client.Search`

### `Search`

`POST /platform/search`

Search resources

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class SearchExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Search.SearchAsync(new SearchRequest { Query = "ann@example.com", Types = [SearchResultType.User] });
    }
}
```

## `client.Sessions`

### `CreateSession`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateSessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Sessions.CreateSessionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateSessionRequest());
    }
}
```

### `ExchangeHandoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ExchangeHandoffExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Sessions.ExchangeHandoffAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new ExchangeRequest { HandoffToken = "handoff_abc123def456xyz" });
    }
}
```

### `GetMySession`

`GET /projects/{project_id}/sessions/me`

Get my session

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMySessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Sessions.GetMySessionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetMySessionCsrfToken`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMySessionCsrfTokenExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Sessions.GetMySessionCsrfTokenAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetSession`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetSessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Sessions.GetSessionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `QuerySessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QuerySessionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Sessions.QuerySessionsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new QuerySessionsRequest());
    }
}
```

### `RevokeMySession`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeMySessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Sessions.RevokeMySessionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `RevokeSession`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeSessionExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Sessions.RevokeSessionAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

## `client.SignIn`

### `CreateSignIn`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateSignInExample
{
    public static async Task CallAsync(Client client)
    {
        await client.SignIn.CreateSignInAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateSignInRequest { Origin = "https://shop.example.com" });
    }
}
```

### `CreateSignUp`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateSignUpExample
{
    public static async Task CallAsync(Client client)
    {
        await client.SignIn.CreateSignUpAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateSignUpRequest { Origin = "https://shop.example.com" });
    }
}
```

### `VerifySignIn`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class VerifySignInExample
{
    public static async Task CallAsync(Client client)
    {
        await client.SignIn.VerifySignInAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", new VerifySignInRequest { Origin = "https://shop.example.com" });
    }
}
```

## `client.System`

### `GetLive`

`GET /livez`

Check the server's liveness

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetLiveExample
{
    public static async Task CallAsync(Client client)
    {
        await client.System.GetLiveAsync();
    }
}
```

### `GetReady`

`GET /readyz`

Check the server's readiness

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetReadyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.System.GetReadyAsync();
    }
}
```

## `client.Teams`

### `CreateTeam`

`POST /projects/{project_id}/teams`

Create a team

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateTeamExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Teams.CreateTeamAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateTeamRequest { Name = "example" });
    }
}
```

### `CreateTeamMembership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateTeamMembershipExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Teams.CreateTeamMembershipAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", new CreateTeamMembershipRequest { UserId = "user_01KWH3B72K7M7F0N9WD3P2E4YM" });
    }
}
```

### `DeactivateTeam`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeactivateTeamExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Teams.DeactivateTeamAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1");
    }
}
```

### `DeleteTeamMembership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteTeamMembershipExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Teams.DeleteTeamMembershipAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `GetTeam`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetTeamExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Teams.GetTeamAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1");
    }
}
```

### `QueryTeams`

`POST /projects/{project_id}/teams/query`

Query teams

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryTeamsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Teams.QueryTeamsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new QueryTeamsRequest());
    }
}
```

### `UpdateTeam`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdateTeamExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Teams.UpdateTeamAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", new UpdateTeamRequest());
    }
}
```

## `client.Users`

### `CompleteMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CompleteMyPasskeyRegistrationExample
{
    public static async Task CallAsync(Client client, CompleteMyPasskeyRegistrationRequest completeMyPasskeyRegistrationRequest)
    {
        await client.Users.CompleteMyPasskeyRegistrationAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest);
    }
}
```

### `CompleteUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CompleteUserPasskeyRegistrationExample
{
    public static async Task CallAsync(Client client, FinishUserPasskeyRegistrationRequest finishUserPasskeyRegistrationRequest)
    {
        await client.Users.CompleteUserPasskeyRegistrationAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest);
    }
}
```

### `CreateMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateMyPasskeyRegistrationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.CreateMyPasskeyRegistrationAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new CreateMyPasskeyRegistrationRequest { AuthAttemptId = "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C" }, options: new CreateMyPasskeyRegistrationOptions { Origin = new Uri("https://www.acme.com") });
    }
}
```

### `CreateMyPersonalAccessToken`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateMyPersonalAccessTokenExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.CreateMyPersonalAccessTokenAsync(new CreatePersonalAccessTokenRequest { Name = "Deploy from CI", Scopes = ["example"], ExpiresAt = DateTimeOffset.Parse("2027-03-02T10:00Z", System.Globalization.CultureInfo.InvariantCulture) });
    }
}
```

### `CreateUser`

`POST /projects/{project_id}/users`

Create a user

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateUserExample
{
    public static async Task CallAsync(Client client, CreateUserRequest createUserRequest)
    {
        await client.Users.CreateUserAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createUserRequest);
    }
}
```

### `CreateUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class CreateUserPasskeyRegistrationExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.CreateUserPasskeyRegistrationAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", new BeginUserPasskeyRegistrationRequest { RpId = "example.com", RpOrigins = [new Uri("https://example.com")] });
    }
}
```

### `DeleteMyIdentityLink`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteMyIdentityLinkExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.DeleteMyIdentityLinkAsync("connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `DeleteMyPasskey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteMyPasskeyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.DeleteMyPasskeyAsync("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `DeleteUser`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteUserExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.DeleteUserAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `DeleteUserPasskey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteUserPasskeyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.DeleteUserPasskeyAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD");
    }
}
```

### `GetMyPasswordState`

`GET /projects/{project_id}/users/me/password`

Get my password state

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMyPasswordStateExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.GetMyPasswordStateAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetMyUser`

`GET /projects/{project_id}/users/me`

Get my user information

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMyUserExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.GetMyUserAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetMyUserSchema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetMyUserSchemaExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.GetMyUserSchemaAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `GetUser`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetUserExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.GetUserAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `GetUserPasswordState`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetUserPasswordStateExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.GetUserPasswordStateAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `ListMyConsents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyConsentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListMyConsentsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListMyIdentityLinks`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyIdentityLinksExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListMyIdentityLinksAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListMyPasskeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyPasskeysExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListMyPasskeysAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListMyPersonalAccessTokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyPersonalAccessTokensExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListMyPersonalAccessTokensAsync();
    }
}
```

### `ListMySessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMySessionsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListMySessionsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListMyTeams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListMyTeamsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListMyTeamsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `ListUserIdentityLinks`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListUserIdentityLinksExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListUserIdentityLinksAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `ListUserPasskeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListUserPasskeysExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListUserPasskeysAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `ListUserTeams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListUserTeamsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.ListUserTeamsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `QueryUsers`

`POST /projects/{project_id}/users/query`

Query users

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class QueryUsersExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.QueryUsersAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new QueryUsersRequest());
    }
}
```

### `RevokeMyConsent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeMyConsentExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.RevokeMyConsentAsync("consent_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `RevokeMyConsents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeMyConsentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.RevokeMyConsentsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `RevokeMyPersonalAccessToken`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeMyPersonalAccessTokenExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.RevokeMyPersonalAccessTokenAsync("tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E");
    }
}
```

### `RevokeUserConsents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class RevokeUserConsentsExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.RevokeUserConsentsAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `SetUserPassword`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class SetUserPasswordExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.SetUserPasswordAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", new SetUserPasswordRequest { Password = "example" });
    }
}
```

### `UpdateMyPasskey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdateMyPasskeyExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.UpdateMyPasskeyAsync("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new UpdateMyPasskeyRequest { Name = "Work laptop" });
    }
}
```

### `UpdateMyUser`

`PATCH /projects/{project_id}/users/me`

Update my user information

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdateMyUserExample
{
    public static async Task CallAsync(Client client, PatchMyUserRequest patchMyUserRequest)
    {
        await client.Users.UpdateMyUserAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", patchMyUserRequest);
    }
}
```

### `UpdateUser`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class UpdateUserExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Users.UpdateUserAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", new PatchUserRequest());
    }
}
```

## `client.Variables`

### `DeleteVariable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class DeleteVariableExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Variables.DeleteVariableAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "GITHUB_CLIENT_ID");
    }
}
```

### `GetVariable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class GetVariableExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Variables.GetVariableAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "GITHUB_CLIENT_ID");
    }
}
```

### `ListVariables`

`GET /projects/{project_id}/variables`

List a project's variables

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class ListVariablesExample
{
    public static async Task CallAsync(Client client)
    {
        await client.Variables.ListVariablesAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `SetVariables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```csharp file
using ZitadelClient;
using ZitadelClient.Api.Options;
using ZitadelClient.Models;

public static class SetVariablesExample
{
    public static async Task CallAsync(Client client, Dictionary<string, VariableInput> requestBody)
    {
        await client.Variables.SetVariablesAsync("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", requestBody);
    }
}
```
