//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"strings"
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

func TestTrustedIssuerStatements_GetActiveTrustedIssuerByIssuer(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		teamID := uniqueTeamID(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
		issuer := "https://identity.anthropic.com/issuers/" + teamID
		at := time.Now().UTC()
		put := func(enabled bool) {
			t.Helper()
			require.NoError(t, d.stmts.PutTeamTrustedIssuer(t.Context(), &domain.TeamTrustedIssuer{ProjectID: projectID, TeamID: teamID, Issuer: issuer, Enabled: enabled, UpdatedAt: at}))
		}

		_, err := d.stmts.GetActiveTrustedIssuerByIssuer(t.Context(), projectID, issuer)
		assert.ErrorAs(t, err, new(*database.NoRowFoundError), "no team trusts it")

		put(true)
		got, err := d.stmts.GetActiveTrustedIssuerByIssuer(t.Context(), projectID, issuer)
		require.NoError(t, err)
		assert.Equal(t, teamID, got.TeamID)
		_, err = d.stmts.GetActiveTrustedIssuerByIssuer(t.Context(), projectID, issuer+"/")
		assert.ErrorAs(t, err, new(*database.NoRowFoundError), "compared whole")
		_, err = d.stmts.GetActiveTrustedIssuerByIssuer(t.Context(), ensureProject(t, d.stmts), issuer)
		assert.ErrorAs(t, err, new(*database.NoRowFoundError), "another project's")

		put(false)
		_, err = d.stmts.GetActiveTrustedIssuerByIssuer(t.Context(), projectID, issuer)
		assert.ErrorAs(t, err, new(*database.NoRowFoundError), "turned off")

		put(true)
		_, err = d.stmts.DeactivateTeam(t.Context(), projectID, teamID)
		require.NoError(t, err)
		_, err = d.stmts.GetActiveTrustedIssuerByIssuer(t.Context(), projectID, issuer)
		assert.ErrorAs(t, err, new(*database.NoRowFoundError), "its team is not active")
	})
}

func TestTrustedIssuerStatements_LockActiveTeamMember(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		teamID := uniqueTeamID(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
		require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: projectID, TeamID: teamID, UserID: consentUser, Status: domain.MembershipStatusActive,
		}))

		require.NoError(t, d.stmts.LockActiveTeamMember(t.Context(), projectID, teamID, consentUser))
		assert.ErrorAs(t, d.stmts.LockActiveTeamMember(t.Context(), projectID, teamID, consentOther), new(*database.NoRowFoundError), "no member")
		_, err := d.stmts.UpdateTeamMembershipStatus(t.Context(), projectID, teamID, consentUser, domain.MembershipStatusRemoved)
		require.NoError(t, err)
		assert.ErrorAs(t, d.stmts.LockActiveTeamMember(t.Context(), projectID, teamID, consentUser), new(*database.NoRowFoundError), "a removed member")
	})
}

func TestTrustedIssuerStatements_UseAssertionJTI(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		issuer := "https://identity.anthropic.com/issuers/" + uniqueSuffix(t)
		now := time.Now().UTC()
		hash := func(c byte) string { return strings.Repeat(string(c), 64) }

		fresh, err := d.stmts.UseAssertionJTI(t.Context(), projectID, issuer, hash('a'), now.Add(time.Minute), now)
		require.NoError(t, err)
		assert.True(t, fresh)
		fresh, err = d.stmts.UseAssertionJTI(t.Context(), projectID, issuer, hash('a'), now.Add(time.Minute), now)
		require.NoError(t, err)
		assert.False(t, fresh, "a jti is used once")

		fresh, err = d.stmts.UseAssertionJTI(t.Context(), projectID, issuer+"/other", hash('a'), now.Add(time.Minute), now)
		require.NoError(t, err)
		assert.True(t, fresh, "per issuer")

		// Once the record has expired, using any jti of the issuer deletes it.
		later := now.Add(2 * time.Minute)
		fresh, err = d.stmts.UseAssertionJTI(t.Context(), projectID, issuer, hash('b'), later.Add(time.Minute), later)
		require.NoError(t, err)
		assert.True(t, fresh)
		fresh, err = d.stmts.UseAssertionJTI(t.Context(), projectID, issuer, hash('a'), later.Add(time.Minute), later)
		require.NoError(t, err)
		assert.True(t, fresh, "an expired record is gone; the assertion fails on its exp anyway")
	})
}
