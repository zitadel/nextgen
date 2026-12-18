//go:build postgres_integration

package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestAuthzCatalogSeed(t *testing.T) {
	ctx := t.Context()

	t.Run("exactly one active system catalog", func(t *testing.T) {
		var id, kind, owner, status string
		var version int
		err := testPool.pool.QueryRow(ctx, `
SELECT id, catalog_kind, owner_id, version, status
FROM zitadel_nextgen.authz_catalogs
WHERE catalog_kind = 'system' AND owner_id = $1 AND status = 'active'`,
			domain.SystemCatalogOwnerID,
		).Scan(&id, &kind, &owner, &version, &status)
		require.NoError(t, err)
		assert.Equal(t, domain.SystemCatalogID, id)
		assert.Equal(t, "system", kind)
		assert.Equal(t, domain.SystemCatalogOwnerID, owner)
		assert.Equal(t, 1, version)
		assert.Equal(t, "active", status)

		var count int
		require.NoError(t, testPool.pool.QueryRow(ctx, `
SELECT COUNT(*) FROM zitadel_nextgen.authz_catalogs
WHERE catalog_kind = 'system' AND owner_id = $1 AND status = 'active'`,
			domain.SystemCatalogOwnerID,
		).Scan(&count))
		assert.Equal(t, 1, count)
	})

	t.Run("typed OpenFGA-style relations present", func(t *testing.T) {
		type typedRel struct {
			objectType string
			relation   string
		}
		want := []typedRel{
			{"team", "member"},
			{"project", "team"},
			{"project", "viewer"},
			{"project", "editor"},
			{"project", "admin"},
			// ADR 075 and ADR 099 §1: the platform object's roles and the
			// implied tuplesets they reach every team and project through.
			{"platform", "admin"},
			{"platform", "editor"},
			{"platform", "viewer"},
			{"project", "platform"},
			{"team", "platform"},
			// ADR 099 §1: the team's roles.
			{"team", "admin"},
			{"team", "editor"},
			{"team", "viewer"},
			// ADR 094: the session, whose project and user are implied by
			// its row.
			{"session", "project"},
			{"session", "user"},
			{"session", "reader"},
			{"session", "revoker"},
		}
		rows, err := testPool.pool.Query(ctx, `
SELECT object_type, relation FROM zitadel_nextgen.authz_relations
WHERE catalog_id = $1 ORDER BY object_type, relation`, domain.SystemCatalogID)
		require.NoError(t, err)
		defer rows.Close()
		var got []typedRel
		for rows.Next() {
			var r typedRel
			require.NoError(t, rows.Scan(&r.objectType, &r.relation))
			got = append(got, r)
		}
		require.NoError(t, rows.Err())
		assert.ElementsMatch(t, want, got)
	})

	t.Run("expression edges and typed closure", func(t *testing.T) {
		var edgeCount int
		require.NoError(t, testPool.pool.QueryRow(ctx, `
SELECT COUNT(*) FROM zitadel_nextgen.authz_expression_edges
WHERE catalog_id = $1`, domain.SystemCatalogID).Scan(&edgeCount))
		// Direct: team.member, team.platform, project.team, project.platform,
		// session.project, session.user (6). Platform: admin direct, editor
		// and viewer direct + one rewrite (5). Team: admin direct + from
		// platform, editor and viewer direct + one rewrite + from platform
		// (8). Project: admin direct + from team + from platform, editor and
		// viewer direct + one rewrite + from team + from platform (11).
		// Session reader and revoker: the session's user and admin from its
		// project (4).
		assert.Equal(t, 34, edgeCount)

		var refCount int
		require.NoError(t, testPool.pool.QueryRow(ctx, `
SELECT COUNT(*) FROM zitadel_nextgen.authz_relation_references
WHERE catalog_id = $1`, domain.SystemCatalogID).Scan(&refCount))
		// team.member←user, team.platform←platform, project.team←team,
		// project.platform←platform, session.project←project,
		// session.user←user, user on each platform and team role, and user +
		// team#member on each project role.
		assert.Equal(t, 18, refCount)

		var identityCount int
		require.NoError(t, testPool.pool.QueryRow(ctx, `
SELECT COUNT(*) FROM zitadel_nextgen.authz_relation_closure
WHERE catalog_id = $1 AND from_object_type = to_object_type AND from_relation = to_relation AND depth = 0`,
			domain.SystemCatalogID).Scan(&identityCount))
		assert.Equal(t, 17, identityCount)

		// Roles are monotonic (ADR 054 §5): admin closes to editor and viewer,
		// editor to viewer, and nothing closes upward. An exact match of the
		// non-reflexive project rows pins both directions at once.
		type implication struct {
			from, to string
			depth    int
		}
		implRows, err := testPool.pool.Query(ctx, `
SELECT from_relation, to_relation, depth FROM zitadel_nextgen.authz_relation_closure
WHERE catalog_id = $1
  AND from_object_type = 'project' AND to_object_type = 'project'
  AND from_relation <> to_relation`, domain.SystemCatalogID)
		require.NoError(t, err)
		defer implRows.Close()
		var implications []implication
		for implRows.Next() {
			var r implication
			require.NoError(t, implRows.Scan(&r.from, &r.to, &r.depth))
			implications = append(implications, r)
		}
		require.NoError(t, implRows.Err())
		assert.ElementsMatch(t, []implication{
			{"admin", "editor", 1},
			{"admin", "viewer", 2},
			{"editor", "viewer", 1},
		}, implications)

		var bundleCount int
		require.NoError(t, testPool.pool.QueryRow(ctx, `
SELECT COUNT(*) FROM zitadel_nextgen.authz_bundle_members
WHERE catalog_id = $1`, domain.SystemCatalogID).Scan(&bundleCount))
		assert.Equal(t, 0, bundleCount)
	})
}
