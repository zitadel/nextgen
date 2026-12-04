package main

import "os"

// cockroachDatabaseURLVar names a CockroachDB cluster that a preview serves
// from instead of its PlanetScale preview database (CockroachDB POC). It is
// meant to be set only for the POC branch, so no other deployment changes.
// The preview then migrates, seeds and serves on the database the URL names:
// no per-branch database is created, stamped or dropped, the pooler check is
// skipped (CockroachDB Cloud has no PgBouncer in front), and seeding takes no
// advisory lock.
const cockroachDatabaseURLVar = "CLOUD_CRDB_DATABASE_URL"

// cockroachGCPDatabaseURLVar names a second POC cluster, on GCP. It is used
// instead of [cockroachDatabaseURLVar] only while [cockroachClusterVar] is
// "gcp", so the preview can move between the two clusters without losing
// either URL. ZITADEL_CRDB_REGIONS must name the regions of the cluster in
// use.
const cockroachGCPDatabaseURLVar = "CLOUD_CRDB_GCP_DATABASE_URL"

// cockroachClusterVar picks the POC cluster: "gcp" for
// [cockroachGCPDatabaseURLVar], anything else for [cockroachDatabaseURLVar].
const cockroachClusterVar = "CLOUD_CRDB_CLUSTER"

// cockroachOverride returns the CockroachDB URL for a preview, or "" when the
// deployment uses PlanetScale as usual. Production never takes the override.
func cockroachOverride(env string) string {
	if env != "preview" {
		return ""
	}
	if os.Getenv(cockroachClusterVar) == "gcp" {
		return os.Getenv(cockroachGCPDatabaseURLVar)
	}
	return os.Getenv(cockroachDatabaseURLVar)
}
