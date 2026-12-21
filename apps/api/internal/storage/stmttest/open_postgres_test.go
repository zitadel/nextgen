//go:build postgres_integration

package stmttest

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dbtest"
	"github.com/zitadel/nextgen/internal/storage/dialect/postgres"
)

func init() {
	registerDialect(
		"postgres",
		dbtest.Postgres,
		func(ctx context.Context, pool dbtest.Pool, ids []string, createdAt time.Time) error {
			return postgres.SeedProjectsTiedAt(ctx, pool, ids, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, teamID string) error {
			return postgres.HardDeleteTeam(ctx, pool, projectID, teamID)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, url string, objectType *string, createdAt time.Time) error {
			return postgres.InsertJSONSchemaAt(ctx, pool, projectID, url, objectType, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, id, name string, createdAt time.Time) error {
			return postgres.InsertFlowDefinitionAt(ctx, pool, projectID, id, name, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, id string, createdAt time.Time) error {
			return postgres.InsertBrandingAt(ctx, pool, projectID, id, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, id, userID, encodedHash string, createdAt time.Time) error {
			return postgres.InsertUserPasswordAt(ctx, pool, projectID, id, userID, encodedHash, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, userID string) error {
			return postgres.ReactivateUser(ctx, pool, projectID, userID)
		},
		func(ctx context.Context, pool dbtest.Pool, catalogID string, status domain.AuthzCatalogStatus) error {
			return postgres.SetCatalogStatus(ctx, pool, catalogID, status)
		},
		func(ctx context.Context, pool dbtest.Pool, id string) (*domain.Job, error) {
			return postgres.GetJobByID(ctx, pool, id)
		},
		postgres.SchemaColumnNullability(),
		func(ctx context.Context, pool dbtest.Pool) (map[string]map[string]bool, error) {
			return postgres.LiveColumnNullability(ctx, pool)
		},
	)
}
