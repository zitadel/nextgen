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

const delegationAPI = "https://shop.example/mcp"

func createDelegation(t *testing.T, d dialect, projectID string, kind domain.DelegationType, userID, clientID, parentID string, expiresAt time.Time) *domain.Delegation {
	t.Helper()
	delegation := &domain.Delegation{
		ProjectID: projectID,
		Type:      kind,
		UserID:    userID,
		ClientID:  clientID,
		Grantor:   userID,
		ParentID:  parentID,
		Resource:  delegationAPI,
		Scopes:    []string{"orders.read", "refunds.write"},
		SessionID: "sess_1",
		ExpiresAt: expiresAt,
	}
	require.NoError(t, d.stmts.CreateDelegation(t.Context(), delegation))
	return delegation
}

func TestDelegationStatements_CreateAndGet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		created := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentUser, "client_agent", "", expires)

		assert.True(t, domain.PrefixDelegation.Matches(created.ID), "id %q is not dlg_-prefixed", created.ID)
		assert.False(t, created.CreatedAt.IsZero())

		got, err := d.stmts.GetDelegation(t.Context(), projectID, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created.ID, got.ID)
		assert.Equal(t, domain.DelegationTypeExchange, got.Type)
		assert.Equal(t, consentUser, got.UserID)
		assert.Equal(t, "client_agent", got.ClientID)
		assert.Equal(t, consentUser, got.Grantor)
		assert.Empty(t, got.ParentID)
		assert.Equal(t, delegationAPI, got.Resource)
		assert.Equal(t, []string{"orders.read", "refunds.write"}, got.Scopes)
		assert.Equal(t, "sess_1", got.SessionID)
		assert.True(t, expires.Equal(got.ExpiresAt))
		assert.Nil(t, got.RevokedAt)
		assert.Empty(t, got.RevokedReason)

		_, err = d.stmts.GetDelegation(t.Context(), projectID, "dlg_unknown")
		_, missing := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, missing, "an unknown delegation is no row: %v", err)
	})
}

// A revoke reaches every delegation whose parent chain leads to the one
// revoked, and nothing beside it; a second revoke revokes nothing.
func TestDelegationStatements_RevokeChain(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		root := createDelegation(t, d, projectID, domain.DelegationTypeConsent, consentUser, "client_web", "", expires)
		child := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentUser, "client_agent", root.ID, expires)
		grandchild := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentUser, "client_sub", child.ID, expires)
		beside := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentUser, "client_agent", "", expires)

		now := authRequestNow()
		revoked, err := d.stmts.RevokeDelegations(t.Context(), projectID, child.ID, now, domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)
		reasons := map[string]string{}
		for _, delegation := range revoked {
			require.NotNil(t, delegation.RevokedAt)
			assert.True(t, now.Equal(*delegation.RevokedAt))
			reasons[delegation.ID] = delegation.RevokedReason
		}
		assert.Equal(t, map[string]string{
			child.ID:      domain.DelegationRevokedReasonAdmin,
			grandchild.ID: domain.DelegationRevokedReasonParent,
		}, reasons)

		for id, active := range map[string]bool{root.ID: true, child.ID: false, grandchild.ID: false, beside.ID: true} {
			got, err := d.stmts.GetDelegation(t.Context(), projectID, id)
			require.NoError(t, err)
			assert.Equal(t, active, got.Active(now), id)
		}

		again, err := d.stmts.RevokeDelegations(t.Context(), projectID, child.ID, now.Add(time.Minute), domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)
		assert.Empty(t, again, "a revoked chain stays revoked as it was")

		err = d.stmts.UpdateDelegation(t.Context(), &domain.Delegation{ProjectID: projectID, ID: child.ID, ExpiresAt: expires})
		_, missing := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, missing, "a revoked delegation is not updated: %v", err)
	})
}

func TestDelegationStatements_RevokeUserDelegations(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		root := createDelegation(t, d, projectID, domain.DelegationTypeConsent, consentUser, "client_web", "", expires)
		child := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentUser, "client_agent", root.ID, expires)
		done := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentUser, "client_sub", "", expires)
		_, err := d.stmts.RevokeDelegations(t.Context(), projectID, done.ID, authRequestNow(), domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)

		now := authRequestNow().Add(time.Minute)
		revoked, err := d.stmts.RevokeUserDelegations(t.Context(), projectID, consentUser, now, domain.AuthTokenRevokedReasonUserDeleted)
		require.NoError(t, err)
		ids := []string{}
		for _, delegation := range revoked {
			ids = append(ids, delegation.ID)
			assert.Equal(t, domain.AuthTokenRevokedReasonUserDeleted, delegation.RevokedReason)
		}
		assert.ElementsMatch(t, []string{root.ID, child.ID}, ids, "every delegation of the user not yet revoked")

		got, err := d.stmts.GetDelegation(t.Context(), projectID, done.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.DelegationRevokedReasonAdmin, got.RevokedReason, "one revoked before keeps its revocation")
	})
}

func TestDelegationStatements_Update(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		delegation := createDelegation(t, d, projectID, domain.DelegationTypeConsent, consentUser, "client_web", "", expires)

		later := expires.Add(time.Hour)
		require.NoError(t, d.stmts.UpdateDelegation(t.Context(), &domain.Delegation{
			ProjectID: projectID,
			ID:        delegation.ID,
			Scopes:    []string{"orders.read"},
			SessionID: "sess_2",
			ExpiresAt: later,
		}))
		got, err := d.stmts.GetDelegation(t.Context(), projectID, delegation.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{"orders.read"}, got.Scopes)
		assert.Equal(t, "sess_2", got.SessionID)
		assert.True(t, later.Equal(got.ExpiresAt))
	})
}

func TestDelegationStatements_List(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		now := authRequestNow()
		live := now.Add(time.Hour)
		a := createDelegation(t, d, projectID, domain.DelegationTypeConsent, consentUser, "client_web", "", live)
		b := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentUser, "client_agent", a.ID, live)
		c := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentOther, "client_agent", "", now.Add(-time.Minute))
		e := createDelegation(t, d, projectID, domain.DelegationTypeExchange, consentOther, "client_agent", "", live)
		_, err := d.stmts.RevokeDelegations(t.Context(), projectID, e.ID, now, domain.DelegationRevokedReasonAdmin)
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
		assert.Equal(t, []string{a.ID}, ids(domain.DelegationFilter{Type: domain.DelegationTypeConsent}))
		assert.Equal(t, sorted(a.ID, b.ID), ids(domain.DelegationFilter{Active: &active}))
		assert.Equal(t, sorted(c.ID, e.ID), ids(domain.DelegationFilter{Active: &inactive}), "expired and revoked are inactive")
		assert.Empty(t, ids(domain.DelegationFilter{Resource: "https://other.example"}))
	})
}

// A consent names the delegation it is, and a second answer may name
// another.
func TestConsentStatements_DelegationID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		at := authRequestNow()
		consent := domain.Consent{
			ProjectID:    projectID,
			UserID:       consentUser,
			ClientID:     "client_1",
			Resource:     consentAPI,
			Scopes:       []string{"user.read"},
			ClientDigest: "digest_1",
			SessionID:    "sess_1",
			DelegationID: "dlg_first",
			UpdatedAt:    at,
			ExpiresAt:    at.Add(domain.ConsentTTL),
		}
		require.NoError(t, d.stmts.PutConsent(t.Context(), &consent))
		got, err := d.stmts.GetConsent(t.Context(), projectID, consentUser, "client_1", consentAPI)
		require.NoError(t, err)
		assert.Equal(t, "dlg_first", got.DelegationID)

		consent.DelegationID = "dlg_second"
		consent.ID = ""
		require.NoError(t, d.stmts.PutConsent(t.Context(), &consent))
		got, err = d.stmts.GetConsent(t.Context(), projectID, consentUser, "client_1", consentAPI)
		require.NoError(t, err)
		assert.Equal(t, "dlg_second", got.DelegationID)
	})
}

// A delegation keeps the login config version it was given under and, for
// an ID-JAG, its issuer and connection; an undo lists the version's
// delegations not revoked yet, and an update moves one to a new version.
func TestDelegationStatements_LoginConfigVersion(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		expires := authRequestNow().Add(time.Hour)
		create := func(version string) *domain.Delegation {
			delegation := &domain.Delegation{
				ProjectID: projectID, Type: domain.DelegationTypeConsent, UserID: consentUser,
				ClientID: "client_web", Grantor: consentUser, Resource: delegationAPI,
				Scopes: []string{"orders.read"}, ExpiresAt: expires, LoginConfigVersion: version,
			}
			require.NoError(t, d.stmts.CreateDelegation(t.Context(), delegation))
			return delegation
		}
		first := create("rel_1")
		revoked := create("rel_1")
		other := create("rel_2")
		_, err := d.stmts.RevokeDelegations(t.Context(), projectID, revoked.ID, authRequestNow(), domain.DelegationRevokedReasonAdmin)
		require.NoError(t, err)

		assertIDs := func(version string, want ...string) {
			t.Helper()
			listed, err := d.stmts.ListDelegationsByLoginConfigVersion(t.Context(), projectID, version)
			require.NoError(t, err)
			ids := make([]string, 0, len(listed))
			for _, delegation := range listed {
				ids = append(ids, delegation.ID)
			}
			assert.ElementsMatch(t, want, ids, "version %s", version)
		}
		assertIDs("rel_1", first.ID)
		assertIDs("rel_2", other.ID)
		assertIDs("rel_3")

		first.LoginConfigVersion = "rel_3"
		require.NoError(t, d.stmts.UpdateDelegation(t.Context(), first))
		assertIDs("rel_1")
		assertIDs("rel_3", first.ID)

		jag := &domain.Delegation{
			ProjectID: projectID, Type: domain.DelegationTypeIDJAG, UserID: consentUser,
			ClientID: "https://claude.ai/oauth/mcp-oauth-client-metadata", Grantor: consentUser,
			Resource: delegationAPI, Scopes: []string{}, ExpiresAt: expires,
			Issuer: "https://identity.anthropic.com/issuers/abc", IDPID: "idp_1",
		}
		require.NoError(t, d.stmts.CreateDelegation(t.Context(), jag))
		got, err := d.stmts.GetDelegation(t.Context(), projectID, jag.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.DelegationTypeIDJAG, got.Type)
		assert.Equal(t, "https://identity.anthropic.com/issuers/abc", got.Issuer)
		assert.Equal(t, "idp_1", got.IDPID)
		assert.Empty(t, got.LoginConfigVersion)
	})
}
