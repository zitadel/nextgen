//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const testAuthorizationModel = "model\n  schema 1.1\ntype user\ntype store\n  relations\n    define manager: [user]\n"

func TestAuthorizationModelStatements_CreateGetFind(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := ensureUserTestProject(t, d.stmts)
		model := &domain.AuthorizationModel{ProjectID: projectID, Model: testAuthorizationModel}
		require.NoError(t, d.stmts.CreateAuthorizationModel(t.Context(), model))
		assert.True(t, domain.PrefixAuthorizationModel.Matches(model.ID), "id %q is not azm_-prefixed", model.ID)
		assert.False(t, model.CreatedAt.IsZero())

		got, err := d.stmts.GetAuthorizationModel(t.Context(), projectID, model.ID)
		require.NoError(t, err)
		assert.Equal(t, testAuthorizationModel, got.Model)
		assert.True(t, model.CreatedAt.Equal(got.CreatedAt))

		found, err := d.stmts.FindAuthorizationModel(t.Context(), projectID, testAuthorizationModel)
		require.NoError(t, err)
		assert.Equal(t, model.ID, found.ID)

		_, err = d.stmts.FindAuthorizationModel(t.Context(), projectID, testAuthorizationModel+"\n")
		_, missing := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, missing, "another text is no row: %v", err)
	})
}

func relationTuple(projectID, object, objectID, relation, subjectType, subjectID, subjectRelation string) domain.RelationTuple {
	return domain.RelationTuple{
		ProjectID: projectID, ObjectType: object, ObjectID: objectID, Relation: relation,
		SubjectType: subjectType, SubjectID: subjectID, SubjectRelation: subjectRelation,
	}
}

// A write that exists and a delete that is missing change nothing; the
// reads the checker makes answer from what is stored.
func TestRelationStatements_WriteDeleteAndRead(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		teamID := "team-rel-" + uniqueSuffix(t)
		userID := "usr-rel-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Member")))
		require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: projectID, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive,
		}))

		direct := relationTuple(projectID, "store", "s1", "manager", "user", "user_direct", "")
		viaTeam := relationTuple(projectID, "store", "s2", "manager", "team", teamID, "member")
		parent := relationTuple(projectID, "order", "o1", "store", "store", "s1", "")
		for _, tuple := range []domain.RelationTuple{direct, viaTeam, parent} {
			written, err := d.stmts.WriteRelation(t.Context(), &tuple)
			require.NoError(t, err)
			assert.True(t, written)
		}
		again := direct
		written, err := d.stmts.WriteRelation(t.Context(), &again)
		require.NoError(t, err)
		assert.False(t, written, "writing a relation that exists changes nothing")

		has, err := d.stmts.HasRelation(t.Context(), direct)
		require.NoError(t, err)
		assert.True(t, has)
		has, err = d.stmts.HasRelation(t.Context(), relationTuple(projectID, "store", "s1", "manager", "user", "user_other", ""))
		require.NoError(t, err)
		assert.False(t, has)

		has, err = d.stmts.HasTeamRelation(t.Context(), projectID, "store", "s2", "manager", userID)
		require.NoError(t, err)
		assert.True(t, has, "the team's active member holds what the team's members hold")
		has, err = d.stmts.HasTeamRelation(t.Context(), projectID, "store", "s1", "manager", userID)
		require.NoError(t, err)
		assert.False(t, has)

		member, err := d.stmts.IsActiveTeamMember(t.Context(), projectID, teamID, userID)
		require.NoError(t, err)
		assert.True(t, member)

		related, err := d.stmts.RelatedObjects(t.Context(), projectID, "order", "o1", "store", "store", 10)
		require.NoError(t, err)
		assert.Equal(t, []string{"s1"}, related)

		n, err := d.stmts.CountRelationsUsingType(t.Context(), projectID, "store")
		require.NoError(t, err)
		assert.Equal(t, 3, n, "store as object twice and as subject once")
		n, err = d.stmts.CountRelationsUsingRelation(t.Context(), projectID, "store", "manager")
		require.NoError(t, err)
		assert.Equal(t, 2, n)

		deleted, err := d.stmts.DeleteRelation(t.Context(), direct)
		require.NoError(t, err)
		assert.True(t, deleted)
		deleted, err = d.stmts.DeleteRelation(t.Context(), direct)
		require.NoError(t, err)
		assert.False(t, deleted, "deleting a missing relation changes nothing")
	})
}

// A query filters by any of its fields and pages in key order.
func TestRelationStatements_Query(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := ensureUserTestProject(t, d.stmts)
		for _, id := range []string{"s1", "s2", "s3"} {
			tuple := relationTuple(projectID, "store", id, "manager", "user", "user_a", "")
			_, err := d.stmts.WriteRelation(t.Context(), &tuple)
			require.NoError(t, err)
		}
		other := relationTuple(projectID, "order", "o1", "store", "store", "s1", "")
		_, err := d.stmts.WriteRelation(t.Context(), &other)
		require.NoError(t, err)

		page, err := d.stmts.QueryRelations(t.Context(), projectID, domain.RelationFilter{ObjectType: "store", Limit: 2})
		require.NoError(t, err)
		require.Len(t, page, 2)
		assert.Equal(t, "s1", page[0].ObjectID)
		assert.Equal(t, "s2", page[1].ObjectID)
		assert.False(t, page[0].CreatedAt.IsZero())

		next, err := d.stmts.QueryRelations(t.Context(), projectID, domain.RelationFilter{ObjectType: "store", After: page[1], Limit: 2})
		require.NoError(t, err)
		require.Len(t, next, 1)
		assert.Equal(t, "s3", next[0].ObjectID)

		bySubject, err := d.stmts.QueryRelations(t.Context(), projectID, domain.RelationFilter{SubjectType: "store", SubjectID: "s1", Limit: 10})
		require.NoError(t, err)
		require.Len(t, bySubject, 1)
		assert.Equal(t, "order", bySubject[0].ObjectType)
	})
}
