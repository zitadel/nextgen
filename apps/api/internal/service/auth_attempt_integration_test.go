//go:build postgres_integration

package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// newAuthAttemptServiceForIntegration wires the service with real statement pools.
// The password hashers, the verifier and the authentication policy are nil
// because these tests exercise only the user-proof path, which never touches
// them.
func newAuthAttemptServiceForIntegration(v2Pool service.StatementPool) service.AuthAttemptService {
	return service.NewAuthAttemptService(
		v2Pool,
		service.SessionStatementsResolver{Pool: v2Pool},
		service.UserStatementsLookup{Pool: v2Pool},
		service.StatementsUserRefResolver{Pool: v2Pool},
		nil,
		nil,
		nil,
	)
}

// issueUserChallenge creates a fresh attempt and binds a user challenge,
// returning the ids needed to drive VerifyProof.
func issueUserChallenge(t *testing.T, svc service.AuthAttemptService, projectID string) (attemptID, challengeID string) {
	t.Helper()
	attempt, err := svc.Create(t.Context(), service.CreateAuthAttemptInput{ProjectID: projectID})
	require.NoError(t, err)

	issued, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
		ProjectID: projectID,
		AttemptID: attempt.ID,
		Challenge: service.UserChallenge{},
	})
	require.NoError(t, err)
	ch, ok := issued.ChallengeByType(domain.AuthCheckTypeUser)
	require.True(t, ok)
	return attempt.ID, ch.GetID()
}

func TestAuthAttemptService_VerifyProof_integration(t *testing.T) {
	svc := newAuthAttemptServiceForIntegration(integrationPoolOrFail(t))

	t.Run("user_not_found_records_failure_on_bound_challenge", func(t *testing.T) {
		projectID := "p-aa-not-found-" + time.Now().Format("150405.000000")
		ensureProject(t, projectID)
		attemptID, challengeID := issueUserChallenge(t, svc, projectID)

		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   projectID,
			AttemptID:   attemptID,
			ChallengeID: challengeID,
			// The direct-API proof: the flow path needs a stored schema to scope
			// its lookup, and this bare project holds none.
			Proof: service.UserProof{LoginName: "ghost@example.com"},
		})
		require.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))

		attempt, err := svc.GetByID(t.Context(), projectID, attemptID)
		require.NoError(t, err)
		ch, ok := attempt.ChallengeByType(domain.AuthCheckTypeUser)
		require.True(t, ok)
		assert.Equal(t, uint16(1), ch.GetFailureCount())
		assert.False(t, ch.GetLastFailedAt().IsZero())
	})

	t.Run("stale_challenge_id_leaves_row_untouched", func(t *testing.T) {
		projectID := "p-aa-stale-" + time.Now().Format("150405.000000")
		ensureProject(t, projectID)
		attemptID, _ := issueUserChallenge(t, svc, projectID)

		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   projectID,
			AttemptID:   attemptID,
			ChallengeID: "ch_does_not_exist",
			Proof:       service.UserProof{AttributeName: "email", LoginName: "alice@example.com"},
		})
		require.ErrorIs(t, err, domain.ErrAuthAttemptStaleChallenge())

		attempt, err := svc.GetByID(t.Context(), projectID, attemptID)
		require.NoError(t, err)
		ch, ok := attempt.ChallengeByType(domain.AuthCheckTypeUser)
		require.True(t, ok)
		assert.Zero(t, ch.GetFailureCount())
		assert.True(t, ch.GetLastFailedAt().IsZero())
	})
}

// createIntegrationUser stores a user the flow's identifier lookup finds by
// email.
func createIntegrationUser(t *testing.T, projectID, userID, email string) {
	t.Helper()
	action := newRegistrationCreateUserAction(t, projectID, userID, email)
	require.NoError(t, action.Prepare(t.Context()))
	require.NoError(t, integrationPoolOrFail(t).Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		return action.Apply(ctx, tx.Statements())
	}))
}

// A flow submit works from the attempt it read when it started (the request's
// attempt cache). When another request verified a credential for the
// attempt's user since, that read is stale: the in-memory check that the user
// cannot change once authenticated passes on it. The write's own guard must
// refuse the change all the same, with the error the in-memory check gives,
// and drop the stale read.
func TestAuthAttemptService_StaleReadCannotChangeTheUser_integration(t *testing.T) {
	pool := integrationPoolOrFail(t)
	svc := newAuthAttemptServiceForIntegration(pool)
	projectID := "p-aa-user-guard-" + uniqueIntegrationSuffix(t)
	ensureProject(t, projectID)
	objectType := "user"
	schema := &domain.JSONSchema{
		ProjectID:  projectID,
		RevisionID: registrationTestSchemaURL,
		ObjectType: &objectType,
		Kind:       domain.JSONSchemaKindUserSchema,
		Schema: []byte(`{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"$id": "` + registrationTestSchemaURL + `",
			"type": "object",
			"properties": {"email": {"type": "string", "format": "email", "x-unique": "project"}}
		}`),
	}
	require.NoError(t, pool.Statements().CreateJSONSchema(t.Context(), schema))
	createIntegrationUser(t, projectID, "user_other", "other@example.com")

	attempt, err := svc.Create(t.Context(), service.CreateAuthAttemptInput{ProjectID: projectID})
	require.NoError(t, err)
	_, err = pool.Statements().SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorUser{UserID: "user_first"}, "user_first")
	require.NoError(t, err)

	// This request reads the attempt, identified and nothing more, and issues
	// a user challenge on it.
	ctx := service.WithRequestAttemptCache(t.Context())
	issued, err := svc.IssueChallenge(ctx, service.IssueChallengeInput{
		ProjectID: projectID,
		AttemptID: attempt.ID,
		Challenge: service.UserChallenge{},
	})
	require.NoError(t, err)
	challenge, ok := issued.ChallengeByType(domain.AuthCheckTypeUser)
	require.True(t, ok)

	// Another request verifies the attempt's user's password.
	_, err = pool.Statements().SetAuthAttemptFactor(t.Context(), projectID, attempt.ID, &domain.AuthFactorPassword{}, "user_first")
	require.NoError(t, err)

	_, err = svc.VerifyProof(ctx, service.VerifyProofInput{
		ProjectID:   projectID,
		AttemptID:   attempt.ID,
		ChallengeID: challenge.GetID(),
		Proof: service.UserProof{
			AttributeName: "email",
			UserSchemaURL: schema.RevisionID,
			LoginName:     "other@example.com",
		},
	})
	require.ErrorIs(t, err, domain.ErrAuthAttemptInvalidRequest())
	assert.Contains(t, err.Error(), "The user must not be changed after it was authenticated.")

	// The request's next read is fresh: it sees the password.
	reread, err := svc.GetByID(ctx, projectID, attempt.ID)
	require.NoError(t, err)
	assert.Equal(t, "user_first", reread.ResolvedUserID())
	_, verified := reread.FactorByType(domain.AuthCheckTypePassword)
	assert.True(t, verified, "the stale read was dropped")
}
