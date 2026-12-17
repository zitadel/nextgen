//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func TestUserStatements_ListUserLoginGroups(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		objectType := "person"
		require.NoError(t, d.stmts.CreateJSONSchema(ctx, &domain.JSONSchema{
			ProjectID:  projectID,
			URL:        "https://example.com/schemas/person",
			ObjectType: &objectType,
			Kind:       domain.JSONSchemaKindUserSchema,
			Schema:     []byte(`{"type":"object"}`),
		}))
		t.Cleanup(func() {
			_ = d.stmts.DeleteJSONSchemaByID(t.Context(), projectID, "https://example.com/schemas/person")
		})
		personURL := "https://example.com/schemas/person"

		newUser := func(name string, email any, schema string) string {
			t.Helper()
			user := newTestUser(t, projectID, schema, "", name+"@example.com", name)
			if email != nil {
				for i := range user.Attributes {
					if user.Attributes[i].Key == "email" {
						user.Attributes[i].Value = email
					}
				}
			} else {
				user.Attributes = user.Attributes[1:]
			}
			require.NoError(t, d.stmts.CreateUser(ctx, user))
			return user.ID
		}
		setPassword := func(userID string) {
			t.Helper()
			require.NoError(t, d.stmts.SetUserPassword(ctx, &domain.SetUserPassword{ProjectID: projectID, UserID: userID, EncodedHash: "hash"}))
		}
		addPasskey := func(userID, credentialID string) {
			t.Helper()
			require.NoError(t, d.stmts.CreateUserPasskey(ctx, &domain.CreateUserPasskey{
				ProjectID: projectID, UserID: userID, CredentialID: credentialID, PublicKey: []byte{1}, Transports: []string{"internal"},
			}))
		}
		google := createIDPConnection(t, d.stmts, projectID, "google", idpConnectionDocument("https://accounts.example.com"))
		okta := createIDPConnection(t, d.stmts, projectID, "okta", idpConnectionDocument("https://okta.example.com"))
		linkTo := func(connection *domain.IDPConnection, userID, subject string) {
			t.Helper()
			require.NoError(t, d.stmts.CreateIDPIdentityLink(ctx, &domain.IDPIdentityLink{
				ProjectID: projectID, ConnectionID: connection.ID, Subject: subject, UserID: userID,
			}))
		}
		link := func(userID, subject string) {
			t.Helper()
			linkTo(google, userID, subject)
		}

		passwordOnly := newUser("password-only", "a@example.com", personURL)
		setPassword(passwordOnly)
		passwordAndKey := newUser("password-and-key", "b@example.com", personURL)
		setPassword(passwordAndKey)
		setPassword(passwordAndKey)
		addPasskey(passwordAndKey, "cred-b-1")
		addPasskey(passwordAndKey, "cred-b-2")
		anotherPasswordOnly := newUser("another", "c@example.com", personURL)
		setPassword(anotherPasswordOnly)
		linkedWithoutEmail := newUser("linked", nil, personURL)
		link(linkedWithoutEmail, "subject-1")
		link(linkedWithoutEmail, "subject-2")
		oktaOnly := newUser("okta-only", "f@example.com", personURL)
		linkTo(okta, oktaOnly, "okta-subject")
		linkedToBoth := newUser("both", "g@example.com", personURL)
		linkTo(okta, linkedToBoth, "both-okta")
		link(linkedToBoth, "both-google")
		anotherLinkedToBoth := newUser("both-too", "h@example.com", personURL)
		link(anotherLinkedToBoth, "both-too-google")
		linkTo(okta, anotherLinkedToBoth, "both-too-okta")
		linkedWithPassword := newUser("linked-with-password", "i@example.com", personURL)
		setPassword(linkedWithPassword)
		link(linkedWithPassword, "password-google")
		emptyEmail := newUser("empty", "", personURL)
		setPassword(emptyEmail)
		newUser("no-credential", "d@example.com", personURL)
		deactivated := newUser("deactivated", "e@example.com", personURL)
		setPassword(deactivated)
		require.NoError(t, d.stmts.DeactivateUser(ctx, projectID, deactivated))
		untyped := newUser("untyped", nil, schemaURL)
		setPassword(untyped)

		groups, err := d.stmts.ListUserLoginGroups(service.WithAuthzListUnrestricted(ctx), projectID, map[string]string{objectType: "email", "unused": "name"})
		require.NoError(t, err)
		assert.ElementsMatch(t, []domain.UserLoginGroup{
			{ObjectType: "", HasPassword: true, Count: 1},
			{ObjectType: "person", HasPassword: true, Count: 2},
			{ObjectType: "person", HasPassword: true, HasPasskey: true, Count: 1},
			{ObjectType: "person", HasPassword: true, MissingIdentifier: true, Count: 1},
			{ObjectType: "person", SSOConnections: []string{"google"}, MissingIdentifier: true, Count: 1},
			{ObjectType: "person", SSOConnections: []string{"okta"}, Count: 1},
			{ObjectType: "person", SSOConnections: []string{"google", "okta"}, Count: 2},
			{ObjectType: "person", HasPassword: true, SSOConnections: []string{"google"}, Count: 1},
		}, groups)

		groups, err = d.stmts.ListUserLoginGroups(ctx, projectID, nil)
		require.NoError(t, err)
		for _, group := range groups {
			assert.False(t, group.MissingIdentifier, "no identifier is declared")
		}
	})
}
