# Hosted cloud architecture

One Vercel project serves the UI and API on the same origin. The Go server
owns identity data in PlanetScale Postgres. The hosted
console adds cloud features through a separate service that calls the same
API as other clients. Self-hosted builds omit that add-on.

```mermaid
flowchart LR
  client([Browser, SDK, CLI]) --> edge[Vercel edge]
  edge --> ui[Console, website, docs]
  edge --> staticFiles[Schemas, Go imports]
  edge --> api[Go server]
  edge --> fn[Cloud functions]
  fn -->|Session and teams| api
  api --> db[(PlanetScale Postgres)]
  jobs[Go server as daemon] -->|Background jobs| db
  build[Vercel build] -->|Migrate and seed| db
  edge -->|Drains| axiom[(Axiom)]
  api -->|OTLP| axiom
  jobs -->|OTLP| axiom
  fn -->|PlanetScale metrics| axiom
  gh[GitHub] -->|Push| build
  gh -->|CI| axiom
```

## Routing

The [rewrites](../../../vercel.json) match the Go host first and the
website last. Keep the server's runtime config ahead of the console SPA.
Unmatched paths reach the website's 404 without starting the Go server.

| Service | Requests |
| --- | --- |
| [`go-import`](../../../apps/cloud/go-import/) | All paths on [`go.zitadel.com`](../../runbooks/cloud.md#go-import-path) once attached |
| [`server`](../../../apps/api/cmd/cloud-launcher/) | `/api/*`, `/console/runtime.json`, health, CSP reports, server cron, IdP callbacks, OAuth and its discovery documents |
| [`console`](../../../apps/console/) | The rest of `/console/*`. Old `/ui/console/*` links redirect here with their query (307) |
| [`schemas`](../../runbooks/cloud.md#built-in-schemas) | Static `/schemas/v1/*` before the legacy schema API |
| [`cloud-functions`](../../../apps/cloud-functions/) | `/cloud/*` and the [Mixpanel relay](../../../apps/cloud-functions/src/telemetry.ts) at `/telemetry/mixpanel/*` |
| [`docs`](../../../apps/docs/) | `/docs` and everything under it, including assets, search, MCP and the examples' service worker |
| [`website`](../../../apps/website/) | Everything else, including `/`, `/changelog`, `/_next/*`, `/llms.txt` and shared favicons |

The server runs in a container that Vercel starts and stops with traffic.
Two pieces have no route. The `jobs` daemon is the same image, always on, for
[background work](../../runbooks/cloud.md#scheduled-jobs). The `database`
service exists for its build, which [migrates and seeds](../../runbooks/cloud.md#deploying).

Until 1.0 the server also accepts a fixed set of unprefixed API resources
with a `Deprecation` header. Add new resources only under `/api/v1`
([ADR 077](../../adrs/077-api-path-prefix.md)). Keep the
[route tests](../../../apps/api/cmd/cloud-launcher/main_test.go) and
[firewall](../../runbooks/cloud.md#4-firewall-rules) in sync.

## Trust and data

- The [console add-on](../../../apps/cloud-console/src/index.ts) calls
  `/cloud/api/*`. [Cloud functions](../../../apps/cloud-functions/src/request.ts)
  check the session cookie with Zitadel and require same-origin JSON writes.
  [Billing](../../../apps/cloud-functions/src/routes.ts) accepts only teams
  the caller administers. The widget uses BotID on Vercel previews only.
- Vercel sets common security headers across services. The console sets
  its CSP in `vercel.json`. The docs and website [hash inline scripts](csp-docs-and-website.md)
  at build time. The docs scope their mock worker to `/docs/`.
- `main` deploys to [production](../../runbooks/cloud.md#deploying). The Go
  server, its daemon and the database run in Frankfurt. Regional replicas would need a
  separate read path first. Previews share a dedicated cluster and
  credentials, with [one database per branch](../../runbooks/cloud.md#database).
- [Axiom](../../runbooks/cloud.md#observability-and-alerting) holds telemetry.
  Use request and trace IDs to follow a failure, then the commit to find the
  code. Project IDs appear on some logs. Customer-wide joins and paging
  are pending.

## Planned integrations

[Onboarding](../../../apps/cloud-functions/src/systems.ts) records proposed
Stripe and HubSpot calls without sending them. Production calls that require
either adapter return `503 cloud.not_live`. [ADR 084](../../adrs/084-hosted-cloud-business-systems.md)
covers the live adapters.

[ADR 100](../../adrs/100-hosted-cloud-platform.md) calls for an allowlisted
copy of business events in Axiom, linked by `team_id` and `project_id`.
Before joining product events, replace the [unkeyed user hash](../../adrs/096-shared-analytics-identifier.md)
with a keyed one. Keep names and emails out of the events.
