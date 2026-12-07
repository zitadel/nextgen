package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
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
	t.Setenv("NEXTGEN_CELLS", "eu1,us1")
	if err := applyCell(); err == nil || errors.Is(err, errCellNotProvisioned) {
		t.Fatalf("a stamped cell the deployment names started without its database: %v", err)
	}
}

// TestACellTheDeploymentDoesNotSetUpAnswers503: a cell in vercel.json whose
// databases do not exist yet, and which the control plane places nothing
// in, must not fail every deployment of the project.
func TestACellTheDeploymentDoesNotSetUpAnswers503(t *testing.T) {
	prev := buildCell
	buildCell = "ap1"
	t.Cleanup(func() { buildCell = prev })
	t.Setenv("NEXTGEN_CELL_ID", "")
	t.Setenv("CLOUD_AP1_DATABASE_URL", "")
	t.Setenv("CLOUD_AP1_MIGRATOR_DATABASE_URL", "")
	t.Setenv("NEXTGEN_CELLS", "eu1,us1")
	if err := applyCell(); !errors.Is(err, errCellNotProvisioned) {
		t.Fatalf("err = %v", err)
	}
	w := httptest.NewRecorder()
	notProvisionedHandler(`{"code":"cell.not_provisioned"}`).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/flows", nil))
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d, cache %q", w.Code, w.Header().Get("Cache-Control"))
	}

	t.Setenv("NEXTGEN_CELLS", "eu1,us1,ap1")
	if err := applyCell(); err == nil || errors.Is(err, errCellNotProvisioned) {
		t.Fatalf("a named cell without its database: %v", err)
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

// TestAStampedCellReadsItsOwnPlatformCopy: in the global control plane mode
// the services of one Vercel project share CLOUD_<CELL>_PLATFORM_DSN names;
// each cell takes its own region's copy.
func TestAStampedCellReadsItsOwnPlatformCopy(t *testing.T) {
	prev := buildCell
	buildCell = "us1"
	t.Cleanup(func() { buildCell = prev })
	t.Setenv("NEXTGEN_CELL_ID", "")
	t.Setenv("CLOUD_US1_DATABASE_URL", "postgres://us1")
	t.Setenv("CLOUD_US1_MIGRATOR_DATABASE_URL", "postgres://us1-direct")
	t.Setenv("CLOUD_US1_PLATFORM_DSN", "postgres://cp-copy-us")
	t.Setenv("NEXTGEN_CELL_PLATFORM_DSN", "")
	if err := applyCell(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("NEXTGEN_CELL_PLATFORM_DSN"); got != "postgres://cp-copy-us" {
		t.Fatalf("platform copy = %q", got)
	}
}
