package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/deployment"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/release"
)

const (
	deploymentsTable = "deployments"
	originsTable     = "deployment_origins"
	previewsTable    = "previews"

	createDeploymentStmt = `INSERT INTO deployments` +
		` (project_id, id, release_id, origin_kind, metadata, deployed_at) VALUES (?, ?, ?, ?, ?, ?)`
	// Sets bind as one JSON array, read back by json_each.
	createDeploymentOriginsStmt = `INSERT INTO deployment_origins` +
		` (project_id, deployment_id, origin, release_id, origin_kind, deployed_at, seq)` +
		` SELECT ?, ?, json_extract(value, '$.origin'), ?, ?, ?, json_extract(value, '$.seq') FROM json_each(?)`
	deploymentColumns = `project_id, id, release_id, origin_kind, metadata, deployed_at`

	// deploymentTargetsColumn reads a deployment's targets in the same
	// statement as its row so deployment reads take one round trip.
	deploymentTargetsColumn = `COALESCE((SELECT json_group_array(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = ` + deploymentsTable + `.project_id AND t.deployment_id = ` + deploymentsTable + `.id), '[]')`

	// liveDeploymentSelect and liveDeploymentFrom frame a deployment read
	// whose targets column keeps only the targets live at an instant: the
	// deployment.RowServes condition goes between them.
	liveDeploymentSelect = `SELECT ` + deploymentColumns + `, COALESCE((SELECT json_group_array(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = ` + deploymentsTable + `.project_id AND t.deployment_id = ` + deploymentsTable + `.id AND `
	liveDeploymentFrom = `), '[]') FROM ` + deploymentsTable

	deploymentQuery = `SELECT ` + deploymentColumns + `, ` + deploymentTargetsColumn + ` FROM ` + deploymentsTable

	releaseJoinedColumns = `r.project_id, r.id, r.content_hash, r.pointers, r.metadata, r.created_at, r.revoked_at`

	deploymentWithReleaseStmt = `SELECT d.project_id, d.id, d.release_id, d.origin_kind, d.metadata, d.deployed_at,` +
		` COALESCE((SELECT json_group_array(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = d.project_id AND t.deployment_id = d.id), '[]'), ` +
		releaseJoinedColumns +
		` FROM ` + deploymentsTable + ` d` +
		` JOIN releases r ON r.project_id = d.project_id AND r.id = d.release_id` +
		` WHERE d.project_id = ? AND d.id = ?`

	primaryRuntimeStmt = `SELECT p.id, p.name, p.password_hash_policy, p.link_target, p.created_at, p.updated_at,` +
		` COALESCE((SELECT json_group_array(json_array(o.pattern, o.kind) ORDER BY o.created_at, o.pattern)` +
		` FROM project_origins o WHERE o.project_id = p.id), '[]'),` +
		` d.project_id, d.id, d.release_id, d.origin_kind, d.metadata, d.deployed_at,` +
		` COALESCE((SELECT json_group_array(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = d.project_id AND t.deployment_id = d.id), '[]'), ` +
		releaseJoinedColumns +
		` FROM projects p` +
		` LEFT JOIN (` +
		` SELECT ` + deploymentColumns + ` FROM ` + deploymentsTable +
		` WHERE project_id = ?1 AND origin_kind = 'primary'` +
		` ORDER BY deployed_at DESC, id DESC LIMIT 1` +
		` ) d ON d.project_id = p.id` +
		` LEFT JOIN releases r ON r.project_id = d.project_id AND r.id = d.release_id` +
		` WHERE p.id = ?1 AND p.deleted_at IS NULL`
)

var (
	deploymentTables = deployment.Tables{Deployments: deploymentsTable, Origins: originsTable, Previews: previewsTable, ProjectOrigins: "project_origins"}
	deploymentSchema = deployment.NewSchema(deploymentTables)

	newestPerOriginStmt = deployment.OriginsSelect(originsTable) +
		` WHERE t.project_id = ? AND t.origin IN (SELECT value FROM json_each(?)) AND NOT ` + deployment.NewerOriginRowExists(originsTable)
	liveDeploymentStmt = liveDeploymentSelect + deployment.RowServes(deploymentTables, "?3") + liveDeploymentFrom + ` WHERE project_id = ?1 AND id = (SELECT t.deployment_id FROM ` + originsTable + ` t` +
		` WHERE t.project_id = ?1 AND t.origin = ?2 AND ` + deployment.OriginRowServes(deploymentTables, "?3") + `)`
	liveDeploymentWithReleaseStmt = `SELECT d.project_id, d.id, d.release_id, d.origin_kind, d.metadata, d.deployed_at,` +
		` COALESCE((SELECT json_group_array(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = d.project_id AND t.deployment_id = d.id AND ` + deployment.RowServes(deploymentTables, "?3") + `), '[]'), ` +
		releaseJoinedColumns +
		` FROM ` + deploymentsTable + ` d` +
		` JOIN releases r ON r.project_id = d.project_id AND r.id = d.release_id` +
		` WHERE d.project_id = ?1 AND d.id = (SELECT t.deployment_id FROM ` + originsTable + ` t` +
		` WHERE t.project_id = ?1 AND t.origin = ?2 AND ` + deployment.OriginRowServes(deploymentTables, "?3") + `)`
	liveRowServesParts = strings.Split(deployment.RowServes(deploymentTables, "\x00"), "\x00")
)

type deploymentStatements struct{ statement }

func newDeploymentStatements(client queryExecutor) deploymentStatements {
	return deploymentStatements{client: client}
}

// GetNewestPerOrigin implements [service.DeploymentStatements].
func (ds deploymentStatements) GetNewestPerOrigin(ctx context.Context, projectID string, origins []string) ([]domain.OriginDeployment, error) {
	encoded, err := encodeJSON(origins)
	if err != nil {
		return nil, err
	}
	return ds.collectOrigins(ctx, newestPerOriginStmt, projectID, encoded)
}

// CreateDeployment implements [service.DeploymentStatements].
func (ds deploymentStatements) CreateDeployment(ctx context.Context, entity *domain.Deployment, read []domain.OriginDeployment) error {
	if err := ensureManagedID(&entity.ID, domain.PrefixDeployment); err != nil {
		return err
	}
	metadata, err := deployment.MarshalMetadata(entity.Metadata)
	if err != nil {
		return err
	}
	type target struct {
		Origin string `json:"origin"`
		Seq    int64  `json:"seq"`
	}
	origins, seqs := entity.Origins(), deployment.NextSeqs(entity.Origins(), read)
	rows := make([]target, len(origins))
	for i, origin := range origins {
		rows[i] = target{Origin: origin, Seq: seqs[i]}
	}
	targets, err := encodeJSON(rows)
	if err != nil {
		return err
	}
	var deployedAt time.Time
	err = withTransaction(ctx, ds.client, func(ctx context.Context, tx queryExecutor) error {
		deployedAt = deployment.Stamp(time.Now())
		if _, err := tx.Exec(ctx, createDeploymentStmt,
			entity.ProjectID, entity.ID, entity.ReleaseID, entity.OriginKind.String(), string(metadata), deployedAt.UnixNano(),
		); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, createDeploymentOriginsStmt,
			entity.ProjectID, entity.ID, entity.ReleaseID, entity.OriginKind.String(), deployedAt.UnixNano(), targets,
		); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		return rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindDeployment, entity.ProjectID, entity.ID))
	})
	if err != nil {
		return err
	}
	entity.DeployedAt = deployedAt
	return nil
}

// GetDeploymentByID implements [service.DeploymentStatements].
func (ds deploymentStatements) GetDeploymentByID(ctx context.Context, projectID, id string) (*domain.Deployment, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, deploymentQuery, &database.ListOptions[domain.DeploymentField]{
		Filter: database.And(
			database.Equal(database.Col(domain.DeploymentFieldProjectID), projectID),
			database.Equal(database.Col(domain.DeploymentFieldID), id),
		),
	}, deploymentSchema); err != nil {
		return nil, err
	}
	return ds.getOne(ctx, compiler.String(), compiler.args...)
}

// GetLiveDeployment implements [service.DeploymentStatements].
func (ds deploymentStatements) GetLiveDeployment(ctx context.Context, projectID, origin string, now time.Time) (*domain.Deployment, error) {
	return ds.getOne(ctx, liveDeploymentStmt, projectID, origin, now.UnixNano())
}

// GetLiveDeploymentWithRelease implements [service.DeploymentStatements].
func (ds deploymentStatements) GetLiveDeploymentWithRelease(ctx context.Context, projectID, origin string, now time.Time) (*domain.Deployment, *domain.Release, error) {
	return ds.getOneWithRelease(ctx, liveDeploymentWithReleaseStmt, projectID, origin, now.UnixNano())
}

// GetDeploymentWithRelease implements [service.DeploymentStatements].
func (ds deploymentStatements) GetDeploymentWithRelease(ctx context.Context, projectID, id string) (*domain.Deployment, *domain.Release, error) {
	return ds.getOneWithRelease(ctx, deploymentWithReleaseStmt, projectID, id)
}

func (ds deploymentStatements) getOneWithRelease(ctx context.Context, query string, args ...any) (*domain.Deployment, *domain.Release, error) {
	rows, err := ds.client.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, wrapError(errreport.WithOrigin(err, 1))
	}
	type pair struct {
		dep *domain.Deployment
		rel *domain.Release
	}
	res, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (pair, error) {
		var (
			depRow                   deployment.Row
			depMetadata, depTargets  string
			depDeployedNano          int64
			relRow                   release.Row
			relPointers, relMetadata sql.NullString
			relCreatedNano           int64
			relRevokedNano           sql.NullInt64
		)
		if err := rows.Scan(
			&depRow.ProjectID, &depRow.ID, &depRow.ReleaseID, &depRow.OriginKind, &depMetadata, &depDeployedNano, &depTargets,
			&relRow.ProjectID, &relRow.ID, &relRow.ContentHash, &relPointers, &relMetadata, &relCreatedNano, &relRevokedNano,
		); err != nil {
			return pair{}, err
		}
		depRow.Metadata = []byte(depMetadata)
		depRow.DeployedAt = timeFromUnixNano(depDeployedNano)
		depRow.Targets = []byte(depTargets)
		dep, err := deployment.ToDomain(depRow)
		if err != nil {
			return pair{}, err
		}
		if relPointers.Valid && relPointers.String != "" {
			relRow.Pointers = []byte(relPointers.String)
		}
		if relMetadata.Valid && relMetadata.String != "" {
			relRow.Metadata = []byte(relMetadata.String)
		}
		relRow.CreatedAt = timeFromUnixNano(relCreatedNano)
		if relRevokedNano.Valid {
			relRow.RevokedAt = new(timeFromUnixNano(relRevokedNano.Int64))
		}
		rel, err := release.ToDomain(relRow)
		if err != nil {
			return pair{}, err
		}
		return pair{dep: dep, rel: rel}, nil
	})
	if err != nil {
		return nil, nil, wrapError(errreport.WithOrigin(err, 1))
	}
	return res.dep, res.rel, nil
}

// GetPrimaryRuntime implements [service.DeploymentStatements].
func (ds deploymentStatements) GetPrimaryRuntime(ctx context.Context, projectID string) (*domain.Project, *domain.Deployment, *domain.Release, error) {
	rows, err := ds.client.Query(ctx, primaryRuntimeStmt, projectID)
	if err != nil {
		return nil, nil, nil, wrapError(err)
	}
	type triple struct {
		project *domain.Project
		dep     *domain.Deployment
		rel     *domain.Release
	}
	res, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (triple, error) {
		var (
			depProjectID, depID, depReleaseID, depOriginKind sql.NullString
			depMetadata, depTargets                          sql.NullString
			depDeployedNano                                  sql.NullInt64
			relProjectID, relID, relContentHash              sql.NullString
			relPointers, relMetadata                         sql.NullString
			relCreatedNano, relRevokedNano                   sql.NullInt64
		)
		proj, err := scanProjectWith(rows,
			&depProjectID, &depID, &depReleaseID, &depOriginKind, &depMetadata, &depDeployedNano, &depTargets,
			&relProjectID, &relID, &relContentHash, &relPointers, &relMetadata, &relCreatedNano, &relRevokedNano,
		)
		if err != nil {
			return triple{}, err
		}
		if !depID.Valid {
			return triple{project: proj}, nil
		}
		dep, err := deployment.ToDomain(deployment.Row{
			ProjectID:  depProjectID.String,
			ID:         depID.String,
			ReleaseID:  depReleaseID.String,
			OriginKind: depOriginKind.String,
			Metadata:   []byte(depMetadata.String),
			DeployedAt: timeFromUnixNano(depDeployedNano.Int64),
			Targets:    []byte(depTargets.String),
		})
		if err != nil {
			return triple{}, err
		}
		var rel *domain.Release
		if relID.Valid {
			relRow := release.Row{
				ProjectID:   relProjectID.String,
				ID:          relID.String,
				ContentHash: relContentHash.String,
				CreatedAt:   timeFromUnixNano(relCreatedNano.Int64),
			}
			if relPointers.Valid && relPointers.String != "" {
				relRow.Pointers = []byte(relPointers.String)
			}
			if relMetadata.Valid && relMetadata.String != "" {
				relRow.Metadata = []byte(relMetadata.String)
			}
			if relRevokedNano.Valid {
				relRow.RevokedAt = new(timeFromUnixNano(relRevokedNano.Int64))
			}
			rel, err = release.ToDomain(relRow)
			if err != nil {
				return triple{}, err
			}
		}
		return triple{project: proj, dep: dep, rel: rel}, nil
	})
	if err != nil {
		return nil, nil, nil, wrapError(err)
	}
	return res.project, res.dep, res.rel, nil
}

func (ds deploymentStatements) getOne(ctx context.Context, query string, args ...any) (*domain.Deployment, error) {
	rows, err := ds.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	entity, err := collectExactlyOneRow(rows, scanDeployment)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	return entity, nil
}

// GetDeploymentsByIDs implements [service.DeploymentStatements].
func (ds deploymentStatements) GetDeploymentsByIDs(ctx context.Context, projectID string, ids []string) ([]*domain.Deployment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var compiler statementCompiler
	if err := compileRead(&compiler, deploymentQuery, &database.ListOptions[domain.DeploymentField]{
		Filter: deployment.ByIDs(projectID, ids),
	}, deploymentSchema); err != nil {
		return nil, err
	}
	return ds.collect(ctx, compiler.String(), compiler.args...)
}

// ListDeployments implements [service.DeploymentStatements].
func (ds deploymentStatements) ListDeployments(ctx context.Context, filter *database.ListOptions[domain.DeploymentField]) (*database.ListResult[*domain.Deployment], error) {
	return ds.list(ctx, filter, nil)
}

// ListLiveDeployments implements [service.DeploymentStatements].
func (ds deploymentStatements) ListLiveDeployments(ctx context.Context, now time.Time, filter *database.ListOptions[domain.DeploymentField]) (*database.ListResult[*domain.Deployment], error) {
	return ds.list(ctx, deployment.LiveAt(filter, now), &now)
}

func (ds deploymentStatements) list(ctx context.Context, filter *database.ListOptions[domain.DeploymentField], liveAt *time.Time) (*database.ListResult[*domain.Deployment], error) {
	items, nextCursor, err := pagination.Page(filter.Pagination, deploymentSchema, func(limit uint32) ([]*domain.Deployment, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		writeDeploymentSelect(&compiler, liveAt)
		if err := compileList(ctx, &compiler, "", filter, deploymentSchema, deploymentsTable, "id"); err != nil {
			return nil, err
		}
		return ds.collect(ctx, compiler.String(), compiler.args...)
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Deployment]{Items: items, NextCursor: nextCursor}, nil
}

func writeDeploymentSelect(c *statementCompiler, liveAt *time.Time) {
	if liveAt == nil {
		c.WriteString(deploymentQuery)
		return
	}
	c.WriteString(liveDeploymentSelect)
	for i, part := range liveRowServesParts {
		if i > 0 {
			c.WriteArg(liveAt.UnixNano())
		}
		c.WriteString(part)
	}
	c.WriteString(liveDeploymentFrom)
}

func (ds deploymentStatements) collect(ctx context.Context, query string, args ...any) ([]*domain.Deployment, error) {
	rows, err := ds.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	items, err := collectRows(rows, scanDeployment)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	return items, nil
}

func (ds deploymentStatements) collectOrigins(ctx context.Context, query string, args ...any) ([]domain.OriginDeployment, error) {
	rows, err := ds.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	items, err := collectRows(rows, func(rows *sql.Rows) (domain.OriginDeployment, error) {
		var (
			scanned      domain.OriginDeployment
			kind         string
			deployedNano int64
		)
		if err := rows.Scan(&scanned.Origin, &scanned.DeploymentID, &scanned.ReleaseID, &kind, &deployedNano, &scanned.Seq); err != nil {
			return scanned, err
		}
		scanned.DeployedAt = timeFromUnixNano(deployedNano)
		return deployment.WithKind(scanned, kind)
	})
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	return items, nil
}

func scanDeployment(rows *sql.Rows) (*domain.Deployment, error) {
	var (
		scanned      deployment.Row
		metadata     string
		deployedNano int64
		targets      string
	)
	if err := rows.Scan(
		&scanned.ProjectID,
		&scanned.ID,
		&scanned.ReleaseID,
		&scanned.OriginKind,
		&metadata,
		&deployedNano,
		&targets,
	); err != nil {
		return nil, err
	}
	scanned.Metadata = []byte(metadata)
	scanned.DeployedAt = timeFromUnixNano(deployedNano)
	scanned.Targets = []byte(targets)
	return deployment.ToDomain(scanned)
}

var _ service.DeploymentStatements = (*deploymentStatements)(nil)
