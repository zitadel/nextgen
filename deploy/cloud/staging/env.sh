# Staging's values for the release templates (deploy/cloud/release/): what
# differs from production. Sourced by deploy/cloud/release/deploy.sh.
ENV_NAME=staging
PROJECT=zitadel-cloud-staging
REGION=europe-west3
URL=https://staging.zitadel.io
SQL_INSTANCE=zitadel-cloud-staging:europe-west3:staging
RUN_SA=staging-run@zitadel-cloud-staging.iam.gserviceaccount.com

# Main's builds, tagged main-<commit> (deploy/cloud/base/release.tf).
RELEASE_REGISTRY=europe-west3-docker.pkg.dev/zitadel-cloud-infra/release

# A newer push cancels an older build, so staging can skip the commit a
# contract step waits for: it warns where production refuses (deploy.sh).
CONTRACT_CHECK=warn

SERVER_MIN_INSTANCES=1
SERVER_MAX_INSTANCES=3
WEB_MAX_INSTANCES=3

# Staging follows main, secrets included: a new version takes effect on
# the next instance start. Production pins versions.
DB_URL_SECRET=staging-db-url DB_URL_VERSION=latest
MIGRATOR_URL_SECRET=staging-db-url MIGRATOR_URL_VERSION=latest
MASTER_KEY_SECRET=staging-master-key MASTER_KEY_VERSION=latest
MASTER_KEY_ID_SECRET=staging-master-key-id MASTER_KEY_ID_VERSION=latest
ADMIN_USER_SECRET=staging-admin-user ADMIN_USER_VERSION=latest
