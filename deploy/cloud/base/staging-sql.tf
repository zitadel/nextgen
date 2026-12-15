# Staging's one database, shaped like the preview instance but with
# backups: staging keeps its data from deploy to deploy.

resource "google_sql_database_instance" "staging" {
  project          = local.staging.id
  name             = "staging"
  region           = local.region
  database_version = "POSTGRES_18"

  deletion_protection = true

  settings {
    edition           = "ENTERPRISE_PLUS"
    tier              = "db-c4a-highmem-2" # 2 vCPU, 16 GB; no data cache below 4 vCPU
    availability_type = "ZONAL"            # production gets the standby

    disk_type       = "HYPERDISK_BALANCED"
    disk_size       = 20
    disk_autoresize = true

    deletion_protection_enabled = true
    # Managed pooling refuses connector_enforcement REQUIRED; with no
    # allowed networks only the connector gets in anyway.
    connector_enforcement = "NOT_REQUIRED"

    user_labels = {
      env = "staging"
    }

    data_cache_config {
      data_cache_enabled = false
    }

    # Session mode, as in preview: the migrations and the launcher hold
    # session advisory locks.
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
      record_client_address           = false
    }

    backup_configuration {
      enabled                        = true
      point_in_time_recovery_enabled = true
      start_time                     = "02:00"
      transaction_log_retention_days = 7
      backup_retention_settings {
        retained_backups = 14
      }
    }

    ip_configuration {
      ipv4_enabled = true
      ssl_mode     = "ENCRYPTED_ONLY"
    }

    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }

    # Sunday 03:00 UTC on the stable track: previews meet an update first.
    maintenance_window {
      day          = 7
      hour         = 3
      update_track = "stable"
    }
  }

  depends_on = [google_project_service.staging, google_project_service.infra]
}

# The server's database. The `migrator` login is made by
# set-secrets.sh staging: a password here would sit in the state.
resource "google_sql_database" "staging" {
  project  = local.staging.id
  instance = google_sql_database_instance.staging.name
  name     = "zitadel"
}
