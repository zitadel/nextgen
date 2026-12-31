package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/idpconnection"
)

const (
	createIDPConnectionStmt = `INSERT INTO zitadel_nextgen.idp_connections ` +
		`(project_id, id, slug) VALUES ($1, $2, $3) RETURNING created_at`

	// The revision's created_at is served as UpdatedAt, so the inserts return
	// it. The first revision takes the column default now(), the connection
	// row's transaction timestamp.
	createIDPConnectionRevisionStmt = `INSERT INTO zitadel_nextgen.idp_connection_revisions ` +
		`(project_id, id, connection_id, document) VALUES ($1, $2, $3, $4) RETURNING created_at`

	// The whole of a revise, where the foreign key on (project_id,
	// connection_id) reports an unknown connection. clock_timestamp() rather
	// than now(): now() is fixed at transaction start, and a revise that began
	// before a concurrent one but took the connection lock after it would
	// stamp a time older than the revision it follows, so the newest-by-
	// created_at rule (ADR 063 section 7) would skip it. Deployments stamp
	// deployed_at the same way for the same reason.
	reviseIDPConnectionStmt = `INSERT INTO zitadel_nextgen.idp_connection_revisions ` +
		`(project_id, id, connection_id, document, created_at) VALUES ($1, $2, $3, $4, clock_timestamp()) RETURNING created_at`

	// FOR UPDATE holds the connection row until the transaction ends: a second
	// revise of the same connection waits here, then reads the first one's
	// revision as newest. A plain SELECT would not wait at READ COMMITTED.
	lockIDPConnectionStmt = `SELECT id FROM zitadel_nextgen.idp_connections` +
		` WHERE project_id = $1 AND id = $2 FOR UPDATE`
	// FOR SHARE conflicts with that FOR UPDATE and not with itself: a
	// revise waits for the grants under way, which do not wait for each
	// other.
	shareIDPConnectionStmt = `SELECT id FROM zitadel_nextgen.idp_connections` +
		` WHERE project_id = $1 AND id = $2 FOR SHARE`

	// One row per revision, carrying its connection's identity. The last column
	// is the revision's created_at, which reads serve as UpdatedAt.
	idpConnectionQuery = `SELECT c.project_id, c.id, c.slug, r.id, r.document, c.created_at, r.created_at
FROM zitadel_nextgen.idp_connections c
JOIN zitadel_nextgen.idp_connection_revisions r
  ON r.project_id = c.project_id AND r.connection_id = c.id`

	// listIDPConnectionRevisionsByIDStmt reads pinned revisions by their
	// primary key. No newest-revision conjunct: a pinned read must reach a
	// superseded row.
	listIDPConnectionRevisionsByIDStmt = idpConnectionQuery + ` WHERE r.project_id = $1 AND r.id = ANY($2)`

	// Nothing stores which revision is newest (ADR 063 §7), so a row is newest
	// when no sibling of the same connection has a greater created_at. The
	// unique index on (project_id, connection_id, created_at) makes that a
	// total order, so no tiebreak is needed here.
	newestIDPRevision = `NOT EXISTS (SELECT 1 FROM zitadel_nextgen.idp_connection_revisions newer` +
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
	// A savepoint, not a join: ReleaseService.Build recovers from a lost slug
	// race on the same outer transaction, which a failed statement would abort.
	return withSavepoint(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, createIDPConnectionStmt,
			entity.ProjectID,
			entity.ID,
			entity.Slug,
		).Scan(&entity.CreatedAt); err != nil {
			return wrapError(err)
		}
		// now() is frozen for the transaction, so both rows get one stamp and a
		// connection nobody revised reports CreatedAt == UpdatedAt.
		if err := tx.QueryRow(ctx, createIDPConnectionRevisionStmt,
			entity.ProjectID,
			entity.RevisionID,
			entity.ID,
			entity.Document,
		).Scan(&entity.UpdatedAt); err != nil {
			return wrapError(err)
		}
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
	// had it.
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, reviseIDPConnectionStmt,
			entity.ProjectID,
			revisionID,
			entity.ID,
			entity.Document,
		).Scan(&entity.UpdatedAt); err != nil {
			return idpconnection.ReviseNotFound(wrapError(err))
		}
		entity.RevisionID = revisionID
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
	entity, err := pgx.CollectExactlyOneRow(rows, scanIDPConnection)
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
	rows, err := s.client.Query(ctx, listIDPConnectionRevisionsByIDStmt, projectID, revisionIDs)
	if err != nil {
		return nil, wrapError(err)
	}
	connections, err := pgx.CollectRows(rows, scanIDPConnection)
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
		items, err := pgx.CollectRows(rows, scanIDPConnection)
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

func scanIDPConnection(row pgx.CollectableRow) (*domain.IDPConnection, error) {
	entity := new(domain.IDPConnection)
	if err := row.Scan(
		&entity.ProjectID,
		&entity.ID,
		&entity.Slug,
		&entity.RevisionID,
		&entity.Document,
		&entity.CreatedAt,
		&entity.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return entity, nil
}

var _ service.IDPConnectionStatements = (*idpConnectionStatements)(nil)
