//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	delegationAPI    = "https://zitadel.example/api/v1/mcp"
	delegationIssuer = "https://identity.anthropic.com/issuers/abc"
)

// ensureDelegationTeams is ensureConsentUsers with two teams of the
// project, which the delegations name.
func ensureDelegationTeams(t *testing.T, d dialect) (projectID, teamID, otherTeamID string) {
	t.Helper()
	projectID = ensureConsentUsers(t, d)
	teamID, otherTeamID = uniqueTeamID(t), uniqueTeamID(t)
	require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
	require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, otherTeamID)))
	return projectID, teamID, otherTeamID
}

func createDelegation(t *testing.T, d dialect, projectID, teamID, userID, clientID, issuer string, expiresAt time.Time) *domain.Delegation {
	t.Helper()
	delegation := &domain.Delegation{
		ProjectID: projectID,
		Type:      domain.DelegationTypeIDJAG,
		UserID:    userID,
		ClientID:  clientID,
		Grantor:   userID,
		TeamID:    teamID,
		Resource:  delegationAPI,
		Scopes:    []string{"project.read", "user.read"},
		Issuer:    issuer,
		ExpiresAt: expiresAt,
	}
	require.NoError(t, d.stmts.CreateDelegation(t.Context(), delegation))
	return delegation
}

func TestDelegationStatements_CreateAndGet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, teamID, _ := ensureDelegationTeams(t, d)
		expires := authRequestNow().Add(time.Hour)
		created := createDelegation(t, d, projectID, teamID, consentUser, "client_agent", delegationIssuer, expires)

		assert.True(t, domain.PrefixDelegation.Matches(created.ID), "id %q is not dlg_-prefixed", created.ID)
		assert.False(t, created.CreatedAt.IsZero())

		got, err := d.stmts.GetDelegation(t.Context(), projectID, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created.ID, got.ID)
		assert.Equal(t, domain.DelegationTypeIDJAG, got.Type)
		assert.Equal(t, consentUser, got.UserID)
		assert.Equal(t, "client_agent", got.ClientID)
		assert.Equal(t, consentUser, got.Grantor)
		assert.Equal(t, teamID, got.TeamID)
		assert.Equal(t, delegationAPI, got.Resource)
		assert.Equal(t, []string{"project.read", "user.read"}, got.Scopes)
		assert.Equal(t, delegationIssuer, got.Issuer)
		assert.True(t, expires.Equal(got.ExpiresAt))
		assert.Nil(t, got.RevokedAt)
		assert.Empty(t, got.RevokedReason)

		_, err = d.stmts.GetDelegation(t.Context(), projectID, "dlg_unknown")
		_, missing := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, missing, "an unknown delegation is no row: %v", err)
	})
}

// A revoke revokes the one delegation; a second keeps the first revocation
// and says it revoked nothing.
func TestDelegationStatements_Revoke(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, teamID, _ := ensureDelegationTeams(t, d)
		expires := authRequestNow().Add(time.Hour)
		target := createDelegation(t, d, projectID, teamID, consentUser, "client_agent", delegationIssuer, expires)
		beside := createDelegation(t, d, projectID, teamID, consentUser, "client_agent", delegationIssuer, expires)

		now := authRequestNow()
		revoked, changed, err := d.stmts.RevokeDelegation(t.Context(), projectID, target.ID, now, domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)
		assert.True(t, changed)
		require.NotNil(t, revoked.RevokedAt)
		assert.True(t, now.Equal(*revoked.RevokedAt))
		assert.Equal(t, domain.DelegationRevokedReasonAdmin, revoked.RevokedReason)
		assert.False(t, revoked.Active(now))

		again, changed, err := d.stmts.RevokeDelegation(t.Context(), projectID, target.ID, now.Add(time.Minute), domain.DelegationRevokedReasonIssuerDisabled)
		require.NoError(t, err)
		assert.False(t, changed, "a revoked delegation stays revoked as it was")
		require.NotNil(t, again.RevokedAt)
		assert.True(t, now.Equal(*again.RevokedAt))
		assert.Equal(t, domain.DelegationRevokedReasonAdmin, again.RevokedReason)

		got, err := d.stmts.GetDelegation(t.Context(), projectID, beside.ID)
		require.NoError(t, err)
		assert.True(t, got.Active(now), "the one beside it is untouched")

		_, _, err = d.stmts.RevokeDelegation(t.Context(), projectID, "dlg_unknown", now, domain.DelegationRevokedReasonAdmin)
		_, missing := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, missing, "an unknown delegation is no row: %v", err)
	})
}

// Two revokes of one delegation at once: the second waits for the first to
// commit, then answers the delegation as the first left it, and that it
// revoked nothing. SQLite runs one writer at a time, so only Postgres can
// overlap them.
func TestDelegationStatements_ConcurrentRevoke(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		if d.name != "postgres" {
			t.Skip("only Postgres runs two writers at once")
		}
		projectID, teamID, _ := ensureDelegationTeams(t, d)
		target := createDelegation(t, d, projectID, teamID, consentUser, "client_agent", delegationIssuer, authRequestNow().Add(time.Hour))
		first := authRequestNow()

		type answer struct {
			delegation *domain.Delegation
			revoked    bool
			err        error
		}
		second := make(chan answer, 1)
		err := d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			_, revoked, err := tx.Statements().RevokeDelegation(ctx, projectID, target.ID, first, domain.DelegationRevokedReasonAdmin)
			if err != nil || !revoked {
				return fmt.Errorf("first revoke: revoked %v: %w", revoked, err)
			}
			go func() {
				delegation, revoked, err := d.stmts.RevokeDelegation(context.Background(), projectID, target.ID, first.Add(time.Minute), domain.DelegationRevokedReasonIssuerDisabled)
				second <- answer{delegation, revoked, err}
			}()
			select {
			case got := <-second:
				return fmt.Errorf("the second revoke did not wait for the first: %+v", got)
			case <-time.After(200 * time.Millisecond):
				return nil
			}
		})
		require.NoError(t, err)

		got := <-second
		require.NoError(t, got.err)
		assert.False(t, got.revoked, "the second revoke revoked nothing")
		require.NotNil(t, got.delegation.RevokedAt, "it answers the delegation as the first left it")
		assert.True(t, first.Equal(*got.delegation.RevokedAt))
		assert.Equal(t, domain.DelegationRevokedReasonAdmin, got.delegation.RevokedReason)
	})
}

func TestDelegationStatements_RevokeTeamDelegations(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, teamID, otherTeamID := ensureDelegationTeams(t, d)
		expires := authRequestNow().Add(time.Hour)
		mine := createDelegation(t, d, projectID, teamID, consentUser, "client_agent", delegationIssuer, expires)
		theirs := createDelegation(t, d, projectID, teamID, consentOther, "client_agent", delegationIssuer, expires)
		done := createDelegation(t, d, projectID, teamID, consentUser, "client_agent", delegationIssuer, expires)
		elsewhere := createDelegation(t, d, projectID, otherTeamID, consentUser, "client_agent", "https://acme.okta.com", expires)
		expired := createDelegation(t, d, projectID, teamID, consentOther, "client_agent", delegationIssuer, authRequestNow().Add(-time.Minute))
		_, _, err := d.stmts.RevokeDelegation(t.Context(), projectID, done.ID, authRequestNow(), domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)
		revokedIDs := func(revoked []*domain.Delegation, reason string) []string {
			t.Helper()
			ids := []string{}
			for _, delegation := range revoked {
				ids = append(ids, delegation.ID)
				assert.Equal(t, reason, delegation.RevokedReason)
				assert.NotNil(t, delegation.RevokedAt)
			}
			return ids
		}

		revoked, err := d.stmts.RevokeTeamDelegations(t.Context(), projectID, teamID, consentUser, authRequestNow(), domain.DelegationRevokedReasonMemberRemoved)
		require.NoError(t, err)
		assert.Equal(t, []string{mine.ID}, revokedIDs(revoked, domain.DelegationRevokedReasonMemberRemoved), "one member's delegations on the team")

		revoked, err = d.stmts.RevokeTeamDelegations(t.Context(), projectID, teamID, "", authRequestNow().Add(time.Minute), domain.DelegationRevokedReasonIssuerDisabled)
		require.NoError(t, err)
		assert.Equal(t, []string{theirs.ID}, revokedIDs(revoked, domain.DelegationRevokedReasonIssuerDisabled), "the team's delegations not yet revoked")

		got, err := d.stmts.GetDelegation(t.Context(), projectID, done.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.DelegationRevokedReasonAdmin, got.RevokedReason, "one revoked before keeps its revocation")
		got, err = d.stmts.GetDelegation(t.Context(), projectID, elsewhere.ID)
		require.NoError(t, err)
		assert.Nil(t, got.RevokedAt, "another team's delegation is untouched")
		got, err = d.stmts.GetDelegation(t.Context(), projectID, expired.ID)
		require.NoError(t, err)
		assert.Nil(t, got.RevokedAt, "one that expired ended on its own and is left as it is")

		revoked, err = d.stmts.RevokeTeamDelegations(t.Context(), projectID, teamID, "", authRequestNow(), domain.DelegationRevokedReasonTeamDeactivated)
		require.NoError(t, err)
		assert.Empty(t, revoked, "nothing left to revoke")
	})
}

func TestDelegationStatements_List(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, teamID, otherTeamID := ensureDelegationTeams(t, d)
		now := authRequestNow()
		live := now.Add(time.Hour)
		a := createDelegation(t, d, projectID, teamID, consentUser, "client_web", delegationIssuer, live)
		b := createDelegation(t, d, projectID, teamID, consentUser, "client_agent", delegationIssuer, live)
		c := createDelegation(t, d, projectID, otherTeamID, consentOther, "client_agent", "https://acme.okta.com", now.Add(-time.Minute))
		e := createDelegation(t, d, projectID, teamID, consentOther, "client_agent", delegationIssuer, live)
		_, _, err := d.stmts.RevokeDelegation(t.Context(), projectID, e.ID, now, domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)

		col := database.Col[domain.DelegationField]
		inProject := database.Equal(col(domain.DelegationFieldProjectID), projectID)
		activeAt := database.And[domain.DelegationField](
			database.Equal(col(domain.DelegationFieldRevokedAt), nil),
			database.GreaterThan(col(domain.DelegationFieldExpiresAt), now),
		)
		// ids walks every page of one, in created_at order, then id.
		ids := func(filter database.Filter[domain.DelegationField]) []string {
			t.Helper()
			var out []string
			var cursor []byte
			for {
				page, err := d.stmts.ListDelegations(t.Context(), &database.ListOptions[domain.DelegationField]{
					Filter: database.And(inProject, filter),
					Pagination: database.Page[domain.DelegationField]{
						Limit: 1,
						OrderBy: database.OrderBy[domain.DelegationField]{
							Columns:   []database.Column[domain.DelegationField]{col(domain.DelegationFieldCreatedAt), col(domain.DelegationFieldID)},
							Direction: database.OrderAsc,
						},
						Cursor: cursor,
					},
				})
				require.NoError(t, err)
				for _, delegation := range page.Items {
					out = append(out, delegation.ID)
				}
				if len(page.NextCursor) == 0 {
					return out
				}
				cursor = page.NextCursor
			}
		}
		set := func(in ...string) []string {
			slices.Sort(in)
			return in
		}
		sorted := func(in []string) []string { return set(in...) }
		assert.Equal(t, set(a.ID, b.ID, c.ID, e.ID), sorted(ids(nil)), "pages of one walk every delegation")
		assert.Equal(t, set(a.ID, b.ID), sorted(ids(database.StringEqual(col(domain.DelegationFieldUserID), consentUser))))
		assert.Equal(t, set(b.ID, c.ID, e.ID), sorted(ids(database.StringEqual(col(domain.DelegationFieldClientID), "client_agent"))))
		assert.Equal(t, set(a.ID, b.ID, e.ID), sorted(ids(database.StringEqual(col(domain.DelegationFieldTeamID), teamID))))
		assert.Equal(t, set(a.ID, b.ID, e.ID), sorted(ids(database.StringEqual(col(domain.DelegationFieldIssuer), delegationIssuer))))
		assert.Equal(t, set(a.ID, b.ID), sorted(ids(activeAt)))
		assert.Equal(t, set(c.ID, e.ID), sorted(ids(database.Not[domain.DelegationField](activeAt))), "expired and revoked are inactive")
		assert.Empty(t, ids(database.StringEqual(col(domain.DelegationFieldResource), "https://other.example")))
	})
}

// Deleting the user deletes the delegations that act for them.
func TestDelegationStatements_UserDeleteCascades(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, teamID, _ := ensureDelegationTeams(t, d)
		delegation := createDelegation(t, d, projectID, teamID, consentOther, "client_agent", delegationIssuer, authRequestNow().Add(time.Hour))
		require.NoError(t, d.stmts.DeleteUserByID(t.Context(), projectID, consentOther))
		_, err := d.stmts.GetDelegation(t.Context(), projectID, delegation.ID)
		_, missing := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, missing, "the user's delegation went with them: %v", err)
	})
}
