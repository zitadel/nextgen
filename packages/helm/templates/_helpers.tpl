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
Init job labels
*/}}
{{- define "zitadel.init.labels" -}}
{{ include "zitadel.labels" . }}
{{ include "componentSelectorLabel" "init" }}
{{- end }}

{{/*
Init job selector labels
*/}}
{{- define "zitadel.init.selectorLabels" -}}
{{ include "zitadel.selectorLabels" . }}
{{ include "componentSelectorLabel" "init" }}
{{- end }}

{{/*
Setup job labels
*/}}
{{- define "zitadel.setup.labels" -}}
{{ include "zitadel.labels" . }}
{{ include "componentSelectorLabel" "setup" }}
{{- end }}

{{/*
Setup job selector labels
*/}}
{{- define "zitadel.setup.selectorLabels" -}}
{{ include "zitadel.selectorLabels" . }}
{{ include "componentSelectorLabel" "setup" }}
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
{{- printf "%s-config" (include "zitadel.fullname" .) }}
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
Database DSN Secret name.
*/}}
{{- define "zitadel.dbSecretName" -}}
{{- printf "%s-db" (include "zitadel.fullname" .) }}
{{- end }}

{{/*
Database password Secret name.
Uses passwordRef.name if set, otherwise the chart-managed password secret.
*/}}
{{- define "zitadel.dbPasswordSecretName" -}}
{{- if .Values.zitadel.database.passwordRef.name }}
{{- .Values.zitadel.database.passwordRef.name }}
{{- else }}
{{- printf "%s-db" (include "zitadel.fullname" .) }}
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
TLS Secret name
*/}}
{{- define "zitadel.tlsSecretName" -}}
{{- if .Values.tls.existingSecret }}
{{- .Values.tls.existingSecret }}
{{- else }}
{{- printf "%s-tls" (include "zitadel.fullname" .) }}
{{- end }}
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
{{- printf "%s:%s" .Values.image.repository $tag }}
{{- end }}
