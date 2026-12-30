# zitadel-cloud-<env>: one Cloud Run service per component (server,
# cloud-functions, docs, website) behind one global load balancer (lb.tf),
# with one database (sql.tf). The deploy workflows create the services and
# the release job (cloud-staging.yml, cloud-production.yml), from main's
# builds only; here is what they run on.

resource "google_project_service" "apis" {
  for_each = toset([
    "certificatemanager.googleapis.com", # the load balancer's certificates
    "cloudtrace.googleapis.com",         # the server's Google trace exporter
    "compute.googleapis.com",            # the load balancer, Cloud CDN and Cloud Armor
    "iam.googleapis.com",
    "monitoring.googleapis.com", # the server's Google metric exporter
    "run.googleapis.com",
    "secretmanager.googleapis.com",
    "sqladmin.googleapis.com",
    "telemetry.googleapis.com", # the Next.js apps' OTLP export
  ])

  project            = local.project
  service            = each.value
  disable_on_destroy = false
}

locals {
  # The Cloud Run services and the release job. Each runs as an identity of
  # its own, run-<name>, which its template names (deploy/cloud/release/).
  workloads = toset(["server", "release", "cloud-functions", "docs", "website"])

  # What the server and the release job start with, and which of them reads
  # it. The other services hold no secret and can't reach the database.
  secrets = {
    # The serving URL (CLOUD_DATABASE_URL) and the release job's
    # (CLOUD_MIGRATOR_DATABASE_URL). Both name the `migrator` login for now;
    # a serving login of its own fills the first one later.
    db-url          = ["server", "release"]
    db-migrator-url = ["release"]
    master-key      = ["server", "release"] # MASTER_KEY_PEM_B64
    master-key-id   = ["server", "release"] # MASTER_KEY_ID
    admin-user      = ["server", "release"] # BOOTSTRAP_ADMIN_USER_JSON_B64: a hash, never the password
  }
}

resource "google_service_account" "run" {
  for_each = local.workloads

  project      = local.project
  account_id   = "run-${each.key}"
  display_name = "Cloud Run: ${each.key}"

  depends_on = [google_project_service.apis]
}

# Spans and metrics go straight to Google, with no collector sidecar.
resource "google_project_iam_member" "run_telemetry" {
  for_each = {
    for pair in setproduct(local.workloads, ["roles/cloudtrace.agent", "roles/monitoring.metricWriter", "roles/logging.logWriter"]) :
    "${pair[0]}/${pair[1]}" => { workload = pair[0], role = pair[1] }
  }

  project = local.project
  role    = each.value.role
  member  = google_service_account.run[each.value.workload].member
}

resource "google_project_iam_member" "run_database" {
  for_each = toset(["server", "release"])

  project = local.project
  role    = "roles/cloudsql.client"
  member  = google_service_account.run[each.key].member
}

# set-secrets.sh sets the values (deploy/cloud/base), never OpenTofu, so the
# state holds none of them. deploy/cloud/<env>/env.sh picks the versions.
resource "google_secret_manager_secret" "app" {
  for_each = local.secrets

  project   = local.project
  secret_id = "${var.env}-${each.key}"

  replication {
    user_managed {
      replicas {
        location = local.region
      }
    }
  }

  depends_on = [google_project_service.apis]
}

resource "google_secret_manager_secret_iam_member" "app" {
  for_each = merge([
    for secret, readers in local.secrets : {
      for reader in readers : "${secret}/${reader}" => { secret = secret, reader = reader }
    }
  ]...)

  project   = local.project
  secret_id = google_secret_manager_secret.app[each.value.secret].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.run[each.value.reader].member
}

# The identity the environment's deploy workflow signs in as
# (deploy/cloud/base/accounts.tf): it changes services and jobs, reads their
# logs and starts them as the identities above, and nothing else.
locals {
  deployer = "serviceAccount:gh-${var.env}-deploy@${local.infra}.iam.gserviceaccount.com"
}

resource "google_project_iam_member" "deployer" {
  for_each = toset(["roles/run.admin", "roles/logging.viewer"])

  project = local.project
  role    = each.value
  member  = local.deployer
}

resource "google_service_account_iam_member" "deployer_acts_as_run" {
  for_each = local.workloads

  service_account_id = google_service_account.run[each.key].name
  role               = "roles/iam.serviceAccountUser"
  member             = local.deployer
}

# Cloud Run pulls main's builds (deploy/cloud/base/release.tf).
resource "google_artifact_registry_repository_iam_member" "release_reader" {
  project    = local.infra
  location   = local.region
  repository = "release"
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:service-${local.env.project_number}@serverless-robot-prod.iam.gserviceaccount.com"

  # The agent exists once the Cloud Run API is on.
  depends_on = [google_project_service.apis]
}
