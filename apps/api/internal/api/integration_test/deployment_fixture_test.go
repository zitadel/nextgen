//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

const (
	appOrigin     = "https://app.acme.com"
	wwwOrigin     = "https://www.acme.com"
	previewOrigin = "https://acme-git-sso-acmeinc.vercel.app"
)

// deploymentFixture is a project with two primary origins, a preview pattern
// and one release of its seeded schema and login flow and a branding
// revision. The API applies a whole configuration only, so the fixture writes
// releases and deployments through their services, as the apply does inside.
type deploymentFixture struct {
	project    string
	client     *helpers.ApiClient
	schemaURL  string
	flowdefID  string
	brandingID string
	releaseID  string
}

func newDeploymentFixture(t *testing.T) deploymentFixture {
	t.Helper()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: appOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: wwwOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: "https://*-acmeinc.vercel.app", Kind: domain.OriginKindPreview},
	}, true)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	listResp, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
		ProjectID: api.ProjectID(project.ID),
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionListResponse{}, listResp, helpers.MustMarshal(t, listResp))
	definitions := listResp.(*api.FlowDefinitionListResponse).FlowDefinitions
	require.NotEmpty(t, definitions, "a seeded project should hold at least one flow definition")

	f := deploymentFixture{
		project:    project.ID,
		client:     client,
		schemaURL:  apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
		flowdefID:  definitions[0].ID,
		brandingID: brandingRevision(t, project.ID, `<zl-page-shell>{% mandatory_gates %}</zl-page-shell>`),
	}
	f.releaseID = f.createRelease(t, f.pointers())
	return f
}

// brandingRevision stores a branding revision of projectID without making it
// live, as publishing it would on a project that serves an origin, and
// returns its id.
func brandingRevision(t *testing.T, projectID, template string) string {
	t.Helper()
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID: projectID,
		Branding:  &service.CreateBrandingInput{ProjectID: projectID, Layout: "split", LiquidTemplate: template},
	})
	require.NoError(t, err)
	pin, ok := built.Release.Pins(domain.ReleasePointerKindBranding)[domain.ReleaseBrandingHandle]
	require.True(t, ok, "the build pins the branding")
	return pin.RevisionID
}

func (f deploymentFixture) addOrigin(t *testing.T, origin domain.Origin) {
	t.Helper()
	_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), f.project, origin)
	require.NoError(t, err)
}

// pointers pins the fixture's schema, login flow and branding.
func (f deploymentFixture) pointers() []service.CreateReleasePointer {
	return []service.CreateReleasePointer{
		{Kind: domain.ReleasePointerKindSchema, RevisionID: f.schemaURL},
		{Kind: domain.ReleasePointerKindFlowDefinition, RevisionID: f.flowdefID},
		{Kind: domain.ReleasePointerKindBranding, RevisionID: f.brandingID},
	}
}

// createRelease returns the release that pins pointers, new or the one that
// already pins them.
func (f deploymentFixture) createRelease(t *testing.T, pointers []service.CreateReleasePointer) string {
	t.Helper()
	created, err := harness.EnsureReleaseService(t).Create(t.Context(), service.CreateReleaseInput{
		ProjectID: f.project,
		Pointers:  pointers,
	})
	require.NoError(t, err)
	return created.Release.ID
}

// deploy makes the release what every primary origin serves.
func (f deploymentFixture) deploy(t *testing.T, releaseID string) *domain.Deployment {
	t.Helper()
	out, err := harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: f.project,
		ReleaseID: releaseID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
	return out.Deployment
}

// deployPreview makes the release what previewOrigin serves for an hour.
func (f deploymentFixture) deployPreview(t *testing.T, releaseID string) *domain.Deployment {
	t.Helper()
	out, err := service.NewDeploymentService(harness.EnsureServiceDB(t), harness.EnsureVariableService(t)).Create(t.Context(), service.CreateDeploymentInput{
		ProjectID:  f.project,
		ReleaseID:  releaseID,
		OriginKind: domain.DeploymentOriginKindPreview,
		Origins:    []string{previewOrigin},
		Reason:     domain.DeploymentReasonDeploy,
		PreviewTTL: time.Hour,
	})
	require.NoError(t, err)
	return out.Deployment
}

// apply applies bundle as the project's whole configuration.
func (f deploymentFixture) apply(t *testing.T, bundle api.ConfigurationBundle) api.PublishConfigurationRes {
	t.Helper()
	resp, err := f.client.PublishConfiguration(t.Context(), &api.ApplyRequest{Bundle: bundle},
		api.PublishConfigurationParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	return resp
}

func (f deploymentFixture) setPrimaryVariables(t *testing.T, body api.UpdateVariablesRequest) {
	t.Helper()
	res, err := f.client.SetVariables(t.Context(), body, api.SetVariablesParams{
		ProjectID: api.ProjectID(f.project),
		Kind:      api.NewOptVariableKind(api.VariableKindPrimary),
	})
	require.NoError(t, err)
	require.IsType(t, &api.VariablesByKind{}, res, helpers.MustMarshal(t, res))
}

// live is the deployment appOrigin serves now.
func (f deploymentFixture) live(t *testing.T) *domain.Deployment {
	t.Helper()
	deployment, _, err := harness.EnsureServiceDB(t).Statements().GetLiveDeploymentWithRelease(t.Context(), f.project, appOrigin, time.Now())
	require.NoError(t, err)
	return deployment
}

// servedBy is a context resolved to deploymentID, as a request to its origin
// would be.
func (f deploymentFixture) servedBy(t *testing.T, deploymentID string) context.Context {
	t.Helper()
	stmts := harness.EnsureServiceDB(t).Statements()
	deployment, err := stmts.GetDeploymentByID(t.Context(), f.project, deploymentID)
	require.NoError(t, err)
	release, err := stmts.GetReleaseByID(t.Context(), f.project, deployment.ReleaseID)
	require.NoError(t, err)
	return service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{Deployment: deployment, Release: release})
}
