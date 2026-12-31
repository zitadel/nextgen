package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/idpconnection"
)

const (
	createIDPConnectionStmt = `INSERT INTO idp_connections ` +
		`(project_id, id, slug, created_at) VALUES (?, ?, ?, ?)`

	// Also the whole of a revise, where the foreign key on
	// (project_id, connection_id) reports an unknown connection.
	createIDPConnectionRevisionStmt = `INSERT INTO idp_connection_revisions ` +
		`(project_id, id, connection_id, document, created_at) VALUES (?, ?, ?, ?, ?)`

	// No FOR UPDATE: the dialect begins every transaction with
	// _txlock=immediate (BEGIN IMMEDIATE) on a single connection, so the
	// database write lock is already held from BEGIN and a second revise waits
	// for the first to commit. The select only reports an unknown connection.
	lockIDPConnectionStmt = `SELECT id FROM idp_connections WHERE project_id = ? AND id = ?`
	// SQLite holds the write lock from BEGIN IMMEDIATE: a read is enough.
	shareIDPConnectionStmt = lockIDPConnectionStmt

	// One row per revision, carrying its connection's identity. The last column
	// is the revision's created_at, which reads serve as UpdatedAt.
	idpConnectionQuery = `SELECT c.project_id, c.id, c.slug, r.id, r.document, c.created_at, r.created_at
FROM idp_connections c
JOIN idp_connection_revisions r
  ON r.project_id = c.project_id AND r.connection_id = c.id`

	// listIDPConnectionRevisionsByIDStmt reads pinned revisions by their
	// primary key, the ids as a JSON array. No newest-revision conjunct: a
	// pinned read must reach a superseded row.
	listIDPConnectionRevisionsByIDStmt = idpConnectionQuery + ` WHERE r.project_id = ? AND r.id IN (SELECT value FROM json_each(?))`

	// Nothing stores which revision is newest (ADR 063 §7), so a row is newest
	// when no sibling of the same connection has a greater created_at. The
	// unique index on (project_id, connection_id, created_at) makes that a
	// total order, so no tiebreak is needed here.
	newestIDPRevision = `NOT EXISTS (SELECT 1 FROM idp_connection_revisions AS newer` +
		` WHERE newer.project_id = r.project_id` +
		` AND newer.connection_id = r.connection_id` +
		` AND newer.created_at > r.created_at)`
)

type idpConnectionStatements struct{ statement }

func newIDPConnectionStatements(client queryExecutor) idpConnectionStatements {
	return idpConnectionStatements{client: client}
}

// CreateIDPConnection implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) CreateIDPConnection(ctx context.Context, entity *domain.IDPConnection) error {
	if err := ensureManagedID(&entity.ID, domain.PrefixIDPConnection); err != nil {
		return err
	}
	if err := ensureManagedID(&entity.RevisionID, domain.PrefixIDPConnectionRevision); err != nil {
		return err
	}
	// One stamp for both rows, so a connection nobody revised reports
	// CreatedAt == UpdatedAt.
	now := nowUnixNano()
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, createIDPConnectionStmt,
			entity.ProjectID,
			entity.ID,
			entity.Slug,
			now,
		); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, createIDPConnectionRevisionStmt,
			entity.ProjectID,
			entity.RevisionID,
			entity.ID,
			string(entity.Document),
			now,
		); err != nil {
			return wrapError(err)
		}
		entity.CreatedAt, entity.UpdatedAt = timeFromUnixNano(now), timeFromUnixNano(now)
		rsi := newResourceScopeStatements(tx)
		if err := rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindIDPConnection, entity.ProjectID, entity.ID)); err != nil {
			return err
		}
		return writeSearchEntry(ctx, tx, domain.IDPConnectionSearchEntry(entity))
	})
}

// ReviseIDPConnection implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) ReviseIDPConnection(ctx context.Context, entity *domain.IDPConnection) error {
	// A new id every time, not ensureManagedID: the entity usually arrives from
	// a get, and keeping its revision id would rewrite that revision.
	revisionID, err := managedIDs.New(string(domain.PrefixIDPConnectionRevision))
	if err != nil {
		return err
	}
	// The connection row is not read here, so CreatedAt stays as the caller
	// had it. Stamped at the insert, inside a transaction BEGIN IMMEDIATE
	// already serialized, so revision order follows transaction order.
	now := nowUnixNano()
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, createIDPConnectionRevisionStmt,
			entity.ProjectID,
			revisionID,
			entity.ID,
			string(entity.Document),
			now,
		); err != nil {
			return idpconnection.ReviseNotFound(wrapError(err))
		}
		entity.RevisionID = revisionID
		entity.UpdatedAt = timeFromUnixNano(now)
		// The revision's display name is what search shows from now on.
		return writeSearchEntry(ctx, tx, domain.IDPConnectionSearchEntry(entity))
	})
}

// LockIDPConnection implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) LockIDPConnection(ctx context.Context, projectID, id string) error {
	var locked string
	return wrapError(s.client.QueryRow(ctx, lockIDPConnectionStmt, projectID, id).Scan(&locked))
}

// ShareIDPConnection implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) ShareIDPConnection(ctx context.Context, projectID, id string) error {
	var locked string
	return wrapError(s.client.QueryRow(ctx, shareIDPConnectionStmt, projectID, id).Scan(&locked))
}

// GetIDPConnection implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) GetIDPConnection(ctx context.Context, filter database.Filter[domain.IDPConnectionField]) (*domain.IDPConnection, error) {
	return s.getOne(ctx, filter, newestIDPRevision)
}

func (s idpConnectionStatements) getOne(ctx context.Context, filter database.Filter[domain.IDPConnectionField], conjuncts ...string) (*domain.IDPConnection, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, idpConnectionQuery, &database.ListOptions[domain.IDPConnectionField]{
		Filter: filter,
	}, idpconnection.Schema, conjuncts...); err != nil {
		return nil, err
	}
	rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	defer rows.Close()
	entity, err := collectExactlyOneRow(rows, scanIDPConnection)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	return entity, nil
}

// GetIDPConnectionRevision implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) GetIDPConnectionRevision(ctx context.Context, projectID, revisionID string) (*domain.IDPConnection, error) {
	// No newest-revision conjunct: a pinned read must reach a superseded row.
	return s.getOne(ctx, database.And(
		database.Equal(database.Col(domain.IDPConnectionFieldProjectID), projectID),
		database.Equal(database.Col(domain.IDPConnectionFieldRevisionID), revisionID),
	))
}

// ListIDPConnectionRevisionsByID implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) ListIDPConnectionRevisionsByID(ctx context.Context, projectID string, revisionIDs []string) ([]*domain.IDPConnection, error) {
	ids, err := json.Marshal(revisionIDs)
	if err != nil {
		return nil, fmt.Errorf("encode revision IDs: %w", err)
	}
	rows, err := s.client.Query(ctx, listIDPConnectionRevisionsByIDStmt, projectID, string(ids))
	if err != nil {
		return nil, wrapError(err)
	}
	connections, err := collectRows(rows, scanIDPConnection)
	if err != nil {
		return nil, wrapError(err)
	}
	return connections, nil
}

// ListIDPConnections implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) ListIDPConnections(ctx context.Context, filter *database.ListOptions[domain.IDPConnectionField]) (*database.ListResult[*domain.IDPConnection], error) {
	return s.list(ctx, idpconnection.EnsureListOptions(filter), newestIDPRevision)
}

// ListIDPConnectionRevisions implements [service.IDPConnectionStatements].
func (s idpConnectionStatements) ListIDPConnectionRevisions(ctx context.Context, projectID, connectionID string, page database.Page[domain.IDPConnectionField]) (*database.ListResult[*domain.IDPConnection], error) {
	return s.list(ctx, idpconnection.RevisionsListOptions(projectID, connectionID, page))
}

func (s idpConnectionStatements) list(ctx context.Context, opts *database.ListOptions[domain.IDPConnectionField], conjuncts ...string) (*database.ListResult[*domain.IDPConnection], error) {
	items, nextCursor, err := pagination.Page(opts.Pagination, idpconnection.Schema, func(limit uint32) ([]*domain.IDPConnection, error) {
		opts := opts.WithLimit(limit)
		var compiler statementCompiler
		// compileList gets the alias `c`, not the table name: authz guards the
		// connection row, on the revision list too.
		if err := compileList(ctx, &compiler, idpConnectionQuery, opts, idpconnection.Schema, "c", "id", conjuncts...); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(errreport.WithOrigin(err, 1))
		}
		defer rows.Close()
		items, err := collectRows(rows, scanIDPConnection)
		if err != nil {
			return nil, wrapError(errreport.WithOrigin(err, 1))
		}

		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.IDPConnection]{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

func scanIDPConnection(rows *sql.Rows) (*domain.IDPConnection, error) {
	var (
		entity                   domain.IDPConnection
		document                 string
		createdNano, updatedNano int64
	)
	if err := rows.Scan(
		&entity.ProjectID,
		&entity.ID,
		&entity.Slug,
		&entity.RevisionID,
		&document,
		&createdNano,
		&updatedNano,
	); err != nil {
		return nil, err
	}
	entity.Document = []byte(document)
	entity.CreatedAt, entity.UpdatedAt = timeFromUnixNano(createdNano), timeFromUnixNano(updatedNano)
	return &entity, nil
}

var _ service.IDPConnectionStatements = (*idpConnectionStatements)(nil)
