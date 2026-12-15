# zitadel-cloud-preview: one Cloud Run service and one database per PR.
# Untrusted: any PR's code runs here, so it never holds a real key.

resource "google_project_service" "preview" {
  for_each = toset([
    "aiplatform.googleapis.com",        # Cloud SQL's Vertex AI integration
    "geminicloudassist.googleapis.com", # AI-assisted troubleshooting
    "iam.googleapis.com",
    "run.googleapis.com",
    "secretmanager.googleapis.com",
    "sqladmin.googleapis.com",
    "telemetry.googleapis.com", # OTLP from the previews' collector sidecar
  ])

  project            = local.preview.id
  service            = each.value
  disable_on_destroy = false
}

# The identity every preview service and job runs as.
resource "google_service_account" "preview_run" {
  project      = local.preview.id
  account_id   = "preview-run"
  display_name = "Preview services and jobs"

  depends_on = [google_project_service.preview]
}

resource "google_project_iam_member" "preview_run" {
  for_each = toset([
    "roles/cloudsql.client",
    # The preview project holds preview secrets only.
    "roles/secretmanager.secretAccessor",
    # The collector sidecar (deploy/cloud/otel) writes spans, metrics and
    # logs through the Telemetry API.
    "roles/cloudtrace.agent",
    "roles/monitoring.metricWriter",
    "roles/logging.logWriter",
  ])

  project = local.preview.id
  role    = each.value
  member  = google_service_account.preview_run.member
}

# What deploys touch, and nothing else.
resource "google_project_iam_member" "gh_preview_deploy" {
  for_each = toset([
    "roles/run.admin",
    # The workflow prints the last log lines of a failed deploy.
    "roles/logging.viewer",
  ])

  project = local.preview.id
  role    = each.value
  member  = google_service_account.gh_preview_deploy.member
}

resource "google_service_account_iam_member" "gh_preview_deploy_acts_as_preview_run" {
  service_account_id = google_service_account.preview_run.name
  role               = "roles/iam.serviceAccountUser"
  member             = google_service_account.gh_preview_deploy.member
}

# The migrator's URL. Its value is set by set-preview-db-password.sh, never
# by OpenTofu, so the state never holds it.
resource "google_secret_manager_secret" "preview_db_migrator_url" {
  project   = local.preview.id
  secret_id = "preview-db-migrator-url"

  replication {
    user_managed {
      replicas {
        location = local.region
      }
    }
  }

  depends_on = [google_project_service.preview]
}

# What every preview server starts with. set-preview-app-secrets.sh sets the
# values, never OpenTofu. Previews share them: any PR's code can read them,
# so they protect nothing but test data.
resource "google_secret_manager_secret" "preview_app" {
  for_each = toset([
    "preview-master-key",    # MASTER_KEY_PEM_B64
    "preview-master-key-id", # MASTER_KEY_ID
    "preview-admin-user",    # BOOTSTRAP_ADMIN_USER_JSON_B64: a hash, never the password
  ])

  project   = local.preview.id
  secret_id = each.value

  replication {
    user_managed {
      replicas {
        location = local.region
      }
    }
  }

  depends_on = [google_project_service.preview]
}
