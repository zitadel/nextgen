//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	api "go.zitadel.com/zitadel/v5/api"
)

// An identity assertion of a team connection's provider names a person the
// way a sign-in through the connection does: the link decides, and without
// one the connection creates only a verified email of its domains, owned by
// the team, and never takes over an account by its email.
func TestTeamSubjectResolve(t *testing.T) {
	f := newTeamSSOFixture(t)
	connection := f.connect(t, "acme.example")
	subjects := harness.TeamSubjectService(t)
	resolve := func(t *testing.T, subject, email string, verified bool) (*service.ResolvedTeamSubject, error) {
		t.Helper()
		return subjects.Resolve(t.Context(), service.ResolveTeamSubjectInput{
			ProjectID:     f.project.ID,
			Issuer:        f.okta.srv.URL,
			Subject:       subject,
			Email:         email,
			EmailVerified: verified,
		})
	}

	t.Run("an issuer no team connection has", func(t *testing.T) {
		_, err := subjects.Resolve(t.Context(), service.ResolveTeamSubjectInput{
			ProjectID: f.project.ID, Issuer: "https://other.okta.example", Subject: "okta-sub-x",
			Email: "x@acme.example", EmailVerified: true,
		})
		assert.ErrorIs(t, err, domain.ErrTeamConnectionNotFound())
	})

	t.Run("a verified email of the domains creates the team's user, then finds it", func(t *testing.T) {
		created, err := resolve(t, "okta-sub-hana", "hana@acme.example", true)
		require.NoError(t, err)
		assert.True(t, created.Created)
		assert.Equal(t, f.team.ID, created.TeamID)
		assert.Equal(t, connection.IdpID, created.ConnectionID)
		user, err := f.userByEmail(t, "hana@acme.example")
		require.NoError(t, err)
		assert.Equal(t, created.UserID, user.ID)
		require.NotNil(t, user.LifecycleOwnerTeamID)
		assert.Equal(t, f.team.ID, *user.LifecycleOwnerTeamID, "the team owns the people its connection creates")
		link, err := f.linkFor(t, connection.IdpID, "okta-sub-hana")
		require.NoError(t, err)
		assert.Equal(t, user.ID, link.UserID)

		again, err := resolve(t, "okta-sub-hana", "hana@acme.example", true)
		require.NoError(t, err)
		assert.False(t, again.Created)
		assert.Equal(t, created.UserID, again.UserID)
	})

	t.Run("no one is created for an email the provider does not vouch for", func(t *testing.T) {
		_, err := resolve(t, "okta-sub-ivan", "ivan@acme.example", false)
		assert.ErrorIs(t, err, domain.ErrTeamConnectionCreationRefused())
		_, err = resolve(t, "okta-sub-ivan", "ivan@elsewhere.example", true)
		assert.ErrorIs(t, err, domain.ErrTeamConnectionCreationRefused())
		_, err = f.userByEmail(t, "ivan@acme.example")
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})

	t.Run("an account with the email is not taken over", func(t *testing.T) {
		existing := "user_" + helpers.RandString(8)
		createAttemptUser(t, f.project, f.team, defaultSchemaURL(), existing, map[string]string{"email": "jo@acme.example"})
		_, err := resolve(t, "okta-sub-attacker", "jo@acme.example", true)
		assert.ErrorIs(t, err, domain.ErrUserAlreadyExists())
		_, err = f.linkFor(t, connection.IdpID, "okta-sub-attacker")
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "nothing links the subject to the account")
	})

	t.Run("a connection turned off vouches for no one", func(t *testing.T) {
		off := f.oktaRequest("acme.example")
		off.ClientSecret = api.OptString{}
		off.Enabled = api.NewOptBool(false)
		updated := f.set(t, off)
		require.IsType(t, &api.TeamConnection{}, updated, helpers.MustMarshal(t, updated))
		_, err := resolve(t, "okta-sub-hana", "hana@acme.example", true)
		assert.ErrorIs(t, err, domain.ErrTeamConnectionNotFound())
	})
}

// An issuer leads to one team of a project: a second team's connection with
// it is refused.
func TestSetTeamConnectionRefusesAnotherTeamsIssuer(t *testing.T) {
	f := newTeamSSOFixture(t)
	f.connect(t, "acme.example")
	other, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: f.project.ID,
		Name:      "Other " + helpers.RandString(8),
	})
	require.NoError(t, err)
	resp, err := f.client.SetTeamConnection(t.Context(), f.oktaRequest("other.example"), api.SetTeamConnectionParams{TeamID: api.TeamID(other.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SetTeamConnectionConflict{}, resp, helpers.MustMarshal(t, resp))
	assert.Contains(t, helpers.MustMarshal(t, resp), "team.connection_issuer_taken")
}

// A trusted issuer's subject means nothing here: its email names the one
// member of the team that holds the address as a unique claim, and nobody
// is created or linked.
func TestTeamSubjectResolveMember(t *testing.T) {
	f := newTeamSSOFixture(t)
	subjects := harness.TeamSubjectService(t)
	member := func(t *testing.T, email string) (*service.ResolvedTeamSubject, error) {
		t.Helper()
		return subjects.ResolveMember(t.Context(), service.ResolveTeamMemberInput{
			ProjectID: f.project.ID, TeamID: f.team.ID, Email: email,
		})
	}
	other, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: f.project.ID,
		Name:      "Other " + helpers.RandString(8),
	})
	require.NoError(t, err)

	hana := "user_" + helpers.RandString(8)
	createAttemptUser(t, f.project, f.team, defaultSchemaURL(), hana, map[string]string{"email": "Hana@Acme.example"})
	outsider := "user_" + helpers.RandString(8)
	createAttemptUser(t, f.project, other, defaultSchemaURL(), outsider, map[string]string{"email": "out@acme.example"})
	plain := "user_" + helpers.RandString(8)
	notUnique, err := domain.NewCreateAttribute("email", "plain@acme.example", domain.AttributeUniquenessUnspecified)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID: f.project.ID, SchemaURL: defaultSchemaURL(), ID: plain,
		InitialMembershipTeamID: &f.team.ID, Attributes: domain.CreateAttributes{*notUnique},
	}))

	t.Run("the member with the address, case ignored", func(t *testing.T) {
		found, err := member(t, "hana@acme.EXAMPLE")
		require.NoError(t, err)
		assert.Equal(t, hana, found.UserID)
		assert.Equal(t, f.team.ID, found.TeamID)
		assert.False(t, found.Created)
		assert.Empty(t, found.ConnectionID)
	})

	t.Run("a part of the address is not the address", func(t *testing.T) {
		_, err := member(t, "hana@acme")
		assert.ErrorIs(t, err, domain.ErrUserNotFound())
	})

	t.Run("a user of another team is not a member", func(t *testing.T) {
		_, err := member(t, "out@acme.example")
		assert.ErrorIs(t, err, domain.ErrUserNotFound())
	})

	t.Run("an address that is not a unique claim names no one", func(t *testing.T) {
		_, err := member(t, "plain@acme.example")
		assert.ErrorIs(t, err, domain.ErrUserNotFound())
	})

	t.Run("an unknown address creates no one", func(t *testing.T) {
		_, err := member(t, "new@acme.example")
		assert.ErrorIs(t, err, domain.ErrUserNotFound())
		_, err = f.userByEmail(t, "new@acme.example")
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})

	t.Run("a member who left is not found", func(t *testing.T) {
		resp, err := f.client.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{TeamID: api.TeamID(f.team.ID), UserID: api.UserID(hana)})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteTeamMembershipNoContent{}, resp, helpers.MustMarshal(t, resp))
		_, err = member(t, "hana@acme.example")
		assert.ErrorIs(t, err, domain.ErrUserNotFound())
	})
}
