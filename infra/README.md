# infra

OpenTofu for where the hosted cloud's data lives: the Aurora PostgreSQL
databases on AWS and their Datadog monitoring. The app itself still deploys
from Vercel; Vercel's env vars point at the endpoints these roots output.
AWS staging, the app on ECS beside the preview databases, is the first step
of running the cloud on AWS ([below](#aws-staging)).

## Accounts

One AWS account per environment, members of the Zitadel organization. The
account is the boundary: IAM, quotas, blast radius and the bill.

| Account | What runs there |
| --- | --- |
| management | billing, the organization, its CloudTrail trail and the Cost and Usage Report for Datadog Cloud Cost (`aws/org`, `datadog/org`); nothing else |
| `nextgen-preview` | preview.zitadel.com and branch previews (one database per branch on shared clusters) |
| `nextgen-prod` | the hosted cloud at go-live |

Both members sit in the `nextgen` OU, whose SCPs allow only the regions we run
in, and in prod deny deleting clusters and turning off encryption or
CloudTrail.

## Layout

```text
infra/
  aws/
    modules/network       VPC and subnets per region
    modules/aurora        one Aurora cluster (global primary, secondary, or regional)
    modules/environment   cp global database + cells eu1 and us1, composed from the above
    modules/log-forwarder CloudWatch Logs groups -> Firehose -> Datadog logs, per region
    modules/app           the app beside the databases: zone, app secret, deploy role and parameter, per region:
    modules/app-region      subnets, regional NAT gateway, ECR, ECS cluster and service, load balancer, WAF, DNS
    bootstrap/            once per member account, by a person: state bucket, GitHub OIDC roles
    org/                  management account: organization CloudTrail trail -> S3 + Datadog,
                          CUR 2.0 export of the whole organization -> S3 (cost.tf)
    preview/, prod/       one root per account, same modules
  datadog/
    modules/aws-integration   the Datadog role (with SecurityAudit for resource collection) and account registration
    modules/aurora-monitors   replication lag, RPO lag, writer changes, commit latency, connections, fail closed
    modules/aurora-catalog    Software Catalog datastores per database (cp, eu1, us1); APM links zitadel.server to them
    org/                      the management account for Cloud Cost only: a billing-read role, the
                              account registration (billing metrics only) and the CUR 2.0 config (provider 4.x)
    preview/, prod/
```

What each environment holds today:

- **cp**: an Aurora global database, writer in eu-central-1, a read-only copy
  in us-east-1. Cells read platform data from their region's copy
  (`CLOUD_<CELL>_PLATFORM_DSN`); the cp and the primary DSN use the global
  writer endpoint, which follows a switchover.
- **Cells**: `eu1` in eu-central-1 and `us1` in us-east-1, one regional
  cluster each.

Cost: `aws/org` makes a CUR 2.0 export (AWS Data Exports, hourly, with
resource ids) of every account in the organization into an S3 bucket in the
management account, and `datadog/org` points Datadog Cloud Cost at it. In
each member account the Datadog role also carries AWS's `SecurityAudit`
policy, which Cloud Cost's resource collection needs. The first report
arrives within a day of the export's creation; Datadog then needs up to
72 hours to show it.

Logs: every cluster exports its Postgres log to CloudWatch Logs (30 days),
and a subscription filter per log group sends it through Firehose to Datadog
EU, tagged `env:<environment>`. Firehose reads the Datadog API key from a
Secrets Manager secret that the apply job fills after `tofu apply`; the key
is never in OpenTofu state, which the plan roles can read. The organization trail (management events of every
account and region) goes to S3 for a year and the same way to Datadog.

Regional resilience is added later by raising `cp_instance_count` and
`cell_instance_count` (prod starts at 2) and adding in-residency secondaries.

## AWS staging

`aws/preview` runs the cloud's server on ECS Fargate beside the preview
databases when `staging` is set: one service per cell (`eu1` with the
control plane in eu-central-1, `us1` in us-east-1), the console built into
the image. Its databases are its own, on the same clusters. A Route 53
latency record sends its host to the nearer region's load balancer; the
cells reach each other at `eu1.<domain>` and `us1.<domain>`. Tasks leave
through a regional NAT gateway with two Elastic IPs per region.

OpenTofu owns the long-lived parts; the deploy workflow on the cells branch
(`aws-staging.yml`) owns the images and task definitions, and reads where
everything is from the SSM parameter `/nextgen/staging/deploy`.

First setup, in order:

1. Set `staging = { domain = "<host>" }` (the variable's default in
   `aws/preview/main.tf`) and merge. The apply makes the zone, the network,
   the registries, the clusters, the roles and the empty app secret
   `nextgen-staging/app`.
2. Delegate the host to the zone's name servers (output `staging`) in its
   parent zone. Set `dns_ready = true` and merge: certificates, load
   balancers, WAF and records.
3. Create the GitHub environment `aws-staging` (deployments from the cells
   branch only) with the secret `AWS_DEPLOY_ROLE_ARN` (output `staging`).
4. Write the app secret, one JSON object with the keys the task definition
   template names (`apps/cloud/aws/task-definition.json` on the cells
   branch): a new master key and hop secret, the database URLs (the
   preview's roles, as in the cloud runbook's Aurora table), the bootstrap
   admin and the Datadog API key.
5. Push to the cells branch, or re-run its last `aws-staging` run: the
   deploy pushes the images, registers the task definitions, migrates and
   seeds. Set `running = true` and merge: the services start. Every later
   push to the cells branch deploys
   ([cloud runbook](../docs/runbooks/cloud.md), "AWS staging").

Who may reach the host: everyone, unless the repository variable
`STAGING_ALLOWED_CIDRS` (a JSON list) names sources; the NAT addresses of
both regions are always let through, since hops come from there.

## CI

[`.github/workflows/infra.yml`](../.github/workflows/infra.yml):

- every pull request touching `infra/`: `fmt` and `validate` for every root,
  then a plan of `aws/preview`, `aws/prod` and `aws/org` with a read-only role. The job
  summary lists only resource addresses and actions.
- `main`: apply in order preview, org (`aws/org`, then `datadog/org`), then prod, each behind its GitHub
  environment (`infra-preview`, `infra-org`, `infra-prod`) with required
  reviewers.

Account ids and role ARNs are Actions secrets, so the public logs mask
them: repository secrets `AWS_PREVIEW_ACCOUNT_ID`, `AWS_PROD_ACCOUNT_ID`,
`AWS_PREVIEW_PLAN_ROLE_ARN`, `AWS_PROD_PLAN_ROLE_ARN`, `AWS_ORG_ACCOUNT_ID`,
`AWS_ORG_PLAN_ROLE_ARN`; per environment the secrets `AWS_ACCOUNT_ID`,
`AWS_APPLY_ROLE_ARN`, `DD_API_KEY` (every AWS root needs it for the log
forwarders), and `DD_APP_KEY` (Datadog roots).
Variables: `VERCEL_EGRESS_CIDRS` (JSON list) in the repository;
`DATADOG_NOTIFY`, `DD_HOST` per environment.

## First setup, per account

1. Create the account in AWS Organizations and move it into the `Cloud` OU,
   which carries the `cloud-guardrails` SCP (no leaving the org, no CloudTrail
   tampering, four regions only).
2. As an admin of that account, apply `aws/bootstrap` with local state
   (`-var environment=preview -var account_id=<id>`), then move its state into
   the bucket it made (see the file's header). Preview and prod were made by
   hand first; `imports.tf` adopts them on that apply.
3. Put the role ARNs and account id into the repository and environment
   secrets above.
4. Merge; CI applies `aws/<env>` and then `datadog/<env>`.
5. Create the app roles in Postgres (migrations), then set the Vercel env vars
   from the root's `endpoints` output.

## First setup, management account (`aws/org`)

1. Create the GitHub environment `infra-org` with required reviewers and
   deployments from `main` only, before any secret goes into it.
2. As an admin of the management account, run
   [`org/bootstrap.sh`](aws/org/bootstrap.sh) in AWS CloudShell. It makes the
   state bucket, a plan and an apply role, and the permissions boundary
   `nextgen-org-boundary`. The apply role is not `AdministratorAccess`: it
   can change only the trail, its buckets, log group, Firehose stream and
   secret, and only `nextgen-org-*` roles that carry the boundary. It can
   never touch the CI roles or the boundary itself.
3. Put the values it prints into the secrets above, then rerun `infra` on
   `main` and approve `aws/org`.
4. For `datadog/org` (Cloud Cost), `infra-org` also needs the secret
   `DD_APP_KEY` (scopes `aws_configuration_*` and `cloud_cost_management_*`)
   and the variable `DD_HOST`; without the key CI skips that root. Run
   `bootstrap.sh` again after it changes: the boundary and the apply role's
   policies are only ever updated by it, never by CI.

## Open follow-ups

- **People access (needs work):** accounts get admin access by hand today
  (IAM Identity Center user plus an `AdministratorAccess` permission set,
  assigned per account). Move this into OpenTofu: an `Admins` group in
  Identity Center, assigned `AdministratorAccess` on every account in the
  `Cloud` OU from the bootstrap, so a new account gets it without manual
  steps.
- **Datadog roots:** `datadog/<env>` needs `DD_API_KEY` and `DD_APP_KEY` in
  each environment before its first apply.
- **Postgres allowlist:** `VERCEL_EGRESS_CIDRS` is `[]` until Vercel Static
  IPs are on; until then nothing can reach the new clusters.
