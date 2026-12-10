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
	createClaimChallengeStmt = `INSERT INTO claim_challenges (id, project_id, initiating_secret_hash, status, expires_at, created_at, correlation_id, token_encrypted)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	getClaimChallengeStmt = `SELECT id, project_id, initiating_secret_hash, status, expires_at, created_at, correlation_id, token_encrypted
FROM claim_challenges WHERE id = ? AND project_id = ?`

	getOpenClaimChallengeStmt = `SELECT id, project_id, initiating_secret_hash, status, expires_at, created_at, correlation_id, token_encrypted
FROM claim_challenges WHERE project_id = ? AND status = 'pending'`

	markClaimChallengeCompletedStmt = `UPDATE claim_challenges SET status = 'completed'
WHERE id = ? AND project_id = ? AND status = 'pending'`

	// personalTeamForUserStmt resolves the user's personal team without any
	// membership fallback: it picks the user's earliest membership
	// unconditionally (ORDER BY created_at, team_id LIMIT 1) and returns it only
	// when both that membership and its team are active. A deactivated earliest
	// team never falls through to a later membership; zero rows flow to
	// NoRowFoundError.
	personalTeamForUserStmt = `SELECT t.project_id, t.id, t.name, t.status, t.created_at, t.updated_at
FROM (SELECT project_id, team_id, status FROM team_memberships
      WHERE project_id = ? AND user_id = ?
      ORDER BY created_at, team_id LIMIT 1) m
JOIN teams t ON t.project_id = m.project_id AND t.id = m.team_id
WHERE m.status = 'active' AND t.status = 'active'`

	// earliestTeamMembershipStmt is the other half of personalTeamForUserStmt:
	// the same earliest-membership pick, without the active filters and without
	// the team join. personalTeamForUserStmt answers "may this user claim", so
	// it collapses "holds no membership" and "personal team is deactivated" into
	// one NoRowFoundError. Provisioning has to tell those apart -- the first
	// needs a team created, the second must be left alone -- so it asks this
	// question instead. Zero rows here means the user truly holds no membership.
	earliestTeamMembershipStmt = `SELECT project_id, team_id, user_id, status, created_at, updated_at
FROM team_memberships WHERE project_id = ? AND user_id = ?
ORDER BY created_at, team_id LIMIT 1`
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
		authattempt.EmptyStringArg(entity.CorrelationID), authattempt.EmptyStringArg(entity.TokenEncrypted),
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

// GetOpenChallenge implements [service.ClaimStatements].
func (s claimStatements) GetOpenChallenge(ctx context.Context, projectID string) (*domain.ClaimChallenge, error) {
	row := s.client.QueryRow(ctx, getOpenClaimChallengeStmt, projectID)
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

// GetPersonalTeamForUser implements [service.ClaimStatements].
func (s claimStatements) GetPersonalTeamForUser(ctx context.Context, projectID, userID string) (*domain.Team, error) {
	rows, err := s.client.Query(ctx, personalTeamForUserStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	team, err := collectExactlyOneRow(rows, scanTeam)
	if err != nil {
		return nil, wrapError(err)
	}
	return team, nil
}

// GetEarliestTeamMembership implements [service.ClaimStatements].
func (s claimStatements) GetEarliestTeamMembership(ctx context.Context, projectID, userID string) (*domain.TeamMembership, error) {
	rows, err := s.client.Query(ctx, earliestTeamMembershipStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	membership, err := collectExactlyOneRow(rows, scanTeamMembership)
	if err != nil {
		return nil, wrapError(err)
	}
	return membership, nil
}

func scanClaimChallengeRow(row *sql.Row) (*domain.ClaimChallenge, error) {
	var (
		challenge     domain.ClaimChallenge
		status        string
		expiresNano   int64
		createdNano   int64
		correlationID sql.NullString
		token         sql.NullString
	)
	if err := row.Scan(
		&challenge.ID, &challenge.ProjectID, &challenge.InitiatingSecretHash,
		&status, &expiresNano, &createdNano, &correlationID, &token,
	); err != nil {
		return nil, err
	}
	challenge.CorrelationID = correlationID.String
	challenge.TokenEncrypted = token.String
	challenge.Status = domain.ClaimChallengeStatus(status)
	challenge.ExpiresAt = timeFromUnixNano(expiresNano)
	challenge.CreatedAt = timeFromUnixNano(createdNano)
	return &challenge, nil
}

var _ service.ClaimStatements = (*claimStatements)(nil)
