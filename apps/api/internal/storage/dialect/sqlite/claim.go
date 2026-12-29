package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authattempt"
)

const (
	createClaimChallengeStmt = `INSERT INTO claim_challenges (id, project_id, initiating_secret_hash, status, expires_at, created_at, correlation_id)
VALUES (?, ?, ?, ?, ?, ?, ?)`

	getClaimChallengeStmt = `SELECT id, project_id, initiating_secret_hash, status, expires_at, created_at, correlation_id
FROM claim_challenges WHERE id = ? AND project_id = ?`

	markClaimChallengeCompletedStmt = `UPDATE claim_challenges SET status = 'completed'
WHERE id = ? AND project_id = ? AND status = 'pending'`
)

type claimStatements struct{ statement }

func newClaimStatements(client queryExecutor) claimStatements {
	return claimStatements{client: client}
}

// CreateChallenge implements [service.ClaimStatements].
func (s claimStatements) CreateChallenge(ctx context.Context, entity *domain.ClaimChallenge) error {
	now := nowUnixNano()
	_, err := s.client.Exec(ctx, createClaimChallengeStmt,
		entity.ID, entity.ProjectID, entity.InitiatingSecretHash, entity.Status.String(), entity.ExpiresAt.UnixNano(), now,
		authattempt.EmptyStringArg(entity.CorrelationID),
	)
	if err != nil {
		return wrapError(err)
	}
	entity.CreatedAt = timeFromUnixNano(now)
	return nil
}

// GetChallengeByID implements [service.ClaimStatements].
func (s claimStatements) GetChallengeByID(ctx context.Context, projectID, id string) (*domain.ClaimChallenge, error) {
	row := s.client.QueryRow(ctx, getClaimChallengeStmt, id, projectID)
	challenge, err := scanClaimChallengeRow(row)
	if err != nil {
		return nil, wrapError(err)
	}
	return challenge, nil
}

// MarkChallengeCompleted implements [service.ClaimStatements].
func (s claimStatements) MarkChallengeCompleted(ctx context.Context, projectID, id string) error {
	n, err := execAffected(ctx, s.client, markClaimChallengeCompletedStmt, id, projectID)
	if err != nil {
		return err
	}
	if n == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

func scanClaimChallengeRow(row *sql.Row) (*domain.ClaimChallenge, error) {
	var (
		challenge     domain.ClaimChallenge
		status        string
		expiresNano   int64
		createdNano   int64
		correlationID sql.NullString
	)
	if err := row.Scan(
		&challenge.ID, &challenge.ProjectID, &challenge.InitiatingSecretHash,
		&status, &expiresNano, &createdNano, &correlationID,
	); err != nil {
		return nil, err
	}
	challenge.CorrelationID = correlationID.String
	challenge.Status = domain.ClaimChallengeStatus(status)
	challenge.ExpiresAt = timeFromUnixNano(expiresNano)
	challenge.CreatedAt = timeFromUnixNano(createdNano)
	return &challenge, nil
}

var _ service.ClaimStatements = (*claimStatements)(nil)
