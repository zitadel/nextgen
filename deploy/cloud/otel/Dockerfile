# syntax=docker/dockerfile:1.7
#
# The OpenTelemetry collector sidecar of a Cloud Run preview
# (.github/workflows/cloud-preview.yml): the Google-built collector with
# config.yaml baked in, so no secret has to carry it. The server and the
# Next.js apps send OTLP to it on localhost; it writes to Cloud Trace, Cloud
# Monitoring and Cloud Logging as the service's identity.
FROM us-docker.pkg.dev/cloud-ops-agents-artifacts/google-cloud-opentelemetry-collector/otelcol-google:0.166.0

COPY config.yaml /etc/otelcol-google/config.yaml
