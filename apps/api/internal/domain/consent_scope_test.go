package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestScopeAccessOf(t *testing.T) {
	t.Parallel()
	for scope, want := range map[string]domain.ScopeAccess{
		"user.read":              domain.ScopeAccessRead,
		"team_membership.read":   domain.ScopeAccessRead,
		"user.write":             domain.ScopeAccessChange,
		"grant.create":           domain.ScopeAccessChange,
		"user.set_password":      domain.ScopeAccessChange,
		"user.delete":            domain.ScopeAccessDelete,
		"offline_access":         domain.ScopeAccessOffline,
		"profile":                domain.ScopeAccessRead,
		"email":                  domain.ScopeAccessRead,
		"address":                domain.ScopeAccessRead,
		"phone":                  domain.ScopeAccessRead,
		"reader":                 domain.ScopeAccessChange,
		"deployment.read.extras": domain.ScopeAccessChange,
	} {
		assert.Equal(t, want, domain.ScopeAccessOf(scope), scope)
	}
	assert.Equal(t, "team_membership", domain.ScopeGroup("team_membership.create"))
	assert.Empty(t, domain.ScopeGroup("offline_access"))
	assert.Empty(t, domain.ScopeGroup("reader"))
}

func TestConsentGrant(t *testing.T) {
	t.Parallel()
	requested := []string{"user.read", "user.write", "user.delete", "offline_access"}
	tests := []struct {
		name      string
		requested []string
		chosen    []string
		want      []string
		refused   bool
	}{
		{name: "in the request's order", requested: requested, chosen: []string{"offline_access", "user.write", "user.read"}, want: []string{"user.read", "user.write", "offline_access"}},
		{name: "repeats count once", requested: requested, chosen: []string{"user.read", "user.read"}, want: []string{"user.read"}},
		{name: "not requested", requested: requested, chosen: []string{"user.read", "team.delete"}, refused: true},
		{name: "staying connected alone", requested: requested, chosen: []string{"offline_access"}, refused: true},
		{name: "nothing", requested: requested, chosen: []string{}, refused: true},
		{name: "nothing of a request without API scopes", requested: []string{"offline_access"}, chosen: []string{}, want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ConsentGrant(tt.requested, tt.chosen)
			if tt.refused {
				require.ErrorIs(t, err, domain.ErrFlowConsentScopesInvalid())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// An accept that names no scopes grants nothing the person was to choose: a
// request for an API scope is refused, and one for none gets what starts
// ticked.
func TestConsentGrantUnnamed(t *testing.T) {
	t.Parallel()
	_, err := domain.ConsentGrantUnnamed([]string{"user.read", "offline_access"})
	require.ErrorIs(t, err, domain.ErrFlowConsentScopesInvalid())

	granted, err := domain.ConsentGrantUnnamed([]string{"offline_access"})
	require.NoError(t, err)
	assert.Equal(t, []string{"offline_access"}, granted)

	granted, err = domain.ConsentGrantUnnamed([]string{})
	require.NoError(t, err)
	assert.Empty(t, granted)
}
