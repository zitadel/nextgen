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
// trip from iad1 and cle1 (measured with the probe's ping), and the preview
// stays on this cluster.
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
	var dsn string
	switch os.Getenv(cockroachClusterVar) {
	case "gcp":
		dsn = os.Getenv(cockroachGCPDatabaseURLVar)
	case "super":
		dsn = os.Getenv(cockroachSuperDatabaseURLVar)
	default:
		dsn = os.Getenv(cockroachDatabaseURLVar)
	}
	return withCockroachDatabase(dsn, os.Getenv(cockroachDatabaseVar))
}

// cockroachDatabaseVar names the database of the cluster a preview serves
// from, in place of the one its URL names. The clean CockroachDB start
// (2026-12-06) made a database of its own, created once by hand with its
// regions, so that switching the preview between it and the old one is this
// variable alone. Empty keeps the URL's database.
const cockroachDatabaseVar = "CLOUD_CRDB_DATABASE"

// withCockroachDatabase points dsn at the database name, keeping the rest of
// the URL. A URL it cannot read is returned as it is, for the connection to
// report.
func withCockroachDatabase(dsn, name string) string {
	if dsn == "" || name == "" {
		return dsn
	}
	moved, err := withDatabase(dsn, name)
	if err != nil {
		return dsn
	}
	return moved
}
