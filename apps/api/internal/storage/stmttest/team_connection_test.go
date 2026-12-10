//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// teamWithConnectionDocument creates a team and the identity provider
// connection its own connection points at.
func teamWithConnectionDocument(t *testing.T, stmts service.AllStatements, projectID string) (teamID, connectionID string) {
	t.Helper()
	teamID = uniqueTeamID(t)
	require.NoError(t, stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
	idp := createIDPConnection(t, stmts, projectID, domain.TeamConnectionSlug(teamID), idpConnectionDocument("https://"+teamID+".example.com"))
	return teamID, idp.ID
}

func TestTeamConnectionStatements(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("put stores the row and its domains, get reads them back three ways", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			teamID, connectionID := teamWithConnectionDocument(t, d.stmts, projectID)
			at := time.Now().UTC().Truncate(time.Microsecond)

			put := &domain.TeamConnection{
				ProjectID:    projectID,
				TeamID:       teamID,
				ConnectionID: connectionID,
				Enabled:      true,
				Domains:      []string{"b.example", "a.example"},
				ClientSecret: "jwe-1",
				UpdatedAt:    at,
			}
			require.NoError(t, d.stmts.PutTeamConnection(t.Context(), put))
			assert.True(t, put.CreatedAt.Equal(at), "a new row starts at its first write")

			byTeam, err := d.stmts.GetTeamConnection(t.Context(), projectID, teamID)
			require.NoError(t, err)
			assert.Equal(t, connectionID, byTeam.ConnectionID)
			assert.True(t, byTeam.Enabled)
			assert.Equal(t, []string{"a.example", "b.example"}, byTeam.Domains, "domains come back sorted")
			assert.Equal(t, "jwe-1", byTeam.ClientSecret)
			assert.WithinDuration(t, at, byTeam.CreatedAt, time.Microsecond)

			byConnection, err := d.stmts.GetTeamConnectionByConnectionID(t.Context(), projectID, connectionID)
			require.NoError(t, err)
			assert.Equal(t, teamID, byConnection.TeamID)

			byDomain, err := d.stmts.GetTeamConnectionByDomain(t.Context(), projectID, "b.example")
			require.NoError(t, err)
			assert.Equal(t, teamID, byDomain.TeamID)
			assert.Equal(t, []string{"a.example", "b.example"}, byDomain.Domains)
		})

		t.Run("a second put replaces the fields and the domains and keeps created_at", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			teamID, connectionID := teamWithConnectionDocument(t, d.stmts, projectID)
			first := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)

			require.NoError(t, d.stmts.PutTeamConnection(t.Context(), &domain.TeamConnection{
				ProjectID: projectID, TeamID: teamID, ConnectionID: connectionID,
				Enabled: true, Domains: []string{"old.example"}, ClientSecret: "jwe-1", UpdatedAt: first,
			}))
			second := first.Add(time.Minute)
			put := &domain.TeamConnection{
				ProjectID: projectID, TeamID: teamID, ConnectionID: connectionID,
				Enabled: false, Domains: []string{"new.example"}, ClientSecret: "jwe-2", UpdatedAt: second,
			}
			require.NoError(t, d.stmts.PutTeamConnection(t.Context(), put))
			assert.WithinDuration(t, first, put.CreatedAt, time.Microsecond)

			got, err := d.stmts.GetTeamConnection(t.Context(), projectID, teamID)
			require.NoError(t, err)
			assert.False(t, got.Enabled)
			assert.Equal(t, []string{"new.example"}, got.Domains)
			assert.Equal(t, "jwe-2", got.ClientSecret)
			assert.WithinDuration(t, first, got.CreatedAt, time.Microsecond)
			assert.WithinDuration(t, second, got.UpdatedAt, time.Microsecond)

			_, err = d.stmts.GetTeamConnectionByDomain(t.Context(), projectID, "old.example")
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "a dropped domain answers for no team")
		})

		t.Run("a domain belongs to one team of the project", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			teamA, connectionA := teamWithConnectionDocument(t, d.stmts, projectID)
			teamB, connectionB := teamWithConnectionDocument(t, d.stmts, projectID)
			at := time.Now().UTC()

			require.NoError(t, d.stmts.PutTeamConnection(t.Context(), &domain.TeamConnection{
				ProjectID: projectID, TeamID: teamA, ConnectionID: connectionA,
				Enabled: true, Domains: []string{"shared.example"}, ClientSecret: "jwe", UpdatedAt: at,
			}))
			err := d.stmts.PutTeamConnection(t.Context(), &domain.TeamConnection{
				ProjectID: projectID, TeamID: teamB, ConnectionID: connectionB,
				Enabled: true, Domains: []string{"own.example", "shared.example"}, ClientSecret: "jwe", UpdatedAt: at,
			})
			assert.ErrorIs(t, err, new(database.UniqueError))

			_, err = d.stmts.GetTeamConnection(t.Context(), projectID, teamB)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "the refused put left nothing behind")
			holder, err := d.stmts.GetTeamConnectionByDomain(t.Context(), projectID, "shared.example")
			require.NoError(t, err)
			assert.Equal(t, teamA, holder.TeamID)
		})

		t.Run("another project's domain and connection are not found", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			other := ensureProject(t, d.stmts)
			teamID, connectionID := teamWithConnectionDocument(t, d.stmts, projectID)
			require.NoError(t, d.stmts.PutTeamConnection(t.Context(), &domain.TeamConnection{
				ProjectID: projectID, TeamID: teamID, ConnectionID: connectionID,
				Enabled: true, Domains: []string{"acme.example"}, ClientSecret: "jwe", UpdatedAt: time.Now().UTC(),
			}))

			_, err := d.stmts.GetTeamConnectionByDomain(t.Context(), other, "acme.example")
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
			_, err = d.stmts.GetTeamConnectionByConnectionID(t.Context(), other, connectionID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
			_, err = d.stmts.GetTeamConnection(t.Context(), other, teamID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("list by issuer finds the project's teams that name it, in team order", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			other := ensureProject(t, d.stmts)
			const issuer = "https://acme.okta.example"
			var teams []string
			for range 2 {
				teamID, connectionID := teamWithConnectionDocument(t, d.stmts, projectID)
				require.NoError(t, d.stmts.PutTeamConnection(t.Context(), &domain.TeamConnection{
					ProjectID: projectID, TeamID: teamID, ConnectionID: connectionID, Issuer: issuer,
					Enabled: true, Domains: []string{teamID + ".example"}, ClientSecret: "jwe", UpdatedAt: time.Now().UTC(),
				}))
				teams = append(teams, teamID)
			}
			slices.Sort(teams)

			found, err := d.stmts.ListTeamConnectionsByIssuer(t.Context(), projectID, issuer)
			require.NoError(t, err)
			require.Len(t, found, 2)
			assert.Equal(t, teams, []string{found[0].TeamID, found[1].TeamID})
			assert.Equal(t, issuer, found[0].Issuer)

			none, err := d.stmts.ListTeamConnectionsByIssuer(t.Context(), other, issuer)
			require.NoError(t, err)
			assert.Empty(t, none, "another project's issuer is not listed")
		})

		t.Run("an empty secret is refused", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			teamID, connectionID := teamWithConnectionDocument(t, d.stmts, projectID)
			err := d.stmts.PutTeamConnection(t.Context(), &domain.TeamConnection{
				ProjectID: projectID, TeamID: teamID, ConnectionID: connectionID,
				Enabled: true, Domains: []string{"acme.example"}, UpdatedAt: time.Now().UTC(),
			})
			assert.ErrorIs(t, err, new(database.CheckError))
		})
	})
}
