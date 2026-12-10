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

func TestTrustedIssuerStatements_UseAssertionJTI(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		now := time.Now().UTC().Truncate(time.Microsecond)
		issuer := "https://issuer.example/" + projectID
		hash := func(c byte) string {
			b := make([]byte, 64)
			for i := range b {
				b[i] = c
			}
			return string(b)
		}

		used, err := d.stmts.UseAssertionJTI(t.Context(), projectID, issuer, hash('a'), now.Add(time.Minute), now)
		require.NoError(t, err)
		assert.True(t, used, "a new jti")
		used, err = d.stmts.UseAssertionJTI(t.Context(), projectID, issuer, hash('a'), now.Add(time.Minute), now)
		require.NoError(t, err)
		assert.False(t, used, "the same jti again")
		used, err = d.stmts.UseAssertionJTI(t.Context(), projectID, issuer+"/other", hash('a'), now.Add(time.Minute), now)
		require.NoError(t, err)
		assert.True(t, used, "a jti is per issuer")

		used, err = d.stmts.UseAssertionJTI(t.Context(), projectID, issuer, hash('b'), now.Add(time.Minute), now.Add(2*time.Minute))
		require.NoError(t, err)
		assert.True(t, used)
		used, err = d.stmts.UseAssertionJTI(t.Context(), projectID, issuer, hash('a'), now.Add(3*time.Minute), now.Add(2*time.Minute))
		require.NoError(t, err)
		assert.True(t, used, "an expired record is forgotten")
	})
}

func TestDelegationStatements_RevokeIssuerDelegations(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		create := func(kind domain.DelegationType, issuer string) *domain.Delegation {
			delegation := &domain.Delegation{
				ProjectID: projectID, Type: kind, UserID: consentUser, ClientID: "client_agent", Grantor: consentUser,
				Resource: delegationAPI, Scopes: []string{}, ExpiresAt: expires, Issuer: issuer,
			}
			require.NoError(t, d.stmts.CreateDelegation(t.Context(), delegation))
			return delegation
		}
		const claude = "https://identity.anthropic.com/issuers/abc"
		first := create(domain.DelegationTypeIDJAG, claude)
		second := create(domain.DelegationTypeIDJAG, claude)
		other := create(domain.DelegationTypeIDJAG, "https://acme.okta.com")
		consent := create(domain.DelegationTypeConsent, "")

		revoked, err := d.stmts.RevokeIssuerDelegations(t.Context(), projectID, claude, authRequestNow(), domain.DelegationRevokedReasonIssuerDisabled)
		require.NoError(t, err)
		ids := []string{}
		for _, delegation := range revoked {
			ids = append(ids, delegation.ID)
			assert.Equal(t, domain.DelegationRevokedReasonIssuerDisabled, delegation.RevokedReason)
		}
		assert.ElementsMatch(t, []string{first.ID, second.ID}, ids)

		for _, kept := range []*domain.Delegation{other, consent} {
			got, err := d.stmts.GetDelegation(t.Context(), projectID, kept.ID)
			require.NoError(t, err)
			assert.Nil(t, got.RevokedAt)
		}
		revoked, err = d.stmts.RevokeIssuerDelegations(t.Context(), projectID, claude, authRequestNow(), domain.DelegationRevokedReasonIssuerDisabled)
		require.NoError(t, err)
		assert.Empty(t, revoked, "nothing left to revoke")
	})
}
