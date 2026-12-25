package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/muhlemmer/gu"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authattempt"
)

const (
	authRequestColumns = `project_id, id, client_id, redirect_uri, state, scopes, code_challenge, issuer, deployment_id, release_id, binding_hash, created_at, expires_at, code_hash, user_id, session_id, code_expires_at, correlation_id, resource, prompt, max_age, login_hint, idp_hint`
	// createAuthRequestStmt also deletes the project's requests that expired
	// longer than a day ago: nothing else deletes one that nobody finished. A
	// request's code expires minutes after it, so the day covers both, and
	// lets a late answer or redemption still read why it is refused. It
	// deletes a bounded number, and passes over rows another create deletes,
	// so no request waits for the clean-up of the ones before it.
	createAuthRequestStmt = `WITH pruned AS (` +
		`DELETE FROM zitadel_nextgen.auth_requests WHERE project_id = $1 AND id IN (` +
		`SELECT id FROM zitadel_nextgen.auth_requests WHERE project_id = $1 AND expires_at < now() - INTERVAL '1 day'` +
		` ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED)` +
		`) INSERT INTO zitadel_nextgen.auth_requests` +
		` (project_id, id, client_id, redirect_uri, state, scopes, code_challenge, issuer, deployment_id, release_id, binding_hash, expires_at, correlation_id, resource, prompt, max_age, login_hint, idp_hint)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18) RETURNING created_at`
	getAuthRequestStmt     = `SELECT ` + authRequestColumns + ` FROM zitadel_nextgen.auth_requests WHERE project_id = $1 AND id = $2`
	setAuthRequestCodeStmt = `UPDATE zitadel_nextgen.auth_requests SET code_hash = $3, user_id = $4, session_id = $5, code_expires_at = $6, scopes = $8` +
		` WHERE project_id = $1 AND id = $2 AND code_hash IS NULL AND expires_at > $7`
	expireAuthRequestStmt = `UPDATE zitadel_nextgen.auth_requests SET expires_at = $3` +
		` WHERE project_id = $1 AND id = $2 AND code_hash IS NULL AND expires_at > $3`
	redeemAuthRequestCodeStmt = `DELETE FROM zitadel_nextgen.auth_requests WHERE project_id = $1 AND code_hash = $2 RETURNING ` + authRequestColumns
)

type authRequestStatements struct{ statement }

func newAuthRequestStatements(client queryExecutor) authRequestStatements {
	return authRequestStatements{client: client}
}

// CreateAuthRequest implements [service.AuthRequestStatements].
func (s authRequestStatements) CreateAuthRequest(ctx context.Context, request *domain.AuthRequest) error {
	if err := ensureManagedID(&request.ID, domain.PrefixAuthRequest); err != nil {
		return err
	}
	// A nil slice is written as NULL, which the column refuses.
	scopes := request.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	if err := s.client.QueryRow(ctx, createAuthRequestStmt,
		request.ProjectID,
		request.ID,
		request.ClientID,
		request.RedirectURI,
		request.State,
		scopes,
		request.CodeChallenge,
		request.Issuer,
		request.DeploymentID,
		request.ReleaseID,
		request.BindingHash,
		request.ExpiresAt,
		authattempt.EmptyStringArg(request.CorrelationID),
		authattempt.EmptyStringArg(request.Resource),
		// Space-separated, as the client sends it.
		authattempt.EmptyStringArg(strings.Join(request.Prompt, " ")),
		maxAgeSecondsArg(request.MaxAge),
		authattempt.EmptyStringArg(request.LoginHint),
		authattempt.EmptyStringArg(request.IDPHint),
	).Scan(&request.CreatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// GetAuthRequest implements [service.AuthRequestStatements].
func (s authRequestStatements) GetAuthRequest(ctx context.Context, projectID, id string) (*domain.AuthRequest, error) {
	rows, err := s.client.Query(ctx, getAuthRequestStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	request, err := pgx.CollectExactlyOneRow(rows, scanAuthRequest)
	if err != nil {
		return nil, wrapError(err)
	}
	return request, nil
}

// SetAuthRequestCode implements [service.AuthRequestStatements].
func (s authRequestStatements) SetAuthRequestCode(ctx context.Context, request *domain.AuthRequest, now time.Time) error {
	tag, err := s.client.Exec(ctx, setAuthRequestCodeStmt,
		request.ProjectID,
		request.ID,
		request.CodeHash,
		request.UserID,
		request.SessionID,
		request.CodeExpiresAt,
		now,
		scopesArg(request.Scopes),
	)
	if err != nil {
		return wrapError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// ExpireAuthRequest implements [service.AuthRequestStatements].
func (s authRequestStatements) ExpireAuthRequest(ctx context.Context, projectID, id string, now time.Time) error {
	tag, err := s.client.Exec(ctx, expireAuthRequestStmt, projectID, id, now)
	if err != nil {
		return wrapError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// RedeemAuthRequestCode implements [service.AuthRequestStatements].
func (s authRequestStatements) RedeemAuthRequestCode(ctx context.Context, projectID string, codeHash domain.Hashed) (*domain.AuthRequest, error) {
	rows, err := s.client.Query(ctx, redeemAuthRequestCodeStmt, projectID, codeHash)
	if err != nil {
		return nil, wrapError(err)
	}
	request, err := pgx.CollectExactlyOneRow(rows, scanAuthRequest)
	if err != nil {
		return nil, wrapError(err)
	}
	return request, nil
}

// scopesArg is the scopes column's value: never NULL, an empty array for
// none.
func scopesArg(scopes []string) []string {
	if scopes == nil {
		return []string{}
	}
	return scopes
}

// maxAgeSecondsArg is the max_age column's value, in seconds: NULL for no
// limit.
func maxAgeSecondsArg(maxAge *time.Duration) *int64 {
	if maxAge == nil {
		return nil
	}
	return new(int64(maxAge.Seconds()))
}

func scanAuthRequest(row pgx.CollectableRow) (*domain.AuthRequest, error) {
	var (
		request                    domain.AuthRequest
		userID, sessionID          *string
		correlationID, resource    *string
		prompt, loginHint, idpHint *string
		maxAgeSeconds              *int64
	)
	if err := row.Scan(
		&request.ProjectID,
		&request.ID,
		&request.ClientID,
		&request.RedirectURI,
		&request.State,
		&request.Scopes,
		&request.CodeChallenge,
		&request.Issuer,
		&request.DeploymentID,
		&request.ReleaseID,
		&request.BindingHash,
		&request.CreatedAt,
		&request.ExpiresAt,
		&request.CodeHash,
		&userID,
		&sessionID,
		&request.CodeExpiresAt,
		&correlationID,
		&resource,
		&prompt,
		&maxAgeSeconds,
		&loginHint,
		&idpHint,
	); err != nil {
		return nil, err
	}
	if maxAgeSeconds != nil {
		request.MaxAge = new(time.Duration(*maxAgeSeconds) * time.Second)
	}
	request.LoginHint = gu.Value(loginHint)
	request.IDPHint = gu.Value(idpHint)
	request.CorrelationID = gu.Value(correlationID)
	request.Resource = gu.Value(resource)
	if prompt != nil {
		request.Prompt = strings.Fields(*prompt)
	}
	request.UserID = gu.Value(userID)
	request.SessionID = gu.Value(sessionID)
	return &request, nil
}

var _ service.AuthRequestStatements = (*authRequestStatements)(nil)
