package cell

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// migrateLockKey names the advisory lock Migrate holds: the builds of one
// branch's services (control plane, each cell) may migrate one database at
// the same time.
const migrateLockKey = "zitadel_nextgen.cell_migrate"

// Migrate creates the cell tables in the database NEXTGEN_CELL_DIRECTORY_DSN
// names: the directory and its feed head on a control plane, the placement
// copy and the shared cache on a cell. The server's migrate command runs it
// with the database migrations, at deploy and never when a request opens a
// pool, so a start writes nothing and a failed migration fails the deploy.
// Every statement is idempotent; one transaction under an advisory lock
// applies them, so two migrators never race on CREATE ... IF NOT EXISTS.
// Outside a cell deployment, or without the DSN, it does nothing.
func Migrate(ctx context.Context) error {
	return migrate(ctx, Load())
}

func migrate(ctx context.Context, cfg Config) error {
	var steps []string
	if cfg.IsControlPlane() {
		steps = append(steps, directoryDDL)
	}
	if cfg.IsCell() {
		steps = append(steps, placementsDDL, cacheDDL)
	}
	if cfg.Directory == "" || len(steps) == 0 {
		return nil
	}
	pool, err := openPool(ctx, cfg.Directory)
	if err != nil {
		return fmt.Errorf("cell migrate: %w", err)
	}
	defer pool.Close()
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, migrateLockKey); err != nil {
			return fmt.Errorf("lock: %w", err)
		}
		if _, err := tx.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS zitadel_nextgen`); err != nil {
			return fmt.Errorf("schema: %w", err)
		}
		for _, ddl := range steps {
			if _, err := tx.Exec(ctx, ddl); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("cell migrate: %w", err)
	}
	return nil
}
