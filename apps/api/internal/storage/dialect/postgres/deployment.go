package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/deployment"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/release"
)

const (
	deploymentsTable = "zitadel_nextgen.deployments"
	originsTable     = "zitadel_nextgen.deployment_origins"
	previewsTable    = "zitadel_nextgen.previews"

	// clock_timestamp, not now(), which is the transaction's start.
	createDeploymentStmt = `INSERT INTO zitadel_nextgen.deployments` +
		` (project_id, id, release_id, origin_kind, metadata, deployed_at)` +
		` VALUES ($1, $2, $3, $4, $5, clock_timestamp()) RETURNING deployed_at`
	createDeploymentOriginsStmt = `INSERT INTO zitadel_nextgen.deployment_origins` +
		` (project_id, deployment_id, origin, release_id, origin_kind, deployed_at, seq)` +
		` SELECT $1, $2, o.origin, $3, $4, $5, o.seq FROM unnest($6::text[], $7::bigint[]) AS o(origin, seq)`
	deploymentColumns = `project_id, id, release_id, origin_kind, metadata, deployed_at`

	// deploymentTargetsColumn reads a deployment's targets in the same
	// statement as its row so deployment reads take one round trip.
	deploymentTargetsColumn = `COALESCE((SELECT json_agg(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = ` + deploymentsTable + `.project_id AND t.deployment_id = ` + deploymentsTable + `.id), '[]'::json)`

	deploymentQuery = `SELECT ` + deploymentColumns + `, ` + deploymentTargetsColumn + ` FROM ` + deploymentsTable

	// liveDeploymentSelect and liveDeploymentFrom frame a deployment read
	// whose targets column keeps only the targets live at an instant: the
	// deployment.RowServes condition goes between them.
	liveDeploymentSelect = `SELECT ` + deploymentColumns + `, COALESCE((SELECT json_agg(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = ` + deploymentsTable + `.project_id AND t.deployment_id = ` + deploymentsTable + `.id AND `
	liveDeploymentFrom = `), '[]'::json) FROM ` + deploymentsTable

	releaseJoinedColumns = `r.project_id, r.id, r.content_hash, r.pointers, r.metadata, r.created_at, r.revoked_at`

	deploymentWithReleaseStmt = `SELECT d.project_id, d.id, d.release_id, d.origin_kind, d.metadata, d.deployed_at,` +
		` COALESCE((SELECT json_agg(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = d.project_id AND t.deployment_id = d.id), '[]'::json), ` +
		releaseJoinedColumns +
		` FROM ` + deploymentsTable + ` d` +
		` JOIN zitadel_nextgen.releases r ON r.project_id = d.project_id AND r.id = d.release_id` +
		` WHERE d.project_id = $1 AND d.id = $2`

	primaryRuntimeStmt = `SELECT p.id, p.name, p.password_hash_policy, p.link_target, p.created_at, p.updated_at,` +
		` COALESCE((SELECT json_agg(json_build_array(o.pattern, o.kind) ORDER BY o.created_at, o.pattern)` +
		` FROM zitadel_nextgen.project_origins o WHERE o.project_id = p.id), '[]'),` +
		` d.project_id, d.id, d.release_id, d.origin_kind, d.metadata, d.deployed_at,` +
		` COALESCE((SELECT json_agg(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = d.project_id AND t.deployment_id = d.id), '[]'::json), ` +
		releaseJoinedColumns +
		` FROM zitadel_nextgen.projects p` +
		` LEFT JOIN (` +
		` SELECT ` + deploymentColumns + ` FROM ` + deploymentsTable +
		` WHERE project_id = $1 AND origin_kind = 'primary'` +
		` ORDER BY deployed_at DESC, id DESC LIMIT 1` +
		` ) d ON d.project_id = p.id` +
		` LEFT JOIN zitadel_nextgen.releases r ON r.project_id = d.project_id AND r.id = d.release_id` +
		` WHERE p.id = $1 AND p.deleted_at IS NULL`
)

var (
	deploymentTables = deployment.Tables{Deployments: deploymentsTable, Origins: originsTable, Previews: previewsTable, ProjectOrigins: "zitadel_nextgen.project_origins"}
	deploymentSchema = deployment.NewSchema(deploymentTables)

	newestPerOriginStmt = deployment.OriginsSelect(originsTable) +
		` WHERE t.project_id = $1 AND t.origin = ANY($2) AND NOT ` + deployment.NewerOriginRowExists(originsTable)
	liveDeploymentStmt = liveDeploymentSelect + deployment.RowServes(deploymentTables, "$3") + liveDeploymentFrom + ` WHERE project_id = $1 AND id = (SELECT t.deployment_id FROM ` + originsTable + ` t` +
		` WHERE t.project_id = $1 AND t.origin = $2 AND ` + deployment.OriginRowServes(deploymentTables, "$3") + `)`
	liveDeploymentWithReleaseStmt = `SELECT d.project_id, d.id, d.release_id, d.origin_kind, d.metadata, d.deployed_at,` +
		` COALESCE((SELECT json_agg(t.origin ORDER BY t.origin) FROM ` + originsTable + ` t` +
		` WHERE t.project_id = d.project_id AND t.deployment_id = d.id AND ` + deployment.RowServes(deploymentTables, "$3") + `), '[]'::json), ` +
		releaseJoinedColumns +
		` FROM ` + deploymentsTable + ` d` +
		` JOIN zitadel_nextgen.releases r ON r.project_id = d.project_id AND r.id = d.release_id` +
		` WHERE d.project_id = $1 AND d.id = (SELECT t.deployment_id FROM ` + originsTable + ` t` +
		` WHERE t.project_id = $1 AND t.origin = $2 AND ` + deployment.OriginRowServes(deploymentTables, "$3") + `)`
	liveRowServesParts = strings.Split(deployment.RowServes(deploymentTables, "\x00"), "\x00")
)

type deploymentStatements struct{ statement }

func newDeploymentStatements(client queryExecutor) deploymentStatements {
	return deploymentStatements{client: client}
}

// GetNewestPerOrigin implements [service.DeploymentStatements].
func (ds deploymentStatements) GetNewestPerOrigin(ctx context.Context, projectID string, origins []string) ([]domain.OriginDeployment, error) {
	return ds.collectOrigins(ctx, newestPerOriginStmt, projectID, origins)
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
	var deployedAt time.Time
	err = withTransaction(ctx, ds.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, createDeploymentStmt,
			entity.ProjectID, entity.ID, entity.ReleaseID, entity.OriginKind.String(), metadata,
		).Scan(&deployedAt); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, createDeploymentOriginsStmt,
			entity.ProjectID, entity.ID, entity.ReleaseID, entity.OriginKind.String(), deployedAt,
			entity.Origins(), deployment.NextSeqs(entity.Origins(), read),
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
	return ds.getOne(ctx, liveDeploymentStmt, projectID, origin, now)
}

// GetLiveDeploymentWithRelease implements [service.DeploymentStatements].
func (ds deploymentStatements) GetLiveDeploymentWithRelease(ctx context.Context, projectID, origin string, now time.Time) (*domain.Deployment, *domain.Release, error) {
	return ds.getOneWithRelease(ctx, liveDeploymentWithReleaseStmt, projectID, origin, now)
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
	res, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (pair, error) {
		var depRow deployment.Row
		var relRow release.Row
		if err := row.Scan(
			&depRow.ProjectID, &depRow.ID, &depRow.ReleaseID, &depRow.OriginKind, &depRow.Metadata, &depRow.DeployedAt, &depRow.Targets,
			&relRow.ProjectID, &relRow.ID, &relRow.ContentHash, &relRow.Pointers, &relRow.Metadata, &relRow.CreatedAt, &relRow.RevokedAt,
		); err != nil {
			return pair{}, err
		}
		dep, err := deployment.ToDomain(depRow)
		if err != nil {
			return pair{}, err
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
	ps := newProjectStatements(ds.client)
	res, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (triple, error) {
		var (
			depProjectID, depID, depReleaseID, depOriginKind *string
			depMetadata, depTargets                          []byte
			depDeployedAt                                    *time.Time
			relProjectID, relID, relContentHash              *string
			relPointers, relMetadata                         []byte
			relCreatedAt, relRevokedAt                       *time.Time
		)
		proj, err := ps.scanProjectWith(row,
			&depProjectID, &depID, &depReleaseID, &depOriginKind, &depMetadata, &depDeployedAt, &depTargets,
			&relProjectID, &relID, &relContentHash, &relPointers, &relMetadata, &relCreatedAt, &relRevokedAt,
		)
		if err != nil {
			return triple{}, err
		}
		if depID == nil {
			return triple{project: proj}, nil
		}
		dep, err := deployment.ToDomain(deployment.Row{
			ProjectID:  *depProjectID,
			ID:         *depID,
			ReleaseID:  *depReleaseID,
			OriginKind: *depOriginKind,
			Metadata:   depMetadata,
			DeployedAt: *depDeployedAt,
			Targets:    depTargets,
		})
		if err != nil {
			return triple{}, err
		}
		var rel *domain.Release
		if relID != nil {
			rel, err = release.ToDomain(release.Row{
				ProjectID:   *relProjectID,
				ID:          *relID,
				ContentHash: *relContentHash,
				Pointers:    relPointers,
				Metadata:    relMetadata,
				CreatedAt:   *relCreatedAt,
				RevokedAt:   relRevokedAt,
			})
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
	entity, err := pgx.CollectExactlyOneRow(rows, scanDeployment)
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
			c.WriteArg(*liveAt)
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
	items, err := pgx.CollectRows(rows, scanDeployment)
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
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.OriginDeployment, error) {
		var (
			scanned domain.OriginDeployment
			kind    string
		)
		if err := row.Scan(&scanned.Origin, &scanned.DeploymentID, &scanned.ReleaseID, &kind, &scanned.DeployedAt, &scanned.Seq); err != nil {
			return scanned, err
		}
		return deployment.WithKind(scanned, kind)
	})
	if err != nil {
		return nil, wrapError(errreport.WithOrigin(err, 1))
	}
	return items, nil
}

func scanDeployment(row pgx.CollectableRow) (*domain.Deployment, error) {
	var scanned deployment.Row
	if err := row.Scan(
		&scanned.ProjectID,
		&scanned.ID,
		&scanned.ReleaseID,
		&scanned.OriginKind,
		&scanned.Metadata,
		&scanned.DeployedAt,
		&scanned.Targets,
	); err != nil {
		return nil, err
	}
	return deployment.ToDomain(scanned)
}

var _ service.DeploymentStatements = (*deploymentStatements)(nil)
