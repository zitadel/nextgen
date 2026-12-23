package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	v2session "github.com/zitadel/nextgen/internal/storage/session"
)

const (
	insertSessionWithUACTE = `WITH ua AS (
    INSERT INTO zitadel_nextgen.user_agents (project_id, id, info) VALUES ($1, $2, $3) RETURNING id
), s AS (
    INSERT INTO zitadel_nextgen.sessions (project_id, id, user_agent_id, time_to_live, token_id)
    SELECT $1, $4, ua.id, $5::INTERVAL, NULL FROM ua
    RETURNING created_at, updated_at, expires_at
), rsi AS (
    INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
    VALUES ($4, $6, $1, NULL)
    ON CONFLICT (resource_kind, project_id, resource_id) DO UPDATE SET
        team_id = EXCLUDED.team_id,
        updated_at = now()
)
SELECT created_at, updated_at, expires_at FROM s`
	insertSessionNoUACTE = `WITH s AS (
    INSERT INTO zitadel_nextgen.sessions (project_id, id, user_agent_id, time_to_live, token_id)
    VALUES ($1, $2, NULL, $3::INTERVAL, NULL)
    RETURNING created_at, updated_at, expires_at
), rsi AS (
    INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
    VALUES ($2, $4, $1, NULL)
    ON CONFLICT (resource_kind, project_id, resource_id) DO UPDATE SET
        team_id = EXCLUDED.team_id,
        updated_at = now()
)
SELECT created_at, updated_at, expires_at FROM s`
	updateSessionTokenIDStmt = `UPDATE zitadel_nextgen.sessions SET token_id = $3 WHERE project_id = $1 AND id = $2`
	deleteSessionByIDStmt    = `WITH deleted AS (
    DELETE FROM zitadel_nextgen.sessions WHERE project_id = $1 AND id = $2 RETURNING id
), deleted_rsi AS (
    DELETE FROM zitadel_nextgen.resource_scope_index r
    USING deleted d
    WHERE r.resource_kind = $3 AND r.project_id = $1 AND r.resource_id = d.id
)
SELECT id FROM deleted`
	// One statement, so it is atomic: the sessions, then what hangs off the
	// ones this call deleted. idx_sessions_user finds them. No session id is
	// empty, so an empty $3 keeps none.
	deleteOtherUserSessionsStmt = `WITH deleted AS (
	DELETE FROM zitadel_nextgen.sessions WHERE project_id = $1 AND user_id = $2 AND id <> $3 RETURNING id
), revoked AS (
	DELETE FROM zitadel_nextgen.tokens WHERE project_id = $1 AND session_id = ANY(ARRAY(SELECT id FROM deleted))
), unscoped AS (
	DELETE FROM zitadel_nextgen.resource_scope_index WHERE resource_kind = $4 AND project_id = $1 AND resource_id = ANY(ARRAY(SELECT id FROM deleted))
)
SELECT id FROM deleted ORDER BY id`
	// The inner subquery filters, orders and limits the sessions; user agents
	// and checks are then joined onto that page. Limiting after the
	// one-to-many checks join would bound joined rows, not sessions.
	sessionQuerySelect = `SELECT s.project_id, s.id, s.created_at, s.updated_at, s.expires_at, s.time_to_live, s.token_id, s.user_id,
	ua.id, ua.info,
	c.type, c.id, c.last_challenged_at, c.last_verified_at, c.last_failed_at, c.failure_count, c.challenge_payload, c.factor_payload
FROM (`
	sessionQueryInner = `SELECT s.* FROM zitadel_nextgen.sessions s`
	sessionQueryJoins = `) s
LEFT JOIN zitadel_nextgen.user_agents ua ON s.project_id = ua.project_id AND s.user_agent_id = ua.id
LEFT JOIN zitadel_nextgen.checks c ON c.project_id = s.project_id AND c.session_id = s.id`
	promoteChecksBatchStmt = `UPDATE zitadel_nextgen.checks
SET session_id = $1, auth_attempt_id = NULL, challenge_payload = NULL,
    last_challenged_at = NULL, last_failed_at = NULL, failure_count = 0
WHERE project_id = $2 AND id = ANY($3::text[]) AND auth_attempt_id IS NOT NULL`

	applyExchangeWithPruneStmt = `WITH promoted AS (
    UPDATE zitadel_nextgen.checks
    SET session_id = $1, auth_attempt_id = NULL, challenge_payload = NULL,
        last_challenged_at = NULL, last_failed_at = NULL, failure_count = 0
    WHERE project_id = $2 AND id = ANY($3::text[]) AND auth_attempt_id IS NOT NULL
    RETURNING id
), pruned AS (
    DELETE FROM zitadel_nextgen.checks c
    USING unnest($4::smallint[], $5::text[]) AS keep(typ, winner_id)
    WHERE c.project_id = $2 AND c.session_id = $1 AND c.type = keep.typ AND c.id <> keep.winner_id
)
SELECT count(*) FROM promoted`

	// finalizeExchangeStmt deletes the consumed auth attempt, updates the
	// session (trigger trg_sessions_set_expires_at recomputes expires_at before
	// RETURNING), inserts the new session token using the updated expires_at and
	// user_id, and conditionally deletes the previous session token, all in one
	// round trip. Two guards make it return no row, which the caller turns into
	// an exchange conflict that rolls back the promotions:
	//   - the attempt delete must remove a row, so one handoff mints one token
	//     even when two exchanges of it race (the DELETE waits on the winner's
	//     row lock and then finds the row gone);
	//   - the session's token_id must still be the one this exchange read ($8,
	//     empty for none), so a second handoff that read the session before
	//     another exchange of it committed does not merge its checks unpruned.
	finalizeExchangeStmt = `WITH del_attempt AS (
    DELETE FROM zitadel_nextgen.auth_attempts
    WHERE project_id = $1 AND id = $3
    RETURNING id
), updated AS (
    UPDATE zitadel_nextgen.sessions
    SET updated_at = NOW(),
        user_id = COALESCE($4, user_id),
        time_to_live = COALESCE($5::INTERVAL, time_to_live),
        token_id = $6
    WHERE project_id = $1 AND id = $2
      AND COALESCE(token_id, '') = $8
      AND EXISTS (SELECT 1 FROM del_attempt)
    RETURNING created_at, updated_at, expires_at, time_to_live, user_id
), ins_token AS (
    INSERT INTO zitadel_nextgen.tokens (
        project_id, token_id, user_id, token_type,
        session_id, oidc_session_id, saml_session_id,
        scope, expires_at, created_at, name, secret_hash, client_id
    )
    SELECT
        $1, $6, NULLIF(COALESCE(u.user_id, ''), ''), $7::zitadel_nextgen.token_types,
        $2, NULL, NULL,
        ARRAY[]::text[], u.expires_at, now(), NULL, NULL, NULL
    FROM updated u
    RETURNING token_id
), del_old_token AS (
    DELETE FROM zitadel_nextgen.tokens
    WHERE $8 <> '' AND project_id = $1 AND token_id = $8 AND EXISTS (SELECT 1 FROM updated)
    RETURNING token_id
)
SELECT u.created_at, u.updated_at, u.expires_at, u.time_to_live, u.user_id,
       EXISTS (SELECT 1 FROM del_old_token)
FROM updated u`
)

type sessionStatements struct{ statement }

func newSessionStatements(client queryExecutor) sessionStatements {
	return sessionStatements{client: client}
}

func (ss sessionStatements) CreateSession(ctx context.Context, session *domain.Session) error {
	return withTransaction(ctx, ss.client, func(ctx context.Context, tx queryExecutor) error {
		inner := sessionStatements{client: tx}
		if err := inner.insertSession(ctx, session); err != nil {
			return err
		}
		_, err := inner.CreateSessionToken(ctx, session, "")
		return err
	})
}

// InsertSession implements [service.SessionStatements].
// insertSession executes as a single atomic CTE, so no explicit transaction wrapper is needed.
func (ss sessionStatements) InsertSession(ctx context.Context, session *domain.Session) error {
	return ss.insertSession(ctx, session)
}

func (ss sessionStatements) GetSessionByID(ctx context.Context, projectID, sessionID string) (*domain.Session, error) {
	sessions, err := ss.querySessions(ctx, &database.ListOptions[domain.SessionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.SessionFieldProjectID), projectID),
			database.Equal(database.Col(domain.SessionFieldID), sessionID),
		),
		Pagination: database.Page[domain.SessionField]{
			OrderBy: database.OrderBy[domain.SessionField]{Columns: []database.Column[domain.SessionField]{database.Col(domain.SessionFieldID)}},
		},
	})
	if err != nil {
		return nil, err
	}
	if len(sessions) == 0 {
		return nil, domain.ErrSessionNotFound()
	}
	return sessions[0], nil
}

func (ss sessionStatements) ListSessions(ctx context.Context, filter *database.ListOptions[domain.SessionField]) (*database.ListResult[*domain.Session], error) {
	if filter.Pagination.OrderBy.Columns == nil {
		filter.Pagination.OrderBy.Columns = []database.Column[domain.SessionField]{database.Col(domain.SessionFieldID)}
	}
	sessions, nextCursor, err := pagination.Page(filter.Pagination, sessionSchema, func(limit uint32) ([]*domain.Session, error) {
		sessions, err := ss.querySessions(ctx, filter.WithLimit(limit))
		if err != nil {
			return nil, err
		}
		if sessions == nil {
			sessions = []*domain.Session{}
		}
		return sessions, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Session]{Items: sessions, NextCursor: nextCursor}, nil
}

func (ss sessionStatements) DeleteSessionByID(ctx context.Context, projectID, sessionID string) error {
	var deletedID string
	err := ss.client.QueryRow(ctx, deleteSessionByIDStmt, projectID, sessionID, domain.ResourceKindSession.String()).Scan(&deletedID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrSessionNotFound()
		}
		return wrapError(err)
	}
	return nil
}

// DeleteOtherUserSessions implements [service.SessionStatements].
func (ss sessionStatements) DeleteOtherUserSessions(ctx context.Context, projectID, userID, keepSessionID string) ([]string, error) {
	rows, err := ss.client.Query(ctx, deleteOtherUserSessionsStmt, projectID, userID, keepSessionID, domain.ResourceKindSession.String())
	if err != nil {
		return nil, wrapError(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, wrapError(err)
	}
	return ids, nil
}

// DeleteSessions implements [service.SessionStatements].
func (ss sessionStatements) DeleteSessions(ctx context.Context, opts *database.ListOptions[domain.SessionField]) ([]*domain.Session, error) {
	if opts == nil || opts.Filter == nil {
		return nil, fmt.Errorf("session filter is required")
	}
	opts = sessionDeleteOpts(opts)
	var pick statementCompiler
	if err := compileRead(&pick, `SELECT s.project_id, s.id FROM zitadel_nextgen.sessions s`, opts, sessionSchema); err != nil {
		return nil, err
	}
	var del statementCompiler
	del.WriteString(`WITH deleted AS (DELETE FROM zitadel_nextgen.sessions WHERE (project_id, id) IN (`)
	del.WriteString(pick.String())
	del.args = append(del.args, pick.args...)
	// Recheck expiry on the outer DELETE with the DB clock so a session
	// renewed after the subquery snapshot (ExchangeSession) is not removed,
	// and a skewed-ahead worker clock cannot delete not-yet-expired rows.
	del.WriteString(`) AND expires_at < NOW() RETURNING project_id, id, user_id, expires_at), `)
	del.WriteString(`deleted_tokens AS (DELETE FROM zitadel_nextgen.tokens t USING deleted d WHERE t.project_id = d.project_id AND t.session_id = d.id), `)
	del.WriteString(`deleted_rsi AS (DELETE FROM zitadel_nextgen.resource_scope_index r USING deleted d WHERE r.resource_kind = `)
	del.WriteArg(domain.ResourceKindSession.String())
	del.WriteString(` AND r.project_id = d.project_id AND r.resource_id = d.id) `)
	del.WriteString(`SELECT project_id, id, user_id, expires_at FROM deleted`)

	rows, err := ss.client.Query(ctx, del.String(), del.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	var deleted []*domain.Session
	for rows.Next() {
		var s domain.Session
		if err := rows.Scan(&s.ProjectID, &s.ID, &s.UserID, &s.ExpiresAt); err != nil {
			return nil, wrapError(err)
		}
		deleted = append(deleted, &s)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	if deleted == nil {
		deleted = []*domain.Session{}
	}
	return deleted, nil
}

func sessionDeleteOpts(opts *database.ListOptions[domain.SessionField]) *database.ListOptions[domain.SessionField] {
	out := *opts
	if out.Pagination.OrderBy.Columns == nil {
		out.Pagination.OrderBy.Columns = []database.Column[domain.SessionField]{
			database.Col(domain.SessionFieldExpiresAt),
			database.Col(domain.SessionFieldID),
		}
	}
	return &out
}

func (ss sessionStatements) ExchangeSession(ctx context.Context, projectID, handoffToken string, _ *string, ttl time.Duration, created *domain.Session) (*domain.Session, string, error) {
	var out *v2session.ExchangeOutcome
	err := withTransaction(ctx, ss.client, func(ctx context.Context, tx queryExecutor) error {
		var err error
		out, err = v2session.RunExchange(ctx, sessionExchangeStore{sessionStatements{client: tx}}, projectID, handoffToken, ttl, created)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return out.Session, out.RevokedTokenID, nil
}

// sessionExchangeStore embeds sessionStatements for [v2session.ExchangeStore]
// methods. Auth-attempt reads are delegated to authAttemptStatements.
type sessionExchangeStore struct{ sessionStatements }

// InsertSession joins the exchange transaction.
func (s sessionExchangeStore) InsertSession(ctx context.Context, session *domain.Session) error {
	return s.insertSession(ctx, session)
}

func (s sessionExchangeStore) GetAuthAttemptForExchange(ctx context.Context, projectID string, handoffTokenHash []byte) (*domain.AuthAttempt, []v2session.StoredCheck, error) {
	return newAuthAttemptStatements(s.client).getAuthAttemptForExchange(ctx, projectID, handoffTokenHash)
}

func (s sessionExchangeStore) GetReleaseByID(ctx context.Context, projectID, id string) (*domain.Release, error) {
	return newReleaseStatements(s.client).GetReleaseByID(ctx, projectID, id)
}

func (s sessionExchangeStore) GetSessionForExchange(ctx context.Context, projectID, sessionID string) (*domain.Session, []v2session.StoredCheck, error) {
	sessions, checksBySession, err := s.querySessionsWithChecks(ctx, &database.ListOptions[domain.SessionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.SessionFieldProjectID), projectID),
			database.Equal(database.Col(domain.SessionFieldID), sessionID),
		),
		Pagination: database.Page[domain.SessionField]{
			OrderBy: database.OrderBy[domain.SessionField]{Columns: []database.Column[domain.SessionField]{database.Col(domain.SessionFieldID)}},
		},
	})
	if err != nil {
		return nil, nil, err
	}
	if len(sessions) == 0 {
		return nil, nil, domain.ErrSessionNotFound()
	}
	return sessions[0], checksBySession[sessions[0].ID], nil
}

func (ss sessionStatements) querySessions(ctx context.Context, filter *database.ListOptions[domain.SessionField]) ([]*domain.Session, error) {
	sessions, _, err := ss.querySessionsWithChecks(ctx, filter)
	return sessions, err
}

func (ss sessionStatements) querySessionsWithChecks(ctx context.Context, filter *database.ListOptions[domain.SessionField]) ([]*domain.Session, map[string][]v2session.StoredCheck, error) {
	var compiler statementCompiler
	compiler.WriteString(sessionQuerySelect)
	if err := compileRead(&compiler, sessionQueryInner, filter, sessionSchema); err != nil {
		return nil, nil, err
	}
	compiler.WriteString(sessionQueryJoins)
	// The joins do not preserve the subquery's order.
	compileOrderBy(&compiler, filter.Pagination.OrderBy, sessionSchema)
	rows, err := ss.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, nil, wrapError(err)
	}
	defer rows.Close()
	sessions, checksBySession, err := scanSessionsWithChecks(rows)
	if err != nil {
		return nil, nil, wrapError(err)
	}
	return sessions, checksBySession, nil
}

// insertSession writes user_agent (optional), session, and resource_scope with
// no token in one atomic CTE statement.
func (ss sessionStatements) insertSession(ctx context.Context, session *domain.Session) error {
	if session.TimeToLive <= 0 {
		session.TimeToLive = domain.SessionAnonymousTTL
	}
	if err := ensureManagedID(&session.ID, domain.PrefixSession); err != nil {
		return err
	}
	if session.UserAgent != nil {
		info := session.UserAgent.Info
		if info == nil {
			info = map[string]any{}
		}
		if session.UserAgent.IP != "" {
			info["ip"] = session.UserAgent.IP
		}
		if session.UserAgent.ID != "" {
			info[v2session.UserAgentFingerprintKey] = session.UserAgent.ID
		}
		raw, err := json.Marshal(info)
		if err != nil {
			return fmt.Errorf("failed to marshal user agent info: %w", err)
		}
		uaID := ""
		if err := ensureManagedID(&uaID, domain.PrefixUserAgent); err != nil {
			return err
		}
		err = ss.client.QueryRow(ctx, insertSessionWithUACTE,
			session.ProjectID, uaID, raw, session.ID, session.TimeToLive, domain.ResourceKindSession.String(),
		).Scan(&session.CreatedAt, &session.UpdatedAt, &session.ExpiresAt)
		if err != nil {
			return fmt.Errorf("failed to insert session: %w", wrapError(err))
		}
		return nil
	}
	err := ss.client.QueryRow(ctx, insertSessionNoUACTE,
		session.ProjectID, session.ID, session.TimeToLive, domain.ResourceKindSession.String(),
	).Scan(&session.CreatedAt, &session.UpdatedAt, &session.ExpiresAt)
	if err != nil {
		return fmt.Errorf("failed to insert session: %w", wrapError(err))
	}
	return nil
}

func (ss sessionStatements) CreateSessionToken(ctx context.Context, session *domain.Session, previousTokenID string) (bool, error) {
	if session.ID == "" {
		return false, fmt.Errorf("session id is required")
	}
	expiresAt := session.ExpiresAt
	tok := &domain.Token{
		ProjectID: session.ProjectID,
		Type:      domain.TokenTypeSessionToken,
		SessionID: &session.ID,
		ExpiresAt: &expiresAt,
		Scope:     []string{},
	}
	if session.UserID != nil {
		tok.UserID = *session.UserID
	}
	tokens := newTokenStatements(ss.client)
	if err := tokens.CreateToken(ctx, tok); err != nil {
		return false, fmt.Errorf("failed to create session token: %w", err)
	}
	if _, err := ss.client.Exec(ctx, updateSessionTokenIDStmt, session.ProjectID, session.ID, tok.TokenID); err != nil {
		return false, fmt.Errorf("failed to set session token_id: %w", wrapError(err))
	}
	session.TokenID = tok.TokenID
	if !v2session.HasRealSessionToken(previousTokenID) {
		return false, nil
	}
	deleted, err := tokens.DeleteTokenByID(ctx, session.ProjectID, previousTokenID)
	if err != nil {
		return false, fmt.Errorf("failed to revoke previous session token: %w", err)
	}
	return deleted, nil
}

func (ss sessionStatements) ApplyExchange(ctx context.Context, projectID, sessionID string, lastVerifiedChecks map[domain.AuthCheckType]v2session.StoredCheck, hasExistingSessionChecks bool) error {
	promoteIDs := make([]string, 0, len(lastVerifiedChecks))
	for _, c := range lastVerifiedChecks {
		if c.OnAttempt {
			promoteIDs = append(promoteIDs, c.ID)
		}
	}
	if !hasExistingSessionChecks {
		if len(promoteIDs) == 0 {
			return nil
		}
		tag, err := ss.client.Exec(ctx, promoteChecksBatchStmt, sessionID, projectID, promoteIDs)
		if err != nil {
			return wrapError(err)
		}
		if tag.RowsAffected() != int64(len(promoteIDs)) {
			return fmt.Errorf("failed to promote checks: promoted %d of %d", tag.RowsAffected(), len(promoteIDs))
		}
		return nil
	}

	var (
		pruneTypes []int16
		pruneKeep  []string
	)
	for _, c := range lastVerifiedChecks {
		for _, typ := range v2session.ClassMembers(c.Type) {
			pruneTypes = append(pruneTypes, int16(typ))
			pruneKeep = append(pruneKeep, c.ID)
		}
	}
	var promotedCount int64
	if err := ss.client.QueryRow(ctx, applyExchangeWithPruneStmt, sessionID, projectID, promoteIDs, pruneTypes, pruneKeep).Scan(&promotedCount); err != nil {
		return wrapError(err)
	}
	if promotedCount != int64(len(promoteIDs)) {
		return fmt.Errorf("failed to promote checks: promoted %d of %d", promotedCount, len(promoteIDs))
	}
	return nil
}

func (ss sessionStatements) FinalizeExchange(ctx context.Context, in v2session.FinalizeExchangeInput) (*v2session.FinalizeExchangeOutput, error) {
	tokenID := ""
	if err := ensureManagedID(&tokenID, domain.TokenPrefix); err != nil {
		return nil, err
	}
	var ttlArg *time.Duration
	if in.TTL > 0 {
		ttl := in.TTL
		ttlArg = &ttl
	}
	out := &v2session.FinalizeExchangeOutput{TokenID: tokenID}
	err := ss.client.QueryRow(ctx, finalizeExchangeStmt,
		in.ProjectID,
		in.SessionID,
		in.AttemptID,
		in.UserID,
		ttlArg,
		tokenID,
		domain.TokenTypeSessionToken.String(),
		in.PreviousTokenID,
	).Scan(&out.CreatedAt, &out.UpdatedAt, &out.ExpiresAt, &out.TimeToLive, &out.UserID, &out.DeletedPrevious)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// The session is gone, another exchange changed its token, or
			// another exchange already consumed the attempt.
			return nil, domain.ErrSessionExchangeConflict()
		}
		return nil, wrapError(err)
	}
	return out, nil
}

func scanSessionsWithChecks(rows pgx.Rows) ([]*domain.Session, map[string][]v2session.StoredCheck, error) {
	byID := map[string]*domain.Session{}
	checksBySession := map[string][]v2session.StoredCheck{}
	order := []string{}
	for rows.Next() {
		var (
			projectID                                      string
			sessionID                                      string
			tokenID                                        *string
			checkID                                        *string
			createdAt, updatedAt, expiresAt                time.Time
			timeToLive                                     time.Duration
			userID                                         *string
			userAgentID                                    *string
			userAgentInfo                                  []byte
			checkType                                      *int64
			lastChallengedAt, lastVerifiedAt, lastFailedAt *time.Time
			failureCount                                   *uint16
			challenge, factor                              []byte
		)
		if err := rows.Scan(&projectID, &sessionID, &createdAt, &updatedAt, &expiresAt, &timeToLive, &tokenID, &userID,
			&userAgentID, &userAgentInfo, &checkType, &checkID, &lastChallengedAt, &lastVerifiedAt, &lastFailedAt, &failureCount, &challenge, &factor); err != nil {
			return nil, nil, fmt.Errorf("failed to scan session row: %w", err)
		}
		id := sessionID
		session, ok := byID[id]
		if !ok {
			tok := ""
			if tokenID != nil {
				tok = *tokenID
			}
			session = &domain.Session{ProjectID: projectID, ID: id, CreatedAt: createdAt, UpdatedAt: updatedAt, ExpiresAt: expiresAt, TimeToLive: timeToLive, TokenID: tok, UserID: userID}
			if userAgentID != nil {
				info := map[string]any{}
				if len(userAgentInfo) > 0 {
					if err := json.Unmarshal(userAgentInfo, &info); err != nil {
						return nil, nil, fmt.Errorf("failed to unmarshal user agent info: %w", err)
					}
				}
				session.UserAgent = v2session.UserAgentFromStoredInfo(info)
			}
			byID[id] = session
			order = append(order, id)
		}
		if checkType == nil || checkID == nil || *checkID == "" {
			continue
		}
		var challengedAt, failedAt, verifiedAt time.Time
		var failures uint16
		if lastChallengedAt != nil {
			challengedAt = *lastChallengedAt
		}
		if lastFailedAt != nil {
			failedAt = *lastFailedAt
		}
		if lastVerifiedAt != nil {
			verifiedAt = *lastVerifiedAt
		}
		if failureCount != nil {
			failures = *failureCount
		}
		checks, err := v2session.DecodeAuthChecks(domain.AuthCheckType(*checkType), *checkID, challengedAt, failedAt, verifiedAt, failures, challenge, factor)
		if err != nil {
			return nil, nil, err
		}
		for _, check := range checks {
			if f, ok := check.(domain.AuthFactor); ok {
				v2session.AppendFactor(session, f)
				if !verifiedAt.IsZero() {
					checksBySession[id] = append(checksBySession[id], v2session.StoredCheckFromFactor(*checkID, domain.AuthCheckType(*checkType), verifiedAt, false, f))
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	out := make([]*domain.Session, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out, checksBySession, nil
}

func coerceSessionDuration(v any) (any, error) {
	switch d := v.(type) {
	case time.Duration:
		return d, nil
	case float64:
		return time.Duration(d), nil
	case int64:
		return time.Duration(d), nil
	case string:
		parsed, err := time.ParseDuration(d)
		if err != nil {
			return nil, database.ErrCoerceExpectedType("duration", v)
		}
		return parsed, nil
	default:
		return nil, database.ErrCoerceExpectedType("duration", v)
	}
}

var _ service.SessionStatements = (*sessionStatements)(nil)
var _ v2session.ExchangeStore = sessionExchangeStore{}

var sessionSchema = database.NewSchema(map[domain.SessionField]database.FieldBinding[domain.Session]{
	domain.SessionFieldProjectID:  {SQLName: "s.project_id", Accessor: func(s *domain.Session) any { return s.ProjectID }, Coerce: database.CoerceString},
	domain.SessionFieldID:         {SQLName: "s.id", Accessor: func(s *domain.Session) any { return s.ID }, Coerce: database.CoerceString},
	domain.SessionFieldCreatedAt:  {SQLName: "s.created_at", Accessor: func(s *domain.Session) any { return s.CreatedAt }, Coerce: database.CoerceTime},
	domain.SessionFieldUpdatedAt:  {SQLName: "s.updated_at", Accessor: func(s *domain.Session) any { return s.UpdatedAt }, Coerce: database.CoerceTime},
	domain.SessionFieldExpiresAt:  {SQLName: "s.expires_at", Accessor: func(s *domain.Session) any { return s.ExpiresAt }, Coerce: database.CoerceTime},
	domain.SessionFieldTimeToLive: {SQLName: "s.time_to_live", Accessor: func(s *domain.Session) any { return s.TimeToLive }, Coerce: coerceSessionDuration},
	// token_id is NULL until the session token is created; "" is never stored.
	domain.SessionFieldTokenID: {SQLName: "s.token_id", Accessor: func(s *domain.Session) any {
		if s.TokenID == "" {
			return nil
		}
		return s.TokenID
	}, Coerce: database.CoerceString, Nullable: true},
	domain.SessionFieldUserID: {SQLName: "s.user_id", Accessor: func(s *domain.Session) any { return database.NullableValue(s.UserID) }, Coerce: database.CoerceString, Nullable: true},
	// Not a column: a correlated EXISTS over the session's verified checks,
	// backing the computed state filter.
	domain.SessionFieldHasVerifiedFactors: {
		SQLName:  "EXISTS (SELECT 1 FROM zitadel_nextgen.checks vc WHERE vc.project_id = s.project_id AND vc.session_id = s.id AND vc.last_verified_at IS NOT NULL)",
		Computed: true,
	},
	// Not a column: a correlated EXISTS over the session user's lifecycle
	// owner (ADR 024, ADR 060), split so the filter binds the team id inline.
	// Both correlation columns are the users primary key and the team side is
	// equality-bound against idx_users_lifecycle_owner_team_id, which leaves
	// the planner two shapes to pick from by selectivity: probe users per
	// candidate session for a team owning much of the project, or drive from
	// the owned users into sessions for a narrow one. A session with user_id
	// NULL never matches: the correlation compares to NULL and EXISTS is
	// false, and a self-owned user's NULL lifecycle_owner_team_id never equals
	// a bound team id.
	domain.SessionFieldLifecycleOwnerTeamID: {
		SQLName: `EXISTS (SELECT 1 FROM zitadel_nextgen.users u
	WHERE u.project_id = s.project_id AND u.id = s.user_id
	  AND u.lifecycle_owner_team_id = `,
		SQLSuffix: ")",
		Computed:  true,
	},
})
