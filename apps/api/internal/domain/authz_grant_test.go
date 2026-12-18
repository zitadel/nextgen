package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestAuthzGrantSet(t *testing.T) {
	now := time.Now()
	past, later := now.Add(-time.Minute), now.Add(time.Minute)
	set := &domain.AuthzGrantSet{ProjectID: "proj_c", Active: true, Grants: []domain.AuthzGrant{
		{Relation: "viewer", Path: domain.AuthzGrantPathPlatformAdmin},
		{Relation: "admin", Path: domain.AuthzGrantPathDirect, ExpiresAt: &past},
		{Relation: "editor", Path: domain.AuthzGrantPathTeam, ExpiresAt: &later},
		{Relation: "viewer", Path: domain.AuthzGrantPathDirect, ScopeKind: domain.AuthzScopeKindTeam, ScopeID: "team_1"},
		{Relation: "viewer", Path: domain.AuthzGrantPathDirect, ScopeKind: domain.AuthzScopeKindResource, ScopeID: "user_9"},
	}}
	live := set.Live(now)

	t.Run("a lapsed grant is not live, nor is any of an inactive principal", func(t *testing.T) {
		assert.Len(t, live, 4)
		assert.NotContains(t, live, set.Grants[1])
		assert.Nil(t, (&domain.AuthzGrantSet{ProjectID: "proj_c", Grants: set.Grants}).Live(now))
		assert.Nil(t, (*domain.AuthzGrantSet)(nil).Live(now))
	})

	t.Run("a set answers for its own project only", func(t *testing.T) {
		p := domain.AuthzCheckParams{ProjectID: "proj_c", Grants: set}
		assert.Same(t, set, p.GrantSet())
		p.ProjectID = "proj_other"
		assert.Nil(t, p.GrantSet())
		assert.Nil(t, domain.AuthzCheckParams{ProjectID: "proj_c"}.GrantSet())
	})

	t.Run("a check reads the project-wide grants and those on its target", func(t *testing.T) {
		p := domain.AuthzCheckParams{ProjectID: "proj_c", Grants: set}
		assert.Equal(t, []domain.AuthzGrant{live[0], live[1]}, p.CheckGrants(live))
		p.ResourceTeamID = "team_1"
		assert.Equal(t, []domain.AuthzGrant{live[0], live[1], live[2]}, p.CheckGrants(live))
		p.ResourceID = "user_9"
		assert.Equal(t, live, p.CheckGrants(live))
	})

	t.Run("footholds", func(t *testing.T) {
		admin := &domain.AuthzGrantSet{ProjectID: "proj_c", Active: true, Grants: []domain.AuthzGrant{{Relation: "admin", Path: domain.AuthzGrantPathPlatformAdmin}}}
		p := domain.AuthzCheckParams{ProjectID: "proj_c", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_1", Grants: admin}
		assert.False(t, p.GrantFoothold(admin.Live(now)), "the platform admin path is no foothold")

		scopedOnly := &domain.AuthzGrantSet{ProjectID: "proj_c", Active: true, Grants: []domain.AuthzGrant{set.Grants[3]}}
		p.Grants = scopedOnly
		assert.True(t, p.GrantFoothold(scopedOnly.Live(now)), "any grant on the project is a foothold on it")
		p.ResourceID, p.ResourceTeamID = "user_2", "team_2"
		assert.False(t, p.GrantFoothold(scopedOnly.Live(now)), "a target outside the grant's team is none")
		p.ResourceTeamID = "team_1"
		assert.True(t, p.GrantFoothold(scopedOnly.Live(now)))
		p.ResourceID, p.ResourceTeamID = "user_1", ""
		assert.True(t, p.GrantFoothold(scopedOnly.Live(now)), "the principal's own record")

		p.Grants = &domain.AuthzGrantSet{ProjectID: "proj_c", Grants: scopedOnly.Grants}
		assert.False(t, p.GrantFoothold(nil), "an inactive principal holds nothing")
	})

	t.Run("paths rank in ADR 075 §3's order", func(t *testing.T) {
		for i, path := range domain.AuthzGrantPaths {
			assert.Equal(t, path, domain.AuthzGrantPathOfRank(path.Rank()))
			if i > 0 {
				assert.Less(t, domain.AuthzGrantPaths[i-1].Rank(), path.Rank())
			}
		}
		assert.Equal(t, domain.AuthzGrantPathPlatformAdmin, domain.AuthzGrantPaths[len(domain.AuthzGrantPaths)-1])
		assert.Equal(t, domain.EventAuthorizationPathPlatformAdmin, string(domain.AuthzGrantPathPlatformAdmin))
	})
}
