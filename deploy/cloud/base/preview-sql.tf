# One shared Cloud SQL instance for previews, a database per branch. The
# launcher creates and drops the databases.

resource "google_sql_database_instance" "preview" {
  project          = local.preview.id
  name             = "preview"
  region           = local.region
  database_version = "POSTGRES_18" # the tests run on 18

  deletion_protection = true

  settings {
    edition = "ENTERPRISE_PLUS"
    # N2 is the only 2-vCPU Enterprise Plus series with a data cache: C4A has
    # none below 4 vCPU, C4 and C4D none at all.
    tier              = "db-perf-optimized-N-2" # 2 vCPU, 16 GB
    availability_type = "ZONAL"                 # no standby

    disk_type       = "PD_SSD"
    disk_size       = 20
    disk_autoresize = true

    deletion_protection_enabled  = true
    enable_google_ml_integration = true
    # Cloud SQL refuses managed pooling with connector_enforcement REQUIRED.
    # With no allowed networks below, only the connector gets in anyway.
    connector_enforcement = "NOT_REQUIRED"

    user_labels = {
      env = "preview"
    }

    data_cache_config {
      data_cache_enabled = true
    }

    # Session mode for now: Cloud Run's connection always lands on the
    # pooler, and the migrations and the launcher hold session advisory
    # locks that transaction mode would hand to another connection.
    connection_pool_config {
      connection_pooling_enabled = true
      flags {
        name  = "pool_mode"
        value = "session"
      }
    }

    insights_config {
      query_insights_enabled          = true
      enhanced_query_insights_enabled = true
      query_plans_per_minute          = 20
      query_string_length             = 4500
      record_application_tags         = true
      # The pooler hides client addresses anyway.
      record_client_address = false
    }

    # Preview data is seeded, so there is nothing to back up.
    backup_configuration {
      enabled                        = false
      point_in_time_recovery_enabled = false
    }

    ip_configuration {
      # Public IP with no allowed networks: only Google's connector gets in.
      ipv4_enabled = true
      ssl_mode     = "ENCRYPTED_ONLY"
    }

    # People sign in with their Google identity, not a shared password.
    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }

    # Sunday 02:00 UTC, on the early track, so previews meet each update
    # before production does.
    maintenance_window {
      day          = 7
      hour         = 2
      update_track = "canary"
    }
  }

  depends_on = [google_project_service.preview, google_project_service.infra]
}

# The `migrator` login, which creates and drops the per-branch databases, is
# made by set-preview-db-password.sh: Cloud SQL refuses a Postgres user
# without a password, and a password here would sit in the state.

# The instance's own account calls Vertex AI for google_ml_integration.
resource "google_project_iam_member" "cloud_sql_vertex" {
  project = local.preview.id
  role    = "roles/aiplatform.user"
  member  = "serviceAccount:${google_sql_database_instance.preview.service_account_email_address}"
}
