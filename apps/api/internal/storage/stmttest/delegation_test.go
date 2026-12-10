//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	delegationAPI    = "https://zitadel.example/api/v1/mcp"
	delegationIssuer = "https://identity.anthropic.com/issuers/abc"
)

func createDelegation(t *testing.T, d dialect, projectID, userID, clientID, issuer string, expiresAt time.Time) *domain.Delegation {
	t.Helper()
	delegation := &domain.Delegation{
		ProjectID: projectID,
		Type:      domain.DelegationTypeIDJAG,
		UserID:    userID,
		ClientID:  clientID,
		Grantor:   userID,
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
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		created := createDelegation(t, d, projectID, consentUser, "client_agent", delegationIssuer, expires)

		assert.True(t, domain.PrefixDelegation.Matches(created.ID), "id %q is not dlg_-prefixed", created.ID)
		assert.False(t, created.CreatedAt.IsZero())

		got, err := d.stmts.GetDelegation(t.Context(), projectID, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created.ID, got.ID)
		assert.Equal(t, domain.DelegationTypeIDJAG, got.Type)
		assert.Equal(t, consentUser, got.UserID)
		assert.Equal(t, "client_agent", got.ClientID)
		assert.Equal(t, consentUser, got.Grantor)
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
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		target := createDelegation(t, d, projectID, consentUser, "client_agent", delegationIssuer, expires)
		beside := createDelegation(t, d, projectID, consentUser, "client_agent", delegationIssuer, expires)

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

func TestDelegationStatements_RevokeIssuerDelegations(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		first := createDelegation(t, d, projectID, consentUser, "client_agent", delegationIssuer, expires)
		second := createDelegation(t, d, projectID, consentOther, "client_agent", delegationIssuer, expires)
		done := createDelegation(t, d, projectID, consentUser, "client_agent", delegationIssuer, expires)
		other := createDelegation(t, d, projectID, consentUser, "client_agent", "https://acme.okta.com", expires)
		_, _, err := d.stmts.RevokeDelegation(t.Context(), projectID, done.ID, authRequestNow(), domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)

		revoked, err := d.stmts.RevokeIssuerDelegations(t.Context(), projectID, delegationIssuer, authRequestNow().Add(time.Minute), domain.DelegationRevokedReasonIssuerDisabled)
		require.NoError(t, err)
		ids := []string{}
		for _, delegation := range revoked {
			ids = append(ids, delegation.ID)
			assert.Equal(t, domain.DelegationRevokedReasonIssuerDisabled, delegation.RevokedReason)
			assert.NotNil(t, delegation.RevokedAt)
		}
		assert.ElementsMatch(t, []string{first.ID, second.ID}, ids, "the issuer's delegations not yet revoked")

		got, err := d.stmts.GetDelegation(t.Context(), projectID, done.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.DelegationRevokedReasonAdmin, got.RevokedReason, "one revoked before keeps its revocation")
		got, err = d.stmts.GetDelegation(t.Context(), projectID, other.ID)
		require.NoError(t, err)
		assert.Nil(t, got.RevokedAt, "another issuer's delegation is untouched")

		revoked, err = d.stmts.RevokeIssuerDelegations(t.Context(), projectID, delegationIssuer, authRequestNow(), domain.DelegationRevokedReasonIssuerDisabled)
		require.NoError(t, err)
		assert.Empty(t, revoked, "nothing left to revoke")
	})
}

func TestDelegationStatements_List(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		now := authRequestNow()
		live := now.Add(time.Hour)
		a := createDelegation(t, d, projectID, consentUser, "client_web", delegationIssuer, live)
		b := createDelegation(t, d, projectID, consentUser, "client_agent", delegationIssuer, live)
		c := createDelegation(t, d, projectID, consentOther, "client_agent", "https://acme.okta.com", now.Add(-time.Minute))
		e := createDelegation(t, d, projectID, consentOther, "client_agent", delegationIssuer, live)
		_, _, err := d.stmts.RevokeDelegation(t.Context(), projectID, e.ID, now, domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)

		ids := func(filter domain.DelegationFilter) []string {
			t.Helper()
			filter.ProjectID = projectID
			filter.Now = now
			var out []string
			after := ""
			for {
				page, err := d.stmts.ListDelegations(t.Context(), filter, after, 1)
				require.NoError(t, err)
				if len(page) == 0 {
					return out
				}
				for _, delegation := range page {
					out = append(out, delegation.ID)
					after = delegation.ID
				}
			}
		}
		active, inactive := true, false
		sorted := func(in ...string) []string {
			slices.Sort(in)
			return in
		}
		assert.Equal(t, sorted(a.ID, b.ID, c.ID, e.ID), ids(domain.DelegationFilter{}), "pages of one walk every delegation in id order")
		assert.Equal(t, sorted(a.ID, b.ID), ids(domain.DelegationFilter{UserID: consentUser}))
		assert.Equal(t, sorted(b.ID, c.ID, e.ID), ids(domain.DelegationFilter{ClientID: "client_agent"}))
		assert.Equal(t, sorted(a.ID, b.ID, e.ID), ids(domain.DelegationFilter{Issuer: delegationIssuer}))
		assert.Equal(t, sorted(a.ID, b.ID, c.ID, e.ID), ids(domain.DelegationFilter{Type: domain.DelegationTypeIDJAG}))
		assert.Equal(t, sorted(a.ID, b.ID), ids(domain.DelegationFilter{Active: &active}))
		assert.Equal(t, sorted(c.ID, e.ID), ids(domain.DelegationFilter{Active: &inactive}), "expired and revoked are inactive")
		assert.Empty(t, ids(domain.DelegationFilter{Resource: "https://other.example"}))
	})
}

// Deleting the user deletes the delegations that act for them.
func TestDelegationStatements_UserDeleteCascades(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		delegation := createDelegation(t, d, projectID, consentOther, "client_agent", delegationIssuer, authRequestNow().Add(time.Hour))
		require.NoError(t, d.stmts.DeleteUserByID(t.Context(), projectID, consentOther))
		_, err := d.stmts.GetDelegation(t.Context(), projectID, delegation.ID)
		_, missing := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, missing, "the user's delegation went with them: %v", err)
	})
}
