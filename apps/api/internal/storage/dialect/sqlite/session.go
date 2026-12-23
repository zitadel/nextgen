package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	v2session "github.com/zitadel/nextgen/internal/storage/session"
)

const (
	// The inner subquery filters, orders and limits the sessions; user agents
	// and checks are then joined onto that page. Limiting after the
	// one-to-many checks join would bound joined rows, not sessions.
	sessionQuerySelect = `SELECT s.project_id, s.id, s.created_at, s.updated_at, s.expires_at, s.time_to_live, s.token_id, s.user_id,
	ua.id, ua.info,
	c.type, c.id, c.last_challenged_at, c.last_verified_at, c.last_failed_at, c.failure_count, c.challenge_payload, c.factor_payload
FROM (`
	sessionQueryInner = `SELECT s.* FROM sessions s`
	sessionQueryJoins = `) s
LEFT JOIN user_agents ua ON s.project_id = ua.project_id AND s.user_agent_id = ua.id
LEFT JOIN checks c ON c.project_id = s.project_id AND c.session_id = s.id`

	// idx_sessions_user finds the person's sessions. No session id is empty, so
	// an empty keep parameter keeps none. The ids of the deleted sessions then
	// bind as one JSON array, read back by json_each.
	deleteOtherUserSessionsStmt        = `DELETE FROM sessions WHERE project_id = ? AND user_id = ? AND id <> ? RETURNING id`
	deleteTokensOfSessionsStmt         = `DELETE FROM tokens WHERE project_id = ? AND session_id IN (SELECT value FROM json_each(?))`
	deleteResourceScopesOfSessionsStmt = `DELETE FROM resource_scope_index WHERE resource_kind = ? AND project_id = ? AND resource_id IN (SELECT value FROM json_each(?))`
)

type sessionStatements struct{ statement }

func newSessionStatements(client queryExecutor) sessionStatements {
	return sessionStatements{client: client}
}

// CreateSession implements [service.SessionStatements].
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
func (ss sessionStatements) InsertSession(ctx context.Context, session *domain.Session) error {
	return withTransaction(ctx, ss.client, func(ctx context.Context, tx queryExecutor) error {
		return sessionStatements{client: tx}.insertSession(ctx, session)
	})
}

// GetSessionByID implements [service.SessionStatements].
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

// ListSessions implements [service.SessionStatements].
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

// DeleteSessionByID implements [service.SessionStatements].
func (ss sessionStatements) DeleteSessionByID(ctx context.Context, projectID, sessionID string) error {
	return withTransaction(ctx, ss.client, func(ctx context.Context, tx queryExecutor) error {
		n, err := execAffected(ctx, tx, `DELETE FROM sessions WHERE project_id = ? AND id = ?`, projectID, sessionID)
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrSessionNotFound()
		}
		rsi := newResourceScopeStatements(tx)
		return rsi.DeleteResourceScope(ctx, domain.ResourceKindSession, projectID, sessionID)
	})
}

// DeleteOtherUserSessions implements [service.SessionStatements].
func (ss sessionStatements) DeleteOtherUserSessions(ctx context.Context, projectID, userID, keepSessionID string) ([]string, error) {
	var ids []string
	err := withTransaction(ctx, ss.client, func(ctx context.Context, tx queryExecutor) error {
		rows, err := tx.Query(ctx, deleteOtherUserSessionsStmt, projectID, userID, keepSessionID)
		if err != nil {
			return wrapError(err)
		}
		ids, err = collectRows(rows, scanSessionID)
		if err != nil {
			return wrapError(err)
		}
		if len(ids) == 0 {
			return nil
		}
		encoded, err := encodeJSON(ids)
		if err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, deleteTokensOfSessionsStmt, projectID, encoded); err != nil {
			return wrapError(err)
		}
		_, err = tx.Exec(ctx, deleteResourceScopesOfSessionsStmt, domain.ResourceKindSession.String(), projectID, encoded)
		return wrapError(err)
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(ids)
	return ids, nil
}

func scanSessionID(rows *sql.Rows) (string, error) {
	var id string
	err := rows.Scan(&id)
	return id, err
}

// DeleteSessions implements [service.SessionStatements].
func (ss sessionStatements) DeleteSessions(ctx context.Context, opts *database.ListOptions[domain.SessionField]) ([]*domain.Session, error) {
	if opts == nil || opts.Filter == nil {
		return nil, fmt.Errorf("session filter is required")
	}
	opts = sessionDeleteOpts(opts)
	var deleted []*domain.Session
	err := withTransaction(ctx, ss.client, func(ctx context.Context, tx queryExecutor) error {
		var pick statementCompiler
		if err := compileRead(&pick, `SELECT s.project_id, s.id FROM sessions s`, opts, sessionSchema); err != nil {
			return err
		}
		var del statementCompiler
		del.WriteString(`DELETE FROM sessions WHERE (project_id, id) IN (`)
		del.WriteString(pick.String())
		del.args = append(del.args, pick.args...)
		// Recheck expiry on the outer DELETE with the dialect clock (same as
		// Take) so a session renewed after the subquery snapshot is not removed.
		del.WriteString(`) AND expires_at < `)
		del.WriteArg(nowUnixNano())
		del.WriteString(` RETURNING project_id, id, user_id, expires_at`)
		rows, err := tx.Query(ctx, del.String(), del.args...)
		if err != nil {
			return wrapError(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s domain.Session
			var expiresNano int64
			if err := rows.Scan(&s.ProjectID, &s.ID, &s.UserID, &expiresNano); err != nil {
				return wrapError(err)
			}
			s.ExpiresAt = timeFromUnixNano(expiresNano)
			deleted = append(deleted, &s)
		}
		if err := rows.Err(); err != nil {
			return wrapError(err)
		}
		tokens := newTokenStatements(tx)
		rsi := newResourceScopeStatements(tx)
		for _, s := range deleted {
			if err := tokens.DeleteTokensBySessionID(ctx, s.ProjectID, s.ID); err != nil {
				return err
			}
			if err := rsi.DeleteResourceScope(ctx, domain.ResourceKindSession, s.ProjectID, s.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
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

// ExchangeSession implements [service.SessionStatements].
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

// sessionExchangeStore wraps sessionStatements to implement [v2session.ExchangeStore].
type sessionExchangeStore struct{ sessionStatements }

// InsertSession joins the exchange transaction: no nested withTransaction.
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
	return scanSessionsWithChecks(rows)
}

// insertSession writes user_agent (optional), session, and resource_scope with
// no token. Callers that already hold a transaction use this; [InsertSession]
// wraps it for the public shell path.
func (ss sessionStatements) insertSession(ctx context.Context, session *domain.Session) error {
	if session.TimeToLive <= 0 {
		session.TimeToLive = domain.SessionAnonymousTTL
	}
	if err := ensureManagedID(&session.ID, domain.PrefixSession); err != nil {
		return err
	}
	now := nowUnixNano()
	var userAgentID any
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
		if _, err := ss.client.Exec(ctx,
			`INSERT INTO user_agents (project_id, id, info, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			session.ProjectID, uaID, string(raw), now, now,
		); err != nil {
			return fmt.Errorf("failed to insert user agent: %w", wrapError(err))
		}
		userAgentID = uaID
	}

	var createdNano, updatedNano, expiresNano int64
	err := ss.client.QueryRow(ctx,
		`INSERT INTO sessions (project_id, id, user_agent_id, time_to_live, token_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING created_at, updated_at, expires_at`,
		session.ProjectID, session.ID, userAgentID, session.TimeToLive.Nanoseconds(), nil, now, now,
	).Scan(&createdNano, &updatedNano, &expiresNano)
	if err != nil {
		return fmt.Errorf("failed to insert session: %w", wrapError(err))
	}
	session.CreatedAt = timeFromUnixNano(createdNano)
	session.UpdatedAt = timeFromUnixNano(updatedNano)
	session.ExpiresAt = timeFromUnixNano(expiresNano)
	rsi := newResourceScopeStatements(ss.client)
	return rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindSession, session.ProjectID, session.ID))
}

// CreateSessionToken creates a session token and links it back to the session.
// The bool is whether previousTokenID named a token row that this call deleted.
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
	if _, err := ss.client.Exec(ctx,
		`UPDATE sessions SET token_id = ? WHERE project_id = ? AND id = ?`,
		tok.TokenID, session.ProjectID, session.ID,
	); err != nil {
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

// FinalizeExchange deletes the consumed auth attempt, updates the session's
// user_id and time_to_live, creates the new session token, and revokes the
// previous session token if one existed. It answers an exchange conflict when
// the attempt was already consumed or the session's token is no longer the one
// this exchange read (in.PreviousTokenID, empty for none), so the caller's
// transaction rolls back the promotions.
func (ss sessionStatements) FinalizeExchange(ctx context.Context, in v2session.FinalizeExchangeInput) (*v2session.FinalizeExchangeOutput, error) {
	var out *v2session.FinalizeExchangeOutput
	if err := withTransaction(ctx, ss.client, func(ctx context.Context, tx queryExecutor) error {
		var err error
		out, err = newSessionStatements(tx).finalizeExchange(ctx, in)
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// finalizeExchange runs FinalizeExchange's writes on ss's client, which
// FinalizeExchange has made a transaction.
func (ss sessionStatements) finalizeExchange(ctx context.Context, in v2session.FinalizeExchangeInput) (*v2session.FinalizeExchangeOutput, error) {
	deleted, err := execAffected(ctx, ss.client, deleteAuthAttemptByIDStmt, in.ProjectID, in.AttemptID)
	if err != nil {
		return nil, err
	}
	if deleted == 0 {
		return nil, domain.ErrSessionExchangeConflict()
	}

	var c statementCompiler
	c.WriteString(`UPDATE sessions SET updated_at = `)
	c.WriteArg(nowUnixNano())
	if in.UserID != nil {
		c.WriteString(", user_id = ")
		c.WriteArg(*in.UserID)
	}
	if in.TTL > 0 {
		c.WriteString(", time_to_live = ")
		c.WriteArg(in.TTL.Nanoseconds())
	}
	c.WriteString(" WHERE project_id = ")
	c.WriteArg(in.ProjectID)
	c.WriteString(" AND id = ")
	c.WriteArg(in.SessionID)
	c.WriteString(" AND COALESCE(token_id, '') = ")
	c.WriteArg(in.PreviousTokenID)
	c.WriteString(" RETURNING created_at, updated_at, expires_at, time_to_live, user_id")

	var (
		createdNano, updatedNano, expiresNano int64
		ttlNanos                              int64
		userID                                sql.NullString
	)
	if err := ss.client.QueryRow(ctx, c.String(), c.args...).Scan(
		&createdNano, &updatedNano, &expiresNano, &ttlNanos, &userID,
	); err != nil {
		if err == sql.ErrNoRows {
			// The session is gone or another exchange changed its token.
			return nil, domain.ErrSessionExchangeConflict()
		}
		return nil, wrapError(err)
	}

	out := &v2session.FinalizeExchangeOutput{
		CreatedAt:  timeFromUnixNano(createdNano),
		UpdatedAt:  timeFromUnixNano(updatedNano),
		ExpiresAt:  timeFromUnixNano(expiresNano),
		TimeToLive: time.Duration(ttlNanos),
	}
	if userID.Valid {
		v := userID.String
		out.UserID = &v
	}

	sess := &domain.Session{
		ProjectID: in.ProjectID,
		ID:        in.SessionID,
		ExpiresAt: out.ExpiresAt,
		UserID:    out.UserID,
	}
	deletedPrevious, err := ss.CreateSessionToken(ctx, sess, in.PreviousTokenID)
	if err != nil {
		return nil, err
	}
	out.TokenID = sess.TokenID
	out.DeletedPrevious = deletedPrevious
	return out, nil
}

// ApplyExchange promotes attempt checks onto the session and, when
// hasExistingSessionChecks is true, prunes losing pre-existing session checks.
func (ss sessionStatements) ApplyExchange(ctx context.Context, projectID, sessionID string, last map[domain.AuthCheckType]v2session.StoredCheck, hasExistingSessionChecks bool) error {
	for _, c := range last {
		if !c.OnAttempt {
			continue
		}
		n, err := execAffected(ctx, ss.client,
			`UPDATE checks SET session_id = ?, auth_attempt_id = NULL, challenge_payload = NULL, last_challenged_at = NULL, last_failed_at = NULL, failure_count = 0 WHERE project_id = ? AND id = ? AND auth_attempt_id IS NOT NULL`,
			sessionID, projectID, c.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("failed to promote check %s", c.ID)
		}
	}
	if !hasExistingSessionChecks {
		return nil
	}
	for _, c := range last {
		// Prune every losing row in the winner's class, not just its exact
		// type: an enrollment row and a login row compete for the same
		// passkey slot on the session.
		for _, typ := range v2session.ClassMembers(c.Type) {
			if _, err := ss.client.Exec(ctx,
				`DELETE FROM checks WHERE project_id = ? AND session_id = ? AND type = ? AND id != ?`,
				projectID, sessionID, int64(typ), c.ID,
			); err != nil {
				return wrapError(err)
			}
		}
	}
	return nil
}

func scanSessionsWithChecks(rows *sql.Rows) ([]*domain.Session, map[string][]v2session.StoredCheck, error) {
	byID := map[string]*domain.Session{}
	checksBySession := map[string][]v2session.StoredCheck{}
	order := []string{}
	for rows.Next() {
		var (
			projectID                                            string
			sessionID                                            string
			tokenID                                              sql.NullString
			createdNano, updatedNano, expiresNano                int64
			timeToLiveNanos                                      int64
			userID                                               sql.NullString
			userAgentID                                          sql.NullString
			userAgentInfo                                        sql.NullString
			checkType, failureCount                              sql.NullInt64
			checkID                                              sql.NullString
			lastChallengedNano, lastVerifiedNano, lastFailedNano sql.NullInt64
			challengePayload, factorPayload                      sql.NullString
		)
		if err := rows.Scan(
			&projectID, &sessionID, &createdNano, &updatedNano, &expiresNano, &timeToLiveNanos, &tokenID, &userID,
			&userAgentID, &userAgentInfo,
			&checkType, &checkID, &lastChallengedNano, &lastVerifiedNano, &lastFailedNano, &failureCount,
			&challengePayload, &factorPayload,
		); err != nil {
			return nil, nil, fmt.Errorf("failed to scan session row: %w", err)
		}
		session, ok := byID[sessionID]
		if !ok {
			tok := ""
			if tokenID.Valid {
				tok = tokenID.String
			}
			session = &domain.Session{
				ProjectID:  projectID,
				ID:         sessionID,
				CreatedAt:  timeFromUnixNano(createdNano),
				UpdatedAt:  timeFromUnixNano(updatedNano),
				ExpiresAt:  timeFromUnixNano(expiresNano),
				TimeToLive: time.Duration(timeToLiveNanos),
				TokenID:    tok,
			}
			if userID.Valid {
				v := userID.String
				session.UserID = &v
			}
			if userAgentID.Valid {
				info := map[string]any{}
				if userAgentInfo.Valid && userAgentInfo.String != "" {
					if err := json.Unmarshal([]byte(userAgentInfo.String), &info); err != nil {
						return nil, nil, err
					}
				}
				session.UserAgent = v2session.UserAgentFromStoredInfo(info)
			}
			byID[sessionID] = session
			order = append(order, sessionID)
		}
		if !checkType.Valid || !checkID.Valid || checkID.String == "" {
			continue
		}
		var (
			lastChallengedAt time.Time
			lastFailedAt     time.Time
			verifiedAt       time.Time
			fc               uint16
		)
		if lastChallengedNano.Valid {
			lastChallengedAt = timeFromUnixNano(lastChallengedNano.Int64)
		}
		if lastFailedNano.Valid {
			lastFailedAt = timeFromUnixNano(lastFailedNano.Int64)
		}
		if lastVerifiedNano.Valid {
			verifiedAt = timeFromUnixNano(lastVerifiedNano.Int64)
		}
		if failureCount.Valid {
			fc = uint16(failureCount.Int64)
		}
		checks, err := v2session.DecodeAuthChecks(
			domain.AuthCheckType(checkType.Int64),
			checkID.String,
			lastChallengedAt, lastFailedAt, verifiedAt, fc,
			nullJSONBytes(challengePayload),
			nullJSONBytes(factorPayload),
		)
		if err != nil {
			return nil, nil, err
		}
		for _, check := range checks {
			if f, ok := check.(domain.AuthFactor); ok {
				v2session.AppendFactor(session, f)
				if lastVerifiedNano.Valid {
					checksBySession[sessionID] = append(checksBySession[sessionID], v2session.StoredCheckFromFactor(
						checkID.String,
						domain.AuthCheckType(checkType.Int64),
						verifiedAt,
						false,
						f,
					))
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, wrapError(err)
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
		return d.Nanoseconds(), nil
	case float64:
		return int64(d), nil
	case int64:
		return d, nil
	case string:
		parsed, err := time.ParseDuration(d)
		if err != nil {
			return nil, database.ErrCoerceExpectedType("duration", v)
		}
		return parsed.Nanoseconds(), nil
	default:
		return nil, database.ErrCoerceExpectedType("duration", v)
	}
}

var _ service.SessionStatements = (*sessionStatements)(nil)
var _ v2session.ExchangeStore = sessionExchangeStore{}

var sessionSchema = database.NewSchema(map[domain.SessionField]database.FieldBinding[domain.Session]{
	domain.SessionFieldProjectID: {SQLName: "s.project_id", Accessor: func(s *domain.Session) any { return s.ProjectID }, Coerce: database.CoerceString},
	domain.SessionFieldID:        {SQLName: "s.id", Accessor: func(s *domain.Session) any { return s.ID }, Coerce: database.CoerceString},
	domain.SessionFieldCreatedAt: {SQLName: "s.created_at", Accessor: func(s *domain.Session) any { return s.CreatedAt }, Coerce: database.CoerceTime},
	domain.SessionFieldUpdatedAt: {SQLName: "s.updated_at", Accessor: func(s *domain.Session) any { return s.UpdatedAt }, Coerce: database.CoerceTime},
	domain.SessionFieldExpiresAt: {SQLName: "s.expires_at", Accessor: func(s *domain.Session) any { return s.ExpiresAt }, Coerce: database.CoerceTime},
	domain.SessionFieldTimeToLive: {
		SQLName:  "s.time_to_live",
		Accessor: func(s *domain.Session) any { return s.TimeToLive.Nanoseconds() },
		Coerce:   coerceSessionDuration,
	},
	// token_id is NULL until the session token is created; "" is never stored.
	domain.SessionFieldTokenID: {
		SQLName: "s.token_id",
		Accessor: func(s *domain.Session) any {
			if s.TokenID == "" {
				return nil
			}
			return s.TokenID
		},
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.SessionFieldUserID: {
		SQLName:  "s.user_id",
		Accessor: func(s *domain.Session) any { return database.NullableValue(s.UserID) },
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	// Not a column: a correlated EXISTS over the session's verified checks,
	// backing the computed state filter.
	domain.SessionFieldHasVerifiedFactors: {
		SQLName:  "EXISTS (SELECT 1 FROM checks vc WHERE vc.project_id = s.project_id AND vc.session_id = s.id AND vc.last_verified_at IS NOT NULL)",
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
		SQLName: `EXISTS (SELECT 1 FROM users u
	WHERE u.project_id = s.project_id AND u.id = s.user_id
	  AND u.lifecycle_owner_team_id = `,
		SQLSuffix: ")",
		Computed:  true,
	},
})
