package authz_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
)

func TestWriteCheckPlatformOperator(t *testing.T) {
	t.Parallel()
	var w recordingWriter
	authz.WriteCheckPlatformOperator(&w, testEnv(&w), domain.AuthzPlatformCheckParams{
		CatalogID:         "cat_sys_1",
		PlatformProjectID: "proj_platform",
		UserID:            "user_op",
		ObjectType:        "project",
		Relation:          "viewer",
	})
	sql := w.b.String()

	require.True(t, strings.HasPrefix(sql, "SELECT EXISTS ("))
	// The tupleset is implied: the edge is matched, no tupleset row is joined.
	assert.Contains(t, sql, "edge.tupleset_object_type = edge.object_type")
	assert.NotContains(t, sql, " ts\n")
	// The user holds it directly, in the platform project, and is active there.
	assert.Contains(t, sql, "a.principal_type = ? AND a.principal_id = ?")
	assert.Contains(t, sql, "zitadel_nextgen.users u")
	assert.Contains(t, sql, "NOW_SENTINEL")
	assert.NotContains(t, sql, "authz_membership_edges", "team membership must never confer the operator relation")

	assert.Equal(t, []any{
		"project", "viewer", // the relation checked
		"cat_sys_1",
		domain.AuthzTuplesetPlatform, domain.AuthzObjectTypePlatform,
		"proj_platform", // the assignment's project
		domain.AuthzPrincipalTypeUser.String(), "user_op",
		"proj_platform", "user_op", domain.UserStatusActive.String(), // the user's status
	}, w.args)
}

func TestListPredicateAddsPlatformOperatorArm(t *testing.T) {
	t.Parallel()
	params := domain.AuthzListObjectsParams{
		AuthzCheckParams: domain.AuthzCheckParams{
			CatalogID:              "cat_sys_1",
			ProjectID:              "proj_customer",
			PrincipalHomeProjectID: "proj_platform",
			PrincipalType:          domain.AuthzPrincipalTypeUser,
			PrincipalID:            "user_op",
			ObjectType:             "project",
			Relation:               "viewer",
		},
		ResourceKind: domain.ResourceKindUser,
	}
	write := func(p domain.AuthzListObjectsParams) string {
		var w recordingWriter
		authz.WriteListAuthzExistsPredicate(&w, testEnv(&w), "zitadel_nextgen.users.id", p)
		return w.b.String()
	}

	// Only the operator arm matches an edge against its own type's tupleset.
	const operatorArm = "edge.tupleset_object_type = edge.object_type"
	assert.NotContains(t, write(params), operatorArm, "no platform project, no operator arm")

	params.PlatformProjectID = "proj_platform"
	withArm := write(params)
	require.Contains(t, withArm, operatorArm)
	// The arm is a constant one: it sits before the row-correlated EXISTS.
	assert.Less(t, strings.Index(withArm, operatorArm), strings.Index(withArm, "r.resource_id = zitadel_nextgen.users.id"))

	params.PrincipalHomeProjectID = "proj_customer"
	assert.NotContains(t, write(params), operatorArm, "a user homed elsewhere gets no operator arm")
}

// With the catalog indexed, the operator check names the relations that
// confer the checked one and reads only the platform project's assignments
// and the user's status: the edge, the closure on both of its sides, and
// the edge's tupleset and source rules are resolved from the index.
func TestWriteCheckPlatformOperatorIndexed(t *testing.T) {
	t.Parallel()
	str := func(s string) *string { return &s }
	catalog := &domain.AuthzCatalog{
		ID: "cat_sys_1",
		Closure: []domain.AuthzRelationClosure{
			// project.viewer is reached from project.operator_viewer.
			{FromObjectType: "project", FromRelation: "operator_viewer", ToObjectType: "project", ToRelation: "viewer"},
			{FromObjectType: "project", FromRelation: "operator_viewer", ToObjectType: "project", ToRelation: "operator_viewer"},
			// platform.viewer is held through platform.admin and itself.
			{FromObjectType: "platform", FromRelation: "admin", ToObjectType: "platform", ToRelation: "viewer"},
			{FromObjectType: "platform", FromRelation: "viewer", ToObjectType: "platform", ToRelation: "viewer"},
		},
		Edges: []domain.AuthzExpressionEdge{
			{ObjectType: "project", Relation: "operator_viewer", Kind: "tuple_to_userset",
				SourceObjectType: str("platform"), SourceRelation: str("viewer"),
				TuplesetObjectType: str("project"), TuplesetRelation: str(domain.AuthzTuplesetPlatform)},
			// A tupleset on another relation is no operator path.
			{ObjectType: "project", Relation: "viewer", Kind: "tuple_to_userset",
				SourceObjectType: str("platform"), SourceRelation: str("admin"),
				TuplesetObjectType: str("project"), TuplesetRelation: str("parent")},
		},
	}
	params := domain.AuthzPlatformCheckParams{
		CatalogID: "cat_sys_1", PlatformProjectID: "proj_platform", UserID: "user_op",
		ObjectType: "project", Relation: "viewer",
	}
	var w recordingWriter
	env := testEnv(&w)
	env.Catalog = authz.NewCatalogIndex(catalog)
	authz.WriteCheckPlatformOperator(&w, env, params)
	sql := w.b.String()

	assert.NotContains(t, sql, "authz_expression_edges")
	assert.NotContains(t, sql, "authz_relation_closure")
	assert.NotContains(t, sql, "authz_membership_edges", "team membership must never confer the operator relation")
	assert.Contains(t, sql, "a.scope_kind = 'project'")
	assert.Equal(t, []any{
		"proj_platform", "cat_sys_1",
		"platform", "admin", "platform", "viewer", // the relations that confer project.viewer
		domain.AuthzPrincipalTypeUser.String(), "user_op",
		"proj_platform", "user_op", domain.UserStatusActive.String(),
	}, w.args)

	// No operator path to the relation: FALSE, no read.
	var none recordingWriter
	params.Relation = "owner"
	authz.WriteCheckPlatformOperator(&none, env, params)
	assert.Equal(t, "SELECT FALSE", none.b.String())

	// An index of another catalog is not used.
	var other recordingWriter
	params.Relation, params.CatalogID = "viewer", "cat_sys_2"
	authz.WriteCheckPlatformOperator(&other, env, params)
	assert.Contains(t, other.b.String(), "authz_relation_closure")
}
