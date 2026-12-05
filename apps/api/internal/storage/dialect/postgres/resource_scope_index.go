package postgres

import (
	"context"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/region"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	upsertResourceScopeStmt = `
INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (resource_kind, project_id, resource_id) DO UPDATE SET
    team_id = EXCLUDED.team_id,
    updated_at = now()
RETURNING resource_id, resource_kind, project_id, team_id, created_at, updated_at`

	getResourceScopeStmt = `
SELECT resource_id, resource_kind, project_id, team_id, created_at, updated_at
FROM zitadel_nextgen.resource_scope_index
WHERE resource_id = $1`

	// getResourceScopeInRegionStmt is getResourceScopeStmt in one region
	// (CockroachDB, regional schema): the index is homed by project, so a
	// lookup by the resource's id alone reads every region, and the slowest
	// answers last.
	getResourceScopeInRegionStmt = getResourceScopeStmt + ` AND home_region = $2`

	getResourceScopeInProjectStmt = `
SELECT resource_id, resource_kind, project_id, team_id, created_at, updated_at
FROM zitadel_nextgen.resource_scope_index
WHERE resource_kind = $1 AND project_id = $2 AND resource_id = $3`

	getResourceScopeByIDInProjectStmt = `
SELECT resource_id, resource_kind, project_id, team_id, created_at, updated_at
FROM zitadel_nextgen.resource_scope_index
WHERE project_id = $1 AND resource_id = $2`

	existsResourceScopeElsewhereStmt = `
SELECT EXISTS (
    SELECT 1 FROM zitadel_nextgen.resource_scope_index
    WHERE resource_kind = $1 AND resource_id = $2 AND project_id <> $3
)`

	deleteResourceScopeStmt = `DELETE FROM zitadel_nextgen.resource_scope_index WHERE resource_kind = $1 AND project_id = $2 AND resource_id = $3`
)

type resourceScopeStatements struct{ statement }

func newResourceScopeStatements(client queryExecutor) resourceScopeStatements {
	return resourceScopeStatements{
		statement: statement{
			client: client,
		},
	}
}

// UpsertResourceScope implements [service.ResourceScopeStatements].
func (s resourceScopeStatements) UpsertResourceScope(ctx context.Context, scope *domain.ResourceScope) error {
	return wrapError(s.client.QueryRow(ctx, upsertResourceScopeStmt,
		scope.ResourceID, scope.ResourceKind.String(), scope.ProjectID, scope.TeamID,
	).Scan(&scope.ResourceID, &scope.ResourceKind, &scope.ProjectID, &scope.TeamID, &scope.CreatedAt, &scope.UpdatedAt))
}

// GetResourceScope implements [service.ResourceScopeStatements].
//
// A resource homed in another region is read from the nearest replica first
// (CockroachDB POC, [followerRead]); only a miss there is read again current,
// so a move to another project or team shows up to about 4 s late. A
// generated id is looked up in its project's region only ([scopeRegionOf]),
// and in every region when it is not found there.
func (s resourceScopeStatements) GetResourceScope(ctx context.Context, resourceID string) (*domain.ResourceScope, error) {
	stmt, args := getResourceScopeStmt, []any{resourceID}
	inRegion := scopeRegionOf(resourceID)
	if inRegion != "" {
		stmt, args = getResourceScopeInRegionStmt, []any{resourceID, inRegion}
	}
	if followerRead(s.client, resourceID) {
		scope, err := s.oneResourceScope(ctx, asOfFollowerRead(stmt), args...)
		if !errors.Is(err, pgx.ErrNoRows) {
			return scope, wrapError(err)
		}
	}
	scope, err := s.oneResourceScope(ctx, stmt, args...)
	if inRegion != "" && errors.Is(err, pgx.ErrNoRows) {
		scope, err = s.oneResourceScope(ctx, getResourceScopeStmt, resourceID)
	}
	if err != nil {
		return nil, wrapError(err)
	}
	return scope, nil
}

// oneResourceScope reads the one row stmt finds; pgx.ErrNoRows when it finds
// none.
func (s resourceScopeStatements) oneResourceScope(ctx context.Context, stmt string, args ...any) (*domain.ResourceScope, error) {
	rows, err := s.client.Query(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectExactlyOneRow(rows, scanResourceScope)
}

// generatedIDRE matches an id the server minted: a prefix and a ULID, whose
// region code names the region of the project it was made in
// ([region.Place]). Such an id is unique across projects; a schema's id (its
// `$id`) is not, and carries no code.
var generatedIDRE = regexp.MustCompile(`^[a-z]+_[0-9A-Za-z]{26}$`)

// scopeRegionOf returns the region the scope index row of a generated id is
// in, on a regional CockroachDB schema, or "" where a lookup by the id alone
// has to read every region: the row lives in its project's region, and a
// generated id carries that region's code.
func scopeRegionOf(resourceID string) string {
	if !uniqueClaims.Load() || !generatedIDRE.MatchString(resourceID) {
		return ""
	}
	r, ok := region.OfID(resourceID)
	if !ok {
		return ""
	}
	return r.Name
}

// GetResourceScopeInProject implements [service.ResourceScopeStatements].
func (s resourceScopeStatements) GetResourceScopeInProject(ctx context.Context, kind domain.ResourceKind, projectID, resourceID string) (*domain.ResourceScope, error) {
	rows, err := s.client.Query(ctx, getResourceScopeInProjectStmt, kind.String(), projectID, resourceID)
	if err != nil {
		return nil, wrapError(err)
	}
	scope, err := pgx.CollectExactlyOneRow(rows, scanResourceScope)
	if err != nil {
		return nil, wrapError(err)
	}
	return scope, nil
}

// GetResourceScopeByIDInProject implements [service.ResourceScopeStatements].
func (s resourceScopeStatements) GetResourceScopeByIDInProject(ctx context.Context, projectID, resourceID string) (*domain.ResourceScope, error) {
	rows, err := s.client.Query(ctx, getResourceScopeByIDInProjectStmt, projectID, resourceID)
	if err != nil {
		return nil, wrapError(err)
	}
	scope, err := pgx.CollectExactlyOneRow(rows, scanResourceScope)
	if err != nil {
		return nil, wrapError(err)
	}
	return scope, nil
}

// ExistsResourceScopeElsewhere implements [service.ResourceScopeStatements].
func (s resourceScopeStatements) ExistsResourceScopeElsewhere(ctx context.Context, kind domain.ResourceKind, resourceID, excludeProjectID string) (bool, error) {
	var exists bool
	if err := s.client.QueryRow(ctx, existsResourceScopeElsewhereStmt, kind.String(), resourceID, excludeProjectID).Scan(&exists); err != nil {
		return false, wrapError(err)
	}
	return exists, nil
}

// DeleteResourceScope implements [service.ResourceScopeStatements].
func (s resourceScopeStatements) DeleteResourceScope(ctx context.Context, kind domain.ResourceKind, projectID, resourceID string) error {
	_, err := s.client.Exec(ctx, deleteResourceScopeStmt, kind.String(), projectID, resourceID)
	return wrapError(err)
}

func scanResourceScope(row pgx.CollectableRow) (*domain.ResourceScope, error) {
	scope := new(domain.ResourceScope)
	if err := row.Scan(
		&scope.ResourceID, &scope.ResourceKind, &scope.ProjectID, &scope.TeamID,
		&scope.CreatedAt, &scope.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return scope, nil
}

var _ service.ResourceScopeStatements = (*resourceScopeStatements)(nil)
