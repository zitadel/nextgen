[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/zitadel)](https://artifacthub.io/packages/search?repo=zitadel)

# Zitadel

![Version: 0.5.5](https://img.shields.io/badge/Version-0.5.5-informational?style=flat-square) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square) ![AppVersion: 0.11.0](https://img.shields.io/badge/AppVersion-0.11.0-informational?style=flat-square)

## A Better Identity and Access Management Solution

Identity infrastructure, simplified for you.

Learn more about Zitadel by checking out the [source repository on GitHub](https://github.com/zitadel/nextgen/tree/main/packages/helm)

## What's in the Chart

This chart deploys the Zitadel single-binary server. It includes:

- A Deployment running the Zitadel server
- A PersistentVolumeClaim for the SQLite data of a standalone install
- With an external PostgreSQL database: a migrate init container on every pod
  (database schema migration), or a migrate Job and a seed Job (platform
  project, bootstrap users and platform admins) with `migrationMode=job`
- Optional Ingress, HTTPRoute, ServiceMonitor, HPA, PDB, and NetworkPolicy

## Install the Chart

With no database settings, the chart runs standalone: one server pod keeps its
data in a SQLite file on a PersistentVolumeClaim. This suits trials and small
installs.

```bash
helm install zitadel oci://ghcr.io/zitadel/nextgen/charts/zitadel \
  --set zitadel.publicBase=https://id.example.com
```

A standalone install runs one replica and cannot scale out. For production,
point the chart at PostgreSQL:

```bash
helm install zitadel oci://ghcr.io/zitadel/nextgen/charts/zitadel \
  --set zitadel.database.host=my-postgres.default.svc \
  --set zitadel.publicBase=https://id.example.com
```

## Master key

The server wraps every project's keys with a master key. The chart mounts it as
a file from a Secret, because the server cannot read it from an environment
variable. Without `zitadel.masterkey` or `zitadel.masterkeyRef`, the chart
generates an AES-256 key on first install and keeps it in an immutable Secret
that `helm upgrade` and `helm uninstall` leave alone. Back that Secret up: lose
the key and everything encrypted under it is unrecoverable.

Tools that render the chart without a cluster (Argo CD, `helm template`)
cannot see that Secret and would generate a new key on every render. With them,
create the Secret yourself and set `zitadel.masterkeyRef.name`; its key holds
the JWK, `{"kty":"oct","k":"<32 random bytes, base64url>"}`.

## Platform settings and environment variables

Settings that describe where and how the server runs come through environment
variables, and settings about Zitadel itself go in the configuration file. The
chart sets the log level and format, the listen address, the idle timeout and
the database through `NEXTGEN_*` variables, and the server's own configuration
keys work the same way. A variable outranks the same key in the configuration
file. The chart aims to work with no configuration file at all: a database DSN
and the master key are enough.

| Need | Value | Variable it sets |
| --- | --- | --- |
| Outbound proxy | `zitadel.proxy.http`, `zitadel.proxy.https`, `zitadel.proxy.noProxy` | `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY` (defaults to `localhost,127.0.0.1,.svc,.cluster.local`) |
| Extra trusted CA certificates | `zitadel.trustedCA.secretName` or `zitadel.trustedCA.configMapName` (PEM files, mounted at `/etc/zitadel/ca`) | `SSL_CERT_DIR=/etc/ssl/certs:/etc/zitadel/ca`, so the system bundle stays trusted |
| Time zone | `zitadel.timezone` | `TZ` (the image needs tzdata) |
| Pod identity | `container.podIdentityEnv` (default on) | `POD_NAME`, `POD_NAMESPACE`, `POD_IP`, `NODE_NAME` from the downward API |
| Log level and format | `zitadel.logging.level`, `zitadel.logging.format` | `NEXTGEN_INSTRUMENTATION_LOG_LEVEL`, `NEXTGEN_INSTRUMENTATION_LOG_FORMAT` |
| Prometheus metrics | `metrics.enabled` (with `metrics.serviceMonitor.enabled` for the Operator) | `NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE=prometheus`; the server then serves `GET /metrics` on the main address, unauthenticated, so block it at the public ingress |
| Telemetry | `container.extraEnvVars` | the standard `OTEL_*` variables |
| Anything else | `container.extraEnvVars`, `extraEnvVarsCM`, `extraEnvVarsSecret` | any variable |

Go reads `SSL_CERT_FILE`, `SSL_CERT_DIR`, the proxy variables and `GOMAXPROCS` itself, and
the server sets its memory limit from the container limit, so the chart sets
none of those from resources. The same variables reach the migrate init
container and the jobs.

## Bootstrap users

Set `zitadel.userFiles` to the bootstrap users the server imports when it
seeds: each key is a file name and each value the JSON of that file. The chart
keeps them in a Secret and passes every file with `--user-file`, to the seed job
or, when no seed job runs, to the server. To keep the files out of your values,
create the Secret yourself and name it in `zitadel.userFilesRef.name` with the
file names in `zitadel.userFilesRef.keys`.

## Migrations and seeding

A standalone install has no migration step: the server migrates and seeds when
it starts. With PostgreSQL, `migrationMode` sets where the database migrates.

- `initContainer` (default): every pod runs `migrate` in an init container
  before the server starts, and the server seeds as it starts. The server
  takes a database lock, so pods that start together apply each migration once
  and a pod that finds nothing pending continues at once. A failed migration
  leaves the new pod in `Init:CrashLoopBackOff` while the old pods keep
  serving, so upgrade with `helm upgrade --wait` to fail the release.
- `job`: before each install and upgrade, a Helm hook `migrate` job applies the
  migrations and a `seed` job creates the platform project, bootstrap users and
  platform admins (set `zitadel.platform.bootstrapProject`). The servers then
  start with `--require-schema`. Helm does not track hooks, so the ConfigMap,
  Secrets and ServiceAccount stay behind on uninstall (see below). Choose it
  to keep schema-change credentials out of the serving pods or to run the
  migration as one supervised step.
- `server`: each server applies the migrations as it starts. A migration longer
  than the startup probe allows restarts the pod.

Connect to PostgreSQL directly, not through a connection pooler in transaction
mode: the migration lock is a session lock. Keep migrations expand-only, so
pods still serving an older release keep working on a newer schema.

## Configuring PostgreSQL

Set `zitadel.database.host` or `zitadel.database.dsnRef`, or give `DATABASE_URL` in `container.extraEnvVars` (not through `extraEnvVarsSecret`), to use PostgreSQL
instead of SQLite. With `dsnRef`, name a Secret that holds the full DSN, for
example `postgres://user:password@host:5432/zitadel?sslmode=require`, and the
chart passes it to the server as is. With `host`, the chart assembles the
connection string internally from discrete fields under `zitadel.database`.
Set one of the two, not both. You only need to provide the host and optionally
a password or TLS certificates depending on your setup.

### Basic connection (trust authentication)

If your PostgreSQL instance allows trust authentication, set only the host.
The chart defaults to user `postgres`, port `5432`, database `zitadel`, and
`sslmode=prefer`, which uses TLS when the server offers it and falls back to
plaintext otherwise. Set `sslmode` to `disable` to turn TLS off, or to `require`
or stricter to refuse a plaintext connection. A CA or client certificate needs
`require`, `verify-ca` or `verify-full`; the chart refuses to render with a mode
that would ignore them.

```yaml
zitadel:
  database:
    host: my-postgres.default.svc
```

### Password authentication

To connect with a password, set it directly in your values file. The chart
stores the password in a Kubernetes Secret and injects it via the `PGPASSWORD`
environment variable so it never appears in the connection string.

```yaml
zitadel:
  database:
    host: my-postgres.default.svc
    password: my-secret-password
```

If you prefer to manage the password in a separate Kubernetes Secret that
already exists in the cluster, reference it with `passwordRef` instead. The
chart will read the password from the key you specify (defaulting to
`password`).

```yaml
zitadel:
  database:
    host: my-postgres.default.svc
    passwordRef:
      name: my-pg-credentials
      key: password
```

### TLS with server verification

When your PostgreSQL server uses TLS, set `sslmode` to `verify-ca` or
`verify-full` and point `caCertRef` at a Kubernetes Secret that holds the CA
certificate. The chart mounts the certificate and sets the `PGSSLROOTCERT`
environment variable automatically.

```yaml
zitadel:
  database:
    host: my-postgres.default.svc
    password: my-secret-password
    sslmode: verify-ca
    tls:
      caCertRef:
        name: pg-ca-cert
        key: ca.crt
```

### Mutual TLS (client certificate authentication)

The chart mounts the certificate files as one directory, `/etc/zitadel/db-certs`, with files that every user in the container can read. A renewed certificate reaches running pods in place, but connections already open keep the old one, so restart the pods after a rotation.

For mutual TLS, add `clientCertRef` and `clientKeyRef` alongside the CA
certificate. PostgreSQL will verify the client certificate against its
configured CA, and the client certificate's Common Name must match the
database user. No password is needed when using certificate authentication.

```yaml
zitadel:
  database:
    host: my-postgres.default.svc
    sslmode: verify-full
    tls:
      caCertRef:
        name: pg-certs
        key: ca.crt
      clientCertRef:
        name: pg-certs
        key: tls.crt
      clientKeyRef:
        name: pg-certs
        key: tls.key
```

All three references can point to the same Kubernetes Secret if it contains
all the required keys, or they can reference separate secrets.

## Uninstalling the Chart

`helm uninstall` removes everything the chart renders except the master key
Secret and, in standalone mode, the SQLite data claim, which the chart keeps on
purpose: the data and the key belong together. To delete the data too, delete
the claim (`kubectl delete pvc <release>-zitadel-data`) and the master key
Secret together, or set `persistence.annotations.helm\.sh/resource-policy=null`
before you uninstall. With `migrationMode=job`, Helm hooks
also stay behind: the jobs, ConfigMap, Secrets and ServiceAccount. To remove
them, which also deletes the master key Secret, so back it up first:

```bash
helm uninstall my-zitadel
kubectl delete job,secret,configmap,serviceaccount -n <namespace> \
  --selector app.kubernetes.io/instance=my-zitadel,app.kubernetes.io/name=zitadel,app.kubernetes.io/managed-by=Helm
```

## Requirements

Kubernetes: `>= 1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| autoscaling.annotations | object | `{}` |  |
| autoscaling.behavior | object | `{}` |  |
| autoscaling.enabled | bool | `false` |  |
| autoscaling.labels | object | `{}` |  |
| autoscaling.maxReplicas | int | `10` |  |
| autoscaling.metrics | list | `[]` |  |
| autoscaling.minReplicas | int | `3` |  |
| autoscaling.targetCPU | string | `""` |  |
| autoscaling.targetMemory | string | `""` |  |
| commonAnnotations | object | `{}` |  |
| commonLabels | object | `{}` |  |
| configMap.annotations | object | `{}` |  |
| configMap.immutable | bool | `false` |  |
| configMap.labels | object | `{}` |  |
| container.args | list | `[]` |  |
| container.command | list | `[]` | migrate, --require-schema, --seed=false and --user-file are not added. |
| container.customLivenessProbe | object | `{}` |  |
| container.customReadinessProbe | object | `{}` |  |
| container.customStartupProbe | object | `{}` |  |
| container.extraArgs | list | `[]` |  |
| container.extraEnvVars | list | `[]` |  |
| container.extraEnvVarsCM | string | `""` |  |
| container.extraEnvVarsSecret | string | `""` |  |
| container.extraVolumeMounts | list | `[]` |  |
| container.lifecycle | object | `{}` |  |
| container.livenessProbe.enabled | bool | `true` |  |
| container.livenessProbe.failureThreshold | int | `3` |  |
| container.livenessProbe.initialDelaySeconds | int | `0` |  |
| container.livenessProbe.periodSeconds | int | `5` |  |
| container.livenessProbe.successThreshold | int | `1` |  |
| container.livenessProbe.timeoutSeconds | int | `5` |  |
| container.podIdentityEnv | bool | `true` |  |
| container.ports.http | int | `8080` |  |
| container.readinessProbe.enabled | bool | `true` |  |
| container.readinessProbe.failureThreshold | int | `3` |  |
| container.readinessProbe.initialDelaySeconds | int | `0` |  |
| container.readinessProbe.periodSeconds | int | `5` |  |
| container.readinessProbe.successThreshold | int | `1` |  |
| container.readinessProbe.timeoutSeconds | int | `5` |  |
| container.resources | object | `{}` |  |
| container.securityContext.allowPrivilegeEscalation | bool | `false` |  |
| container.securityContext.capabilities.drop[0] | string | `"ALL"` |  |
| container.securityContext.enabled | bool | `true` |  |
| container.securityContext.privileged | bool | `false` |  |
| container.securityContext.readOnlyRootFilesystem | bool | `true` |  |
| container.securityContext.runAsGroup | int | `0` |  |
| container.securityContext.runAsNonRoot | bool | `true` |  |
| container.securityContext.runAsUser | int | `1000` |  |
| container.securityContext.seccompProfile.type | string | `"RuntimeDefault"` |  |
| container.startupProbe.enabled | bool | `true` |  |
| container.startupProbe.failureThreshold | int | `30` |  |
| container.startupProbe.initialDelaySeconds | int | `0` |  |
| container.startupProbe.periodSeconds | int | `1` |  |
| container.startupProbe.successThreshold | int | `1` |  |
| container.startupProbe.timeoutSeconds | int | `5` |  |
| container.terminationMessagePolicy | string | `""` |  |
| databaseSecret.annotations | object | `{}` |  |
| databaseSecret.immutable | bool | `false` |  |
| databaseSecret.labels | object | `{}` |  |
| deployment.annotations | object | `{}` |  |
| deployment.labels | object | `{}` |  |
| deployment.minReadySeconds | int | `0` |  |
| deployment.paused | bool | `false` |  |
| deployment.progressDeadlineSeconds | string | `""` |  |
| deployment.replicas | int | `1` |  |
| deployment.revisionHistoryLimit | int | `10` |  |
| deployment.strategy.type | string | `"RollingUpdate"` |  |
| diagnosticMode.args[0] | string | `"infinity"` |  |
| diagnosticMode.command[0] | string | `"sleep"` |  |
| diagnosticMode.enabled | bool | `false` |  |
| extraDeploy | list | `[]` |  |
| fullnameOverride | string | `""` |  |
| global.compatibility.openshift.adaptSecurityContext | string | `"auto"` |  |
| global.imagePullSecrets | list | `[]` |  |
| global.imageRegistry | string | `""` |  |
| httpRoute.annotations | object | `{}` |  |
| httpRoute.enabled | bool | `false` |  |
| httpRoute.filters | list | `[]` |  |
| httpRoute.hostnames | list | `[]` |  |
| httpRoute.labels | object | `{}` |  |
| httpRoute.parentRefs | list | `[]` |  |
| httpRoute.paths[0].path | string | `"/"` |  |
| httpRoute.paths[0].pathType | string | `"PathPrefix"` |  |
| httpRoute.rules | list | `[]` |  |
| httpRoute.timeouts | object | `{}` |  |
| image.digest | string | `""` |  |
| image.pullPolicy | string | `"IfNotPresent"` |  |
| image.repository | string | `"ghcr.io/zitadel/nextgen"` |  |
| image.tag | string | `""` |  |
| ingress.annotations | object | `{}` |  |
| ingress.defaultBackend | object | `{}` |  |
| ingress.enabled | bool | `false` |  |
| ingress.extraHosts | list | `[]` |  |
| ingress.extraPaths | list | `[]` |  |
| ingress.extraRules | list | `[]` |  |
| ingress.extraTls | list | `[]` |  |
| ingress.hostname | string | `""` |  |
| ingress.ingressClassName | string | `""` |  |
| ingress.labels | object | `{}` |  |
| ingress.path | string | `"/"` |  |
| ingress.pathType | string | `"Prefix"` |  |
| ingress.tls | bool | `false` |  |
| ingress.tlsSecretName | string | `""` |  |
| masterkeySecret.annotations | object | `{}` |  |
| masterkeySecret.labels | object | `{}` |  |
| metrics.enabled | bool | `false` |  |
| metrics.prometheusRule.annotations | object | `{}` |  |
| metrics.prometheusRule.enabled | bool | `false` |  |
| metrics.prometheusRule.groups | list | `[]` |  |
| metrics.prometheusRule.labels | object | `{}` |  |
| metrics.prometheusRule.namespace | string | `""` |  |
| metrics.serviceMonitor.annotations | object | `{}` |  |
| metrics.serviceMonitor.attachMetadata | object | `{}` |  |
| metrics.serviceMonitor.authorization | object | `{}` |  |
| metrics.serviceMonitor.basicAuth | object | `{}` |  |
| metrics.serviceMonitor.bearerTokenSecret | object | `{}` |  |
| metrics.serviceMonitor.bodySizeLimit | string | `""` |  |
| metrics.serviceMonitor.enableHttp2 | string | `nil` |  |
| metrics.serviceMonitor.enabled | bool | `false` |  |
| metrics.serviceMonitor.fallbackScrapeProtocol | string | `""` |  |
| metrics.serviceMonitor.filterRunning | string | `nil` |  |
| metrics.serviceMonitor.followRedirects | string | `nil` |  |
| metrics.serviceMonitor.honorLabels | bool | `false` |  |
| metrics.serviceMonitor.honorTimestamps | bool | `true` |  |
| metrics.serviceMonitor.interval | string | `""` |  |
| metrics.serviceMonitor.jobLabel | string | `""` |  |
| metrics.serviceMonitor.keepDroppedTargets | string | `nil` |  |
| metrics.serviceMonitor.labelLimit | string | `""` |  |
| metrics.serviceMonitor.labelNameLengthLimit | string | `""` |  |
| metrics.serviceMonitor.labelValueLengthLimit | string | `""` |  |
| metrics.serviceMonitor.labels | object | `{}` |  |
| metrics.serviceMonitor.metricRelabelings | list | `[]` |  |
| metrics.serviceMonitor.namespace | string | `""` |  |
| metrics.serviceMonitor.namespaceSelector | object | `{}` |  |
| metrics.serviceMonitor.oauth2 | object | `{}` |  |
| metrics.serviceMonitor.params | object | `{}` |  |
| metrics.serviceMonitor.path | string | `""` |  |
| metrics.serviceMonitor.podTargetLabels | list | `[]` |  |
| metrics.serviceMonitor.port | string | `""` |  |
| metrics.serviceMonitor.proxyUrl | string | `""` |  |
| metrics.serviceMonitor.relabelings | list | `[]` |  |
| metrics.serviceMonitor.sampleLimit | string | `""` |  |
| metrics.serviceMonitor.scheme | string | `""` |  |
| metrics.serviceMonitor.scrapeClass | string | `""` |  |
| metrics.serviceMonitor.scrapeProtocols | list | `[]` |  |
| metrics.serviceMonitor.scrapeTimeout | string | `""` |  |
| metrics.serviceMonitor.selector | object | `{}` |  |
| metrics.serviceMonitor.targetLabels | list | `[]` |  |
| metrics.serviceMonitor.targetLimit | string | `""` |  |
| metrics.serviceMonitor.tlsConfig | object | `{}` |  |
| metrics.serviceMonitor.trackTimestampsStaleness | string | `nil` |  |
| migrateJob.activeDeadlineSeconds | int | `300` |  |
| migrateJob.affinity | object | `{}` |  |
| migrateJob.annotations."helm.sh/hook" | string | `"pre-install,pre-upgrade"` |  |
| migrateJob.annotations."helm.sh/hook-delete-policy" | string | `"before-hook-creation"` |  |
| migrateJob.annotations."helm.sh/hook-weight" | string | `"1"` |  |
| migrateJob.backoffLimit | int | `5` |  |
| migrateJob.completionMode | string | `""` |  |
| migrateJob.completions | string | `""` |  |
| migrateJob.initContainers | list | `[]` |  |
| migrateJob.labels | object | `{}` |  |
| migrateJob.nodeSelector | object | `{}` |  |
| migrateJob.parallelism | string | `""` |  |
| migrateJob.pod.annotations | object | `{}` |  |
| migrateJob.pod.labels | object | `{}` |  |
| migrateJob.podFailurePolicy.rules | list | `[]` |  |
| migrateJob.podReplacementPolicy | string | `""` |  |
| migrateJob.resources | object | `{}` |  |
| migrateJob.sidecars | list | `[]` |  |
| migrateJob.successPolicy | object | `{}` |  |
| migrateJob.suspend | bool | `false` |  |
| migrateJob.tolerations | list | `[]` |  |
| migrateJob.ttlSecondsAfterFinished | string | `""` |  |
| migrationMode | string | `"initContainer"` |  |
| nameOverride | string | `""` |  |
| namespaceOverride | string | `""` |  |
| networkPolicy.allowExternal | bool | `true` |  |
| networkPolicy.allowExternalEgress | bool | `true` |  |
| networkPolicy.annotations | object | `{}` |  |
| networkPolicy.databasePort | string | `nil` |  |
| networkPolicy.enabled | bool | `false` |  |
| networkPolicy.extraEgress | list | `[]` |  |
| networkPolicy.extraIngress | list | `[]` |  |
| networkPolicy.labels | object | `{}` |  |
| networkPolicy.policyTypes[0] | string | `"Ingress"` |  |
| networkPolicy.policyTypes[1] | string | `"Egress"` |  |
| pdb.annotations | object | `{}` |  |
| pdb.create | bool | `false` |  |
| pdb.labels | object | `{}` |  |
| pdb.maxUnavailable | string | `""` |  |
| pdb.minAvailable | string | `""` |  |
| pdb.unhealthyPodEvictionPolicy | string | `""` |  |
| persistence.accessModes[0] | string | `"ReadWriteOnce"` |  |
| persistence.annotations."helm.sh/resource-policy" | string | `"keep"` |  |
| persistence.dataSource | object | `{}` |  |
| persistence.dataSourceRef | object | `{}` |  |
| persistence.existingClaim | string | `""` |  |
| persistence.labels | object | `{}` |  |
| persistence.selector | object | `{}` |  |
| persistence.size | string | `"1Gi"` |  |
| persistence.storageClass | string | `""` |  |
| persistence.volumeAttributesClassName | string | `""` |  |
| persistence.volumeMode | string | `""` |  |
| persistence.volumeName | string | `""` |  |
| pod.affinity | object | `{}` |  |
| pod.annotations | object | `{}` |  |
| pod.automountServiceAccountToken | bool | `false` |  |
| pod.dnsConfig | object | `{}` |  |
| pod.dnsPolicy | string | `""` |  |
| pod.enableServiceLinks | bool | `false` |  |
| pod.extraVolumes | list | `[]` |  |
| pod.hostAliases | list | `[]` |  |
| pod.hostIPC | bool | `false` |  |
| pod.hostNetwork | bool | `false` |  |
| pod.hostPID | bool | `false` |  |
| pod.hostUsers | string | `nil` |  |
| pod.imagePullSecrets | list | `[]` |  |
| pod.initContainers | list | `[]` |  |
| pod.labels | object | `{}` |  |
| pod.nodeAffinityPreset.key | string | `""` |  |
| pod.nodeAffinityPreset.type | string | `""` |  |
| pod.nodeAffinityPreset.values | list | `[]` |  |
| pod.nodeSelector | object | `{}` |  |
| pod.os | object | `{}` |  |
| pod.podAntiAffinityPreset | string | `""` |  |
| pod.preemptionPolicy | string | `""` |  |
| pod.priorityClassName | string | `""` |  |
| pod.readinessGates | list | `[]` |  |
| pod.resourceClaims | list | `[]` |  |
| pod.resources | object | `{}` |  |
| pod.runtimeClassName | string | `""` |  |
| pod.schedulerName | string | `""` |  |
| pod.schedulingGates | list | `[]` |  |
| pod.securityContext.enabled | bool | `true` |  |
| pod.securityContext.fsGroup | int | `1000` |  |
| pod.securityContext.runAsGroup | int | `0` |  |
| pod.securityContext.runAsNonRoot | bool | `true` |  |
| pod.securityContext.runAsUser | int | `1000` |  |
| pod.setHostnameAsFQDN | string | `nil` |  |
| pod.shareProcessNamespace | bool | `false` |  |
| pod.sidecars | list | `[]` |  |
| pod.terminationGracePeriodSeconds | string | `""` |  |
| pod.tolerations | list | `[]` |  |
| pod.topologySpreadConstraints | list | `[]` |  |
| route.annotations | object | `{}` |  |
| route.enabled | bool | `false` |  |
| route.host | string | `""` |  |
| route.labels | object | `{}` |  |
| route.path | string | `""` |  |
| route.tls.insecureEdgeTerminationPolicy | string | `"Redirect"` |  |
| route.tls.termination | string | `"edge"` |  |
| route.weight | int | `100` |  |
| route.wildcardPolicy | string | `"None"` |  |
| seedJob.activeDeadlineSeconds | int | `300` |  |
| seedJob.affinity | object | `{}` |  |
| seedJob.annotations."helm.sh/hook" | string | `"pre-install,pre-upgrade"` |  |
| seedJob.annotations."helm.sh/hook-delete-policy" | string | `"before-hook-creation"` |  |
| seedJob.annotations."helm.sh/hook-weight" | string | `"2"` |  |
| seedJob.backoffLimit | int | `5` |  |
| seedJob.completionMode | string | `""` |  |
| seedJob.completions | string | `""` |  |
| seedJob.enabled | bool | `true` |  |
| seedJob.initContainers | list | `[]` |  |
| seedJob.labels | object | `{}` |  |
| seedJob.nodeSelector | object | `{}` |  |
| seedJob.parallelism | string | `""` |  |
| seedJob.pod.annotations | object | `{}` |  |
| seedJob.pod.labels | object | `{}` |  |
| seedJob.podFailurePolicy.rules | list | `[]` |  |
| seedJob.podReplacementPolicy | string | `""` |  |
| seedJob.resources | object | `{}` |  |
| seedJob.sidecars | list | `[]` |  |
| seedJob.successPolicy | object | `{}` |  |
| seedJob.suspend | bool | `false` |  |
| seedJob.tolerations | list | `[]` |  |
| seedJob.ttlSecondsAfterFinished | string | `""` |  |
| service.allocateLoadBalancerNodePorts | string | `""` |  |
| service.annotations | object | `{}` |  |
| service.appProtocol | string | `""` |  |
| service.clusterIP | string | `""` |  |
| service.clusterIPs | list | `[]` |  |
| service.externalIPs | list | `[]` |  |
| service.externalTrafficPolicy | string | `""` |  |
| service.extraPorts | list | `[]` |  |
| service.healthCheckNodePort | string | `""` |  |
| service.internalTrafficPolicy | string | `""` |  |
| service.ipFamilies | list | `[]` |  |
| service.ipFamilyPolicy | string | `""` |  |
| service.labels | object | `{}` |  |
| service.loadBalancerClass | string | `""` |  |
| service.loadBalancerIP | string | `""` |  |
| service.loadBalancerSourceRanges | list | `[]` |  |
| service.nodePorts.http | string | `""` |  |
| service.ports.http | int | `8080` |  |
| service.publishNotReadyAddresses | bool | `false` |  |
| service.sessionAffinity | string | `"None"` |  |
| service.sessionAffinityConfig | object | `{}` |  |
| service.trafficDistribution | string | `""` |  |
| service.type | string | `"ClusterIP"` |  |
| serviceAccount.annotations | object | `{}` |  |
| serviceAccount.automountServiceAccountToken | bool | `false` |  |
| serviceAccount.create | bool | `true` |  |
| serviceAccount.imagePullSecrets | list | `[]` |  |
| serviceAccount.labels | object | `{}` |  |
| serviceAccount.name | string | `""` |  |
| userFilesSecret.annotations | object | `{}` |  |
| userFilesSecret.immutable | bool | `false` |  |
| userFilesSecret.labels | object | `{}` |  |
| vpa.annotations | object | `{}` |  |
| vpa.enabled | bool | `false` |  |
| vpa.labels | object | `{}` |  |
| vpa.recommenders | list | `[]` |  |
| vpa.resourcePolicy | object | `{}` |  |
| vpa.updatePolicy | object | `{}` |  |
| zitadel.config | object | `{}` |  |
| zitadel.console.enabled | string | `nil` |  |
| zitadel.console.origins | list | `[]` |  |
| zitadel.console.path | string | `""` |  |
| zitadel.consoleAnalytics.enabled | string | `nil` |  |
| zitadel.database.database | string | `"zitadel"` |  |
| zitadel.database.dsnRef.key | string | `"dsn"` |  |
| zitadel.database.dsnRef.name | string | `""` |  |
| zitadel.database.host | string | `""` |  |
| zitadel.database.password | string | `nil` |  |
| zitadel.database.passwordRef.key | string | `"password"` |  |
| zitadel.database.passwordRef.name | string | `""` |  |
| zitadel.database.port | int | `5432` |  |
| zitadel.database.sslmode | string | `"prefer"` |  |
| zitadel.database.tls.caCertRef.key | string | `"ca.crt"` |  |
| zitadel.database.tls.caCertRef.name | string | `""` |  |
| zitadel.database.tls.clientCertRef.key | string | `"tls.crt"` |  |
| zitadel.database.tls.clientCertRef.name | string | `""` |  |
| zitadel.database.tls.clientKeyRef.key | string | `"tls.key"` |  |
| zitadel.database.tls.clientKeyRef.name | string | `""` |  |
| zitadel.database.user | string | `"postgres"` |  |
| zitadel.events.export.enabled | string | `nil` |  |
| zitadel.events.export.interval | string | `""` |  |
| zitadel.events.policy.decisions | string | `""` |  |
| zitadel.events.request.flushWait | string | `""` |  |
| zitadel.events.retention.enabled | string | `nil` |  |
| zitadel.events.retention.interval | string | `""` |  |
| zitadel.events.retention.triggerSecretRef.key | string | `"trigger-secret"` |  |
| zitadel.events.retention.triggerSecretRef.name | string | `""` |  |
| zitadel.events.retention.window | string | `""` |  |
| zitadel.httpclient.allowHttpsDowngrade | string | `nil` |  |
| zitadel.httpclient.allowList | list | `[]` |  |
| zitadel.httpclient.denyList | list | `[]` |  |
| zitadel.httpclient.maxBodySize | string | `nil` |  |
| zitadel.httpclient.maxRedirects | string | `nil` |  |
| zitadel.httpclient.timeout | string | `""` |  |
| zitadel.idleTimeout | string | `""` |  |
| zitadel.instrumentation.idleFlush | string | `""` |  |
| zitadel.instrumentation.serviceName | string | `""` |  |
| zitadel.instrumentation.trace.fraction | string | `nil` |  |
| zitadel.instrumentation.trace.trustRemoteSpans | string | `nil` |  |
| zitadel.jobs.backoffCap | string | `""` |  |
| zitadel.jobs.concurrency | string | `nil` |  |
| zitadel.jobs.heartbeatInterval | string | `""` |  |
| zitadel.jobs.leaseBy | string | `""` |  |
| zitadel.jobs.leaseDuration | string | `""` |  |
| zitadel.jobs.maxAttempts | string | `nil` |  |
| zitadel.jobs.pollInterval | string | `""` |  |
| zitadel.jobs.retain | string | `""` |  |
| zitadel.jobs.takeBatchSize | string | `nil` |  |
| zitadel.jobs.triggerSecretRef.key | string | `"trigger-secret"` |  |
| zitadel.jobs.triggerSecretRef.name | string | `""` |  |
| zitadel.keys.crypterLruCacheSize | string | `nil` |  |
| zitadel.keys.publicSigningKeyLruCacheSize | string | `nil` |  |
| zitadel.keys.signingKeyLruCacheSize | string | `nil` |  |
| zitadel.logging.addSource | string | `nil` |  |
| zitadel.logging.errors.reportLocation | string | `nil` |  |
| zitadel.logging.errors.stackTrace | string | `nil` |  |
| zitadel.logging.format | string | `""` |  |
| zitadel.logging.level | string | `""` |  |
| zitadel.logging.streams | list | `[]` |  |
| zitadel.masterkey | string | `""` |  |
| zitadel.masterkeyRef.key | string | `"masterkey"` |  |
| zitadel.masterkeyRef.name | string | `""` |  |
| zitadel.mcp.enabled | string | `nil` |  |
| zitadel.oauth.clientDocumentHosts | list | `[]` |  |
| zitadel.oauth.clientDocuments | string | `nil` |  |
| zitadel.oauth.consentSkip | string | `nil` |  |
| zitadel.oauth.enabled | string | `nil` |  |
| zitadel.oauth.firstPartyClients | list | `[]` |  |
| zitadel.oauth.jwksMaxAge | string | `""` |  |
| zitadel.origins.sharedHosts | object | `{}` |  |
| zitadel.passwordHasher.concurrency.maxOperations | string | `nil` |  |
| zitadel.passwordHasher.concurrency.maxWait | string | `""` |  |
| zitadel.passwordHasher.concurrency.memoryBudget | string | `nil` |  |
| zitadel.passwordHasher.hasher.algorithm | string | `""` |  |
| zitadel.passwordHasher.hasher.memory | string | `nil` |  |
| zitadel.passwordHasher.hasher.threads | string | `nil` |  |
| zitadel.passwordHasher.hasher.time | string | `nil` |  |
| zitadel.personalAccessTokens.enabled | string | `nil` |  |
| zitadel.platform.bootstrapProject | string | `nil` |  |
| zitadel.platform.operators | list | `[]` |  |
| zitadel.platform.projectId | string | `""` |  |
| zitadel.platform.rootUserId | string | `""` |  |
| zitadel.proxy.http | string | `""` |  |
| zitadel.proxy.https | string | `""` |  |
| zitadel.proxy.noProxy | string | `""` |  |
| zitadel.publicBase | string | `""` |  |
| zitadel.requestIdHeader | string | `""` |  |
| zitadel.schema.builtinPublicBase | string | `""` |  |
| zitadel.schema.lruCacheSize | string | `nil` |  |
| zitadel.schema.resolveTimeout | string | `""` |  |
| zitadel.servicePing.enabled | string | `nil` |  |
| zitadel.servicePing.interval | string | `""` |  |
| zitadel.servicePing.mixpanelEndpoint | string | `""` |  |
| zitadel.servicePing.mixpanelTokenRef.key | string | `"mixpanel-token"` |  |
| zitadel.servicePing.mixpanelTokenRef.name | string | `""` |  |
| zitadel.servicePing.vercelEndpoint | string | `""` |  |
| zitadel.session.defaultTtl | string | `""` |  |
| zitadel.session.gc.batchSize | string | `nil` |  |
| zitadel.session.gc.enabled | string | `nil` |  |
| zitadel.session.gc.period | string | `""` |  |
| zitadel.session.maxTtl | string | `""` |  |
| zitadel.timezone | string | `""` |  |
| zitadel.trustedCA.configMapName | string | `""` |  |
| zitadel.trustedCA.secretName | string | `""` |  |
| zitadel.trustedProxyHops | string | `nil` |  |
| zitadel.userFiles | object | `{}` |  |
| zitadel.userFilesRef.keys | list | `[]` |  |
| zitadel.userFilesRef.name | string | `""` |  |

## Contributing

### Validate the chart

From the repository root:

```bash
turbo run lint --filter=helm
```

### Test the chart

The smoke and acceptance tests start a K3s cluster and need Docker:

```bash
turbo run test:cluster --filter=helm
```
