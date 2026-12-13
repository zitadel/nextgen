package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// The container runtime runs the launcher as a long-lived process instead of
// a Vercel function: an ECS task behind CloudFront and a load balancer, as
// the AWS test environment deploys it (docs/runbooks/aws-test.md).
// CLOUD_RUNTIME=container selects it; anything else, or nothing, is Vercel.
//
// A container differs from a function in what the launcher has to make up for:
//
//   - It keeps running between requests, so the server purges audit events,
//     drains due jobs and writes a request's audit event after the response
//     on its own. There is no cron job and so no CRON_SECRET: a secret would
//     hand the purge to a scheduler nobody runs.
//   - No platform tells it where it is served: NEXTGEN_SERVER_PUBLIC_BASE
//     names the origin and CLOUD_ENVIRONMENT the environment its telemetry
//     carries (deployment.environment.name), so a test environment never
//     shows up as production in the backend.
//   - Every container deploys like production: one database, migrated and
//     seeded before the new tasks start (a pre-deploy task running `launcher
//     migrate` and `launcher seed`), no preview databases, no production
//     branch to check, since the pipeline that deploys decides what runs.
//   - It serves the console itself, built into the binary, and talks to the
//     database directly with a pool sized for a process that serves many
//     requests at once.
const (
	runtimeVar     = "CLOUD_RUNTIME"
	environmentVar = "CLOUD_ENVIRONMENT"

	// containerRequestIDHeader is the request ID CloudFront sets on every
	// request it forwards and shows in its logs. CloudFront replaces one a
	// client sends.
	containerRequestIDHeader = "x-amz-cf-id"

	// containerPoolMaxConns bounds one task's database pool. A task serves
	// many requests at once and lives for days, where a function instance
	// serves a few; the database is reached directly, without PgBouncer.
	containerPoolMaxConns = "16"
)

// containerRuntime reports whether the launcher runs as a long-lived container.
func containerRuntime() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(runtimeVar)), "container")
}

// deploymentEnv is the environment the launcher deploys: Vercel's
// VERCEL_ENV, empty for a local run, and production for a container, which
// has one database and migrates it in place.
func deploymentEnv() string {
	if containerRuntime() {
		return "production"
	}
	return os.Getenv("VERCEL_ENV")
}

// environmentName is the name telemetry and the logs give the environment:
// CLOUD_ENVIRONMENT when set, else env.
func environmentName(env string) string {
	if name := strings.TrimSpace(os.Getenv(environmentVar)); name != "" {
		return name
	}
	return env
}

// cloudRegion is the region the process runs in: Vercel's function region,
// else the AWS region an ECS task is told about.
func cloudRegion() string {
	if region := os.Getenv("VERCEL_REGION"); region != "" {
		return region
	}
	return os.Getenv("AWS_REGION")
}

// checkContainer refuses a container configuration the server would run
// wrong with: no origin to build links from, no environment name, or a cron
// secret that would stop the server's own purge and job drain.
func checkContainer() error {
	if os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE") == "" {
		return errors.New("NEXTGEN_SERVER_PUBLIC_BASE must be set for a container: no platform tells it the origin it is served at")
	}
	if strings.TrimSpace(os.Getenv(environmentVar)) == "" {
		return fmt.Errorf("%s must be set for a container, such as aws-test: telemetry would otherwise call it production", environmentVar)
	}
	if os.Getenv("CRON_SECRET") != "" {
		return errors.New("CRON_SECRET must not be set for a container: it hands the audit event purge and the job drain to a cron job, and a container runs both itself")
	}
	return nil
}

// poolParams are the pgx parameters the serving URL gets: servingParams,
// with a container's larger pool.
func poolParams() []struct{ key, value string } {
	if !containerRuntime() {
		return servingParams
	}
	params := make([]struct{ key, value string }, 0, len(servingParams))
	for _, param := range servingParams {
		if param.key == "pool_max_conns" {
			param.value = containerPoolMaxConns
		}
		params = append(params, param)
	}
	return params
}
