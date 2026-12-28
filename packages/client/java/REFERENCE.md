# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.applications`

### `getApplication`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```java file
import com.zitadel.client.Client;

class GetApplicationExample {
    static void call(Client client) {
        client.applications.getApplication("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "app_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `getApplicationRevision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```java file
import com.zitadel.client.Client;

class GetApplicationRevisionExample {
    static void call(Client client) {
        client.applications.getApplicationRevision("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "apprev_01KWH3B72K7M7F0N9WD3P2E4YN");
    }
}
```

### `publishApplication`

`POST /projects/{project_id}/applications`

Publish an application

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateApplicationRequest;

class PublishApplicationExample {
    static void call(Client client, CreateApplicationRequest createApplicationRequest) {
        client.applications.publishApplication("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createApplicationRequest);
    }
}
```

### `queryApplications`

`POST /projects/{project_id}/applications/query`

Query applications

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryApplicationsRequest;

class QueryApplicationsExample {
    static void call(Client client) {
        client.applications.queryApplications("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryApplicationsRequest.builder().build());
    }
}
```

### `rotateApplicationClientSecret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.RotateClientSecretRequest;

class RotateApplicationClientSecretExample {
    static void call(Client client) {
        client.applications.rotateApplicationClientSecret("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "app_01KWH3B72K7M7F0N9WD3P2E4YM", RotateClientSecretRequest.builder().client("web").previousSecrets(RotateClientSecretRequest.PreviousSecretsEnum.KEEP_ONE_DAY).build());
    }
}
```

## `client.authenticationAttempts`

### `createAuthAttempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateAuthAttemptRequest;

class CreateAuthAttemptExample {
    static void call(Client client) {
        client.authenticationAttempts.createAuthAttempt("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateAuthAttemptRequest.builder().build());
    }
}
```

### `createAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.ChallengeMethod;
import com.zitadel.client.model.IssueChallengeRequest;

class CreateAuthAttemptChallengeExample {
    static void call(Client client) {
        client.authenticationAttempts.createAuthAttemptChallenge("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", IssueChallengeRequest.builder().method(ChallengeMethod.PASSWORD).build());
    }
}
```

### `createAuthAttemptHandoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```java file
import com.zitadel.client.Client;

class CreateAuthAttemptHandoffExample {
    static void call(Client client) {
        client.authenticationAttempts.createAuthAttemptHandoff("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `getAuthAttempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```java file
import com.zitadel.client.Client;

class GetAuthAttemptExample {
    static void call(Client client) {
        client.authenticationAttempts.getAuthAttempt("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `verifyAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.VerifyChallengeRequest;

class VerifyAuthAttemptChallengeExample {
    static void call(Client client, VerifyChallengeRequest verifyChallengeRequest) {
        client.authenticationAttempts.verifyAuthAttemptChallenge("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest);
    }
}
```

## `client.branding`

### `getBranding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```java file
import com.zitadel.client.Client;

class GetBrandingExample {
    static void call(Client client) {
        client.branding.getBranding("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listBranding`

`GET /projects/{project_id}/branding`

List branding revisions

```java file
import com.zitadel.client.Client;

class ListBrandingExample {
    static void call(Client client) {
        client.branding.listBranding("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `publishBranding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.Branding;

class PublishBrandingExample {
    static void call(Client client) {
        client.branding.publishBranding("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", Branding.builder().build());
    }
}
```

## `client.connections`

### `getConnection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```java file
import com.zitadel.client.Client;

class GetConnectionExample {
    static void call(Client client) {
        client.connections.getConnection("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "conn_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `getConnectionRevision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```java file
import com.zitadel.client.Client;

class GetConnectionRevisionExample {
    static void call(Client client) {
        client.connections.getConnectionRevision("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "connrev_01KWH3B72K7M7F0N9WD3P2E4YN");
    }
}
```

### `listConnectionRevisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```java file
import com.zitadel.client.Client;

class ListConnectionRevisionsExample {
    static void call(Client client) {
        client.connections.listConnectionRevisions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "conn_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `publishConnection`

`POST /projects/{project_id}/connections`

Publish a connection

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.Connection;
import com.zitadel.client.model.PublishConnectionRequest;

class PublishConnectionExample {
    static void call(Client client) {
        client.connections.publishConnection("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", PublishConnectionRequest.builder().connection(Connection.builder().slug("google").displayName("example").build()).build());
    }
}
```

### `queryConnections`

`POST /projects/{project_id}/connections/query`

Query connections

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryConnectionsRequest;

class QueryConnectionsExample {
    static void call(Client client) {
        client.connections.queryConnections("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryConnectionsRequest.builder().build());
    }
}
```

## `client.delegations`

### `getDelegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```java file
import com.zitadel.client.Client;

class GetDelegationExample {
    static void call(Client client) {
        client.delegations.getDelegation("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `queryDelegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryDelegationsRequest;

class QueryDelegationsExample {
    static void call(Client client) {
        client.delegations.queryDelegations("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryDelegationsRequest.builder().build());
    }
}
```

### `revokeDelegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```java file
import com.zitadel.client.Client;

class RevokeDelegationExample {
    static void call(Client client) {
        client.delegations.revokeDelegation("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

## `client.deployments`

### `createDeployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateDeploymentRequest;
import com.zitadel.client.model.DeploymentPrimaryTarget;
import com.zitadel.client.model.DeploymentTargetsRequest;

class CreateDeploymentExample {
    static void call(Client client) {
        client.deployments.createDeployment("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateDeploymentRequest.builder().targets(DeploymentTargetsRequest.ofDeploymentPrimaryTarget(DeploymentPrimaryTarget.PRIMARY)).build());
    }
}
```

### `getDeployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```java file
import com.zitadel.client.Client;

class GetDeploymentExample {
    static void call(Client client) {
        client.deployments.getDeployment("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `listDeploymentVariables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```java file
import com.zitadel.client.Client;

class ListDeploymentVariablesExample {
    static void call(Client client) {
        client.deployments.listDeploymentVariables("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `listDeployments`

`GET /projects/{project_id}/deployments`

List deployments

```java file
import com.zitadel.client.Client;

class ListDeploymentsExample {
    static void call(Client client) {
        client.deployments.listDeployments("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `rollbackDeployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```java file
import com.zitadel.client.Client;

class RollbackDeploymentExample {
    static void call(Client client) {
        client.deployments.rollbackDeployment("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

## `client.events`

### `getEvent`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```java file
import com.zitadel.client.Client;

class GetEventExample {
    static void call(Client client) {
        client.events.getEvent("evt_01HZYABCDEFGHJKMNPQRSTVWXY", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listEvents`

`GET /projects/{project_id}/events`

List events

```java file
import com.zitadel.client.Client;

class ListEventsExample {
    static void call(Client client) {
        client.events.listEvents("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

## `client.flowDefinitions`

### `getFlowDefinition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```java file
import com.zitadel.client.Client;

class GetFlowDefinitionExample {
    static void call(Client client) {
        client.flowDefinitions.getFlowDefinition("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6");
    }
}
```

### `listFlowDefinitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```java file
import com.zitadel.client.Client;

class ListFlowDefinitionsExample {
    static void call(Client client) {
        client.flowDefinitions.listFlowDefinitions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `publishFlowDefinition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateFlowDefinitionRequest;
import com.zitadel.client.model.FlowDefinition;
import com.zitadel.client.model.FlowDefinitionStep;
import java.util.List;
import java.util.Map;

class PublishFlowDefinitionExample {
    static void call(Client client) {
        client.flowDefinitions.publishFlowDefinition("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateFlowDefinitionRequest.builder().flowDefinition(FlowDefinition.builder().name("standard-login").userSchema("human-user").purposes(Map.ofEntries(Map.entry("key", "example"))).steps(List.of(FlowDefinitionStep.builder().name("login").build())).build()).build());
    }
}
```

## `client.flows`

### `createFlow`

`POST /projects/{project_id}/flows`

Start a flow

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateFlowRequest;

class CreateFlowExample {
    static void call(Client client) {
        client.flows.createFlow("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateFlowRequest.builder().purpose(CreateFlowRequest.PurposeEnum.LOGIN).build());
    }
}
```

### `getFlowStep`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```java file
import com.zitadel.client.Client;

class GetFlowStepExample {
    static void call(Client client) {
        client.flows.getFlowStep("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7");
    }
}
```

### `submitFlowStep`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.FlowSubmitRequest;

class SubmitFlowStepExample {
    static void call(Client client) {
        client.flows.submitFlowStep("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", FlowSubmitRequest.builder().action("example").build());
    }
}
```

## `client.invitations`

### `acceptInvitation`

`POST /platform/invitations/accept`

Accept an invitation

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.InvitationTokenRequest;

class AcceptInvitationExample {
    static void call(Client client) {
        client.invitations.acceptInvitation(InvitationTokenRequest.builder().token("example").build());
    }
}
```

### `cancelInvitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```java file
import com.zitadel.client.Client;

class CancelInvitationExample {
    static void call(Client client) {
        client.invitations.cancelInvitation("inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `createInvitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateInvitationProjectMemberRequest;
import com.zitadel.client.model.CreateInvitationRequest;
import com.zitadel.client.model.InvitationProjectMemberPayload;

class CreateInvitationExample {
    static void call(Client client) {
        client.invitations.createInvitation("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateInvitationRequest.ofCreateInvitationProjectMemberRequest(CreateInvitationProjectMemberRequest.builder().type(CreateInvitationProjectMemberRequest.TypeEnum.PROJECT_MEMBER).projectMember(InvitationProjectMemberPayload.builder().role(InvitationProjectMemberPayload.RoleEnum.VIEWER).build()).build()));
    }
}
```

### `getInvitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```java file
import com.zitadel.client.Client;

class GetInvitationExample {
    static void call(Client client) {
        client.invitations.getInvitation("inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listInvitations`

`GET /projects/{project_id}/invitations`

List invitations

```java file
import com.zitadel.client.Client;

class ListInvitationsExample {
    static void call(Client client) {
        client.invitations.listInvitations("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `lookupInvitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.InvitationTokenRequest;

class LookupInvitationExample {
    static void call(Client client) {
        client.invitations.lookupInvitation(InvitationTokenRequest.builder().token("example").build());
    }
}
```

### `rejectInvitation`

`POST /platform/invitations/reject`

Reject an invitation

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.InvitationTokenRequest;

class RejectInvitationExample {
    static void call(Client client) {
        client.invitations.rejectInvitation(InvitationTokenRequest.builder().token("example").build());
    }
}
```

## `client.oAuthSettings`

### `getOAuthSettings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```java file
import com.zitadel.client.Client;

class GetOAuthSettingsExample {
    static void call(Client client) {
        client.oAuthSettings.getOAuthSettings("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM");
    }
}
```

## `client.platform`

### `addPlatformOrigin`

`POST /platform/origins`

Add an origin pattern on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.ProjectOrigin;

class AddPlatformOriginExample {
    static void call(Client client) {
        client.platform.addPlatformOrigin(ProjectOrigin.builder().pattern("example").kind(ProjectOrigin.KindEnum.PRIMARY).build());
    }
}
```

### `buildPlatformRelease`

`POST /platform/releases/build`

Build a release from files on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.BuildReleaseRequest;
import com.zitadel.client.model.ConfigurationBundle;

class BuildPlatformReleaseExample {
    static void call(Client client) {
        client.platform.buildPlatformRelease(BuildReleaseRequest.builder().bundle(ConfigurationBundle.builder().build()).build());
    }
}
```

### `createPlatformAdmin`

`POST /platform/admins`

Make a user a platform admin

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreatePlatformAdminRequest;

class CreatePlatformAdminExample {
    static void call(Client client) {
        client.platform.createPlatformAdmin(CreatePlatformAdminRequest.builder().userId("user_01JQ8B4M6V5H2T9X0K3N7R1C4D").build());
    }
}
```

### `createPlatformAuthAttempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateAuthAttemptRequest;

class CreatePlatformAuthAttemptExample {
    static void call(Client client) {
        client.platform.createPlatformAuthAttempt(CreateAuthAttemptRequest.builder().build());
    }
}
```

### `createPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.ChallengeMethod;
import com.zitadel.client.model.IssueChallengeRequest;

class CreatePlatformAuthAttemptChallengeExample {
    static void call(Client client) {
        client.platform.createPlatformAuthAttemptChallenge("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", IssueChallengeRequest.builder().method(ChallengeMethod.PASSWORD).build());
    }
}
```

### `createPlatformAuthAttemptHandoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```java file
import com.zitadel.client.Client;

class CreatePlatformAuthAttemptHandoffExample {
    static void call(Client client) {
        client.platform.createPlatformAuthAttemptHandoff("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `createPlatformDeployment`

`POST /platform/deployments`

Create a deployment on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateDeploymentRequest;
import com.zitadel.client.model.DeploymentPrimaryTarget;
import com.zitadel.client.model.DeploymentTargetsRequest;

class CreatePlatformDeploymentExample {
    static void call(Client client) {
        client.platform.createPlatformDeployment(CreateDeploymentRequest.builder().targets(DeploymentTargetsRequest.ofDeploymentPrimaryTarget(DeploymentPrimaryTarget.PRIMARY)).build());
    }
}
```

### `createPlatformFlow`

`POST /platform/flows`

Start a flow on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateFlowRequest;

class CreatePlatformFlowExample {
    static void call(Client client) {
        client.platform.createPlatformFlow(CreateFlowRequest.builder().purpose(CreateFlowRequest.PurposeEnum.LOGIN).build());
    }
}
```

### `createPlatformRelease`

`POST /platform/releases`

Create a release on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateReleasePointer;
import com.zitadel.client.model.CreateReleaseRequest;
import com.zitadel.client.model.ReleasePointerKind;
import java.util.List;

class CreatePlatformReleaseExample {
    static void call(Client client) {
        client.platform.createPlatformRelease(CreateReleaseRequest.builder().pointers(List.of(CreateReleasePointer.builder().kind(ReleasePointerKind.SCHEMA).revisionId("https://example.com/schemas/default-human-user.json").build())).build());
    }
}
```

### `deletePlatformAdmin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```java file
import com.zitadel.client.Client;

class DeletePlatformAdminExample {
    static void call(Client client) {
        client.platform.deletePlatformAdmin("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `deletePlatformVariable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```java file
import com.zitadel.client.Client;

class DeletePlatformVariableExample {
    static void call(Client client) {
        client.platform.deletePlatformVariable("GITHUB_CLIENT_ID");
    }
}
```

### `evaluatePlatformPolicy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.ClientAdmissionPolicyName;
import com.zitadel.client.model.ClientAdmitConfig;
import com.zitadel.client.model.ClientAdmitEvaluateInput;
import com.zitadel.client.model.ClientAdmitEvaluateRequest;
import com.zitadel.client.model.EvaluatePolicyRequest;

class EvaluatePlatformPolicyExample {
    static void call(Client client) {
        client.platform.evaluatePlatformPolicy(EvaluatePolicyRequest.ofClientAdmitEvaluateRequest(ClientAdmitEvaluateRequest.builder().policy(ClientAdmissionPolicyName.CLIENT_ADMISSION).config(ClientAdmitConfig.builder().build()).input(ClientAdmitEvaluateInput.builder().clientId("example").build()).build()));
    }
}
```

### `getPlatform`

`GET /platform`

Get the platform

```java file
import com.zitadel.client.Client;

class GetPlatformExample {
    static void call(Client client) {
        client.platform.getPlatform();
    }
}
```

### `getPlatformApplication`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformApplicationExample {
    static void call(Client client) {
        client.platform.getPlatformApplication("app_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `getPlatformApplicationRevision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformApplicationRevisionExample {
    static void call(Client client) {
        client.platform.getPlatformApplicationRevision("apprev_01KWH3B72K7M7F0N9WD3P2E4YN");
    }
}
```

### `getPlatformAuthAttempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformAuthAttemptExample {
    static void call(Client client) {
        client.platform.getPlatformAuthAttempt("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `getPlatformBranding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformBrandingExample {
    static void call(Client client) {
        client.platform.getPlatformBranding("brnd_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getPlatformConnection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformConnectionExample {
    static void call(Client client) {
        client.platform.getPlatformConnection("conn_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `getPlatformConnectionRevision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformConnectionRevisionExample {
    static void call(Client client) {
        client.platform.getPlatformConnectionRevision("connrev_01KWH3B72K7M7F0N9WD3P2E4YN");
    }
}
```

### `getPlatformDelegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformDelegationExample {
    static void call(Client client) {
        client.platform.getPlatformDelegation("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8");
    }
}
```

### `getPlatformDeployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformDeploymentExample {
    static void call(Client client) {
        client.platform.getPlatformDeployment("dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `getPlatformEvent`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformEventExample {
    static void call(Client client) {
        client.platform.getPlatformEvent("evt_01HZYABCDEFGHJKMNPQRSTVWXY");
    }
}
```

### `getPlatformFlowDefinition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformFlowDefinitionExample {
    static void call(Client client) {
        client.platform.getPlatformFlowDefinition("flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6");
    }
}
```

### `getPlatformFlowStep`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformFlowStepExample {
    static void call(Client client) {
        client.platform.getPlatformFlowStep("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7");
    }
}
```

### `getPlatformOAuthSettings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformOAuthSettingsExample {
    static void call(Client client) {
        client.platform.getPlatformOAuthSettings("oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM");
    }
}
```

### `getPlatformPolicy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformPolicyExample {
    static void call(Client client) {
        client.platform.getPlatformPolicy("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5");
    }
}
```

### `getPlatformPolicyRevision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformPolicyRevisionExample {
    static void call(Client client) {
        client.platform.getPlatformPolicyRevision("polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6");
    }
}
```

### `getPlatformRelease`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformReleaseExample {
    static void call(Client client) {
        client.platform.getPlatformRelease("rel_01KX3RG8A7F0N9WD3P2E4YM5C1");
    }
}
```

### `getPlatformSchema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformSchemaExample {
    static void call(Client client) {
        client.platform.getPlatformSchema("sch_01KWHF2XY6RN7F0N9WD3P2E4YM");
    }
}
```

### `getPlatformVariable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformVariableExample {
    static void call(Client client) {
        client.platform.getPlatformVariable("GITHUB_CLIENT_ID");
    }
}
```

### `listPlatformAdmins`

`GET /platform/admins`

List the platform admins

```java file
import com.zitadel.client.Client;

class ListPlatformAdminsExample {
    static void call(Client client) {
        client.platform.listPlatformAdmins();
    }
}
```

### `listPlatformBranding`

`GET /platform/branding`

List branding revisions on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformBrandingExample {
    static void call(Client client) {
        client.platform.listPlatformBranding();
    }
}
```

### `listPlatformConnectionRevisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformConnectionRevisionsExample {
    static void call(Client client) {
        client.platform.listPlatformConnectionRevisions("conn_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `listPlatformDeploymentVariables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformDeploymentVariablesExample {
    static void call(Client client) {
        client.platform.listPlatformDeploymentVariables("dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `listPlatformDeployments`

`GET /platform/deployments`

List deployments on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformDeploymentsExample {
    static void call(Client client) {
        client.platform.listPlatformDeployments();
    }
}
```

### `listPlatformEvents`

`GET /platform/events`

List events on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformEventsExample {
    static void call(Client client) {
        client.platform.listPlatformEvents();
    }
}
```

### `listPlatformFlowDefinitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformFlowDefinitionsExample {
    static void call(Client client) {
        client.platform.listPlatformFlowDefinitions();
    }
}
```

### `listPlatformPolicies`

`GET /platform/policies`

List policies on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformPoliciesExample {
    static void call(Client client) {
        client.platform.listPlatformPolicies();
    }
}
```

### `listPlatformPolicyRevisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformPolicyRevisionsExample {
    static void call(Client client) {
        client.platform.listPlatformPolicyRevisions("pol_01KXA4F3Q8R7F0N9WD3P2E4YM5");
    }
}
```

### `listPlatformPreviews`

`GET /platform/previews`

List a project's previews on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformPreviewsExample {
    static void call(Client client) {
        client.platform.listPlatformPreviews();
    }
}
```

### `listPlatformReleases`

`GET /platform/releases`

List releases on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformReleasesExample {
    static void call(Client client) {
        client.platform.listPlatformReleases();
    }
}
```

### `listPlatformSchemas`

`GET /platform/schemas`

List schemas on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformSchemasExample {
    static void call(Client client) {
        client.platform.listPlatformSchemas();
    }
}
```

### `listPlatformVariables`

`GET /platform/variables`

List a project's variables on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformVariablesExample {
    static void call(Client client) {
        client.platform.listPlatformVariables();
    }
}
```

### `publishPlatformApplication`

`POST /platform/applications`

Publish an application on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateApplicationRequest;

class PublishPlatformApplicationExample {
    static void call(Client client, CreateApplicationRequest createApplicationRequest) {
        client.platform.publishPlatformApplication(createApplicationRequest);
    }
}
```

### `publishPlatformBranding`

`POST /platform/branding`

Publish a branding revision on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.Branding;

class PublishPlatformBrandingExample {
    static void call(Client client) {
        client.platform.publishPlatformBranding(Branding.builder().build());
    }
}
```

### `publishPlatformConnection`

`POST /platform/connections`

Publish a connection on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.Connection;
import com.zitadel.client.model.PublishConnectionRequest;

class PublishPlatformConnectionExample {
    static void call(Client client) {
        client.platform.publishPlatformConnection(PublishConnectionRequest.builder().connection(Connection.builder().slug("google").displayName("example").build()).build());
    }
}
```

### `publishPlatformFlowDefinition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateFlowDefinitionRequest;
import com.zitadel.client.model.FlowDefinition;
import com.zitadel.client.model.FlowDefinitionStep;
import java.util.List;
import java.util.Map;

class PublishPlatformFlowDefinitionExample {
    static void call(Client client) {
        client.platform.publishPlatformFlowDefinition(CreateFlowDefinitionRequest.builder().flowDefinition(FlowDefinition.builder().name("standard-login").userSchema("human-user").purposes(Map.ofEntries(Map.entry("key", "example"))).steps(List.of(FlowDefinitionStep.builder().name("login").build())).build()).build());
    }
}
```

### `publishPlatformPolicy`

`POST /platform/policies`

Publish a policy on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.AuthenticationConfig;
import com.zitadel.client.model.AuthenticationPolicyInput;
import com.zitadel.client.model.AuthenticationPolicyName;
import com.zitadel.client.model.PublishPolicyRequest;

class PublishPlatformPolicyExample {
    static void call(Client client) {
        client.platform.publishPlatformPolicy(PublishPolicyRequest.ofAuthenticationPolicyInput(AuthenticationPolicyInput.builder().policy(AuthenticationPolicyName.AUTHENTICATION).config(AuthenticationConfig.builder().build()).build()));
    }
}
```

### `publishPlatformSchema`

`POST /platform/schemas`

Publish a schema on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.PublishSchemaRequest;

class PublishPlatformSchemaExample {
    static void call(Client client, PublishSchemaRequest publishSchemaRequest) {
        client.platform.publishPlatformSchema(publishSchemaRequest);
    }
}
```

### `queryPlatformApplications`

`POST /platform/applications/query`

Query applications on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryApplicationsRequest;

class QueryPlatformApplicationsExample {
    static void call(Client client) {
        client.platform.queryPlatformApplications(QueryApplicationsRequest.builder().build());
    }
}
```

### `queryPlatformConnections`

`POST /platform/connections/query`

Query connections on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryConnectionsRequest;

class QueryPlatformConnectionsExample {
    static void call(Client client) {
        client.platform.queryPlatformConnections(QueryConnectionsRequest.builder().build());
    }
}
```

### `queryPlatformDelegations`

`POST /platform/delegations/query`

Query delegations on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryDelegationsRequest;

class QueryPlatformDelegationsExample {
    static void call(Client client) {
        client.platform.queryPlatformDelegations(QueryDelegationsRequest.builder().build());
    }
}
```

### `removePlatformOrigin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.RemoveProjectOriginRequest;

class RemovePlatformOriginExample {
    static void call(Client client) {
        client.platform.removePlatformOrigin(RemoveProjectOriginRequest.builder().pattern("https://app.example.com").build());
    }
}
```

### `removePlatformPreview`

`POST /platform/previews/remove`

Remove a preview on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.RemovePreviewRequest;

class RemovePlatformPreviewExample {
    static void call(Client client) {
        client.platform.removePlatformPreview(RemovePreviewRequest.builder().origin("https://app.acme.com").build());
    }
}
```

### `revokePlatformDelegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```java file
import com.zitadel.client.Client;

class RevokePlatformDelegationExample {
    static void call(Client client) {
        client.platform.revokePlatformDelegation("dlg_01KWH9D4R2V7F0N9WD3P2E4YM8");
    }
}
```

### `revokePlatformRelease`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```java file
import com.zitadel.client.Client;

class RevokePlatformReleaseExample {
    static void call(Client client) {
        client.platform.revokePlatformRelease("rel_01KX3RG8A7F0N9WD3P2E4YM5C1");
    }
}
```

### `rollbackPlatformDeployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```java file
import com.zitadel.client.Client;

class RollbackPlatformDeploymentExample {
    static void call(Client client) {
        client.platform.rollbackPlatformDeployment("dep_01KX4SB9C8E1F0N9WD3P2E4YM5");
    }
}
```

### `rotatePlatformApplicationClientSecret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.RotateClientSecretRequest;

class RotatePlatformApplicationClientSecretExample {
    static void call(Client client) {
        client.platform.rotatePlatformApplicationClientSecret("app_01KWH3B72K7M7F0N9WD3P2E4YM", RotateClientSecretRequest.builder().client("web").previousSecrets(RotateClientSecretRequest.PreviousSecretsEnum.KEEP_ONE_DAY).build());
    }
}
```

### `setPlatformVariables`

`PATCH /platform/variables`

Set a project's variables on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.VariableInput;
import java.util.Map;

class SetPlatformVariablesExample {
    static void call(Client client, Map<String, VariableInput> requestBody) {
        client.platform.setPlatformVariables(requestBody);
    }
}
```

### `submitPlatformFlowStep`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.FlowSubmitRequest;

class SubmitPlatformFlowStepExample {
    static void call(Client client) {
        client.platform.submitPlatformFlowStep("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", FlowSubmitRequest.builder().action("example").build());
    }
}
```

### `updatePlatform`

`PATCH /platform`

Update the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.PatchProjectRequest;

class UpdatePlatformExample {
    static void call(Client client) {
        client.platform.updatePlatform(PatchProjectRequest.builder().build());
    }
}
```

### `verifyPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.VerifyChallengeRequest;

class VerifyPlatformAuthAttemptChallengeExample {
    static void call(Client client, VerifyChallengeRequest verifyChallengeRequest) {
        client.platform.verifyPlatformAuthAttemptChallenge("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest);
    }
}
```

## `client.platformAccounts`

### `completeMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CompleteMyPasskeyRegistrationRequest;

class CompleteMyPlatformPasskeyRegistrationExample {
    static void call(Client client, CompleteMyPasskeyRegistrationRequest completeMyPasskeyRegistrationRequest) {
        client.platformAccounts.completeMyPlatformPasskeyRegistration("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest);
    }
}
```

### `completePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.FinishUserPasskeyRegistrationRequest;

class CompletePlatformUserPasskeyRegistrationExample {
    static void call(Client client, FinishUserPasskeyRegistrationRequest finishUserPasskeyRegistrationRequest) {
        client.platformAccounts.completePlatformUserPasskeyRegistration("user_01KWH3B72K7M7F0N9WD3P2E4YM", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest);
    }
}
```

### `createMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.api.options.CreateMyPlatformPasskeyRegistrationOptions;
import com.zitadel.client.model.CreateMyPasskeyRegistrationRequest;
import java.net.URI;

class CreateMyPlatformPasskeyRegistrationExample {
    static void call(Client client) {
        client.platformAccounts.createMyPlatformPasskeyRegistration(CreateMyPasskeyRegistrationRequest.builder().authAttemptId("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C").build(), new CreateMyPlatformPasskeyRegistrationOptions(URI.create("https://www.acme.com")));
    }
}
```

### `createPlatformSession`

`POST /platform/sessions`

Create an anonymous session on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateSessionRequest;

class CreatePlatformSessionExample {
    static void call(Client client) {
        client.platformAccounts.createPlatformSession(CreateSessionRequest.builder().build());
    }
}
```

### `createPlatformTeam`

`POST /platform/teams`

Create a team on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateTeamRequest;

class CreatePlatformTeamExample {
    static void call(Client client) {
        client.platformAccounts.createPlatformTeam(CreateTeamRequest.builder().name("example").build());
    }
}
```

### `createPlatformTeamMembership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateTeamMembershipRequest;

class CreatePlatformTeamMembershipExample {
    static void call(Client client) {
        client.platformAccounts.createPlatformTeamMembership("team_01KZZY8PX8K8ATNVDSMRCZY4N1", CreateTeamMembershipRequest.builder().userId("user_01KWH3B72K7M7F0N9WD3P2E4YM").build());
    }
}
```

### `createPlatformUser`

`POST /platform/users`

Create a user on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateUserRequest;

class CreatePlatformUserExample {
    static void call(Client client, CreateUserRequest createUserRequest) {
        client.platformAccounts.createPlatformUser(createUserRequest);
    }
}
```

### `createPlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.BeginUserPasskeyRegistrationRequest;
import java.net.URI;
import java.util.List;

class CreatePlatformUserPasskeyRegistrationExample {
    static void call(Client client) {
        client.platformAccounts.createPlatformUserPasskeyRegistration("user_01KWH3B72K7M7F0N9WD3P2E4YM", BeginUserPasskeyRegistrationRequest.builder().rpId("example.com").rpOrigins(List.of(URI.create("https://example.com"))).build());
    }
}
```

### `deactivatePlatformTeam`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```java file
import com.zitadel.client.Client;

class DeactivatePlatformTeamExample {
    static void call(Client client) {
        client.platformAccounts.deactivatePlatformTeam("team_01KZZY8PX8K8ATNVDSMRCZY4N1");
    }
}
```

### `deleteMyPlatformIdentityLink`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```java file
import com.zitadel.client.Client;

class DeleteMyPlatformIdentityLinkExample {
    static void call(Client client) {
        client.platformAccounts.deleteMyPlatformIdentityLink("connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD");
    }
}
```

### `deleteMyPlatformPasskey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```java file
import com.zitadel.client.Client;

class DeleteMyPlatformPasskeyExample {
    static void call(Client client) {
        client.platformAccounts.deleteMyPlatformPasskey("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD");
    }
}
```

### `deletePlatformTeamMembership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```java file
import com.zitadel.client.Client;

class DeletePlatformTeamMembershipExample {
    static void call(Client client) {
        client.platformAccounts.deletePlatformTeamMembership("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `deletePlatformTeamRole`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```java file
import com.zitadel.client.Client;

class DeletePlatformTeamRoleExample {
    static void call(Client client) {
        client.platformAccounts.deletePlatformTeamRole("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `deletePlatformUser`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```java file
import com.zitadel.client.Client;

class DeletePlatformUserExample {
    static void call(Client client) {
        client.platformAccounts.deletePlatformUser("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `deletePlatformUserPasskey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```java file
import com.zitadel.client.Client;

class DeletePlatformUserPasskeyExample {
    static void call(Client client) {
        client.platformAccounts.deletePlatformUserPasskey("user_01KWH3B72K7M7F0N9WD3P2E4YM", "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD");
    }
}
```

### `exchangePlatformHandoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.ExchangeRequest;

class ExchangePlatformHandoffExample {
    static void call(Client client) {
        client.platformAccounts.exchangePlatformHandoff(ExchangeRequest.builder().handoffToken("handoff_abc123def456xyz").build());
    }
}
```

### `getMyPlatformPasswordState`

`GET /platform/users/me/password`

Get my password state on the platform

```java file
import com.zitadel.client.Client;

class GetMyPlatformPasswordStateExample {
    static void call(Client client) {
        client.platformAccounts.getMyPlatformPasswordState();
    }
}
```

### `getMyPlatformSession`

`GET /platform/sessions/me`

Get my session on the platform

```java file
import com.zitadel.client.Client;

class GetMyPlatformSessionExample {
    static void call(Client client) {
        client.platformAccounts.getMyPlatformSession();
    }
}
```

### `getMyPlatformSessionCsrfToken`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```java file
import com.zitadel.client.Client;

class GetMyPlatformSessionCsrfTokenExample {
    static void call(Client client) {
        client.platformAccounts.getMyPlatformSessionCsrfToken();
    }
}
```

### `getMyPlatformUser`

`GET /platform/users/me`

Get my user information on the platform

```java file
import com.zitadel.client.Client;

class GetMyPlatformUserExample {
    static void call(Client client) {
        client.platformAccounts.getMyPlatformUser();
    }
}
```

### `getMyPlatformUserSchema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```java file
import com.zitadel.client.Client;

class GetMyPlatformUserSchemaExample {
    static void call(Client client) {
        client.platformAccounts.getMyPlatformUserSchema();
    }
}
```

### `getPlatformSession`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformSessionExample {
    static void call(Client client) {
        client.platformAccounts.getPlatformSession("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `getPlatformTeam`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformTeamExample {
    static void call(Client client) {
        client.platformAccounts.getPlatformTeam("team_01KZZY8PX8K8ATNVDSMRCZY4N1");
    }
}
```

### `getPlatformTeamRole`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformTeamRoleExample {
    static void call(Client client) {
        client.platformAccounts.getPlatformTeamRole("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `getPlatformUser`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformUserExample {
    static void call(Client client) {
        client.platformAccounts.getPlatformUser("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `getPlatformUserPasswordState`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```java file
import com.zitadel.client.Client;

class GetPlatformUserPasswordStateExample {
    static void call(Client client) {
        client.platformAccounts.getPlatformUserPasswordState("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `listMyPlatformConsents`

`GET /platform/users/me/consents`

List my consents on the platform

```java file
import com.zitadel.client.Client;

class ListMyPlatformConsentsExample {
    static void call(Client client) {
        client.platformAccounts.listMyPlatformConsents();
    }
}
```

### `listMyPlatformIdentityLinks`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```java file
import com.zitadel.client.Client;

class ListMyPlatformIdentityLinksExample {
    static void call(Client client) {
        client.platformAccounts.listMyPlatformIdentityLinks();
    }
}
```

### `listMyPlatformPasskeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```java file
import com.zitadel.client.Client;

class ListMyPlatformPasskeysExample {
    static void call(Client client) {
        client.platformAccounts.listMyPlatformPasskeys();
    }
}
```

### `listMyPlatformSessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```java file
import com.zitadel.client.Client;

class ListMyPlatformSessionsExample {
    static void call(Client client) {
        client.platformAccounts.listMyPlatformSessions();
    }
}
```

### `listMyPlatformTeams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```java file
import com.zitadel.client.Client;

class ListMyPlatformTeamsExample {
    static void call(Client client) {
        client.platformAccounts.listMyPlatformTeams();
    }
}
```

### `listPlatformUserIdentityLinks`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformUserIdentityLinksExample {
    static void call(Client client) {
        client.platformAccounts.listPlatformUserIdentityLinks("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `listPlatformUserPasskeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformUserPasskeysExample {
    static void call(Client client) {
        client.platformAccounts.listPlatformUserPasskeys("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `listPlatformUserTeams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```java file
import com.zitadel.client.Client;

class ListPlatformUserTeamsExample {
    static void call(Client client) {
        client.platformAccounts.listPlatformUserTeams("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `queryPlatformSessions`

`POST /platform/sessions/query`

Query sessions on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QuerySessionsRequest;

class QueryPlatformSessionsExample {
    static void call(Client client) {
        client.platformAccounts.queryPlatformSessions(QuerySessionsRequest.builder().build());
    }
}
```

### `queryPlatformTeams`

`POST /platform/teams/query`

Query teams on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryTeamsRequest;

class QueryPlatformTeamsExample {
    static void call(Client client) {
        client.platformAccounts.queryPlatformTeams(QueryTeamsRequest.builder().build());
    }
}
```

### `queryPlatformUsers`

`POST /platform/users/query`

Query users on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryUsersRequest;

class QueryPlatformUsersExample {
    static void call(Client client) {
        client.platformAccounts.queryPlatformUsers(QueryUsersRequest.builder().build());
    }
}
```

### `revokeMyPlatformConsent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```java file
import com.zitadel.client.Client;

class RevokeMyPlatformConsentExample {
    static void call(Client client) {
        client.platformAccounts.revokeMyPlatformConsent("consent_01JD3B7K2M9P4R6T8V0X2Z4C6E");
    }
}
```

### `revokeMyPlatformConsents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```java file
import com.zitadel.client.Client;

class RevokeMyPlatformConsentsExample {
    static void call(Client client) {
        client.platformAccounts.revokeMyPlatformConsents();
    }
}
```

### `revokeMyPlatformSession`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```java file
import com.zitadel.client.Client;

class RevokeMyPlatformSessionExample {
    static void call(Client client) {
        client.platformAccounts.revokeMyPlatformSession();
    }
}
```

### `revokePlatformSession`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```java file
import com.zitadel.client.Client;

class RevokePlatformSessionExample {
    static void call(Client client) {
        client.platformAccounts.revokePlatformSession("sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `revokePlatformUserConsents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```java file
import com.zitadel.client.Client;

class RevokePlatformUserConsentsExample {
    static void call(Client client) {
        client.platformAccounts.revokePlatformUserConsents("user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `setPlatformTeamRole`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.SetTeamRoleRequest;
import com.zitadel.client.model.TeamRoleName;

class SetPlatformTeamRoleExample {
    static void call(Client client) {
        client.platformAccounts.setPlatformTeamRole("team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM", SetTeamRoleRequest.builder().role(TeamRoleName.ADMIN).build());
    }
}
```

### `setPlatformUserPassword`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.SetUserPasswordRequest;

class SetPlatformUserPasswordExample {
    static void call(Client client) {
        client.platformAccounts.setPlatformUserPassword("user_01KWH3B72K7M7F0N9WD3P2E4YM", SetUserPasswordRequest.builder().password("example").build());
    }
}
```

### `updateMyPlatformPasskey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.UpdateMyPasskeyRequest;

class UpdateMyPlatformPasskeyExample {
    static void call(Client client) {
        client.platformAccounts.updateMyPlatformPasskey("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", UpdateMyPasskeyRequest.builder().name("Work laptop").build());
    }
}
```

### `updateMyPlatformUser`

`PATCH /platform/users/me`

Update my user information on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.PatchMyUserRequest;

class UpdateMyPlatformUserExample {
    static void call(Client client, PatchMyUserRequest patchMyUserRequest) {
        client.platformAccounts.updateMyPlatformUser(patchMyUserRequest);
    }
}
```

### `updatePlatformTeam`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.UpdateTeamRequest;

class UpdatePlatformTeamExample {
    static void call(Client client) {
        client.platformAccounts.updatePlatformTeam("team_01KZZY8PX8K8ATNVDSMRCZY4N1", UpdateTeamRequest.builder().build());
    }
}
```

### `updatePlatformUser`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.PatchUserRequest;

class UpdatePlatformUserExample {
    static void call(Client client) {
        client.platformAccounts.updatePlatformUser("user_01KWH3B72K7M7F0N9WD3P2E4YM", PatchUserRequest.builder().build());
    }
}
```

## `client.policies`

### `evaluatePolicy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.ClientAdmissionPolicyName;
import com.zitadel.client.model.ClientAdmitConfig;
import com.zitadel.client.model.ClientAdmitEvaluateInput;
import com.zitadel.client.model.ClientAdmitEvaluateRequest;
import com.zitadel.client.model.EvaluatePolicyRequest;

class EvaluatePolicyExample {
    static void call(Client client) {
        client.policies.evaluatePolicy("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", EvaluatePolicyRequest.ofClientAdmitEvaluateRequest(ClientAdmitEvaluateRequest.builder().policy(ClientAdmissionPolicyName.CLIENT_ADMISSION).config(ClientAdmitConfig.builder().build()).input(ClientAdmitEvaluateInput.builder().clientId("example").build()).build()));
    }
}
```

### `getPolicy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```java file
import com.zitadel.client.Client;

class GetPolicyExample {
    static void call(Client client) {
        client.policies.getPolicy("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5");
    }
}
```

### `getPolicyRevision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```java file
import com.zitadel.client.Client;

class GetPolicyRevisionExample {
    static void call(Client client) {
        client.policies.getPolicyRevision("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6");
    }
}
```

### `listPolicies`

`GET /projects/{project_id}/policies`

List policies

```java file
import com.zitadel.client.Client;

class ListPoliciesExample {
    static void call(Client client) {
        client.policies.listPolicies("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listPolicyRevisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```java file
import com.zitadel.client.Client;

class ListPolicyRevisionsExample {
    static void call(Client client) {
        client.policies.listPolicyRevisions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5");
    }
}
```

### `publishPolicy`

`POST /projects/{project_id}/policies`

Publish a policy

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.AuthenticationConfig;
import com.zitadel.client.model.AuthenticationPolicyInput;
import com.zitadel.client.model.AuthenticationPolicyName;
import com.zitadel.client.model.PublishPolicyRequest;

class PublishPolicyExample {
    static void call(Client client) {
        client.policies.publishPolicy("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", PublishPolicyRequest.ofAuthenticationPolicyInput(AuthenticationPolicyInput.builder().policy(AuthenticationPolicyName.AUTHENTICATION).config(AuthenticationConfig.builder().build()).build()));
    }
}
```

## `client.previews`

### `listProjectPreviews`

`GET /projects/{project_id}/previews`

List a project's previews

```java file
import com.zitadel.client.Client;

class ListProjectPreviewsExample {
    static void call(Client client) {
        client.previews.listProjectPreviews("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `removeProjectPreview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.RemovePreviewRequest;

class RemoveProjectPreviewExample {
    static void call(Client client) {
        client.previews.removeProjectPreview("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", RemovePreviewRequest.builder().origin("https://app.acme.com").build());
    }
}
```

## `client.projects`

### `addProjectOrigin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.ProjectOrigin;

class AddProjectOriginExample {
    static void call(Client client) {
        client.projects.addProjectOrigin("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", ProjectOrigin.builder().pattern("example").kind(ProjectOrigin.KindEnum.PRIMARY).build());
    }
}
```

### `completeProjectClaim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CompleteClaimRequest;

class CompleteProjectClaimExample {
    static void call(Client client) {
        client.projects.completeProjectClaim("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CompleteClaimRequest.builder().challengeId("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C").build());
    }
}
```

### `createProject`

`POST /projects`

Create a project

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateProjectRequest;

class CreateProjectExample {
    static void call(Client client) {
        client.projects.createProject(CreateProjectRequest.builder().name("example").build());
    }
}
```

### `createProjectClaim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```java file
import com.zitadel.client.Client;

class CreateProjectClaimExample {
    static void call(Client client) {
        client.projects.createProjectClaim("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getProject`

`GET /projects/{project_id}`

Get a project by ID

```java file
import com.zitadel.client.Client;

class GetProjectExample {
    static void call(Client client) {
        client.projects.getProject("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getProjectClaimStatus`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```java file
import com.zitadel.client.Client;
import com.zitadel.client.api.options.GetProjectClaimStatusOptions;

class GetProjectClaimStatusExample {
    static void call(Client client) {
        client.projects.getProjectClaimStatus("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new GetProjectClaimStatusOptions("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"));
    }
}
```

### `getProjectClaimWindow`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```java file
import com.zitadel.client.Client;
import com.zitadel.client.api.options.GetProjectClaimWindowOptions;

class GetProjectClaimWindowExample {
    static void call(Client client) {
        client.projects.getProjectClaimWindow("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", new GetProjectClaimWindowOptions("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"));
    }
}
```

### `listMyProjects`

`GET /platform/users/me/projects`

List the projects I can act on

```java file
import com.zitadel.client.Client;

class ListMyProjectsExample {
    static void call(Client client) {
        client.projects.listMyProjects();
    }
}
```

### `listProjectMembers`

`GET /projects/{project_id}/members`

List the members of a project

```java file
import com.zitadel.client.Client;

class ListProjectMembersExample {
    static void call(Client client) {
        client.projects.listProjectMembers("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `queryProjects`

`POST /projects/query`

Query projects

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryProjectsRequest;

class QueryProjectsExample {
    static void call(Client client) {
        client.projects.queryProjects(QueryProjectsRequest.builder().build());
    }
}
```

### `removeProjectOrigin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.RemoveProjectOriginRequest;

class RemoveProjectOriginExample {
    static void call(Client client) {
        client.projects.removeProjectOrigin("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", RemoveProjectOriginRequest.builder().pattern("https://app.example.com").build());
    }
}
```

### `updateProject`

`PATCH /projects/{project_id}`

Update a project

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.PatchProjectRequest;

class UpdateProjectExample {
    static void call(Client client) {
        client.projects.updateProject("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", PatchProjectRequest.builder().build());
    }
}
```

## `client.releases`

### `buildRelease`

`POST /projects/{project_id}/releases/build`

Build a release from files

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.BuildReleaseRequest;
import com.zitadel.client.model.ConfigurationBundle;

class BuildReleaseExample {
    static void call(Client client) {
        client.releases.buildRelease("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", BuildReleaseRequest.builder().bundle(ConfigurationBundle.builder().build()).build());
    }
}
```

### `createRelease`

`POST /projects/{project_id}/releases`

Create a release

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateReleasePointer;
import com.zitadel.client.model.CreateReleaseRequest;
import com.zitadel.client.model.ReleasePointerKind;
import java.util.List;

class CreateReleaseExample {
    static void call(Client client) {
        client.releases.createRelease("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateReleaseRequest.builder().pointers(List.of(CreateReleasePointer.builder().kind(ReleasePointerKind.SCHEMA).revisionId("https://example.com/schemas/default-human-user.json").build())).build());
    }
}
```

### `getRelease`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```java file
import com.zitadel.client.Client;

class GetReleaseExample {
    static void call(Client client) {
        client.releases.getRelease("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "rel_01KX3RG8A7F0N9WD3P2E4YM5C1");
    }
}
```

### `listReleases`

`GET /projects/{project_id}/releases`

List releases

```java file
import com.zitadel.client.Client;

class ListReleasesExample {
    static void call(Client client) {
        client.releases.listReleases("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `revokeRelease`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```java file
import com.zitadel.client.Client;

class RevokeReleaseExample {
    static void call(Client client) {
        client.releases.revokeRelease("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "rel_01KX3RG8A7F0N9WD3P2E4YM5C1");
    }
}
```

## `client.roleAssignments`

### `createRoleAssignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateRoleAssignmentRequest;

class CreateRoleAssignmentExample {
    static void call(Client client) {
        client.roleAssignments.createRoleAssignment("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateRoleAssignmentRequest.builder().role(CreateRoleAssignmentRequest.RoleEnum.VIEWER).build());
    }
}
```

### `deleteRoleAssignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```java file
import com.zitadel.client.Client;

class DeleteRoleAssignmentExample {
    static void call(Client client) {
        client.roleAssignments.deleteRoleAssignment("asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getRoleAssignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```java file
import com.zitadel.client.Client;

class GetRoleAssignmentExample {
    static void call(Client client) {
        client.roleAssignments.getRoleAssignment("asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `queryRoleAssignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryRoleAssignmentsRequest;

class QueryRoleAssignmentsExample {
    static void call(Client client) {
        client.roleAssignments.queryRoleAssignments("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryRoleAssignmentsRequest.builder().build());
    }
}
```

## `client.schemas`

### `getSchema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```java file
import com.zitadel.client.Client;

class GetSchemaExample {
    static void call(Client client) {
        client.schemas.getSchema("sch_01KWHF2XY6RN7F0N9WD3P2E4YM", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listSchemas`

`GET /projects/{project_id}/schemas`

List schemas

```java file
import com.zitadel.client.Client;

class ListSchemasExample {
    static void call(Client client) {
        client.schemas.listSchemas("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `publishSchema`

`POST /projects/{project_id}/schemas`

Publish a schema

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.PublishSchemaRequest;

class PublishSchemaExample {
    static void call(Client client, PublishSchemaRequest publishSchemaRequest) {
        client.schemas.publishSchema("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishSchemaRequest);
    }
}
```

## `client.search`

### `search`

`POST /platform/search`

Search resources

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.SearchRequest;
import com.zitadel.client.model.SearchResultType;
import java.util.Set;

class SearchExample {
    static void call(Client client) {
        client.search.search(SearchRequest.builder().query("ann@example.com").types(Set.of(SearchResultType.USER)).build());
    }
}
```

## `client.sessions`

### `createSession`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateSessionRequest;

class CreateSessionExample {
    static void call(Client client) {
        client.sessions.createSession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateSessionRequest.builder().build());
    }
}
```

### `exchangeHandoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.ExchangeRequest;

class ExchangeHandoffExample {
    static void call(Client client) {
        client.sessions.exchangeHandoff("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", ExchangeRequest.builder().handoffToken("handoff_abc123def456xyz").build());
    }
}
```

### `getMySession`

`GET /projects/{project_id}/sessions/me`

Get my session

```java file
import com.zitadel.client.Client;

class GetMySessionExample {
    static void call(Client client) {
        client.sessions.getMySession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getMySessionCsrfToken`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```java file
import com.zitadel.client.Client;

class GetMySessionCsrfTokenExample {
    static void call(Client client) {
        client.sessions.getMySessionCsrfToken("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getSession`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```java file
import com.zitadel.client.Client;

class GetSessionExample {
    static void call(Client client) {
        client.sessions.getSession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

### `querySessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QuerySessionsRequest;

class QuerySessionsExample {
    static void call(Client client) {
        client.sessions.querySessions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QuerySessionsRequest.builder().build());
    }
}
```

### `revokeMySession`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```java file
import com.zitadel.client.Client;

class RevokeMySessionExample {
    static void call(Client client) {
        client.sessions.revokeMySession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `revokeSession`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```java file
import com.zitadel.client.Client;

class RevokeSessionExample {
    static void call(Client client) {
        client.sessions.revokeSession("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C");
    }
}
```

## `client.signIn`

### `createSignIn`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateSignInRequest;

class CreateSignInExample {
    static void call(Client client) {
        client.signIn.createSignIn("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateSignInRequest.builder().origin("https://shop.example.com").build());
    }
}
```

### `createSignUp`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateSignUpRequest;

class CreateSignUpExample {
    static void call(Client client) {
        client.signIn.createSignUp("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateSignUpRequest.builder().origin("https://shop.example.com").build());
    }
}
```

### `verifySignIn`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.VerifySignInRequest;

class VerifySignInExample {
    static void call(Client client) {
        client.signIn.verifySignIn("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", VerifySignInRequest.builder().origin("https://shop.example.com").build());
    }
}
```

## `client.system`

### `getLive`

`GET /livez`

Check the server's liveness

```java file
import com.zitadel.client.Client;

class GetLiveExample {
    static void call(Client client) {
        client.system.getLive();
    }
}
```

### `getReady`

`GET /readyz`

Check the server's readiness

```java file
import com.zitadel.client.Client;

class GetReadyExample {
    static void call(Client client) {
        client.system.getReady();
    }
}
```

## `client.teams`

### `createTeam`

`POST /projects/{project_id}/teams`

Create a team

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateTeamRequest;

class CreateTeamExample {
    static void call(Client client) {
        client.teams.createTeam("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateTeamRequest.builder().name("example").build());
    }
}
```

### `createTeamMembership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateTeamMembershipRequest;

class CreateTeamMembershipExample {
    static void call(Client client) {
        client.teams.createTeamMembership("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", CreateTeamMembershipRequest.builder().userId("user_01KWH3B72K7M7F0N9WD3P2E4YM").build());
    }
}
```

### `deactivateTeam`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```java file
import com.zitadel.client.Client;

class DeactivateTeamExample {
    static void call(Client client) {
        client.teams.deactivateTeam("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1");
    }
}
```

### `deleteTeamMembership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```java file
import com.zitadel.client.Client;

class DeleteTeamMembershipExample {
    static void call(Client client) {
        client.teams.deleteTeamMembership("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `getTeam`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```java file
import com.zitadel.client.Client;

class GetTeamExample {
    static void call(Client client) {
        client.teams.getTeam("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1");
    }
}
```

### `queryTeams`

`POST /projects/{project_id}/teams/query`

Query teams

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryTeamsRequest;

class QueryTeamsExample {
    static void call(Client client) {
        client.teams.queryTeams("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryTeamsRequest.builder().build());
    }
}
```

### `updateTeam`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.UpdateTeamRequest;

class UpdateTeamExample {
    static void call(Client client) {
        client.teams.updateTeam("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", UpdateTeamRequest.builder().build());
    }
}
```

## `client.users`

### `completeMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CompleteMyPasskeyRegistrationRequest;

class CompleteMyPasskeyRegistrationExample {
    static void call(Client client, CompleteMyPasskeyRegistrationRequest completeMyPasskeyRegistrationRequest) {
        client.users.completeMyPasskeyRegistration("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest);
    }
}
```

### `completeUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.FinishUserPasskeyRegistrationRequest;

class CompleteUserPasskeyRegistrationExample {
    static void call(Client client, FinishUserPasskeyRegistrationRequest finishUserPasskeyRegistrationRequest) {
        client.users.completeUserPasskeyRegistration("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest);
    }
}
```

### `createMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```java file
import com.zitadel.client.Client;
import com.zitadel.client.api.options.CreateMyPasskeyRegistrationOptions;
import com.zitadel.client.model.CreateMyPasskeyRegistrationRequest;
import java.net.URI;

class CreateMyPasskeyRegistrationExample {
    static void call(Client client) {
        client.users.createMyPasskeyRegistration("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", CreateMyPasskeyRegistrationRequest.builder().authAttemptId("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C").build(), new CreateMyPasskeyRegistrationOptions(URI.create("https://www.acme.com")));
    }
}
```

### `createMyPersonalAccessToken`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreatePersonalAccessTokenRequest;
import java.time.OffsetDateTime;
import java.util.Set;

class CreateMyPersonalAccessTokenExample {
    static void call(Client client) {
        client.users.createMyPersonalAccessToken(CreatePersonalAccessTokenRequest.builder().name("Deploy from CI").scopes(Set.of("example")).expiresAt(OffsetDateTime.parse("2027-03-02T10:00Z")).build());
    }
}
```

### `createUser`

`POST /projects/{project_id}/users`

Create a user

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.CreateUserRequest;

class CreateUserExample {
    static void call(Client client, CreateUserRequest createUserRequest) {
        client.users.createUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createUserRequest);
    }
}
```

### `createUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.BeginUserPasskeyRegistrationRequest;
import java.net.URI;
import java.util.List;

class CreateUserPasskeyRegistrationExample {
    static void call(Client client) {
        client.users.createUserPasskeyRegistration("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", BeginUserPasskeyRegistrationRequest.builder().rpId("example.com").rpOrigins(List.of(URI.create("https://example.com"))).build());
    }
}
```

### `deleteMyIdentityLink`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```java file
import com.zitadel.client.Client;

class DeleteMyIdentityLinkExample {
    static void call(Client client) {
        client.users.deleteMyIdentityLink("connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `deleteMyPasskey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```java file
import com.zitadel.client.Client;

class DeleteMyPasskeyExample {
    static void call(Client client) {
        client.users.deleteMyPasskey("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `deleteUser`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```java file
import com.zitadel.client.Client;

class DeleteUserExample {
    static void call(Client client) {
        client.users.deleteUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `deleteUserPasskey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```java file
import com.zitadel.client.Client;

class DeleteUserPasskeyExample {
    static void call(Client client) {
        client.users.deleteUserPasskey("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD");
    }
}
```

### `getMyPasswordState`

`GET /projects/{project_id}/users/me/password`

Get my password state

```java file
import com.zitadel.client.Client;

class GetMyPasswordStateExample {
    static void call(Client client) {
        client.users.getMyPasswordState("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getMyUser`

`GET /projects/{project_id}/users/me`

Get my user information

```java file
import com.zitadel.client.Client;

class GetMyUserExample {
    static void call(Client client) {
        client.users.getMyUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getMyUserSchema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```java file
import com.zitadel.client.Client;

class GetMyUserSchemaExample {
    static void call(Client client) {
        client.users.getMyUserSchema("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `getUser`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```java file
import com.zitadel.client.Client;

class GetUserExample {
    static void call(Client client) {
        client.users.getUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `getUserPasswordState`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```java file
import com.zitadel.client.Client;

class GetUserPasswordStateExample {
    static void call(Client client) {
        client.users.getUserPasswordState("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `listMyConsents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```java file
import com.zitadel.client.Client;

class ListMyConsentsExample {
    static void call(Client client) {
        client.users.listMyConsents("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listMyIdentityLinks`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```java file
import com.zitadel.client.Client;

class ListMyIdentityLinksExample {
    static void call(Client client) {
        client.users.listMyIdentityLinks("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listMyPasskeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```java file
import com.zitadel.client.Client;

class ListMyPasskeysExample {
    static void call(Client client) {
        client.users.listMyPasskeys("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listMyPersonalAccessTokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```java file
import com.zitadel.client.Client;

class ListMyPersonalAccessTokensExample {
    static void call(Client client) {
        client.users.listMyPersonalAccessTokens();
    }
}
```

### `listMySessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```java file
import com.zitadel.client.Client;

class ListMySessionsExample {
    static void call(Client client) {
        client.users.listMySessions("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listMyTeams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```java file
import com.zitadel.client.Client;

class ListMyTeamsExample {
    static void call(Client client) {
        client.users.listMyTeams("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `listUserIdentityLinks`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```java file
import com.zitadel.client.Client;

class ListUserIdentityLinksExample {
    static void call(Client client) {
        client.users.listUserIdentityLinks("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `listUserPasskeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```java file
import com.zitadel.client.Client;

class ListUserPasskeysExample {
    static void call(Client client) {
        client.users.listUserPasskeys("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `listUserTeams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```java file
import com.zitadel.client.Client;

class ListUserTeamsExample {
    static void call(Client client) {
        client.users.listUserTeams("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `queryUsers`

`POST /projects/{project_id}/users/query`

Query users

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.QueryUsersRequest;

class QueryUsersExample {
    static void call(Client client) {
        client.users.queryUsers("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", QueryUsersRequest.builder().build());
    }
}
```

### `revokeMyConsent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```java file
import com.zitadel.client.Client;

class RevokeMyConsentExample {
    static void call(Client client) {
        client.users.revokeMyConsent("consent_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `revokeMyConsents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```java file
import com.zitadel.client.Client;

class RevokeMyConsentsExample {
    static void call(Client client) {
        client.users.revokeMyConsents("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `revokeMyPersonalAccessToken`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```java file
import com.zitadel.client.Client;

class RevokeMyPersonalAccessTokenExample {
    static void call(Client client) {
        client.users.revokeMyPersonalAccessToken("tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E");
    }
}
```

### `revokeUserConsents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```java file
import com.zitadel.client.Client;

class RevokeUserConsentsExample {
    static void call(Client client) {
        client.users.revokeUserConsents("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM");
    }
}
```

### `setUserPassword`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.SetUserPasswordRequest;

class SetUserPasswordExample {
    static void call(Client client) {
        client.users.setUserPassword("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", SetUserPasswordRequest.builder().password("example").build());
    }
}
```

### `updateMyPasskey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.UpdateMyPasskeyRequest;

class UpdateMyPasskeyExample {
    static void call(Client client) {
        client.users.updateMyPasskey("upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", UpdateMyPasskeyRequest.builder().name("Work laptop").build());
    }
}
```

### `updateMyUser`

`PATCH /projects/{project_id}/users/me`

Update my user information

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.PatchMyUserRequest;

class UpdateMyUserExample {
    static void call(Client client, PatchMyUserRequest patchMyUserRequest) {
        client.users.updateMyUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", patchMyUserRequest);
    }
}
```

### `updateUser`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.PatchUserRequest;

class UpdateUserExample {
    static void call(Client client) {
        client.users.updateUser("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", PatchUserRequest.builder().build());
    }
}
```

## `client.variables`

### `deleteVariable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```java file
import com.zitadel.client.Client;

class DeleteVariableExample {
    static void call(Client client) {
        client.variables.deleteVariable("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "GITHUB_CLIENT_ID");
    }
}
```

### `getVariable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```java file
import com.zitadel.client.Client;

class GetVariableExample {
    static void call(Client client) {
        client.variables.getVariable("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "GITHUB_CLIENT_ID");
    }
}
```

### `listVariables`

`GET /projects/{project_id}/variables`

List a project's variables

```java file
import com.zitadel.client.Client;

class ListVariablesExample {
    static void call(Client client) {
        client.variables.listVariables("proj_01KWH1P4MYS7F0N9WD3P2E4YM5");
    }
}
```

### `setVariables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```java file
import com.zitadel.client.Client;
import com.zitadel.client.model.VariableInput;
import java.util.Map;

class SetVariablesExample {
    static void call(Client client, Map<String, VariableInput> requestBody) {
        client.variables.setVariables("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", requestBody);
    }
}
```
