# infra

OpenTofu for where the hosted cloud's data lives: the Aurora PostgreSQL
databases on AWS and their Datadog monitoring. The app itself still deploys
from Vercel; Vercel's env vars point at the endpoints these roots output.

## Accounts

One AWS account per environment, members of the Zitadel organization. The
account is the boundary: IAM, quotas, blast radius and the bill.

| Account | What runs there |
| --- | --- |
| management | billing and the organization only; nothing else |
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
    bootstrap/            once per account, by a person: state bucket, GitHub OIDC roles
    preview/, prod/       one root per account, same modules
  datadog/
    modules/aws-integration   the Datadog role and account registration
    modules/aurora-monitors   replication lag, RPO lag, writer changes, commit latency, connections, fail closed
    preview/, prod/
```

What each environment holds today:

- **cp**: an Aurora global database, writer in eu-central-1, a read-only copy
  in us-east-1. Cells read platform data from their region's copy
  (`CLOUD_<CELL>_PLATFORM_DSN`); the cp and the primary DSN use the global
  writer endpoint, which follows a switchover.
- **Cells**: `eu1` in eu-central-1 and `us1` in us-east-1, one regional
  cluster each.

Regional resilience is added later by raising `cp_instance_count` and
`cell_instance_count` (prod starts at 2) and adding in-residency secondaries.

## CI

[`.github/workflows/infra.yml`](../.github/workflows/infra.yml):

- every pull request touching `infra/`: `fmt` and `validate` for every root,
  then a plan of `aws/preview` and `aws/prod` with a read-only role. The job
  summary lists only resource addresses and actions.
- `main`: apply in order preview, then prod, each behind its GitHub
  environment (`infra-preview`, `infra-prod`) with required reviewers.

Account ids and role ARNs are Actions secrets, so the public logs mask
them: repository secrets `AWS_PREVIEW_ACCOUNT_ID`, `AWS_PROD_ACCOUNT_ID`,
`AWS_PREVIEW_PLAN_ROLE_ARN`, `AWS_PROD_PLAN_ROLE_ARN`; per environment the
secrets `AWS_ACCOUNT_ID`, `AWS_APPLY_ROLE_ARN`, `DD_API_KEY`, `DD_APP_KEY`.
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
