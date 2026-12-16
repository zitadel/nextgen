//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// Two applications that chose two Logins are served different releases at
// the same time, and an application moves to another Login without a
// deployment: its settings are read on their own.
func TestLoginStatements_ApplicationsChooseLogins(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		addPrimaryOrigins(t, d.stmts, projectID, appOrigin, wwwOrigin)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})
		now := time.Now().UTC()
		for _, slug := range []string{"main", "backoffice"} {
			require.NoError(t, d.stmts.CreateLogin(t.Context(), &domain.Login{
				ProjectID: projectID, Slug: slug, Flows: []string{slug + "-login"}, CreatedAt: now,
			}))
		}
		_, err := d.stmts.GetLiveLoginVersion(t.Context(), projectID, "main")
		require.ErrorIs(t, err, new(database.NoRowFoundError), "a Login never updated has no version")

		// Both deployments target every primary origin: the targets do not
		// decide which Login a version belongs to.
		both := []string{appOrigin, wwwOrigin}
		first := &domain.LoginVersion{ProjectID: projectID, Login: "main", ReleaseID: relA.ID,
			DeploymentID: deploy(t, d.stmts, projectID, relA.ID, both, deployArgs{}).ID, CreatedAt: now}
		require.NoError(t, d.stmts.CreateLoginVersion(t.Context(), first))
		assert.True(t, domain.PrefixLoginVersion.Matches(first.ID), "id %q is not lver_-prefixed", first.ID)
		other := &domain.LoginVersion{ProjectID: projectID, Login: "backoffice", ReleaseID: relB.ID,
			DeploymentID: deploy(t, d.stmts, projectID, relB.ID, both, deployArgs{}).ID, CreatedAt: now.Add(time.Second)}
		require.NoError(t, d.stmts.CreateLoginVersion(t.Context(), other))

		live, err := d.stmts.GetLiveLoginVersion(t.Context(), projectID, "main")
		require.NoError(t, err)
		assert.Equal(t, first.ID, live.ID)
		assert.Equal(t, relA.ID, live.ReleaseID, "a later version of another Login does not move this one")
		second := &domain.LoginVersion{ProjectID: projectID, Login: "main", ReleaseID: relB.ID,
			DeploymentID: other.DeploymentID, CreatedAt: now.Add(2 * time.Second)}
		require.NoError(t, d.stmts.CreateLoginVersion(t.Context(), second))
		live, err = d.stmts.GetLiveLoginVersion(t.Context(), projectID, "main")
		require.NoError(t, err)
		assert.Equal(t, second.ID, live.ID, "the newest version is the live one")
		earlier, err := d.stmts.GetLoginVersion(t.Context(), projectID, "main", first.ID)
		require.NoError(t, err)
		assert.Equal(t, relA.ID, earlier.ReleaseID)
		_, err = d.stmts.GetLoginVersion(t.Context(), projectID, "backoffice", first.ID)
		require.ErrorIs(t, err, new(database.NoRowFoundError), "a version belongs to one Login")

		web := createApplication(t, d.stmts, projectID, "web-"+uniqueSuffix(t))
		mobile := createApplication(t, d.stmts, projectID, "mobile-"+uniqueSuffix(t))
		_, err = d.stmts.GetApplicationLoginOfOrigin(t.Context(), projectID, appOrigin)
		require.ErrorIs(t, err, new(database.NoRowFoundError), "an origin of no application")
		require.NoError(t, d.stmts.SetApplicationLogin(t.Context(), &domain.ApplicationLogin{
			ProjectID: projectID, ApplicationID: web.ID, Login: "main", Origins: []string{appOrigin},
		}))
		require.NoError(t, d.stmts.SetApplicationLogin(t.Context(), &domain.ApplicationLogin{
			ProjectID: projectID, ApplicationID: mobile.ID, Login: "main", Origins: []string{},
		}))
		of, err := d.stmts.GetApplicationLoginOfOrigin(t.Context(), projectID, appOrigin)
		require.NoError(t, err)
		assert.Equal(t, web.ID, of.ApplicationID)
		assert.Equal(t, web.Slug, of.Slug)
		assert.Equal(t, "main", of.Login)
		_, err = d.stmts.GetApplicationLoginOfOrigin(t.Context(), projectID, wwwOrigin)
		require.ErrorIs(t, err, new(database.NoRowFoundError))

		// Choosing another Login replaces the settings, with no new version.
		require.NoError(t, d.stmts.SetApplicationLogin(t.Context(), &domain.ApplicationLogin{
			ProjectID: projectID, ApplicationID: web.ID, Login: "backoffice", Origins: []string{appOrigin, wwwOrigin},
		}))
		of, err = d.stmts.GetApplicationLogin(t.Context(), projectID, web.ID)
		require.NoError(t, err)
		assert.Equal(t, "backoffice", of.Login)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, of.Origins)
		all, err := d.stmts.ListApplicationLogins(t.Context(), projectID)
		require.NoError(t, err)
		require.Len(t, all, 2)

		got, err := d.stmts.GetLogin(t.Context(), projectID, "main")
		require.NoError(t, err)
		assert.Equal(t, []string{"main-login"}, got.Flows)
		logins, err := d.stmts.ListLogins(t.Context(), projectID)
		require.NoError(t, err)
		require.Len(t, logins, 2)
		assert.Equal(t, "backoffice", logins[0].Slug)
		_, err = d.stmts.GetLogin(t.Context(), projectID, "missing")
		require.ErrorIs(t, err, new(database.NoRowFoundError))
		require.ErrorIs(t, d.stmts.CreateLogin(t.Context(), &domain.Login{
			ProjectID: projectID, Slug: "main", Flows: []string{}, CreatedAt: now,
		}), new(database.UniqueError))
	})
}
