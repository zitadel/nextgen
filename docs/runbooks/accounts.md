# Runbook: accounts and access for the hosted cloud

> **Decision:** [ADR 100](../adrs/100-hosted-cloud-platform.md)
> **Infrastructure:** [cloud runbook](cloud.md)

Google Workspace is the list of people. Every tool that offers Google sign-in
uses it, so suspending a Workspace account closes most doors at once. The
rest is this page.

## Tools

| Tool | What for | Our account | Sign-in | Data region |
|---|---|---|---|---|
| Vercel | compute, CDN, WAF, DNS for zitadel.org and zitadel.ai | team `zitadel` (Pro), project `cloud` | Google | functions in `fra1` (server) and the project's regions; edge worldwide |
| GitHub | source, CI, releases | org `zitadel`, repository `zitadel/nextgen` | personal account, 2FA required | US |
| PlanetScale | Postgres | org `zitadel`, databases `production` and `preview` | Google | AWS `eu-central-1` |
| Axiom | logs, traces, metrics, events | org `zitadel-rsru` | Google | EU (`eu-central-1`) |
| incident.io | paging, incidents, status page | — | Google or Slack | see its DPA |
| Slack | chat, alerts, incident channels | — | Google | see its DPA |
| 1Password | master keys, root admins, tokens | — | its own account key; never Google | see its DPA |
| Mixpanel | product analytics (paused) | EU project | Google | EU |
| Stripe, HubSpot | billing, CRM (mocks until ADR 084 goes live) | — | Google | see their DPAs |

This table is also the list of subprocessors the hosted cloud gives a
customer who asks; fill each "see its DPA" from the signed agreement before
the first one does.

## Break-glass

Google sign-in everywhere means a locked Workspace locks every tool.

- Each tool above that takes Google sign-in keeps one owner account with a
  login that does not go through Google (email and password plus a hardware
  key), its credentials in 1Password.
- 1Password itself never signs in through Google, so it stays reachable when
  Workspace is not.
- The zitadel.com zone holds Workspace's mail records, the recovery channel
  for every Google account; it stays on Google Cloud DNS, apart from Vercel.

## Joining

1. Workspace account, then Slack.
2. GitHub: invite the person's account to the `zitadel` org.
3. Vercel: invite to the team with the narrowest role that does the job;
   Owner only for whoever manages billing, domains and the firewall.
4. PlanetScale, Axiom, incident.io: invite with their Workspace address.
5. 1Password: add to the vaults the role needs, never the master keys' vault
   by default.

## Leaving

1. Suspend the Workspace account. Google sign-in stops at once for Vercel,
   PlanetScale, Axiom, Slack and incident.io.
2. Remove the person from the GitHub org and the Vercel team. Neither depends
   on Google: their sessions outlive the suspension.
3. Remove them from 1Password, and rotate every secret in the vaults they
   could read (next section).
4. Remove them from incident.io's on-call schedule.

## Rotating secrets

Rotate each of these once a year and whenever someone who could read it
leaves.

| Secret | Where it lives | How |
|---|---|---|
| Master keys | 1Password, Vercel | [Rotating the master key](cloud.md#rotating-the-master-key) |
| Database roles' passwords | PlanetScale, Vercel (`CLOUD_DATABASE_URL`, `CLOUD_MIGRATOR_DATABASE_URL`), GitHub (`CLOUD_PREVIEW_MIGRATOR_DATABASE_URL`) | reset the role's password in PlanetScale, replace the variables, redeploy |
| `CRON_SECRET` | 1Password, Vercel | `openssl rand -hex 32`, replace both environments' values, redeploy |
| Axiom ingest tokens | 1Password, Vercel (`OTEL_EXPORTER_OTLP_HEADERS`, `PLANETSCALE_METRICS_OTLP_HEADERS`), the drains, GitHub (`AXIOM_CI_TOKEN`) | make a new token with the same datasets, replace every use, then delete the old one in Axiom |
| PlanetScale service token | 1Password, Vercel (`PLANETSCALE_SERVICE_TOKEN_ID`, `PLANETSCALE_SERVICE_TOKEN`) | new token with only `read_metrics_endpoints`, replace, delete the old one |
| Root admins' passwords | 1Password | `setup-secrets.sh --force --new-admin <environment>` ([master keys and root admins](cloud.md#2-master-keys-and-root-admins)) |
