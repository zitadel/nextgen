//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// primaryOriginForTests is the primary origin deployPrimary gives a project, so
// that it can deploy.
const primaryOriginForTests = "https://deployed.acme.test"

// deployPrimary deploys a release of what the project holds now. A flow opened
// with no origin, and a management call, then serve those revisions. Call it
// again after publishing something the next request should serve.
func deployPrimary(t *testing.T, projectID string) {
	t.Helper()
	_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), projectID, domain.Origin{Pattern: primaryOriginForTests, Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	ctx := service.WithAuthzListUnrestricted(t.Context())
	pointers, err := projectContent(t, ctx, projectID).Pointers()
	require.NoError(t, err)
	require.NotEmpty(t, pointers, "a deployment needs at least one revision")

	created, err := harness.EnsureReleaseService(t).Create(t.Context(), service.CreateReleaseInput{
		ProjectID: projectID,
		Pointers:  releasePointers(pointers),
	})
	require.NoError(t, err)
	_, err = harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: projectID,
		ReleaseID: created.Release.ID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
}

// releaseContext serves an empty release to a test that calls a service
// directly, so no policy applies.
func releaseContext(t *testing.T) context.Context {
	t.Helper()
	return service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{Release: &domain.Release{}})
}

func projectContent(t *testing.T, ctx context.Context, projectID string) domain.ReleaseContent {
	t.Helper()
	schemas, err := harness.EnsureSchemaService(t).ListSchemas(ctx, service.ListSchemasInput{
		ProjectID:                   projectID,
		LatestRevisionPerObjectType: true,
		Limit:                       100,
	})
	require.NoError(t, err)
	require.Empty(t, schemas.NextPageToken)
	// A schema whose document was never parsed declares no objectType, so it
	// is not a revision a release can pin.
	schemas.Items = slices.DeleteFunc(schemas.Items, func(schema *domain.JSONSchema) bool {
		return schema.ObjectType == nil || *schema.ObjectType == ""
	})
	flows, err := harness.EnsureFlowDefinitionService(t).List(ctx, service.ListFlowDefinitionsRequest{
		ProjectID:             projectID,
		LatestRevisionPerName: true,
		Limit:                 100,
	})
	require.NoError(t, err)
	require.Empty(t, flows.NextPageToken)
	connections, err := harness.EnsureIDPConnectionService(t).List(ctx, service.ListIDPConnectionsInput{
		ProjectID: projectID,
		Limit:     100,
	})
	require.NoError(t, err)
	require.Empty(t, connections.NextPageToken)
	// The newest revision is the one a deploy pins.
	brandings, err := harness.EnsureBrandingService(t).List(ctx, service.ListBrandingInput{
		ProjectID: projectID,
		Limit:     1,
	})
	require.NoError(t, err)
	policies, err := harness.EnsurePolicyService(t).List(ctx, service.ListPoliciesInput{
		ProjectID: projectID,
		Limit:     100,
	})
	require.NoError(t, err)
	require.Empty(t, policies.NextPageToken)
	var branding *domain.Branding
	if len(brandings.Items) > 0 {
		branding = brandings.Items[0]
	}
	return domain.ReleaseContent{
		Schemas:         schemas.Items,
		FlowDefinitions: flows.Items,
		IDPConnections:  connections.Items,
		Policies:        policies.Items,
		Branding:        branding,
	}
}

func releasePointers(pointers []domain.ReleasePointer) []service.CreateReleasePointer {
	out := make([]service.CreateReleasePointer, len(pointers))
	for i, pointer := range pointers {
		out[i] = service.CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID}
	}
	return out
}

// signInRevision publishes a revision of the default human-user schema with one
// sign-in method switched on or off, and returns its schema URL.
func signInRevision(t *testing.T, project *domain.Project, method string, enabled bool) string {
	t.Helper()
	id := "without-" + method
	if enabled {
		id = "with-" + method
	}
	return authMethodsRevision(t, project, id, map[string]any{method: map[string]any{"enabled": enabled}})
}

// authMethodsRevision publishes the default human-user schema with the given
// x-auth-methods entries replaced, under an id of its own, and returns its URL.
func authMethodsRevision(t *testing.T, project *domain.Project, id string, methods map[string]any) string {
	t.Helper()
	var doc map[string]any
	require.NoError(t, json.Unmarshal(apischemas.DefaultHumanUserSchema(helpers.BuiltinSchemaBaseURL), &doc))
	authMethods, ok := doc["x-auth-methods"].(map[string]any)
	require.True(t, ok, "the default human-user schema has no x-auth-methods object")
	for name, value := range methods {
		authMethods[name] = value
	}
	doc["$id"] = helpers.BuiltinSchemaBaseURL + "/" + id + ".json"
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	return harness.CreateUserSchema(t, project, string(raw))
}

// deployRevision deploys a release pinning the schema revision to the primary
// deployment.
func deployRevision(t *testing.T, project *domain.Project, revision string) {
	t.Helper()
	deployPointers(t, project, []service.CreateReleasePointer{{Kind: domain.ReleasePointerKindSchema, RevisionID: revision}})
}

// deployPointers deploys a release of the given revisions to the primary
// deployment.
func deployPointers(t *testing.T, project *domain.Project, pointers []service.CreateReleasePointer) {
	t.Helper()
	_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: primaryOriginForTests, Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	release, err := harness.EnsureReleaseService(t).Create(t.Context(), service.CreateReleaseInput{
		ProjectID: project.ID,
		Pointers:  pointers,
	})
	require.NoError(t, err)
	_, err = harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: project.ID,
		ReleaseID: release.Release.ID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
}

// previewOriginForTests is a preview deployment's origin in tests, which the
// project admits through previewPatternForTests.
const (
	previewPatternForTests = "https://*.preview.example.com"
	previewHostForTests    = "pr-1.preview.example.com"
	previewOriginForTests  = "https://" + previewHostForTests
)

// serverBehindProxy serves the API the way production does: behind the
// request-host middleware, which reads the host a proxy forwards, and the CSRF
// check. The harness's own server leaves the request-host middleware out.
func serverBehindProxy(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	internalapi.MountAPI(mux, func(next http.Handler) http.Handler {
		return harness.SpecChecked(t, internalapi.WithRequestHostMiddleware(internalapi.WithCSRFRequest(next)))
	}, func(next http.Handler) http.Handler { return next }, harness.EnsureAPIServers(t))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

// deployRevisionToPreview deploys a release of the schema revision to
// previewURL, admitting the preview pattern first. It is a preview deployment of
// the project next to its primary one.
func deployRevisionToPreview(t *testing.T, project *domain.Project, revision, previewURL string) {
	t.Helper()
	_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: previewPatternForTests, Kind: domain.OriginKindPreview})
	require.NoError(t, err)
	release, err := harness.EnsureReleaseService(t).Create(t.Context(), service.CreateReleaseInput{
		ProjectID: project.ID,
		Pointers:  []service.CreateReleasePointer{{Kind: domain.ReleasePointerKindSchema, RevisionID: revision}},
	})
	require.NoError(t, err)
	_, err = harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: project.ID,
		ReleaseID: release.Release.ID,
		To:        domain.DeployToPreviews([]string{previewURL}),
		TTL:       new(time.Hour),
		Reason:    domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
}

// deployWithout publishes the default human-user schema with the sign-in method
// on, and a revision with it off, and deploys the one with it off. It returns the
// revision with the method on, which the test creates its user under.
func deployWithout(t *testing.T, project *domain.Project, method string) string {
	t.Helper()
	createdUnder := signInRevision(t, project, method, true)
	deployRevision(t, project, signInRevision(t, project, method, false))
	return createdUnder
}
