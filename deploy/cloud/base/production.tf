# zitadel-cloud-production: the hosted cloud on preview.zitadel.com, in
# staging's shape: one Cloud Run service per component (server,
# cloud-functions, docs, website) behind one global load balancer
# (production-lb.tf), with one database (production-sql.tf).
# cloud-production.yml deploys what deploy/cloud/production/release.yaml
# names; merging the pull request that changes it is the approval.

resource "google_project_service" "production" {
  for_each = toset([
    "certificatemanager.googleapis.com", # the certificate, issued before DNS moves
    "cloudtrace.googleapis.com",         # the server's Google trace exporter
    "compute.googleapis.com",            # the load balancer, Cloud CDN and Cloud Armor
    "iam.googleapis.com",
    "monitoring.googleapis.com", # the server's Google metric exporter
    "run.googleapis.com",
    "secretmanager.googleapis.com",
    "sqladmin.googleapis.com",
    "telemetry.googleapis.com", # the Next apps' OTLP export
  ])

  project            = local.production.id
  service            = each.value
  disable_on_destroy = false
}

# The identity every production service runs as.
resource "google_service_account" "production_run" {
  project      = local.production.id
  account_id   = "production-run"
  display_name = "Production services"

  depends_on = [google_project_service.production]
}

resource "google_project_iam_member" "production_run" {
  for_each = toset([
    "roles/cloudsql.client",
    "roles/secretmanager.secretAccessor",
    # Spans and metrics go straight to Google, with no collector sidecar.
    "roles/cloudtrace.agent",
    "roles/monitoring.metricWriter",
    "roles/logging.logWriter",
  ])

  project = local.production.id
  role    = each.value
  member  = google_service_account.production_run.member
}

# The identity cloud-production.yml deploys as: on main, in the production
# environment only, by the WIF provider's deploy attribute (github.tf). It
# builds nothing: it rolls images main's build pushed (release.tf).
resource "google_service_account" "gh_production_deploy" {
  project      = local.infra.id
  account_id   = "gh-production-deploy"
  display_name = "GitHub: deploy production"

  depends_on = [google_project_service.infra]
}

resource "google_service_account_iam_member" "gh_production_deploy_wif" {
  service_account_id = google_service_account.gh_production_deploy.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "${local.wif_pool}/attribute.deploy/production"
}

resource "google_project_iam_member" "gh_production_deploy" {
  for_each = toset([
    "roles/run.admin",
    "roles/logging.viewer",
  ])

  project = local.production.id
  role    = each.value
  member  = google_service_account.gh_production_deploy.member
}

resource "google_service_account_iam_member" "gh_production_deploy_acts_as_production_run" {
  service_account_id = google_service_account.production_run.name
  role               = "roles/iam.serviceAccountUser"
  member             = google_service_account.gh_production_deploy.member
}

# What the production server starts with. set-secrets.sh production sets
# the values, never OpenTofu, so the state holds none of them.
# deploy/cloud/production/env.sh pins each one's version.
resource "google_secret_manager_secret" "production" {
  for_each = toset([
    # The serving URL (CLOUD_DATABASE_URL) and the release job's
    # (CLOUD_MIGRATOR_DATABASE_URL). Both name the `migrator` login for now;
    # a serving login of its own fills the first one later.
    "production-db-url",
    "production-db-migrator-url",
    "production-master-key",    # MASTER_KEY_PEM_B64
    "production-master-key-id", # MASTER_KEY_ID
    "production-admin-user",    # BOOTSTRAP_ADMIN_USER_JSON_B64: a hash, never the password
  ])

  project   = local.production.id
  secret_id = each.value

  replication {
    user_managed {
      replicas {
        location = local.region
      }
    }
  }

  depends_on = [google_project_service.production]
}
