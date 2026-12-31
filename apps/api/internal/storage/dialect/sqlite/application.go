package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/application"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/idpconnection"
)

const (
	createApplicationStmt = `INSERT INTO applications ` +
		`(project_id, id, slug, declared, created_at) VALUES (?, ?, ?, ?, ?)`

	createApplicationRevisionStmt = `INSERT INTO application_revisions ` +
		`(project_id, id, application_id, document, created_at) VALUES (?, ?, ?, ?, ?)`

	createApplicationClientStmt = `INSERT INTO application_clients ` +
		`(project_id, id, application_id, slug, client_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`

	// No FOR UPDATE; see lockIDPConnectionStmt.
	lockApplicationStmt = `SELECT id FROM applications WHERE project_id = ? AND id = ?`

	applicationQuery = `SELECT a.project_id, a.id, a.slug, a.declared, r.id, r.document, a.created_at, r.created_at
FROM applications a
JOIN application_revisions r
  ON r.project_id = a.project_id AND r.application_id = a.id`

	// See newestIDPRevision.
	newestApplicationRevision = `NOT EXISTS (SELECT 1 FROM application_revisions AS newer` +
		` WHERE newer.project_id = r.project_id` +
		` AND newer.application_id = r.application_id` +
		` AND newer.created_at > r.created_at)`

	// listApplicationRevisionsByIDStmt reads pinned revisions by their primary
	// key, the ids as a JSON array. No newest-revision conjunct: a pinned read
	// must reach a superseded row.
	listApplicationRevisionsByIDStmt = applicationQuery + ` WHERE r.project_id = ? AND r.id IN (SELECT value FROM json_each(?))`

	applicationClientColumns = `SELECT project_id, application_id, id, slug, client_id, created_at` +
		` FROM application_clients`

	listApplicationClientsStmt = applicationClientColumns +
		` WHERE project_id = ? AND application_id = ? ORDER BY slug`

	getApplicationClientByClientIDStmt = applicationClientColumns +
		` WHERE project_id = ? AND client_id = ?`

	createApplicationClientSecretStmt = `INSERT INTO application_client_secrets ` +
		`(project_id, id, application_client_id, secret_hash, created_at) VALUES (?, ?, ?, ?, ?)`

	listApplicationClientSecretsStmt = `SELECT project_id, id, application_client_id, secret_hash, created_at` +
		` FROM application_client_secrets` +
		` WHERE project_id = ? AND application_client_id = ? ORDER BY created_at, id`

	deleteApplicationClientSecretsStmt = `DELETE FROM application_client_secrets WHERE project_id = ? AND application_client_id = ?`

	applicationIdempotencyKeyColumns    = `project_id, key_hash, request_hash, application_id, created, client_ids, created_at, expires_at`
	getApplicationIdempotencyKeyStmt    = `SELECT ` + applicationIdempotencyKeyColumns + ` FROM application_idempotency_keys WHERE project_id = ? AND key_hash = ? AND expires_at > ?`
	deleteApplicationIdempotencyKeyStmt = `DELETE FROM application_idempotency_keys WHERE project_id = ? AND key_hash = ? AND expires_at <= ?`
	createApplicationIdempotencyKeyStmt = `INSERT INTO application_idempotency_keys (` + applicationIdempotencyKeyColumns + `)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	getApplicationSecretVariableStmt = `SELECT project_id, name, application_client_id, created_at` +
		` FROM application_secret_variables WHERE project_id = ? AND name = ?`

	createApplicationSecretVariableStmt = `INSERT INTO application_secret_variables ` +
		`(project_id, name, application_client_id, created_at) VALUES (?, ?, ?, ?)`
)

var _ service.ApplicationStatements = (*applicationStatements)(nil)

type applicationStatements struct{ statement }

func newApplicationStatements(client queryExecutor) applicationStatements {
	return applicationStatements{client: client}
}

// CreateApplication implements [service.ApplicationStatements].
func (s applicationStatements) CreateApplication(ctx context.Context, entity *domain.Application, clients []*domain.ApplicationClient) error {
	if err := ensureManagedID(&entity.ID, domain.PrefixApplication); err != nil {
		return err
	}
	if err := ensureManagedID(&entity.RevisionID, domain.PrefixApplicationRevision); err != nil {
		return err
	}
	if err := application.EnsureClientIDs(entity, clients, ensureManagedID); err != nil {
		return err
	}
	document, err := application.FillClientIDs(entity.Document, clients...)
	if err != nil {
		return err
	}
	// One stamp for every row, so an application nobody revised reports
	// CreatedAt == UpdatedAt.
	now := nowUnixNano()
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, createApplicationStmt,
			entity.ProjectID,
			entity.ID,
			entity.Slug,
			entity.IsDeclared,
			now,
		); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, createApplicationRevisionStmt,
			entity.ProjectID,
			entity.RevisionID,
			entity.ID,
			string(document),
			now,
		); err != nil {
			return wrapError(err)
		}
		if err := insertApplicationClients(ctx, tx, clients, now); err != nil {
			return err
		}
		entity.CreatedAt, entity.UpdatedAt = timeFromUnixNano(now), timeFromUnixNano(now)
		entity.Document = document
		rsi := newResourceScopeStatements(tx)
		if err := rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindApplication, entity.ProjectID, entity.ID)); err != nil {
			return err
		}
		return writeSearchEntry(ctx, tx, domain.ApplicationSearchEntry(entity))
	})
}

// ReviseApplication implements [service.ApplicationStatements].
func (s applicationStatements) ReviseApplication(ctx context.Context, entity *domain.Application, clients []*domain.ApplicationClient) error {
	// A new id every time, not ensureManagedID: the entity usually arrives from
	// a get, and keeping its revision id would rewrite that revision.
	revisionID, err := managedIDs.New(string(domain.PrefixApplicationRevision))
	if err != nil {
		return err
	}
	if err := application.EnsureClientIDs(entity, clients, ensureManagedID); err != nil {
		return err
	}
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		// Stamped inside BEGIN IMMEDIATE, so revision order follows transaction
		// order.
		now := nowUnixNano()
		stored, err := newApplicationStatements(tx).ListApplicationClients(ctx, entity.ProjectID, entity.ID)
		if err != nil {
			return err
		}
		document, err := application.FillClientIDs(entity.Document, append(stored, clients...)...)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createApplicationRevisionStmt,
			entity.ProjectID,
			revisionID,
			entity.ID,
			string(document),
			now,
		); err != nil {
			return idpconnection.ReviseNotFound(wrapError(err))
		}
		if err := insertApplicationClients(ctx, tx, clients, now); err != nil {
			return err
		}
		// Set last; see the postgres dialect.
		entity.RevisionID, entity.UpdatedAt, entity.Document = revisionID, timeFromUnixNano(now), document
		// The revision's name is what search shows from now on.
		return writeSearchEntry(ctx, tx, domain.ApplicationSearchEntry(entity))
	})
}

// LockApplication implements [service.ApplicationStatements].
func (s applicationStatements) LockApplication(ctx context.Context, projectID, id string) error {
	var locked string
	return wrapError(s.client.QueryRow(ctx, lockApplicationStmt, projectID, id).Scan(&locked))
}

// GetApplication implements [service.ApplicationStatements].
func (s applicationStatements) GetApplication(ctx context.Context, filter database.Filter[domain.ApplicationField]) (*domain.Application, error) {
	return s.getOne(ctx, filter, newestApplicationRevision)
}

// GetApplicationRevision implements [service.ApplicationStatements].
func (s applicationStatements) GetApplicationRevision(ctx context.Context, projectID, revisionID string) (*domain.Application, error) {
	// No newest-revision conjunct: a pinned read must reach a superseded row.
	return s.getOne(ctx, database.And(
		database.Equal(database.Col(domain.ApplicationFieldProjectID), projectID),
		database.Equal(database.Col(domain.ApplicationFieldRevisionID), revisionID),
	))
}

func (s applicationStatements) getOne(ctx context.Context, filter database.Filter[domain.ApplicationField], conjuncts ...string) (*domain.Application, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, applicationQuery, &database.ListOptions[domain.ApplicationField]{
		Filter: filter,
	}, application.Schema, conjuncts...); err != nil {
		return nil, err
	}
	rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	defer rows.Close()
	entity, err := collectExactlyOneRow(rows, scanApplication)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	return entity, nil
}

// ListApplications implements [service.ApplicationStatements].
func (s applicationStatements) ListApplications(ctx context.Context, opts *database.ListOptions[domain.ApplicationField]) (*database.ListResult[*domain.Application], error) {
	items, nextCursor, err := pagination.Page(opts.Pagination, application.Schema, func(limit uint32) ([]*domain.Application, error) {
		opts := opts.WithLimit(limit)
		var compiler statementCompiler
		// The permission check compares a.id, the application's id. It takes
		// the alias because the query joins applications as `a`.
		if err := compileList(ctx, &compiler, applicationQuery, opts, application.Schema, application.TableAlias, application.IDColumn, newestApplicationRevision); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		items, err := collectRows(rows, scanApplication)
		if err != nil {
			return nil, wrapError(err)
		}
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Application]{Items: items, NextCursor: nextCursor}, nil
}

// ListApplicationRevisionsByID implements [service.ApplicationStatements].
func (s applicationStatements) ListApplicationRevisionsByID(ctx context.Context, projectID string, revisionIDs []string) ([]*domain.Application, error) {
	ids, err := json.Marshal(revisionIDs)
	if err != nil {
		return nil, fmt.Errorf("encode revision IDs: %w", err)
	}
	rows, err := s.client.Query(ctx, listApplicationRevisionsByIDStmt, projectID, string(ids))
	if err != nil {
		return nil, wrapError(err)
	}
	applications, err := collectRows(rows, scanApplication)
	if err != nil {
		return nil, wrapError(err)
	}
	return applications, nil
}

// ListApplicationRevisions implements [service.ApplicationStatements].
func (s applicationStatements) ListApplicationRevisions(ctx context.Context, projectID, applicationID string, limit uint32) ([]*domain.Application, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, applicationQuery, application.RevisionsListOptions(projectID, applicationID, limit), application.Schema); err != nil {
		return nil, err
	}
	rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	revisions, err := collectRows(rows, scanApplication)
	if err != nil {
		return nil, wrapError(err)
	}
	return revisions, nil
}

// ListApplicationClients implements [service.ApplicationStatements].
func (s applicationStatements) ListApplicationClients(ctx context.Context, projectID, applicationID string) ([]*domain.ApplicationClient, error) {
	rows, err := s.client.Query(ctx, listApplicationClientsStmt, projectID, applicationID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	clients, err := collectRows(rows, scanApplicationClient)
	if err != nil {
		return nil, wrapError(err)
	}
	return clients, nil
}

// GetApplicationClientByClientID implements [service.ApplicationStatements].
func (s applicationStatements) GetApplicationClientByClientID(ctx context.Context, projectID, clientID string) (*domain.ApplicationClient, error) {
	rows, err := s.client.Query(ctx, getApplicationClientByClientIDStmt, projectID, clientID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	client, err := collectExactlyOneRow(rows, scanApplicationClient)
	if err != nil {
		return nil, wrapError(err)
	}
	return client, nil
}

// CreateApplicationClientSecret implements [service.ApplicationStatements].
func (s applicationStatements) CreateApplicationClientSecret(ctx context.Context, secret *domain.ApplicationClientSecret) error {
	if err := ensureManagedID(&secret.ID, domain.PrefixApplicationClientSecret); err != nil {
		return err
	}
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createApplicationClientSecretStmt,
		secret.ProjectID,
		secret.ID,
		secret.ApplicationClientID,
		secret.SecretHash,
		now,
	); err != nil {
		return wrapError(err)
	}
	secret.CreatedAt = timeFromUnixNano(now)
	return nil
}

// ListApplicationClientSecrets implements [service.ApplicationStatements].
func (s applicationStatements) ListApplicationClientSecrets(ctx context.Context, projectID, applicationClientID string) ([]*domain.ApplicationClientSecret, error) {
	rows, err := s.client.Query(ctx, listApplicationClientSecretsStmt, projectID, applicationClientID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	secrets, err := collectRows(rows, func(rows *sql.Rows) (*domain.ApplicationClientSecret, error) {
		var (
			secret      domain.ApplicationClientSecret
			createdNano int64
		)
		if err := rows.Scan(&secret.ProjectID, &secret.ID, &secret.ApplicationClientID, &secret.SecretHash, &createdNano); err != nil {
			return nil, err
		}
		secret.CreatedAt = timeFromUnixNano(createdNano)
		return &secret, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return secrets, nil
}

// DeleteApplicationClientSecrets implements [service.ApplicationStatements].
func (s applicationStatements) DeleteApplicationClientSecrets(ctx context.Context, projectID, applicationClientID string) error {
	_, err := s.client.Exec(ctx, deleteApplicationClientSecretsStmt, projectID, applicationClientID)
	return wrapError(err)
}

// GetApplicationIdempotencyKey implements [service.ApplicationStatements].
func (s applicationStatements) GetApplicationIdempotencyKey(ctx context.Context, projectID string, keyHash domain.Hashed, now time.Time) (*domain.ApplicationIdempotencyKey, error) {
	rows, err := s.client.Query(ctx, getApplicationIdempotencyKeyStmt, projectID, keyHash, now.UnixNano())
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	key, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (*domain.ApplicationIdempotencyKey, error) {
		var (
			key                      domain.ApplicationIdempotencyKey
			clientIDs                string
			createdNano, expiresNano int64
		)
		if err := rows.Scan(&key.ProjectID, &key.KeyHash, &key.RequestHash, &key.ApplicationID, &key.Created, &clientIDs, &createdNano, &expiresNano); err != nil {
			return nil, err
		}
		var err error
		if key.ClientIDs, err = decodeJSONStrings(clientIDs); err != nil {
			return nil, fmt.Errorf("decode application idempotency key client ids: %w", err)
		}
		key.CreatedAt, key.ExpiresAt = timeFromUnixNano(createdNano), timeFromUnixNano(expiresNano)
		return &key, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return key, nil
}

// CreateApplicationIdempotencyKey implements [service.ApplicationStatements].
func (s applicationStatements) CreateApplicationIdempotencyKey(ctx context.Context, key *domain.ApplicationIdempotencyKey) error {
	clientIDs, err := encodeJSON(key.ClientIDs)
	if err != nil {
		return wrapError(err)
	}
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, deleteApplicationIdempotencyKeyStmt, key.ProjectID, key.KeyHash, key.CreatedAt.UnixNano()); err != nil {
			return wrapError(err)
		}
		_, err := tx.Exec(ctx, createApplicationIdempotencyKeyStmt,
			key.ProjectID, key.KeyHash, key.RequestHash, key.ApplicationID, key.Created, clientIDs, key.CreatedAt.UnixNano(), key.ExpiresAt.UnixNano())
		return wrapError(err)
	})
}

// GetApplicationSecretVariable implements [service.ApplicationStatements].
func (s applicationStatements) GetApplicationSecretVariable(ctx context.Context, projectID, name string) (*domain.ApplicationSecretVariable, error) {
	rows, err := s.client.Query(ctx, getApplicationSecretVariableStmt, projectID, name)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	variable, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (*domain.ApplicationSecretVariable, error) {
		var (
			variable    domain.ApplicationSecretVariable
			createdNano int64
		)
		if err := rows.Scan(&variable.ProjectID, &variable.Name, &variable.ApplicationClientID, &createdNano); err != nil {
			return nil, err
		}
		variable.CreatedAt = timeFromUnixNano(createdNano)
		return &variable, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return variable, nil
}

// CreateApplicationSecretVariable implements [service.ApplicationStatements].
func (s applicationStatements) CreateApplicationSecretVariable(ctx context.Context, variable *domain.ApplicationSecretVariable) error {
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createApplicationSecretVariableStmt,
		variable.ProjectID,
		variable.Name,
		variable.ApplicationClientID,
		now,
	); err != nil {
		return wrapError(err)
	}
	variable.CreatedAt = timeFromUnixNano(now)
	return nil
}

func insertApplicationClients(ctx context.Context, tx queryExecutor, clients []*domain.ApplicationClient, now int64) error {
	for _, client := range clients {
		if _, err := tx.Exec(ctx, createApplicationClientStmt,
			client.ProjectID,
			client.ID,
			client.ApplicationID,
			client.Slug,
			client.ClientID,
			now,
		); err != nil {
			return wrapError(err)
		}
		client.CreatedAt = timeFromUnixNano(now)
	}
	return nil
}

func scanApplication(rows *sql.Rows) (*domain.Application, error) {
	var (
		entity                   domain.Application
		document                 string
		createdNano, updatedNano int64
	)
	if err := rows.Scan(&entity.ProjectID, &entity.ID, &entity.Slug, &entity.IsDeclared, &entity.RevisionID, &document, &createdNano, &updatedNano); err != nil {
		return nil, err
	}
	entity.Document = []byte(document)
	entity.CreatedAt, entity.UpdatedAt = timeFromUnixNano(createdNano), timeFromUnixNano(updatedNano)
	return &entity, nil
}

func scanApplicationClient(rows *sql.Rows) (*domain.ApplicationClient, error) {
	var (
		client      domain.ApplicationClient
		createdNano int64
	)
	if err := rows.Scan(&client.ProjectID, &client.ApplicationID, &client.ID, &client.Slug, &client.ClientID, &createdNano); err != nil {
		return nil, err
	}
	client.CreatedAt = timeFromUnixNano(createdNano)
	return &client, nil
}
