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

func TestTrustedIssuerStatements(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		teamID, otherTeamID := uniqueTeamID(t), uniqueTeamID(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, otherTeamID)))
		at := time.Now().UTC().Truncate(time.Microsecond)
		issuer := "https://identity.anthropic.com/issuers/" + teamID

		_, err := d.stmts.GetTeamTrustedIssuer(t.Context(), projectID, teamID)
		assert.ErrorAs(t, err, new(*database.NoRowFoundError))

		put := &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: teamID, Issuer: issuer, Enabled: true, UpdatedAt: at}
		require.NoError(t, d.stmts.PutTeamTrustedIssuer(t.Context(), put))
		assert.WithinDuration(t, at, put.CreatedAt, time.Microsecond)

		byTeam, err := d.stmts.GetTeamTrustedIssuer(t.Context(), projectID, teamID)
		require.NoError(t, err)
		assert.Equal(t, issuer, byTeam.Issuer)
		assert.True(t, byTeam.Enabled)

		err = d.stmts.PutTeamTrustedIssuer(t.Context(), &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: otherTeamID, Issuer: issuer, Enabled: true, UpdatedAt: at})
		assert.ErrorAs(t, err, new(*database.UniqueError), "an issuer is enabled by one team of a project")

		later := at.Add(time.Minute)
		require.NoError(t, d.stmts.PutTeamTrustedIssuer(t.Context(), &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: teamID, Issuer: issuer, UpdatedAt: later}))
		byTeam, err = d.stmts.GetTeamTrustedIssuer(t.Context(), projectID, teamID)
		require.NoError(t, err)
		assert.False(t, byTeam.Enabled)
		assert.WithinDuration(t, at, byTeam.CreatedAt, time.Microsecond, "created_at is kept")
		assert.WithinDuration(t, later, byTeam.UpdatedAt, time.Microsecond)

		require.NoError(t, d.stmts.PutTeamTrustedIssuer(t.Context(), &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: otherTeamID, Issuer: issuer, Enabled: true, UpdatedAt: at}),
			"an issuer a team turned off is free for another")
		err = d.stmts.PutTeamTrustedIssuer(t.Context(), &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: teamID, Issuer: issuer, Enabled: true, UpdatedAt: later})
		assert.ErrorAs(t, err, new(*database.UniqueError), "and taken while the other has it on")

		deleted, err := d.stmts.DeleteTeamTrustedIssuer(t.Context(), projectID, teamID)
		require.NoError(t, err)
		assert.True(t, deleted)
		_, err = d.stmts.GetTeamTrustedIssuer(t.Context(), projectID, teamID)
		assert.ErrorAs(t, err, new(*database.NoRowFoundError))
		deleted, err = d.stmts.DeleteTeamTrustedIssuer(t.Context(), projectID, teamID)
		require.NoError(t, err)
		assert.False(t, deleted, "nothing left to delete")
	})
}

func TestTrustedIssuerStatements_LockTeamTrustedIssuer(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		teamID := uniqueTeamID(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))

		require.NoError(t, d.stmts.LockTeamTrustedIssuer(t.Context(), projectID, teamID), "an active team is locked")
		assert.ErrorAs(t, d.stmts.LockTeamTrustedIssuer(t.Context(), projectID, "team_unknown"), new(*database.NoRowFoundError))
		_, err := d.stmts.DeactivateTeam(t.Context(), projectID, teamID)
		require.NoError(t, err)
		assert.ErrorAs(t, d.stmts.LockTeamTrustedIssuer(t.Context(), projectID, teamID), new(*database.NoRowFoundError), "a deactivated team is not")
	})
}
