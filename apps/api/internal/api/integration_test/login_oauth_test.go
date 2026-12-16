//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// In the pinned_logins integrity mode an issuer answers from the Login its
// origin's application chose: two applications of one project differ at the
// same time, and an application changes Login without a deployment.
func TestOAuthMetadataOnAnApplicationsOrigin(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: oauthAppOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: oauthLoopbackOrigin, Kind: domain.OriginKindPrimary},
	}, false)
	require.NoError(t, err)
	stmts := harness.EnsureServiceDB(t).Statements()
	require.NoError(t, stmts.SetProjectIntegrityMode(t.Context(), project.ID, domain.IntegrityModePinnedLogins))
	issuerPath := "/oauth/" + project.ID
	backChannel := helpers.ConsoleOrigin + issuerPath
	statusOn := func(origin string) int {
		resp, _ := getMetadata(t, wellKnown(issuerPath), forwarded(t, origin, ""))
		return resp.StatusCode
	}
	// update gives a Login a version whose OAuth settings are on or off. Each
	// deployment targets every primary origin, as a Login update writes it.
	update := func(login string, enabled bool) {
		built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
			ProjectID: project.ID,
			OAuth:     &service.CreateOAuthSettingsInput{ProjectID: project.ID, Enabled: enabled},
		})
		require.NoError(t, err)
		deployed, err := harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
			ProjectID: project.ID,
			ReleaseID: built.Release.ID,
			To:        domain.DeployToPrimary(),
			Reason:    domain.DeploymentReasonDeploy,
		})
		require.NoError(t, err)
		require.NoError(t, stmts.CreateLoginVersion(t.Context(), &domain.LoginVersion{
			ProjectID: project.ID, Login: login, ReleaseID: built.Release.ID, DeploymentID: deployed.Deployment.ID,
		}))
	}
	choose := func(application *domain.Application, login string, origins ...string) {
		require.NoError(t, stmts.SetApplicationLogin(t.Context(), &domain.ApplicationLogin{
			ProjectID: project.ID, ApplicationID: application.ID, Login: login, Origins: origins,
		}))
	}
	for _, login := range []string{"on", "off"} {
		require.NoError(t, stmts.CreateLogin(t.Context(), &domain.Login{ProjectID: project.ID, Slug: login, Flows: []string{login}}))
	}
	web := registerApplication(t, project.ID, "web")
	office := registerApplication(t, project.ID, "office")

	update("on", true)
	assert.Equal(t, http.StatusNotFound, statusOn(oauthAppOrigin), "an origin of no application serves nothing")

	choose(web, "on", oauthAppOrigin)
	choose(office, "off", oauthLoopbackOrigin)
	resp, body := getMetadata(t, wellKnown(issuerPath), forwarded(t, oauthAppOrigin, ""))
	assertMetadata(t, resp, body, oauthAppOrigin+issuerPath, backChannel)
	assert.Equal(t, http.StatusNotFound, statusOn(oauthLoopbackOrigin), "the other application's Login has no version yet")

	// The other Login updated later, to settings that leave OAuth off: the
	// first application keeps answering.
	update("off", false)
	assert.Equal(t, http.StatusNotFound, statusOn(oauthLoopbackOrigin))
	resp, body = getMetadata(t, wellKnown(issuerPath), forwarded(t, oauthAppOrigin, ""))
	assertMetadata(t, resp, body, oauthAppOrigin+issuerPath, backChannel)

	// The application chooses the other Login: live at once, no deployment.
	choose(web, "off", oauthAppOrigin)
	assert.Equal(t, http.StatusNotFound, statusOn(oauthAppOrigin))
	choose(web, "", oauthAppOrigin)
	assert.Equal(t, http.StatusNotFound, statusOn(oauthAppOrigin), "an application with no Login is not served")
	choose(web, "on", oauthAppOrigin)
	assert.Equal(t, http.StatusOK, statusOn(oauthAppOrigin))
}

// registerApplication creates a registered application with one client.
func registerApplication(t *testing.T, projectID, slug string) *domain.Application {
	t.Helper()
	created, err := harness.EnsureApplicationService(t).CreateOrReviseRegistered(t.Context(), projectID,
		[]byte(`{"slug":"`+slug+`","name":"`+slug+`","clients":[{"slug":"web","type":"confidential","grant_types":["authorization_code"],"redirect_uris":["https://`+slug+`.example.com/callback"]}]}`), "")
	require.NoError(t, err)
	return created.Application
}
