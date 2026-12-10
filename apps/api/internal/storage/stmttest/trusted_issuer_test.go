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
		_, err = d.stmts.GetTeamTrustedIssuerByIssuer(t.Context(), projectID, issuer)
		assert.ErrorAs(t, err, new(*database.NoRowFoundError))

		put := &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: teamID, Issuer: issuer, Enabled: true, UpdatedAt: at}
		require.NoError(t, d.stmts.PutTeamTrustedIssuer(t.Context(), put))
		assert.WithinDuration(t, at, put.CreatedAt, time.Microsecond)

		byIssuer, err := d.stmts.GetTeamTrustedIssuerByIssuer(t.Context(), projectID, issuer)
		require.NoError(t, err)
		assert.Equal(t, teamID, byIssuer.TeamID)
		assert.True(t, byIssuer.Enabled)

		later := at.Add(time.Minute)
		require.NoError(t, d.stmts.PutTeamTrustedIssuer(t.Context(), &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: teamID, Issuer: issuer, UpdatedAt: later}))
		byTeam, err := d.stmts.GetTeamTrustedIssuer(t.Context(), projectID, teamID)
		require.NoError(t, err)
		assert.False(t, byTeam.Enabled)
		assert.WithinDuration(t, at, byTeam.CreatedAt, time.Microsecond, "created_at is kept")
		assert.WithinDuration(t, later, byTeam.UpdatedAt, time.Microsecond)

		err = d.stmts.PutTeamTrustedIssuer(t.Context(), &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: otherTeamID, Issuer: issuer, Enabled: true, UpdatedAt: at})
		assert.ErrorAs(t, err, new(*database.UniqueError), "an issuer is trusted by one team of a project")
	})
}
