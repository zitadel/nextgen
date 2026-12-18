//go:build postgres_integration

package users_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/bootstrap/users"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dbtest"
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests holds the deferred stop, which os.Exit would skip. CI runs without
// testcontainers' reaper, so a container nobody stops lives until the job ends.
func runTests(m *testing.M) int {
	ctx := context.Background()
	pool, stop, err := dbtest.Postgres(ctx)
	if err != nil {
		panic(err)
	}
	defer stop()
	defer pool.Close(ctx)

	testServiceDB = service.NewPool(pool)
	return m.Run()
}

var testServiceDB *service.DB

// testBuiltinBases is the built-in namespace every import here runs under: a
// canonical base of its own, aliased by every base a real deployment knows.
var testBuiltinBases = domain.BuiltinSchemaBasesFor("https://schemas.test/builtin/v1")

func testPool(t *testing.T) *service.DB {
	t.Helper()
	require.NotNil(t, testServiceDB)
	return testServiceDB
}

func TestImport_loadAndSkip(t *testing.T) {
	ctx := t.Context()
	hasher := testHasher(t)
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	userID := "user_" + suffix
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })

	path := writeUserFile(t, projectID, "team_"+suffix, userID)

	require.NoError(t, users.Import(ctx, v2Pool, hasher, "postgres", testBuiltinBases, []string{path}))

	got, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), service.UserQueryOptions{
		AttributeKeys: []string{"username"},
	})
	require.NoError(t, err)
	require.Equal(t, userID, got.ID)

	pw, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	require.NoError(t, err)
	require.NotEmpty(t, pw.EncodedHash)

	// A customer project's team is one of its tenants and holds no team
	// roles, so its bootstrap user is a member and nothing more.
	require.Zero(t, teamAdmins(t, stmts, projectID, "team_"+suffix, userID),
		"a customer project's team holds no team roles")
}

// A bootstrap user named on a team of the platform administers it:
// membership gives nothing, and the operator set the user up for that team.
func TestImport_platformTeamAdmin(t *testing.T) {
	ctx := t.Context()
	hasher := testHasher(t)
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	teamID := "team_" + suffix
	userID := "user_" + suffix
	path := writeUserFile(t, domain.PlatformProjectID, teamID, userID)

	require.NoError(t, users.Import(ctx, v2Pool, hasher, "postgres", testBuiltinBases, []string{path}))
	require.Equal(t, 1, teamAdmins(t, stmts, domain.PlatformProjectID, teamID, userID),
		"the bootstrap user administers its team")

	require.NoError(t, users.Import(ctx, v2Pool, hasher, "postgres", testBuiltinBases, []string{path}))
	require.Equal(t, 1, teamAdmins(t, stmts, domain.PlatformProjectID, teamID, userID),
		"a second import changes nothing")
}

// teamAdmins counts the live admin roles userID holds on the team teamID.
func teamAdmins(t *testing.T, stmts service.AllStatements, projectID, teamID, userID string) int {
	t.Helper()
	rows, err := stmts.ListAuthzAssignments(t.Context(), projectID, domain.AuthzPrincipalTypeUser, userID, false)
	require.NoError(t, err)
	n := 0
	for _, r := range rows {
		if r.HoldsTeamRole(teamID, domain.ProjectRoleAdmin, time.Now()) {
			n++
		}
	}
	return n
}

// Replicas that start together all import the same document: on a serverless
// platform a cold burst brings up one process per request. Every one of them
// must start, and the user exists once.
func TestImport_concurrentReplicas(t *testing.T) {
	ctx := t.Context()
	hasher := testHasher(t)
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	userID := "user_" + suffix
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })

	path := writeUserFile(t, projectID, "team_"+suffix, userID)

	const replicas = 8
	errs := make(chan error, replicas)
	start := make(chan struct{})
	for range replicas {
		go func() {
			<-start
			errs <- users.Import(ctx, v2Pool, hasher, "postgres", testBuiltinBases, []string{path})
		}()
	}
	close(start)
	for range replicas {
		require.NoError(t, <-errs)
	}

	got, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), service.UserQueryOptions{})
	require.NoError(t, err)
	require.Equal(t, userID, got.ID)
}

func TestImport_teamPlaceholderNameTaken(t *testing.T) {
	ctx := t.Context()
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	teamID := "team_" + suffix

	require.NoError(t, stmts.CreateProject(ctx, &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{},
	}))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })

	// The placeholder name is derived from the team ID, so parking it on another
	// team makes the insert fail on the name index instead of the primary key.
	require.NoError(t, stmts.CreateTeam(ctx, &domain.Team{
		ProjectID: projectID,
		ID:        teamID + "_other",
		Name:      "team-" + teamID,
	}))

	path := writeUserFile(t, projectID, teamID, "user_"+suffix)

	// The import fails either way; what matters is that it names the team it
	// could not create, rather than a later team_memberships insert tripping
	// over the missing team's foreign key.
	err := users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{path})
	require.Error(t, err)
	require.Contains(t, err.Error(), `ensure team "`+teamID+`"`)
	require.Contains(t, err.Error(), "uq_teams_project_name")
}

// A user file must not create an active membership in a deactivated team.
func TestImport_refusesADeactivatedTeam(t *testing.T) {
	ctx := t.Context()
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	teamID := "team_" + suffix
	userID := "user_" + suffix

	require.NoError(t, stmts.CreateProject(ctx, &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{},
	}))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })
	require.NoError(t, stmts.CreateTeam(ctx, &domain.Team{
		ProjectID: projectID,
		ID:        teamID,
		Name:      "team-" + teamID,
	}))
	changed, err := stmts.DeactivateTeam(ctx, projectID, teamID)
	require.NoError(t, err)
	require.True(t, changed)

	path := writeUserFile(t, projectID, teamID, userID)
	err = users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{path})
	require.Error(t, err)
	require.Contains(t, err.Error(), `team "`+teamID+`" is not active`)

	_, err = stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), service.UserQueryOptions{})
	var notFound *database.NoRowFoundError
	require.ErrorAs(t, err, &notFound)
}

// A user that already exists is skipped before the team is checked, so a
// restart after the team was deactivated still boots.
func TestImport_skipsAnExistingUserOfADeactivatedTeam(t *testing.T) {
	ctx := t.Context()
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	teamID := "team_" + suffix

	require.NoError(t, stmts.CreateProject(ctx, &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{},
	}))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })

	path := writeUserFile(t, projectID, teamID, "user_"+suffix)
	require.NoError(t, users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{path}))
	changed, err := stmts.DeactivateTeam(ctx, projectID, teamID)
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{path}))
}

// A user schema that identifies users by `email` must see the imported user's
// email as a unique claim, or sign-in cannot resolve them.
func TestImport_uniqueAttributesFollowSchema(t *testing.T) {
	ctx := t.Context()
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	userID := "user_" + suffix
	require.NoError(t, stmts.CreateProject(ctx, &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{},
	}))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })

	doc := validDocument()
	doc.Header.ProjectID = projectID
	doc.Header.TeamID = "team_" + suffix
	doc.Header.ID = userID
	doc.Attributes["email"] = json.RawMessage(`"admin-` + suffix + `@example.com"`)
	require.NoError(t, stmts.CreateJSONSchema(ctx, &domain.JSONSchema{
		ProjectID: projectID,
		URL:       doc.Header.SchemaURL,
		Kind:      domain.JSONSchemaKindUnknown,
		Schema: []byte(`{"type":"object","properties":{` +
			`"email":{"type":"string","x-unique":"project"}}}`),
	}))
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "user.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))

	require.NoError(t, users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{path}))

	scopes, err := stmts.GetUserUniqueAttributeScopes(ctx, projectID, userID)
	require.NoError(t, err)
	require.Contains(t, scopes, domain.AttributeKey("email"))
	require.Contains(t, scopes, domain.AttributeKey("username"))
}

// A new user's document is held to the formats a user write is. A user already
// imported is skipped first, so a document that no longer passes cannot stop a
// server from starting.
func TestImport_assertsFormatOnNewUsersOnly(t *testing.T) {
	ctx := t.Context()
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	require.NoError(t, stmts.CreateProject(ctx, &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{},
	}))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })

	writeDocument := func(userID, email string) string {
		doc := validDocument()
		doc.Header.ProjectID = projectID
		doc.Header.ID = userID
		doc.Attributes["username"] = json.RawMessage(`"` + userID + `"`)
		doc.Attributes["email"] = json.RawMessage(`"` + email + `"`)
		raw, err := json.Marshal(doc)
		require.NoError(t, err)
		path := filepath.Join(t.TempDir(), "user.json")
		require.NoError(t, os.WriteFile(path, raw, 0o600))
		return path
	}
	require.NoError(t, stmts.CreateJSONSchema(ctx, &domain.JSONSchema{
		ProjectID: projectID,
		URL:       validDocument().Header.SchemaURL,
		Kind:      domain.JSONSchemaKindUnknown,
		Schema:    []byte(`{"type":"object","properties":{"email":{"type":"string","format":"email"}}}`),
	}))
	imported := func(userID string) bool {
		_, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserFieldID), userID),
		), service.UserQueryOptions{})
		return err == nil
	}

	refused := "user_refused_" + suffix
	err := users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{writeDocument(refused, "not-an-email")})
	require.ErrorContains(t, err, `"email"`)
	require.False(t, imported(refused), "a refused document must store nothing")

	existing := "user_existing_" + suffix
	require.NoError(t, users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{writeDocument(existing, "admin-"+suffix+"@example.com")}))
	require.True(t, imported(existing))
	require.NoError(t, users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{writeDocument(existing, "not-an-email")}))
}

// A bootstrap document minted while the built-in schemas lived under a legacy
// base meets a project seeded under the current one: the user must point at
// the seeded schema, or sign-in cannot resolve them by email.
func TestImport_legacySchemaURLUsesSeededRow(t *testing.T) {
	ctx := t.Context()
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	userID := "user_" + suffix
	require.NoError(t, stmts.CreateProject(ctx, &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{},
	}))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })

	seededURL := testBuiltinBases.Canonical() + "/default-human-user.json"
	legacyURL := "https://nextgen.com/api/schemas/default-human-user.json"
	require.NoError(t, stmts.CreateJSONSchema(ctx, &domain.JSONSchema{
		ProjectID: projectID,
		URL:       seededURL,
		Kind:      domain.JSONSchemaKindUnknown,
		Schema: []byte(`{"type":"object","properties":{` +
			`"email":{"type":"string","x-unique":"project"}}}`),
	}))

	doc := validDocument()
	doc.Header.ProjectID = projectID
	doc.Header.TeamID = "team_" + suffix
	doc.Header.ID = userID
	doc.Header.SchemaURL = legacyURL
	doc.Attributes["email"] = json.RawMessage(`"admin-` + suffix + `@example.com"`)
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "user.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))

	require.NoError(t, users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{path}))

	got, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), service.UserQueryOptions{})
	require.NoError(t, err)
	require.Equal(t, seededURL, got.SchemaURL)

	scopes, err := stmts.GetUserUniqueAttributeScopes(ctx, projectID, userID)
	require.NoError(t, err)
	require.Contains(t, scopes, domain.AttributeKey("email"))

	_, err = stmts.GetJSONSchemaByID(ctx, projectID, legacyURL)
	_, missing := errors.AsType[*database.NoRowFoundError](err)
	require.True(t, missing, "no placeholder may be created under the legacy URL, got %v", err)
}

// A project whose release stored the default schema holds it under an id the
// build minted. A document naming the built-in URL, as the bootstrap admin's
// does, imports the user against that schema.
func TestImport_defaultSchemaURLUsesTheDeployedSchema(t *testing.T) {
	ctx := t.Context()
	v2Pool := testPool(t)
	stmts := v2Pool.Statements()

	suffix := rand.Text()
	projectID := "proj_local_" + suffix
	userID := "user_" + suffix
	require.NoError(t, stmts.CreateProject(ctx, &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{},
	}))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })

	objectType := "human-user"
	deployed := &domain.JSONSchema{
		ProjectID:  projectID,
		ObjectType: &objectType,
		Kind:       domain.JSONSchemaKindUnknown,
		Schema: []byte(`{"type":"object","objectType":"human-user","properties":{` +
			`"email":{"type":"string","x-unique":"project"}}}`),
	}
	require.NoError(t, stmts.CreateJSONSchema(ctx, deployed))

	builtinURL := testBuiltinBases.Canonical() + "/default-human-user.json"
	doc := validDocument()
	doc.Header.ProjectID = projectID
	doc.Header.TeamID = "team_" + suffix
	doc.Header.ID = userID
	doc.Header.SchemaURL = builtinURL
	doc.Attributes["email"] = json.RawMessage(`"admin-` + suffix + `@example.com"`)
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "user.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))

	require.NoError(t, users.Import(ctx, v2Pool, testHasher(t), "postgres", testBuiltinBases, []string{path}))

	got, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), service.UserQueryOptions{})
	require.NoError(t, err)
	require.Equal(t, deployed.URL, got.SchemaURL)

	_, err = stmts.GetJSONSchemaByID(ctx, projectID, builtinURL)
	_, missing := errors.AsType[*database.NoRowFoundError](err)
	require.True(t, missing, "no placeholder may be created under the built-in URL, got %v", err)
}

// writeUserFile writes a valid user document carrying the given IDs and returns
// its path.
func writeUserFile(t *testing.T, projectID, teamID, userID string) string {
	t.Helper()
	doc := validDocument()
	doc.Header.ProjectID = projectID
	doc.Header.TeamID = teamID
	doc.Header.ID = userID
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "user.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}
