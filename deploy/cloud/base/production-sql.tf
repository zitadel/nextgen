# Production's one database: staging's instance, with longer backups.

resource "google_sql_database_instance" "production" {
  project          = local.production.id
  name             = "production"
  region           = local.region
  database_version = "POSTGRES_18"

  deletion_protection = true

  settings {
    edition = "ENTERPRISE_PLUS"
    tier    = "db-c4a-highmem-2" # 2 vCPU, 16 GB; no data cache below 4 vCPU
    # One zone while the cloud can still start over; REGIONAL adds a
    # standby in a second zone at twice the instance's price.
    availability_type = "ZONAL"

    disk_type       = "HYPERDISK_BALANCED"
    disk_size       = 20
    disk_autoresize = true

    deletion_protection_enabled = true
    # Managed pooling refuses connector_enforcement REQUIRED; with no
    # allowed networks only the connector gets in anyway.
    connector_enforcement = "NOT_REQUIRED"

    user_labels = {
      env = "production"
    }

    data_cache_config {
      data_cache_enabled = false
    }

    # Session mode, as in staging: the migrations and the launcher hold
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

    # A point in time up to 14 days back; daily backups for 30 days, which
    # must outlast the log retention.
    backup_configuration {
      enabled                        = true
      point_in_time_recovery_enabled = true
      start_time                     = "02:00"
      transaction_log_retention_days = 14
      backup_retention_settings {
        retained_backups = 30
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

    # Sunday 03:00 UTC on the stable track, as staging: previews meet an
    # update first.
    maintenance_window {
      day          = 7
      hour         = 3
      update_track = "stable"
    }
  }

  depends_on = [google_project_service.production, google_project_service.infra]
}

# The server's database. The `migrator` login is made by
# set-secrets.sh production: a password here would sit in the state.
resource "google_sql_database" "production" {
  project  = local.production.id
  instance = google_sql_database_instance.production.name
  name     = "zitadel"
}
