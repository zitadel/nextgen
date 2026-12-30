# Production's values for the release templates (deploy/cloud/release/).
# Sourced by deploy/cloud/release/deploy.sh. The resources are
# deploy/cloud/base/production*.tf; cloud-production.yml stays off until
# the repository variable CLOUD_PRODUCTION is "on".
ENV_NAME=production
PROJECT=zitadel-cloud-production
REGION=europe-west3
# Until the domain points at production's load balancer, the deploy checks
# the environment at CHECK_ADDRESS instead (cloud-production.yml).
URL=https://preview.zitadel.com
SQL_INSTANCE=zitadel-cloud-production:europe-west3:production
RUN_SA=production-run@zitadel-cloud-production.iam.gserviceaccount.com

SERVER_MIN_INSTANCES=2
SERVER_MAX_INSTANCES=10
WEB_MAX_INSTANCES=10

# Main's builds, tagged main-<commit> (deploy/cloud/base/release.tf).
RELEASE_REGISTRY=europe-west3-docker.pkg.dev/zitadel-cloud-infra/release
# Every image production rolls is also tagged prod-<commit>, which the
# registry keeps however old it gets.
KEEP_TAG_PREFIX=prod

# Pinned: a new secret version reaches production with a change to this
# file, not on the next instance start. Only the release job holds the
# migrator's URL; for now the serving URL names the same login
# (set-secrets.sh).
DB_URL_SECRET=production-db-url DB_URL_VERSION=1
MIGRATOR_URL_SECRET=production-db-migrator-url MIGRATOR_URL_VERSION=1
MASTER_KEY_SECRET=production-master-key MASTER_KEY_VERSION=1
MASTER_KEY_ID_SECRET=production-master-key-id MASTER_KEY_ID_VERSION=1
ADMIN_USER_SECRET=production-admin-user ADMIN_USER_VERSION=1
