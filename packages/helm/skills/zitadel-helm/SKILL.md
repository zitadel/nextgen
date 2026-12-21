---
name: zitadel-helm
description: >-
  Install, upgrade, uninstall, test and change the Zitadel Helm chart on
  Kubernetes. Use it whenever the work involves deploying Zitadel to a cluster:
  choosing SQLite or PostgreSQL, securing the database connection, ingress or
  Gateway API, the migrate and seed jobs, the master key, uninstall cleanup, or
  editing the chart in `packages/helm`. Load it before running `helm install`,
  `helm upgrade` or `helm uninstall` for Zitadel, and before editing a template.
---

# Zitadel on Kubernetes

The chart is in `packages/helm`. Read `packages/helm/AGENTS.md` for the rules
for editing it. This skill covers how the chart behaves on a cluster and the
mistakes to avoid.

## Choose the database first

- SQLite is the default. It runs one pod with a PersistentVolumeClaim and the
  `Recreate` strategy. Use it to try Zitadel, not for production.
- PostgreSQL is for production. Set `zitadel.database.dsnRef`, or set the host
  with `passwordRef`. `zitadel.database` rejects unknown keys, so a misspelled
  key fails the render instead of silently falling back to SQLite.
- Never set `zitadel.database.password` together with `dsnRef`. The chart
  fails the render.
- For a client certificate, set both `tls.clientCertRef` and `tls.clientKeyRef`.
  Setting only one fails the render.
- Reach PostgreSQL directly. The migration holds a session advisory lock, which
  breaks behind a connection pooler in transaction mode.

## The master key

- The chart generates an AES-256 key on first install and keeps it in an
  immutable Secret with `helm.sh/resource-policy: keep`. Back it up. Without it,
  everything encrypted under it is unrecoverable.
- `helm template`, Argo CD and any tool that renders without a cluster cannot
  read that Secret, so each render would make a new key. With those tools,
  create the Secret yourself and set `zitadel.masterkeyRef.name`.
- Every replica must use the same key.

## Migrate and seed jobs (hooks)

- The migrate and seed jobs run as Helm hooks before the Deployment rolls. The
  ConfigMap, database Secret, user-file Secrets and ServiceAccount are hooks too,
  so they exist before the jobs run.
- Helm does not track hooks as part of the release. `helm uninstall` leaves
  them behind. Remove them with the command in the README, and read the
  warning there first: it also deletes the master key Secret.
- Every upgrade deletes and recreates the hook objects. The ServiceAccount gets
  a new UID, so tokens in running pods stop working until the pods restart.
- The server migrates under a database lock and is safe to run from many pods
  at once. Sixteen concurrent migrate pods on a fresh PostgreSQL applied each
  migration once with no errors.
- Migrations must be expand-only so old pods keep working on a newer schema.
  The chart does not enforce this. Before an upgrade that skips versions, or
  any `helm rollback`, make sure that no migration in the range drops or
  renames a column.
- The image must be at least as new as the chart. An older image rejects
  `--require-schema` and the JWK master key, and the jobs time out.

## Securing the database connection

- `sslmode` sets how the connection uses TLS. Read the default in `values.yaml`
  before relying on it.
- For `verify-full`, set `tls.caCertRef` to a Secret that holds `ca.crt`.
- For client-certificate authentication, set `tls.clientCertRef` and
  `tls.clientKeyRef`. cert-manager Secrets (`ca.crt`, `tls.crt`, `tls.key`) and
  CloudNativePG Secrets (`<cluster>-ca`, `<cluster>-app`) match the defaults.
- Certificates are mounted from Secrets as files. The server reads them once,
  so restart the pods after a rotation.
- Pass secrets through Secret references. Never put them in the ConfigMap.

## Traffic

- Ingress, a Gateway API `HTTPRoute` and an OpenShift `Route` are separate
  groups. Set `zitadel.publicBase`, or let the chart derive it from the first
  hostname of the enabled ingress, route or HTTPRoute.
- Traefik needs Gateway API CRDs v1.7 or later. The Gateway listener must allow
  routes from the chart's namespace (`allowedRoutes.namespaces.from`).
- A meshed install (Linkerd) works with native sidecars, so the hook jobs
  complete without extra annotations.
- `networkPolicy.enabled` restricts traffic. A policy that allows nothing
  blocks DNS and the database, and the server also makes outbound calls
  (for example OAuth token exchanges). Check every egress path before enabling
  it in production.

## Test it

- Lint and render: `turbo run lint --filter=helm`.
- Cluster tests need Docker: `turbo run test:smoke test:acceptance --filter=helm`.
- Build the image from the branch before testing on a cluster, and load it into
  the cluster with `image.pullPolicy=Never`. The public image can be older than
  the chart.
- Use the lightest cluster that works: K3s in Docker. Test the cases you change
  on it: standalone SQLite, PostgreSQL with several replicas, an upgrade, and
  an uninstall followed by a check for leftovers.
- Every fix needs a test that fails without it. Put it in the smoke test for
  that template.

## Never

- Never edit `README.md`, `values.schema.json` or the `zz_generated.go` files
  by hand. `packages/helm/AGENTS.md` lists the commands that regenerate them.
- Never apply, deploy or upgrade a staging or production cluster from a shell.
- Never print or commit values from a `.env` file or a master key.
