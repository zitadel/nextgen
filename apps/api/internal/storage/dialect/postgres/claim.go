package postgres

import (
	"context"
	"time"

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

	// personalTeamForUserStmt resolves the user's personal team: the team
	// sign-in made for them (teams.personal_owner_user_id), only while both
	// the team and their membership of it are active. No other team stands
	// in, whatever roles the user holds; zero rows flow to NoRowFoundError.
	personalTeamForUserStmt = `SELECT t.project_id, t.id, t.name, t.status, t.created_at, t.updated_at, COALESCE(t.personal_owner_user_id, '')` +
		` FROM zitadel_nextgen.teams t` +
		` JOIN zitadel_nextgen.team_memberships m` +
		` ON m.project_id = t.project_id AND m.team_id = t.id AND m.user_id = t.personal_owner_user_id` +
		` WHERE t.project_id = $1 AND t.personal_owner_user_id = $2` +
		` AND t.status = 'active' AND m.status = 'active'`

	// adoptPersonalTeamStmt records the owner of a personal team made before
	// teams recorded it, found by its reserved name and the owner's
	// membership. Customers cannot take that name (refuseReservedTeamName).
	adoptPersonalTeamStmt = `UPDATE zitadel_nextgen.teams t SET personal_owner_user_id = $2, updated_at = now()` +
		` WHERE t.project_id = $1 AND lower(t.name) = lower($3) AND t.personal_owner_user_id IS NULL` +
		` AND EXISTS (SELECT 1 FROM zitadel_nextgen.team_memberships m` +
		` WHERE m.project_id = t.project_id AND m.team_id = t.id AND m.user_id = $2)`

	// releasePersonalTeamStmt makes the personal team of a deleted user an
	// ordinary team.
	releasePersonalTeamStmt = `UPDATE zitadel_nextgen.teams SET personal_owner_user_id = NULL, updated_at = now()` +
		` WHERE project_id = $1 AND personal_owner_user_id = $2`

	// personalTeamMembershipStmt is the other half of personalTeamForUserStmt:
	// the user's membership of the team sign-in made for them, whatever its
	// status. personalTeamForUserStmt answers "may this user claim", so it
	// collapses "has no personal team" and "personal team is not active" into
	// one NoRowFoundError. Provisioning has to tell those apart -- the first
	// needs a team created, the second must be left alone -- so it asks this
	// question instead. A personal team without the owner's membership reads
	// as one they were removed from.
	personalTeamMembershipStmt = `SELECT t.project_id, t.id, t.personal_owner_user_id,` +
		` COALESCE(m.status, 'removed'), COALESCE(m.created_at, t.created_at), COALESCE(m.updated_at, t.updated_at)` +
		` FROM zitadel_nextgen.teams t` +
		` LEFT JOIN zitadel_nextgen.team_memberships m` +
		` ON m.project_id = t.project_id AND m.team_id = t.id AND m.user_id = t.personal_owner_user_id` +
		` WHERE t.project_id = $1 AND t.personal_owner_user_id = $2`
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

// GetPersonalTeamForUser implements [service.ClaimStatements].
func (s claimStatements) GetPersonalTeamForUser(ctx context.Context, projectID, userID string) (*domain.Team, error) {
	rows, err := s.client.Query(ctx, personalTeamForUserStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	team, err := pgx.CollectExactlyOneRow(rows, newTeamStatements(s.client).scanTeam)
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
	membership, err := pgx.CollectExactlyOneRow(rows, newTeamMembershipStatements(s.client).scanTeamMembership)
	if err != nil {
		return nil, wrapError(err)
	}
	return membership, nil
}

// AdoptPersonalTeam implements [service.ClaimStatements].
func (s claimStatements) AdoptPersonalTeam(ctx context.Context, projectID, userID, teamName string) error {
	tag, err := s.client.Exec(ctx, adoptPersonalTeamStmt, projectID, userID, teamName)
	if err != nil {
		return wrapError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// ReleasePersonalTeam implements [service.ClaimStatements].
func (s claimStatements) ReleasePersonalTeam(ctx context.Context, projectID, userID string) error {
	_, err := s.client.Exec(ctx, releasePersonalTeamStmt, projectID, userID)
	return wrapError(err)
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

// deleteClaimChallengesExpiredBeforeStmt names its rows by ctid, which leaves the
// planner no join of the whole table with the few rows to delete.
const deleteClaimChallengesExpiredBeforeStmt = `DELETE FROM zitadel_nextgen.claim_challenges WHERE ctid = ANY(ARRAY(` +
	`SELECT ctid FROM zitadel_nextgen.claim_challenges WHERE expires_at < $1 ORDER BY expires_at LIMIT $2))`

// DeleteChallengesExpiredBefore implements [service.ClaimStatements].
func (s claimStatements) DeleteChallengesExpiredBefore(ctx context.Context, before time.Time, limit uint32) (int64, error) {
	tag, err := s.client.Exec(ctx, deleteClaimChallengesExpiredBeforeStmt, before, limit)
	return tag.RowsAffected(), wrapError(err)
}

var _ service.ClaimStatements = (*claimStatements)(nil)
