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

	// adminOfTeamCond keeps the memberships whose team the user holds an
	// unrevoked, unexpired team.admin on (ADR 099 §2). A personal team is a
	// team the user admins: membership alone says nothing about who chose it,
	// since any team admin can add a user who has no team yet, and that team
	// must not become the one their projects go to. On a deactivated team the
	// role row counts even though the deactivation revoked it, so a
	// deactivated personal team stays the user's and is reported, not replaced.
	// The third parameter is now, as unix nanoseconds.
	adminOfTeamCond = `
      AND EXISTS (SELECT 1 FROM authz_assignments a
        WHERE a.project_id = m.project_id AND a.principal_type = 'user' AND a.principal_id = m.user_id
          AND a.catalog_id = 'cat_sys_1' AND a.object_type = 'team' AND a.relation = 'admin'
          AND a.scope_kind = 'team' AND a.scope_team_id = m.team_id
          AND ((a.revoked_at IS NULL AND (a.expires_at IS NULL OR a.expires_at > ?))
            OR EXISTS (SELECT 1 FROM teams dt
              WHERE dt.project_id = m.project_id AND dt.id = m.team_id AND dt.status <> 'active')))`

	// personalTeamForUserStmt resolves the user's personal team without any
	// membership fallback: of the memberships on teams the user admins, it
	// picks the earliest unconditionally (ORDER BY created_at, team_id LIMIT 1)
	// and returns it only when both that membership and its team are active.
	// A deactivated earliest team never falls through to a later membership;
	// zero rows flow to NoRowFoundError.
	personalTeamForUserStmt = `SELECT t.project_id, t.id, t.name, t.status, t.created_at, t.updated_at
FROM (SELECT m.project_id, m.team_id, m.status FROM team_memberships m
      WHERE m.project_id = ? AND m.user_id = ?` + adminOfTeamCond + `
      ORDER BY m.created_at, m.team_id LIMIT 1) m
JOIN teams t ON t.project_id = m.project_id AND t.id = m.team_id
WHERE m.status = 'active' AND t.status = 'active'`

	// earliestTeamMembershipStmt is the other half of personalTeamForUserStmt:
	// the same earliest pick among teams the user admins, without the active
	// filters and without the team join. personalTeamForUserStmt answers "may
	// this user claim", so it collapses "admins no team" and "personal team is
	// deactivated" into one NoRowFoundError. Provisioning has to tell those
	// apart -- the first needs a team created, the second must be left alone --
	// so it asks this question instead. Zero rows here means the user admins no
	// team; memberships without the role do not count.
	earliestTeamMembershipStmt = `SELECT m.project_id, m.team_id, m.user_id, m.status, m.created_at, m.updated_at
FROM team_memberships m WHERE m.project_id = ? AND m.user_id = ?` + adminOfTeamCond + `
ORDER BY m.created_at, m.team_id LIMIT 1`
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
	rows, err := s.client.Query(ctx, personalTeamForUserStmt, projectID, userID, nowUnixNano())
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
	rows, err := s.client.Query(ctx, earliestTeamMembershipStmt, projectID, userID, nowUnixNano())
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
