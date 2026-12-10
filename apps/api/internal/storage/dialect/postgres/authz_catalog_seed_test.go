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
			// ADR 075: the platform operator and the implied tupleset it
			// reaches every project through.
			{"platform", "operator"},
			{"project", "platform"},
			// ADR 094: the session, whose project and user are implied by
			// its row.
			{"session", "project"},
			{"session", "user"},
			{"session", "reader"},
			{"session", "revoker"},
			// The people who answer an API's approvals.
			{"api", "approver"},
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
		// team.member, project.team, platform.operator, project.platform,
		// session.project and session.user direct; direct + one rewrite on
		// each of viewer (→ editor) and editor (→ admin); direct + two on
		// admin (TTU on project.team and on project.platform); and on each of
		// session.reader and session.revoker, the session's user and admin
		// from its project; api.approver direct.
		assert.Equal(t, 18, edgeCount)

		var refCount int
		require.NoError(t, testPool.pool.QueryRow(ctx, `
SELECT COUNT(*) FROM zitadel_nextgen.authz_relation_references
WHERE catalog_id = $1`, domain.SystemCatalogID).Scan(&refCount))
		// team.member←user, project.team←team, platform.operator←user,
		// project.platform←platform, session.project←project,
		// session.user←user, and user + team#member on each of viewer, editor,
		// admin and api.approver.
		assert.Equal(t, 14, refCount)

		var identityCount int
		require.NoError(t, testPool.pool.QueryRow(ctx, `
SELECT COUNT(*) FROM zitadel_nextgen.authz_relation_closure
WHERE catalog_id = $1 AND from_object_type = to_object_type AND from_relation = to_relation AND depth = 0`,
			domain.SystemCatalogID).Scan(&identityCount))
		assert.Equal(t, 12, identityCount)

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
