# AWS databases runbook

Operations on the hosted cloud's Aurora databases that are not Tofu changes.
Layout and setup: [infra/README.md](../../infra/README.md).

## Planned switchover of a global database

Moves the writer to another region with no data loss (RPO 0), for drills,
region maintenance or moving a cell's home. The global writer endpoint
follows; apps reconnect on their own.

```sh
aws rds switchover-global-cluster \
  --region <region of the current writer> \
  --global-cluster-identifier nextgen-<env>-cp \
  --target-db-cluster-identifier <arn of the secondary to promote>
aws rds describe-global-clusters --global-cluster-identifier nextgen-<env>-cp \
  --query 'GlobalClusters[0].GlobalClusterMembers[].[DBClusterArn,IsWriter]'
```

Expect about 15 to 60 seconds of failed writes while the writer moves (in the
Dec 2026 drill: 13 to 54 s). Requests that hit it get 5xx; there is no app
retry yet.

## Unplanned failover (the writer region is down)

Promotes a secondary and loses the writes it had not received yet (watch the
`rpo lag` monitor).

```sh
aws rds failover-global-cluster --allow-data-loss \
  --region <region of the secondary> \
  --global-cluster-identifier nextgen-<env>-cp \
  --target-db-cluster-identifier <arn of the secondary>
```

Then, for the cp only, raise the platform epoch so every platform session
and token issued before the promotion is refused (a lost write may have been
a revocation). Console users sign in again.

```sql
UPDATE zitadel_nextgen.cell_platform_epoch SET epoch = epoch + 1, at = now();
```

## Heartbeat

The cp database writes `zitadel_nextgen.cell_platform_heartbeat` once a
second from pg_cron (`source = 'db'`); cells measure their copy's lag from it.
If the row's `source` is `app` or its `at` is old, check the job:

```sql
SELECT jobid, jobname, schedule, active FROM cron.job;
```

On Aurora, `cron.schedule_in_database` is not granted to `rds_superuser`;
the migration uses `cron.schedule`, which runs in `cron.database_name`.

## Datadog datastores

The Software Catalog has one datastore per Aurora database:
`nextgen-<env>-cp`, `nextgen-<env>-eu1` and `nextgen-<env>-us1`
([`infra/datadog/modules/aurora-catalog`](../../infra/datadog/modules/aurora-catalog/main.tf)).
APM by itself names a datastore after the database, `peer.db.name:<database>`,
which on preview is one per branch. The DB spans also carry `server.address`,
the endpoint host, which Datadog keeps as `peer.hostname`. One inferred entity
remapping rule per Datadog org renames them by cluster. It exists only in the
UI (APM > Catalog > Manage > Service Remapping > Inferred Entity Rules):

- Entities: datastores, query `@peer.hostname:nextgen-*`.
- New name: `{{peer.hostname}}` with the regular expression
  `^(nextgen-[a-z]+?-(?:cp|[a-z]+?[0-9]))[.-]`. The cp's global writer and its
  regional copies map to `nextgen-<env>-cp`. A cell maps to `nextgen-<env>-<cell>`.

If the rule's result differs from the catalog's `metadata.name`, the catalog
entry gets no traffic: change the module to match, not the rule.
