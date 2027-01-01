//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// visitorAt is a browser on a login page of the project at origin.
func visitorAt(projectID, origin string) *visitor {
	return &visitor{project: projectID, origin: origin, host: origin, headers: http.Header{}}
}

// notDeployed checks that a sign-in from origin is told which deployment is
// missing.
func (v *visitor) notDeployed(t *testing.T, code string) {
	t.Helper()
	v.refused(t, helpers.ProjectPath(v.project, "/sign_ins"), map[string]any{}, http.StatusConflict, code)
}

// TestSignInFromTheServersOwnOrigin covers the preview of a project's login on
// the server's own origin, where its console runs: it opens a sign-in, and gets
// no further with it.
func TestSignInFromTheServersOwnOrigin(t *testing.T) {
	t.Parallel()
	fixture := newDeploymentFixture(t)
	deployPrimary(t, fixture.project)

	preview := visitorAt(fixture.project, helpers.ConsoleOrigin)
	attempt := preview.start(t, map[string]any{}).AttemptID.Value
	proof := map[string]any{"identifier": "nobody@example.test", "password": "a guess"}
	for _, origin := range []string{helpers.ConsoleOrigin, "null"} {
		preview.origin = origin
		preview.refused(t, preview.verifyPath(attempt), proof, http.StatusForbidden, "proj.origin_not_allowed")
	}
	// What refused these two was their origin: the project's own reaches the
	// check of the password.
	preview.origin = appOrigin
	preview.refused(t, preview.verifyPath(attempt), proof, http.StatusForbidden, "sign_in.refused")
}

// TestNoOriginServesNewestPrimaryDeployment serves a caller that names no
// origin, and one from a console origin the project does not list, from the
// newest primary deployment.
func TestNoOriginServesNewestPrimaryDeployment(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	visitorAt(fixture.project, helpers.ConsoleOrigin).notDeployed(t, "rel.no_default")
	visitorAt(fixture.project, appOrigin).notDeployed(t, "rel.not_deployed")

	user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  fixture.project,
		SchemaURL:  test_data.UserSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "no-default@example.com"),
	})
	require.NoError(t, err)
	setPassword := func(t *testing.T) api.SetUserPasswordRes {
		t.Helper()
		res, err := fixture.client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "a-long-enough-password"}, api.SetUserPasswordParams{ProjectID: fixture.client.ProjectID(t), UserID: api.UserID(user.ID)})
		require.NoError(t, err)
		return res
	}
	createAttempt := func(t *testing.T) api.CreateAuthAttemptRes {
		t.Helper()
		res, err := fixture.client.CreateAuthAttempt(t.Context(), &api.CreateAuthAttemptRequest{}, api.CreateAuthAttemptParams{ProjectID: api.ProjectID(fixture.project)})
		require.NoError(t, err)
		return res
	}
	password, attempt := setPassword(t), createAttempt(t)
	require.IsType(t, &api.SetUserPasswordConflict{}, password, helpers.MustMarshal(t, password))
	require.IsType(t, &api.CreateAuthAttemptConflict{}, attempt, helpers.MustMarshal(t, attempt))

	deployed := fixture.deploy(t, fixture.release.ID)
	require.IsType(t, &api.CreateDeploymentCreated{}, deployed, helpers.MustMarshal(t, deployed))
	assert.Equal(t, []string{appOrigin, wwwOrigin}, origins(deployed.(*api.CreateDeploymentCreated).Targets))

	attempt = createAttempt(t)
	require.IsType(t, &api.AuthAttemptResponse{}, attempt, helpers.MustMarshal(t, attempt))
	for _, origin := range []string{helpers.ConsoleOrigin, appOrigin} {
		visitorAt(fixture.project, origin).start(t, map[string]any{})
	}
}

// TestDeploymentFreezesOrigins serves a primary origin only while the newest
// primary deployment names it and the project lists it. An origin added since
// waits for a deploy, one removed stops at once, and once a deploy has left it
// out it stays out when it comes back.
func TestDeploymentFreezesOrigins(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	page, added := visitorAt(fixture.project, appOrigin), visitorAt(fixture.project, "https://added.acme.com")
	deployPrimary(t, fixture.project)
	page.start(t, map[string]any{})

	fixture.addOrigin(t, domain.Origin{Pattern: added.origin, Kind: domain.OriginKindPrimary})
	added.notDeployed(t, "rel.not_deployed")
	deployPrimary(t, fixture.project)
	added.start(t, map[string]any{})

	require.NoError(t, harness.EnsureProjectService(t).RemoveOrigin(t.Context(), fixture.project, appOrigin))
	page.refused(t, "/projects/"+fixture.project+"/sign_ins", map[string]any{}, http.StatusForbidden, "proj.origin_not_allowed")

	deployPrimary(t, fixture.project)
	fixture.addOrigin(t, domain.Origin{Pattern: appOrigin, Kind: domain.OriginKindPrimary})
	page.notDeployed(t, "rel.not_deployed")
}

// TestSignInFromLivePreview goes on with a sign-in on a preview URL, which is no
// primary origin of the project.
func TestSignInFromLivePreview(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	fixture.deployPreview(t, fixture.release.ID)
	preview := visitorAt(fixture.project, previewOrigin)
	attempt := preview.start(t, map[string]any{}).AttemptID.Value
	preview.verify(t, attempt, map[string]any{})
}

// releaseID is the id of a created release. The same pointer set answers 200
// with the release that already pins it.
func releaseID(t *testing.T, resp api.CreateReleaseRes) api.ReleaseID {
	t.Helper()
	switch created := resp.(type) {
	case *api.CreateReleaseCreated:
		return created.ID
	case *api.CreateReleaseOK:
		return created.ID
	default:
		require.FailNow(t, "create release refused", helpers.MustMarshal(t, resp))
		return ""
	}
}

// errorCode is the code of an error response, "" when body is not one.
func errorCode(body []byte) string {
	var details api.ErrorDetails
	if err := details.UnmarshalJSON(body); err != nil {
		return ""
	}
	return string(details.Code)
}
