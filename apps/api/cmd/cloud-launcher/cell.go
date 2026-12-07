package main

import (
	"fmt"
	"os"
	"strings"
)

// buildCell names the project cell this launcher serves (cell POC,
// internal/cell), stamped in by build-launcher.sh from NEXTGEN_CELL: on
// Vercel every service of a project shares its environment, so the build is
// what tells them apart. Empty for the control plane, for every build outside
// the POC, and for an image a container platform runs as any cell.
var buildCell string

// cellID is the cell this launcher serves: the stamped one, else
// NEXTGEN_CELL_ID at runtime, so one image serves every cell where each
// service has its own environment (Cloud Run).
func cellID() string {
	if id := strings.TrimSpace(buildCell); id != "" {
		return id
	}
	return strings.TrimSpace(os.Getenv("NEXTGEN_CELL_ID"))
}

// applyCell points a cell build at its own databases: CLOUD_<CELL>_DATABASE_URL
// and CLOUD_<CELL>_MIGRATOR_DATABASE_URL replace the deployment's
// CLOUD_DATABASE_URL and CLOUD_MIGRATOR_DATABASE_URL for migrate, seed and
// serve alike, and the server learns it is that cell.
//
// A cell named at runtime may instead set CLOUD_DATABASE_URL and
// CLOUD_MIGRATOR_DATABASE_URL itself, its service's environment being its own.
func applyCell() error {
	id := cellID()
	if id == "" {
		return nil
	}
	upper := strings.ToUpper(id)
	for target, source := range map[string]string{
		databaseURLVar:         "CLOUD_" + upper + "_DATABASE_URL",
		migratorDatabaseURLVar: "CLOUD_" + upper + "_MIGRATOR_DATABASE_URL",
	} {
		v := os.Getenv(source)
		if v == "" && buildCell == "" {
			continue
		}
		if v == "" {
			return fmt.Errorf("cell %s: %s is not set", id, source)
		}
		if err := os.Setenv(target, v); err != nil {
			return err
		}
	}
	// The global control plane mode: CLOUD_<CELL>_PLATFORM_DSN is the
	// cell's region's copy of the control plane's database, which the
	// services of one Vercel project cannot each name under the server's
	// own variable. A service with its own environment sets
	// NEXTGEN_CELL_PLATFORM_DSN directly.
	if v := os.Getenv("CLOUD_" + upper + "_PLATFORM_DSN"); v != "" {
		if err := os.Setenv("NEXTGEN_CELL_PLATFORM_DSN", v); err != nil {
			return err
		}
	}
	if err := os.Setenv("NEXTGEN_CELL_ID", id); err != nil {
		return err
	}
	// A cell places no projects in other cells.
	return os.Unsetenv("NEXTGEN_CELLS")
}

// setCellDirectory names the database of the cell POC's own tables: the
// control plane's project directory, a cell's placement copy and shared
// cache (internal/cell). It is the deployment's database, the direct URL for
// launcher migrate (which creates the tables) and the pooled one for the
// function. Nothing outside a cell deployment.
func setCellDirectory(dsn string) error {
	if cellID() == "" && os.Getenv("NEXTGEN_CELLS") == "" {
		return nil
	}
	return os.Setenv("NEXTGEN_CELL_DIRECTORY_DSN", dsn)
}
