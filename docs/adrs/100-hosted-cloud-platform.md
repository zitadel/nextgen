# ADR 100: The Hosted Cloud Runs on Six Managed Services

> **Status:** Accepted
> **Date:** 2026-12-11
> **Context:** In December 2026 the hosted cloud tried Datadog, Sentry,
> CockroachDB, Spanner, Cloud Run and AWS Aurora with OpenTofu, and dropped
> each of them. What is left already runs production; this record names it,
> says what each piece is for, and says when to look again, so the next
> choice starts from it instead of from scratch.
> **Related:** [architecture overview](../design/cloud/architecture.md),
> [ADR 078](078-abuse-prevention-in-layers.md) (the edge),
> [ADR 080](080-incoming-trace-context.md) (traces),
> [ADR 084](084-hosted-cloud-business-systems.md) (Stripe and HubSpot),
> [ADR 096](096-shared-analytics-identifier.md) (`user_hash`),
> the [cloud runbook](../runbooks/cloud.md) and the
> [accounts runbook](../runbooks/accounts.md)

## Context

- The hosted cloud is one Vercel project, `cloud`, built from this
  repository's `vercel.json`: the Go server in `fra1`, in a container, the console, the docs,
  the website, `cloud-functions` and two static services. Its database is
  PlanetScale Postgres in AWS `eu-central-1`.
- The team is small and builds with agents. Every tool is one more sign-in,
  bill, data processor and runbook.
- nextgen is before 1.0: a choice here can be undone without a migration
  path for customers.
- This record covers the nextgen cloud only, not the current ZITADEL Cloud.

## Decision

### 1. One tool per job

| Job | Tool |
|---|---|
| Compute, one always-on daemon for background jobs, CDN, WAF, bot checks, cron | Vercel (Pro) |
| Source, CI, releases | GitHub (Actions, merge queue, Changesets) |
| Database | PlanetScale Postgres |
| Logs, traces, metrics, business and product events | Axiom (EU) |
| Alerts, on-call, status page | incident.io |
| People, sign-in, chat | Google Workspace, Slack |
| Secrets | 1Password, plus Vercel's and GitHub's secret stores for the values a deployment or workflow reads |

Stripe (billing), HubSpot (CRM) and Mixpanel (product analytics, paused)
hold data but run nothing of ours. A new vendor needs a job none of these
can do.

### 2. Managed only

No VMs, clusters, NAT gateways, Static IPs or private links. If a vendor
cannot run it for us, we do not run it.

### 3. Config in the repository, the rest in a runbook

What changes with code lives in the repository: `vercel.json`, the
workflows, the launcher. The few long-lived pieces (PlanetScale servers and
roles, drains, firewall rules, Axiom monitors) are made by hand and written
down in the [cloud runbook](../runbooks/cloud.md). No Terraform or OpenTofu
until we create the same thing more than about once a month.

### 4. Axiom is the one store for signals

- Everything the system emits goes to Axiom: the server's traces and
  metrics over OTLP, Vercel's log, trace, Speed Insights and Web Analytics
  drains, PlanetScale's metrics, CI traces.
- Vercel Observability, on its free tier, is the first look in the
  dashboard, never the record.
- Errors are `ERROR` lines in Axiom with their stack and commit, and Axiom
  monitors alert on them. There is no error tracker.
- Axiom monitors notify incident.io, which pages and runs the incident's
  Slack channel; lower severities post to Slack without paging.

### 5. Axiom is also the light data warehouse

- Product events (today relayed to Mixpanel) and Stripe and HubSpot events
  (once [ADR 084](084-hosted-cloud-business-systems.md)'s adapters are live)
  go to Axiom through `cloud-functions`, which applies an allowlist: ids,
  types, amounts, plans, stages, never names or emails.
- A daily snapshot of each team's state (projects, plan, Stripe customer,
  HubSpot company) gives the events and the logs one table to join on.
- The join keys are `project_id`, `team_id` and a keyed `user_hash`. They
  become attributes of every server span and log line.
- Axiom holds a derived copy. Stripe and HubSpot stay the systems of record,
  and the copy can be rebuilt from them.

### 6. Telemetry carries ids, not people

Ids, not names or emails. Vercel's drained log lines carry the client's IP
address, location and user agent; that dataset gets the shortest retention.
`user_hash` is an unkeyed SHA-256 today ([ADR 096](096-shared-analytics-identifier.md));
it becomes a keyed hash before Axiom joins on it.

### 7. People sign in with Google

Google Workspace is the list of people. Every tool that offers Google
sign-in uses it; GitHub uses personal accounts with 2FA. Each vendor keeps
one owner with a login that does not go through Google, for the day
Workspace is locked. The [accounts runbook](../runbooks/accounts.md) holds
the list, the break-glass logins and offboarding.

## When to look again

| Out of the platform | Look again when |
|---|---|
| An error tracker (Sentry) | We need an issue workflow (assign, resolve, regressions), or browser errors the console cannot report to Axiom |
| Mixpanel | We miss its funnel and retention screens after a month of product events in Axiom |
| Terraform or OpenTofu | We create the same infrastructure more than about once a month, routine cells for example |
| Static IPs, private links | A database vendor requires an IP allowlist |
| Vercel Observability Plus | We want Vercel's own queries or alerts |
| SAML or SCIM for Vercel and GitHub | Offboarding by hand stops being a five-minute task |
| The Go server off Vercel | Long-running processes, processing in Switzerland, more than about 100 million requests a month, or Vercel's limits (a container stops after 5 idle minutes, containers and daemons are in beta) cost more than a move |
| A second cloud | Never for hosting itself: the self-hosted server is the exit path |

## Consequences

### Positive

- Six services to know, bill and list as subprocessors; one query language
  for every question about the system or a customer.
- Claude builds the dashboards, monitors and reports in Axiom, or as an
  artifact for a one-off question, from the same datasets.
- Nothing to patch, scale or keep running at night but our own code.

### Negative / Risks

- Vercel is the edge, the compute and the path every signal takes. A Vercel
  outage is also an observability outage; an external probe and Axiom
  "no data" monitors are the answer, not a second platform.
- Axiom has no issue workflow. An error that repeats is a monitor, not a
  ticket someone owns.
- Google sign-in everywhere ties every tool to Workspace; the break-glass
  logins are the mitigation.
- The business-event copy in Axiom is only as good as its allowlist and its
  snapshot; neither exists yet.

## Rejected alternatives

- **Datadog:** the most complete product, priced per host, series and GB at a
  level the team would not pay (December 2026).
- **Sentry for traces and logs:** takes no OTLP metrics and drops span
  events; as an error tracker it is deferred, see above.
- **AWS Aurora with OpenTofu:** credits paid for it, but it brought Static
  IPs, private links and a second infrastructure language for a database
  PlanetScale runs without them. Removed in #3955.
- **CockroachDB, Spanner, Cloud Run:** tried for multi-region in December
  2026; the cells design on Postgres replaced them.
- **The whole cloud on Google Cloud** (Cloud Run, Cloud SQL, a global load
  balancer, OpenTofu): ran as previews and a staging beside Vercel from 15 to
  23 December 2026, with production prepared but never created. It worked, but
  doubled every build and brought four projects, a release process and
  infrastructure code for what Vercel and PlanetScale already run. Added in
  #4055 and #4057, removed again on 23 December.
- **A data warehouse (BigQuery, Snowflake):** an ETL job and a second query
  language for questions Axiom and Stripe answer at our size.

## Amendment (2026-12-23): the Go server runs in a container

The Go server moves from Vercel's Go runtime to its container runtime, and an
always-on Vercel Daemon runs the background jobs from the same image with the
argument `daemon`. Vercel stays the platform.

- **Why.** The Go runtime pauses an instance once no request is in flight.
  Work left after a response waits for the instance's next request, so
  background jobs, audit writes and telemetry each needed a workaround, and
  1,610 telemetry flushes still failed in four days of production. Both runtimes
  signal a stop. In four preview deployments the container kept working after its
  responses, shut down cleanly 275 of 275 times and served 24 slow requests at
  once in one instance where the Go runtime started 13 to 20.
- **What it costs.** A container has one vCPU where the Go function had two,
  so a burst of 24 database requests took about 0.1 s longer. A container is
  billed for memory until it stops, 5 idle minutes after its last request.
- **Traces in Vercel.** An instance can hand its spans to a collector Vercel
  runs inside it, so one trace in Vercel reaches from the edge to the database,
  and the Trace Drain still brings it to Axiom. Vercel documents the collector
  for daemons only; in a container we found it on `localhost:4318`. Previews
  use it. Production follows when its own traces endpoint is removed.
- **What stays.** Vercel Cron still calls `/cron/jobs` every minute, as the
  fallback for the daemon.
- **Look again** when containers or daemons leave beta, or if Vercel drops
  either. The image also runs outside Vercel.
