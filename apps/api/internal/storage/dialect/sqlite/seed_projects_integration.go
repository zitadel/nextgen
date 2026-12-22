//go:build sqlite_integration

package sqlite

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
		return fmt.Errorf("sqlite.SeedProjectsTiedAt: expected *Pool, got %T", pool)
	}
	nanos := createdAt.UnixNano()
	for _, id := range ids {
		_, err := p.sqlDB.ExecContext(ctx,
			`INSERT INTO projects (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
			id, "project-"+id, nanos, nanos,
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
		return fmt.Errorf("sqlite.HardDeleteTeam: expected *Pool, got %T", pool)
	}
	_, err := p.sqlDB.ExecContext(ctx,
		`DELETE FROM teams WHERE project_id = ? AND id = ?`,
		projectID, teamID,
	)
	return err
}

// InsertJSONSchemaAt inserts a json_schema_revisions row at an exact created_at, as a
// revision of the schema of its object type.
// CreateJSONSchema never accepts a caller-supplied created_at, so a test that
// needs two revisions to collide has to write the row itself.
func InsertJSONSchemaAt(ctx context.Context, pool database.Pool, projectID, url string, objectType *string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("sqlite.InsertJSONSchemaAt: expected *Pool, got %T", pool)
	}
	var schemaID string
	if err := p.sqlDB.QueryRowContext(ctx, createJSONSchemaStmt, projectID, url, objectType, createdAt.UnixNano()).Scan(&schemaID); err != nil {
		return wrapError(err)
	}
	_, err := p.sqlDB.ExecContext(ctx, createJSONSchemaRevisionStmt,
		projectID, url, schemaID, domain.JSONSchemaKindUnknown.String(), "{}", createdAt.UnixNano(),
	)
	return wrapError(err)
}

// InsertFlowDefinitionAt inserts a flow_definition_revisions row at an exact created_at,
// as a revision of the flow definition of its name.
// CreateFlowDefinition never accepts a caller-supplied created_at, so a test
// that needs two revisions to collide has to write the row itself.
func InsertFlowDefinitionAt(ctx context.Context, pool database.Pool, projectID, id, name string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("sqlite.InsertFlowDefinitionAt: expected *Pool, got %T", pool)
	}
	var flowDefinitionID string
	if err := p.sqlDB.QueryRowContext(ctx, createFlowDefinitionStmt, projectID, id, name, createdAt.UnixNano()).Scan(&flowDefinitionID); err != nil {
		return wrapError(err)
	}
	_, err := p.sqlDB.ExecContext(ctx, createFlowDefinitionRevisionStmt,
		projectID, id, flowDefinitionID, "1.0.0", "[]", "{}", createdAt.UnixNano(), createdAt.UnixNano(),
	)
	return wrapError(err)
}

// InsertBrandingAt inserts a branding_revisions row at an exact created_at, as a revision
// of the project's branding.
func InsertBrandingAt(ctx context.Context, pool database.Pool, projectID, id string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("sqlite.InsertBrandingAt: expected *Pool, got %T", pool)
	}
	var brandingID string
	if err := p.sqlDB.QueryRowContext(ctx, createBrandingStmt, projectID, id, createdAt.UnixNano()).Scan(&brandingID); err != nil {
		return wrapError(err)
	}
	_, err := p.sqlDB.ExecContext(ctx, createBrandingRevisionStmt, projectID, id, brandingID, "{}", createdAt.UnixNano())
	return wrapError(err)
}

// InsertUserPasswordAt inserts a user_passwords row at an exact created_at.
// SetUserPassword never accepts a caller-supplied created_at, so a test that
// needs a newest password the clock has not reached yet has to write the row
// itself.
func InsertUserPasswordAt(ctx context.Context, pool database.Pool, projectID, id, userID, encodedHash string, createdAt time.Time) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("sqlite.InsertUserPasswordAt: expected *Pool, got %T", pool)
	}
	_, err := p.sqlDB.ExecContext(ctx,
		`INSERT INTO user_passwords (project_id, id, user_id, encoded_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		projectID, id, userID, encodedHash, createdAt.UnixNano(),
	)
	return wrapError(err)
}

// ReactivateUser sets a deactivated user back to active so stmttest can assert
// that authorization reads the user's status at check time (ADR 053 §4). There
// is no product statement that reactivates a user.
func ReactivateUser(ctx context.Context, pool database.Pool, projectID, userID string) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("sqlite.ReactivateUser: expected *Pool, got %T", pool)
	}
	_, err := p.sqlDB.ExecContext(ctx,
		`UPDATE users SET status = ?, updated_at = ? WHERE project_id = ? AND id = ?`,
		domain.UserStatusActive.String(), time.Now().UnixNano(), projectID, userID,
	)
	return err
}

// SetCatalogStatus sets an authz catalog's status so stmttest can stage a
// database with no active system catalog. No product statement retires a
// catalog without activating another.
func SetCatalogStatus(ctx context.Context, pool database.Pool, catalogID string, status domain.AuthzCatalogStatus) error {
	p, ok := pool.(*Pool)
	if !ok {
		return fmt.Errorf("sqlite.SetCatalogStatus: expected *Pool, got %T", pool)
	}
	_, err := p.sqlDB.ExecContext(ctx,
		`UPDATE authz_catalogs SET status = ? WHERE id = ?`,
		status.String(), catalogID,
	)
	return err
}

// GetJobByID reads one jobs row whatever its status. No product statement
// reads a settled job back, so Fail's retry and dead outcomes need it.
func GetJobByID(ctx context.Context, pool database.Pool, id string) (*domain.Job, error) {
	p, ok := pool.(*Pool)
	if !ok {
		return nil, fmt.Errorf("sqlite.GetJobByID: expected *Pool, got %T", pool)
	}
	return newJobStatements(db{sqlDB: p.sqlDB}).queryJob(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id)
}
