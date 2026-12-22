//go:build postgres_integration

package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// SeedProjectsTiedAt inserts projects that share created_at/updated_at.
// CreateProject cannot do this (it always stamps "now"), so cursor-tie tests need DML.
func SeedProjectsTiedAt(ctx context.Context, pool database.Pool, ids []string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("postgres.SeedProjectsTiedAt: expected *Pool, got %T", pool)
	}
	for _, id := range ids {
		_, err := p.pool.Exec(ctx,
			`INSERT INTO zitadel_nextgen.projects (id, name, created_at, updated_at) VALUES ($1, $2, $3, $3)`,
			id, "project-"+id, createdAt,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// HardDeleteTeam deletes a team row so stmttest can assert ON DELETE CASCADE
// behavior. There is no product DeleteTeam statement (only soft deactivate).
func HardDeleteTeam(ctx context.Context, pool database.Pool, projectID, teamID string) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("postgres.HardDeleteTeam: expected *Pool, got %T", pool)
	}
	_, err := p.pool.Exec(ctx,
		`DELETE FROM zitadel_nextgen.teams WHERE project_id = $1 AND id = $2`,
		projectID, teamID,
	)
	return err
}

// InsertJSONSchemaAt inserts a json_schema_revisions row at an exact created_at.
// CreateJSONSchema never accepts a caller-supplied created_at, so a test that
// needs two revisions to collide has to write the row itself.
func InsertJSONSchemaAt(ctx context.Context, pool database.Pool, projectID, url string, objectType *string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("postgres.InsertJSONSchemaAt: expected *Pool, got %T", pool)
	}
	_, err := p.pool.Exec(ctx,
		`WITH resource AS (INSERT INTO zitadel_nextgen.json_schemas (project_id, id, object_type) VALUES ($1, $2, $3)`+
			` ON CONFLICT (project_id, object_type) WHERE object_type IS NOT NULL DO UPDATE SET object_type = EXCLUDED.object_type RETURNING id)`+
			` INSERT INTO zitadel_nextgen.json_schema_revisions (project_id, id, schema_id, kind, created_at, payload)`+
			` SELECT $1, $2, resource.id, $4, $5, '{}' FROM resource`,
		projectID, url, objectType, domain.JSONSchemaKindUnknown.String(), createdAt,
	)
	return wrapError(err)
}

// InsertFlowDefinitionAt inserts a flow_definition_revisions row at an exact created_at.
// CreateFlowDefinition never accepts a caller-supplied created_at, so a test
// that needs two revisions to collide has to write the row itself.
func InsertFlowDefinitionAt(ctx context.Context, pool database.Pool, projectID, id, name string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("postgres.InsertFlowDefinitionAt: expected *Pool, got %T", pool)
	}
	_, err := p.pool.Exec(ctx,
		`WITH resource AS (INSERT INTO zitadel_nextgen.flow_definitions (project_id, id, name) VALUES ($1, $2, $3)`+
			` ON CONFLICT (project_id, name) DO UPDATE SET name = EXCLUDED.name RETURNING id)`+
			` INSERT INTO zitadel_nextgen.flow_definition_revisions (project_id, id, flow_definition_id, schema_version, purposes, definition, created_at, updated_at)`+
			` SELECT $1, $2, resource.id, '1.0.0', '{}'`+purposeArrCast+`, '{}', $4, $4 FROM resource`,
		projectID, id, name, createdAt,
	)
	return wrapError(err)
}

// InsertBrandingAt inserts a branding_revisions row at an exact created_at, as a revision
// of the project's branding.
func InsertBrandingAt(ctx context.Context, pool database.Pool, projectID, id string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("postgres.InsertBrandingAt: expected *Pool, got %T", pool)
	}
	_, err := p.pool.Exec(ctx,
		`WITH resource AS (INSERT INTO zitadel_nextgen.branding (project_id, id) VALUES ($1, $2)`+
			` ON CONFLICT (project_id) DO UPDATE SET project_id = EXCLUDED.project_id RETURNING id)`+
			` INSERT INTO zitadel_nextgen.branding_revisions (project_id, id, branding_id, definition, created_at)`+
			` SELECT $1, $2, resource.id, '{}', $3 FROM resource`,
		projectID, id, createdAt,
	)
	return wrapError(err)
}

// InsertUserPasswordAt inserts a user_passwords row at an exact created_at.
// SetUserPassword never accepts a caller-supplied created_at, so a test that
// needs a newest password the clock has not reached yet has to write the row
// itself.
func InsertUserPasswordAt(ctx context.Context, pool database.Pool, projectID, id, userID, encodedHash string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("postgres.InsertUserPasswordAt: expected *Pool, got %T", pool)
	}
	_, err := p.pool.Exec(ctx,
		`INSERT INTO zitadel_nextgen.user_passwords (project_id, id, user_id, encoded_hash, created_at) VALUES ($1, $2, $3, $4, $5)`,
		projectID, id, userID, encodedHash, createdAt,
	)
	return wrapError(err)
}

// ReactivateUser sets a deactivated user back to active so stmttest can assert
// that authorization reads the user's status at check time (ADR 053 §4). There
// is no product statement that reactivates a user.
func ReactivateUser(ctx context.Context, pool database.Pool, projectID, userID string) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("postgres.ReactivateUser: expected *Pool, got %T", pool)
	}
	_, err := p.pool.Exec(ctx,
		`UPDATE zitadel_nextgen.users SET status = $1, updated_at = now() WHERE project_id = $2 AND id = $3`,
		domain.UserStatusActive.String(), projectID, userID,
	)
	return err
}

// SetCatalogStatus sets an authz catalog's status so stmttest can stage a
// database with no active system catalog. No product statement retires a
// catalog without activating another.
func SetCatalogStatus(ctx context.Context, pool database.Pool, catalogID string, status domain.AuthzCatalogStatus) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("postgres.SetCatalogStatus: expected *Pool, got %T", pool)
	}
	_, err := p.pool.Exec(ctx,
		`UPDATE zitadel_nextgen.authz_catalogs SET status = $1 WHERE id = $2`,
		status.String(), catalogID,
	)
	return err
}

// GetJobByID reads one jobs row whatever its status. No product statement
// reads a settled job back, so Fail's retry and dead outcomes need it.
func GetJobByID(ctx context.Context, pool database.Pool, id string) (*domain.Job, error) {
	p, ok := pool.(*Pool)
	if !ok {
		return nil, fmt.Errorf("postgres.GetJobByID: expected *Pool, got %T", pool)
	}
	return newJobStatements(p.pool).queryJob(ctx, `SELECT `+jobColumns+` FROM zitadel_nextgen.jobs WHERE id = $1`, id)
}
