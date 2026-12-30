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
	// listStoredClientsStmt reads the clients by the unique (project_id, client_id)
	// index, then the newest revision of each one's application.
	listStoredClientsStmt = `SELECT c.client_id, c.slug, r.document` +
		` FROM zitadel_nextgen.application_clients AS c` +
		` JOIN zitadel_nextgen.application_revisions AS r ON r.project_id = c.project_id AND r.application_id = c.application_id` +
		` WHERE c.project_id = $1 AND c.client_id = ANY($2) AND ` + newestApplicationRevision
	revokeConsentStmt = `DELETE FROM zitadel_nextgen.consents WHERE project_id = $1 AND user_id = $2 AND id = $3 RETURNING ` + consentColumns
	// A code the client has not redeemed would buy a token after the revoke.
	deleteUnredeemedCodesByClientStmt = `DELETE FROM zitadel_nextgen.auth_requests` +
		` WHERE project_id = $1 AND user_id = $2 AND client_id = $3 AND code_hash IS NOT NULL`
	// The client's refresh grants for the person end with the consent.
	deleteRefreshGrantsByClientStmt = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND user_id = $2 AND client_id = $3`
	// Ending every grant of a person reaches past their consents, to the
	// clients that never asked for one. The codes go before the grants, as
	// in RevokeConsent: a redemption in flight holds its code, so the
	// delete waits for it and then ends the grant it made.
	deleteUserConsentsStmt        = `DELETE FROM zitadel_nextgen.consents WHERE project_id = $1 AND user_id = $2`
	deleteUserRefreshGrantsStmt   = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND user_id = $2`
	deleteUserUnredeemedCodesStmt = `DELETE FROM zitadel_nextgen.auth_requests WHERE project_id = $1 AND user_id = $2 AND code_hash IS NOT NULL`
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

// ListStoredClients implements [service.ConsentStatements].
func (s consentStatements) ListStoredClients(ctx context.Context, projectID string, clientIDs []string) ([]*domain.StoredClient, error) {
	rows, err := s.client.Query(ctx, listStoredClientsStmt, projectID, clientIDs)
	if err != nil {
		return nil, wrapError(err)
	}
	clients, err := pgx.CollectRows(rows, scanStoredClient)
	if err != nil {
		return nil, wrapError(err)
	}
	return clients, nil
}

func scanStoredClient(row pgx.CollectableRow) (*domain.StoredClient, error) {
	var client domain.StoredClient
	if err := row.Scan(&client.ClientID, &client.Slug, &client.Document); err != nil {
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
		revoked, err = pgx.CollectExactlyOneRow(rows, scanConsent)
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

// endClientGrants ends the client's codes before its grants, each in its own
// statement: a redemption that has taken a code but not yet committed its
// grant holds that code's row, so the code delete waits for it, and the
// grant delete after it reads afresh and ends the grant the redemption made.
// One statement reads with one snapshot, taken before the wait, and would
// leave that grant behind.
func endClientGrants(ctx context.Context, tx queryExecutor, projectID, userID, clientID string) (int64, error) {
	if _, err := tx.Exec(ctx, deleteUnredeemedCodesByClientStmt, projectID, userID, clientID); err != nil {
		return 0, wrapError(err)
	}
	tag, err := tx.Exec(ctx, deleteRefreshGrantsByClientStmt, projectID, userID, clientID)
	if err != nil {
		return 0, wrapError(err)
	}
	return tag.RowsAffected(), nil
}

// EndUserGrants implements [service.ConsentStatements].
func (s consentStatements) EndUserGrants(ctx context.Context, projectID, userID string) (grants int64, err error) {
	err = withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		for _, stmt := range []string{deleteUserConsentsStmt, deleteUserUnredeemedCodesStmt} {
			if _, err := tx.Exec(ctx, stmt, projectID, userID); err != nil {
				return wrapError(err)
			}
		}
		tag, err := tx.Exec(ctx, deleteUserRefreshGrantsStmt, projectID, userID)
		if err != nil {
			return wrapError(err)
		}
		grants = tag.RowsAffected()
		return nil
	})
	return grants, err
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
