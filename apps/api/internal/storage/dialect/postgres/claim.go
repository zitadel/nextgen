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

	// adminOfTeamCond keeps the memberships whose team the user holds an
	// unrevoked, unexpired team.admin on (ADR 099 §2). A personal team is a
	// team the user admins: membership alone says nothing about who chose it,
	// since any team admin can add a user who has no team yet, and that team
	// must not become the one their projects go to. On a deactivated team the
	// role row counts even though the deactivation revoked it, so a
	// deactivated personal team stays the user's and is reported, not replaced.
	adminOfTeamCond = ` AND EXISTS (SELECT 1 FROM zitadel_nextgen.authz_assignments a` +
		` WHERE a.project_id = m.project_id AND a.principal_type = 'user' AND a.principal_id = m.user_id` +
		` AND a.catalog_id = 'cat_sys_1' AND a.object_type = 'team' AND a.relation = 'admin'` +
		` AND a.scope_kind = 'team' AND a.scope_team_id = m.team_id` +
		` AND ((a.revoked_at IS NULL AND (a.expires_at IS NULL OR a.expires_at > now()))` +
		` OR EXISTS (SELECT 1 FROM zitadel_nextgen.teams dt` +
		` WHERE dt.project_id = m.project_id AND dt.id = m.team_id AND dt.status <> 'active')))`

	// personalTeamForUserStmt resolves the user's personal team without any
	// membership fallback: of the memberships on teams the user admins, it
	// picks the earliest unconditionally (ORDER BY created_at, team_id LIMIT 1)
	// and returns it only when both that membership and its team are active.
	// A deactivated earliest team never falls through to a later membership;
	// zero rows flow to NoRowFoundError.
	personalTeamForUserStmt = `SELECT t.project_id, t.id, t.name, t.status, t.created_at, t.updated_at` +
		` FROM (SELECT m.project_id, m.team_id, m.status FROM zitadel_nextgen.team_memberships m` +
		` WHERE m.project_id = $1 AND m.user_id = $2` + adminOfTeamCond +
		` ORDER BY m.created_at, m.team_id LIMIT 1) m` +
		` JOIN zitadel_nextgen.teams t ON t.project_id = m.project_id AND t.id = m.team_id` +
		` WHERE m.status = 'active' AND t.status = 'active'`

	// earliestTeamMembershipStmt is the other half of personalTeamForUserStmt:
	// the same earliest pick among teams the user admins, without the active
	// filters and without the team join. personalTeamForUserStmt answers "may
	// this user claim", so it collapses "admins no team" and "personal team is
	// deactivated" into one NoRowFoundError. Provisioning has to tell those
	// apart -- the first needs a team created, the second must be left alone --
	// so it asks this question instead. Zero rows here means the user admins no
	// team; memberships without the role do not count.
	earliestTeamMembershipStmt = `SELECT m.project_id, m.team_id, m.user_id, m.status, m.created_at, m.updated_at` +
		` FROM zitadel_nextgen.team_memberships m WHERE m.project_id = $1 AND m.user_id = $2` + adminOfTeamCond +
		` ORDER BY m.created_at, m.team_id LIMIT 1`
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

// GetEarliestTeamMembership implements [service.ClaimStatements].
func (s claimStatements) GetEarliestTeamMembership(ctx context.Context, projectID, userID string) (*domain.TeamMembership, error) {
	rows, err := s.client.Query(ctx, earliestTeamMembershipStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	membership, err := pgx.CollectExactlyOneRow(rows, newTeamMembershipStatements(s.client).scanTeamMembership)
	if err != nil {
		return nil, wrapError(err)
	}
	return membership, nil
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
