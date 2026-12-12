# Hosted cloud accounts and access

Use Google Workspace for sign-in wherever available
([ADR 100](../adrs/100-hosted-cloud-platform.md)). Manage infrastructure
in the [cloud runbook](cloud.md).

## Tools

| Tool | Account and purpose | Sign-in | Data region |
| --- | --- | --- | --- |
| Vercel | Team `zitadel` (Pro), project `cloud`. Hosting, WAF and DNS for zitadel.org and zitadel.ai | Google | Server in `fra1`, other functions in project regions, global edge |
| GitHub | `zitadel/nextgen`, source, CI and releases | Personal, 2FA required | US |
| PlanetScale | Org `zitadel`, Postgres `production` and `preview` | Google | AWS `eu-central-1` |
| Axiom | Org `zitadel-rsru`, telemetry | Google | EU (`eu-central-1`) |
| incident.io | On-call, incidents and status page | Google or Slack | See DPA |
| Slack | Chat and incident channels | Google | See DPA |
| 1Password | Master keys, root logins and tokens | Independent account key | See DPA |
| Mixpanel | Product analytics (paused) | Google | EU |
| Stripe, HubSpot | Billing and CRM ([mock adapters](../design/cloud/architecture.md#planned-integrations)) | Google | See DPAs |

Before sharing a subprocessor list, verify active processors and regions
against signed data processing agreements (DPAs).

## Break-glass

Keep one owner login independent of Google for each tool using Google
sign-in. Store the credentials in 1Password and use a hardware key.
Keep 1Password independent of Google. Workspace recovery relies on the
`zitadel.com` mail records, which stay on Google Cloud DNS.

## Joining

1. Create the Workspace account, then invite the person to Slack,
   PlanetScale, Axiom and incident.io with that address.
2. Invite their personal GitHub account to `zitadel`.
3. Grant the narrowest Vercel role. Reserve Owner for billing, domains
   and firewall administration.
4. Grant only required 1Password vaults. Exclude master keys by default.

## Leaving

1. Suspend Workspace. Existing vendor sessions can survive suspension.
2. Remove GitHub org, Vercel team and other vendor access. Remove the
   person from incident.io's on-call schedule.
3. Revoke 1Password access and [rotate exposed secrets](#rotating-secrets).

## Rotating secrets

Rotate annually and when someone with access leaves. Update 1Password and
all consumers. Verify replacements before retiring old tokens.

| Secret | Action |
| --- | --- |
| Master key | Follow the [rotation and re-wrap checks](cloud.md#rotating-the-master-key) for each environment |
| Database passwords | Reset in PlanetScale, update [both Vercel URLs](cloud.md#database) and affected [GitHub cleanup secrets](cloud.md#preview-cleanup), then redeploy |
| `CRON_SECRET` | Generate a separate `openssl rand -hex 32` per environment, update Vercel and redeploy |
| Axiom tokens | Match dataset scopes. Update [server and database headers](cloud.md#server-telemetry), drains and GitHub's `AXIOM_CI_TOKEN` as applicable |
| PlanetScale service token | Grant only `read_metrics_endpoints` and replace [both token variables](cloud.md#database-metrics) |
| Automation bypass | Regenerate in Vercel and replace the [GitHub secret](cloud.md#deployment-checks) |
| Root password | Existing accounts have no supported reset command yet. `--new-admin` only bootstraps [fresh databases](cloud.md#2-master-keys-and-root-admins) |
