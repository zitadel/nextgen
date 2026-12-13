# AWS test environment

The hosted cloud also runs on AWS in Frankfurt, as a test next to production
on Vercel and PlanetScale. It answers on `https://aws.zitadel.com`, starts
from an empty database with its own master key and root admin, and holds no
customer data. Nothing here changes production.

[Ravion](https://www.ravion.com/docs) runs it: the project `nextgen`,
environment `aws-test`, in the AWS account Ravion already runs the CI runners
in, region `eu-central-1`. Ravion tags every resource with
`ProjectGivenId=nextgen` and `EnvironmentGivenId=aws-test`.

| What | Where |
| --- | --- |
| Infrastructure | [`apps/cloud/ravion/nextgen.ravion.yaml`](../../apps/cloud/ravion/nextgen.ravion.yaml) |
| Build and deploy | [`apps/cloud/ravion/release.ravion-pipeline.yaml`](../../apps/cloud/ravion/release.ravion-pipeline.yaml) |
| Secrets | Parameter Store `/nextgen/aws-test/*`, written by [`create-parameters.sh`](../../apps/cloud/ravion/create-parameters.sh); the database password is Aurora's own managed secret |
| Code that runs | the `aws-test` branch: `main` plus the commits the test needs (container mode of the cloud launcher, Dockerfiles) |
| Nightly sync | [`aws-test-sync`](../../.github/workflows/aws-test-sync.yml) merges `main` into `aws-test` |

## How it is built

| Vercel today | AWS test | Ravion module |
| --- | --- | --- |
| `vercel.json` rewrites | One CloudFront distribution on `aws.zitadel.com`; path behaviors send the server's, docs' and cloud functions' paths to their services, everything else to the website | `cdn` (`rvn-cloudfront`) |
| Go server (`cloud-launcher`) and the console service | ECS Fargate, 2 tasks of 1 vCPU / 2 GB; the console is built into the binary | `server` (`rvn-ecs-web`) |
| Website, docs, cloud functions | ECS Fargate, one 0.5 vCPU / 1 GB task each, Next.js standalone images | `website`, `docs`, `functions` |
| PlanetScale Postgres | Aurora PostgreSQL 17 Serverless v2, 0.5 to 4 ACU | `db` (`rvn-aurora`) |
| Vercel Cron | Nothing: a long-running server purges audit events and drains jobs itself | |
| | VPC `10.30.0.0/16`, one NAT gateway | `vpc` (`rvn-aws-network`) |
| | ECS cluster with a public load balancer; every service answers on `<service>.zitadel-nextgen-aws.ravion.app` with a certificate Ravion issues, which is how CloudFront reaches it | `cluster` (`rvn-ecs-cluster`) |

The server's deploy runs `nextgen-launcher release` (migrate, then seed) as a
pre-deploy task from the new image. If it fails, the deploy stops and the old
tasks keep serving.

Not there yet: `/schemas/v1/` (the static schemas) and `go.zitadel.com`
(go-import), Vercel BotID and firewall rules (no WAF), per-pull-request
previews (Ravion has none yet), ARM64 (the build sandboxes are x86-64).

## Set it up once

1. In Ravion, create the project `nextgen` and in it an empty pipeline
   `release` (the given IDs matter). The Ravion GitHub App updates projects
   and pipelines from these files but does not create them.
2. Merge the pull request that adds the files. The app applies both on `main`:
   the stacks come up in dependency order (network, cluster and database,
   services, CloudFront), about 30 minutes.
3. On the `cdn` module's **Domains** tab in Ravion, copy the validation and
   routing CNAMEs for `aws.zitadel.com` into the `zitadel.com` zone in Google
   Cloud DNS. Keep the validation record: ACM renews with it.
4. Write the secrets, signed in to that AWS account with the AWS CLI, with
   production's Axiom endpoint and headers from Vercel:

   ```bash
   OTEL_EXPORTER_OTLP_ENDPOINT=... OTEL_EXPORTER_OTLP_HEADERS=... \
     sh apps/cloud/ravion/create-parameters.sh
   ```

   Store `~/.zitadel/aws-test/production/master-key.jwk` and `admin.json` in
   1Password ("Nextgen Preview").
5. Create the `aws-test` branch from `main` plus its commits and push it. The
   push starts the first release.

## Deploy, roll back, read logs

- **Deploy**: push to `aws-test`, or run the `release` pipeline in Ravion for
  a branch or commit.
- **Roll back**: run `release` with the earlier commit, or redeploy an earlier
  deployment from the module's page in Ravion. A migration does not roll
  back; the schema stays where the newer release left it.
- **Logs and metrics**: each module's **Logs** and **Metrics** tabs in Ravion
  (CloudWatch, 7 days). Server telemetry goes to Axiom like production's, with
  `deployment.environment.name` = `aws-test`.
- **Smoke check**: the pipeline's last step fetches `/readyz`, `/console/`,
  `/` and `/docs` through CloudFront.

## Tear it down

1. Disable the `aws-test-sync` workflow and delete the `aws-test` branch.
2. Remove the `aws-test` environment from `nextgen.ravion.yaml` and merge.
   Ravion plans the destroy and waits for approval on each stack; approve
   them, then delete the environment in Ravion.
3. Delete the parameters: `aws ssm delete-parameters --region eu-central-1
   --names $(aws ssm get-parameters-by-path --region eu-central-1 --path
   /nextgen/aws-test --query 'Parameters[].Name' --output text)`.
4. Remove the two DNS records for `aws.zitadel.com`.
