#!/usr/bin/env bash
# Deploys the four staging services (staging.tf, staging-lb.tf), server
# first, so the database is migrated before the apps that call it change.
# cloud-staging.yml runs it on every push to main; run it by hand for the
# first deploy or a rollback, with the images to deploy:
#
#   SERVER_IMAGE=... FUNCTIONS_IMAGE=... DOCS_IMAGE=... WEBSITE_IMAGE=... \
#     [COMMIT=<sha>] deploy/cloud/base/staging-deploy.sh
#
# Each image is a digest reference (registry/name@sha256:...). Needs gcloud
# signed in as someone who may deploy Cloud Run services in
# zitadel-cloud-staging and act as staging-run.
#
# The services take traffic from the load balancer only (ingress), which
# runs Cloud Armor in front of them, so they need no invoker check. No
# collector runs: the server exports spans and metrics with its Google
# exporters, the Next.js apps send spans over OTLP to the Telemetry API
# (their instrumentation.ts), and logs reach Cloud Logging through stdout.
set -euo pipefail

: "${SERVER_IMAGE:?}" "${FUNCTIONS_IMAGE:?}" "${DOCS_IMAGE:?}" "${WEBSITE_IMAGE:?}"
project="${PROJECT:-zitadel-cloud-staging}"
region="${REGION:-europe-west3}"
url="${URL:-https://staging.zitadel.io}"
sql="${SQL_INSTANCE:-zitadel-cloud-staging:europe-west3:staging}"
run_sa="${RUN_SA:-staging-run@zitadel-cloud-staging.iam.gserviceaccount.com}"
commit="${COMMIT:-}"
# The server changes the database only from main (the launcher's production
# guard). To try an image built from a pull request branch, name that branch
# here; the next deploy from main drops it again.
branch="${CLOUD_PRODUCTION_BRANCH:+~CLOUD_PRODUCTION_BRANCH=${CLOUD_PRODUCTION_BRANCH}}"

# Every span, metric and log names the environment and the commit.
attrs="deployment.environment.name=staging,gcp.project_id=${project}"
if [ -n "$commit" ]; then
  attrs="${attrs},vcs.ref.head.name=main,vcs.ref.head.revision=${commit},vcs.repository.url.full=https://github.com/zitadel/nextgen"
fi
labels="env=staging${commit:+,commit=${commit:0:12}}"
probe="periodSeconds=5,timeoutSeconds=5,failureThreshold=48"

deploy() { # service image [gcloud flags...]
  service="$1" image="$2"
  shift 2
  gcloud run deploy "$service" --quiet \
    --project="$project" --region="$region" \
    --image="$image" \
    --service-account="$run_sa" \
    --ingress=internal-and-cloud-load-balancing \
    --no-invoker-iam-check \
    --cpu-boost \
    --labels="$labels" \
    "$@"
}

# The server drains its own jobs while it runs (no CRON_SECRET), so it keeps
# its CPU between requests and one instance stays up.
deploy server "$SERVER_IMAGE" \
  --add-cloudsql-instances="$sql" \
  --min-instances=1 --max-instances=3 \
  --no-cpu-throttling \
  --cpu=1 --memory=1Gi --timeout=300 \
  --startup-probe="httpGet.path=/readyz,httpGet.port=8080,${probe}" \
  --set-env-vars="^~^NEXTGEN_ENV=staging~GOOGLE_CLOUD_PROJECT=${project}~NEXTGEN_SERVER_PUBLIC_BASE=${url}~NEXTGEN_SERVER_CONSOLE_ORIGINS=${url}~NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE=google~NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_GOOGLE_PROJECT_ID=${project}~NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE=google~NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_GOOGLE_PROJECT_ID=${project}~OTEL_RESOURCE_ATTRIBUTES=${attrs}${branch}" \
  --set-secrets="CLOUD_DATABASE_URL=staging-db-url:latest,CLOUD_MIGRATOR_DATABASE_URL=staging-db-url:latest,MASTER_KEY_PEM_B64=staging-master-key:latest,MASTER_KEY_ID=staging-master-key-id:latest,BOOTSTRAP_ADMIN_USER_JSON_B64=staging-admin-user:latest"

# Workflows keep their state in the instance's /tmp for now (the Workflow
# SDK's local world), so cloud-functions runs one instance at most.
deploy cloud-functions "$FUNCTIONS_IMAGE" \
  --min-instances=0 --max-instances=1 \
  --no-cpu-throttling \
  --cpu=1 --memory=512Mi \
  --startup-probe="tcpSocket.port=8080,${probe}" \
  --set-env-vars="^~^NEXTGEN_ENV=staging~GOOGLE_CLOUD_PROJECT=${project}~CLOUD_ZITADEL_URL=${url}~WORKFLOW_LOCAL_BASE_URL=http://127.0.0.1:8080~WORKFLOW_LOCAL_DATA_DIR=/tmp/workflow-data~OTEL_RESOURCE_ATTRIBUTES=${attrs}"

for app in docs website; do
  image_var="$(echo "$app" | tr '[:lower:]' '[:upper:]')_IMAGE"
  deploy "$app" "${!image_var}" \
    --min-instances=0 --max-instances=3 \
    --cpu=1 --memory=512Mi \
    --startup-probe="tcpSocket.port=8080,${probe}" \
    --set-env-vars="^~^NEXTGEN_ENV=staging~GOOGLE_CLOUD_PROJECT=${project}~OTEL_RESOURCE_ATTRIBUTES=${attrs}"
done
