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

// Two Logins on two origins serve different releases at the same time: each
// origin answers with the newest deployment made to its own Login's origins,
// while the live view serves only the project's newest primary deployment.
func TestLoginStatements_TwoLoginsServeDifferentReleases(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		addPrimaryOrigins(t, d.stmts, projectID, appOrigin, wwwOrigin)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})
		relC := createRelease(t, d.stmts, projectID, "0003", domain.ReleaseMetadata{})
		now := time.Now().UTC()
		for slug, origin := range map[string]string{"main": appOrigin, "backoffice": wwwOrigin} {
			require.NoError(t, d.stmts.CreateLogin(t.Context(), &domain.Login{
				ProjectID: projectID, Slug: slug, Origins: []string{origin}, Flows: []string{slug + "-login"}, CreatedAt: now,
			}))
		}

		// A Login nobody updated serves nothing, whatever is deployed to both origins.
		deploy(t, d.stmts, projectID, relC.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		_, _, err := d.stmts.GetLoginDeploymentOfOrigin(t.Context(), projectID, appOrigin)
		require.ErrorIs(t, err, new(database.NoRowFoundError))

		main := deploy(t, d.stmts, projectID, relA.ID, []string{appOrigin}, deployArgs{})
		backoffice := deploy(t, d.stmts, projectID, relB.ID, []string{wwwOrigin}, deployArgs{})

		dep, rel, err := d.stmts.GetLoginDeploymentOfOrigin(t.Context(), projectID, appOrigin)
		require.NoError(t, err)
		assert.Equal(t, main.ID, dep.ID)
		assert.Equal(t, relA.ID, rel.ID)
		assert.Equal(t, []string{appOrigin}, dep.Origins())
		dep, rel, err = d.stmts.GetLoginDeploymentOfOrigin(t.Context(), projectID, wwwOrigin)
		require.NoError(t, err)
		assert.Equal(t, backoffice.ID, dep.ID)
		assert.Equal(t, relB.ID, rel.ID)

		dep, rel, err = d.stmts.GetLoginDeployment(t.Context(), projectID, "main")
		require.NoError(t, err)
		assert.Equal(t, main.ID, dep.ID)
		assert.Equal(t, relA.ID, rel.ID)

		// The live view is unchanged: the older Login's origin serves nothing there.
		_, err = d.stmts.GetLiveDeployment(t.Context(), projectID, appOrigin, time.Now())
		require.ErrorIs(t, err, new(database.NoRowFoundError))

		// An origin no Login lists serves nothing.
		_, _, err = d.stmts.GetLoginDeploymentOfOrigin(t.Context(), projectID, gitOrigin)
		require.ErrorIs(t, err, new(database.NoRowFoundError))

		got, err := d.stmts.GetLogin(t.Context(), projectID, "main")
		require.NoError(t, err)
		assert.Equal(t, []string{appOrigin}, got.Origins)
		assert.Equal(t, []string{"main-login"}, got.Flows)
		all, err := d.stmts.ListLogins(t.Context(), projectID)
		require.NoError(t, err)
		require.Len(t, all, 2)
		assert.Equal(t, "backoffice", all[0].Slug)
		_, err = d.stmts.GetLogin(t.Context(), projectID, "missing")
		require.ErrorIs(t, err, new(database.NoRowFoundError))
		require.ErrorIs(t, d.stmts.CreateLogin(t.Context(), &domain.Login{
			ProjectID: projectID, Slug: "main", Origins: []string{gitOrigin}, Flows: []string{}, CreatedAt: now,
		}), new(database.UniqueError))
	})
}
