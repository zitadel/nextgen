//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	api "go.zitadel.com/zitadel/v5/api"
)

// importPassword is the password every fixture below was hashed from, except
// Firebase's, which is the example Firebase publishes with its own scrypt
// tool (https://github.com/firebase/scrypt).
const importPassword = "old-password-1"

// importFixture is one hash format an import brings, named by the recipe in
// the zitadel-bring-users skill that produces it.
type importFixture struct {
	recipe   string
	hash     string
	password string
	// rehashed: the first sign-in moves the hash to the project's method,
	// bcrypt cost 10 in the harness, so a bcrypt cost 10 hash stays.
	rehashed bool
}

var importFixtures = []importFixture{
	{recipe: "clerk-bcrypt", hash: "$2a$10$dHpID/ku1PaNi.urxpERUO0.tClfc6cCamyJiuiAjss1c0F6zKV5a", password: importPassword},
	{recipe: "auth0-bcrypt-2b", hash: "$2b$10$dHpID/ku1PaNi.urxpERUO0.tClfc6cCamyJiuiAjss1c0F6zKV5a", password: importPassword},
	// A cost below the deployment's minimum still verifies and moves to the
	// project's method: the source held it, and the maximum is what guards
	// the server.
	{recipe: "below-minimum-bcrypt", hash: "$2a$08$b3CUNpcWnBvBEQV3xqxdleKSu9rcCTge2cu16Rhx4NXQxSpIiuf4W", password: importPassword, rehashed: true},
	{recipe: "own-argon2id", hash: "$argon2id$v=19$m=8192,t=1,p=1$GAKrANdHxjLcH1OhaTADXQ$HprL48YYgJqYadh9g31BVXm36aLcfCHoFELYQlXrbQQ", password: importPassword, rehashed: true},
	{recipe: "own-scrypt", hash: "$scrypt$ln=12,r=8,p=1$1syYb4lQJwirpt9cYNCYJA$k4wnk4RK41E+2WqhKx8qv8rsV3Tlc2WPsUCXBGwAzJ8", password: importPassword, rehashed: true},
	{recipe: "django-pbkdf2-sha256", hash: "$pbkdf2-sha256$100000$TOcZ6LhTonn/nTLugdr/Kg$vmoheLBa8ewwZms5eLdfOTxVohKE9LLm/PsAkFXKlmY", password: importPassword, rehashed: true},
	{recipe: "linux-sha256-crypt", hash: "$5$saltsalt$9TS8wZQ/24ynxVCdBlMQiNUjVr7wrQlkx2UivDDpGS4", password: importPassword, rehashed: true},
	{recipe: "md5-crypt", hash: "$1$saltsalt$GBbrfwbdQvQOZCAaBwuGR0", password: importPassword, rehashed: true},
	{recipe: "md5-salted", hash: "$md5salted-suffix$pepper$01IiYLdBfzPPvBU//tFtLQ==", password: importPassword, rehashed: true},
	{recipe: "wordpress-phpass", hash: "$P$6abcdefghwivq7ekwue0KNIV6jugUn/", password: importPassword, rehashed: true},
	{recipe: "drupal7", hash: "$S$Dabcdefghbbp/KVAyX3BLJ1n47/oXCon9k1wRw/k6skkkUO/FJmh", password: importPassword, rehashed: true},
	{
		recipe: "firebase-scrypt",
		hash: "$firebase-scrypt$mem_cost=14,rounds=8" +
			"$jxspr8Ki0RYycVU8zykbdLGjFQ3McFUH0uiiTvC8pVMXAn210wjLNmdZJzxUECKbm0QsEmYUSDzZvpjeJ9WmXA==" +
			"$Bw==$42xEC+ixf3L2lw==" +
			"$lSrfV15cpx95/sZS2W9c9Kp6i/LVgQNDNC/qzrCnh1SAyZvqmZqAjTdn3aoItz+VHjoZilo78198JAdRuid5lQ==",
		password: "user1password",
		rehashed: true,
	},
}

// importUser names no schema: the import takes the one sign-up uses.
func importUser(id, email, hash string) api.ImportUser {
	user := api.ImportUser{
		ID:         id,
		Attributes: api.ImportUserAttributes{"email": []byte(`"` + email + `"`)},
	}
	if hash != "" {
		user.Password = api.NewOptImportUserPassword(api.ImportUserPassword{EncodedHash: hash})
	}
	return user
}

func importUsers(t *testing.T, client *helpers.ApiClient, projectID string, users ...api.ImportUser) []api.ImportUserResult {
	t.Helper()
	resp, err := client.ImportUsers(t.Context(), &api.ImportUsersRequest{Source: "shop", Users: users},
		api.ImportUsersParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	res, ok := resp.(*api.ImportUsersResponse)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	require.Len(t, res.Users, len(users))
	return res.Users
}

func getUserSchema(t *testing.T, client *helpers.ApiClient, userID string) string {
	t.Helper()
	resp, err := client.GetUser(t.Context(), api.GetUserParams{UserID: api.UserID(userID)})
	require.NoError(t, err)
	user, ok := resp.(*api.User)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	return user.Schema
}

func verifiedEmail(t *testing.T, projectID, userID string) string {
	t.Helper()
	email, err := harness.EnsureServiceDB(t).Statements().GetUserVerifiedEmail(t.Context(), projectID, userID)
	require.NoError(t, err)
	return email
}

func storedHash(t *testing.T, projectID, userID string) string {
	t.Helper()
	pw, err := harness.EnsureServiceDB(t).Statements().GetUserPassword(t.Context(), database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	require.NoError(t, err)
	return pw.EncodedHash
}

func signInWithPassword(t *testing.T, client *helpers.ApiClient, project *domain.Project, email, password string) {
	t.Helper()
	attemptID := newAttempt(t, client, project)
	verifyAttemptProof(t, client, attemptID, api.ChallengeMethodIdentifier, identifierProof(email))
	signedIn := verifyAttemptProof(t, client, attemptID, api.ChallengeMethodPassword, &api.VerifyChallengeRequest{
		OneOf: api.NewPasswordProofVerifyChallengeRequestSum(api.PasswordProof{Password: password}),
	})
	require.Contains(t, completedMethods(signedIn), api.FactorMethodPassword, "%s signs in with the old password", email)
}

// An agent imports an app's users with their hashes: each format signs in
// with the old password and moves to the project's method, one bad user fails
// beside the good ones, and the same call again changes nothing.
func TestImportUsers_EveryHashFormatSignsIn(t *testing.T) {
	t.Parallel()
	f := newApplicationFixture(t)
	f.create(t, shopApplication(webClient("web", "")))
	client := attemptClient(t, f.project)

	users := make([]api.ImportUser, 0, len(importFixtures)+1)
	for _, fx := range importFixtures {
		users = append(users, importUser("u_"+fx.recipe, fx.recipe+"@shop.example", fx.hash))
	}
	// One user names the schema sign-up uses; the rest leave it out.
	users[0].Schema = api.NewOptString(defaultSchemaURL())
	users = append(users, importUser("u_ldap", "ldap@shop.example", "{SSHA}W6ph5Mm5Pz8GgiULbPgzG37mj9g="))

	results := importUsers(t, client, f.project.ID, users...)
	userIDs := map[string]string{}
	for i, fx := range importFixtures {
		r := results[i]
		require.Equal(t, api.ImportUserResultStatusCreated, r.Status, "%s: %s", fx.recipe, helpers.MustMarshal(t, r))
		assert.Equal(t, "u_"+fx.recipe, r.ID)
		userIDs[fx.recipe] = r.UserID.Value
	}
	// A user that names no schema has the one sign-up uses, the one the
	// first user named.
	named := getUserSchema(t, client, userIDs[importFixtures[0].recipe])
	assert.Equal(t, named, getUserSchema(t, client, userIDs[importFixtures[1].recipe]))
	failed := results[len(importFixtures)]
	assert.Equal(t, api.ImportUserResultStatusFailed, failed.Status)
	assert.Equal(t, "user.password_hash_unsupported", failed.Code.Value)
	assert.False(t, failed.UserID.IsSet(), "a failed new user leaves nothing behind")

	for _, fx := range importFixtures {
		t.Run(fx.recipe, func(t *testing.T) {
			signInWithPassword(t, client, f.project, fx.recipe+"@shop.example", fx.password)
			after := storedHash(t, f.project.ID, userIDs[fx.recipe])
			if fx.rehashed {
				assert.True(t, strings.HasPrefix(after, "$2a$10$"), "moved to the project's method, got %.12s", after)
			} else {
				assert.Equal(t, fx.hash, after)
			}
		})
	}

	// The same call again: every user is there, nothing differs. The bad
	// user still fails.
	again := importUsers(t, client, f.project.ID, users...)
	for i := range importFixtures {
		assert.Equal(t, api.ImportUserResultStatusUnchanged, again[i].Status, helpers.MustMarshal(t, again[i]))
		assert.Equal(t, results[i].UserID, again[i].UserID)
	}
	assert.Equal(t, api.ImportUserResultStatusFailed, again[len(importFixtures)].Status)

	// An attribute change updates the user and keeps the password the user
	// has: an import never replaces one.
	clerk := importFixtures[0]
	moved := importUser("u_"+clerk.recipe, "renamed@shop.example", "$2a$10$abcdefghijklmnopqrstuuJ5H7nqGyXfCk7nCuFWuj2HTfOjYbyAi")
	updated := importUsers(t, client, f.project.ID, moved)
	assert.Equal(t, api.ImportUserResultStatusUpdated, updated[0].Status, helpers.MustMarshal(t, updated[0]))
	assert.Equal(t, clerk.hash, storedHash(t, f.project.ID, userIDs[clerk.recipe]))
	signInWithPassword(t, client, f.project, "renamed@shop.example", clerk.password)

	// A verified email is recorded with the user, and a changed one again;
	// the same call after that changes nothing.
	verified := importUser("u_verified", "verified@shop.example", "")
	verified.EmailVerified = api.NewOptBool(true)
	created := importUsers(t, client, f.project.ID, verified)
	require.Equal(t, api.ImportUserResultStatusCreated, created[0].Status, helpers.MustMarshal(t, created[0]))
	assert.Equal(t, "verified@shop.example", verifiedEmail(t, f.project.ID, created[0].UserID.Value))
	unchanged := importUsers(t, client, f.project.ID, verified)
	assert.Equal(t, api.ImportUserResultStatusUnchanged, unchanged[0].Status, helpers.MustMarshal(t, unchanged[0]))
	verified.Attributes["email"] = []byte(`"moved@shop.example"`)
	changed := importUsers(t, client, f.project.ID, verified)
	assert.Equal(t, api.ImportUserResultStatusUpdated, changed[0].Status, helpers.MustMarshal(t, changed[0]))
	assert.Equal(t, "moved@shop.example", verifiedEmail(t, f.project.ID, created[0].UserID.Value))
	assert.Empty(t, verifiedEmail(t, f.project.ID, userIDs[clerk.recipe]), "no email_verified, none recorded")

	// The user carries the app link the import is idempotent by.
	links, err := client.ListUserIdentityLinks(t.Context(), api.ListUserIdentityLinksParams{UserID: api.UserID(userIDs[clerk.recipe])})
	require.NoError(t, err)
	page, ok := links.(*api.ListUserIdentityLinksResponse)
	require.True(t, ok, helpers.MustMarshal(t, links))
	require.Len(t, page.IdentityLinks, 1)
	assert.Equal(t, "app:shop", page.IdentityLinks[0].Source.Value)
	assert.False(t, page.IdentityLinks[0].ConnectionID.IsSet())

	// The events say import and never hold a hash.
	events := projectEventsJSON(t, f.project.ID)
	assert.Contains(t, events, `"source":"import"`)
	assert.Contains(t, events, `"source":"app:shop"`)
	for _, fx := range importFixtures {
		assert.NotContains(t, events, fx.hash)
	}
}

func TestImportUsers_Refusals(t *testing.T) {
	t.Parallel()
	f := newApplicationFixture(t)
	f.create(t, shopApplication(webClient("web", "")))
	client := attemptClient(t, f.project)

	t.Run("unknown source", func(t *testing.T) {
		resp, err := client.ImportUsers(t.Context(), &api.ImportUsersRequest{
			Source: "nope",
			Users:  []api.ImportUser{importUser("u_1", "one@shop.example", "")},
		}, api.ImportUsersParams{ProjectID: api.ProjectID(f.project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ImportUsersBadRequest{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("user.invalid"), resp.(*api.ImportUsersBadRequest).Code)
	})

	t.Run("per user failures", func(t *testing.T) {
		badLink := importUser("u_link", "link@shop.example", "")
		badLink.IdentityLinks = []api.ImportIdentityLink{{IdpID: "idp_unknown", Subject: "123"}}
		results := importUsers(t, client, f.project.ID,
			importUser("u_ok", "ok@shop.example", ""),
			importUser("u_ok", "twice@shop.example", ""),
			importUser("u_taken", "ok@shop.example", ""),
			importUser("u_dear", "dear@shop.example", "$2a$31$abcdefghijklmnopqrstuuSzz6p1x9p3bk9IhR6U5OxIsH6p7.Gmq"),
			badLink,
		)
		assert.Equal(t, api.ImportUserResultStatusCreated, results[0].Status, helpers.MustMarshal(t, results[0]))
		assert.Equal(t, "user.invalid", results[1].Code.Value, "the id twice in one call")
		assert.Equal(t, "user.already_exists", results[2].Code.Value, "an email another user holds")
		assert.Equal(t, "user.password_hash_invalid", results[3].Code.Value, "a cost above the maximum")
		assert.Equal(t, "user.invalid", results[4].Code.Value, "an idp of no such id")
	})
}

// projectEventsJSON is the payload of every event of the project, read from
// storage, as one string.
func projectEventsJSON(t *testing.T, projectID string) string {
	t.Helper()
	res, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), &database.ListOptions[domain.EventField]{
		Filter: database.Equal(database.Col(domain.EventFieldProjectID), projectID),
	})
	require.NoError(t, err)
	var all bytes.Buffer
	for _, event := range res.Items {
		if len(event.Payload) > 0 {
			require.NoError(t, json.Compact(&all, event.Payload))
		}
	}
	return all.String()
}
