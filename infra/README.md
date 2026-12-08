# infra

OpenTofu for where the hosted cloud's data lives: the Aurora PostgreSQL
databases on AWS and their Datadog monitoring. The app itself still deploys
from Vercel; Vercel's env vars point at the endpoints these roots output.

## Accounts

One AWS account per environment, members of the Zitadel organization. The
account is the boundary: IAM, quotas, blast radius and the bill.

| Account | What runs there |
| --- | --- |
| management | billing, the organization, its CloudTrail trail and team access through IAM Identity Center (`aws/org`); nothing else |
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
    bootstrap/            once per member account, by a person: state bucket, GitHub OIDC roles
    org/                  management account: organization CloudTrail trail -> S3 + Datadog; team access (access.tf)
    preview/, prod/       one root per account, same modules
  datadog/
    modules/aws-integration   the Datadog role and account registration
    modules/aurora-monitors   replication lag, RPO lag, writer changes, commit latency, connections, fail closed
    modules/aurora-catalog    Software Catalog datastores per database (cp, eu1, us1); APM links zitadel.server to them
    preview/, prod/
```

What each environment holds today:

- **cp**: an Aurora global database, writer in eu-central-1, a read-only copy
  in us-east-1. Cells read platform data from their region's copy
  (`CLOUD_<CELL>_PLATFORM_DSN`); the cp and the primary DSN use the global
  writer endpoint, which follows a switchover.
- **Cells**: `eu1` in eu-central-1 and `us1` in us-east-1, one regional
  cluster each.

Logs: every cluster exports its Postgres log to CloudWatch Logs (30 days),
and a subscription filter per log group sends it through Firehose to Datadog
EU, tagged `env:<environment>`. Firehose reads the Datadog API key from a
Secrets Manager secret that the apply job fills after `tofu apply`; the key
is never in OpenTofu state, which the plan roles can read. The organization trail (management events of every
account and region) goes to S3 for a year and the same way to Datadog.

Regional resilience is added later by raising `cp_instance_count` and
`cell_instance_count` (prod starts at 2) and adding in-residency secondaries.

## CI

[`.github/workflows/infra.yml`](../.github/workflows/infra.yml):

- every pull request touching `infra/`: `fmt` and `validate` for every root,
  then a plan of `aws/preview`, `aws/prod` and `aws/org` with a read-only role. The job
  summary lists only resource addresses and actions.
- `main`: apply in order preview, org, then prod, each behind its GitHub
  environment (`infra-preview`, `infra-org`, `infra-prod`) with required
  reviewers.

Account ids and role ARNs are Actions secrets, so the public logs mask
them: repository secrets `AWS_PREVIEW_ACCOUNT_ID`, `AWS_PROD_ACCOUNT_ID`,
`AWS_PREVIEW_PLAN_ROLE_ARN`, `AWS_PROD_PLAN_ROLE_ARN`, `AWS_ORG_ACCOUNT_ID`,
`AWS_ORG_PLAN_ROLE_ARN`, `AWS_ORG_ACCESS_MEMBERS` (team access, below); per environment the secrets `AWS_ACCOUNT_ID`,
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
   never touch the CI roles or the boundary itself. It also makes the three
   Identity Center groups. In Identity Center the apply role can change only
   the memberships of those groups and the permission sets tagged
   `managed-by=opentofu` (it cannot tag a hand-made one), assign them to
   member accounts only (never the management account), and never touch
   users, other groups or the instance.
3. Put the values it prints into the secrets above, then rerun `infra` on
   `main` and approve `aws/org`. The apply refuses to run while
   `AWS_ORG_ACCESS_MEMBERS` is unset, because an empty list would empty the
   groups.

## Team access (IAM Identity Center)

People sign in at the AWS access portal with Google Workspace (the
organization instance of Identity Center, home region `us-east-1`).
[`org/bootstrap.sh`](aws/org/bootstrap.sh) makes the groups `nextgen-admins`,
`nextgen-engineers` and `nextgen-readonly`; [`org/access.tf`](aws/org/access.tf)
makes the permission sets, fills the groups and decides which group gets which
set in Cloud-Preview and Cloud-Production (table in the file's header).

Who is in which group is the repository secret `AWS_ORG_ACCESS_MEMBERS`, so
no names land in this public repository:

```json
{"admins": ["a@example.com"], "engineers": ["b@example.com"], "readonly": []}
```

To give someone access:

1. Make sure they have an Identity Center user whose user name is their
   Google email. Google provisions users only (not groups): with automatic
   provisioning on, scoped to a Google group, that happens by itself;
   otherwise add the user by hand in the Identity Center console.
2. Add the email to the secret, rerun `infra` on `main` and approve
   `aws/org`. Remove it the same way.

CI masks each email in the logs, and plans name memberships by a hash of the
email. Management-account access stays by hand on purpose.

## Open follow-ups

- **Team access:** a new member account needs a line in `org/access.tf`
  (`accounts` and `assignments`); a new group needs a line in
  `org/bootstrap.sh` (rerun it) and in `org/access.tf`; group membership could later come from
  Google groups (ssosync) instead of the secret.
- **Datadog roots:** `datadog/<env>` needs `DD_API_KEY` and `DD_APP_KEY` in
  each environment before its first apply.
- **Postgres allowlist:** `VERCEL_EGRESS_CIDRS` is `[]` until Vercel Static
  IPs are on; until then nothing can reach the new clusters.
