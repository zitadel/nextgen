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

// migrate creates the cell tables in the database NEXTGEN_CELL_DIRECTORY_DSN
// names on a control plane: it moves the old directory onto the project
// registry (registryDDL), and makes the heartbeat and epoch cells read, and
// the cp_read_v1 views. On a cell, whose own database the variable
// names, it creates the queue of events for the control plane. The
// server's migrate
// command runs it with the database migrations, at deploy and never when a
// request opens a pool, so a start writes nothing and a failed migration
// fails the deploy.
// Every statement is idempotent; one transaction under an advisory lock
// applies them, so two migrators never race on CREATE ... IF NOT EXISTS.
// Without the DSN it does nothing.
// beforeMigrate runs before the server's database migrations. On a control
// plane it drops the cp_read_v1 views a control plane made at
// its last deploy: a view holds on to the columns of its table, so a
// migration that changes or drops one would fail. Migrate makes the views
// again after the migrations. Cells do not read the views yet, so the moment
// between costs nothing.
func beforeMigrate(ctx context.Context, cfg Config) error {
	if !cfg.IsControlPlane() || cfg.Directory == "" {
		return nil
	}
	pool, err := openPool(ctx, cfg.Directory)
	if err != nil {
		return fmt.Errorf("cell before migrate: %w", err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS cp_read_v1 CASCADE`); err != nil {
		return fmt.Errorf("cell before migrate: %w", err)
	}
	return nil
}

func migrate(ctx context.Context, cfg Config) error {
	if cfg.Directory == "" || !cfg.IsControlPlane() && !cfg.IsCell() {
		return nil
	}
	// The read views come last, after every table they cover exists (the
	// server's migrations ran first), and the grants of the cells' role after
	// them, so a table this deploy added is in no grant it is not listed in.
	steps := []string{registryDDL, heartbeatDDL, readViewsDDL, ReadContractGrants(ContractRole)}
	if cfg.IsCell() {
		// A cell's own database holds one cell table: the queue of events
		// for the control plane (events.go).
		steps = []string{outboxDDL}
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
