[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/zitadel)](https://artifacthub.io/packages/search?repo=zitadel)

# Zitadel Nextgen

![Version: 0.1.0](https://img.shields.io/badge/Version-0.1.0-informational?style=flat-square) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square) ![AppVersion: v0.0.0](https://img.shields.io/badge/AppVersion-v0.0.0-informational?style=flat-square)

## A Better Identity and Access Management Solution

Identity infrastructure, simplified for you.

Learn more about Zitadel by checking out the [source repository on GitHub](https://github.com/zitadel/nextgen)

## What's in the Chart

This chart deploys the Zitadel nextgen single-binary server. It includes:

- A Deployment running the Zitadel server
- An init Job (database schema migration)
- A setup Job (application bootstrap)
- Optional Ingress, HTTPRoute, ServiceMonitor, HPA, PDB, and NetworkPolicy

## Install the Chart

```bash
helm repo add zitadel https://zitadel.github.io/nextgen-helm
helm install zitadel zitadel/zitadel \
  --set zitadel.database.host=my-postgres.default.svc
```

## Configuring PostgreSQL

Zitadel requires a PostgreSQL database. The chart assembles the connection
string internally from discrete fields under `zitadel.database`. You only need
to provide the host and optionally a password or TLS certificates depending on
your setup.

### Basic connection (trust authentication)

If your PostgreSQL instance allows trust authentication, set only the host.
The chart defaults to user `postgres`, port `5432`, database `zitadel`, and
`sslmode=disable`.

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

The Zitadel chart uses Helm hooks for the init/setup jobs and masterkey secret.
These are not garbage collected by `helm uninstall`. To remove them:

```bash
helm uninstall my-zitadel
kubectl delete job,secret,configmap,serviceaccount \
  --selector app.kubernetes.io/name=zitadel,app.kubernetes.io/managed-by=Helm
```

## Requirements

Kubernetes: `>= 1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| affinity | object | `{}` |  |
| annotations | object | `{}` |  |
| args | list | `[]` |  |
| automountServiceAccountToken | bool | `false` |  |
| autoscaling.annotations | object | `{}` |  |
| autoscaling.behavior | object | `{}` |  |
| autoscaling.enabled | bool | `false` |  |
| autoscaling.maxReplicas | int | `10` |  |
| autoscaling.metrics | list | `[]` |  |
| autoscaling.minReplicas | int | `3` |  |
| autoscaling.targetCPU | string | `""` |  |
| autoscaling.targetMemory | string | `""` |  |
| command | list | `[]` |  |
| commonAnnotations | object | `{}` |  |
| commonLabels | object | `{}` |  |
| containerSecurityContext.allowPrivilegeEscalation | bool | `false` |  |
| containerSecurityContext.capabilities.drop[0] | string | `"ALL"` |  |
| containerSecurityContext.enabled | bool | `true` |  |
| containerSecurityContext.privileged | bool | `false` |  |
| containerSecurityContext.readOnlyRootFilesystem | bool | `true` |  |
| containerSecurityContext.runAsGroup | int | `0` |  |
| containerSecurityContext.runAsNonRoot | bool | `true` |  |
| containerSecurityContext.runAsUser | int | `1000` |  |
| containerSecurityContext.seccompProfile.type | string | `"RuntimeDefault"` |  |
| customLivenessProbe | object | `{}` |  |
| customReadinessProbe | object | `{}` |  |
| customStartupProbe | object | `{}` |  |
| zitadel.database.host | string | `""` | PostgreSQL hostname (required) |
| zitadel.database.port | int | `5432` | PostgreSQL port |
| zitadel.database.user | string | `"postgres"` | Database user |
| zitadel.database.password | string | `""` | Database password (inline) |
| zitadel.database.passwordRef.name | string | `""` | Existing Secret name for the password |
| zitadel.database.passwordRef.key | string | `"password"` | Key within the password Secret |
| zitadel.database.database | string | `"zitadel"` | Database name |
| zitadel.database.sslmode | string | `"disable"` | PostgreSQL SSL mode |
| zitadel.database.tls.caCertRef.name | string | `""` | Secret name for CA certificate |
| zitadel.database.tls.caCertRef.key | string | `"ca.crt"` | Key within the CA cert Secret |
| zitadel.database.tls.clientCertRef.name | string | `""` | Secret name for client certificate |
| zitadel.database.tls.clientCertRef.key | string | `"tls.crt"` | Key within the client cert Secret |
| zitadel.database.tls.clientKeyRef.name | string | `""` | Secret name for client key |
| zitadel.database.tls.clientKeyRef.key | string | `"tls.key"` | Key within the client key Secret |
| diagnosticMode.args[0] | string | `"infinity"` |  |
| diagnosticMode.command[0] | string | `"sleep"` |  |
| diagnosticMode.enabled | bool | `false` |  |
| dnsConfig | object | `{}` |  |
| dnsPolicy | string | `""` |  |
| enableServiceLinks | bool | `false` |  |
| extraDeploy | list | `[]` |  |
| extraEnvVars | list | `[]` |  |
| extraEnvVarsCM | string | `""` |  |
| extraEnvVarsSecret | string | `""` |  |
| extraVolumeMounts | list | `[]` |  |
| extraVolumes | list | `[]` |  |
| fullnameOverride | string | `""` |  |
| gateway.httpRoute.annotations | object | `{}` |  |
| gateway.httpRoute.enabled | bool | `false` |  |
| gateway.httpRoute.filters | list | `[]` |  |
| gateway.httpRoute.hostnames | list | `[]` |  |
| gateway.httpRoute.labels | object | `{}` |  |
| gateway.httpRoute.parentRefs | list | `[]` |  |
| gateway.httpRoute.paths[0].path | string | `"/"` |  |
| gateway.httpRoute.paths[0].pathType | string | `"PathPrefix"` |  |
| gateway.httpRoute.rules | list | `[]` |  |
| gateway.httpRoute.timeouts | object | `{}` |  |
| hostAliases | list | `[]` |  |
| hostNetwork | bool | `false` |  |
| image.pullPolicy | string | `"IfNotPresent"` |  |
| image.repository | string | `"ghcr.io/zitadel/nextgen"` |  |
| image.tag | string | `""` |  |
| imagePullSecrets | list | `[]` |  |
| ingress.annotations | object | `{}` |  |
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
| initContainers | list | `[]` |  |
| initJob.activeDeadlineSeconds | int | `300` |  |
| initJob.annotations."helm.sh/hook" | string | `"pre-install,pre-upgrade"` |  |
| initJob.annotations."helm.sh/hook-delete-policy" | string | `"before-hook-creation"` |  |
| initJob.annotations."helm.sh/hook-weight" | string | `"1"` |  |
| initJob.backoffLimit | int | `5` |  |
| initJob.enabled | bool | `true` |  |
| initJob.initContainers | list | `[]` |  |
| initJob.podAnnotations | object | `{}` |  |
| initJob.podLabels | object | `{}` |  |
| initJob.resources | object | `{}` |  |
| initJob.sidecars | list | `[]` |  |
| initJob.ttlSecondsAfterFinished | string | `""` |  |
| lifecycleHooks | object | `{}` |  |
| livenessProbe.enabled | bool | `true` |  |
| livenessProbe.failureThreshold | int | `3` |  |
| livenessProbe.initialDelaySeconds | int | `0` |  |
| livenessProbe.periodSeconds | int | `5` |  |
| livenessProbe.successThreshold | int | `1` |  |
| livenessProbe.timeoutSeconds | int | `5` |  |
| metrics.enabled | bool | `false` |  |
| metrics.serviceMonitor.enabled | bool | `false` |  |
| metrics.serviceMonitor.honorLabels | bool | `false` |  |
| metrics.serviceMonitor.honorTimestamps | bool | `true` |  |
| metrics.serviceMonitor.interval | string | `""` |  |
| metrics.serviceMonitor.jobLabel | string | `""` |  |
| metrics.serviceMonitor.labels | object | `{}` |  |
| metrics.serviceMonitor.metricRelabelings | list | `[]` |  |
| metrics.serviceMonitor.namespace | string | `""` |  |
| metrics.serviceMonitor.path | string | `""` |  |
| metrics.serviceMonitor.podTargetLabels | list | `[]` |  |
| metrics.serviceMonitor.port | string | `""` |  |
| metrics.serviceMonitor.relabelings | list | `[]` |  |
| metrics.serviceMonitor.sampleLimit | string | `""` |  |
| metrics.serviceMonitor.scheme | string | `""` |  |
| metrics.serviceMonitor.scrapeTimeout | string | `""` |  |
| metrics.serviceMonitor.selector | object | `{}` |  |
| metrics.serviceMonitor.targetLabels | list | `[]` |  |
| metrics.serviceMonitor.targetLimit | string | `""` |  |
| metrics.serviceMonitor.tlsConfig | object | `{}` |  |
| minReadySeconds | int | `0` |  |
| nameOverride | string | `""` |  |
| networkPolicy.allowExternal | bool | `true` |  |
| networkPolicy.allowExternalEgress | bool | `true` |  |
| networkPolicy.enabled | bool | `false` |  |
| networkPolicy.extraEgress | list | `[]` |  |
| networkPolicy.extraIngress | list | `[]` |  |
| nodeSelector | object | `{}` |  |
| pdb.create | bool | `false` |  |
| pdb.maxUnavailable | string | `""` |  |
| pdb.minAvailable | string | `""` |  |
| pdb.unhealthyPodEvictionPolicy | string | `""` |  |
| podAnnotations | object | `{}` |  |
| podLabels | object | `{}` |  |
| podSecurityContext.enabled | bool | `true` |  |
| podSecurityContext.fsGroup | int | `1000` |  |
| podSecurityContext.fsGroupChangePolicy | string | `""` |  |
| podSecurityContext.runAsGroup | int | `0` |  |
| podSecurityContext.runAsNonRoot | bool | `true` |  |
| podSecurityContext.runAsUser | int | `1000` |  |
| podSecurityContext.supplementalGroups | list | `[]` |  |
| podSecurityContext.sysctls | list | `[]` |  |
| priorityClassName | string | `""` |  |
| readinessProbe.enabled | bool | `true` |  |
| readinessProbe.failureThreshold | int | `3` |  |
| readinessProbe.initialDelaySeconds | int | `0` |  |
| readinessProbe.periodSeconds | int | `5` |  |
| readinessProbe.successThreshold | int | `1` |  |
| readinessProbe.timeoutSeconds | int | `5` |  |
| replicaCount | int | `1` |  |
| resources | object | `{}` |  |
| revisionHistoryLimit | int | `10` |  |
| runtimeClassName | string | `""` |  |
| schedulerName | string | `""` |  |
| service.allocateLoadBalancerNodePorts | string | `""` |  |
| service.annotations | object | `{}` |  |
| service.clusterIP | string | `""` |  |
| service.externalTrafficPolicy | string | `""` |  |
| service.extraPorts | list | `[]` |  |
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
| service.type | string | `"ClusterIP"` |  |
| serviceAccount.annotations | object | `{}` |  |
| serviceAccount.automountServiceAccountToken | bool | `false` |  |
| serviceAccount.create | bool | `true` |  |
| serviceAccount.labels | object | `{}` |  |
| serviceAccount.name | string | `""` |  |
| setupJob.activeDeadlineSeconds | int | `300` |  |
| setupJob.annotations."helm.sh/hook" | string | `"pre-install,pre-upgrade"` |  |
| setupJob.annotations."helm.sh/hook-delete-policy" | string | `"before-hook-creation"` |  |
| setupJob.annotations."helm.sh/hook-weight" | string | `"2"` |  |
| setupJob.backoffLimit | int | `5` |  |
| setupJob.enabled | bool | `true` |  |
| setupJob.initContainers | list | `[]` |  |
| setupJob.podAnnotations | object | `{}` |  |
| setupJob.podLabels | object | `{}` |  |
| setupJob.resources | object | `{}` |  |
| setupJob.sidecars | list | `[]` |  |
| setupJob.ttlSecondsAfterFinished | string | `""` |  |
| shareProcessNamespace | bool | `false` |  |
| sidecars | list | `[]` |  |
| startupProbe.enabled | bool | `true` |  |
| startupProbe.failureThreshold | int | `30` |  |
| startupProbe.initialDelaySeconds | int | `0` |  |
| startupProbe.periodSeconds | int | `1` |  |
| startupProbe.successThreshold | int | `1` |  |
| startupProbe.timeoutSeconds | int | `5` |  |
| terminationGracePeriodSeconds | string | `""` |  |
| tls.additionalDnsNames | list | `[]` |  |
| tls.autoGenerated | bool | `false` |  |
| tls.enabled | bool | `false` |  |
| tls.existingSecret | string | `""` |  |
| tolerations | list | `[]` |  |
| topologySpreadConstraints | list | `[]` |  |
| updateStrategy.type | string | `"RollingUpdate"` |  |
| zitadel.config | object | `{}` | Additional application config rendered into nextgen.yaml ConfigMap |
| zitadel.masterkey | string | `""` | Masterkey for symmetric encryption (32 bytes, auto-generated if empty) |
| zitadel.masterkeyRef.name | string | `""` | Existing Secret name for the masterkey |
| zitadel.masterkeyRef.key | string | `"masterkey"` | Key within the masterkey Secret |

## Contributing

### Validate Helm Charts

```bash
make check
```

### Test the chart

```bash
make test
```
