# Trial: the hosted cloud on AWS

One preview of the hosted cloud on AWS, to find out whether AWS can replace
the Google Cloud setup next door. It is not part of any environment: Google
runs the previews, staging and production, and nothing here touches them.

```
browser ─ CloudFront ─ load balancer (private) ─ ECS task ─ Aurora PostgreSQL 18
                                                 router
                                                 server, cloud-functions, docs, website
```

The task is the bundle a pull request gets on Cloud Run
(`.github/workflows/cloud-preview.yml`): five containers on one address, which
the router splits by the repository's `vercel.json`.

| File                  | What it holds                                                      |
| --------------------- | ------------------------------------------------------------------ |
| `bootstrap.yaml`      | State bucket, image repository, GitHub's deploy role, trace search |
| `*.tf`                | Network, database, secrets, task, load balancer and CloudFront     |
| `telemetry.tf`        | Traces, metrics and alarms                                         |
| `bundle.json`         | The five containers, read by `bundle.tf` and `run-local.sh`        |
| `Dockerfile`          | The server's image plus the certificates Aurora signs with         |
| `run-local.sh`        | Runs the same bundle with Docker and PostgreSQL 18                 |
| `smoke.sh`            | Checks a running bundle: pages, caching, sign-in                   |
| `check-telemetry.sh`  | Checks that all five containers' traces reach CloudWatch           |
| `cloud-aws-trial.yml` | The workflow: build, test on the runner, deploy, test on AWS       |

## Set it up

In an AWS account that holds nothing else, because the deploy role can change
everything in it except IAM. Never in the organization's management account.

```sh
aws cloudformation deploy --region eu-central-1 --stack-name nextgen-trial-bootstrap \
  --template-file deploy/cloud/aws/bootstrap.yaml --capabilities CAPABILITY_NAMED_IAM
```

Put the stack's `Role` output into `ROLE_ARN` in
`.github/workflows/cloud-aws-trial.yml`. Every push to the trial's branch then
deploys.

The root admin is `admin@zitadel.com`. Its password is `ADMIN_PASSWORD` in the
Secrets Manager secret `nextgen-trial/server`. OpenTofu's state holds no
password and no key.

## Traces, metrics and logs

Every container sends OpenTelemetry to the CloudWatch agent beside it
(`telemetry.tf`). A trace starts at the router and runs through the server or
the Next.js app to the database: CloudFront and the load balancer add no
spans. In the CloudWatch console, in Frankfurt:

- Traces are under Transaction Search, or in the log group `aws/spans`.
- Logs are in `nextgen-trial` for seven days. The server's lines carry
  `TraceID`.
- Two alarms, `nextgen-trial-5xx` and `nextgen-trial-down`, change state and
  notify nobody.

## Remove it

Set `ACTION: destroy` in the workflow and push. Then empty the bucket
`nextgen-trial-state-<account>`, all versions included, and delete the stack
`nextgen-trial-bootstrap`.

## Not like production

- One task and one database instance, in one zone each. The database pauses
  after five minutes without a connection.
- No domain, so no certificate on the load balancer: CloudFront reaches it
  over HTTP inside the network, and `ROUTER_FORWARDED_PROTO` tells the server
  that browsers use HTTPS.
- No firewall rules (WAF).
