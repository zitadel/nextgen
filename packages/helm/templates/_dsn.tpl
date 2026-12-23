{{/*
Build the PostgreSQL DSN from discrete values.
The password is NOT included — it is injected separately via the PGPASSWORD
env var. TLS cert file paths are also separate (PGSSLROOTCERT, PGSSLCERT,
PGSSLKEY env vars).
*/}}
{{- define "zitadel.dsn" -}}
{{- $host := .Values.zitadel.database.host -}}
{{- if and (contains ":" $host) (not (hasPrefix "[" $host)) -}}
{{- $host = printf "[%s]" $host -}}
{{- end -}}
postgres://{{ .Values.zitadel.database.user | urlquery | replace "+" "%20" }}@{{ $host }}:{{ .Values.zitadel.database.port | int }}/{{ .Values.zitadel.database.database | urlquery | replace "+" "%20" }}?sslmode={{ .Values.zitadel.database.sslmode }}
{{- end -}}
