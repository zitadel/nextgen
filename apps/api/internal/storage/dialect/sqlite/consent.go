package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	consentColumns = `project_id, id, user_id, client_id, resource, scopes, declined_scopes, client_digest, session_id, created_at, updated_at, expires_at`
	getConsentStmt = `SELECT ` + consentColumns + ` FROM consents` +
		` WHERE project_id = ? AND user_id = ? AND client_id = ? AND resource = ?`
	// putConsentStmt keeps the id and created_at of the consent there is.
	putConsentStmt = `INSERT INTO consents` +
		` (project_id, id, user_id, client_id, resource, scopes, declined_scopes, client_digest, session_id, created_at, updated_at, expires_at)` +
		` VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?10, ?11)` +
		` ON CONFLICT (project_id, user_id, client_id, resource) DO UPDATE SET` +
		` scopes = excluded.scopes, declined_scopes = excluded.declined_scopes, client_digest = excluded.client_digest, session_id = excluded.session_id,` +
		` updated_at = excluded.updated_at, expires_at = excluded.expires_at` +
		` RETURNING id, created_at`
	listUserConsentsStmt = `SELECT ` + consentColumns + ` FROM consents` +
		` WHERE project_id = ? AND user_id = ? ORDER BY updated_at DESC, id`
	// listStoredClientsStmt reads the clients by the unique (project_id, client_id)
	// index, then the newest revision of each one's application.
	listStoredClientsStmt = `SELECT c.client_id, c.slug, r.document` +
		` FROM application_clients AS c` +
		` JOIN application_revisions AS r ON r.project_id = c.project_id AND r.application_id = c.application_id` +
		` WHERE c.project_id = ? AND c.client_id IN (SELECT value FROM json_each(?)) AND ` + newestApplicationRevision
	revokeConsentStmt = `DELETE FROM consents WHERE project_id = ? AND user_id = ? AND id = ? RETURNING ` + consentColumns
	// The client's refresh grants for the person end with the consent.
	deleteRefreshGrantsByClientStmt = `DELETE FROM refresh_grants WHERE project_id = ? AND user_id = ? AND client_id = ?`
	// A code the client has not redeemed would buy a token after the revoke.
	deleteUnredeemedCodesByClientStmt = `DELETE FROM auth_requests WHERE project_id = ? AND user_id = ? AND client_id = ? AND code_hash IS NOT NULL`
	// Ending every grant of a person reaches past their consents, to the
	// clients that never asked for one.
	deleteUserConsentsStmt        = `DELETE FROM consents WHERE project_id = ? AND user_id = ?`
	deleteUserRefreshGrantsStmt   = `DELETE FROM refresh_grants WHERE project_id = ? AND user_id = ?`
	deleteUserUnredeemedCodesStmt = `DELETE FROM auth_requests WHERE project_id = ? AND user_id = ? AND code_hash IS NOT NULL`
)

type consentStatements struct{ statement }

func newConsentStatements(client queryExecutor) consentStatements {
	return consentStatements{client: client}
}

// GetConsent implements [service.ConsentStatements].
func (s consentStatements) GetConsent(ctx context.Context, projectID, userID, clientID, resource string) (*domain.Consent, error) {
	rows, err := s.client.Query(ctx, getConsentStmt, projectID, userID, clientID, resource)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	consent, err := collectExactlyOneRow(rows, scanConsent)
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
	scopes, err := encodeJSON(consentScopes(consent.Scopes))
	if err != nil {
		return wrapError(err)
	}
	declined, err := encodeJSON(consentScopes(consent.Declined))
	if err != nil {
		return wrapError(err)
	}
	var createdNano int64
	if err := s.client.QueryRow(ctx, putConsentStmt,
		consent.ProjectID,
		consent.ID,
		consent.UserID,
		consent.ClientID,
		consent.Resource,
		scopes,
		declined,
		consent.ClientDigest,
		consent.SessionID,
		consent.UpdatedAt.UnixNano(),
		consent.ExpiresAt.UnixNano(),
	).Scan(&consent.ID, &createdNano); err != nil {
		return wrapError(err)
	}
	consent.CreatedAt = timeFromUnixNano(createdNano)
	consent.UpdatedAt = timeFromUnixNano(consent.UpdatedAt.UnixNano())
	return nil
}

// ListUserConsents implements [service.ConsentStatements].
func (s consentStatements) ListUserConsents(ctx context.Context, projectID, userID string) ([]*domain.Consent, error) {
	rows, err := s.client.Query(ctx, listUserConsentsStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	consents, err := collectRows(rows, scanConsent)
	if err != nil {
		return nil, wrapError(err)
	}
	return consents, nil
}

// ListStoredClients implements [service.ConsentStatements].
func (s consentStatements) ListStoredClients(ctx context.Context, projectID string, clientIDs []string) ([]*domain.StoredClient, error) {
	ids, err := json.Marshal(clientIDs)
	if err != nil {
		return nil, fmt.Errorf("encode client IDs: %w", err)
	}
	rows, err := s.client.Query(ctx, listStoredClientsStmt, projectID, string(ids))
	if err != nil {
		return nil, wrapError(err)
	}
	clients, err := collectRows(rows, scanStoredClient)
	if err != nil {
		return nil, wrapError(err)
	}
	return clients, nil
}

func scanStoredClient(rows *sql.Rows) (*domain.StoredClient, error) {
	var client domain.StoredClient
	if err := rows.Scan(&client.ClientID, &client.Slug, &client.Document); err != nil {
		return nil, err
	}
	return &client, nil
}

// RevokeConsent implements [service.ConsentStatements].
func (s consentStatements) RevokeConsent(ctx context.Context, projectID, userID, id string) (*domain.Consent, error) {
	var revoked *domain.Consent
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		rows, err := tx.Query(ctx, revokeConsentStmt, projectID, userID, id)
		if err != nil {
			return wrapError(err)
		}
		revoked, err = collectExactlyOneRow(rows, scanConsent)
		rows.Close()
		if err != nil {
			return wrapError(err)
		}
		_, err = endClientGrants(ctx, tx, projectID, userID, revoked.ClientID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return revoked, nil
}

// EndClientGrants implements [service.ConsentStatements].
func (s consentStatements) EndClientGrants(ctx context.Context, projectID, userID, clientID string) (grants int64, err error) {
	err = withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		grants, err = endClientGrants(ctx, tx, projectID, userID, clientID)
		return err
	})
	return grants, err
}

func endClientGrants(ctx context.Context, tx queryExecutor, projectID, userID, clientID string) (int64, error) {
	if _, err := tx.Exec(ctx, deleteUnredeemedCodesByClientStmt, projectID, userID, clientID); err != nil {
		return 0, wrapError(err)
	}
	res, err := tx.Exec(ctx, deleteRefreshGrantsByClientStmt, projectID, userID, clientID)
	if err != nil {
		return 0, wrapError(err)
	}
	grants, err := res.RowsAffected()
	return grants, wrapError(err)
}

// EndUserGrants implements [service.ConsentStatements].
func (s consentStatements) EndUserGrants(ctx context.Context, projectID, userID string) (grants int64, err error) {
	err = withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		for _, stmt := range []string{deleteUserConsentsStmt, deleteUserUnredeemedCodesStmt} {
			if _, err := tx.Exec(ctx, stmt, projectID, userID); err != nil {
				return wrapError(err)
			}
		}
		res, err := tx.Exec(ctx, deleteUserRefreshGrantsStmt, projectID, userID)
		if err != nil {
			return wrapError(err)
		}
		grants, err = res.RowsAffected()
		return wrapError(err)
	})
	return grants, err
}

// consentScopes is the scopes column's value: a JSON array, never null.
func consentScopes(scopes []string) []string {
	if scopes == nil {
		return []string{}
	}
	return scopes
}

func scanConsent(rows *sql.Rows) (*domain.Consent, error) {
	var (
		consent                              domain.Consent
		scopes, declined                     string
		createdNano, updatedNano, expireNano int64
	)
	if err := rows.Scan(
		&consent.ProjectID,
		&consent.ID,
		&consent.UserID,
		&consent.ClientID,
		&consent.Resource,
		&scopes,
		&declined,
		&consent.ClientDigest,
		&consent.SessionID,
		&createdNano,
		&updatedNano,
		&expireNano,
	); err != nil {
		return nil, err
	}
	var err error
	if consent.Scopes, err = decodeJSONStrings(scopes); err != nil {
		return nil, fmt.Errorf("decode consent scopes: %w", err)
	}
	if consent.Declined, err = decodeJSONStrings(declined); err != nil {
		return nil, fmt.Errorf("decode consent declined scopes: %w", err)
	}
	consent.CreatedAt = timeFromUnixNano(createdNano)
	consent.UpdatedAt = timeFromUnixNano(updatedNano)
	consent.ExpiresAt = timeFromUnixNano(expireNano)
	return &consent, nil
}

var _ service.ConsentStatements = (*consentStatements)(nil)
