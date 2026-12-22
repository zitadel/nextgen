//go:build sqlite_integration

package stmttest

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dbtest"
	"github.com/zitadel/nextgen/internal/storage/dialect/sqlite"
)

func init() {
	registerDialect(
		"sqlite",
		dbtest.SQLite,
		func(ctx context.Context, pool dbtest.Pool, ids []string, createdAt time.Time) error {
			return sqlite.SeedProjectsTiedAt(ctx, pool, ids, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, teamID string) error {
			return sqlite.HardDeleteTeam(ctx, pool, projectID, teamID)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, url string, objectType *string, createdAt time.Time) error {
			return sqlite.InsertJSONSchemaAt(ctx, pool, projectID, url, objectType, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, id, name string, createdAt time.Time) error {
			return sqlite.InsertFlowDefinitionAt(ctx, pool, projectID, id, name, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, id string, createdAt time.Time) error {
			return sqlite.InsertBrandingAt(ctx, pool, projectID, id, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, id, userID, encodedHash string, createdAt time.Time) error {
			return sqlite.InsertUserPasswordAt(ctx, pool, projectID, id, userID, encodedHash, createdAt)
		},
		func(ctx context.Context, pool dbtest.Pool, projectID, userID string) error {
			return sqlite.ReactivateUser(ctx, pool, projectID, userID)
		},
		func(ctx context.Context, pool dbtest.Pool, catalogID string, status domain.AuthzCatalogStatus) error {
			return sqlite.SetCatalogStatus(ctx, pool, catalogID, status)
		},
		func(ctx context.Context, pool dbtest.Pool, id string) (*domain.Job, error) {
			return sqlite.GetJobByID(ctx, pool, id)
		},
		sqlite.SchemaColumnNullability(),
		func(ctx context.Context, pool dbtest.Pool) (map[string]map[string]bool, error) {
			return sqlite.LiveColumnNullability(ctx, pool)
		},
	)
}
