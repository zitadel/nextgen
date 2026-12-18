//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func newTestChallenge(t *testing.T, projectID string) *domain.ClaimChallenge {
	t.Helper()
	challenge, err := domain.NewClaimChallenge(
		"chal-"+uniqueSuffix(t),
		projectID,
		domaintest.Hashed(t, "secret-"+uniqueSuffix(t)),
		time.Now().Add(time.Hour),
	)
	require.NoError(t, err)
	return challenge
}

func TestClaimStatements_CreateChallenge(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("round_trips_fields_and_sets_created_at", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			challenge := newTestChallenge(t, projectID)
			challenge.CorrelationID = "chain_claim"

			require.NoError(t, d.stmts.CreateChallenge(t.Context(), challenge))
			assert.False(t, challenge.CreatedAt.IsZero())

			got, err := d.stmts.GetChallengeByID(t.Context(), projectID, challenge.ID)
			require.NoError(t, err)
			assert.Equal(t, challenge.ID, got.ID)
			assert.Equal(t, projectID, got.ProjectID)
			assert.Equal(t, challenge.InitiatingSecretHash, got.InitiatingSecretHash)
			assert.Equal(t, domain.ClaimChallengeStatusPending, got.Status)
			assert.WithinDuration(t, challenge.ExpiresAt, got.ExpiresAt, time.Second)
			assert.False(t, got.CreatedAt.IsZero())
			assert.Equal(t, "chain_claim", got.CorrelationID, "the chain the polls and the completion join")
		})

		t.Run("duplicate_id_returns_UniqueError", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			challenge := newTestChallenge(t, projectID)
			require.NoError(t, d.stmts.CreateChallenge(t.Context(), challenge))

			dup := newTestChallenge(t, projectID)
			dup.ID = challenge.ID
			err := d.stmts.CreateChallenge(t.Context(), dup)
			assert.ErrorIs(t, err, new(database.UniqueError))
		})

		t.Run("unknown_project_returns_ForeignKeyError", func(t *testing.T) {
			challenge := newTestChallenge(t, "missing-project-"+uniqueSuffix(t))
			err := d.stmts.CreateChallenge(t.Context(), challenge)
			assert.ErrorIs(t, err, new(database.ForeignKeyError))
		})
	})
}

func TestClaimStatements_GetChallengeByID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("absent_returns_NoRowFoundError", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			_, err := d.stmts.GetChallengeByID(t.Context(), projectID, "missing-challenge-"+uniqueSuffix(t))
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("wrong_project_returns_NoRowFoundError", func(t *testing.T) {
			projectA := ensureProject(t, d.stmts)
			projectB := ensureProject(t, d.stmts)
			challenge := newTestChallenge(t, projectA)
			require.NoError(t, d.stmts.CreateChallenge(t.Context(), challenge))

			_, err := d.stmts.GetChallengeByID(t.Context(), projectB, challenge.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}

func TestClaimStatements_MarkChallengeCompleted(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("pending_becomes_completed", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			challenge := newTestChallenge(t, projectID)
			require.NoError(t, d.stmts.CreateChallenge(t.Context(), challenge))

			require.NoError(t, d.stmts.MarkChallengeCompleted(t.Context(), projectID, challenge.ID))

			got, err := d.stmts.GetChallengeByID(t.Context(), projectID, challenge.ID)
			require.NoError(t, err)
			assert.Equal(t, domain.ClaimChallengeStatusCompleted, got.Status)
		})

		t.Run("second_completion_returns_NoRowFoundError", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			challenge := newTestChallenge(t, projectID)
			require.NoError(t, d.stmts.CreateChallenge(t.Context(), challenge))

			require.NoError(t, d.stmts.MarkChallengeCompleted(t.Context(), projectID, challenge.ID))
			err := d.stmts.MarkChallengeCompleted(t.Context(), projectID, challenge.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("absent_returns_NoRowFoundError", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			err := d.stmts.MarkChallengeCompleted(t.Context(), projectID, "missing-challenge-"+uniqueSuffix(t))
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("wrong_project_returns_NoRowFoundError", func(t *testing.T) {
			projectA := ensureProject(t, d.stmts)
			projectB := ensureProject(t, d.stmts)
			challenge := newTestChallenge(t, projectA)
			require.NoError(t, d.stmts.CreateChallenge(t.Context(), challenge))

			err := d.stmts.MarkChallengeCompleted(t.Context(), projectB, challenge.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))

			// The challenge stays pending: the guard did not touch another project's row.
			got, err := d.stmts.GetChallengeByID(t.Context(), projectA, challenge.ID)
			require.NoError(t, err)
			assert.Equal(t, domain.ClaimChallengeStatusPending, got.Status)
		})
	})
}

// addActiveMembership creates a user and the team sign-up makes for them, as
// their personal team, with their active membership and team.admin on it, and
// returns the team ID.
func addActiveMembership(t *testing.T, stmts service.AllStatements, projectID, schemaURL, teamID, userID string) string {
	t.Helper()
	require.NoError(t, stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Member")))
	ownTeam(t, stmts, projectID, teamID, userID)
	return teamID
}

// ownTeam creates teamID as userID's personal team, as sign-up does: the team
// names them its owner, and they are its active member and admin.
func ownTeam(t *testing.T, stmts service.AllStatements, projectID, teamID, userID string) *domain.AuthzAssignment {
	t.Helper()
	team := newTestTeam(projectID, teamID)
	team.PersonalOwnerUserID = userID
	require.NoError(t, stmts.CreateTeam(t.Context(), team))
	require.NoError(t, stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
		ProjectID: projectID, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive,
	}))
	return makeTeamAdmin(t, stmts, projectID, teamID, userID)
}

// joinTeam creates a team that is no one's personal team and an active
// membership of userID on it. With admin, the user also gets team.admin on it.
func joinTeam(t *testing.T, stmts service.AllStatements, projectID, teamID, userID string, admin bool) {
	t.Helper()
	require.NoError(t, stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
	require.NoError(t, stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
		ProjectID: projectID, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive,
	}))
	if admin {
		makeTeamAdmin(t, stmts, projectID, teamID, userID)
	}
}

// makeTeamAdmin gives userID team.admin on teamID and returns the row.
func makeTeamAdmin(t *testing.T, stmts service.AllStatements, projectID, teamID, userID string) *domain.AuthzAssignment {
	t.Helper()
	asgn := domain.NewTeamAdminAssignment(projectID, teamID, userID)
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), asgn))
	return asgn
}

func TestClaimStatements_GetPersonalTeamForUser(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("single_active_membership_returns_team", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-pt-" + uniqueSuffix(t)
			teamID := addActiveMembership(t, d.stmts, projectID, schemaURL, "team-pt-"+uniqueSuffix(t), userID)

			got, err := d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			require.NoError(t, err)
			assert.Equal(t, teamID, got.ID)
			assert.Equal(t, projectID, got.ProjectID)
			assert.Equal(t, domain.TeamStatusActive, got.Status)
		})

		t.Run("no_membership_returns_NoRowFoundError", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-pt-none-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Loner")))

			_, err := d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("a_team_the_user_was_added_to_never_counts_even_as_admin", func(t *testing.T) {
			// Anyone who admins a team can add a user who has no team yet, and
			// make them admin. That team must not become the one the user's
			// projects go to.
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-pt-adopted-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Adopted")))
			adopting := "team-a-" + uniqueSuffix(t)
			joinTeam(t, d.stmts, projectID, adopting, userID, true)

			_, err := d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
			_, err = d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "no team was made for the user, so sign-up provisions one")

			// The team sign-up makes for them is theirs, though the adopting
			// membership is earlier and also admin.
			own := "team-b-" + uniqueSuffix(t)
			ownTeam(t, d.stmts, projectID, own, userID)
			got, err := d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			require.NoError(t, err)
			assert.Equal(t, own, got.ID)
			personal, err := d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
			require.NoError(t, err)
			assert.Equal(t, own, personal.TeamID)
		})

		t.Run("roles_on_the_own_team_do_not_decide", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-pt-revoked-" + uniqueSuffix(t)
			teamID := "team-a-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Revoked")))
			admin := ownTeam(t, d.stmts, projectID, teamID, userID)
			require.NoError(t, d.stmts.RevokeAuthzAssignment(t.Context(), projectID, admin.ID))

			got, err := d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			require.NoError(t, err)
			assert.Equal(t, teamID, got.ID)
		})

		t.Run("one_personal_team_per_user", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-pt-one-" + uniqueSuffix(t)
			addActiveMembership(t, d.stmts, projectID, schemaURL, "team-a-"+uniqueSuffix(t), userID)

			second := newTestTeam(projectID, "team-b-"+uniqueSuffix(t))
			second.PersonalOwnerUserID = userID
			err := d.stmts.CreateTeam(t.Context(), second)
			assert.ErrorAs(t, err, new(*database.UniqueError))
		})

		t.Run("non_active_membership_excluded", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-pt-inactive-" + uniqueSuffix(t)
			teamID := addActiveMembership(t, d.stmts, projectID, schemaURL, "team-pt-inactive-"+uniqueSuffix(t), userID)

			// Flip the membership to removed while its team stays active: the
			// m.status = 'active' filter must now exclude it.
			_, err := d.stmts.UpdateTeamMembershipStatus(t.Context(), projectID, teamID, userID, domain.MembershipStatusRemoved)
			require.NoError(t, err)

			_, err = d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("an_inactive_personal_team_does_not_fall_back", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-pt-nofallback-" + uniqueSuffix(t)
			teamA := addActiveMembership(t, d.stmts, projectID, schemaURL, "team-a-"+uniqueSuffix(t), userID)
			teamB := "team-b-" + uniqueSuffix(t)
			joinTeam(t, d.stmts, projectID, teamB, userID, true)

			// Removing the user from their own team, or deactivating it, never
			// makes another team they admin theirs.
			_, err := d.stmts.UpdateTeamMembershipStatus(t.Context(), projectID, teamA, userID, domain.MembershipStatusRemoved)
			require.NoError(t, err)
			_, err = d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))

			_, err = d.stmts.DeactivateTeam(t.Context(), projectID, teamA)
			require.NoError(t, err)
			_, err = d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}

// TestClaimStatements_GetPersonalTeamMembership pins the other half of the
// personal-team resolution (#527). GetPersonalTeamForUser answers "may this
// user claim" and so collapses "has no personal team" and "personal team is
// not active" into one NoRowFoundError. Provisioning has to tell those apart,
// because the first needs a team created and the second must be left alone, so
// it asks this question instead: the same team, no active filters.
func TestClaimStatements_GetPersonalTeamMembership(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("no personal team is not-found", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-em-none-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "NoTeam")))

			_, err := d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError),
				"only a user with no personal team may be provisioned one")
		})

		t.Run("a removed membership is returned, not hidden", func(t *testing.T) {
			// The distinction the split exists for: GetPersonalTeamForUser
			// reports not-found here (pinned above by non_active_membership_excluded),
			// so provisioning would read that as "no team" and mint a second one.
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-em-removed-" + uniqueSuffix(t)
			teamID := addActiveMembership(t, d.stmts, projectID, schemaURL, "team-em-removed-"+uniqueSuffix(t), userID)
			_, err := d.stmts.UpdateTeamMembershipStatus(t.Context(), projectID, teamID, userID, domain.MembershipStatusRemoved)
			require.NoError(t, err)

			_, err = d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			require.ErrorIs(t, err, new(database.NoRowFoundError), "claim still refuses the inactive team")

			got, err := d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
			require.NoError(t, err, "provisioning must still see the membership")
			assert.Equal(t, teamID, got.TeamID)
			assert.Equal(t, userID, got.UserID)
			assert.Equal(t, domain.MembershipStatusRemoved, got.Status)
		})

		t.Run("a deactivated personal team is returned, not hidden", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-em-deacteam-" + uniqueSuffix(t)
			teamID := addActiveMembership(t, d.stmts, projectID, schemaURL, "team-em-deac-"+uniqueSuffix(t), userID)
			_, err := d.stmts.DeactivateTeam(t.Context(), projectID, teamID)
			require.NoError(t, err)

			_, err = d.stmts.GetPersonalTeamForUser(t.Context(), projectID, userID)
			require.ErrorIs(t, err, new(database.NoRowFoundError))

			got, err := d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
			require.NoError(t, err, "the membership row survives its team's deactivation")
			assert.Equal(t, teamID, got.TeamID)
			assert.Equal(t, domain.MembershipStatusRemoved, got.Status)
		})

		t.Run("a personal team without the owner's membership reads as removed", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-em-nomember-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "NoMember")))
			team := newTestTeam(projectID, "team-em-nm-"+uniqueSuffix(t))
			team.PersonalOwnerUserID = userID
			require.NoError(t, d.stmts.CreateTeam(t.Context(), team))

			got, err := d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
			require.NoError(t, err)
			assert.Equal(t, team.ID, got.TeamID)
			assert.Equal(t, domain.MembershipStatusRemoved, got.Status)
		})

		t.Run("returns the own team, never an earlier one", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-em-earliest-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Earliest")))

			teamA := "team-em-a-" + uniqueSuffix(t)
			teamB := "team-em-b-" + uniqueSuffix(t)
			joinTeam(t, d.stmts, projectID, teamA, userID, true)
			ownTeam(t, d.stmts, projectID, teamB, userID)

			got, err := d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
			require.NoError(t, err)
			assert.Equal(t, teamB, got.TeamID, "must agree with GetPersonalTeamForUser on which team is personal")
		})
	})
}

// TestClaimStatements_OwningTeamGrant pins the claim source of truth
// (ADR 046 / ADR 054 §2): the active owning-team grant answers claimed-ness,
// export visibility lists it, and the DB keeps it unique per project on every
// dialect (partial index on Postgres/SQLite, NULL_FILTERED owning_team_key
// index on Spanner).
func TestClaimStatements_OwningTeamGrant(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("grant round-trip and revoke", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)

			_, err := d.stmts.GetActiveOwningTeamGrant(t.Context(), projectID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "unclaimed project has no grant")

			teamID := "team-own-" + uniqueSuffix(t)
			asgn := domain.NewClaimTeamAssignment(projectID, teamID)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), asgn))

			grant, err := d.stmts.GetActiveOwningTeamGrant(t.Context(), projectID)
			require.NoError(t, err)
			assert.Equal(t, teamID, grant.PrincipalID)
			assert.Equal(t, domain.AuthzPrincipalTypeTeam, grant.PrincipalType)

			require.NoError(t, d.stmts.RevokeAuthzAssignment(t.Context(), projectID, asgn.ID))
			_, err = d.stmts.GetActiveOwningTeamGrant(t.Context(), projectID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "revoked grant no longer claims")
		})

		t.Run("owning grant with expiry rejected", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			asgn := domain.NewClaimTeamAssignment(projectID, "team-exp-"+uniqueSuffix(t))
			expiresAt := time.Now().Add(time.Hour)
			asgn.ExpiresAt = &expiresAt
			assert.ErrorIs(t, d.stmts.CreateAuthzAssignment(t.Context(), asgn), new(database.CheckError),
				"an expiring owning-team grant must fail the schema CHECK (ADR 054 §2)")
		})

		t.Run("one active owning team per project", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				domain.NewClaimTeamAssignment(projectID, "team-a-"+uniqueSuffix(t))))

			err := d.stmts.CreateAuthzAssignment(t.Context(),
				domain.NewClaimTeamAssignment(projectID, "team-b-"+uniqueSuffix(t)))
			assert.ErrorIs(t, err, new(database.UniqueError),
				"a second active owning-team grant must conflict (ADR 054 §2)")
		})

		// The mirror of GetActiveOwningTeamGrant, asked from the team's side.
		// It backs the guard that refuses to deactivate a team that owns one.
		// The lookup is keyed on the team alone because the row lives on the
		// owned project, which after a claim is not the team's own project.
		t.Run("has active owning team grant", func(t *testing.T) {
			owner := "team-owner-" + uniqueSuffix(t)
			stranger := "team-stranger-" + uniqueSuffix(t)

			owns, err := d.stmts.HasActiveOwningTeamGrant(t.Context(), owner)
			require.NoError(t, err)
			assert.False(t, owns, "a team owning nothing owns nothing")

			projectID := ensureProject(t, d.stmts)
			asgn := domain.NewClaimTeamAssignment(projectID, owner)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), asgn))

			owns, err = d.stmts.HasActiveOwningTeamGrant(t.Context(), owner)
			require.NoError(t, err)
			assert.True(t, owns)

			owns, err = d.stmts.HasActiveOwningTeamGrant(t.Context(), stranger)
			require.NoError(t, err)
			assert.False(t, owns, "ownership is per team, not global")

			require.NoError(t, d.stmts.RevokeAuthzAssignment(t.Context(), projectID, asgn.ID))
			owns, err = d.stmts.HasActiveOwningTeamGrant(t.Context(), owner)
			require.NoError(t, err)
			assert.False(t, owns, "a revoked grant is not ownership")
		})

		// A collaboration grant is not ownership: only (project, team) rows are.
		t.Run("non-owning grants do not count", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			teamID := "team-viewer-" + uniqueSuffix(t)

			asgn := &domain.AuthzAssignment{
				ProjectID:     projectID,
				CatalogID:     domain.SystemCatalogID,
				PrincipalType: domain.AuthzPrincipalTypeTeam,
				PrincipalID:   teamID,
				ObjectType:    "project",
				Relation:      "admin",
			}
			asgn.ApplyScope(domain.NewProjectAssignmentScope())
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), asgn))

			owns, err := d.stmts.HasActiveOwningTeamGrant(t.Context(), teamID)
			require.NoError(t, err)
			assert.False(t, owns, "an admin grant does not make the team the owner")
		})
	})
}

func TestClaimStatements_AdoptPersonalTeam(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("a member's team of that name is adopted once", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-adopt-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Old")))
			team := newTestTeam(projectID, "team-adopt-"+uniqueSuffix(t))
			team.Name = "Personal " + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(t.Context(), team))
			require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
				ProjectID: projectID, TeamID: team.ID, UserID: userID, Status: domain.MembershipStatusRemoved,
			}))

			require.NoError(t, d.stmts.AdoptPersonalTeam(t.Context(), projectID, userID, team.Name))
			got, err := d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
			require.NoError(t, err)
			assert.Equal(t, team.ID, got.TeamID)
			assert.Equal(t, domain.MembershipStatusRemoved, got.Status)

			assert.ErrorIs(t, d.stmts.AdoptPersonalTeam(t.Context(), projectID, userID, team.Name), new(database.NoRowFoundError),
				"a team that has an owner is not adopted again")
		})

		t.Run("a team the user is no member of is not adopted", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-adopt-out-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Out")))
			team := newTestTeam(projectID, "team-adopt-out-"+uniqueSuffix(t))
			team.Name = "Personal " + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(t.Context(), team))

			assert.ErrorIs(t, d.stmts.AdoptPersonalTeam(t.Context(), projectID, userID, team.Name), new(database.NoRowFoundError))
		})

		t.Run("the name is matched as team names are unique, whatever its case", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-adopt-case-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Case")))
			team := newTestTeam(projectID, "team-adopt-case-"+uniqueSuffix(t))
			team.Name = "PERSONAL " + strings.ToUpper(uniqueSuffix(t))
			require.NoError(t, d.stmts.CreateTeam(t.Context(), team))
			require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
				ProjectID: projectID, TeamID: team.ID, UserID: userID, Status: domain.MembershipStatusActive,
			}))

			require.NoError(t, d.stmts.AdoptPersonalTeam(t.Context(), projectID, userID, strings.ToLower(team.Name)))
		})
	})
}

func TestClaimStatements_ReleasePersonalTeam(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		userID := "usr-release-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Gone")))
		team := newTestTeam(projectID, "team-release-"+uniqueSuffix(t))
		team.Name = "Personal " + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), team))
		require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: projectID, TeamID: team.ID, UserID: userID, Status: domain.MembershipStatusActive,
		}))
		require.NoError(t, d.stmts.AdoptPersonalTeam(t.Context(), projectID, userID, team.Name))

		require.NoError(t, d.stmts.ReleasePersonalTeam(t.Context(), projectID, userID))
		_, err := d.stmts.GetPersonalTeamMembership(t.Context(), projectID, userID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "the user has no personal team any more")
		got, err := d.stmts.GetTeamByID(t.Context(), projectID, team.ID)
		require.NoError(t, err)
		assert.Empty(t, got.PersonalOwnerUserID, "the team is an ordinary one")

		require.NoError(t, d.stmts.ReleasePersonalTeam(t.Context(), projectID, userID), "a user with no personal team releases nothing")
	})
}
