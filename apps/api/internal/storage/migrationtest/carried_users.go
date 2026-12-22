package migrationtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// CarriedProjectID is the project the carried schemas and users live in.
const CarriedProjectID = "proj_carried"

const (
	builtinBase       = "https://zitadel.example.com/schemas"
	builtinLegacyBase = "https://legacy.example.com/schemas"

	humanFirst  = builtinBase + "/human.json"
	humanSecond = "sch_carried_human_2"
	humanThird  = "sch_carried_human_3"
	staffOnly   = "sch_carried_staff"
	untypedOne  = "https://example.com/untyped-1.json"
	untypedTwo  = "https://example.com/untyped-2.json"
)

// CarriedSchema is a schema row as stored before the resource id migration.
type CarriedSchema struct {
	ID         string
	ObjectType *string
	Document   string
}

// CarriedSchemas are the schemas to store before the migration, oldest first.
// The dialect's test gives each its own created_at, in this order.
func CarriedSchemas() []CarriedSchema {
	const (
		open            = `{"type":"object","properties":{"email":{"type":"string"},"country":{"type":"string"}}}`
		requiresCountry = `{"type":"object","properties":{"email":{"type":"string"},"country":{"type":"string"}},"required":["country"]}`
	)
	return []CarriedSchema{
		{ID: humanFirst, ObjectType: new("human-user"), Document: open},
		{ID: humanSecond, ObjectType: new("human-user"), Document: requiresCountry},
		{ID: humanThird, ObjectType: new("human-user"), Document: requiresCountry},
		{ID: staffOnly, ObjectType: new("staff-user"), Document: open},
		{ID: untypedOne, Document: open},
		{ID: untypedTwo, Document: open},
	}
}

// CarriedUsers maps the users to store before the migration, each with an
// email attribute, to their schema.
func CarriedUsers() map[string]string {
	return map[string]string{
		"user_first":   humanFirst,
		"user_second":  humanSecond,
		"user_untyped": untypedOne,
	}
}

// CarriedUsersMigrate proves that the users of [CarriedUsers] can be read,
// updated and moved between schema revisions once pool's database is migrated.
func CarriedUsersMigrate(t *testing.T, pool service.Pool) {
	t.Helper()
	ctx := t.Context()
	stmts := pool.Statements()
	db := service.NewPool(pool)
	bases := domain.NewBuiltinSchemaBases(builtinBase, builtinLegacyBase)
	users := service.NewUserService(db, domain.WithBuiltinSchemaAliases(stmts, bases), nil, nil,
		service.StatementsUserRefResolver{Pool: db}, bases)

	schemaOf := func(userID string) string {
		t.Helper()
		user, err := users.GetUserByID(ctx, service.GetUserInput{ProjectID: CarriedProjectID, UserID: userID})
		require.NoError(t, err)
		return user.SchemaURL
	}
	move := func(userID, target string, attributes map[string]any) error {
		_, err := users.PatchUser(ctx, service.PatchUserInput{
			ProjectID: CarriedProjectID, UserID: userID, SchemaURL: &target, Attributes: attributes,
		})
		return err
	}
	inUse := func() map[string]bool {
		t.Helper()
		revisions, err := stmts.ListJSONSchemas(service.WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.JSONSchemaField]{
			Filter: database.And(
				database.Equal(database.Col(domain.JSONSchemaFieldProjectID), CarriedProjectID),
				database.Equal(database.Col(domain.JSONSchemaFieldID), humanFirst),
			),
		}, service.JSONSchemaQueryOptions{IncludeInUse: true})
		require.NoError(t, err)
		got := map[string]bool{}
		for _, revision := range revisions.Items {
			require.NotNil(t, revision.InUse)
			got[revision.RevisionID] = *revision.InUse
		}
		return got
	}

	for userID, schemaID := range CarriedUsers() {
		assert.Equal(t, schemaID, schemaOf(userID))
		attributes := map[string]any{"email": userID + "@example.com"}
		if schemaID == humanSecond {
			attributes["country"] = "CH"
		}
		_, err := users.PatchUser(ctx, service.PatchUserInput{
			ProjectID: CarriedProjectID, UserID: userID, Attributes: attributes,
		})
		require.NoError(t, err, "%s is updated on its own revision", userID)
	}
	assert.Equal(t, map[string]bool{humanFirst: true, humanSecond: true, humanThird: false}, inUse())

	for _, revision := range []string{humanFirst, humanSecond, humanThird} {
		siblings, err := stmts.ListUserSchemaRevisionIDs(ctx, CarriedProjectID, revision)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{humanFirst, humanSecond, humanThird}, siblings)
	}

	require.ErrorIs(t, move("user_first", humanThird, nil), domain.ErrUserAttributesInvalid(nil), "the target requires country")
	assert.Equal(t, humanFirst, schemaOf("user_first"))
	require.NoError(t, move("user_first", humanThird, map[string]any{"country": "CH"}))
	assert.Equal(t, humanThird, schemaOf("user_first"))
	assert.Equal(t, map[string]bool{humanFirst: false, humanSecond: true, humanThird: true}, inUse())

	require.NoError(t, move("user_second", builtinLegacyBase+"/human.json", nil), "a built-in schema named under another base")
	assert.Equal(t, humanFirst, schemaOf("user_second"))

	require.ErrorIs(t, move("user_first", staffOnly, nil), domain.ErrUserInvalid(), "a revision of another schema")
	require.ErrorIs(t, move("user_first", "human-user", nil), domain.ErrUserInvalid(), "an object type names no revision")
	require.ErrorIs(t, move("user_untyped", untypedTwo, nil), domain.ErrUserInvalid(), "schemas without an object type are not revisions of each other")

	published := &domain.JSONSchema{
		ProjectID: CarriedProjectID, ObjectType: new("human-user"), Kind: domain.JSONSchemaKindUserSchema,
		Schema: []byte(CarriedSchemas()[0].Document),
	}
	require.NoError(t, stmts.CreateJSONSchema(ctx, published))
	assert.Equal(t, humanFirst, published.ID, "a new revision joins the carried schema")
	require.NoError(t, move("user_first", published.RevisionID, nil))
	require.NoError(t, move("user_first", humanSecond, nil), "back to a carried revision")
	assert.Equal(t, humanSecond, schemaOf("user_first"))
}
