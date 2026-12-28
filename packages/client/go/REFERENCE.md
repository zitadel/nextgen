# Zitadel NextGen SDK - API reference

Every operation of the API, with an example that passes what the operation requires. Each example is a function that takes the client the [README](README.md) builds. A value no example can make up, such as a file, is an argument of that function. The optional parameters and the per-call settings of an operation are described in its documentation comment.

## `client.Applications`

### `GetApplication`

`GET /projects/{project_id}/applications/{application_id}`

Get an application by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Applications.GetApplication(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "app_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetApplicationRevision`

`GET /projects/{project_id}/applications/revisions/{revision_id}`

Get a revision of an application

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Applications.GetApplicationRevision(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "apprev_01KWH3B72K7M7F0N9WD3P2E4YN", nil)
	return err
}
```

### `PublishApplication`

`POST /projects/{project_id}/applications`

Publish an application

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, createApplicationRequest models.CreateApplicationRequest) error {
	_, err := client.Applications.PublishApplication(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createApplicationRequest, nil)
	return err
}
```

### `QueryApplications`

`POST /projects/{project_id}/applications/query`

Query applications

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Applications.QueryApplications(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.QueryApplicationsRequest{}, nil)
	return err
}
```

### `RotateApplicationClientSecret`

`POST /projects/{project_id}/applications/{application_id}/client_secret/rotate`

Rotate a client secret

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Applications.RotateApplicationClientSecret(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "app_01KWH3B72K7M7F0N9WD3P2E4YM", models.RotateClientSecretRequest{}.WithClient("web").WithPreviousSecrets(models.RotateClientSecretRequestPreviousSecretsEnumKeepOneDay), nil)
	return err
}
```

## `client.AuthenticationAttempts`

### `CreateAuthAttempt`

`POST /projects/{project_id}/auth_attempts`

Create an authentication attempt

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.AuthenticationAttempts.CreateAuthAttempt(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateAuthAttemptRequest{}, nil)
	return err
}
```

### `CreateAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.AuthenticationAttempts.CreateAuthAttemptChallenge(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", models.IssueChallengeRequest{}.WithMethod(models.ChallengeMethodPassword), nil)
	return err
}
```

### `CreateAuthAttemptHandoff`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.AuthenticationAttempts.CreateAuthAttemptHandoff(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", nil)
	return err
}
```

### `GetAuthAttempt`

`GET /projects/{project_id}/auth_attempts/{attempt_id}`

Get an authentication attempt by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.AuthenticationAttempts.GetAuthAttempt(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", nil)
	return err
}
```

### `VerifyAuthAttemptChallenge`

`POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, verifyChallengeRequest models.VerifyChallengeRequest) error {
	_, err := client.AuthenticationAttempts.VerifyAuthAttemptChallenge(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest, nil)
	return err
}
```

## `client.Branding`

### `GetBranding`

`GET /projects/{project_id}/branding/{branding_id}`

Get a branding revision by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Branding.GetBranding(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListBranding`

`GET /projects/{project_id}/branding`

List branding revisions

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Branding.ListBranding(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `PublishBranding`

`POST /projects/{project_id}/branding`

Publish a branding revision

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Branding.PublishBranding(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.Branding{}, nil)
	return err
}
```

## `client.Connections`

### `GetConnection`

`GET /projects/{project_id}/connections/{connection_id}`

Get a connection by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Connections.GetConnection(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "conn_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetConnectionRevision`

`GET /projects/{project_id}/connections/revisions/{revision_id}`

Get a revision of a connection

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Connections.GetConnectionRevision(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "connrev_01KWH3B72K7M7F0N9WD3P2E4YN", nil)
	return err
}
```

### `ListConnectionRevisions`

`GET /projects/{project_id}/connections/{connection_id}/revisions`

List the revisions of a connection

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Connections.ListConnectionRevisions(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "conn_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `PublishConnection`

`POST /projects/{project_id}/connections`

Publish a connection

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Connections.PublishConnection(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.PublishConnectionRequest{}.WithConnection(models.Connection{}.WithSlug("google").WithDisplayName("example")), nil)
	return err
}
```

### `QueryConnections`

`POST /projects/{project_id}/connections/query`

Query connections

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Connections.QueryConnections(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.QueryConnectionsRequest{}, nil)
	return err
}
```

## `client.Delegations`

### `GetDelegation`

`GET /projects/{project_id}/delegations/{delegation_id}`

Get a delegation by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Delegations.GetDelegation(ctx, "dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `QueryDelegations`

`POST /projects/{project_id}/delegations/query`

Query delegations

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Delegations.QueryDelegations(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.QueryDelegationsRequest{}, nil)
	return err
}
```

### `RevokeDelegation`

`POST /projects/{project_id}/delegations/{delegation_id}/revoke`

Revoke a delegation

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Delegations.RevokeDelegation(ctx, "dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

## `client.Deployments`

### `CreateDeployment`

`POST /projects/{project_id}/deployments`

Create a deployment

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, createDeploymentRequest models.CreateDeploymentRequest) error {
	_, err := client.Deployments.CreateDeployment(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createDeploymentRequest, nil)
	return err
}
```

### `GetDeployment`

`GET /projects/{project_id}/deployments/{deployment_id}`

Get a deployment by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Deployments.GetDeployment(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListDeploymentVariables`

`GET /projects/{project_id}/deployments/{deployment_id}/variables`

List a deployment's variables

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Deployments.ListDeploymentVariables(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListDeployments`

`GET /projects/{project_id}/deployments`

List deployments

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Deployments.ListDeployments(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `RollbackDeployment`

`POST /projects/{project_id}/deployments/{deployment_id}/rollback`

Roll back to a deployment

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Deployments.RollbackDeployment(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "dep_01KX4SB9C8E1F0N9WD3P2E4YM5", nil, nil)
	return err
}
```

## `client.Events`

### `GetEvent`

`GET /projects/{project_id}/events/{event_id}`

Get an event by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Events.GetEvent(ctx, "evt_01HZYABCDEFGHJKMNPQRSTVWXY", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListEvents`

`GET /projects/{project_id}/events`

List events

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Events.ListEvents(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

## `client.FlowDefinitions`

### `GetFlowDefinition`

`GET /projects/{project_id}/flow_definitions/{flow_definition_id}`

Get a flow definition by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.FlowDefinitions.GetFlowDefinition(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6", nil)
	return err
}
```

### `ListFlowDefinitions`

`GET /projects/{project_id}/flow_definitions`

List flow definitions

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.FlowDefinitions.ListFlowDefinitions(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `PublishFlowDefinition`

`POST /projects/{project_id}/flow_definitions`

Publish a flow definition

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.FlowDefinitions.PublishFlowDefinition(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateFlowDefinitionRequest{}.WithFlowDefinition(models.FlowDefinition{}.WithName("standard-login").WithUserSchema("human-user").WithPurposes(map[string]string{"key": "example"}).WithSteps([]models.FlowDefinitionStep{models.FlowDefinitionStep{}.WithName("login")})), nil)
	return err
}
```

## `client.Flows`

### `CreateFlow`

`POST /projects/{project_id}/flows`

Start a flow

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Flows.CreateFlow(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateFlowRequest{}.WithPurpose(models.CreateFlowRequestPurposeEnumLogin), nil)
	return err
}
```

### `GetFlowStep`

`GET /projects/{project_id}/flows/{flow_id}`

Get the current step of a flow

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Flows.GetFlowStep(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7")
	return err
}
```

### `SubmitFlowStep`

`POST /projects/{project_id}/flows/{flow_id}/submit`

Submit a flow step

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Flows.SubmitFlowStep(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", models.FlowSubmitRequest{}.WithAction("example"), nil)
	return err
}
```

## `client.Invitations`

### `AcceptInvitation`

`POST /platform/invitations/accept`

Accept an invitation

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Invitations.AcceptInvitation(ctx, models.InvitationTokenRequest{}.WithToken("example"), nil)
	return err
}
```

### `CancelInvitation`

`DELETE /projects/{project_id}/invitations/{invitation_id}`

Cancel an invitation

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Invitations.CancelInvitation(ctx, "inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `CreateInvitation`

`POST /projects/{project_id}/invitations`

Create an invitation

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, createInvitationRequest models.CreateInvitationRequest) error {
	_, err := client.Invitations.CreateInvitation(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createInvitationRequest, nil)
	return err
}
```

### `GetInvitation`

`GET /projects/{project_id}/invitations/{invitation_id}`

Get an invitation

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Invitations.GetInvitation(ctx, "inv_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListInvitations`

`GET /projects/{project_id}/invitations`

List invitations

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Invitations.ListInvitations(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `LookupInvitation`

`POST /platform/invitations/lookup`

Look up an invitation by token

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Invitations.LookupInvitation(ctx, models.InvitationTokenRequest{}.WithToken("example"), nil)
	return err
}
```

### `RejectInvitation`

`POST /platform/invitations/reject`

Reject an invitation

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Invitations.RejectInvitation(ctx, models.InvitationTokenRequest{}.WithToken("example"), nil)
	return err
}
```

## `client.OAuthSettings`

### `GetOAuthSettings`

`GET /projects/{project_id}/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.OAuthSettings.GetOAuthSettings(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM", nil)
	return err
}
```

## `client.Platform`

### `AddPlatformOrigin`

`POST /platform/origins`

Add an origin pattern on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.AddPlatformOrigin(ctx, models.ProjectOrigin{}.WithPattern("example").WithKind(models.ProjectOriginKindEnumPrimary), nil)
	return err
}
```

### `BuildPlatformRelease`

`POST /platform/releases/build`

Build a release from files on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.BuildPlatformRelease(ctx, models.BuildReleaseRequest{}.WithBundle(models.ConfigurationBundle{}), nil)
	return err
}
```

### `CreatePlatformAdmin`

`POST /platform/admins`

Make a user a platform admin

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.CreatePlatformAdmin(ctx, models.CreatePlatformAdminRequest{}.WithUserId("user_01JQ8B4M6V5H2T9X0K3N7R1C4D"), nil)
	return err
}
```

### `CreatePlatformAuthAttempt`

`POST /platform/auth_attempts`

Create an authentication attempt on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.CreatePlatformAuthAttempt(ctx, models.CreateAuthAttemptRequest{}, nil)
	return err
}
```

### `CreatePlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges`

Issue a factor challenge on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.CreatePlatformAuthAttemptChallenge(ctx, "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", models.IssueChallengeRequest{}.WithMethod(models.ChallengeMethodPassword), nil)
	return err
}
```

### `CreatePlatformAuthAttemptHandoff`

`POST /platform/auth_attempts/{attempt_id}/handoff`

Complete an authentication attempt and create a handoff token on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.CreatePlatformAuthAttemptHandoff(ctx, "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", nil)
	return err
}
```

### `CreatePlatformDeployment`

`POST /platform/deployments`

Create a deployment on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, createDeploymentRequest models.CreateDeploymentRequest) error {
	_, err := client.Platform.CreatePlatformDeployment(ctx, createDeploymentRequest, nil)
	return err
}
```

### `CreatePlatformFlow`

`POST /platform/flows`

Start a flow on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.CreatePlatformFlow(ctx, models.CreateFlowRequest{}.WithPurpose(models.CreateFlowRequestPurposeEnumLogin), nil)
	return err
}
```

### `CreatePlatformRelease`

`POST /platform/releases`

Create a release on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.CreatePlatformRelease(ctx, models.CreateReleaseRequest{}.WithPointers([]models.CreateReleasePointer{models.CreateReleasePointer{}.WithKind(models.ReleasePointerKindSchema).WithRevisionId("https://example.com/schemas/default-human-user.json")}), nil)
	return err
}
```

### `DeletePlatformAdmin`

`DELETE /platform/admins/{user_id}`

End a user's platform admin

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Platform.DeletePlatformAdmin(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `DeletePlatformVariable`

`DELETE /platform/variables/{variable_name}`

Delete a variable by name on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Platform.DeletePlatformVariable(ctx, "GITHUB_CLIENT_ID", nil)
	return err
}
```

### `EvaluatePlatformPolicy`

`POST /platform/policies/evaluate`

Evaluate a policy on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, evaluatePolicyRequest models.EvaluatePolicyRequest) error {
	_, err := client.Platform.EvaluatePlatformPolicy(ctx, evaluatePolicyRequest, nil)
	return err
}
```

### `GetPlatform`

`GET /platform`

Get the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatform(ctx, nil)
	return err
}
```

### `GetPlatformApplication`

`GET /platform/applications/{application_id}`

Get an application by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformApplication(ctx, "app_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetPlatformApplicationRevision`

`GET /platform/applications/revisions/{revision_id}`

Get a revision of an application on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformApplicationRevision(ctx, "apprev_01KWH3B72K7M7F0N9WD3P2E4YN", nil)
	return err
}
```

### `GetPlatformAuthAttempt`

`GET /platform/auth_attempts/{attempt_id}`

Get an authentication attempt by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformAuthAttempt(ctx, "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", nil)
	return err
}
```

### `GetPlatformBranding`

`GET /platform/branding/{branding_id}`

Get a branding revision by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformBranding(ctx, "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetPlatformConnection`

`GET /platform/connections/{connection_id}`

Get a connection by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformConnection(ctx, "conn_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetPlatformConnectionRevision`

`GET /platform/connections/revisions/{revision_id}`

Get a revision of a connection on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformConnectionRevision(ctx, "connrev_01KWH3B72K7M7F0N9WD3P2E4YN", nil)
	return err
}
```

### `GetPlatformDelegation`

`GET /platform/delegations/{delegation_id}`

Get a delegation by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformDelegation(ctx, "dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", nil)
	return err
}
```

### `GetPlatformDeployment`

`GET /platform/deployments/{deployment_id}`

Get a deployment by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformDeployment(ctx, "dep_01KX4SB9C8E1F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetPlatformEvent`

`GET /platform/events/{event_id}`

Get an event by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformEvent(ctx, "evt_01HZYABCDEFGHJKMNPQRSTVWXY", nil)
	return err
}
```

### `GetPlatformFlowDefinition`

`GET /platform/flow_definitions/{flow_definition_id}`

Get a flow definition by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformFlowDefinition(ctx, "flowdef_01KWH8Q5NZT7F0N9WD3P2E4YM6", nil)
	return err
}
```

### `GetPlatformFlowStep`

`GET /platform/flows/{flow_id}`

Get the current step of a flow on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformFlowStep(ctx, "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7")
	return err
}
```

### `GetPlatformOAuthSettings`

`GET /platform/oauth_settings/{oauth_settings_id}`

Get an OAuth settings revision by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformOAuthSettings(ctx, "oauthset_01KWHG3M5QZ27F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetPlatformPolicy`

`GET /platform/policies/{policy_id}`

Get a policy by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformPolicy(ctx, "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetPlatformPolicyRevision`

`GET /platform/policies/revisions/{revision_id}`

Get a policy revision by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformPolicyRevision(ctx, "polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6", nil)
	return err
}
```

### `GetPlatformRelease`

`GET /platform/releases/{release_id}`

Get a release by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformRelease(ctx, "rel_01KX3RG8A7F0N9WD3P2E4YM5C1", nil)
	return err
}
```

### `GetPlatformSchema`

`GET /platform/schemas/{schema_id}`

Get a schema by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformSchema(ctx, "sch_01KWHF2XY6RN7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetPlatformVariable`

`GET /platform/variables/{variable_name}`

Get a variable by name on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.GetPlatformVariable(ctx, "GITHUB_CLIENT_ID", nil)
	return err
}
```

### `ListPlatformAdmins`

`GET /platform/admins`

List the platform admins

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformAdmins(ctx, nil)
	return err
}
```

### `ListPlatformBranding`

`GET /platform/branding`

List branding revisions on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformBranding(ctx, nil)
	return err
}
```

### `ListPlatformConnectionRevisions`

`GET /platform/connections/{connection_id}/revisions`

List the revisions of a connection on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformConnectionRevisions(ctx, "conn_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `ListPlatformDeploymentVariables`

`GET /platform/deployments/{deployment_id}/variables`

List a deployment's variables on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformDeploymentVariables(ctx, "dep_01KX4SB9C8E1F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListPlatformDeployments`

`GET /platform/deployments`

List deployments on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformDeployments(ctx, nil)
	return err
}
```

### `ListPlatformEvents`

`GET /platform/events`

List events on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformEvents(ctx, nil)
	return err
}
```

### `ListPlatformFlowDefinitions`

`GET /platform/flow_definitions`

List flow definitions on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformFlowDefinitions(ctx, nil)
	return err
}
```

### `ListPlatformPolicies`

`GET /platform/policies`

List policies on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformPolicies(ctx, nil)
	return err
}
```

### `ListPlatformPolicyRevisions`

`GET /platform/policies/{policy_id}/revisions`

List the revisions of a policy on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformPolicyRevisions(ctx, "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListPlatformPreviews`

`GET /platform/previews`

List a project's previews on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformPreviews(ctx, nil)
	return err
}
```

### `ListPlatformReleases`

`GET /platform/releases`

List releases on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformReleases(ctx, nil)
	return err
}
```

### `ListPlatformSchemas`

`GET /platform/schemas`

List schemas on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformSchemas(ctx, nil)
	return err
}
```

### `ListPlatformVariables`

`GET /platform/variables`

List a project's variables on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.ListPlatformVariables(ctx, nil)
	return err
}
```

### `PublishPlatformApplication`

`POST /platform/applications`

Publish an application on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, createApplicationRequest models.CreateApplicationRequest) error {
	_, err := client.Platform.PublishPlatformApplication(ctx, createApplicationRequest, nil)
	return err
}
```

### `PublishPlatformBranding`

`POST /platform/branding`

Publish a branding revision on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.PublishPlatformBranding(ctx, models.Branding{}, nil)
	return err
}
```

### `PublishPlatformConnection`

`POST /platform/connections`

Publish a connection on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.PublishPlatformConnection(ctx, models.PublishConnectionRequest{}.WithConnection(models.Connection{}.WithSlug("google").WithDisplayName("example")), nil)
	return err
}
```

### `PublishPlatformFlowDefinition`

`POST /platform/flow_definitions`

Publish a flow definition on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.PublishPlatformFlowDefinition(ctx, models.CreateFlowDefinitionRequest{}.WithFlowDefinition(models.FlowDefinition{}.WithName("standard-login").WithUserSchema("human-user").WithPurposes(map[string]string{"key": "example"}).WithSteps([]models.FlowDefinitionStep{models.FlowDefinitionStep{}.WithName("login")})), nil)
	return err
}
```

### `PublishPlatformPolicy`

`POST /platform/policies`

Publish a policy on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, publishPolicyRequest models.PublishPolicyRequest) error {
	_, err := client.Platform.PublishPlatformPolicy(ctx, publishPolicyRequest, nil)
	return err
}
```

### `PublishPlatformSchema`

`POST /platform/schemas`

Publish a schema on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, publishSchemaRequest models.PublishSchemaRequest) error {
	_, err := client.Platform.PublishPlatformSchema(ctx, publishSchemaRequest, nil)
	return err
}
```

### `QueryPlatformApplications`

`POST /platform/applications/query`

Query applications on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.QueryPlatformApplications(ctx, models.QueryApplicationsRequest{}, nil)
	return err
}
```

### `QueryPlatformConnections`

`POST /platform/connections/query`

Query connections on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.QueryPlatformConnections(ctx, models.QueryConnectionsRequest{}, nil)
	return err
}
```

### `QueryPlatformDelegations`

`POST /platform/delegations/query`

Query delegations on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.QueryPlatformDelegations(ctx, models.QueryDelegationsRequest{}, nil)
	return err
}
```

### `RemovePlatformOrigin`

`POST /platform/origins/remove`

Remove an origin pattern on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Platform.RemovePlatformOrigin(ctx, models.RemoveProjectOriginRequest{}.WithPattern("https://app.example.com"), nil)
	return err
}
```

### `RemovePlatformPreview`

`POST /platform/previews/remove`

Remove a preview on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Platform.RemovePlatformPreview(ctx, models.RemovePreviewRequest{}.WithOrigin("https://app.acme.com"), nil)
	return err
}
```

### `RevokePlatformDelegation`

`POST /platform/delegations/{delegation_id}/revoke`

Revoke a delegation on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.RevokePlatformDelegation(ctx, "dlg_01KWH9D4R2V7F0N9WD3P2E4YM8", nil)
	return err
}
```

### `RevokePlatformRelease`

`POST /platform/releases/{release_id}/revoke`

Revoke a release on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.RevokePlatformRelease(ctx, "rel_01KX3RG8A7F0N9WD3P2E4YM5C1", nil)
	return err
}
```

### `RollbackPlatformDeployment`

`POST /platform/deployments/{deployment_id}/rollback`

Roll back to a deployment on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.RollbackPlatformDeployment(ctx, "dep_01KX4SB9C8E1F0N9WD3P2E4YM5", nil, nil)
	return err
}
```

### `RotatePlatformApplicationClientSecret`

`POST /platform/applications/{application_id}/client_secret/rotate`

Rotate a client secret on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.RotatePlatformApplicationClientSecret(ctx, "app_01KWH3B72K7M7F0N9WD3P2E4YM", models.RotateClientSecretRequest{}.WithClient("web").WithPreviousSecrets(models.RotateClientSecretRequestPreviousSecretsEnumKeepOneDay), nil)
	return err
}
```

### `SetPlatformVariables`

`PATCH /platform/variables`

Set a project's variables on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, requestBodyParam map[string]models.VariableInput) error {
	_, err := client.Platform.SetPlatformVariables(ctx, requestBodyParam, nil)
	return err
}
```

### `SubmitPlatformFlowStep`

`POST /platform/flows/{flow_id}/submit`

Submit a flow step on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.SubmitPlatformFlowStep(ctx, "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", models.FlowSubmitRequest{}.WithAction("example"), nil)
	return err
}
```

### `UpdatePlatform`

`PATCH /platform`

Update the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Platform.UpdatePlatform(ctx, models.PatchProjectRequest{}, nil)
	return err
}
```

### `VerifyPlatformAuthAttemptChallenge`

`POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify`

Verify a challenge proof on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, verifyChallengeRequest models.VerifyChallengeRequest) error {
	_, err := client.Platform.VerifyPlatformAuthAttemptChallenge(ctx, "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", verifyChallengeRequest, nil)
	return err
}
```

## `client.PlatformAccounts`

### `CompleteMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, completeMyPasskeyRegistrationRequest models.CompleteMyPasskeyRegistrationRequest) error {
	_, err := client.PlatformAccounts.CompleteMyPlatformPasskeyRegistration(ctx, "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest, nil)
	return err
}
```

### `CompletePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, finishUserPasskeyRegistrationRequest models.FinishUserPasskeyRegistrationRequest) error {
	_, err := client.PlatformAccounts.CompletePlatformUserPasskeyRegistration(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest, nil)
	return err
}
```

### `CreateMyPlatformPasskeyRegistration`

`POST /platform/users/me/passkeys/registrations`

Begin adding a passkey to my account on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
	"zitadelclient/pkg/options"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.CreateMyPlatformPasskeyRegistration(ctx, models.CreateMyPasskeyRegistrationRequest{}.WithAuthAttemptId("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), &options.CreateMyPlatformPasskeyRegistrationOptions{Origin: "https://www.acme.com"})
	return err
}
```

### `CreatePlatformSession`

`POST /platform/sessions`

Create an anonymous session on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.CreatePlatformSession(ctx, models.CreateSessionRequest{}, nil)
	return err
}
```

### `CreatePlatformTeam`

`POST /platform/teams`

Create a team on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.CreatePlatformTeam(ctx, models.CreateTeamRequest{}.WithName("example"), nil)
	return err
}
```

### `CreatePlatformTeamMembership`

`POST /platform/teams/{team_id}/memberships`

Create a team membership on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.CreatePlatformTeamMembership(ctx, "team_01KZZY8PX8K8ATNVDSMRCZY4N1", models.CreateTeamMembershipRequest{}.WithUserId("user_01KWH3B72K7M7F0N9WD3P2E4YM"), nil)
	return err
}
```

### `CreatePlatformUser`

`POST /platform/users`

Create a user on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, createUserRequest models.CreateUserRequest) error {
	_, err := client.PlatformAccounts.CreatePlatformUser(ctx, createUserRequest, nil)
	return err
}
```

### `CreatePlatformUserPasskeyRegistration`

`POST /platform/users/{user_id}/passkeys/registrations`

Begin a passkey registration on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.CreatePlatformUserPasskeyRegistration(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", models.BeginUserPasskeyRegistrationRequest{}.WithRpId("example.com").WithRpOrigins([]string{"https://example.com"}), nil)
	return err
}
```

### `DeactivatePlatformTeam`

`DELETE /platform/teams/{team_id}`

Deactivate a team on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.DeactivatePlatformTeam(ctx, "team_01KZZY8PX8K8ATNVDSMRCZY4N1", nil)
	return err
}
```

### `DeleteMyPlatformIdentityLink`

`DELETE /platform/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.DeleteMyPlatformIdentityLink(ctx, "connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD", nil)
	return err
}
```

### `DeleteMyPlatformPasskey`

`DELETE /platform/users/me/passkeys/{passkey_id}`

Remove one of my passkeys on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.DeleteMyPlatformPasskey(ctx, "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", nil)
	return err
}
```

### `DeletePlatformTeamMembership`

`DELETE /platform/teams/{team_id}/memberships/{user_id}`

Delete a team membership on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.DeletePlatformTeamMembership(ctx, "team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `DeletePlatformTeamRole`

`DELETE /platform/teams/{team_id}/memberships/{user_id}/role`

Delete a team member's role on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.DeletePlatformTeamRole(ctx, "team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `DeletePlatformUser`

`DELETE /platform/users/{user_id}`

Delete a user by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.DeletePlatformUser(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `DeletePlatformUserPasskey`

`DELETE /platform/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.DeletePlatformUserPasskey(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", nil)
	return err
}
```

### `ExchangePlatformHandoff`

`POST /platform/sessions/exchange`

Exchange a handoff token for a session on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ExchangePlatformHandoff(ctx, models.ExchangeRequest{}.WithHandoffToken("handoff_abc123def456xyz"), nil)
	return err
}
```

### `GetMyPlatformPasswordState`

`GET /platform/users/me/password`

Get my password state on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetMyPlatformPasswordState(ctx, nil)
	return err
}
```

### `GetMyPlatformSession`

`GET /platform/sessions/me`

Get my session on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetMyPlatformSession(ctx, nil)
	return err
}
```

### `GetMyPlatformSessionCsrfToken`

`GET /platform/sessions/me/csrf`

Get my session's CSRF token on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetMyPlatformSessionCsrfToken(ctx, nil)
	return err
}
```

### `GetMyPlatformUser`

`GET /platform/users/me`

Get my user information on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetMyPlatformUser(ctx, nil)
	return err
}
```

### `GetMyPlatformUserSchema`

`GET /platform/users/me/schema`

Get my user schema on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetMyPlatformUserSchema(ctx, nil)
	return err
}
```

### `GetPlatformSession`

`GET /platform/sessions/{session_id}`

Get a session by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetPlatformSession(ctx, "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", nil)
	return err
}
```

### `GetPlatformTeam`

`GET /platform/teams/{team_id}`

Get a team by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetPlatformTeam(ctx, "team_01KZZY8PX8K8ATNVDSMRCZY4N1", nil)
	return err
}
```

### `GetPlatformTeamRole`

`GET /platform/teams/{team_id}/memberships/{user_id}/role`

Get a team member's role on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetPlatformTeamRole(ctx, "team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetPlatformUser`

`GET /platform/users/{user_id}`

Get a user by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetPlatformUser(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetPlatformUserPasswordState`

`GET /platform/users/{user_id}/password`

Get a user's password state on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.GetPlatformUserPasswordState(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `ListMyPlatformConsents`

`GET /platform/users/me/consents`

List my consents on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ListMyPlatformConsents(ctx, nil)
	return err
}
```

### `ListMyPlatformIdentityLinks`

`GET /platform/users/me/identity_links`

List the provider accounts linked to me on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ListMyPlatformIdentityLinks(ctx, nil)
	return err
}
```

### `ListMyPlatformPasskeys`

`GET /platform/users/me/passkeys`

List my passkeys on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ListMyPlatformPasskeys(ctx, nil)
	return err
}
```

### `ListMyPlatformSessions`

`GET /platform/users/me/sessions`

List my sessions on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ListMyPlatformSessions(ctx, nil)
	return err
}
```

### `ListMyPlatformTeams`

`GET /platform/users/me/teams`

List the teams I belong to on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ListMyPlatformTeams(ctx, nil)
	return err
}
```

### `ListPlatformUserIdentityLinks`

`GET /platform/users/{user_id}/identity_links`

List the provider accounts linked to a user on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ListPlatformUserIdentityLinks(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `ListPlatformUserPasskeys`

`GET /platform/users/{user_id}/passkeys`

List a user's passkeys on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ListPlatformUserPasskeys(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `ListPlatformUserTeams`

`GET /platform/users/{user_id}/teams`

List the teams a user belongs to on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.ListPlatformUserTeams(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `QueryPlatformSessions`

`POST /platform/sessions/query`

Query sessions on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.QueryPlatformSessions(ctx, models.QuerySessionsRequest{}, nil)
	return err
}
```

### `QueryPlatformTeams`

`POST /platform/teams/query`

Query teams on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.QueryPlatformTeams(ctx, models.QueryTeamsRequest{}, nil)
	return err
}
```

### `QueryPlatformUsers`

`POST /platform/users/query`

Query users on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.QueryPlatformUsers(ctx, models.QueryUsersRequest{}, nil)
	return err
}
```

### `RevokeMyPlatformConsent`

`DELETE /platform/users/me/consents/{consent_id}`

Revoke my consent on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.RevokeMyPlatformConsent(ctx, "consent_01JD3B7K2M9P4R6T8V0X2Z4C6E", nil)
	return err
}
```

### `RevokeMyPlatformConsents`

`DELETE /platform/users/me/consents`

Revoke all my consents on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.RevokeMyPlatformConsents(ctx, nil)
	return err
}
```

### `RevokeMyPlatformSession`

`DELETE /platform/sessions/me`

Revoke my session on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.RevokeMyPlatformSession(ctx, nil)
	return err
}
```

### `RevokePlatformSession`

`DELETE /platform/sessions/{session_id}`

Revoke a session on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.RevokePlatformSession(ctx, "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", nil)
	return err
}
```

### `RevokePlatformUserConsents`

`DELETE /platform/users/{user_id}/consents`

Revoke all of a user's consents on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.RevokePlatformUserConsents(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `SetPlatformTeamRole`

`PUT /platform/teams/{team_id}/memberships/{user_id}/role`

Set a team member's role on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.SetPlatformTeamRole(ctx, "team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM", models.SetTeamRoleRequest{}.WithRole(models.TeamRoleNameAdmin), nil)
	return err
}
```

### `SetPlatformUserPassword`

`PUT /platform/users/{user_id}/password`

Set a user's password on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.PlatformAccounts.SetPlatformUserPassword(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", models.SetUserPasswordRequest{}.WithPassword("example"), nil)
	return err
}
```

### `UpdateMyPlatformPasskey`

`PATCH /platform/users/me/passkeys/{passkey_id}`

Rename one of my passkeys on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.UpdateMyPlatformPasskey(ctx, "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", models.UpdateMyPasskeyRequest{}.WithName("Work laptop"), nil)
	return err
}
```

### `UpdateMyPlatformUser`

`PATCH /platform/users/me`

Update my user information on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, patchMyUserRequest models.PatchMyUserRequest) error {
	_, err := client.PlatformAccounts.UpdateMyPlatformUser(ctx, patchMyUserRequest, nil)
	return err
}
```

### `UpdatePlatformTeam`

`PATCH /platform/teams/{team_id}`

Update a team on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.UpdatePlatformTeam(ctx, "team_01KZZY8PX8K8ATNVDSMRCZY4N1", models.UpdateTeamRequest{}, nil)
	return err
}
```

### `UpdatePlatformUser`

`PATCH /platform/users/{user_id}`

Update a user by ID on the platform

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.PlatformAccounts.UpdatePlatformUser(ctx, "user_01KWH3B72K7M7F0N9WD3P2E4YM", models.PatchUserRequest{}, nil)
	return err
}
```

## `client.Policies`

### `EvaluatePolicy`

`POST /projects/{project_id}/policies/evaluate`

Evaluate a policy

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, evaluatePolicyRequest models.EvaluatePolicyRequest) error {
	_, err := client.Policies.EvaluatePolicy(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", evaluatePolicyRequest, nil)
	return err
}
```

### `GetPolicy`

`GET /projects/{project_id}/policies/{policy_id}`

Get a policy by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Policies.GetPolicy(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetPolicyRevision`

`GET /projects/{project_id}/policies/revisions/{revision_id}`

Get a policy revision by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Policies.GetPolicyRevision(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "polrev_01KXA4F3Q8R7F0N9WD3P2E4YM6", nil)
	return err
}
```

### `ListPolicies`

`GET /projects/{project_id}/policies`

List policies

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Policies.ListPolicies(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListPolicyRevisions`

`GET /projects/{project_id}/policies/{policy_id}/revisions`

List the revisions of a policy

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Policies.ListPolicyRevisions(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "pol_01KXA4F3Q8R7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `PublishPolicy`

`POST /projects/{project_id}/policies`

Publish a policy

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, publishPolicyRequest models.PublishPolicyRequest) error {
	_, err := client.Policies.PublishPolicy(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishPolicyRequest, nil)
	return err
}
```

## `client.Previews`

### `ListProjectPreviews`

`GET /projects/{project_id}/previews`

List a project's previews

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Previews.ListProjectPreviews(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `RemoveProjectPreview`

`POST /projects/{project_id}/previews/remove`

Remove a preview

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Previews.RemoveProjectPreview(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.RemovePreviewRequest{}.WithOrigin("https://app.acme.com"), nil)
	return err
}
```

## `client.Projects`

### `AddProjectOrigin`

`POST /projects/{project_id}/origins`

Add an origin pattern

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.AddProjectOrigin(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.ProjectOrigin{}.WithPattern("example").WithKind(models.ProjectOriginKindEnumPrimary), nil)
	return err
}
```

### `CompleteProjectClaim`

`POST /projects/{project_id}/claim/complete`

Complete a project claim

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.CompleteProjectClaim(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CompleteClaimRequest{}.WithChallengeId("ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), nil)
	return err
}
```

### `CreateProject`

`POST /projects`

Create a project

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.CreateProject(ctx, models.CreateProjectRequest{}.WithName("example"), nil)
	return err
}
```

### `CreateProjectClaim`

`POST /projects/{project_id}/claim/init`

Create a project claim

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.CreateProjectClaim(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetProject`

`GET /projects/{project_id}`

Get a project by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.GetProject(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetProjectClaimStatus`

`GET /projects/{project_id}/claim/status`

Get the status of a project claim

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/options"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.GetProjectClaimStatus(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", &options.GetProjectClaimStatusOptions{ChallengeId: "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"})
	return err
}
```

### `GetProjectClaimWindow`

`GET /projects/{project_id}/claim/window`

Get the claim window for a project

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/options"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.GetProjectClaimWindow(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", &options.GetProjectClaimWindowOptions{ChallengeId: "ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"})
	return err
}
```

### `ListMyProjects`

`GET /platform/users/me/projects`

List the projects I can act on

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.ListMyProjects(ctx, nil)
	return err
}
```

### `ListProjectMembers`

`GET /projects/{project_id}/members`

List the members of a project

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.ListProjectMembers(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `QueryProjects`

`POST /projects/query`

Query projects

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.QueryProjects(ctx, models.QueryProjectsRequest{}, nil)
	return err
}
```

### `RemoveProjectOrigin`

`POST /projects/{project_id}/origins/remove`

Remove an origin pattern

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Projects.RemoveProjectOrigin(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.RemoveProjectOriginRequest{}.WithPattern("https://app.example.com"), nil)
	return err
}
```

### `UpdateProject`

`PATCH /projects/{project_id}`

Update a project

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Projects.UpdateProject(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.PatchProjectRequest{}, nil)
	return err
}
```

## `client.Releases`

### `BuildRelease`

`POST /projects/{project_id}/releases/build`

Build a release from files

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Releases.BuildRelease(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.BuildReleaseRequest{}.WithBundle(models.ConfigurationBundle{}), nil)
	return err
}
```

### `CreateRelease`

`POST /projects/{project_id}/releases`

Create a release

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Releases.CreateRelease(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateReleaseRequest{}.WithPointers([]models.CreateReleasePointer{models.CreateReleasePointer{}.WithKind(models.ReleasePointerKindSchema).WithRevisionId("https://example.com/schemas/default-human-user.json")}), nil)
	return err
}
```

### `GetRelease`

`GET /projects/{project_id}/releases/{release_id}`

Get a release by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Releases.GetRelease(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "rel_01KX3RG8A7F0N9WD3P2E4YM5C1", nil)
	return err
}
```

### `ListReleases`

`GET /projects/{project_id}/releases`

List releases

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Releases.ListReleases(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `RevokeRelease`

`POST /projects/{project_id}/releases/{release_id}/revoke`

Revoke a release

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Releases.RevokeRelease(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "rel_01KX3RG8A7F0N9WD3P2E4YM5C1", nil)
	return err
}
```

## `client.RoleAssignments`

### `CreateRoleAssignment`

`POST /projects/{project_id}/role_assignments`

Create a role assignment

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.RoleAssignments.CreateRoleAssignment(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateRoleAssignmentRequest{}.WithRole(models.CreateRoleAssignmentRequestRoleEnumViewer), nil)
	return err
}
```

### `DeleteRoleAssignment`

`DELETE /projects/{project_id}/role_assignments/{role_assignment_id}`

Delete a role assignment

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.RoleAssignments.DeleteRoleAssignment(ctx, "asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetRoleAssignment`

`GET /projects/{project_id}/role_assignments/{role_assignment_id}`

Get a role assignment by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.RoleAssignments.GetRoleAssignment(ctx, "asgn_01KWH9D4R2V7F0N9WD3P2E4YM8", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `QueryRoleAssignments`

`POST /projects/{project_id}/role_assignments/query`

Query role assignments

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.RoleAssignments.QueryRoleAssignments(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.QueryRoleAssignmentsRequest{}, nil)
	return err
}
```

## `client.Schemas`

### `GetSchema`

`GET /projects/{project_id}/schemas/{schema_id}`

Get a schema by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Schemas.GetSchema(ctx, "sch_01KWHF2XY6RN7F0N9WD3P2E4YM", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListSchemas`

`GET /projects/{project_id}/schemas`

List schemas

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Schemas.ListSchemas(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `PublishSchema`

`POST /projects/{project_id}/schemas`

Publish a schema

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, publishSchemaRequest models.PublishSchemaRequest) error {
	_, err := client.Schemas.PublishSchema(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", publishSchemaRequest, nil)
	return err
}
```

## `client.Search`

### `Search`

`POST /platform/search`

Search resources

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Search.Search(ctx, models.SearchRequest{}.WithQuery("ann@example.com").WithTypes([]models.SearchResultType{models.SearchResultTypeUser}), nil)
	return err
}
```

## `client.Sessions`

### `CreateSession`

`POST /projects/{project_id}/sessions`

Create an anonymous session

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Sessions.CreateSession(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateSessionRequest{}, nil)
	return err
}
```

### `ExchangeHandoff`

`POST /projects/{project_id}/sessions/exchange`

Exchange a handoff token for a session

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Sessions.ExchangeHandoff(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.ExchangeRequest{}.WithHandoffToken("handoff_abc123def456xyz"), nil)
	return err
}
```

### `GetMySession`

`GET /projects/{project_id}/sessions/me`

Get my session

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Sessions.GetMySession(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetMySessionCsrfToken`

`GET /projects/{project_id}/sessions/me/csrf`

Get my session's CSRF token

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Sessions.GetMySessionCsrfToken(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetSession`

`GET /projects/{project_id}/sessions/{session_id}`

Get a session by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Sessions.GetSession(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", nil)
	return err
}
```

### `QuerySessions`

`POST /projects/{project_id}/sessions/query`

Query sessions

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Sessions.QuerySessions(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.QuerySessionsRequest{}, nil)
	return err
}
```

### `RevokeMySession`

`DELETE /projects/{project_id}/sessions/me`

Revoke my session

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Sessions.RevokeMySession(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `RevokeSession`

`DELETE /projects/{project_id}/sessions/{session_id}`

Revoke a session

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Sessions.RevokeSession(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", nil)
	return err
}
```

## `client.SignIn`

### `CreateSignIn`

`POST /projects/{project_id}/sign_ins`

Sign a person in from your own login

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.SignIn.CreateSignIn(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateSignInRequest{}.WithOrigin("https://shop.example.com"), nil)
	return err
}
```

### `CreateSignUp`

`POST /projects/{project_id}/sign_ups`

Create an account from your own sign-up page

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.SignIn.CreateSignUp(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateSignUpRequest{}.WithOrigin("https://shop.example.com"), nil)
	return err
}
```

### `VerifySignIn`

`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`

Continue a sign-in with the next proof

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.SignIn.VerifySignIn(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", models.VerifySignInRequest{}.WithOrigin("https://shop.example.com"), nil)
	return err
}
```

## `client.System`

### `GetLive`

`GET /livez`

Check the server's liveness

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.System.GetLive(ctx)
	return err
}
```

### `GetReady`

`GET /readyz`

Check the server's readiness

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.System.GetReady(ctx)
	return err
}
```

## `client.Teams`

### `CreateTeam`

`POST /projects/{project_id}/teams`

Create a team

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Teams.CreateTeam(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateTeamRequest{}.WithName("example"), nil)
	return err
}
```

### `CreateTeamMembership`

`POST /projects/{project_id}/teams/{team_id}/memberships`

Create a team membership

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Teams.CreateTeamMembership(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", models.CreateTeamMembershipRequest{}.WithUserId("user_01KWH3B72K7M7F0N9WD3P2E4YM"), nil)
	return err
}
```

### `DeactivateTeam`

`DELETE /projects/{project_id}/teams/{team_id}`

Deactivate a team

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Teams.DeactivateTeam(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", nil)
	return err
}
```

### `DeleteTeamMembership`

`DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}`

Delete a team membership

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Teams.DeleteTeamMembership(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetTeam`

`GET /projects/{project_id}/teams/{team_id}`

Get a team by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Teams.GetTeam(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", nil)
	return err
}
```

### `QueryTeams`

`POST /projects/{project_id}/teams/query`

Query teams

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Teams.QueryTeams(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.QueryTeamsRequest{}, nil)
	return err
}
```

### `UpdateTeam`

`PATCH /projects/{project_id}/teams/{team_id}`

Update a team

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Teams.UpdateTeam(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "team_01KZZY8PX8K8ATNVDSMRCZY4N1", models.UpdateTeamRequest{}, nil)
	return err
}
```

## `client.Users`

### `CompleteMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}`

Finish adding a passkey to my account

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, completeMyPasskeyRegistrationRequest models.CompleteMyPasskeyRegistrationRequest) error {
	_, err := client.Users.CompleteMyPasskeyRegistration(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", completeMyPasskeyRegistrationRequest, nil)
	return err
}
```

### `CompleteUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}`

Finish a passkey registration

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, finishUserPasskeyRegistrationRequest models.FinishUserPasskeyRegistrationRequest) error {
	_, err := client.Users.CompleteUserPasskeyRegistration(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", "att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C", finishUserPasskeyRegistrationRequest, nil)
	return err
}
```

### `CreateMyPasskeyRegistration`

`POST /projects/{project_id}/users/me/passkeys/registrations`

Begin adding a passkey to my account

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
	"zitadelclient/pkg/options"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.CreateMyPasskeyRegistration(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.CreateMyPasskeyRegistrationRequest{}.WithAuthAttemptId("att_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C"), &options.CreateMyPasskeyRegistrationOptions{Origin: "https://www.acme.com"})
	return err
}
```

### `CreateMyPersonalAccessToken`

`POST /platform/users/me/personal_access_tokens`

Create a personal access token

```go file
import (
	"context"

	"time"
	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.CreateMyPersonalAccessToken(ctx, models.CreatePersonalAccessTokenRequest{}.WithName("Deploy from CI").WithScopes([]string{"example"}).WithExpiresAt(models.DateTime(time.Date(2027, 3, 2, 10, 0, 0, 0, time.UTC))), nil)
	return err
}
```

### `CreateUser`

`POST /projects/{project_id}/users`

Create a user

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, createUserRequest models.CreateUserRequest) error {
	_, err := client.Users.CreateUser(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", createUserRequest, nil)
	return err
}
```

### `CreateUserPasskeyRegistration`

`POST /projects/{project_id}/users/{user_id}/passkeys/registrations`

Begin a passkey registration

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.CreateUserPasskeyRegistration(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", models.BeginUserPasskeyRegistrationRequest{}.WithRpId("example.com").WithRpOrigins([]string{"https://example.com"}), nil)
	return err
}
```

### `DeleteMyIdentityLink`

`DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}`

Unlink a provider account from me

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.DeleteMyIdentityLink(ctx, "connlink_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `DeleteMyPasskey`

`DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}`

Remove one of my passkeys

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.DeleteMyPasskey(ctx, "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `DeleteUser`

`DELETE /projects/{project_id}/users/{user_id}`

Delete a user by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.DeleteUser(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `DeleteUserPasskey`

`DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}`

Delete a passkey of a user

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.DeleteUserPasskey(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", nil)
	return err
}
```

### `GetMyPasswordState`

`GET /projects/{project_id}/users/me/password`

Get my password state

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.GetMyPasswordState(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetMyUser`

`GET /projects/{project_id}/users/me`

Get my user information

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.GetMyUser(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetMyUserSchema`

`GET /projects/{project_id}/users/me/schema`

Get my user schema

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.GetMyUserSchema(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `GetUser`

`GET /projects/{project_id}/users/{user_id}`

Get a user by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.GetUser(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `GetUserPasswordState`

`GET /projects/{project_id}/users/{user_id}/password`

Get a user's password state

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.GetUserPasswordState(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `ListMyConsents`

`GET /projects/{project_id}/users/me/consents`

List my consents

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListMyConsents(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListMyIdentityLinks`

`GET /projects/{project_id}/users/me/identity_links`

List the provider accounts linked to me

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListMyIdentityLinks(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListMyPasskeys`

`GET /projects/{project_id}/users/me/passkeys`

List my passkeys

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListMyPasskeys(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListMyPersonalAccessTokens`

`GET /platform/users/me/personal_access_tokens`

List my personal access tokens

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListMyPersonalAccessTokens(ctx, nil)
	return err
}
```

### `ListMySessions`

`GET /projects/{project_id}/users/me/sessions`

List my sessions

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListMySessions(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListMyTeams`

`GET /projects/{project_id}/users/me/teams`

List the teams I belong to

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListMyTeams(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `ListUserIdentityLinks`

`GET /projects/{project_id}/users/{user_id}/identity_links`

List the provider accounts linked to a user

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListUserIdentityLinks(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `ListUserPasskeys`

`GET /projects/{project_id}/users/{user_id}/passkeys`

List a user's passkeys

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListUserPasskeys(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `ListUserTeams`

`GET /projects/{project_id}/users/{user_id}/teams`

List the teams a user belongs to

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.ListUserTeams(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `QueryUsers`

`POST /projects/{project_id}/users/query`

Query users

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.QueryUsers(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.QueryUsersRequest{}, nil)
	return err
}
```

### `RevokeMyConsent`

`DELETE /projects/{project_id}/users/me/consents/{consent_id}`

Revoke my consent

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.RevokeMyConsent(ctx, "consent_01JD3B7K2M9P4R6T8V0X2Z4C6E", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `RevokeMyConsents`

`DELETE /projects/{project_id}/users/me/consents`

Revoke all my consents

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.RevokeMyConsents(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `RevokeMyPersonalAccessToken`

`DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}`

Revoke my personal access token

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.RevokeMyPersonalAccessToken(ctx, "tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E", nil)
	return err
}
```

### `RevokeUserConsents`

`DELETE /projects/{project_id}/users/{user_id}/consents`

Revoke all of a user's consents

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.RevokeUserConsents(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", nil)
	return err
}
```

### `SetUserPassword`

`PUT /projects/{project_id}/users/{user_id}/password`

Set a user's password

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Users.SetUserPassword(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", models.SetUserPasswordRequest{}.WithPassword("example"), nil)
	return err
}
```

### `UpdateMyPasskey`

`PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}`

Rename one of my passkeys

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.UpdateMyPasskey(ctx, "upk_01KWH3B5Q8Z6V4N2M0X9C7R1TD", "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", models.UpdateMyPasskeyRequest{}.WithName("Work laptop"), nil)
	return err
}
```

### `UpdateMyUser`

`PATCH /projects/{project_id}/users/me`

Update my user information

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, patchMyUserRequest models.PatchMyUserRequest) error {
	_, err := client.Users.UpdateMyUser(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", patchMyUserRequest, nil)
	return err
}
```

### `UpdateUser`

`PATCH /projects/{project_id}/users/{user_id}`

Update a user by ID

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Users.UpdateUser(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "user_01KWH3B72K7M7F0N9WD3P2E4YM", models.PatchUserRequest{}, nil)
	return err
}
```

## `client.Variables`

### `DeleteVariable`

`DELETE /projects/{project_id}/variables/{variable_name}`

Delete a variable by name

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	err := client.Variables.DeleteVariable(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "GITHUB_CLIENT_ID", nil)
	return err
}
```

### `GetVariable`

`GET /projects/{project_id}/variables/{variable_name}`

Get a variable by name

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Variables.GetVariable(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "GITHUB_CLIENT_ID", nil)
	return err
}
```

### `ListVariables`

`GET /projects/{project_id}/variables`

List a project's variables

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func call(ctx context.Context, client *zitadelclient.Client) error {
	_, err := client.Variables.ListVariables(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", nil)
	return err
}
```

### `SetVariables`

`PATCH /projects/{project_id}/variables`

Set a project's variables

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/models"
)

func call(ctx context.Context, client *zitadelclient.Client, requestBodyParam map[string]models.VariableInput) error {
	_, err := client.Variables.SetVariables(ctx, "proj_01KWH1P4MYS7F0N9WD3P2E4YM5", requestBodyParam, nil)
	return err
}
```
