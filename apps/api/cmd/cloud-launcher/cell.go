package main

import (
	"fmt"
	"os"
	"strings"
)

// buildCell names the project cell this launcher serves (cell POC,
// internal/cell), stamped in by build-launcher.sh from NEXTGEN_CELL. Empty
// for the control plane and for every build outside the POC.
var buildCell string

// applyCell points a cell build at its own databases: CLOUD_<CELL>_DATABASE_URL
// and CLOUD_<CELL>_MIGRATOR_DATABASE_URL replace the deployment's
// CLOUD_DATABASE_URL and CLOUD_MIGRATOR_DATABASE_URL for migrate, seed and
// serve alike, and the server learns it is that cell.
func applyCell() error {
	id := strings.TrimSpace(buildCell)
	if id == "" {
		return nil
	}
	upper := strings.ToUpper(id)
	for target, source := range map[string]string{
		databaseURLVar:         "CLOUD_" + upper + "_DATABASE_URL",
		migratorDatabaseURLVar: "CLOUD_" + upper + "_MIGRATOR_DATABASE_URL",
	} {
		v := os.Getenv(source)
		if v == "" {
			return fmt.Errorf("cell %s: %s is not set", id, source)
		}
		if err := os.Setenv(target, v); err != nil {
			return err
		}
	}
	if err := os.Setenv("NEXTGEN_CELL_ID", id); err != nil {
		return err
	}
	// A cell places no projects in other cells.
	return os.Unsetenv("NEXTGEN_CELLS")
}
