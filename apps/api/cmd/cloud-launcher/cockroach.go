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

// cockroachGCPDatabaseURLVar names a second POC cluster, on GCP (now the
// six-region US and EU cluster, for comparison with AWS). It is used
// instead of [cockroachDatabaseURLVar] only while [cockroachClusterVar] is
// "gcp", so the preview can move between the two clusters without losing
// either URL. ZITADEL_CRDB_REGIONS must name the regions of the cluster in
// use.
const cockroachGCPDatabaseURLVar = "CLOUD_CRDB_GCP_DATABASE_URL"

// cockroachSuperDatabaseURLVar names the AWS cluster that groups its regions
// into super regions: six regions, US and EU (earlier nine, with Asia
// Pacific). It is used while [cockroachClusterVar] is "super". Vercel's US
// functions run in AWS, so a GCP cluster adds about 20 ms to every SQL round
// trip from iad1 and cle1 (measured with the probe's ping). The preview
// moves to the GCP cluster now and then, to compare the two once settled.
const cockroachSuperDatabaseURLVar = "CLOUD_CRDB_SUPER_DATABASE_URL"

// cockroachClusterVar picks the POC cluster: "gcp" for
// [cockroachGCPDatabaseURLVar], "super" for [cockroachSuperDatabaseURLVar],
// anything else for [cockroachDatabaseURLVar].
const cockroachClusterVar = "CLOUD_CRDB_CLUSTER"

// cockroachOverride returns the CockroachDB URL for a preview, or "" when the
// deployment uses PlanetScale as usual. Production never takes the override.
func cockroachOverride(env string) string {
	if env != "preview" {
		return ""
	}
	switch os.Getenv(cockroachClusterVar) {
	case "gcp":
		return os.Getenv(cockroachGCPDatabaseURLVar)
	case "super":
		return os.Getenv(cockroachSuperDatabaseURLVar)
	}
	return os.Getenv(cockroachDatabaseURLVar)
}
