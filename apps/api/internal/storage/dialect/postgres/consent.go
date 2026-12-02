package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	consentColumns = `project_id, id, user_id, client_id, resource, scopes, declined_scopes, client_digest, session_id, created_at, updated_at, expires_at`
	getConsentStmt = `SELECT ` + consentColumns + ` FROM zitadel_nextgen.consents` +
		` WHERE project_id = $1 AND user_id = $2 AND client_id = $3 AND resource = $4`
	// putConsentStmt keeps the id and created_at of the consent there is.
	putConsentStmt = `INSERT INTO zitadel_nextgen.consents` +
		` (project_id, id, user_id, client_id, resource, scopes, declined_scopes, client_digest, session_id, created_at, updated_at, expires_at)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10, $11)` +
		` ON CONFLICT (project_id, user_id, client_id, resource) DO UPDATE SET` +
		` scopes = EXCLUDED.scopes, declined_scopes = EXCLUDED.declined_scopes, client_digest = EXCLUDED.client_digest, session_id = EXCLUDED.session_id,` +
		` updated_at = EXCLUDED.updated_at, expires_at = EXCLUDED.expires_at` +
		` RETURNING id, created_at, updated_at`
	listUserConsentsStmt = `SELECT ` + consentColumns + ` FROM zitadel_nextgen.consents` +
		` WHERE project_id = $1 AND user_id = $2 ORDER BY updated_at DESC, id`
	// revokeConsentStmt deletes the consent, its client's refresh grants for
	// the person, and the authorization requests holding a code the client
	// has not redeemed yet, which would otherwise buy a token after the
	// revoke, in one statement: a data-modifying CTE runs whether or not the
	// query reads it.
	revokeConsentStmt = `WITH revoked AS (` +
		`DELETE FROM zitadel_nextgen.consents WHERE project_id = $1 AND user_id = $2 AND id = $3 RETURNING ` + consentColumns +
		`), ended AS (` +
		`DELETE FROM zitadel_nextgen.refresh_grants AS g USING revoked AS r` +
		` WHERE g.project_id = r.project_id AND g.user_id = r.user_id AND g.client_id = r.client_id` +
		`), unredeemed AS (` +
		`DELETE FROM zitadel_nextgen.auth_requests AS a USING revoked AS r` +
		` WHERE a.project_id = r.project_id AND a.user_id = r.user_id AND a.client_id = r.client_id AND a.code_hash IS NOT NULL` +
		`) SELECT ` + consentColumns + ` FROM revoked`
)

type consentStatements struct{ statement }

func newConsentStatements(client queryExecutor) consentStatements {
	return consentStatements{statement: statement{client: client}}
}

// GetConsent implements [service.ConsentStatements].
func (s consentStatements) GetConsent(ctx context.Context, projectID, userID, clientID, resource string) (*domain.Consent, error) {
	rows, err := s.client.Query(ctx, getConsentStmt, projectID, userID, clientID, resource)
	if err != nil {
		return nil, wrapError(err)
	}
	consent, err := pgx.CollectExactlyOneRow(rows, scanConsent)
	if err != nil {
		return nil, wrapError(err)
	}
	return consent, nil
}

// PutConsent implements [service.ConsentStatements].
func (s consentStatements) PutConsent(ctx context.Context, consent *domain.Consent) error {
	if err := ensureManagedID(&consent.ID, domain.PrefixConsent); err != nil {
		return err
	}
	if err := s.client.QueryRow(ctx, putConsentStmt,
		consent.ProjectID,
		consent.ID,
		consent.UserID,
		consent.ClientID,
		consent.Resource,
		consentScopesArg(consent.Scopes),
		consentScopesArg(consent.Declined),
		consent.ClientDigest,
		consent.SessionID,
		consent.UpdatedAt,
		consent.ExpiresAt,
	).Scan(&consent.ID, &consent.CreatedAt, &consent.UpdatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// ListUserConsents implements [service.ConsentStatements].
func (s consentStatements) ListUserConsents(ctx context.Context, projectID, userID string) ([]*domain.Consent, error) {
	rows, err := s.client.Query(ctx, listUserConsentsStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	consents, err := pgx.CollectRows(rows, scanConsent)
	if err != nil {
		return nil, wrapError(err)
	}
	return consents, nil
}

// RevokeConsent implements [service.ConsentStatements].
func (s consentStatements) RevokeConsent(ctx context.Context, projectID, userID, id string) (*domain.Consent, error) {
	rows, err := s.client.Query(ctx, revokeConsentStmt, projectID, userID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	consent, err := pgx.CollectExactlyOneRow(rows, scanConsent)
	if err != nil {
		return nil, wrapError(err)
	}
	return consent, nil
}

// consentScopesArg is the scopes column's value: never NULL.
func consentScopesArg(scopes []string) []string {
	if scopes == nil {
		return []string{}
	}
	return scopes
}

func scanConsent(row pgx.CollectableRow) (*domain.Consent, error) {
	var consent domain.Consent
	if err := row.Scan(
		&consent.ProjectID,
		&consent.ID,
		&consent.UserID,
		&consent.ClientID,
		&consent.Resource,
		&consent.Scopes,
		&consent.Declined,
		&consent.ClientDigest,
		&consent.SessionID,
		&consent.CreatedAt,
		&consent.UpdatedAt,
		&consent.ExpiresAt,
	); err != nil {
		return nil, err
	}
	return &consent, nil
}

var _ service.ConsentStatements = (*consentStatements)(nil)
