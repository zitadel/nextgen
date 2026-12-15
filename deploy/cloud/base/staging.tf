# zitadel-cloud-staging: production's shape at minimum size. Main deploys
# here (.github/workflows/cloud-staging.yml): one Cloud Run service per
# component (server, cloud-functions, docs, website) behind one global load
# balancer (staging-lb.tf), with one database (staging-sql.tf). Holds test
# keys only, like previews, but only main's code runs here.

resource "google_project_service" "staging" {
  for_each = toset([
    "cloudtrace.googleapis.com", # the server's Google trace exporter
    "compute.googleapis.com",    # the load balancer, Cloud CDN and Cloud Armor
    "iam.googleapis.com",
    "monitoring.googleapis.com", # the server's Google metric exporter
    "run.googleapis.com",
    "secretmanager.googleapis.com",
    "sqladmin.googleapis.com",
    "telemetry.googleapis.com", # the Next apps' OTLP export
  ])

  project            = local.staging.id
  service            = each.value
  disable_on_destroy = false
}

# The identity every staging service runs as.
resource "google_service_account" "staging_run" {
  project      = local.staging.id
  account_id   = "staging-run"
  display_name = "Staging services"

  depends_on = [google_project_service.staging]
}

resource "google_project_iam_member" "staging_run" {
  for_each = toset([
    "roles/cloudsql.client",
    "roles/secretmanager.secretAccessor",
    # Spans and metrics go straight to Google, with no collector sidecar.
    "roles/cloudtrace.agent",
    "roles/monitoring.metricWriter",
    "roles/logging.logWriter",
  ])

  project = local.staging.id
  role    = each.value
  member  = google_service_account.staging_run.member
}

# The identity cloud-staging.yml deploys as: on main only, by the WIF
# provider's deploy attribute.
resource "google_service_account" "gh_staging_deploy" {
  project      = local.infra.id
  account_id   = "gh-staging-deploy"
  display_name = "GitHub: build main and deploy staging"

  depends_on = [google_project_service.infra]
}

resource "google_service_account_iam_member" "gh_staging_deploy_wif" {
  service_account_id = google_service_account.gh_staging_deploy.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "${local.wif_pool}/attribute.deploy/staging"
}

resource "google_project_iam_member" "gh_staging_deploy" {
  for_each = toset([
    "roles/run.admin",
    "roles/logging.viewer",
  ])

  project = local.staging.id
  role    = each.value
  member  = google_service_account.gh_staging_deploy.member
}

resource "google_service_account_iam_member" "gh_staging_deploy_acts_as_staging_run" {
  service_account_id = google_service_account.staging_run.name
  role               = "roles/iam.serviceAccountUser"
  member             = google_service_account.gh_staging_deploy.member
}

# Main builds push main-* images; staging's Cloud Run pulls them.
resource "google_artifact_registry_repository_iam_member" "cloud_writer_staging" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.cloud.repository_id
  role       = "roles/artifactregistry.writer"
  member     = google_service_account.gh_staging_deploy.member
}

resource "google_artifact_registry_repository_iam_member" "cloud_reader_staging_run_agent" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.cloud.repository_id
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:service-${local.staging.number}@serverless-robot-prod.iam.gserviceaccount.com"

  depends_on = [google_project_service.staging]
}

# What the staging server starts with. set-staging-secrets.sh sets the
# values, never OpenTofu, so the state holds none of them.
resource "google_secret_manager_secret" "staging" {
  for_each = toset([
    "staging-db-url",        # the migrator's URL (CLOUD_DATABASE_URL)
    "staging-master-key",    # MASTER_KEY_PEM_B64
    "staging-master-key-id", # MASTER_KEY_ID
    "staging-admin-user",    # BOOTSTRAP_ADMIN_USER_JSON_B64: a hash, never the password
  ])

  project   = local.staging.id
  secret_id = each.value

  replication {
    user_managed {
      replicas {
        location = local.region
      }
    }
  }

  depends_on = [google_project_service.staging]
}
