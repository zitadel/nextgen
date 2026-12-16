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

// In the pinned_logins integrity mode an issuer answers from what its
// origin's Login serves: two Logins of one project differ at the same time.
func TestOAuthMetadataOnALoginsOrigin(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: oauthAppOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: oauthLoopbackOrigin, Kind: domain.OriginKindPrimary},
	}, false)
	require.NoError(t, err)
	stmts := harness.EnsureServiceDB(t).Statements()
	require.NoError(t, stmts.SetProjectIntegrityMode(t.Context(), project.ID, domain.IntegrityModePinnedLogins))
	for slug, origin := range map[string]string{"app": oauthAppOrigin, "local": oauthLoopbackOrigin} {
		require.NoError(t, stmts.CreateLogin(t.Context(), &domain.Login{
			ProjectID: project.ID, Slug: slug, Origins: []string{origin}, Flows: []string{slug},
		}))
	}
	issuerPath := "/oauth/" + project.ID
	backChannel := helpers.ConsoleOrigin + issuerPath
	statusOn := func(origin string) int {
		resp, _ := getMetadata(t, wellKnown(issuerPath), forwarded(t, origin, ""))
		return resp.StatusCode
	}
	update := func(origin string, enabled bool) {
		built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
			ProjectID: project.ID,
			OAuth:     &service.CreateOAuthSettingsInput{ProjectID: project.ID, Enabled: enabled},
		})
		require.NoError(t, err)
		_, err = harness.EnsureDeploymentService(t).Create(t.Context(), service.CreateDeploymentInput{
			ProjectID:  project.ID,
			ReleaseID:  built.Release.ID,
			OriginKind: domain.DeploymentOriginKindPrimary,
			Origins:    []string{origin},
			Reason:     domain.DeploymentReasonDeploy,
		})
		require.NoError(t, err)
	}

	assert.Equal(t, http.StatusNotFound, statusOn(oauthAppOrigin), "a Login never updated serves nothing")

	update(oauthAppOrigin, true)
	resp, body := getMetadata(t, wellKnown(issuerPath), forwarded(t, oauthAppOrigin, ""))
	assertMetadata(t, resp, body, oauthAppOrigin+issuerPath, backChannel)
	assert.Equal(t, http.StatusNotFound, statusOn(oauthLoopbackOrigin), "the other Login is not updated yet")

	// The other Login updated later, to settings that leave OAuth off: the
	// first one keeps answering.
	update(oauthLoopbackOrigin, false)
	assert.Equal(t, http.StatusNotFound, statusOn(oauthLoopbackOrigin))
	resp, body = getMetadata(t, wellKnown(issuerPath), forwarded(t, oauthAppOrigin, ""))
	assertMetadata(t, resp, body, oauthAppOrigin+issuerPath, backChannel)

	// With the mode off the same rows answer as the live view says.
	require.NoError(t, stmts.SetProjectIntegrityMode(t.Context(), project.ID, domain.IntegrityModeOff))
	assert.Equal(t, http.StatusNotFound, statusOn(oauthLoopbackOrigin))
}
