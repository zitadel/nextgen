package sqlite

import (
	"context"
	"database/sql"
	"time"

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

	// personalTeamForUserStmt resolves the user's personal team: the team
	// sign-in made for them (teams.personal_owner_user_id), only while both
	// the team and their membership of it are active. No other team stands
	// in, whatever roles the user holds; zero rows flow to NoRowFoundError.
	personalTeamForUserStmt = `SELECT t.project_id, t.id, t.name, t.status, t.created_at, t.updated_at, COALESCE(t.personal_owner_user_id, '')
FROM teams t
JOIN team_memberships m ON m.project_id = t.project_id AND m.team_id = t.id AND m.user_id = t.personal_owner_user_id
WHERE t.project_id = ? AND t.personal_owner_user_id = ? AND t.status = 'active' AND m.status = 'active'`

	// adoptPersonalTeamStmt records the owner of a personal team made before
	// teams recorded it, found by its reserved name and the owner's
	// membership. Customers cannot take that name (refuseReservedTeamName).
	adoptPersonalTeamStmt = `UPDATE teams SET personal_owner_user_id = ?, updated_at = ?
WHERE project_id = ? AND lower(name) = lower(?) AND personal_owner_user_id IS NULL
  AND EXISTS (SELECT 1 FROM team_memberships m
              WHERE m.project_id = teams.project_id AND m.team_id = teams.id AND m.user_id = ?)`

	// releasePersonalTeamStmt makes the personal team of a deleted user an
	// ordinary team.
	releasePersonalTeamStmt = `UPDATE teams SET personal_owner_user_id = NULL, updated_at = ?
WHERE project_id = ? AND personal_owner_user_id = ?`

	// personalTeamMembershipStmt is the other half of personalTeamForUserStmt:
	// the user's membership of the team sign-in made for them, whatever its
	// status. personalTeamForUserStmt answers "may this user claim", so it
	// collapses "has no personal team" and "personal team is not active" into
	// one NoRowFoundError. Provisioning has to tell those apart -- the first
	// needs a team created, the second must be left alone -- so it asks this
	// question instead. A personal team without the owner's membership reads
	// as one they were removed from.
	personalTeamMembershipStmt = `SELECT t.project_id, t.id, t.personal_owner_user_id,
       COALESCE(m.status, 'removed'), COALESCE(m.created_at, t.created_at), COALESCE(m.updated_at, t.updated_at)
FROM teams t
LEFT JOIN team_memberships m ON m.project_id = t.project_id AND m.team_id = t.id AND m.user_id = t.personal_owner_user_id
WHERE t.project_id = ? AND t.personal_owner_user_id = ?`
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

// GetPersonalTeamMembership implements [service.ClaimStatements].
func (s claimStatements) GetPersonalTeamMembership(ctx context.Context, projectID, userID string) (*domain.TeamMembership, error) {
	rows, err := s.client.Query(ctx, personalTeamMembershipStmt, projectID, userID)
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

// AdoptPersonalTeam implements [service.ClaimStatements].
func (s claimStatements) AdoptPersonalTeam(ctx context.Context, projectID, userID, teamName string) error {
	n, err := execAffected(ctx, s.client, adoptPersonalTeamStmt, userID, nowUnixNano(), projectID, teamName, userID)
	if err != nil {
		return err
	}
	if n == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// ReleasePersonalTeam implements [service.ClaimStatements].
func (s claimStatements) ReleasePersonalTeam(ctx context.Context, projectID, userID string) error {
	_, err := execAffected(ctx, s.client, releasePersonalTeamStmt, nowUnixNano(), projectID, userID)
	return err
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

const deleteClaimChallengesExpiredBeforeStmt = `DELETE FROM claim_challenges WHERE id IN (` +
	`SELECT id FROM claim_challenges WHERE expires_at < ? ORDER BY expires_at LIMIT ?)`

// DeleteChallengesExpiredBefore implements [service.ClaimStatements].
func (s claimStatements) DeleteChallengesExpiredBefore(ctx context.Context, before time.Time, limit uint32) (int64, error) {
	return execAffected(ctx, s.client, deleteClaimChallengesExpiredBeforeStmt, before.UnixNano(), limit)
}

var _ service.ClaimStatements = (*claimStatements)(nil)
