//go:build spanner_integration

package spanner

import (
	"testing"

	"cloud.google.com/go/spanner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestAuthzCatalogSeed(t *testing.T) {
	ctx := t.Context()
	db := newClientDB(testClient.client)

	t.Run("exactly one active system catalog", func(t *testing.T) {
		var id, kind, owner, status string
		var version int64
		err := db.Query(ctx, buildStatement(`
SELECT id, catalog_kind, owner_id, version, status
FROM authz_catalogs
WHERE catalog_kind = @p1 AND owner_id = @p2 AND status = @p3`,
			"system", domain.SystemCatalogOwnerID, "active",
		).statement(), func(iter *spanner.RowIterator) error {
			return iter.Do(func(row *spanner.Row) error {
				return row.Columns(&id, &kind, &owner, &version, &status)
			})
		})
		require.NoError(t, err)
		assert.Equal(t, domain.SystemCatalogID, id)
		assert.Equal(t, int64(1), version)
	})

	t.Run("typed OpenFGA-style relations and closure", func(t *testing.T) {
		type typedRel struct {
			objectType string
			relation   string
		}
		var relations []typedRel
		err := db.Query(ctx, buildStatement(`
SELECT object_type, relation FROM authz_relations WHERE catalog_id = @p1`, domain.SystemCatalogID,
		).statement(), func(iter *spanner.RowIterator) error {
			return iter.Do(func(row *spanner.Row) error {
				var r typedRel
				if err := row.Columns(&r.objectType, &r.relation); err != nil {
					return err
				}
				relations = append(relations, r)
				return nil
			})
		})
		require.NoError(t, err)
		assert.ElementsMatch(t, []typedRel{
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
		}, relations)

		var identityCount int64
		err = db.Query(ctx, buildStatement(`
SELECT COUNT(1) FROM authz_relation_closure
WHERE catalog_id = @p1
  AND from_object_type = to_object_type
  AND from_relation = to_relation
  AND depth = 0`, domain.SystemCatalogID,
		).statement(), func(iter *spanner.RowIterator) error {
			return iter.Do(func(row *spanner.Row) error {
				return row.Columns(&identityCount)
			})
		})
		require.NoError(t, err)
		assert.Equal(t, int64(11), identityCount)

		var edgeCount int64
		err = db.Query(ctx, buildStatement(`
SELECT COUNT(1) FROM authz_expression_edges WHERE catalog_id = @p1`, domain.SystemCatalogID,
		).statement(), func(iter *spanner.RowIterator) error {
			return iter.Do(func(row *spanner.Row) error {
				return row.Columns(&edgeCount)
			})
		})
		require.NoError(t, err)
		// team.member, project.team, platform.operator, project.platform,
		// session.project and session.user direct; direct + one rewrite on
		// each of viewer (→ editor) and editor (→ admin); direct + two on
		// admin (TTU on project.team and on project.platform); and on each of
		// session.reader and session.revoker, the session's user and admin
		// from its project.
		assert.Equal(t, int64(17), edgeCount)

		// Roles are monotonic (ADR 054 §5): admin closes to editor and viewer,
		// editor to viewer, and nothing closes upward. An exact match of the
		// non-reflexive project rows pins both directions at once.
		type implication struct {
			from, to string
			depth    int64
		}
		var implications []implication
		err = db.Query(ctx, buildStatement(`
SELECT from_relation, to_relation, depth FROM authz_relation_closure
WHERE catalog_id = @p1
  AND from_object_type = 'project' AND to_object_type = 'project'
  AND from_relation <> to_relation`, domain.SystemCatalogID,
		).statement(), func(iter *spanner.RowIterator) error {
			return iter.Do(func(row *spanner.Row) error {
				var r implication
				if err := row.Columns(&r.from, &r.to, &r.depth); err != nil {
					return err
				}
				implications = append(implications, r)
				return nil
			})
		})
		require.NoError(t, err)
		assert.ElementsMatch(t, []implication{
			{"admin", "editor", 1},
			{"admin", "viewer", 2},
			{"editor", "viewer", 1},
		}, implications)
	})
}
