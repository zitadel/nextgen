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
- A `DATABASE_URL` in `container.extraEnvVars` also selects PostgreSQL. One inside
  `extraEnvVarsSecret` does not: the chart cannot see its name.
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

## Migration mode

`migrationMode` sets where the database migrates. It applies to PostgreSQL;
SQLite always migrates in the server.

- `initContainer` (default): every pod runs `migrate` in an init container,
  and the server seeds as it starts. The server takes a database lock, so pods
  that start together apply each migration once. Everything the chart renders
  is a normal release resource, so `helm uninstall` removes it, except the
  master key Secret.
- `job`: a Helm hook runs `migrate` and `seed` before each install and upgrade.
  The ConfigMap, database Secret, user-file Secrets and ServiceAccount are
  hooks too, so they exist before the jobs. Helm does not track hooks:
  `helm uninstall` leaves the jobs, ConfigMap, Secrets and ServiceAccount, and
  every upgrade recreates them (the ServiceAccount gets a new UID). Remove the
  leftovers with the README command, which also deletes the master key Secret.
  Choose `job` to keep schema-change credentials out of serving pods.
- `server`: each replica migrates as it starts. A migration longer than the
  startup probe allows restarts the pod.
- Tested on K3s with PostgreSQL: 16 pods migrating at once applied each
  migration once; a pod waiting on the lock left the old pods serving with no
  failed probe; killing the lock holder let the waiting pod continue; a failed
  migration left the new pod in `Init:CrashLoopBackOff` and the old pods
  serving.
- A failed init container does not fail `helm upgrade` by itself. Upgrade with
  `--wait` (or let Argo CD check health) to fail the release.
- Migrations must be expand-only so old pods keep working on a newer schema.
  The chart does not enforce this. Before an upgrade that skips versions, or
  any `helm rollback`, make sure that no migration in the range drops or
  renames a column.
- The image must be at least as new as the chart. An older image rejects
  `--require-schema` and the JWK master key.

## Securing the database connection

- `sslmode` sets how the connection uses TLS; the default is `prefer` (TLS if
  offered, else plaintext). A CA or client certificate with `disable`, `allow`
  or `prefer` fails the render.
- The certificate files are one projected directory at `/etc/zitadel/db-certs`
  (mode 0444), so a renewed certificate reaches running pods in place;
  connections already open keep the old one until they reconnect, so restart the
  pods to be sure.
- For `verify-full`, set `tls.caCertRef` to a Secret that holds `ca.crt`.
- For client-certificate authentication, set `tls.clientCertRef` and
  `tls.clientKeyRef`. cert-manager Secrets (`ca.crt`, `tls.crt`, `tls.key`) and
  CloudNativePG Secrets (`<cluster>-ca`, `<cluster>-app`) match the defaults.
- Certificates are mounted from Secrets as files. The server reads them once,
  so restart the pods after a rotation.
- Pass secrets through Secret references. Never put them in the ConfigMap.

## Environment variables and zero config

The chart works with a DSN and a master key and nothing else; put platform
settings in environment variables, not the config file. The chart has values for
the common ones: `zitadel.proxy.*` (HTTP_PROXY, HTTPS_PROXY, NO_PROXY),
`zitadel.trustedCA.secretName` or `configMapName` (extra CAs through
SSL_CERT_DIR, system bundle kept), `zitadel.timezone` (TZ, needs tzdata in the
image), `container.podIdentityEnv` (POD_NAME, POD_NAMESPACE, POD_IP, NODE_NAME)
`zitadel.logging.*` and `metrics.enabled` (selects the Prometheus exporter; the server then serves an unauthenticated `/metrics` on the main port, so block it at the public ingress). Anything else goes through `container.extraEnvVars`
(OTEL_* for telemetry). The new variables reach the migrate init container and the
jobs. Setting both a Secret and a ConfigMap for trustedCA fails the render.

## Immutable ConfigMap and Secrets

`configMap.immutable`, `databaseSecret.immutable` and `userFilesSecret.immutable`
put a hash of the content in the object's name, because an immutable object
cannot change. A change creates a new object, the pods roll, and Helm deletes
the old one.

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
- Cluster tests need Docker: `turbo run test:cluster --filter=helm`.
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
