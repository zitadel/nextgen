package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authattempt"
)

const (
	createAuthRequestColumns = `project_id, id, client_id, redirect_uri, state, scopes, code_challenge, issuer, deployment_id, release_id, binding_hash, created_at, expires_at, correlation_id, resource, prompt, max_age, login_hint, idp_hint`
	authRequestColumns       = createAuthRequestColumns + `, code_hash, user_id, session_id, code_expires_at`
	createAuthRequestStmt    = `INSERT INTO auth_requests (` + createAuthRequestColumns + `)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	getAuthRequestStmt     = `SELECT ` + authRequestColumns + ` FROM auth_requests WHERE project_id = ? AND id = ?`
	setAuthRequestCodeStmt = `UPDATE auth_requests SET code_hash = ?, user_id = ?, session_id = ?, code_expires_at = ?, scopes = ?` +
		` WHERE project_id = ? AND id = ? AND code_hash IS NULL AND expires_at > ?`
	expireAuthRequestStmt = `UPDATE auth_requests SET expires_at = ?` +
		` WHERE project_id = ? AND id = ? AND code_hash IS NULL AND expires_at > ?`
	redeemAuthRequestCodeStmt = `DELETE FROM auth_requests WHERE project_id = ? AND code_hash = ? RETURNING ` + authRequestColumns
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
	scopes, err := encodeJSON(request.Scopes)
	if err != nil {
		return wrapError(err)
	}
	var maxAgeSeconds *int64
	if request.MaxAge != nil {
		maxAgeSeconds = new(int64(request.MaxAge.Seconds()))
	}
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createAuthRequestStmt,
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
		now,
		request.ExpiresAt.UnixNano(),
		authattempt.EmptyStringArg(request.CorrelationID),
		authattempt.EmptyStringArg(request.Resource),
		// Space-separated, as the client sends it.
		authattempt.EmptyStringArg(strings.Join(request.Prompt, " ")),
		maxAgeSeconds,
		authattempt.EmptyStringArg(request.LoginHint),
		authattempt.EmptyStringArg(request.IDPHint),
	); err != nil {
		return wrapError(err)
	}
	request.CreatedAt = timeFromUnixNano(now)
	return nil
}

// GetAuthRequest implements [service.AuthRequestStatements].
func (s authRequestStatements) GetAuthRequest(ctx context.Context, projectID, id string) (*domain.AuthRequest, error) {
	rows, err := s.client.Query(ctx, getAuthRequestStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	request, err := collectExactlyOneRow(rows, scanAuthRequest)
	if err != nil {
		return nil, wrapError(err)
	}
	return request, nil
}

// SetAuthRequestCode implements [service.AuthRequestStatements].
func (s authRequestStatements) SetAuthRequestCode(ctx context.Context, request *domain.AuthRequest, now time.Time) error {
	scopes := request.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	encoded, err := encodeJSON(scopes)
	if err != nil {
		return wrapError(err)
	}
	n, err := execAffected(ctx, s.client, setAuthRequestCodeStmt,
		request.CodeHash,
		request.UserID,
		request.SessionID,
		nullUnixNano(request.CodeExpiresAt),
		encoded,
		request.ProjectID,
		request.ID,
		now.UnixNano(),
	)
	if err != nil {
		return err
	}
	if n == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// ExpireAuthRequest implements [service.AuthRequestStatements].
func (s authRequestStatements) ExpireAuthRequest(ctx context.Context, projectID, id string, now time.Time) error {
	n, err := execAffected(ctx, s.client, expireAuthRequestStmt, now.UnixNano(), projectID, id, now.UnixNano())
	if err != nil {
		return err
	}
	if n == 0 {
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
	defer rows.Close()
	request, err := collectExactlyOneRow(rows, scanAuthRequest)
	if err != nil {
		return nil, wrapError(err)
	}
	return request, nil
}

func scanAuthRequest(rows *sql.Rows) (*domain.AuthRequest, error) {
	var (
		request                    domain.AuthRequest
		scopes                     string
		createdNano                int64
		expiresNano                int64
		userID, sessionID          sql.NullString
		correlationID, resource    sql.NullString
		prompt, loginHint, idpHint sql.NullString
		maxAgeSeconds              sql.NullInt64
		codeExpiresNano            sql.NullInt64
	)
	if err := rows.Scan(
		&request.ProjectID,
		&request.ID,
		&request.ClientID,
		&request.RedirectURI,
		&request.State,
		&scopes,
		&request.CodeChallenge,
		&request.Issuer,
		&request.DeploymentID,
		&request.ReleaseID,
		&request.BindingHash,
		&createdNano,
		&expiresNano,
		&correlationID,
		&resource,
		&prompt,
		&maxAgeSeconds,
		&loginHint,
		&idpHint,
		&request.CodeHash,
		&userID,
		&sessionID,
		&codeExpiresNano,
	); err != nil {
		return nil, err
	}
	var err error
	if request.Scopes, err = decodeJSONStrings(scopes); err != nil {
		return nil, fmt.Errorf("decode auth request scopes: %w", err)
	}
	request.CreatedAt = timeFromUnixNano(createdNano)
	request.ExpiresAt = timeFromUnixNano(expiresNano)
	request.UserID = userID.String
	request.SessionID = sessionID.String
	request.CorrelationID = correlationID.String
	request.Resource = resource.String
	if prompt.Valid {
		request.Prompt = strings.Fields(prompt.String)
	}
	if maxAgeSeconds.Valid {
		request.MaxAge = new(time.Duration(maxAgeSeconds.Int64) * time.Second)
	}
	request.LoginHint = loginHint.String
	request.IDPHint = idpHint.String
	if codeExpiresNano.Valid {
		request.CodeExpiresAt = new(timeFromUnixNano(codeExpiresNano.Int64))
	}
	return &request, nil
}

const deleteAuthRequestsExpiredBeforeStmt = `DELETE FROM auth_requests WHERE (project_id, id) IN (` +
	`SELECT project_id, id FROM auth_requests WHERE expires_at < ? ORDER BY expires_at LIMIT ?)`

// DeleteAuthRequestsExpiredBefore implements [service.AuthRequestStatements].
func (s authRequestStatements) DeleteAuthRequestsExpiredBefore(ctx context.Context, before time.Time, limit uint32) (int64, error) {
	return execAffected(ctx, s.client, deleteAuthRequestsExpiredBeforeStmt, before.UnixNano(), limit)
}

var _ service.AuthRequestStatements = (*authRequestStatements)(nil)
