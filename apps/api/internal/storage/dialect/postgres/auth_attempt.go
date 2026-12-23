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
	"github.com/zitadel/nextgen/internal/storage/dialect/authattempt"
	"github.com/zitadel/nextgen/internal/storage/session"
)

const authAttemptGetSelect = `SELECT aa.project_id, aa.id, aa.handoff_token, aa.handed_off_at, aa.session_id,` +
	` aa.required_checks, aa.created_at, c.type, aa.time_to_live, aa.internal, aa.deployment_id, aa.release_id, aa.flow_id, aa.correlation_id, aa.sign_in,` +
	` c.id, c.last_challenged_at, c.last_verified_at, c.last_failed_at, c.failure_count, c.challenge_payload, c.factor_payload` +
	` FROM zitadel_nextgen.auth_attempts aa` +
	` LEFT JOIN zitadel_nextgen.checks c ON aa.project_id = c.project_id AND aa.id = c.auth_attempt_id`

// A factor that comes with the time it was verified at keeps it: a step-up
// attempt inherits its session's factors, and stamping those as verified now
// would let whoever holds the session make an old sign-in look recent
// without proving anything.
const createAuthAttemptStmt = `WITH inserted_attempt AS (` +
	` INSERT INTO zitadel_nextgen.auth_attempts (project_id, id, required_checks, time_to_live, session_id, internal, deployment_id, release_id, flow_id, correlation_id, sign_in)` +
	` VALUES ($1, $2, $3::SMALLINT[], $4::INTERVAL, $5, $6, $7, $8, $10, $11, $12::JSONB)` +
	` RETURNING project_id, id, created_at` +
	`), inserted_checks AS (` +
	` INSERT INTO zitadel_nextgen.checks (project_id, auth_attempt_id, id, type, challenge_payload, factor_payload, last_challenged_at, last_verified_at)` +
	` SELECT ia.project_id, ia.id, checks.id, checks.type, checks.challenge_payload, checks.factor_payload,` +
	` CASE WHEN checks.is_challenge THEN NOW() ELSE NULL END,` +
	` CASE WHEN checks.is_factor AND NOT checks.is_challenge THEN COALESCE(checks.last_verified_at, NOW()) ELSE NULL END` +
	` FROM inserted_attempt ia` +
	` JOIN LATERAL jsonb_to_recordset(COALESCE($9::JSONB, '[]'::JSONB)) AS checks(id TEXT, type SMALLINT, challenge_payload JSONB, factor_payload JSONB, is_challenge BOOLEAN, is_factor BOOLEAN, last_verified_at TIMESTAMPTZ) ON TRUE` +
	` RETURNING id, type, last_challenged_at, last_verified_at` +
	`) SELECT ia.id, ia.created_at, ic.id, ic.type, ic.last_challenged_at, ic.last_verified_at` +
	` FROM inserted_attempt ia` +
	` LEFT JOIN inserted_checks ic ON TRUE`

const deleteAuthAttemptByIDStmt = `DELETE FROM zitadel_nextgen.auth_attempts WHERE project_id = $1 AND id = $2`

// The user check names an attempt's user; checks_user serves the subquery.
const deleteUserAuthAttemptsStmt = `DELETE FROM zitadel_nextgen.auth_attempts WHERE project_id = $1 AND id = ANY(ARRAY(` +
	`SELECT auth_attempt_id FROM zitadel_nextgen.checks` +
	` WHERE project_id = $1 AND type = $3 AND auth_attempt_id IS NOT NULL AND factor_payload->>'UserID' = $2))`

// deleteAuthAttemptsCreatedBeforeStmt names its rows by ctid, which leaves the
// planner no join of the whole table with the few rows to delete.
const deleteAuthAttemptsCreatedBeforeStmt = `DELETE FROM zitadel_nextgen.auth_attempts WHERE ctid = ANY(ARRAY(` +
	`SELECT ctid FROM zitadel_nextgen.auth_attempts WHERE created_at < $1 ORDER BY created_at LIMIT $2))`

const handoffAuthAttemptStmt = `UPDATE zitadel_nextgen.auth_attempts SET handoff_token = $3, handed_off_at = NOW(), sign_in = $4::JSONB WHERE project_id = $1 AND id = $2 AND handed_off_at IS NULL RETURNING handed_off_at`

const setAuthAttemptChallengeStmt = `INSERT INTO zitadel_nextgen.checks` +
	` (project_id, auth_attempt_id, type, id, last_challenged_at, challenge_payload)` +
	` VALUES ($1, $2, $3, $4, NOW(), $5::JSONB)` +
	` ON CONFLICT (project_id, auth_attempt_id, type) DO UPDATE SET` +
	` id = EXCLUDED.id,` +
	` last_challenged_at = NOW(), challenge_payload = EXCLUDED.challenge_payload, failure_count = 0, last_failed_at = NULL` +
	` RETURNING id, last_challenged_at`

// The attempt's user guard (service.AuthAttemptStatements.AuthAttemptChallengeSucceeded)
// under READ COMMITTED. A subquery reads the statement's snapshot, so a row
// another transaction changes while this statement waits for its lock goes
// unseen; only the locked row itself is re-read. So every write of a factor
// other than the user's rewrites the user row (authAttemptBindUserCTE), and a
// user write takes its cross-row check only while its row is still the
// version the snapshot saw (xmin). A factor verified after the snapshot has
// rewritten the user row, so the user write refuses.
//
// authAttemptUserGuard is the user row's condition, with checks as that row,
// $6 the user being written.
const authAttemptUserGuard = `((checks.last_verified_at IS NOT NULL AND checks.factor_payload->>'UserID' = $6)` +
	` OR (NOT EXISTS (SELECT 1 FROM zitadel_nextgen.checks f WHERE f.project_id = checks.project_id` +
	` AND f.auth_attempt_id = checks.auth_attempt_id AND f.type <> checks.type AND f.last_verified_at IS NOT NULL)` +
	` AND checks.xmin = (SELECT s.xmin FROM zitadel_nextgen.checks s WHERE s.project_id = checks.project_id AND s.id = checks.id)))`

// authAttemptBindUserCTE rewrites the attempt's verified user row when it
// names $6 ($7 is the user check type), unchanged, and returns nothing when
// it does not. The rewrite locks the row, so a concurrent user write either
// lands first and this re-reads the row and refuses, or waits and sees a
// version its snapshot did not.
const authAttemptBindUserCTE = `bound AS (UPDATE zitadel_nextgen.checks SET last_verified_at = last_verified_at` +
	` WHERE project_id = $1 AND auth_attempt_id = $2 AND type = $7` +
	` AND last_verified_at IS NOT NULL AND factor_payload->>'UserID' = $6 RETURNING id)`

const setAuthAttemptUserFactorStmt = `INSERT INTO zitadel_nextgen.checks` +
	` (project_id, auth_attempt_id, type, id, last_verified_at, factor_payload)` +
	` VALUES ($1, $2, $3, $4, NOW(), $5::JSONB)` +
	` ON CONFLICT (project_id, auth_attempt_id, type) DO UPDATE SET` +
	` last_verified_at = NOW(), factor_payload = EXCLUDED.factor_payload,` +
	` challenge_payload = NULL, last_challenged_at = NULL, failure_count = 0, last_failed_at = NULL` +
	` WHERE ` + authAttemptUserGuard +
	` RETURNING id, last_verified_at`

const setAuthAttemptFactorStmt = `WITH ` + authAttemptBindUserCTE +
	` INSERT INTO zitadel_nextgen.checks` +
	` (project_id, auth_attempt_id, type, id, last_verified_at, factor_payload)` +
	` SELECT $1::TEXT, $2::TEXT, $3::SMALLINT, $4::TEXT, NOW(), $5::JSONB WHERE EXISTS (SELECT 1 FROM bound)` +
	` ON CONFLICT (project_id, auth_attempt_id, type) DO UPDATE SET` +
	` last_verified_at = NOW(), factor_payload = EXCLUDED.factor_payload,` +
	` challenge_payload = NULL, last_challenged_at = NULL, failure_count = 0, last_failed_at = NULL` +
	` RETURNING id, last_verified_at`

// addAuthAttemptFactorStmt fills only a row without a verified factor. The
// conflict path locks the row and checks the WHERE against its latest version,
// so a concurrent writer cannot slip in between. The new id makes a challenge
// issued before this write stale.
const addAuthAttemptFactorStmt = `INSERT INTO zitadel_nextgen.checks` +
	` (project_id, auth_attempt_id, type, id, last_verified_at, factor_payload)` +
	` VALUES ($1, $2, $3, $4, NOW(), $5::JSONB)` +
	` ON CONFLICT (project_id, auth_attempt_id, type) DO UPDATE SET` +
	` id = EXCLUDED.id, last_verified_at = NOW(), factor_payload = EXCLUDED.factor_payload,` +
	` challenge_payload = NULL, last_challenged_at = NULL, failure_count = 0, last_failed_at = NULL` +
	` WHERE checks.last_verified_at IS NULL` +
	` RETURNING id, last_verified_at`

// authAttemptUserChallengeSucceededStmt answers whether the guard allowed the
// write as the snapshot saw it, and when the write applied.
const authAttemptUserChallengeSucceededStmt = `WITH guard AS (SELECT` +
	` NOT EXISTS (SELECT 1 FROM zitadel_nextgen.checks f WHERE f.project_id = $1 AND f.auth_attempt_id = $2` +
	` AND f.type <> $3 AND f.last_verified_at IS NOT NULL)` +
	` OR EXISTS (SELECT 1 FROM zitadel_nextgen.checks u WHERE u.project_id = $1 AND u.auth_attempt_id = $2` +
	` AND u.type = $3 AND u.last_verified_at IS NOT NULL AND u.factor_payload->>'UserID' = $6) AS allowed` +
	`), updated AS (UPDATE zitadel_nextgen.checks` +
	` SET last_verified_at = NOW(), factor_payload = $4::JSONB, challenge_payload = NULL, last_challenged_at = NULL, failure_count = 0` +
	` WHERE project_id = $1 AND auth_attempt_id = $2 AND type = $3 AND id = $5 AND ` + authAttemptUserGuard +
	` RETURNING last_verified_at)` +
	` SELECT (SELECT allowed FROM guard), (SELECT last_verified_at FROM updated)`

// authAttemptChallengeSucceededStmt answers whether the attempt's user is
// $6, and when the write applied.
const authAttemptChallengeSucceededStmt = `WITH ` + authAttemptBindUserCTE +
	`, updated AS (UPDATE zitadel_nextgen.checks` +
	` SET last_verified_at = NOW(), factor_payload = $4::JSONB, challenge_payload = NULL, last_challenged_at = NULL, failure_count = 0` +
	` WHERE project_id = $1 AND auth_attempt_id = $2 AND type = $3 AND id = $5 AND EXISTS (SELECT 1 FROM bound)` +
	` RETURNING last_verified_at)` +
	` SELECT EXISTS (SELECT 1 FROM bound), (SELECT last_verified_at FROM updated)`

const issueSSOStateStmt = `INSERT INTO zitadel_nextgen.checks` +
	` (project_id, auth_attempt_id, type, id, last_challenged_at, challenge_payload, lookup_hash)` +
	` VALUES ($1, $2, $3, $4, NOW(), $5::JSONB, $6)` +
	` ON CONFLICT (project_id, auth_attempt_id, type) DO UPDATE SET` +
	` id = EXCLUDED.id, last_challenged_at = NOW(), challenge_payload = EXCLUDED.challenge_payload,` +
	` lookup_hash = EXCLUDED.lookup_hash,` +
	` factor_payload = NULL, last_verified_at = NULL, failure_count = 0, last_failed_at = NULL` +
	` RETURNING id, last_challenged_at`

const selectPendingSSOStateStmt = `SELECT c.id, c.auth_attempt_id, c.challenge_payload, aa.created_at, aa.time_to_live` +
	` FROM zitadel_nextgen.checks c` +
	` JOIN zitadel_nextgen.auth_attempts aa ON aa.project_id = c.project_id AND aa.id = c.auth_attempt_id` +
	` WHERE c.project_id = $1 AND c.lookup_hash = $2 AND c.type = $3 AND c.last_challenged_at IS NOT NULL`

const consumeSSOStateStmt = `UPDATE zitadel_nextgen.checks` +
	` SET challenge_payload = NULL, last_challenged_at = NULL, factor_payload = NULL` +
	` WHERE project_id = $1 AND lookup_hash = $2 AND type = $3 AND last_challenged_at IS NOT NULL`

const setSSOCallbackResultStmt = `UPDATE zitadel_nextgen.checks SET factor_payload = $4::JSONB` +
	` WHERE project_id = $1 AND lookup_hash = $2 AND type = $3 AND last_challenged_at IS NULL` +
	` AND factor_payload IS NULL`

const deleteSSOCallbackStmt = `DELETE FROM zitadel_nextgen.checks WHERE project_id = $1 AND auth_attempt_id = $2 AND type = $3 AND id = $4`

// markSSOCallbackCollisionStmt replaces the parked result with the collision
// marker alone.
const markSSOCallbackCollisionStmt = `UPDATE zitadel_nextgen.checks SET factor_payload = $5::JSONB` +
	` WHERE project_id = $1 AND auth_attempt_id = $2 AND type = $3 AND id = $4`

const setAuthAttemptSignInStmt = `UPDATE zitadel_nextgen.auth_attempts SET sign_in = $3::JSONB WHERE project_id = $1 AND id = $2 AND sign_in IS NOT NULL`

const authAttemptChallengeFailedStmt = `UPDATE zitadel_nextgen.checks` +
	` SET last_failed_at = NOW(), failure_count = failure_count + 1` +
	` WHERE project_id = $1 AND auth_attempt_id = $2 AND type = $3 AND id = $4` +
	` RETURNING last_failed_at, failure_count`

type authAttemptStatements struct{ statement }

func newAuthAttemptStatements(client queryExecutor) authAttemptStatements {
	return authAttemptStatements{
		client: client,
	}
}

// CreateAuthAttempt implements [service.AuthAttemptStatements].
func (as authAttemptStatements) CreateAuthAttempt(ctx context.Context, authAttempt *domain.AuthAttempt) error {
	if err := ensureManagedID(&authAttempt.ID, domain.PrefixAuthAttempt); err != nil {
		return err
	}
	checkIDs := make([]string, len(authAttempt.Checks))
	for i := range authAttempt.Checks {
		if err := ensureManagedID(&checkIDs[i], domain.PrefixChallenge); err != nil {
			return err
		}
	}
	checkRowsJSON, err := authattempt.ChecksToJSON(authAttempt.Checks, checkIDs)
	if err != nil {
		return err
	}

	requiredChecks := make([]int16, len(authAttempt.RequiredChecks))
	for i, c := range authAttempt.RequiredChecks {
		requiredChecks[i] = int16(c)
	}

	signIn, err := authattempt.MarshalSignIn(authAttempt.SignIn)
	if err != nil {
		return err
	}
	rows, err := as.client.Query(ctx, createAuthAttemptStmt,
		authAttempt.ProjectID, authAttempt.ID, requiredChecks, authAttempt.TimeToLive,
		authattempt.SessionIDArg(authAttempt.SessionID), authAttempt.Internal,
		authattempt.EmptyStringArg(authAttempt.DeploymentID), authattempt.EmptyStringArg(authAttempt.ReleaseID), checkRowsJSON,
		authattempt.EmptyStringArg(authAttempt.FlowID), authattempt.EmptyStringArg(authAttempt.CorrelationID), signIn)
	if err != nil {
		return wrapError(err)
	}
	defer rows.Close()

	challengeIDByType := make(map[domain.AuthCheckType]string, len(authAttempt.Checks))
	lastChallengedAtByType := make(map[domain.AuthCheckType]time.Time, len(authAttempt.Checks))
	lastVerifiedAtByType := make(map[domain.AuthCheckType]time.Time, len(authAttempt.Checks))
	for rows.Next() {
		var (
			attemptID        string
			createdAt        time.Time
			challengeID      *string
			checkType        *uint8
			lastChallengedAt *time.Time
			lastVerifiedAt   *time.Time
		)
		err = rows.Scan(&attemptID, &createdAt, &challengeID, &checkType, &lastChallengedAt, &lastVerifiedAt)
		if err != nil {
			return wrapError(err)
		}
		authAttempt.ID = attemptID
		authAttempt.CreatedAt = createdAt
		if checkType != nil {
			checkTypeV := domain.AuthCheckType(*checkType)
			if challengeID != nil && *challengeID != "" {
				challengeIDByType[checkTypeV] = *challengeID
			}
			if lastChallengedAt != nil {
				lastChallengedAtByType[checkTypeV] = *lastChallengedAt
			}
			if lastVerifiedAt != nil {
				lastVerifiedAtByType[checkTypeV] = *lastVerifiedAt
			}
		}
	}
	if err = rows.Err(); err != nil {
		return wrapError(err)
	}
	if authAttempt.ID == "" || authAttempt.CreatedAt.IsZero() {
		return fmt.Errorf("failed to create auth attempt: no rows returned")
	}

	for _, check := range authAttempt.Checks {
		if t, ok := challengeIDByType[check.Type()]; ok {
			if challenge, ok := check.(domain.AuthChallenge); ok {
				challenge.SetID(t)
			}
		}
		if t, ok := lastChallengedAtByType[check.Type()]; ok {
			if challenge, ok := check.(domain.AuthChallenge); ok {
				challenge.SetLastChallengedAt(t)
			}
		}
		if t, ok := lastVerifiedAtByType[check.Type()]; ok {
			if factor, ok := check.(domain.AuthFactor); ok {
				factor.SetLastVerifiedAt(t)
			}
		}
	}
	return nil
}

// GetAuthAttemptByID implements [service.AuthAttemptStatements].
func (as authAttemptStatements) GetAuthAttemptByID(ctx context.Context, projectID, authAttemptID string) (*domain.AuthAttempt, error) {
	var c statementCompiler
	c.WriteString(authAttemptGetSelect)
	c.WriteString(" WHERE aa.project_id = ")
	c.WriteArg(projectID)
	c.WriteString(" AND aa.id = ")
	c.WriteArg(database.Identity(authAttemptID))
	return as.get(ctx, c.String(), c.args...)
}

// GetAuthAttemptByHandoffToken implements [service.AuthAttemptStatements].
func (as authAttemptStatements) GetAuthAttemptByHandoffToken(ctx context.Context, projectID string, handoffToken []byte) (*domain.AuthAttempt, error) {
	attempt, _, err := as.getAuthAttemptForExchange(ctx, projectID, handoffToken)
	return attempt, err
}

func (as authAttemptStatements) getAuthAttemptForExchange(ctx context.Context, projectID string, handoffToken []byte) (*domain.AuthAttempt, []session.StoredCheck, error) {
	var c statementCompiler
	c.WriteString(authAttemptGetSelect)
	c.WriteString(" WHERE aa.project_id = ")
	c.WriteArg(projectID)
	c.WriteString(" AND aa.handoff_token = ")
	c.WriteArg(handoffToken)
	return as.getWithChecks(ctx, c.String(), c.args...)
}

func (as authAttemptStatements) get(ctx context.Context, query string, args ...any) (*domain.AuthAttempt, error) {
	attempt, _, err := as.getWithChecks(ctx, query, args...)
	return attempt, err
}

func (as authAttemptStatements) getWithChecks(ctx context.Context, query string, args ...any) (*domain.AuthAttempt, []session.StoredCheck, error) {
	attempt := new(domain.AuthAttempt)
	rows, err := as.client.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, wrapError(err)
	}
	defer rows.Close()
	verified, err := as.scan(rows, attempt)
	if err != nil {
		return nil, nil, err
	}
	return attempt, verified, nil
}

func (as authAttemptStatements) scan(rows pgx.Rows, attempt *domain.AuthAttempt) ([]session.StoredCheck, error) {
	var (
		found    bool
		verified []session.StoredCheck
	)
	for rows.Next() {
		found = true
		var (
			handoffToken     []byte
			handedOffAt      *time.Time
			sessionID        *string
			requiredChecks   []int16
			checkType        *domain.AuthCheckType
			timeToLive       *time.Duration
			deploymentID     *string
			releaseID        *string
			flowID           *string
			correlationID    *string
			signIn           []byte
			challengeID      *string
			lastChallengedAt *time.Time
			verifiedAt       *time.Time
			lastFailedAt     *time.Time
			failureCount     *uint16
			challenge        []byte
			factor           []byte
		)
		err := rows.Scan(
			&attempt.ProjectID, &attempt.ID, &handoffToken, &handedOffAt, &sessionID,
			&requiredChecks, &attempt.CreatedAt, &checkType, &timeToLive, &attempt.Internal,
			&deploymentID, &releaseID, &flowID, &correlationID, &signIn,
			&challengeID, &lastChallengedAt, &verifiedAt, &lastFailedAt, &failureCount, &challenge, &factor)
		if err != nil {
			return nil, wrapError(err)
		}

		attempt.RequiredChecks = make([]domain.AuthCheckType, len(requiredChecks))
		for i, c := range requiredChecks {
			attempt.RequiredChecks[i] = domain.AuthCheckType(c)
		}
		if len(handoffToken) > 0 {
			attempt.HandoffToken = &domain.HandoffToken{TokenHash: handoffToken}
		}
		if handedOffAt != nil {
			attempt.HandedOffAt = handedOffAt
		}
		attempt.SessionID = sessionID
		attempt.TimeToLive = timeToLive
		if deploymentID != nil {
			attempt.DeploymentID = *deploymentID
		}
		if releaseID != nil {
			attempt.ReleaseID = *releaseID
		}
		if flowID != nil {
			attempt.FlowID = *flowID
		}
		if correlationID != nil {
			attempt.CorrelationID = *correlationID
		}
		if attempt.SignIn, err = authattempt.UnmarshalSignIn(signIn); err != nil {
			return nil, err
		}

		if checkType == nil {
			continue
		}
		var (
			challengeIDV      string
			lastChallengedAtV time.Time
			lastFailedAtV     time.Time
			verifiedAtV       time.Time
			failureCountV     uint16
		)
		if challengeID != nil {
			challengeIDV = *challengeID
		}
		if lastChallengedAt != nil {
			lastChallengedAtV = *lastChallengedAt
		}
		if lastFailedAt != nil {
			lastFailedAtV = *lastFailedAt
		}
		if verifiedAt != nil {
			verifiedAtV = *verifiedAt
		}
		if failureCount != nil {
			failureCountV = *failureCount
		}
		checks, err := session.DecodeAuthChecks(*checkType, challengeIDV, lastChallengedAtV, lastFailedAtV, verifiedAtV, failureCountV, challenge, factor)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal auth check: %w", err)
		}
		for _, checker := range checks {
			attempt.SetCheck(checker)
			if f, ok := checker.(domain.AuthFactor); ok && !verifiedAtV.IsZero() {
				verified = append(verified, session.StoredCheckFromFactor(challengeIDV, *checkType, verifiedAtV, true, f))
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	if !found {
		return nil, domain.ErrAuthAttemptNotFound()
	}
	return verified, nil
}

// DeleteAuthAttemptByID implements [service.AuthAttemptStatements].
func (as authAttemptStatements) DeleteAuthAttemptByID(ctx context.Context, projectID, authAttemptID string) error {
	_, err := as.client.Exec(ctx, deleteAuthAttemptByIDStmt, projectID, authAttemptID)
	return wrapError(err)
}

// DeleteUserAuthAttempts implements [service.AuthAttemptStatements].
func (as authAttemptStatements) DeleteUserAuthAttempts(ctx context.Context, projectID, userID string) error {
	_, err := as.client.Exec(ctx, deleteUserAuthAttemptsStmt, projectID, userID, domain.AuthCheckTypeUser)
	return wrapError(err)
}

// DeleteAuthAttemptsCreatedBefore implements [service.AuthAttemptStatements].
func (as authAttemptStatements) DeleteAuthAttemptsCreatedBefore(ctx context.Context, before time.Time, limit uint32) (int64, error) {
	tag, err := as.client.Exec(ctx, deleteAuthAttemptsCreatedBeforeStmt, before, limit)
	return tag.RowsAffected(), wrapError(err)
}

// HandoffAuthAttempt implements [service.AuthAttemptStatements].
func (as authAttemptStatements) HandoffAuthAttempt(ctx context.Context, attempt *domain.AuthAttempt) error {
	if attempt.HandoffToken == nil {
		return fmt.Errorf("failed to handoff auth attempt: handoff token is required")
	}
	signIn, err := authattempt.MarshalSignIn(attempt.SignIn)
	if err != nil {
		return err
	}
	var handedOffAt time.Time
	err = as.client.QueryRow(ctx, handoffAuthAttemptStmt,
		attempt.ProjectID, attempt.ID, attempt.HandoffToken.TokenHash, signIn).Scan(&handedOffAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return as.handoffRefused(ctx, attempt, wrapError(err))
	}
	if err != nil {
		return wrapError(err)
	}
	attempt.HandedOffAt = &handedOffAt
	return nil
}

// handoffRefused explains a handoff that updated no row: the attempt is
// missing (noRow is returned) or another request already handed it off.
func (as authAttemptStatements) handoffRefused(ctx context.Context, attempt *domain.AuthAttempt, noRow error) error {
	_, err := as.GetAuthAttemptByID(ctx, attempt.ProjectID, attempt.ID)
	if errors.Is(err, domain.ErrAuthAttemptNotFound()) {
		return noRow
	}
	if err != nil {
		return err
	}
	return domain.ErrAuthAttemptAlreadyHandedOff()
}

// SetAuthAttemptChallenge implements [service.AuthAttemptStatements].
func (as authAttemptStatements) SetAuthAttemptChallenge(ctx context.Context, projectID, authAttemptID string, challenge domain.AuthChallenge) error {
	payload, err := authattempt.MarshalPayloadJSON(challenge.Payload())
	if err != nil {
		return fmt.Errorf("failed to marshal challenge payload: %w", err)
	}
	var checkID string
	if err := ensureManagedID(&checkID, domain.PrefixChallenge); err != nil {
		return err
	}
	var id string
	var lastChallengedAt time.Time
	err = as.client.QueryRow(ctx, setAuthAttemptChallengeStmt,
		projectID, authAttemptID, challenge.Type(), checkID, payload).
		Scan(&id, &lastChallengedAt)
	if err != nil {
		return wrapError(err)
	}
	challenge.SetID(id)
	challenge.SetLastChallengedAt(lastChallengedAt)
	challenge.SetFailureCount(0)
	challenge.SetLastFailedAt(time.Time{})
	return nil
}

// SetAuthAttemptFactor implements [service.AuthAttemptStatements].
func (as authAttemptStatements) SetAuthAttemptFactor(ctx context.Context, projectID, authAttemptID string, factor domain.AuthFactor, userID string) (string, error) {
	stmt, args := setAuthAttemptFactorStmt, []any{userID, domain.AuthCheckTypeUser}
	if factor.Type() == domain.AuthCheckTypeUser {
		stmt, args = setAuthAttemptUserFactorStmt, []any{userID}
	}
	id, err := as.writeAuthAttemptFactor(ctx, stmt, projectID, authAttemptID, factor, args...)
	if _, noRow := errors.AsType[*database.NoRowFoundError](err); noRow {
		return "", database.NewGuardError(database.GuardAuthAttemptUser)
	}
	return id, err
}

// AddAuthAttemptFactor implements [service.AuthAttemptStatements].
func (as authAttemptStatements) AddAuthAttemptFactor(ctx context.Context, projectID, authAttemptID string, factor domain.AuthFactor) (string, error) {
	id, err := as.writeAuthAttemptFactor(ctx, addAuthAttemptFactorStmt, projectID, authAttemptID, factor)
	if _, noRow := errors.AsType[*database.NoRowFoundError](err); noRow {
		return "", database.NewUniqueError("checks", "", err)
	}
	return id, err
}

func (as authAttemptStatements) writeAuthAttemptFactor(ctx context.Context, stmt, projectID, authAttemptID string, factor domain.AuthFactor, extra ...any) (string, error) {
	payload, err := authattempt.MarshalPayloadJSON(factor.Payload())
	if err != nil {
		return "", fmt.Errorf("failed to marshal factor payload: %w", err)
	}
	var checkID string
	if err := ensureManagedID(&checkID, domain.PrefixChallenge); err != nil {
		return "", err
	}
	var id string
	var lastVerifiedAt time.Time
	args := append([]any{projectID, authAttemptID, factor.Type(), checkID, payload}, extra...)
	err = as.client.QueryRow(ctx, stmt, args...).Scan(&id, &lastVerifiedAt)
	if err != nil {
		return "", wrapError(err)
	}
	factor.SetLastVerifiedAt(lastVerifiedAt)
	return id, nil
}

// AuthAttemptChallengeSucceeded implements [service.AuthAttemptStatements].
func (as authAttemptStatements) AuthAttemptChallengeSucceeded(ctx context.Context, projectID, authAttemptID string, factor domain.AuthFactor, challengeID, userID string) error {
	factorPayload, err := authattempt.MarshalPayloadJSON(factor.Payload())
	if err != nil {
		return fmt.Errorf("failed to marshal factor payload: %w", err)
	}
	stmt, args := authAttemptChallengeSucceededStmt, []any{
		projectID, authAttemptID, factor.Type(), factorPayload, challengeID, userID, domain.AuthCheckTypeUser,
	}
	if factor.Type() == domain.AuthCheckTypeUser {
		stmt, args = authAttemptUserChallengeSucceededStmt, args[:6]
	}
	var (
		allowed        bool
		lastVerifiedAt *time.Time
	)
	if err := as.client.QueryRow(ctx, stmt, args...).Scan(&allowed, &lastVerifiedAt); err != nil {
		return wrapError(err)
	}
	if !allowed {
		return database.NewGuardError(database.GuardAuthAttemptUser)
	}
	if lastVerifiedAt == nil {
		return domain.ErrAuthAttemptStaleChallenge()
	}
	factor.SetLastVerifiedAt(*lastVerifiedAt)
	return nil
}

// AuthAttemptChallengeFailed implements [service.AuthAttemptStatements].
func (as authAttemptStatements) AuthAttemptChallengeFailed(ctx context.Context, projectID, authAttemptID string, challenge domain.AuthChallenge) error {
	var lastFailedAt time.Time
	var failureCount uint16
	err := as.client.QueryRow(ctx, authAttemptChallengeFailedStmt,
		projectID, authAttemptID, challenge.Type(), challenge.GetID()).
		Scan(&lastFailedAt, &failureCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrAuthAttemptStaleChallenge()
		}
		return wrapError(err)
	}
	challenge.SetLastFailedAt(lastFailedAt)
	challenge.SetFailureCount(failureCount)
	return nil
}

// IssueSSOState implements [service.AuthAttemptStatements].
func (as authAttemptStatements) IssueSSOState(ctx context.Context, projectID, authAttemptID string, check *domain.SSOCallbackCheck) error {
	payload, err := authattempt.MarshalPayloadJSON(check.Pending)
	if err != nil {
		return fmt.Errorf("failed to marshal sso state payload: %w", err)
	}
	checkID := check.ID
	if err := ensureManagedID(&checkID, domain.PrefixChallenge); err != nil {
		return err
	}
	var id string
	var issuedAt time.Time
	err = as.client.QueryRow(ctx, issueSSOStateStmt,
		projectID, authAttemptID, domain.AuthCheckTypeSSOCallback, checkID, payload, check.StateHash).
		Scan(&id, &issuedAt)
	if err != nil {
		return fmt.Errorf("failed to issue sso state: %w", wrapError(err))
	}
	check.ID = id
	check.AuthAttemptID = authAttemptID
	check.IssuedAt = issuedAt
	return nil
}

// ConsumeSSOState implements [service.AuthAttemptStatements].
func (as authAttemptStatements) ConsumeSSOState(ctx context.Context, projectID, stateHash, bindingNonce string) (*domain.SSOCallbackCheck, error) {
	check := &domain.SSOCallbackCheck{StateHash: stateHash}
	var payload []byte
	var createdAt time.Time
	var timeToLive *time.Duration
	err := as.client.QueryRow(ctx, selectPendingSSOStateStmt,
		projectID, stateHash, domain.AuthCheckTypeSSOCallback).
		Scan(&check.ID, &check.AuthAttemptID, &payload, &createdAt, &timeToLive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSSOStateInvalid()
		}
		return nil, fmt.Errorf("failed to read sso state: %w", wrapError(err))
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &check.Pending); err != nil {
			return nil, fmt.Errorf("failed to unmarshal sso state payload: %w", err)
		}
	}
	// The cookie is checked before anything is burned: a caller who knows the
	// state but not the cookie must not be able to end the user's ceremony.
	if check.Pending == nil || !check.Pending.MatchesBindingNonce(bindingNonce) {
		return nil, domain.ErrSSOStateInvalid()
	}
	attempt := domain.AuthAttempt{CreatedAt: createdAt, TimeToLive: timeToLive}
	// The guarded update is the single-use gate: a racing consumer that
	// already cleared the challenge state leaves zero rows for this one. The
	// clock is read after the burn, so a consume that stalls on the update
	// cannot hand back a state that has meanwhile expired.
	tag, err := as.client.Exec(ctx, consumeSSOStateStmt, projectID, stateHash, domain.AuthCheckTypeSSOCallback)
	if err != nil {
		return nil, fmt.Errorf("failed to consume sso state: %w", wrapError(err))
	}
	if tag.RowsAffected() == 0 || attempt.IsExpired() {
		return nil, domain.ErrSSOStateInvalid()
	}
	return check, nil
}

// SetSSOCallbackResult implements [service.AuthAttemptStatements].
func (as authAttemptStatements) SetSSOCallbackResult(ctx context.Context, projectID, stateHash string, result *domain.SSOCallbackResult) error {
	payload, err := authattempt.MarshalPayloadJSON(result)
	if err != nil {
		return fmt.Errorf("failed to marshal sso callback result: %w", err)
	}
	tag, err := as.client.Exec(ctx, setSSOCallbackResultStmt,
		projectID, stateHash, domain.AuthCheckTypeSSOCallback, payload)
	if err != nil {
		return fmt.Errorf("failed to set sso callback result: %w", wrapError(err))
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrSSOStateInvalid()
	}
	return nil
}

// DeleteSSOCallback implements [service.AuthAttemptStatements].
func (as authAttemptStatements) DeleteSSOCallback(ctx context.Context, projectID, authAttemptID, checkID string) error {
	tag, err := as.client.Exec(ctx, deleteSSOCallbackStmt, projectID, authAttemptID, domain.AuthCheckTypeSSOCallback, checkID)
	if err != nil {
		return fmt.Errorf("failed to delete sso callback: %w", wrapError(err))
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrSSOStateInvalid()
	}
	return nil
}

func (as authAttemptStatements) MarkSSOCallbackCollision(ctx context.Context, projectID, authAttemptID, checkID string, marker domain.SSOCallbackResult) error {
	// The marker replaces the result: the provider's subject and claims go.
	payload, err := authattempt.MarshalPayloadJSON(&marker)
	if err != nil {
		return fmt.Errorf("failed to marshal sso collision marker: %w", err)
	}
	tag, err := as.client.Exec(ctx, markSSOCallbackCollisionStmt, projectID, authAttemptID, domain.AuthCheckTypeSSOCallback, checkID, payload)
	if err != nil {
		return fmt.Errorf("failed to mark sso callback collision: %w", wrapError(err))
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrSSOStateInvalid()
	}
	return nil
}

func (as authAttemptStatements) SetAuthAttemptSignIn(ctx context.Context, projectID, authAttemptID string, signIn *domain.AttemptSignIn) error {
	encoded, err := authattempt.MarshalSignIn(signIn)
	if err != nil {
		return err
	}
	tag, err := as.client.Exec(ctx, setAuthAttemptSignInStmt, projectID, authAttemptID, encoded)
	if err != nil {
		return fmt.Errorf("failed to set the sign-in of an auth attempt: %w", wrapError(err))
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrAuthAttemptNotFound()
	}
	return nil
}

var _ service.AuthAttemptStatements = (*authAttemptStatements)(nil)
