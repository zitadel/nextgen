{{/*
Expand the name of the chart.
*/}}
{{- define "zitadel.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "zitadel.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "zitadel.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "zitadel.labels" -}}
helm.sh/chart: {{ include "zitadel.chart" . }}
{{ include "zitadel.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.commonLabels }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{/*
Common selector labels
*/}}
{{- define "zitadel.selectorLabels" -}}
app.kubernetes.io/name: {{ include "zitadel.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Component selector label
*/}}
{{- define "componentSelectorLabel" -}}
app.kubernetes.io/component: {{ . }}
{{- end }}

{{/*
Migrate job labels
*/}}
{{- define "zitadel.migrate.labels" -}}
{{ include "zitadel.labels" . }}
{{ include "componentSelectorLabel" "migrate" }}
{{- end }}

{{/*
Migrate job selector labels
*/}}
{{- define "zitadel.migrate.selectorLabels" -}}
{{ include "zitadel.selectorLabels" . }}
{{ include "componentSelectorLabel" "migrate" }}
{{- end }}

{{/*
Seed job labels
*/}}
{{- define "zitadel.seed.labels" -}}
{{ include "zitadel.labels" . }}
{{ include "componentSelectorLabel" "seed" }}
{{- end }}

{{/*
Seed job selector labels
*/}}
{{- define "zitadel.seed.selectorLabels" -}}
{{ include "zitadel.selectorLabels" . }}
{{ include "componentSelectorLabel" "seed" }}
{{- end }}

{{/*
Server labels
*/}}
{{- define "zitadel.server.labels" -}}
{{ include "zitadel.labels" . }}
{{ include "componentSelectorLabel" "server" }}
{{- end }}

{{/*
Server selector labels
*/}}
{{- define "zitadel.server.selectorLabels" -}}
{{ include "zitadel.selectorLabels" . }}
{{ include "componentSelectorLabel" "server" }}
{{- end }}

{{/*
ServiceAccount name
*/}}
{{- define "zitadel.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "zitadel.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
ConfigMap name
*/}}
{{- define "zitadel.configmapName" -}}
{{- if .Values.configMap.immutable }}
{{- printf "%s-config-%s" (include "zitadel.fullname" .) (include "zitadel.config" . | sha256sum | trunc 8) }}
{{- else }}
{{- printf "%s-config" (include "zitadel.fullname" .) }}
{{- end }}
{{- end }}

{{/*
Masterkey Secret name.
Uses masterkeyRef.name if set, otherwise generates a name.
*/}}
{{- define "zitadel.masterkeySecretName" -}}
{{- if .Values.zitadel.masterkeyRef.name }}
{{- .Values.zitadel.masterkeyRef.name }}
{{- else }}
{{- printf "%s-masterkey" (include "zitadel.fullname" .) }}
{{- end }}
{{- end }}

{{/*
Masterkey Secret key.
*/}}
{{- define "zitadel.masterkeySecretKey" -}}
{{- .Values.zitadel.masterkeyRef.key | default "masterkey" }}
{{- end }}

{{/*
Data directory the server uses. The master key Secret is mounted under its
master-keys directory, where the server looks for key files.
*/}}
{{- define "zitadel.dataDir" -}}
/var/lib/zitadel/nextgen-data
{{- end }}

{{/*
Volume that holds the master key as the file master-key.jwk.
*/}}
{{- define "zitadel.masterkeyVolume" -}}
- name: masterkey
  secret:
    secretName: {{ include "zitadel.masterkeySecretName" . }}
    defaultMode: 292
    items:
      - key: {{ include "zitadel.masterkeySecretKey" . }}
        path: master-key.jwk
{{- end }}

{{/*
Mount of the master key volume where the server discovers key files.
*/}}
{{- define "zitadel.masterkeyVolumeMount" -}}
- name: masterkey
  mountPath: {{ include "zitadel.dataDir" . }}/master-keys
  readOnly: true
{{- end }}

{{/*
True (non-empty) when no external database is configured: the server then
keeps its data in a SQLite file on the data directory, with no jobs.
*/}}
{{- define "zitadel.standalone" -}}
{{- $db := .Values.zitadel.config.database | default dict }}
{{- $variable := false }}
{{- range .Values.container.extraEnvVars }}
{{- if has .name (list "NEXTGEN_DATABASE_POSTGRES" "DATABASE_URL") }}{{ $variable = true }}{{ end }}
{{- end }}
{{- if not (or .Values.zitadel.database.host .Values.zitadel.database.dsnRef.name $variable (and $db (not (hasKey $db "sqlite")))) }}true{{ end -}}
{{- end }}

{{/*
Where the database migrates: "job" (a Helm hook job before the rollout),
"initContainer" (an init container on every pod, serialized by the server's
database lock) or "server" (the server migrates as it starts). Without an
external database the server always migrates itself.
*/}}
{{- define "zitadel.migrationMode" -}}
{{- if include "zitadel.standalone" . -}}server{{- else -}}{{ .Values.migrationMode }}{{- end -}}
{{- end }}

{{/*
True (non-empty) when the migrate job runs.
*/}}
{{- define "zitadel.migrateJobEnabled" -}}
{{- if eq (include "zitadel.migrationMode" .) "job" }}true{{ end -}}
{{- end }}

{{/*
True (non-empty) when every pod runs the migration in an init container.
*/}}
{{- define "zitadel.migrateInitContainerEnabled" -}}
{{- if eq (include "zitadel.migrationMode" .) "initContainer" }}true{{ end -}}
{{- end }}

{{/*
True (non-empty) when the seed job runs: the job migration mode only. In the
other modes the server seeds as it starts.
*/}}
{{- define "zitadel.seedJobEnabled" -}}
{{- if and .Values.seedJob.enabled (include "zitadel.migrateJobEnabled" .) }}true{{ end -}}
{{- end }}

{{/*
The PostgreSQL DSN environment variable: from dsnRef when set, otherwise from
the Secret the chart builds out of the host fields. Nothing for SQLite.
*/}}
{{- define "zitadel.dsnEnv" -}}
{{- if .Values.zitadel.database.dsnRef.name }}
- name: NEXTGEN_DATABASE_POSTGRES
  valueFrom:
    secretKeyRef:
      name: {{ .Values.zitadel.database.dsnRef.name }}
      key: {{ .Values.zitadel.database.dsnRef.key | default "dsn" }}
{{- else if .Values.zitadel.database.host }}
- name: NEXTGEN_DATABASE_POSTGRES
  valueFrom:
    secretKeyRef:
      name: {{ include "zitadel.dbSecretName" . }}
      key: dsn
{{- else if not (hasKey (.Values.zitadel.config.database | default dict) "postgres") }}
{{- /* A DATABASE_URL among the extra variables reaches the server under the name it reads. */}}
{{- $names := list }}
{{- range .Values.container.extraEnvVars }}{{ $names = append $names .name }}{{ end }}
{{- if not (has "NEXTGEN_DATABASE_POSTGRES" $names) }}
{{- range .Values.container.extraEnvVars }}
{{- if eq .name "DATABASE_URL" }}
{{ tpl (toYaml (list (set (deepCopy .) "name" "NEXTGEN_DATABASE_POSTGRES"))) $ }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Volume for the data directory: the SQLite file lives here.
*/}}
{{- define "zitadel.dataVolume" -}}
- name: data
  persistentVolumeClaim:
    claimName: {{ .Values.persistence.existingClaim | default (printf "%s-data" (include "zitadel.fullname" .)) }}
{{- end }}

{{/*
Database DSN Secret name.
*/}}
{{- define "zitadel.dbSecretName" -}}
{{- if .Values.databaseSecret.immutable }}
{{- printf "%s-db-%s" (include "zitadel.fullname" .) (printf "%s%s" (include "zitadel.dsn" .) (.Values.zitadel.database.password | default "") | sha256sum | trunc 8) }}
{{- else }}
{{- printf "%s-db" (include "zitadel.fullname" .) }}
{{- end }}
{{- end }}

{{/*
Database password Secret name.
Uses passwordRef.name if set, otherwise the chart-managed password secret.
*/}}
{{- define "zitadel.dbPasswordSecretName" -}}
{{- if .Values.zitadel.database.passwordRef.name }}
{{- .Values.zitadel.database.passwordRef.name }}
{{- else }}
{{- include "zitadel.dbSecretName" . }}
{{- end }}
{{- end }}

{{/*
Database password Secret key.
*/}}
{{- define "zitadel.dbPasswordSecretKey" -}}
{{- if .Values.zitadel.database.passwordRef.name -}}
{{- .Values.zitadel.database.passwordRef.key | default "password" -}}
{{- else -}}
password
{{- end -}}
{{- end }}

{{/*
Liveness probe path
*/}}
{{- define "zitadel.livenessProbePath" -}}
/livez
{{- end }}

{{/*
Readiness probe path
*/}}
{{- define "zitadel.readinessProbePath" -}}
/readyz
{{- end }}

{{/*
Startup probe path
*/}}
{{- define "zitadel.startupProbePath" -}}
/readyz
{{- end }}

{{/*
Return the image name
*/}}
{{- define "zitadel.image" -}}
{{- $tag := .Values.image.tag | default .Chart.AppVersion }}
{{- $registry := .Values.global.imageRegistry }}
{{- $repository := .Values.image.repository }}
{{- if $registry }}
{{- $repository = printf "%s/%s" $registry (regexReplaceAll "^(localhost|[^/]*[.:][^/]*)/" .Values.image.repository "") }}
{{- end }}
{{- if .Values.image.digest }}
{{- printf "%s:%s@%s" $repository $tag .Values.image.digest }}
{{- else }}
{{- printf "%s:%s" $repository $tag }}
{{- end }}
{{- end }}

{{/*
Origin the deployment is reached at: zitadel.publicBase, else the ingress
hostname, else empty (the server's own default applies).
*/}}
{{- define "zitadel.publicBase" -}}
{{- if .Values.zitadel.publicBase }}
{{- .Values.zitadel.publicBase }}
{{- else if and .Values.ingress.enabled .Values.ingress.hostname }}
{{- printf "%s://%s" (ternary "https" "http" (not (empty .Values.ingress.tls))) (tpl .Values.ingress.hostname .) }}
{{- else if and .Values.httpRoute.enabled .Values.httpRoute.hostnames }}
{{- printf "https://%s" (first .Values.httpRoute.hostnames) }}
{{- else if and .Values.route.enabled .Values.route.host }}
{{- printf "%s://%s" (ternary "https" "http" (not (empty .Values.route.tls))) .Values.route.host }}
{{- else }}
{{- printf "http://localhost:%d" (int .Values.service.ports.http) }}
{{- end }}
{{- end }}

{{/*
Pod security context: every field of the Kubernetes object, as set under
pod.securityContext (enabled switches it off).
*/}}
{{- define "zitadel.podSecurityContext" -}}
{{- $ctx := omit .Values.pod.securityContext "enabled" }}
{{- if include "zitadel.openshift" . }}{{ $ctx = omit $ctx "runAsUser" "runAsGroup" "fsGroup" "seccompProfile" }}{{ end }}
{{- toYaml $ctx }}
{{- end }}

{{/*
Container security context: every field of the Kubernetes object, as set
under container.securityContext (enabled switches it off).
*/}}
{{- define "zitadel.containerSecurityContext" -}}
{{- $ctx := omit .Values.container.securityContext "enabled" }}
{{- if include "zitadel.openshift" . }}{{ $ctx = omit $ctx "runAsUser" "runAsGroup" "seccompProfile" }}{{ end }}
{{- toYaml $ctx }}
{{- end }}

{{/*
Pod spec fields that are written only when set.
*/}}
{{- define "zitadel.podExtras" -}}
{{- if not (kindIs "invalid" .Values.pod.hostUsers) }}
hostUsers: {{ .Values.pod.hostUsers }}
{{- end }}
{{- if not (kindIs "invalid" .Values.pod.setHostnameAsFQDN) }}
setHostnameAsFQDN: {{ .Values.pod.setHostnameAsFQDN }}
{{- end }}
{{- with .Values.pod.preemptionPolicy }}
preemptionPolicy: {{ . }}
{{- end }}
{{- with .Values.pod.os }}
os:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.pod.readinessGates }}
readinessGates:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.pod.schedulingGates }}
schedulingGates:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.pod.resourceClaims }}
resourceClaims:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/*
Secret that holds the bootstrap user files: the one the chart builds from
zitadel.userFiles, or the one zitadel.userFilesRef names.
*/}}
{{- define "zitadel.userFilesSecretName" -}}
{{- if .Values.zitadel.userFilesRef.name }}
{{- .Values.zitadel.userFilesRef.name }}
{{- else if .Values.userFilesSecret.immutable }}
{{- printf "%s-users-%s" (include "zitadel.fullname" .) (toJson .Values.zitadel.userFiles | sha256sum | trunc 8) }}
{{- else }}
{{- printf "%s-users" (include "zitadel.fullname" .) }}
{{- end }}
{{- end }}

{{/*
File names of the bootstrap user files, as a JSON array.
*/}}
{{- define "zitadel.userFileNames" -}}
{{- if .Values.zitadel.userFilesRef.name }}
{{- .Values.zitadel.userFilesRef.keys | toJson }}
{{- else }}
{{- keys .Values.zitadel.userFiles | sortAlpha | toJson }}
{{- end }}
{{- end }}

{{/*
True (non-empty) when there are bootstrap user files.
*/}}
{{- define "zitadel.userFilesEnabled" -}}
{{- if or .Values.zitadel.userFiles .Values.zitadel.userFilesRef.name }}true{{ end -}}
{{- end }}

{{/*
True (non-empty) when the server imports the user files itself: it seeds at
start because no seed job runs.
*/}}
{{- define "zitadel.userFilesOnServer" -}}
{{- if and (include "zitadel.userFilesEnabled" .) (not (include "zitadel.seedJobEnabled" .)) }}true{{ end -}}
{{- end }}

{{/*
The --user-file arguments, one pair per file.
*/}}
{{- define "zitadel.userFileArgs" -}}
{{- range (include "zitadel.userFileNames" . | fromJsonArray) }}
- --user-file
- {{ printf "/etc/nextgen-users/%s" . | quote }}
{{- end }}
{{- end }}

{{/*
Volume and mount of the bootstrap user files.
*/}}
{{- define "zitadel.userFilesVolume" -}}
- name: user-files
  secret:
    secretName: {{ include "zitadel.userFilesSecretName" . }}
{{- end }}
{{- define "zitadel.userFilesVolumeMount" -}}
- name: user-files
  mountPath: /etc/nextgen-users
  readOnly: true
{{- end }}

{{/*
Platform settings, as environment variables: where the server runs and how it
is operated. Master keys come from files, never a generated key, so every
replica and job unwraps with the same key. A setting left unset is not
written, so the server's own default applies.
*/}}
{{- define "zitadel.platformEnv" -}}
- name: NEXTGEN_SERVER_DATA_DIR
  value: {{ include "zitadel.dataDir" . | quote }}
- name: NEXTGEN_SERVER_ADDRESS
  value: {{ printf ":%d" (int .Values.container.ports.http) | quote }}
- name: NEXTGEN_SERVER_GENERATE_MASTER_KEY
  value: "false"
{{- with .Values.zitadel.idleTimeout }}
- name: NEXTGEN_SERVER_IDLE_TIMEOUT
  value: {{ . | quote }}
{{- end }}
{{- with .Values.zitadel.logging.level }}
- name: NEXTGEN_INSTRUMENTATION_LOG_LEVEL
  value: {{ . | quote }}
{{- end }}
{{- with .Values.zitadel.logging.format }}
- name: NEXTGEN_INSTRUMENTATION_LOG_FORMAT
  value: {{ . | quote }}
{{- end }}
{{- if .Values.metrics.enabled }}
- name: NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE
  value: "prometheus"
{{- end }}
{{- if .Values.container.podIdentityEnv }}
- name: POD_NAME
  valueFrom:
    fieldRef:
      fieldPath: metadata.name
- name: POD_NAMESPACE
  valueFrom:
    fieldRef:
      fieldPath: metadata.namespace
- name: POD_IP
  valueFrom:
    fieldRef:
      fieldPath: status.podIP
- name: NODE_NAME
  valueFrom:
    fieldRef:
      fieldPath: spec.nodeName
{{- end }}
{{- with .Values.zitadel.timezone }}
- name: TZ
  value: {{ . | quote }}
{{- end }}
{{- with .Values.zitadel.proxy.http }}
- name: HTTP_PROXY
  value: {{ . | quote }}
{{- end }}
{{- with .Values.zitadel.proxy.https }}
- name: HTTPS_PROXY
  value: {{ . | quote }}
{{- end }}
{{- if or .Values.zitadel.proxy.http .Values.zitadel.proxy.https }}
- name: NO_PROXY
  value: {{ .Values.zitadel.proxy.noProxy | default "localhost,127.0.0.1,.svc,.cluster.local" | quote }}
{{- end }}
{{- if include "zitadel.trustedCAEnabled" . }}
- name: SSL_CERT_DIR
  value: "/etc/ssl/certs:/etc/zitadel/ca"
{{- end }}
{{- end }}

{{/*
Extra CA certificates the server trusts for outbound TLS (identity providers,
webhooks), mounted from a Secret or a ConfigMap as a directory. The system
bundle stays trusted.
*/}}
{{- define "zitadel.trustedCAEnabled" -}}
{{- if and .Values.zitadel.trustedCA.secretName .Values.zitadel.trustedCA.configMapName }}
{{- fail "zitadel.trustedCA.secretName and zitadel.trustedCA.configMapName are mutually exclusive: set one" }}
{{- end }}
{{- if or .Values.zitadel.trustedCA.secretName .Values.zitadel.trustedCA.configMapName }}true{{ end }}
{{- end }}

{{- define "zitadel.trustedCAVolume" -}}
{{- if include "zitadel.trustedCAEnabled" . }}
- name: trusted-ca
  {{- if .Values.zitadel.trustedCA.secretName }}
  secret:
    secretName: {{ .Values.zitadel.trustedCA.secretName }}
  {{- else }}
  configMap:
    name: {{ .Values.zitadel.trustedCA.configMapName }}
  {{- end }}
{{- end }}
{{- end }}

{{- define "zitadel.trustedCAVolumeMount" -}}
{{- if include "zitadel.trustedCAEnabled" . }}
- name: trusted-ca
  mountPath: /etc/zitadel/ca
  readOnly: true
{{- end }}
{{- end }}

{{/*
Application settings, as the server's configuration file: the chart's
settings, then zitadel.config on top. A setting left unset (null or empty) is
not written, so the server's own default applies.
*/}}
{{- define "zitadel.config" -}}
{{- $z := .Values.zitadel -}}
{{- $server := dict -}}
{{- with (include "zitadel.publicBase" .) }}{{ $_ := set $server "public_base" . }}{{ end -}}
{{- if not (kindIs "invalid" $z.console.enabled) }}{{ $_ := set $server "console_enabled" $z.console.enabled }}{{ end -}}
{{- with $z.console.path }}{{ $_ := set $server "console_path" . }}{{ end -}}
{{- with $z.console.origins }}{{ $_ := set $server "console_origins" . }}{{ end -}}
{{- if not (kindIs "invalid" $z.trustedProxyHops) }}{{ $_ := set $server "trusted_proxy_hops" $z.trustedProxyHops }}{{ end -}}
{{- with $z.requestIdHeader }}{{ $_ := set $server "request_id_header" . }}{{ end -}}
{{- $config := dict "server" $server -}}
{{- $platform := dict -}}
{{- if not (kindIs "invalid" $z.platform.bootstrapProject) }}{{ $_ := set $platform "bootstrap_project" $z.platform.bootstrapProject }}{{ end -}}
{{- with $z.platform.projectId }}{{ $_ := set $platform "project_id" . }}{{ end -}}
{{- with $z.platform.operators }}{{ $_ := set $platform "operators" . }}{{ end -}}
{{- with $z.platform.rootUserId }}{{ $_ := set $platform "root_user_id" . }}{{ end -}}
{{- if $platform }}{{ $_ := set $config "platform" $platform }}{{ end -}}
{{- $oauth := dict -}}
{{- if not (kindIs "invalid" $z.oauth.enabled) }}{{ $_ := set $oauth "enabled" $z.oauth.enabled }}{{ end -}}
{{- with $z.oauth.jwksMaxAge }}{{ $_ := set $oauth "jwks_max_age" . }}{{ end -}}
{{- if not (kindIs "invalid" $z.oauth.clientDocuments) }}{{ $_ := set $oauth "client_documents" $z.oauth.clientDocuments }}{{ end -}}
{{- with $z.oauth.clientDocumentHosts }}{{ $_ := set $oauth "client_document_hosts" . }}{{ end -}}
{{- if not (kindIs "invalid" $z.oauth.consentSkip) }}{{ $_ := set $oauth "consent_skip" $z.oauth.consentSkip }}{{ end -}}
{{- with $z.oauth.firstPartyClients }}{{ $_ := set $oauth "first_party_clients" . }}{{ end -}}
{{- if $oauth }}{{ $_ := set $config "oauth" $oauth }}{{ end -}}
{{- if not (kindIs "invalid" $z.personalAccessTokens.enabled) }}{{ $_ := set $config "personal_access_tokens" (dict "enabled" $z.personalAccessTokens.enabled) }}{{ end -}}
{{- if not (kindIs "invalid" $z.mcp.enabled) }}{{ $_ := set $config "mcp" (dict "enabled" $z.mcp.enabled) }}{{ end -}}
{{- if not (kindIs "invalid" $z.consoleAnalytics.enabled) }}{{ $_ := set $config "console" (dict "analytics" (dict "enabled" $z.consoleAnalytics.enabled)) }}{{ end -}}
{{- range $key := list "session" "passwordHasher" "schema" "keys" "httpclient" "origins" "jobs" "events" "servicePing" }}
{{- $c := include "zitadel.compact" (get $z $key) | fromJson }}
{{- if hasKey $c "v" }}{{ $_ := set $config ($key | snakecase) (get $c "v") }}{{ end }}
{{- end }}
{{- $inst := include "zitadel.compact" (dict "serviceName" $z.instrumentation.serviceName "idleFlush" $z.instrumentation.idleFlush "trace" $z.instrumentation.trace "log" (omit $z.logging "level" "format")) | fromJson }}
{{- if hasKey $inst "v" }}{{ $_ := set $config "instrumentation" (get $inst "v") }}{{ end }}
{{- toYaml (mustMergeOverwrite $config (deepCopy $z.config)) }}
{{- end }}

{{/*
Compact a value for the config file: a map keeps only its set keys, written in
snake_case (a key ending in Ref is left out); null, an empty string, an empty
list and an empty map count as unset. The result is {"v": value}, or {} when
nothing is set.
*/}}
{{- define "zitadel.compact" -}}
{{- $v := . -}}
{{- if kindIs "map" $v }}
{{- $out := dict }}
{{- range $k, $x := $v }}
{{- if not (hasSuffix "Ref" $k) }}
{{- $c := include "zitadel.compact" $x | fromJson }}
{{- if hasKey $c "v" }}{{ $_ := set $out ($k | snakecase) (get $c "v") }}{{ end }}
{{- end }}
{{- end }}
{{- if $out }}{{ dict "v" $out | toJson }}{{ else }}{}{{ end }}
{{- else if or (kindIs "slice" $v) (kindIs "string" $v) }}
{{- if $v }}{{ dict "v" $v | toJson }}{{ else }}{}{{ end }}
{{- else if kindIs "invalid" $v }}{}
{{- else }}{{ dict "v" $v | toJson }}
{{- end }}
{{- end }}

{{/*
Environment variables for the secrets the server reads from the environment,
each from an existing Secret: a setting stays out of the ConfigMap.
*/}}
{{- define "zitadel.secretRefEnv" -}}
{{- $z := .Values.zitadel -}}
{{- range $item := list (dict "env" "NEXTGEN_JOBS_TRIGGER_SECRET" "ref" $z.jobs.triggerSecretRef) (dict "env" "NEXTGEN_EVENTS_RETENTION_TRIGGER_SECRET" "ref" $z.events.retention.triggerSecretRef) (dict "env" "NEXTGEN_SERVICE_PING_MIXPANEL_TOKEN" "ref" $z.servicePing.mixpanelTokenRef) }}
{{- if $item.ref.name }}
- name: {{ $item.env }}
  valueFrom:
    secretKeyRef:
      name: {{ $item.ref.name }}
      key: {{ $item.ref.key }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Namespace the resources go in: namespaceOverride, else the release namespace.
*/}}
{{- define "zitadel.namespace" -}}
{{- default .Release.Namespace .Values.namespaceOverride }}
{{- end }}

{{/*
True (non-empty) on OpenShift, or when forced: the security contexts then leave
out the user, group and seccomp fields so the platform assigns them.
*/}}
{{- define "zitadel.openshift" -}}
{{- $mode := .Values.global.compatibility.openshift.adaptSecurityContext }}
{{- if or (eq $mode "force") (and (eq $mode "auto") (.Capabilities.APIVersions.Has "security.openshift.io/v1/SecurityContextConstraints")) }}true{{ end -}}
{{- end }}

{{/*
Image pull secrets: the global ones, then the pod's own.
*/}}
{{- define "zitadel.imagePullSecrets" -}}
{{- with (concat .Values.global.imagePullSecrets .Values.pod.imagePullSecrets) }}
{{- toYaml . }}
{{- end }}
{{- end }}

{{/*
Render a value that may hold templates: a string, or any YAML structure.
Takes a dict with value and context.
*/}}
{{- define "zitadel.tplvalue" -}}
{{- if typeIs "string" .value }}
{{- tpl .value .context }}
{{- else }}
{{- tpl (toYaml .value) .context }}
{{- end }}
{{- end }}

{{/*
Pod affinity: the affinity setting as given, else the node and pod presets.
Takes a dict with ctx (the root) and affinity.
*/}}
{{- define "zitadel.affinity" -}}
{{- $ctx := .ctx -}}
{{- if .affinity -}}
{{- toYaml .affinity -}}
{{- else -}}
{{- $out := dict -}}
{{- $p := $ctx.Values.pod -}}
{{- if and $p.nodeAffinityPreset.type $p.nodeAffinityPreset.key $p.nodeAffinityPreset.values -}}
{{- $expr := dict "matchExpressions" (list (dict "key" $p.nodeAffinityPreset.key "operator" "In" "values" $p.nodeAffinityPreset.values)) -}}
{{- if eq $p.nodeAffinityPreset.type "hard" -}}
{{- $_ := set $out "nodeAffinity" (dict "requiredDuringSchedulingIgnoredDuringExecution" (dict "nodeSelectorTerms" (list $expr))) -}}
{{- else if eq $p.nodeAffinityPreset.type "soft" -}}
{{- $_ := set $out "nodeAffinity" (dict "preferredDuringSchedulingIgnoredDuringExecution" (list (dict "weight" 1 "preference" $expr))) -}}
{{- end -}}
{{- end -}}
{{- $term := dict "labelSelector" (dict "matchLabels" (include "zitadel.server.selectorLabels" $ctx | fromYaml)) "topologyKey" "kubernetes.io/hostname" -}}
{{- if eq $p.podAntiAffinityPreset "hard" -}}
{{- $_ := set $out "podAntiAffinity" (dict "requiredDuringSchedulingIgnoredDuringExecution" (list $term)) -}}
{{- else if eq $p.podAntiAffinityPreset "soft" -}}
{{- $_ := set $out "podAntiAffinity" (dict "preferredDuringSchedulingIgnoredDuringExecution" (list (dict "weight" 1 "podAffinityTerm" $term))) -}}
{{- end -}}
{{- if $out }}{{ toYaml $out }}{{ end -}}
{{- end -}}
{{- end }}

{{/*
The database TLS files as one projected volume mounted as a directory, so a
renewed certificate reaches running pods. Its files are mode 0444: a narrower
mode makes them unreadable where the pod has no fsGroup.
*/}}
{{- define "zitadel.dbCertsEnabled" -}}
{{- if or .Values.zitadel.database.tls.caCertRef.name .Values.zitadel.database.tls.clientCertRef.name }}true{{ end }}
{{- end }}

{{- define "zitadel.dbCertsVolume" -}}
{{- if include "zitadel.dbCertsEnabled" . }}
- name: db-certs
  projected:
    sources:
      {{- with .Values.zitadel.database.tls.caCertRef }}
      {{- if .name }}
      - secret:
          name: {{ .name }}
          items:
            - key: {{ .key }}
              path: ca.crt
              mode: 292
      {{- end }}
      {{- end }}
      {{- with .Values.zitadel.database.tls.clientCertRef }}
      {{- if .name }}
      - secret:
          name: {{ .name }}
          items:
            - key: {{ .key }}
              path: tls.crt
              mode: 292
      {{- end }}
      {{- end }}
      {{- with .Values.zitadel.database.tls.clientKeyRef }}
      {{- if .name }}
      - secret:
          name: {{ .name }}
          items:
            - key: {{ .key }}
              path: tls.key
              mode: 292
      {{- end }}
      {{- end }}
{{- end }}
{{- end }}

{{- define "zitadel.dbCertsVolumeMount" -}}
{{- if include "zitadel.dbCertsEnabled" . }}
- name: db-certs
  mountPath: /etc/zitadel/db-certs
  readOnly: true
{{- end }}
{{- end }}
