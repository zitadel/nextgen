//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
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
