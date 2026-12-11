# Hosted cloud architecture

The hosted cloud is a handful of managed services, each with one job.
PlanetScale, Stripe and HubSpot hold the records. Axiom holds a copy of
everything that happens, keyed by the same ids, so one query can follow a
customer from their bill to their errors. Nothing runs on servers we operate.
The decisions behind this are in
[ADR 100](../../adrs/100-hosted-cloud-platform.md); how to operate it is in
the [cloud runbook](../../runbooks/cloud.md).

## What each tool does

| Tool | Its job | The data it owns |
| --- | --- | --- |
| **Vercel** | Runs everything: the Go server, console, website, docs and cloud functions. Also the CDN, firewall, bot checks and DNS for product domains | Deployments and their settings |
| **GitHub** | Code, CI and releases. A push starts every deploy | Source and release history |
| **PlanetScale Postgres** (EU) | The product's database | The record of projects, teams, users, sessions and their config |
| **Axiom** (EU) | The one place to look: logs, traces and metrics today, business and product events later. Dashboards and monitors live here | A queryable copy, never the record |
| **incident.io** | Turns Axiom alerts into pages, incident channels and the status page | Incidents and on-call |
| **Stripe** | Billing | Subscriptions and invoices |
| **HubSpot** | CRM | Companies, contacts and deals |
| **Google Workspace** | Who works here; sign-in to every tool that offers it | People |
| **Slack** | Where alerts and incidents reach people | Conversations |
| **1Password** | Master keys and root credentials | Secrets |

## How it fits together

```mermaid
flowchart LR
  user([Browser, SDK, CLI]) --> edge[Vercel edge<br/>firewall, bot check]
  edge --> services[Vercel services<br/>server, console, website,<br/>docs, cloud-functions]
  services --> db[(PlanetScale<br/>Postgres)]
  gh[GitHub] -- push --> build[Vercel build<br/>migrate, deploy]
  build --> db
  build --> services
  services -- OTLP, drains --> axiom[(Axiom)]
  db -- metrics --> axiom
  gh -- CI traces --> axiom
  stripe[Stripe] -. webhooks .-> fn[cloud-functions<br/>allowlist]
  hubspot[HubSpot] -. webhooks .-> fn
  fn -. business events .-> axiom
  axiom -- monitors --> inc[incident.io]
  axiom -- low severity --> slack[Slack]
  inc --> slack
```

- **Requests:** a browser, SDK or CLI hits Vercel's edge (firewall, bot
  check), which routes to a service. The services read and write PlanetScale.
- **Deploys:** a push runs CI on GitHub. Vercel builds, migrates the
  PlanetScale database and deploys.
- **Signals:** the server (over OTLP), Vercel's drains, PlanetScale's metrics
  and CI all write to Axiom. Axiom's monitors page through incident.io or post
  to Slack.
- **Business events (to do):** Stripe and HubSpot webhooks reach
  cloud-functions, which strips personal data and forwards them to Axiom. A
  daily snapshot adds each team's plan and ids.

## How the data ties together

Each record has one owner, and its ids travel with it. The server mints
project and team ids in PlanetScale. When an account is provisioned,
cloud-functions writes the team id into Stripe and HubSpot
([ADR 084](../../adrs/084-hosted-cloud-business-systems.md)). The server
stamps ids on its spans and log lines, and Axiom joins on them.

| Key | Minted by | Carried to |
| --- | --- | --- |
| `team_id` | The server, in PlanetScale | Stripe customer metadata, HubSpot, Axiom events |
| `project_id` | The server, in PlanetScale | Server spans and log lines, product events |
| `user_hash` | A keyed hash of the user id | Product events, so Axiom never holds names or emails |
| Trace id | The server, per request | That request's spans and log lines |
| Commit | GitHub | The Vercel deployment and the version on every span and line |

The keys are partial today. `project_id` is on some server lines, `team_id`
on none yet, and no business events flow. Stamping both ids on every span and
line is the first step. Until then, Axiom answers questions about the system,
not yet about customers.

## Left out

Datadog, Sentry, AWS and GCP hosting are gone, and Spanner is retired as a
database. Infrastructure as code waits until we create the same thing about
monthly. The self-hostable server is the way out of any vendor.
