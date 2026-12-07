package main

import (
	"os"
	"testing"
)

// TestACellNamedAtRuntimeKeepsItsOwnDatabase: one image serves every cell
// where each service has its own environment (Cloud Run): NEXTGEN_CELL_ID
// names the cell and CLOUD_DATABASE_URL stays its database.
func TestACellNamedAtRuntimeKeepsItsOwnDatabase(t *testing.T) {
	prev := buildCell
	buildCell = ""
	t.Cleanup(func() { buildCell = prev })
	t.Setenv("NEXTGEN_CELL_ID", "us1")
	t.Setenv(databaseURLVar, "postgres://own")
	t.Setenv("NEXTGEN_CELLS", "eu1,us1")

	if err := applyCell(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(databaseURLVar); got != "postgres://own" {
		t.Fatalf("database = %q", got)
	}
	if got := os.Getenv("NEXTGEN_CELLS"); got != "" {
		t.Fatalf("a cell kept NEXTGEN_CELLS = %q", got)
	}
}

// TestAStampedCellNeedsItsNamedDatabases: on Vercel the services share one
// environment, so a stamped cell reads CLOUD_<CELL>_DATABASE_URL and fails
// without it rather than serving the shared database.
func TestAStampedCellNeedsItsNamedDatabases(t *testing.T) {
	prev := buildCell
	buildCell = "eu1"
	t.Cleanup(func() { buildCell = prev })
	t.Setenv("NEXTGEN_CELL_ID", "")
	t.Setenv("CLOUD_EU1_DATABASE_URL", "")
	if err := applyCell(); err == nil {
		t.Fatal("a stamped cell started without its database")
	}
}

func TestDeploymentEnvIsNotOnlyVercels(t *testing.T) {
	t.Setenv("VERCEL_ENV", "")
	t.Setenv("NEXTGEN_DEPLOYMENT_ENV", "production")
	if got := deploymentEnv(); got != "production" || !deployed(got) {
		t.Fatalf("deployment env = %q", got)
	}
	t.Setenv("NEXTGEN_DEPLOYMENT_ENV", "")
	t.Setenv("VERCEL_ENV", "preview")
	if got := deploymentEnv(); got != "preview" {
		t.Fatalf("Vercel's env = %q", got)
	}
}
