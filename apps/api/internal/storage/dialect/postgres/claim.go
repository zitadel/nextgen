package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authattempt"
)

const (
	createClaimChallengeStmt = `INSERT INTO zitadel_nextgen.claim_challenges (id, project_id, initiating_secret_hash, status, expires_at, correlation_id) VALUES ($1, $2, $3, $4, $5, $6) RETURNING created_at`

	getClaimChallengeStmt = `SELECT id, project_id, initiating_secret_hash, status, expires_at, created_at, correlation_id FROM zitadel_nextgen.claim_challenges WHERE id = $1 AND project_id = $2`

	markClaimChallengeCompletedStmt = `UPDATE zitadel_nextgen.claim_challenges SET status = 'completed' WHERE id = $1 AND project_id = $2 AND status = 'pending'`
)

type claimStatements struct{ statement }

func newClaimStatements(client queryExecutor) claimStatements {
	return claimStatements{
		client: client,
	}
}

// CreateChallenge implements [service.ClaimStatements].
func (s claimStatements) CreateChallenge(ctx context.Context, entity *domain.ClaimChallenge) error {
	err := s.client.QueryRow(ctx, createClaimChallengeStmt,
		entity.ID, entity.ProjectID, entity.InitiatingSecretHash, entity.Status.String(), entity.ExpiresAt,
		authattempt.EmptyStringArg(entity.CorrelationID),
	).Scan(&entity.CreatedAt)
	if err != nil {
		return wrapError(err)
	}
	return nil
}

// GetChallengeByID implements [service.ClaimStatements].
func (s claimStatements) GetChallengeByID(ctx context.Context, projectID, id string) (*domain.ClaimChallenge, error) {
	rows, err := s.client.Query(ctx, getClaimChallengeStmt, id, projectID)
	if err != nil {
		return nil, wrapError(err)
	}
	challenge, err := pgx.CollectExactlyOneRow(rows, scanClaimChallenge)
	if err != nil {
		return nil, wrapError(err)
	}
	return challenge, nil
}

// MarkChallengeCompleted implements [service.ClaimStatements].
func (s claimStatements) MarkChallengeCompleted(ctx context.Context, projectID, id string) error {
	tag, err := s.client.Exec(ctx, markClaimChallengeCompletedStmt, id, projectID)
	if err != nil {
		return wrapError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

func scanClaimChallenge(row pgx.CollectableRow) (*domain.ClaimChallenge, error) {
	challenge := new(domain.ClaimChallenge)
	var (
		status        string
		correlationID *string
	)
	if err := row.Scan(
		&challenge.ID,
		&challenge.ProjectID,
		&challenge.InitiatingSecretHash,
		&status,
		&challenge.ExpiresAt,
		&challenge.CreatedAt,
		&correlationID,
	); err != nil {
		return nil, err
	}
	if correlationID != nil {
		challenge.CorrelationID = *correlationID
	}
	challenge.Status = domain.ClaimChallengeStatus(status)
	return challenge, nil
}

var _ service.ClaimStatements = (*claimStatements)(nil)
