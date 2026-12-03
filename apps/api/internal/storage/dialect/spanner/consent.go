package spanner

import (
	"context"
	"errors"
	"strings"
	"time"

	"cloud.google.com/go/spanner"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

var consentColumns = []string{
	"project_id", "id", "user_id", "client_id", "resource", "scopes", "declined_scopes",
	"client_digest", "session_id", "created_at", "updated_at", "expires_at",
}

var (
	getConsentStmt = `SELECT ` + strings.Join(consentColumns, ", ") +
		` FROM consents@{FORCE_INDEX=uq_consents_user_client_resource}` +
		` WHERE project_id = @p1 AND user_id = @p2 AND client_id = @p3 AND resource = @p4`
	insertConsentStmt = `INSERT INTO consents` +
		` (project_id, id, user_id, client_id, resource, scopes, declined_scopes, client_digest, session_id, created_at, updated_at, expires_at)` +
		` VALUES (@p1, @p2, @p3, @p4, @p5, @p6, @p7, @p8, @p9, @p10, @p10, @p11)`
	updateConsentStmt = `UPDATE consents SET scopes = @p3, declined_scopes = @p4, client_digest = @p5, session_id = @p6, updated_at = @p7, expires_at = @p8` +
		` WHERE project_id = @p1 AND id = @p2`
	listUserConsentsStmt = `SELECT ` + strings.Join(consentColumns, ", ") +
		` FROM consents WHERE project_id = @p1 AND user_id = @p2 ORDER BY updated_at DESC, id`
	revokeConsentStmt = `DELETE FROM consents WHERE project_id = @p1 AND user_id = @p2 AND id = @p3` +
		` THEN RETURN ` + strings.Join(consentColumns, ", ")
	deleteRefreshGrantsByClientStmt = `DELETE FROM refresh_grants WHERE project_id = @p1 AND user_id = @p2 AND client_id = @p3`
	// A code the client has not redeemed would buy a token after the revoke.
	deleteUnredeemedCodesByClientStmt = `DELETE FROM auth_requests WHERE project_id = @p1 AND user_id = @p2 AND client_id = @p3 AND code_hash IS NOT NULL`
	// Ending every grant of a person reaches past their consents, to the
	// clients that never asked for one.
	deleteUserConsentsStmt        = `DELETE FROM consents WHERE project_id = @p1 AND user_id = @p2`
	deleteUserRefreshGrantsStmt   = `DELETE FROM refresh_grants WHERE project_id = @p1 AND user_id = @p2`
	deleteUserUnredeemedCodesStmt = `DELETE FROM auth_requests WHERE project_id = @p1 AND user_id = @p2 AND code_hash IS NOT NULL`
)

type consentStatements struct{ statement }

func newConsentStatements(db queryExecutor) consentStatements {
	return consentStatements{statement: statement{db: db}}
}

// GetConsent implements [service.ConsentStatements].
func (s consentStatements) GetConsent(ctx context.Context, projectID, userID, clientID, resource string) (*domain.Consent, error) {
	return getConsent(ctx, s.db, projectID, userID, clientID, resource)
}

func getConsent(ctx context.Context, db queryExecutor, projectID, userID, clientID, resource string) (*domain.Consent, error) {
	var consent *domain.Consent
	if err := db.Query(ctx, buildStatement(getConsentStmt, projectID, userID, clientID, resource).statement(), func(iter *spanner.RowIterator) error {
		var err error
		consent, err = collectOneRow(iter, scanConsent)
		return err
	}); err != nil {
		return nil, err
	}
	return consent, nil
}

// PutConsent implements [service.ConsentStatements]. Spanner upserts by
// primary key only, so it reads the consent there is and inserts or updates
// in one transaction.
func (s consentStatements) PutConsent(ctx context.Context, consent *domain.Consent) error {
	scopes, declined := nonNilScopes(consent.Scopes), nonNilScopes(consent.Declined)
	var id string
	var createdAt time.Time
	err := withTransaction(ctx, s.db, func(ctx context.Context, tx queryExecutor) error {
		existing, err := getConsent(ctx, tx, consent.ProjectID, consent.UserID, consent.ClientID, consent.Resource)
		if err == nil {
			id, createdAt = existing.ID, existing.CreatedAt
			_, err = tx.Update(ctx, buildStatement(updateConsentStmt,
				consent.ProjectID, id, scopes, declined, consent.ClientDigest, consent.SessionID, consent.UpdatedAt, consent.ExpiresAt,
			).statement())
			return err
		}
		if _, noRow := errors.AsType[*database.NoRowFoundError](err); !noRow {
			return err
		}
		// A replay mints again: the closure depends on nothing it changed.
		id = consent.ID
		if err := ensureManagedID(&id, domain.PrefixConsent); err != nil {
			return err
		}
		createdAt = consent.UpdatedAt
		_, err = tx.Update(ctx, buildStatement(insertConsentStmt,
			consent.ProjectID, id, consent.UserID, consent.ClientID, consent.Resource,
			scopes, declined, consent.ClientDigest, consent.SessionID, consent.UpdatedAt, consent.ExpiresAt,
		).statement())
		return err
	})
	if err != nil {
		return err
	}
	consent.ID, consent.CreatedAt, consent.UpdatedAt = id, createdAt.UTC(), consent.UpdatedAt.UTC()
	return nil
}

// ListUserConsents implements [service.ConsentStatements].
func (s consentStatements) ListUserConsents(ctx context.Context, projectID, userID string) ([]*domain.Consent, error) {
	var consents []*domain.Consent
	if err := s.db.Query(ctx, buildStatement(listUserConsentsStmt, projectID, userID).statement(), func(iter *spanner.RowIterator) error {
		var err error
		consents, err = collectRows(iter, scanConsent)
		return err
	}); err != nil {
		return nil, err
	}
	return consents, nil
}

// RevokeConsent implements [service.ConsentStatements].
func (s consentStatements) RevokeConsent(ctx context.Context, projectID, userID, id string) (*domain.Consent, error) {
	var revoked *domain.Consent
	err := withTransaction(ctx, s.db, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.Write(ctx, buildStatement(revokeConsentStmt, projectID, userID, id).statement(), func(iter *spanner.RowIterator) error {
			var err error
			revoked, err = collectOneRow(iter, scanConsent)
			return err
		}); err != nil {
			return err
		}
		if _, err := tx.Update(ctx, buildStatement(deleteRefreshGrantsByClientStmt, projectID, userID, revoked.ClientID).statement()); err != nil {
			return err
		}
		_, err := tx.Update(ctx, buildStatement(deleteUnredeemedCodesByClientStmt, projectID, userID, revoked.ClientID).statement())
		return err
	})
	if err != nil {
		return nil, err
	}
	return revoked, nil
}

// EndUserGrants implements [service.ConsentStatements].
func (s consentStatements) EndUserGrants(ctx context.Context, projectID, userID string) (grants int64, err error) {
	err = withTransaction(ctx, s.db, func(ctx context.Context, tx queryExecutor) error {
		for _, stmt := range []string{deleteUserConsentsStmt, deleteUserUnredeemedCodesStmt} {
			if _, err := tx.Update(ctx, buildStatement(stmt, projectID, userID).statement()); err != nil {
				return err
			}
		}
		var err error
		grants, err = tx.Update(ctx, buildStatement(deleteUserRefreshGrantsStmt, projectID, userID).statement())
		return err
	})
	return grants, err
}

// nonNilScopes is a scopes column's value: never NULL.
func nonNilScopes(scopes []string) []string {
	if scopes == nil {
		return []string{}
	}
	return scopes
}

func scanConsent(row *spanner.Row) (*domain.Consent, error) {
	var consent domain.Consent
	if err := row.Columns(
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
	consent.Scopes, consent.Declined = nonNilScopes(consent.Scopes), nonNilScopes(consent.Declined)
	consent.CreatedAt = consent.CreatedAt.UTC()
	consent.UpdatedAt = consent.UpdatedAt.UTC()
	consent.ExpiresAt = consent.ExpiresAt.UTC()
	return &consent, nil
}

var _ service.ConsentStatements = (*consentStatements)(nil)
